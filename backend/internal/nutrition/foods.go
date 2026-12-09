package nutrition

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/vectorsearch"
)

// MatchThreshold is the minimum similarity for a catalog match; below it the AI estimate is used and flagged.
const MatchThreshold = 0.55

const foodColumns = `id, slug, name, coalesce(local_name, ''), aliases, category, kcal_per_100g::float8, protein_per_100g::float8,
	carbs_per_100g::float8, fat_per_100g::float8, fiber_per_100g::float8, sugar_per_100g::float8, sodium_mg_per_100g::float8,
	default_serving_g::float8, serving_label`

func scanFood(r pgx.Row) (Food, error) {
	var f Food
	err := r.Scan(&f.ID, &f.Slug, &f.Name, &f.LocalName, &f.Aliases, &f.Category, &f.KcalPer100g, &f.ProteinPer100g,
		&f.CarbsPer100g, &f.FatPer100g, &f.FiberPer100g, &f.SugarPer100g, &f.SodiumMgPer100g, &f.DefaultServingG, &f.ServingLabel)
	return f, err
}

// FoodsByID loads catalog foods.
func FoodsByID(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) (map[uuid.UUID]Food, error) {
	out := map[uuid.UUID]Food{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `SELECT `+foodColumns+` FROM foods WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		f, err := scanFood(rows)
		if err != nil {
			return nil, err
		}
		out[f.ID] = f
	}
	return out, rows.Err()
}

// FoodByID loads one food.
func FoodByID(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Food, error) {
	return scanFood(tx.QueryRow(ctx, `SELECT `+foodColumns+` FROM foods WHERE id = $1`, id))
}

// SearchFoods runs the hybrid search and returns foods in rank order with their hits.
func SearchFoods(ctx context.Context, tx pgx.Tx, s *vectorsearch.Searcher, query string, limit int) ([]Food, []vectorsearch.Hit, error) {
	hits, err := s.Search(ctx, tx, vectorsearch.Foods, vectorsearch.Query{Text: query, Limit: limit})
	if err != nil {
		return nil, nil, err
	}
	byID, err := FoodsByID(ctx, tx, vectorsearch.IDs(hits))
	if err != nil {
		return nil, nil, err
	}
	foods := make([]Food, 0, len(hits))
	kept := make([]vectorsearch.Hit, 0, len(hits))
	for _, h := range hits {
		if f, ok := byID[h.ID]; ok {
			foods = append(foods, f)
			kept = append(kept, h)
		}
	}
	return foods, kept, nil
}

// Match is the best catalog food for a name.
type Match struct {
	Food       *Food
	Similarity float64
}

// OK reports whether the match is good enough to use catalog nutrition.
func (m Match) OK() bool { return m.Food != nil && m.Similarity >= MatchThreshold }

// NameSimilarity scores how well query names match a food's names (pg_trgm-style similarity).
func NameSimilarity(f Food, queries ...string) float64 {
	names := append([]string{f.Name, f.LocalName}, f.Aliases...)
	best := 0.0
	for _, q := range queries {
		q = strings.TrimSpace(q)
		if q == "" {
			continue
		}
		for _, n := range names {
			if n == "" {
				continue
			}
			if s := vectorsearch.TrigramSimilarity(q, n); s > best {
				best = s
			}
		}
	}
	return best
}

// MatchFood finds the best catalog food for an item named name (English) / localName (Indonesian).
// Similarity is the max of vector cosine similarity and name trigram similarity.
func MatchFood(ctx context.Context, tx pgx.Tx, s *vectorsearch.Searcher, name, localName string) (Match, error) {
	q := strings.TrimSpace(name + " " + localName)
	if q == "" {
		return Match{}, nil
	}
	foods, hits, err := SearchFoods(ctx, tx, s, q, 5)
	if err != nil {
		return Match{}, err
	}
	var best Match
	for i, f := range foods {
		sim := NameSimilarity(f, name, localName, q)
		if v := hits[i].VectorSim; v != nil && *v > sim {
			sim = *v
		}
		if best.Food == nil || sim > best.Similarity {
			f := f
			best = Match{Food: &f, Similarity: sim}
		}
	}
	return best, nil
}
