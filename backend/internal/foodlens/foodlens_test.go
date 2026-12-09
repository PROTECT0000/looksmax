package foodlens

import (
	"testing"

	"github.com/google/uuid"

	"looksmax/internal/nutrition"
)

func TestCorrectionRatio(t *testing.T) {
	cases := []struct{ ai, final, want float64 }{{400, 300, 0.25}, {200, 300, 0.5}, {100, 100, 0}, {0, 50, 0}}
	for _, c := range cases {
		if got := CorrectionRatio(c.ai, c.final); got != c.want {
			t.Errorf("CorrectionRatio(%v,%v) = %v want %v", c.ai, c.final, got, c.want)
		}
	}
}

func TestShouldLearnAlias(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	ai := &AIOriginal{Name: "fried tofu", FoodID: &a}
	if !ShouldLearnAlias(ai, Item{Name: "Tempeh goreng", FoodID: &b}) {
		t.Fatal("renamed to another catalog food should learn")
	}
	if ShouldLearnAlias(ai, Item{Name: "Tempeh goreng", FoodID: &a}) {
		t.Fatal("same food should not learn")
	}
	if ShouldLearnAlias(ai, Item{Name: "tempeh"}) {
		t.Fatal("no catalog food should not learn")
	}
	if ShouldLearnAlias(&AIOriginal{Name: "Fried Tofu"}, Item{Name: "fried tofu", FoodID: &b}) {
		t.Fatal("same name should not learn")
	}
}

func TestValidateDetect(t *testing.T) {
	good := detectItem{Name: "Fried rice", Box: []float64{10, 20, 300, 400}, Grams: 250, Confidence: 0.8,
		EstPer100g: nutrition.Per100Estimate{Kcal: 170, ProteinG: 5, CarbsG: 25, FatG: 6, FiberG: 1}}
	if err := validateDetect(&detectOut{IsFood: true, Items: []detectItem{good}}, "pixels", 800, 600, 20); err != nil {
		t.Fatal(err)
	}
	bad := good
	bad.Box = []float64{10, 20, 900, 400}
	if err := validateDetect(&detectOut{IsFood: true, Items: []detectItem{bad}}, "pixels", 800, 600, 20); err == nil {
		t.Fatal("box outside image must fail")
	}
	if err := validateDetect(&detectOut{IsFood: true, Items: []detectItem{bad}}, "normalized_1000", 800, 600, 20); err != nil {
		t.Fatalf("900 is valid in normalized_1000: %v", err)
	}
	if err := validateDetect(&detectOut{IsFood: false}, "pixels", 800, 600, 20); err == nil {
		t.Fatal("rejection needs a reason")
	}
	if err := validateDetect(&detectOut{IsFood: true, Items: []detectItem{good, good}}, "pixels", 800, 600, 1); err == nil {
		t.Fatal("max items")
	}
}
