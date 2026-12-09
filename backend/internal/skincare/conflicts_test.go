package skincare

import (
	"reflect"
	"testing"
)

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"Retinol 0.5%":                        "retinol",
		"BPO":                                 "benzoyl peroxide",
		"Vitamin C":                           "ascorbic acid",
		"L-Ascorbic Acid 15 %":                "ascorbic acid",
		"GHK-Cu":                              "copper tripeptide 1",
		"Juglans Regia (Walnut) Shell Powder": "juglans regia walnut shell powder",
		"  Sodium   Hyaluronate ":             "hyaluronic acid",
		"Sulphur":                             "sulfur",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q want %q", in, got, want)
		}
	}
}

func TestClassify(t *testing.T) {
	cases := map[string][]Class{
		"Retinol":                             {Retinoid},
		"Adapalene 0.1%":                      {Retinoid},
		"Glycolic Acid":                       {AHA},
		"Citric Acid":                         nil, // pH adjuster, not an exfoliant
		"Salicylic Acid":                      {BHA},
		"Ascorbic Acid":                       {VitaminC},
		"3-O-Ethyl Ascorbic Acid":             nil,
		"Ascorbyl Glucoside":                  nil,
		"Copper Tripeptide-1":                 {CopperPeptide},
		"Juglans Regia (Walnut) Shell Powder": {PhysicalScrub},
		"Gluconolactone":                      {PHA},
		"Niacinamide":                         nil,
	}
	for in, want := range cases {
		_, got := Classify(in)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Classify(%q) = %v want %v", in, got, want)
		}
	}
}

func TestCheck(t *testing.T) {
	ing := func(names ...string) []Source {
		var s []Source
		for _, n := range names {
			s = append(s, Source{Label: n, Ingredients: []string{n}})
		}
		return s
	}
	cases := []struct {
		name  string
		src   []Source
		rules []string
	}{
		{"retinol + glycolic", ing("Retinol", "Glycolic Acid"), []string{"retinoid_aha"}},
		{"retinol + bpo", ing("Retinol", "Benzoyl Peroxide"), []string{"retinoid_bpo"}},
		{"adapalene + bpo is fine", ing("Adapalene", "Benzoyl Peroxide"), nil},
		{"vitamin c + bpo", ing("Vitamin C", "BPO"), []string{"vitc_bpo"}},
		{"aha + scrub", ing("Lactic Acid", "Walnut Shell Powder"), []string{"acid_scrub_aha"}},
		{"aha + bha", ing("Glycolic Acid", "Salicylic Acid"), []string{"multiple_exfoliants_aha_bha"}},
		{"copper + acid", ing("Copper Peptides", "Mandelic Acid"), []string{"copper_aha"}},
		{"two retinoids", ing("Retinol", "Retinal"), []string{"retinoid_retinoid"}},
		{"niacinamide + vitamin c is fine", ing("Niacinamide", "Vitamin C"), nil},
		{"reverse order still matches", ing("Glycolic Acid", "Retinol"), []string{"retinoid_aha"}},
		{"same product is not a conflict", []Source{{Label: "Combo", Ingredients: []string{"Glycolic Acid", "Salicylic Acid"}}}, nil},
		{"three way sorted by severity", ing("Retinol", "Vitamin C", "Glycolic Acid"), []string{"retinoid_aha", "retinoid_vitc"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Check(c.src)
			var ids []string
			for _, g := range got {
				ids = append(ids, g.Rule)
			}
			if !reflect.DeepEqual(ids, c.rules) {
				t.Fatalf("rules = %v want %v (%+v)", ids, c.rules, got)
			}
		})
	}
	got := Check(ing("Glycolic Acid", "Retinol"))
	if got[0].A != "Retinol" || got[0].B != "Glycolic Acid" || got[0].Severity != "high" {
		t.Fatalf("labels follow rule order: %+v", got[0])
	}
}

func TestActivesAndJaccard(t *testing.T) {
	got := Actives([]string{"Aqua", "Niacinamide", "Zinc PCA", "Sodium Hyaluronate", "Ceramide NP", "Tocopherol"})
	want := []string{"ceramides", "hyaluronic acid", "niacinamide", "vitamin e", "zinc pca"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Actives = %v", got)
	}
	if j := Jaccard([]string{"a", "b"}, []string{"b", "c"}); j != 1.0/3 {
		t.Fatalf("jaccard %v", j)
	}
	if Jaccard(nil, nil) != 0 {
		t.Fatal("empty jaccard")
	}
}
