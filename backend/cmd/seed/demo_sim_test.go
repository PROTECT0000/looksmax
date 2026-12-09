package main

import (
	"math"
	"path/filepath"
	"testing"

	"looksmax/internal/workout"
)

func mean(v []float64) float64 {
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

func TestWeightCurveTrendAndNoise(t *testing.T) {
	w := weightCurve(78, 74.5, 61, 0.35, 1.2, 3, newRNG(1, 1))
	if len(w) != 61 {
		t.Fatalf("len %d", len(w))
	}
	first, last := mean(w[:7]), mean(w[len(w)-7:])
	if math.Abs(first-77.6) > 0.8 || math.Abs(last-74.7) > 0.6 {
		t.Fatalf("trend off: first week %.2f, last week %.2f", first, last)
	}
	// Weekly averages go down for a fat-loss curve.
	for i := 7; i+7 <= len(w); i += 7 {
		if mean(w[i:i+7]) > mean(w[i-7:i])+0.15 {
			t.Fatalf("week starting %d is heavier than the previous week", i)
		}
	}
	for i, v := range w {
		if v < 73.5 || v > 79.2 || v != round1(v) {
			t.Fatalf("day %d: implausible %.2f", i, v)
		}
	}
	// Deterministic for a seed.
	again := weightCurve(78, 74.5, 61, 0.35, 1.2, 3, newRNG(1, 1))
	for i := range w {
		if w[i] != again[i] {
			t.Fatal("not deterministic")
		}
	}
}

func TestWeightCurveStable(t *testing.T) {
	w := weightCurve(56.2, 55.9, 61, 0.2, 0, 1, newRNG(7, 1))
	for i, v := range w {
		if math.Abs(v-56) > 0.8 {
			t.Fatalf("day %d: %.1f outside 56 ± 0.8", i, v)
		}
	}
}

func TestLifterProgressiveOverload(t *testing.T) {
	spec := liftSpec{Target: workout.Target{Sets: 3, RepsMin: 8, RepsMax: 10, RPE: 8}, Lower: true, StartKG: 50, StepKG: 2.5, GrowthWeek: 0.025}
	l := newLifter(spec)
	r := newRNG(3, 4)
	var firstE1RM, lastE1RM, lastWeight float64
	increases := 0
	for s := 0; s < 16; s++ { // two sessions a week for eight weeks
		sugg, sets := l.session(float64(s)/2, r)
		if s > 0 && sugg.WeightKG < lastWeight*workout.DeloadFactor-0.01 {
			t.Fatalf("session %d: weight dropped from %.1f to %.1f", s, lastWeight, sugg.WeightKG)
		}
		if sugg.Note == "increase_load" {
			increases++
		}
		lastWeight = sugg.WeightKG
		best := 0.0
		for _, st := range sets {
			if st.Reps < 1 || st.Reps > spec.Target.RepsMax+1 {
				t.Fatalf("session %d: reps %d out of range", s, st.Reps)
			}
			if st.RPE == nil || *st.RPE < 6 || *st.RPE > 10 {
				t.Fatalf("session %d: rpe %v", s, st.RPE)
			}
			best = math.Max(best, workout.E1RM(st.WeightKG, st.Reps))
		}
		if s == 0 {
			firstE1RM = best
			if sets[0].WeightKG != 50 || sets[0].Reps != 8 {
				t.Fatalf("first session should start at 50 kg x 8, got %+v", sets[0])
			}
		}
		lastE1RM = best
	}
	if increases == 0 {
		t.Fatal("expected at least one load increase over eight weeks")
	}
	if lastE1RM < firstE1RM*1.06 {
		t.Fatalf("e1RM %.1f -> %.1f: no visible progression", firstE1RM, lastE1RM)
	}
}

func TestLifterRespectsEquipment(t *testing.T) {
	l := newLifter(liftSpec{Target: workout.Target{Sets: 3, RepsMin: 10, RepsMax: 12, RPE: 8}, Lower: true, StartKG: 8, StepKG: 1, MaxJumpKG: 2, GrowthWeek: 0.03})
	r := newRNG(5, 4)
	prev := 8.0
	for s := 0; s < 24; s++ {
		sugg, _ := l.session(float64(s)/3, r)
		if sugg.WeightKG > prev+2 || sugg.WeightKG != math.Round(sugg.WeightKG) {
			t.Fatalf("session %d: %.1f kg after %.1f kg (max jump 2, 1 kg steps)", s, sugg.WeightKG, prev)
		}
		prev = sugg.WeightKG
	}
	if prev <= 8 {
		t.Fatal("never progressed")
	}
}

func TestBodyweightProgressionAddsReps(t *testing.T) {
	l := newLifter(liftSpec{Target: workout.Target{Sets: 3, RepsMin: 8, RepsMax: 15}, Bodyweight: true, GrowthWeek: 0.03})
	r := newRNG(9, 4)
	_, first := l.session(0, r)
	var last []workout.SetLog
	for s := 1; s < 20; s++ {
		_, last = l.session(float64(s)/3, r)
	}
	if last[0].WeightKG != 0 || last[0].Reps <= first[0].Reps {
		t.Fatalf("bodyweight reps did not grow: %d -> %d", first[0].Reps, last[0].Reps)
	}
}

func TestPickActiveDays(t *testing.T) {
	days := pickActiveDays(61, 0.15, 14, newRNG(2, 2))
	missed, run := 0, 0
	for i, a := range days {
		if a {
			run = 0
			continue
		}
		missed++
		run++
		if run > 2 {
			t.Fatalf("more than two missed days in a row at %d", i)
		}
		if i >= 61-14 {
			t.Fatalf("missed a protected day %d", i)
		}
	}
	if missed < 3 || missed > 15 {
		t.Fatalf("missed %d days", missed)
	}
}

func TestScaleGrams(t *testing.T) {
	grams := []float64{150, 120, 250}
	kcal := []float64{130, 190, 40} // rice, grilled chicken, iced tea (fixed)
	fixed := []bool{false, false, true}
	out := scaleGrams(grams, kcal, fixed, 700)
	if out[2] != 250 {
		t.Fatalf("fixed item changed: %v", out)
	}
	total := 0.0
	for i := range out {
		total += out[i] * kcal[i] / 100
		if math.Mod(out[i], 5) != 0 {
			t.Fatalf("not rounded to 5 g: %v", out)
		}
	}
	if math.Abs(total-700) > 25 {
		t.Fatalf("total %.0f kcal, want ~700", total)
	}
}

func TestSkinScoreImproves(t *testing.T) {
	r := newRNG(4, 5)
	var early, late []float64
	for i := 0; i < 61; i++ {
		v := float64(skinScore(2, 4, i, 61, r))
		if v < 1 || v > 5 {
			t.Fatalf("score %v", v)
		}
		if i < 15 {
			early = append(early, v)
		}
		if i > 45 {
			late = append(late, v)
		}
	}
	if mean(late) <= mean(early)+1 {
		t.Fatalf("no improvement: %.2f -> %.2f", mean(early), mean(late))
	}
}

// TestPersonasMatchCatalogs checks every catalog slug a persona references against backend/seed/*.json and runs
// the plan validator, so typos fail here instead of during a production seed.
func TestPersonasMatchCatalogs(t *testing.T) {
	dir := filepath.Join("..", "..", "seed")
	slugs := func(name string) map[string]bool {
		rows, err := load[struct {
			Slug string `json:"slug"`
		}](dir, name)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, r := range rows {
			out[r.Slug] = true
		}
		return out
	}
	foods, exercises, products, hairstyles := slugs("foods.json"), slugs("exercises.json"), slugs("skincare_products.json"), slugs("hairstyles.json")
	for _, p := range personas() {
		pools := [][]mealOption{p.Meals.Breakfast, p.Meals.Lunch, p.Meals.Dinner, p.Meals.Snack, p.Meals.WeekendLunch, p.Meals.WeekendDinner, p.Meals.WeekendSnack}
		for _, pool := range pools {
			for _, opt := range pool {
				for _, it := range opt {
					if !foods[it.Slug] || it.Grams <= 0 {
						t.Errorf("%s: food %q", p.Key, it.Slug)
					}
				}
			}
		}
		if len(p.Meals.Breakfast) == 0 || len(p.Meals.Lunch) == 0 || len(p.Meals.Dinner) == 0 || len(p.Meals.Snack) == 0 {
			t.Errorf("%s: empty meal pool", p.Key)
		}
		for _, d := range p.Program.Days {
			for _, e := range d.Exercises {
				if !exercises[e.Slug] {
					t.Errorf("%s: exercise %q", p.Key, e.Slug)
				}
				if e.StartKG > 0 && e.StepKG <= 0 {
					t.Errorf("%s: %s needs a load step", p.Key, e.Slug)
				}
			}
		}
		for _, st := range append(append([]routineStep{}, p.AM...), p.PM...) {
			if !products[st.Product] {
				t.Errorf("%s: product %q", p.Key, st.Product)
			}
		}
		for _, h := range p.HairStyles {
			if !hairstyles[h.Slug] {
				t.Errorf("%s: hairstyle %q", p.Key, h.Slug)
			}
		}
		minutes, _ := p.Step3["daily_minutes"].(int)
		for i, pd := range []planDef{p.Plan1, p.Plan2} {
			if err := validatePlanDef(pd, minutes); err != nil {
				t.Errorf("%s plan %d: %v", p.Key, i+1, err)
			}
		}
		for _, c := range p.Conversations {
			if c.DaysAgo < 1 || c.DaysAgo >= defaultDemoHistory {
				t.Errorf("%s: conversation %d days ago is outside the history", p.Key, c.DaysAgo)
			}
		}
	}
}
