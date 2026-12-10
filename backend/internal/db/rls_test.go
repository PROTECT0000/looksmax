package db_test

// Integration tests for row level security. They need the docker-compose Postgres (looksmax_test database)
// and are skipped when it is unreachable.
//
//	TEST_DATABASE_OWNER_URL      owner role, runs migrations and cleanup
//	TEST_DATABASE_URL            runtime role looksmax_app (RLS enforced)
//	TEST_DATABASE_ANALYTICS_URL  read-only Grafana role looksmax_analytics

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"looksmax/internal/db"
)

const (
	defaultOwnerURL     = "postgres://looksmax_owner:owner@localhost:5433/looksmax_test?sslmode=disable"
	defaultAppURL       = "postgres://looksmax_app:app@localhost:5433/looksmax_test?sslmode=disable"
	defaultAnalyticsURL = "postgres://looksmax_analytics:analytics@localhost:5433/looksmax_test?sslmode=disable"
)

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// migrateLocked runs db.Migrate while holding a session advisory lock, so test packages that migrate the
// same test database in parallel (go test runs packages concurrently) do not race.
func migrateLocked(ctx context.Context, owner *db.DB, ownerURL string) error {
	conn, err := owner.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(7428002)"); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), "SELECT pg_advisory_unlock(7428002)") //nolint:errcheck
	return db.Migrate(ctx, ownerURL)
}

// rlsEnv holds connections for the three roles plus two freshly created users.
type rlsEnv struct {
	owner, app   *db.DB
	analytics    *pgxpool.Pool // plain pool: the role cannot see public, so pgvector types cannot be registered
	userA, userB uuid.UUID
	parents      map[uuid.UUID]map[string]uuid.UUID // user -> parent rows (food_log, conversation)
	marker       string                             // session_id used for analytics events created by the test
}

func setupRLS(t *testing.T) *rlsEnv {
	t.Helper()
	ctx := context.Background()
	ownerURL := envOr("TEST_DATABASE_OWNER_URL", defaultOwnerURL)

	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	owner, err := db.Open(pingCtx, ownerURL)
	if err != nil {
		t.Skipf("test database unreachable (%v); start it with `make up`", err)
	}
	t.Cleanup(owner.Close)

	if err := migrateLocked(ctx, owner, ownerURL); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	app, err := db.Open(ctx, envOr("TEST_DATABASE_URL", defaultAppURL))
	if err != nil {
		t.Fatalf("open app role: %v", err)
	}
	t.Cleanup(app.Close)
	analytics, err := pgxpool.New(ctx, envOr("TEST_DATABASE_ANALYTICS_URL", defaultAnalyticsURL))
	if err != nil {
		t.Fatalf("open analytics role: %v", err)
	}
	t.Cleanup(analytics.Close)

	e := &rlsEnv{owner: owner, app: app, analytics: analytics, parents: map[uuid.UUID]map[string]uuid.UUID{},
		marker: "rls-test-" + uuid.NewString()[:8]}
	e.userA = e.createUser(t, "a")
	e.userB = e.createUser(t, "b")
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = owner.Pool.Exec(ctx, "DELETE FROM analytics_events WHERE session_id = $1", e.marker)
		_, _ = owner.Pool.Exec(ctx, "DELETE FROM users WHERE id = ANY($1)", []uuid.UUID{e.userA, e.userB})
	})
	e.seed(t, e.userA)
	e.seed(t, e.userB)
	return e
}

func (e *rlsEnv) createUser(t *testing.T, tag string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := e.app.WithSystemTx(context.Background(), func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT auth_create_user($1, $2, $3, $4)",
			fmt.Sprintf("rls-%s-%s@example.test", tag, uuid.NewString()[:8]), "x", "RLS "+tag, "en").Scan(&id)
	})
	if err != nil {
		t.Fatalf("auth_create_user: %v", err)
	}
	return id
}

// tableCase describes how to insert a row owned by a user, so the test can seed rows and try forged inserts.
type tableCase struct {
	name   string
	insert string // $1 = user_id, $2 = parent id when needed
	parent string // key in rlsEnv.parents, empty when not needed
}

var rlsTables = []tableCase{
	{name: "profiles", insert: "INSERT INTO profiles (user_id) VALUES ($1)"},
	{name: "photos", insert: "INSERT INTO photos (user_id, kind, storage_key, content_type, width, height) VALUES ($1, 'face_front', 'k', 'image/jpeg', 1, 1)"},
	{name: "food_logs", insert: "INSERT INTO food_logs (user_id, meal, source) VALUES ($1, 'lunch', 'manual')"},
	{name: "food_log_items", parent: "food_log", insert: "INSERT INTO food_log_items (user_id, food_log_id, name, grams, kcal, protein_g, carbs_g, fat_g) VALUES ($1, $2, 'rice', 100, 130, 2.7, 28, 0.3)"},
	{name: "workout_sessions", insert: "INSERT INTO workout_sessions (user_id) VALUES ($1)"},
	{name: "notes", insert: "INSERT INTO notes (user_id, title, body) VALUES ($1, 'private', 'my private note')"},
	{name: "user_memories", insert: "INSERT INTO user_memories (user_id, kind, content) VALUES ($1, 'preference', 'prefers morning workouts')"},
	{name: "conversations", insert: "INSERT INTO conversations (user_id) VALUES ($1)"},
	{name: "messages", parent: "conversation", insert: "INSERT INTO messages (user_id, conversation_id, seq, role, content) VALUES ($1, $2, (SELECT coalesce(max(seq), 0) + 1 FROM messages WHERE conversation_id = $2), 'user', '[]')"},
	{name: "jobs", insert: "INSERT INTO jobs (user_id, kind) VALUES ($1, 'rls_test')"},
	{name: "pending_actions", insert: "INSERT INTO pending_actions (user_id, kind, summary, payload) VALUES ($1, 'plan_change', 'test', '{}')"},
}

func (e *rlsEnv) args(tc tableCase, user uuid.UUID) []any {
	if tc.parent == "" {
		return []any{user}
	}
	return []any{user, e.parents[user][tc.parent]}
}

// seed creates one row per representative table for user (profiles already exist via auth_create_user).
func (e *rlsEnv) seed(t *testing.T, user uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	p := map[string]uuid.UUID{}
	err := e.app.WithUserTx(ctx, user, func(tx pgx.Tx) error {
		var id uuid.UUID
		if err := tx.QueryRow(ctx, "INSERT INTO food_logs (user_id, meal, source) VALUES ($1, 'lunch', 'manual') RETURNING id", user).Scan(&id); err != nil {
			return fmt.Errorf("food_logs: %w", err)
		}
		p["food_log"] = id
		if err := tx.QueryRow(ctx, "INSERT INTO conversations (user_id) VALUES ($1) RETURNING id", user).Scan(&id); err != nil {
			return fmt.Errorf("conversations: %w", err)
		}
		p["conversation"] = id
		e.parents[user] = p
		for _, tc := range rlsTables {
			if tc.name == "profiles" || tc.name == "food_logs" || tc.name == "conversations" {
				continue
			}
			if _, err := tx.Exec(ctx, tc.insert, e.args(tc, user)...); err != nil {
				return fmt.Errorf("%s: %w", tc.name, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed rows for %s: %v", user, err)
	}
}

func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

// expectDenied asserts err is an insufficient_privilege / RLS violation (SQLSTATE 42501).
func expectDenied(t *testing.T, what string, err error) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: expected permission/RLS error, got success", what)
		return
	}
	if code := sqlState(err); code != "42501" {
		t.Errorf("%s: expected SQLSTATE 42501, got %s (%v)", what, code, err)
	}
}

// TestRLSCatalog checks from pg_catalog that every public table with a user_id column has RLS enabled and
// forced and at least one policy for the app role. It also catches tables added by later migrations.
func TestRLSCatalog(t *testing.T) {
	e := setupRLS(t)
	ctx := context.Background()
	rows, err := e.owner.Pool.Query(ctx, `
		SELECT c.relname, c.relrowsecurity, c.relforcerowsecurity,
		       (SELECT count(*) FROM pg_policy p
		         WHERE p.polrelid = c.oid
		           AND (0::oid = ANY (p.polroles) OR (SELECT oid FROM pg_roles WHERE rolname = 'looksmax_app') = ANY (p.polroles)))
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') AND c.relname <> 'analytics_events'
		  AND EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'user_id' AND NOT a.attisdropped)
		ORDER BY c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var name string
		var rls, force bool
		var policies int
		if err := rows.Scan(&name, &rls, &force, &policies); err != nil {
			t.Fatal(err)
		}
		n++
		if !rls || !force || policies == 0 {
			t.Errorf("table %s: rowsecurity=%v force=%v app policies=%d (want true, true, >0)", name, rls, force, policies)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n < 30 {
		t.Errorf("only %d user tables found, expected the full schema", n)
	}
	t.Logf("checked %d user-owned tables", n)

	var usersRLS, usersForce bool
	if err := e.owner.Pool.QueryRow(ctx, "SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = 'public.users'::regclass").Scan(&usersRLS, &usersForce); err != nil {
		t.Fatal(err)
	}
	if !usersRLS || !usersForce {
		t.Errorf("users: rowsecurity=%v force=%v", usersRLS, usersForce)
	}
}

// TestRLSIsolation verifies user A cannot read, change, delete or forge rows of user B.
func TestRLSIsolation(t *testing.T) {
	e := setupRLS(t)
	ctx := context.Background()
	a, b := e.userA, e.userB

	for _, tc := range rlsTables {
		t.Run(tc.name, func(t *testing.T) {
			// SELECT: A sees only own rows and none of B's.
			var foreign, own int
			err := e.app.WithUserTx(ctx, a, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, fmt.Sprintf(
					"SELECT count(*) FILTER (WHERE user_id <> $1), count(*) FILTER (WHERE user_id = $1) FROM %s", tc.name), a).
					Scan(&foreign, &own)
			})
			if err != nil {
				t.Fatalf("select: %v", err)
			}
			if foreign != 0 || own == 0 {
				t.Errorf("select as A: foreign=%d own=%d (want 0, >0)", foreign, own)
			}

			// UPDATE / DELETE of B's rows affect nothing.
			for _, stmt := range []string{
				fmt.Sprintf("UPDATE %s SET user_id = user_id WHERE user_id = $1", tc.name),
				fmt.Sprintf("DELETE FROM %s WHERE user_id = $1", tc.name),
			} {
				var affected int64
				err := e.app.WithUserTx(ctx, a, func(tx pgx.Tx) error {
					tag, err := tx.Exec(ctx, stmt, b)
					affected = tag.RowsAffected()
					return err
				})
				if err != nil {
					t.Errorf("%q: %v", stmt, err)
				} else if affected != 0 {
					t.Errorf("%q affected %d of B's rows", stmt, affected)
				}
			}

			// INSERT with B's user_id is rejected by the WITH CHECK clause.
			err = e.app.WithUserTx(ctx, a, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, tc.insert, e.args(tc, b)...)
				return err
			})
			expectDenied(t, "insert with B's user_id", err)

			// Moving A's row to B is rejected too.
			err = e.app.WithUserTx(ctx, a, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, fmt.Sprintf("UPDATE %s SET user_id = $2 WHERE user_id = $1", tc.name), a, b)
				return err
			})
			expectDenied(t, "update own row to B", err)

			// B's rows are intact (checked with the owner role, which bypasses RLS).
			var bRows int
			if err := e.owner.Pool.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s WHERE user_id = $1", tc.name), b).Scan(&bRows); err != nil {
				t.Fatal(err)
			}
			if bRows == 0 {
				t.Errorf("B's rows disappeared")
			}

			// A transaction without a bound user sees nothing.
			var anon int
			err = e.app.WithSystemTx(ctx, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM %s", tc.name)).Scan(&anon)
			})
			if err != nil {
				t.Fatalf("system select: %v", err)
			}
			if anon != 0 {
				t.Errorf("no-user transaction sees %d rows", anon)
			}
		})
	}

	t.Run("users", func(t *testing.T) {
		var n int
		err := e.app.WithUserTx(ctx, a, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT count(*) FROM users WHERE id <> $1", a).Scan(&n)
		})
		if err != nil || n != 0 {
			t.Errorf("A sees %d other users (err %v)", n, err)
		}
	})
}

// TestAnalyticsAccess verifies the analytics_events and analytics schema boundaries.
func TestAnalyticsAccess(t *testing.T) {
	e := setupRLS(t)
	ctx := context.Background()
	a, b := e.userA, e.userB

	t.Run("app cannot read analytics_events", func(t *testing.T) {
		err := e.app.WithUserTx(ctx, a, func(tx pgx.Tx) error {
			var n int
			return tx.QueryRow(ctx, "SELECT count(*) FROM analytics_events").Scan(&n)
		})
		expectDenied(t, "select analytics_events as app", err)
	})

	t.Run("app inserts only own or anonymous events", func(t *testing.T) {
		insert := "INSERT INTO analytics_events (user_id, session_id, name) VALUES ($1, $2, 'screen_view')"
		err := e.app.WithUserTx(ctx, a, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insert, a, e.marker)
			return err
		})
		if err != nil {
			t.Errorf("insert own event: %v", err)
		}
		err = e.app.WithSystemTx(ctx, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insert, nil, e.marker)
			return err
		})
		if err != nil {
			t.Errorf("insert anonymous event: %v", err)
		}
		err = e.app.WithUserTx(ctx, a, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, insert, b, e.marker)
			return err
		})
		expectDenied(t, "insert event for B", err)
	})

	t.Run("app cannot read the analytics schema", func(t *testing.T) {
		err := e.app.WithUserTx(ctx, a, func(tx pgx.Tx) error {
			var n int
			return tx.QueryRow(ctx, "SELECT count(*) FROM analytics.daily_active_users").Scan(&n)
		})
		expectDenied(t, "select analytics view as app", err)
	})

	t.Run("app can refresh analytics", func(t *testing.T) {
		err := e.app.WithSystemTx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, "SELECT view_name FROM analytics_refresh()")
			if err != nil {
				return err
			}
			rows.Close()
			return rows.Err()
		})
		if err != nil {
			t.Errorf("analytics_refresh(): %v", err)
		}
	})

	t.Run("analytics role cannot read public tables", func(t *testing.T) {
		for _, table := range []string{"users", "profiles", "messages", "analytics_events", "llm_calls"} {
			var n int
			err := e.analytics.QueryRow(ctx, "SELECT count(*) FROM public."+table).Scan(&n)
			expectDenied(t, "analytics role select public."+table, err)
		}
		var n int
		err := e.analytics.QueryRow(ctx, "SELECT count(*) FROM analytics_private.user_activity_days").Scan(&n)
		expectDenied(t, "analytics role select analytics_private", err)
	})

	t.Run("analytics role reads every analytics relation", func(t *testing.T) {
		rows, err := e.owner.Pool.Query(ctx, `
			SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'analytics' AND c.relkind IN ('r', 'v', 'm') ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if len(names) < 15 {
			t.Errorf("expected the analytics views, found %v", names)
		}
		for _, name := range names {
			var n int
			if err := e.analytics.QueryRow(ctx, fmt.Sprintf("SELECT count(*) FROM analytics.%q", name)).Scan(&n); err != nil {
				t.Errorf("analytics.%s: %v", name, err)
			}
		}
	})

	t.Run("analytics views expose no PII columns", func(t *testing.T) {
		rows, err := e.owner.Pool.Query(ctx, `
			SELECT c.relname || '.' || a.attname FROM pg_attribute a
			JOIN pg_class c ON c.oid = a.attrelid JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'analytics' AND a.attnum > 0 AND NOT a.attisdropped
			  AND a.attname ~ '(email|user_id|display_name|password|content|comment$|^name_|phone|conversation_id)'`)
		if err != nil {
			t.Fatal(err)
		}
		cols, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if len(cols) > 0 {
			t.Errorf("analytics schema exposes sensitive-looking columns: %s", strings.Join(cols, ", "))
		}
	})
}
