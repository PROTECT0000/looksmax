package dashboard

import (
	"testing"
	"time"

	"looksmax/internal/app/kit"
	"looksmax/internal/nutrition"
)

func TestValidateLayout(t *testing.T) {
	if ValidateLayout([]string{"tasks", "macros"}) != nil || ValidateLayout([]string{}) != nil {
		t.Fatal("valid layouts rejected")
	}
	if ValidateLayout([]string{"tasks", "tasks"}) == nil || ValidateLayout([]string{"nope"}) == nil {
		t.Fatal("invalid layouts accepted")
	}
}

func TestChange7d(t *testing.T) {
	day := func(s string) kit.Date { d, _ := kit.ParseDate(s); return kit.Date(d) }
	pts := []nutrition.WeightPoint{{Date: day("2026-12-01"), TrendKG: 80}, {Date: day("2026-12-03"), TrendKG: 79.8}, {Date: day("2026-12-10"), TrendKG: 79.5}}
	got := Change7d(pts, time.Now())
	if got == nil || *got != -0.3 {
		t.Fatalf("change = %v", got)
	}
	if Change7d(pts[:1], time.Now()) != nil {
		t.Fatal("single point")
	}
}
