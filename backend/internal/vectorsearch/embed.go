package vectorsearch

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pgvector/pgvector-go"

	"looksmax/internal/db"
	"looksmax/internal/metrics"
)

// Embedding texts are built deterministically per entity so re-embedding is reproducible.

func FoodText(name, localName string, aliases []string, category string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Food: %s.", name)
	if localName != "" {
		fmt.Fprintf(&b, " Indonesian name: %s.", localName)
	}
	if len(aliases) > 0 {
		fmt.Fprintf(&b, " Also called: %s.", strings.Join(aliases, ", "))
	}
	fmt.Fprintf(&b, " Category: %s.", category)
	return b.String()
}

func HairstyleText(name, description string, faceShapes, textures, lengths []string, maintenance string, tags []string) string {
	return fmt.Sprintf("Hairstyle: %s. %s Face shapes: %s. Hair textures: %s. Lengths: %s. Maintenance: %s. Tags: %s.",
		name, description, strings.Join(faceShapes, ", "), strings.Join(textures, ", "), strings.Join(lengths, ", "),
		maintenance, strings.Join(tags, ", "))
}

func ExerciseText(name, description, category string, primary, secondary, equipment []string, level string, tags []string) string {
	eq := strings.Join(equipment, ", ")
	if eq == "" {
		eq = "bodyweight, no equipment"
	}
	return fmt.Sprintf("Exercise: %s. %s Category: %s. Primary muscles: %s. Secondary muscles: %s. Equipment: %s. Level: %s. Tags: %s.",
		name, description, category, strings.Join(primary, ", "), strings.Join(secondary, ", "), eq, level, strings.Join(tags, ", "))
}

// ProductText leads with category and sorted actives so neighbours in embedding space are functional dupes.
func ProductText(category string, actives []string, brand, name string) string {
	a := append([]string(nil), actives...)
	sort.Strings(a)
	return fmt.Sprintf("Skincare %s. Actives: %s. Product: %s.", category, strings.Join(a, ", "), strings.TrimSpace(brand+" "+name))
}

func MemoryText(kind, content string) string { return kind + ": " + content }

type catalogLoader struct {
	table string
	query string // selects id + fields for ids = ANY($1)
	text  func(rows pgx.Rows) (uuid.UUID, string, error)
}

var catalogs = []catalogLoader{
	{"foods", `SELECT id, name, coalesce(local_name, ''), aliases, category FROM foods WHERE id = ANY($1)`,
		func(r pgx.Rows) (uuid.UUID, string, error) {
			var id uuid.UUID
			var name, local, cat string
			var aliases []string
			err := r.Scan(&id, &name, &local, &aliases, &cat)
			return id, FoodText(name, local, aliases, cat), err
		}},
	{"hairstyles", `SELECT id, name, description, face_shapes, hair_textures, lengths, maintenance, tags FROM hairstyles WHERE id = ANY($1)`,
		func(r pgx.Rows) (uuid.UUID, string, error) {
			var id uuid.UUID
			var name, desc, maint string
			var fs, tx, ln, tags []string
			err := r.Scan(&id, &name, &desc, &fs, &tx, &ln, &maint, &tags)
			return id, HairstyleText(name, desc, fs, tx, ln, maint, tags), err
		}},
	{"exercises", `SELECT id, name, description, category, primary_muscles, secondary_muscles, equipment, level, tags FROM exercises WHERE id = ANY($1)`,
		func(r pgx.Rows) (uuid.UUID, string, error) {
			var id uuid.UUID
			var name, desc, cat, level string
			var pm, sm, eq, tags []string
			err := r.Scan(&id, &name, &desc, &cat, &pm, &sm, &eq, &level, &tags)
			return id, ExerciseText(name, desc, cat, pm, sm, eq, level, tags), err
		}},
	{"skincare_products", `SELECT id, category, actives, brand, name FROM skincare_products WHERE id = ANY($1)`,
		func(r pgx.Rows) (uuid.UUID, string, error) {
			var id uuid.UUID
			var cat, brand, name string
			var actives []string
			err := r.Scan(&id, &cat, &actives, &brand, &name)
			return id, ProductText(cat, actives, brand, name), err
		}},
}

const embedBatch = 64

// Backfill embeds catalog rows and per-user rows that have no embedding yet. It is a no-op without an embedder.
func (s *Searcher) Backfill(ctx context.Context, database *db.DB) error {
	if !s.Enabled() {
		return nil
	}
	for _, c := range catalogs {
		if err := s.backfillCatalog(ctx, database, c); err != nil {
			return fmt.Errorf("backfill %s: %w", c.table, err)
		}
	}
	return s.backfillUsers(ctx, database)
}

func (s *Searcher) embed(ctx context.Context, texts []string) ([]pgvector.Vector, error) {
	start := time.Now()
	vecs, err := s.Embedder.Embed(ctx, texts)
	metrics.EmbeddingDuration.WithLabelValues(s.Embedder.Model()).Observe(time.Since(start).Seconds())
	if err != nil {
		return nil, err
	}
	if len(vecs) != len(texts) {
		return nil, fmt.Errorf("embedder returned %d vectors for %d texts", len(vecs), len(texts))
	}
	out := make([]pgvector.Vector, len(vecs))
	for i, v := range vecs {
		out[i] = pgvector.NewVector(v)
	}
	return out, nil
}

func (s *Searcher) backfillCatalog(ctx context.Context, database *db.DB, c catalogLoader) error {
	for i := 0; i < 1000 && ctx.Err() == nil; i++ {
		var ids []uuid.UUID
		var texts []string
		err := database.WithSystemTx(ctx, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT id FROM catalog_missing_embeddings($1, $2)`, c.table, embedBatch)
			if err != nil {
				return err
			}
			missing, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
			if err != nil || len(missing) == 0 {
				return err
			}
			rows, err = tx.Query(ctx, c.query, missing)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				id, text, err := c.text(rows)
				if err != nil {
					return err
				}
				ids, texts = append(ids, id), append(texts, text)
			}
			return rows.Err()
		})
		if err != nil || len(ids) == 0 {
			return err
		}
		vecs, err := s.embed(ctx, texts)
		if err != nil {
			return err
		}
		err = database.WithSystemTx(ctx, func(tx pgx.Tx) error {
			for i, id := range ids {
				if _, err := tx.Exec(ctx, `SELECT catalog_set_embedding($1, $2, $3)`, c.table, id, vecs[i]); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		s.Logger.Info("embedded catalog rows", "table", c.table, "count", len(ids))
	}
	return nil
}

func (s *Searcher) backfillUsers(ctx context.Context, database *db.DB) error {
	var users []uuid.UUID
	err := database.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT user_id FROM user_embeddings_pending($1)`, 200)
		if err != nil {
			return err
		}
		users, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	})
	if err != nil {
		return err
	}
	for _, uid := range users {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := s.BackfillUser(ctx, database, uid); err != nil {
			s.Logger.Warn("embed user rows", "user_id", uid, "err", err)
		}
	}
	return nil
}

// BackfillUser embeds one user's documents and memories (inside that user's RLS transaction).
func (s *Searcher) BackfillUser(ctx context.Context, database *db.DB, uid uuid.UUID) error {
	if !s.Enabled() {
		return nil
	}
	for _, q := range []struct{ sel, upd string }{
		{`SELECT id, content FROM user_documents WHERE embedding IS NULL LIMIT $1`, `UPDATE user_documents SET embedding = $2 WHERE id = $1`},
		{`SELECT id, kind || ': ' || content FROM user_memories WHERE embedding IS NULL AND deleted_at IS NULL LIMIT $1`, `UPDATE user_memories SET embedding = $2 WHERE id = $1`},
	} {
		for i := 0; i < 20; i++ {
			var ids []uuid.UUID
			var texts []string
			err := database.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
				rows, err := tx.Query(ctx, q.sel, embedBatch)
				if err != nil {
					return err
				}
				defer rows.Close()
				for rows.Next() {
					var id uuid.UUID
					var t string
					if err := rows.Scan(&id, &t); err != nil {
						return err
					}
					ids, texts = append(ids, id), append(texts, t)
				}
				return rows.Err()
			})
			if err != nil || len(ids) == 0 {
				if err != nil {
					return err
				}
				break
			}
			vecs, err := s.embed(ctx, texts)
			if err != nil {
				return err
			}
			err = database.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
				for i, id := range ids {
					if _, err := tx.Exec(ctx, q.upd, id, vecs[i]); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// RunBackfill runs Backfill now and then every interval until ctx is done.
func (s *Searcher) RunBackfill(ctx context.Context, database *db.DB, interval time.Duration) {
	if !s.Enabled() {
		return
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if err := s.Backfill(ctx, database); err != nil && ctx.Err() == nil {
			s.Logger.Warn("embedding backfill", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// UpsertDocument indexes a personal-search document (call inside the owner's user transaction).
// Changing content clears the embedding so the backfill re-embeds it.
func UpsertDocument(ctx context.Context, tx pgx.Tx, userID uuid.UUID, kind string, sourceID uuid.UUID, content string, occurredAt time.Time) error {
	content = strings.TrimSpace(content)
	if content == "" {
		return DeleteDocument(ctx, tx, kind, sourceID)
	}
	_, err := tx.Exec(ctx, `INSERT INTO user_documents (user_id, kind, source_id, content, occurred_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (kind, source_id) DO UPDATE SET content = EXCLUDED.content, occurred_at = EXCLUDED.occurred_at,
			embedding = CASE WHEN user_documents.content = EXCLUDED.content THEN user_documents.embedding END`,
		userID, kind, sourceID, content, occurredAt)
	return err
}

// DeleteDocument removes a personal-search document.
func DeleteDocument(ctx context.Context, tx pgx.Tx, kind string, sourceID uuid.UUID) error {
	_, err := tx.Exec(ctx, `DELETE FROM user_documents WHERE kind = $1 AND source_id = $2`, kind, sourceID)
	return err
}
