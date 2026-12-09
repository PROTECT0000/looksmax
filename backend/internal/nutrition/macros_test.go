package nutrition

import (
	"encoding/json"
	"strings"
	"testing"
)

func f(v float64) *float64 { return &v }

func eqOpt(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func eqMacros(a, b Macros) bool {
	return a.Kcal == b.Kcal && a.ProteinG == b.ProteinG && a.CarbsG == b.CarbsG && a.FatG == b.FatG && a.FiberG == b.FiberG &&
		eqOpt(a.SugarG, b.SugarG) && eqOpt(a.SodiumMg, b.SodiumMg)
}

func TestForGrams(t *testing.T) {
	cases := []struct {
		name   string
		per100 Macros
		grams  float64
		want   Macros
	}{
		{
			name:   "sweet iced tea 250 g",
			per100: Macros{Kcal: 40, CarbsG: 10, SugarG: f(9.5), SodiumMg: f(3)},
			grams:  250,
			want:   Macros{Kcal: 100, CarbsG: 25, SugarG: f(23.8), SodiumMg: f(7.5)},
		},
		{
			name:   "rendang 120 g",
			per100: Macros{Kcal: 195, ProteinG: 22, CarbsG: 6.5, FatG: 10.5, FiberG: 1.5, SugarG: f(3), SodiumMg: f(560)},
			grams:  120,
			want:   Macros{Kcal: 234, ProteinG: 26.4, CarbsG: 7.8, FatG: 12.6, FiberG: 1.8, SugarG: f(3.6), SodiumMg: f(672)},
		},
		{
			name:   "unknown sugar and sodium stay unknown",
			per100: Macros{Kcal: 130, CarbsG: 28.2},
			grams:  150,
			want:   Macros{Kcal: 195, CarbsG: 42.3},
		},
		{
			name:   "zero grams",
			per100: Macros{Kcal: 100, SugarG: f(5), SodiumMg: f(400)},
			grams:  0,
			want:   Macros{SugarG: f(0), SodiumMg: f(0)},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.per100.ForGrams(c.grams); !eqMacros(got, c.want) {
				t.Fatalf("got %s\nwant %s", js(got), js(c.want))
			}
		})
	}
}

func TestSum(t *testing.T) {
	cases := []struct {
		name  string
		items []Macros
		want  Macros
	}{
		{name: "empty sums to zero", items: nil, want: Macros{SugarG: f(0), SodiumMg: f(0)}},
		{
			name:  "known values add",
			items: []Macros{{Kcal: 234, SugarG: f(3.6), SodiumMg: f(672)}, {Kcal: 100, SugarG: f(23.8), SodiumMg: f(7.5)}},
			want:  Macros{Kcal: 334, SugarG: f(27.4), SodiumMg: f(679.5)},
		},
		{
			name:  "unknown items are skipped",
			items: []Macros{{Kcal: 195}, {Kcal: 100, SugarG: f(23.8), SodiumMg: f(7.5)}},
			want:  Macros{Kcal: 295, SugarG: f(23.8), SodiumMg: f(7.5)},
		},
		{
			name:  "all unknown stays unknown",
			items: []Macros{{Kcal: 195}, {Kcal: 60}},
			want:  Macros{Kcal: 255},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Sum(c.items); !eqMacros(got, c.want) {
				t.Fatalf("got %s\nwant %s", js(got), js(c.want))
			}
		})
	}
}

func TestRemainingAgainstLimits(t *testing.T) {
	tg := Targets{Calories: 2000, ProteinG: 140}.WithLimits()
	cases := []struct {
		name   string
		totals Macros
		want   Macros
	}{
		{
			name:   "under limits",
			totals: Macros{Kcal: 1500, ProteinG: 100, SugarG: f(32), SodiumMg: f(1850)},
			want:   Macros{Kcal: 500, ProteinG: 40, SugarG: f(18), SodiumMg: f(150)},
		},
		{
			name:   "over limits go negative",
			totals: Macros{Kcal: 2100, SugarG: f(61.5), SodiumMg: f(2400)},
			want:   Macros{Kcal: -100, ProteinG: 140, SugarG: f(-11.5), SodiumMg: f(-400)},
		},
		{
			name:   "unknown consumption gives unknown remaining",
			totals: Macros{Kcal: 500},
			want:   Macros{Kcal: 1500, ProteinG: 140},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := tg.Macros().Sub(c.totals).Round(); !eqMacros(got, c.want) {
				t.Fatalf("got %s\nwant %s", js(got), js(c.want))
			}
		})
	}
}

func TestMacrosJSONKeys(t *testing.T) {
	b, _ := json.Marshal(Macros{Kcal: 1, SugarG: f(2), SodiumMg: f(3)})
	for _, k := range []string{`"sugar_g":2`, `"sodium_mg":3`, `"kcal":1`} {
		if !strings.Contains(string(b), k) {
			t.Fatalf("missing %s in %s", k, b)
		}
	}
	b, _ = json.Marshal(Macros{})
	if !strings.Contains(string(b), `"sugar_g":null`) || !strings.Contains(string(b), `"sodium_mg":null`) {
		t.Fatalf("unknown values must be null: %s", b)
	}
	tb, _ := json.Marshal(Targets{}.WithLimits())
	if !strings.Contains(string(tb), `"sugar_limit_g":50`) || !strings.Contains(string(tb), `"sodium_limit_mg":2000`) {
		t.Fatalf("targets must expose limits: %s", tb)
	}
}

func TestValidateEstimate(t *testing.T) {
	base := Per100Estimate{Kcal: 170, ProteinG: 5, CarbsG: 25, FatG: 6, FiberG: 1, SugarG: 2, SodiumMg: 480}
	with := func(fn func(*Per100Estimate)) Per100Estimate { e := base; fn(&e); return e }
	cases := []struct {
		name  string
		est   Per100Estimate
		grams float64
		ok    bool
	}{
		{"plausible fried rice", base, 250, true},
		{"sweet tea", Per100Estimate{Kcal: 40, CarbsG: 10, SugarG: 9.5, SodiumMg: 3}, 500, true},
		{"soy sauce per 100 g", Per100Estimate{Kcal: 53, ProteinG: 8, CarbsG: 4.9, FatG: 0.6, SugarG: 1.7, SodiumMg: 5500}, 15, true},
		{"negative sugar", with(func(e *Per100Estimate) { e.SugarG = -1 }), 100, false},
		{"sugar above carbs", with(func(e *Per100Estimate) { e.SugarG = 30 }), 100, false},
		{"negative sodium", with(func(e *Per100Estimate) { e.SodiumMg = -5 }), 100, false},
		{"sodium per 100 g too high", with(func(e *Per100Estimate) { e.SodiumMg = 9000 }), 10, false},
		{"item sodium above 5000 mg", with(func(e *Per100Estimate) { e.SodiumMg = 600 }), 900, false},
		{"item sugar above 200 g", Per100Estimate{Kcal: 400, CarbsG: 100, SugarG: 99}, 250, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateEstimate(c.est, c.grams)
			if (err == nil) != c.ok {
				t.Fatalf("ok=%v err=%v", c.ok, err)
			}
		})
	}
}

func js(m Macros) string { b, _ := json.Marshal(m); return string(b) }
