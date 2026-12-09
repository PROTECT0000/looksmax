package llmtest

import (
	"context"
	"hash/fnv"
	"math"
	"strings"
	"sync"
	"unicode"

	"looksmax/internal/llm"
)

// FakeEmbedder returns deterministic unit vectors built by hashing the words of each text into Dim buckets
// (a "hashing trick" bag of words). Equal texts get equal vectors and texts sharing words are similar,
// which is enough to exercise similarity search, dedupe and ranking code without a network.
type FakeEmbedder struct {
	D         int
	ModelName string

	mu    sync.Mutex
	calls [][]string
	// Err, when set, is returned by Embed.
	Err error
}

var _ llm.Embedder = (*FakeEmbedder)(nil)

// NewFakeEmbedder returns a FakeEmbedder of the given dimension.
func NewFakeEmbedder(dim int) *FakeEmbedder {
	return &FakeEmbedder{D: dim, ModelName: "fake-embedding"}
}

func (e *FakeEmbedder) Dim() int { return e.D }

func (e *FakeEmbedder) Model() string {
	if e.ModelName == "" {
		return "fake-embedding"
	}
	return e.ModelName
}

// Calls returns the batches passed to Embed.
func (e *FakeEmbedder) Calls() [][]string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([][]string(nil), e.calls...)
}

func (e *FakeEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	e.mu.Lock()
	e.calls = append(e.calls, append([]string(nil), texts...))
	err := e.Err
	e.mu.Unlock()
	if err != nil {
		return nil, err
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = HashVector(t, e.D)
	}
	return out, nil
}

// HashVector is the deterministic unit vector FakeEmbedder produces for text.
func HashVector(text string, dim int) []float32 {
	if dim <= 0 {
		return nil
	}
	v := make([]float64, dim)
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) == 0 {
		words = []string{text}
	}
	for _, w := range words {
		for k := 0; k < 3; k++ { // three buckets per word spreads collisions
			h := fnv.New64a()
			h.Write([]byte{byte(k)})
			h.Write([]byte(w))
			s := h.Sum64()
			sign := 1.0
			if s>>63 == 1 {
				sign = -1
			}
			v[int(s%uint64(dim))] += sign
		}
	}
	var norm float64
	for _, x := range v {
		norm += x * x
	}
	norm = math.Sqrt(norm)
	out := make([]float32, dim)
	if norm == 0 {
		out[0] = 1
		return out
	}
	for i, x := range v {
		out[i] = float32(x / norm)
	}
	return out
}
