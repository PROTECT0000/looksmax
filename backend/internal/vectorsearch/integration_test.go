//go:build integration

package vectorsearch

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/db"
	"looksmax/internal/llm/llmtest"
)

// Exercises the pgvector paths inside a transaction that is rolled back, so the shared catalog keeps no fake embeddings.
func TestHybridSearchWithVectors(t *testing.T) {
	url := os.Getenv("LOOKSMAX_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("LOOKSMAX_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	database, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	emb := llmtest.NewFakeEmbedder(1024)
	s := New(emb, nil)
	rollback := errors.New("rollback")
	err = database.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, name, coalesce(local_name, ''), aliases, category FROM foods`)
		if err != nil {
			return err
		}
		type row struct {
			id   uuid.UUID
			text string
		}
		var all []row
		for rows.Next() {
			var r row
			var name, local, cat string
			var aliases []string
			if err := rows.Scan(&r.id, &name, &local, &aliases, &cat); err != nil {
				return err
			}
			r.text = FoodText(name, local, aliases, cat)
			all = append(all, r)
		}
		rows.Close()
		if len(all) < 100 {
			t.Fatalf("seed foods first (got %d)", len(all))
		}
		texts := make([]string, len(all))
		for i, r := range all {
			texts[i] = r.text
		}
		vecs, err := s.embed(ctx, texts)
		if err != nil {
			return err
		}
		for i, r := range all {
			if _, err := tx.Exec(ctx, `SELECT catalog_set_embedding('foods', $1, $2)`, r.id, vecs[i]); err != nil {
				return err
			}
		}
		hits, err := s.Search(ctx, tx, Foods, Query{Text: "nasi goreng fried rice", Limit: 5})
		if err != nil {
			return err
		}
		if len(hits) == 0 || hits[0].VectorSim == nil {
			t.Fatalf("expected vector-ranked hits: %+v", hits)
		}
		var top string
		_ = tx.QueryRow(ctx, `SELECT name FROM foods WHERE id = $1`, hits[0].ID).Scan(&top)
		t.Logf("top hit %q sim=%.2f", top, *hits[0].VectorSim)
		sim, err := s.Similar(ctx, tx, Foods, hits[0].ID, []Filter{F("t.category = @c", pgx.NamedArgs{"c": "rice_dish"})}, 3)
		if err != nil {
			return err
		}
		if len(sim) == 0 {
			t.Fatal("expected similar foods")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
