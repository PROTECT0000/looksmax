package skincare

import "testing"

func TestSearchActives(t *testing.T) {
	cases := map[string]string{"tret": "tretinoin", "azel": "azelaic_acid", "bha": "salicylic_acid", "salic": "salicylic_acid",
		"bpo": "benzoyl_peroxide", "vit c": "vitamin_c", "niac": "niacinamide", "cica": "centella", "spf": "sunscreen", "asam azelat": "azelaic_acid"}
	for q, want := range cases {
		got := SearchActives(q, 5)
		if len(got) == 0 || got[0].Key != want {
			t.Errorf("SearchActives(%q) first = %+v, want %s", q, got, want)
		}
	}
	if got := SearchActives("", 100); len(got) != len(CommonActives) {
		t.Errorf("empty query should list every active, got %d", len(got))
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
