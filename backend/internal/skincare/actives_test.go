package skincare

import "testing"

func TestSearchActives(t *testing.T) {
	cases := map[string]string{"tret": "tretinoin", "azel": "azelaic_acid", "bha": "salicylic_acid", "salic": "salicylic_acid",
		"bpo": "benzoyl_peroxide", "vit c": "vitamin_c", "niac": "niacinamide", "cica": "centella", "spf": "sunscreen", "asam azelat": "azelaic_acid"}
	for _, a := range SearchActives("", 500) {
		if len(commonStrengths[a.Key]) > 0 && a.Strength == "" {
			t.Errorf("%s has strengths but was suggested without one", a.Key)
		}
	}
	for q, want := range cases {
		got := SearchActives(q, 5)
		if len(got) == 0 || got[0].Key != want {
			t.Errorf("SearchActives(%q) first = %+v, want %s", q, got, want)
		}
	}
	if got := SearchActives("niacinamide 10", 8); len(got) != 1 || got[0].Name != "Niacinamide 10%" {
		t.Errorf("strength query: got %+v", got)
	}
	if got := SearchActives("tret", 8); len(got) != 3 || got[0].Name != "Tretinoin 0.025%" {
		t.Errorf("tret should list the 3 strengths only, got %+v", got)
	}
	if got := SearchActives("", 500); len(got) <= len(CommonActives) {
		t.Errorf("empty query should list every active with its strengths, got %d", len(got))
	}
	for _, a := range CommonActives {
		if !isCategory(a.Category) {
			t.Errorf("%s has unknown category %q", a.Key, a.Category)
		}
	}
}

func isCategory(c string) bool {
	for _, x := range Categories {
		if x == c {
			return true
		}
	}
	return false
}
