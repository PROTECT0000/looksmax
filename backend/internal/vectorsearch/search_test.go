package vectorsearch

import (
	"math"
	"testing"

	"github.com/google/uuid"
)

func TestFuseRRF(t *testing.T) {
	a, b, c, d := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	vec := []uuid.UUID{a, b, c}
	fts := []uuid.UUID{b, d}
	trg := []uuid.UUID{b, a}
	got := FuseRRF([][]uuid.UUID{vec, fts, trg}, 60)
	if len(got) != 4 {
		t.Fatalf("len %d", len(got))
	}
	// b: 1/62 + 1/61 + 1/61 ; a: 1/61 + 1/62 ; d: 1/62 ; c: 1/63
	want := []uuid.UUID{b, a, d, c}
	for i, w := range want {
		if got[i].ID != w {
			t.Fatalf("pos %d: got %v want %v", i, got[i].ID, w)
		}
	}
	if math.Abs(got[0].Score-(1.0/62+2.0/61)) > 1e-12 {
		t.Fatalf("score %v", got[0].Score)
	}
	if len(FuseRRF(nil, 60)) != 0 {
		t.Fatal("empty")
	}
}

func TestTSQuery(t *testing.T) {
	cases := map[string]string{
		"Nasi goreng, ayam!":    "nasi:* | goreng:* | ayam:*",
		"a & b | c":             "",
		"shoulder shoulder 'x'": "shoulder:*",
		"":                      "",
	}
	for in, want := range cases {
		if got := TSQuery(in); got != want {
			t.Errorf("TSQuery(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTrigramSimilarity(t *testing.T) {
	if s := TrigramSimilarity("nasi goreng", "Nasi Goreng"); s != 1 {
		t.Fatalf("identical = %v", s)
	}
	if s := TrigramSimilarity("nasi goreng", "nasi gorng"); s < 0.5 {
		t.Fatalf("typo similarity too low: %v", s)
	}
	if s := TrigramSimilarity("rendang", "es teh manis"); s > 0.1 {
		t.Fatalf("unrelated similarity too high: %v", s)
	}
	if TrigramSimilarity("", "x") != 0 {
		t.Fatal("empty")
	}
}

func TestEmbeddingTextsDeterministic(t *testing.T) {
	a := ProductText("serum", []string{"zinc pca", "niacinamide"}, "", "Niacinamide Serum")
	b := ProductText("serum", []string{"niacinamide", "zinc pca"}, "", "Niacinamide Serum")
	if a != b || a != "Skincare serum. Actives: niacinamide, zinc pca. Product: Niacinamide Serum." {
		t.Fatalf("product text %q / %q", a, b)
	}
	if ExerciseText("Push-up", "Classic.", "strength", []string{"chest"}, nil, nil, "beginner", nil) == "" {
		t.Fatal("exercise text")
	}
}
