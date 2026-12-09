// Package vectorsearch implements hybrid search: pgvector cosine (HNSW) + Postgres full-text rank + pg_trgm
// similarity, fused with Reciprocal Rank Fusion. Without an embedder it degrades to full-text + trigram.
package vectorsearch

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pgvector/pgvector-go"

	"looksmax/internal/app/kit"
	"looksmax/internal/llm"
	"looksmax/internal/metrics"
)

// RRFK is the Reciprocal Rank Fusion constant.
const RRFK = 60

// Corpus describes a searchable table. SQL fragments reference the table as alias "t".
type Corpus struct {
	Name     string // metrics label
	Table    string
	TSConfig string // must match the config of the generated search_tsv column
	// TrgmScore is a SQL expression scoring trigram similarity of @q against the row (0..1).
	TrgmScore string
	// BaseWhere is always applied (e.g. soft-delete filters).
	BaseWhere string
}

var (
	Foods = Corpus{Name: "foods", Table: "foods", TSConfig: "simple",
		TrgmScore: `greatest(word_similarity(@q, lower(t.name || ' ' || coalesce(t.local_name, '') || ' ' || imm_array_to_string(t.aliases, ' '))),
			coalesce((SELECT max(similarity(a.alias, @q)) FROM food_aliases a WHERE a.food_id = t.id AND a.hits >= 2), 0))`}
	Hairstyles = Corpus{Name: "hairstyles", Table: "hairstyles", TSConfig: "english",
		TrgmScore: `word_similarity(@q, lower(t.name || ' ' || imm_array_to_string(t.tags, ' ')))`}
	Exercises = Corpus{Name: "exercises", Table: "exercises", TSConfig: "english",
		TrgmScore: `word_similarity(@q, lower(t.name || ' ' || imm_array_to_string(t.primary_muscles, ' ') || ' ' || imm_array_to_string(t.tags, ' ')))`}
	Products = Corpus{Name: "skincare_products", Table: "skincare_products", TSConfig: "english",
		TrgmScore: `word_similarity(@q, lower(t.brand || ' ' || t.name || ' ' || imm_array_to_string(t.actives, ' ')))`}
	Memories = Corpus{Name: "user_memories", Table: "user_memories", TSConfig: "simple",
		TrgmScore: `word_similarity(@q, lower(t.content))`,
		BaseWhere: `t.deleted_at IS NULL AND t.superseded_by IS NULL`}
	Documents = Corpus{Name: "user_documents", Table: "user_documents", TSConfig: "simple",
		TrgmScore: `word_similarity(@q, lower(t.content))`}
)

// Filter is a metadata filter, e.g. {SQL: "t.category = @category", Args: {"category": "serum"}}.
type Filter struct {
	SQL  string
	Args pgx.NamedArgs
}

// F is shorthand for building a filter.
func F(sql string, args pgx.NamedArgs) Filter { return Filter{SQL: sql, Args: args} }

type Query struct {
	Text    string
	Filters []Filter
	Limit   int // fused results to return (default 10)
	// PerList is how many candidates each ranker contributes (default 4*Limit, min 20).
	PerList int
	// MinTrigram is the trigram threshold (default 0.3).
	MinTrigram float64
}

// Hit is one fused result.
type Hit struct {
	ID uuid.UUID `json:"id"`
	// Score is the RRF score.
	Score float64 `json:"score"`
	// VectorSim is the cosine similarity (nil when the vector ranker did not return this row).
	VectorSim *float64 `json:"vector_similarity,omitempty"`
	TextRank  float64  `json:"text_rank,omitempty"`
	Trigram   float64  `json:"trigram,omitempty"`
}

// Similarity is the best absolute similarity signal available (vector cosine or trigram).
func (h Hit) Similarity() float64 {
	s := h.Trigram
	if h.VectorSim != nil && *h.VectorSim > s {
		s = *h.VectorSim
	}
	return s
}

// Querier is satisfied by pgx.Tx and *pgxpool.Pool.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

type Searcher struct {
	Embedder llm.Embedder // may be nil
	Logger   *slog.Logger
}

func New(e llm.Embedder, logger *slog.Logger) *Searcher {
	if logger == nil {
		logger = slog.Default()
	}
	return &Searcher{Embedder: e, Logger: logger}
}

// Enabled reports whether vector ranking is available.
func (s *Searcher) Enabled() bool { return s != nil && s.Embedder != nil }

// EmbedQuery embeds a single text; it returns nil (no error) when embeddings are disabled.
func (s *Searcher) EmbedQuery(ctx context.Context, text string) (*pgvector.Vector, error) {
	if !s.Enabled() || strings.TrimSpace(text) == "" {
		return nil, nil
	}
	start := time.Now()
	vecs, err := s.Embedder.Embed(ctx, []string{text})
	metrics.EmbeddingDuration.WithLabelValues(s.Embedder.Model()).Observe(time.Since(start).Seconds())
	if err != nil {
		return nil, err
	}
	if len(vecs) != 1 {
		return nil, fmt.Errorf("embedder returned %d vectors", len(vecs))
	}
	v := pgvector.NewVector(vecs[0])
	return &v, nil
}

// TSQuery builds an OR prefix query ("word:* | word2:*") from free text; empty when no usable words.
func TSQuery(text string) string {
	words := strings.Fields(kit.NormalizeText(text))
	seen := map[string]bool{}
	var parts []string
	for _, w := range words {
		if len([]rune(w)) < 2 || seen[w] {
			continue
		}
		seen[w] = true
		parts = append(parts, w+":*")
		if len(parts) == 12 {
			break
		}
	}
	return strings.Join(parts, " | ")
}

// Search runs the hybrid query on q (a user transaction for per-user corpora).
func (s *Searcher) Search(ctx context.Context, q Querier, c Corpus, query Query) ([]Hit, error) {
	start := time.Now()
	defer func() { metrics.VectorSearchDuration.WithLabelValues(c.Name).Observe(time.Since(start).Seconds()) }()
	if query.Limit <= 0 {
		query.Limit = 10
	}
	if query.PerList <= 0 {
		query.PerList = max(20, 4*query.Limit)
	}
	if query.MinTrigram <= 0 {
		query.MinTrigram = 0.3
	}
	text := strings.ToLower(strings.TrimSpace(query.Text))
	args := pgx.NamedArgs{"q": text, "k": query.PerList, "tmin": query.MinTrigram}
	where := []string{"true"}
	if c.BaseWhere != "" {
		where = append(where, c.BaseWhere)
	}
	for _, f := range query.Filters {
		where = append(where, "("+f.SQL+")")
		for k, v := range f.Args {
			args[k] = v
		}
	}
	w := strings.Join(where, " AND ")

	var ctes, selects []string
	if text != "" {
		emb, err := s.EmbedQuery(ctx, text)
		if err != nil {
			s.Logger.Warn("embed query failed; falling back to text search", "corpus", c.Name, "err", err)
		}
		if emb != nil {
			args["emb"] = *emb
			ctes = append(ctes, fmt.Sprintf(`vec AS (SELECT t.id, 1 - (t.embedding <=> @emb) AS s FROM %s t
				WHERE t.embedding IS NOT NULL AND %s ORDER BY t.embedding <=> @emb LIMIT @k)`, c.Table, w))
			selects = append(selects, `SELECT 'v' AS r, id, s::float8 FROM vec`)
		}
		if tsq := TSQuery(text); tsq != "" {
			args["tsq"] = tsq
			ctes = append(ctes, fmt.Sprintf(`fts AS (SELECT t.id, ts_rank_cd(t.search_tsv, to_tsquery('%s', @tsq)) AS s FROM %s t
				WHERE t.search_tsv @@ to_tsquery('%s', @tsq) AND %s ORDER BY s DESC LIMIT @k)`, c.TSConfig, c.Table, c.TSConfig, w))
			selects = append(selects, `SELECT 'f' AS r, id, s::float8 FROM fts`)
		}
		ctes = append(ctes, fmt.Sprintf(`trg AS (SELECT id, s FROM (SELECT t.id, %s AS s FROM %s t WHERE %s) x
			WHERE s >= @tmin ORDER BY s DESC LIMIT @k)`, c.TrgmScore, c.Table, w))
		selects = append(selects, `SELECT 't' AS r, id, s::float8 FROM trg`)
	} else {
		// No text: plain filtered listing in a stable order.
		ctes = append(ctes, fmt.Sprintf(`lst AS (SELECT t.id, 0::float8 AS s FROM %s t WHERE %s ORDER BY t.created_at DESC, t.id LIMIT @k)`, c.Table, w))
		selects = append(selects, `SELECT 'l' AS r, id, s FROM lst`)
	}
	sql := "WITH " + strings.Join(ctes, ",\n") + "\n" + strings.Join(selects, " UNION ALL ")
	rows, err := q.Query(ctx, sql, args)
	if err != nil {
		return nil, fmt.Errorf("search %s: %w", c.Name, err)
	}
	defer rows.Close()
	lists := map[string][]scored{}
	for rows.Next() {
		var r string
		var sc scored
		if err := rows.Scan(&r, &sc.id, &sc.s); err != nil {
			return nil, err
		}
		lists[r] = append(lists[r], sc)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var ranked [][]uuid.UUID
	for _, key := range []string{"v", "f", "t", "l"} {
		l := lists[key]
		sort.SliceStable(l, func(i, j int) bool { return l[i].s > l[j].s })
		ids := make([]uuid.UUID, len(l))
		for i, x := range l {
			ids[i] = x.id
		}
		if len(ids) > 0 {
			ranked = append(ranked, ids)
		}
	}
	fused := FuseRRF(ranked, RRFK)
	if len(fused) > query.Limit {
		fused = fused[:query.Limit]
	}
	byList := func(key string) map[uuid.UUID]float64 {
		m := map[uuid.UUID]float64{}
		for _, x := range lists[key] {
			m[x.id] = x.s
		}
		return m
	}
	vec, fts, trg := byList("v"), byList("f"), byList("t")
	hits := make([]Hit, len(fused))
	for i, f := range fused {
		h := Hit{ID: f.ID, Score: f.Score, TextRank: fts[f.ID], Trigram: trg[f.ID]}
		if v, ok := vec[f.ID]; ok {
			v := v
			h.VectorSim = &v
		}
		hits[i] = h
	}
	return hits, nil
}

type scored struct {
	id uuid.UUID
	s  float64
}

// Fused is an RRF result.
type Fused struct {
	ID    uuid.UUID
	Score float64
}

// FuseRRF merges ranked id lists: score(id) = Σ 1/(k + rank), rank starting at 1. Ties keep first-seen order.
func FuseRRF(lists [][]uuid.UUID, k int) []Fused {
	scores := map[uuid.UUID]float64{}
	var order []uuid.UUID
	for _, l := range lists {
		for i, id := range l {
			if _, ok := scores[id]; !ok {
				order = append(order, id)
			}
			scores[id] += 1 / float64(k+i+1)
		}
	}
	out := make([]Fused, len(order))
	for i, id := range order {
		out[i] = Fused{ID: id, Score: scores[id]}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

// Similar returns the nearest neighbours of row id by embedding (empty when embeddings are missing).
func (s *Searcher) Similar(ctx context.Context, q Querier, c Corpus, id uuid.UUID, filters []Filter, limit int) ([]Hit, error) {
	start := time.Now()
	defer func() {
		metrics.VectorSearchDuration.WithLabelValues(c.Name + "_similar").Observe(time.Since(start).Seconds())
	}()
	args := pgx.NamedArgs{"id": id, "lim": limit}
	where := []string{"t.id <> @id", "t.embedding IS NOT NULL"}
	if c.BaseWhere != "" {
		where = append(where, c.BaseWhere)
	}
	for _, f := range filters {
		where = append(where, "("+f.SQL+")")
		for k, v := range f.Args {
			args[k] = v
		}
	}
	sql := fmt.Sprintf(`SELECT t.id, 1 - (t.embedding <=> src.embedding) FROM %[1]s t,
		(SELECT embedding FROM %[1]s WHERE id = @id AND embedding IS NOT NULL) src
		WHERE %[2]s ORDER BY t.embedding <=> src.embedding LIMIT @lim`, c.Table, strings.Join(where, " AND "))
	rows, err := q.Query(ctx, sql, args)
	if err != nil {
		return nil, fmt.Errorf("similar %s: %w", c.Name, err)
	}
	defer rows.Close()
	var hits []Hit
	for rows.Next() {
		var h Hit
		var sim float64
		if err := rows.Scan(&h.ID, &sim); err != nil {
			return nil, err
		}
		h.VectorSim = &sim
		h.Score = sim
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

// IDs returns the hit ids in order.
func IDs(hits []Hit) []uuid.UUID {
	out := make([]uuid.UUID, len(hits))
	for i, h := range hits {
		out[i] = h.ID
	}
	return out
}

// TrigramSimilarity mirrors pg_trgm similarity(): Jaccard over padded word trigrams of lowercased alphanumerics.
func TrigramSimilarity(a, b string) float64 {
	ta, tb := trigrams(a), trigrams(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	inter := 0
	for t := range ta {
		if tb[t] {
			inter++
		}
	}
	return float64(inter) / float64(len(ta)+len(tb)-inter)
}

func trigrams(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(kit.NormalizeText(s)) {
		r := []rune("  " + w + " ")
		for i := 0; i+3 <= len(r); i++ {
			out[string(r[i:i+3])] = true
		}
	}
	return out
}
