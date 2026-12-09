package main

// Pure, deterministic generators for the demo seeder (no database access). Everything random is drawn from a
// seeded *rand.Rand so the same persona always produces the same history shape.

import (
	"math"
	"math/rand/v2"

	"looksmax/internal/workout"
)

// newRNG returns a deterministic generator for one persona and one data stream (weights, meals, lifts ...),
// so adding draws to one stream never shifts the others.
func newRNG(seed, stream uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, stream)) }

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// roundTo rounds v to the nearest multiple of step (step <= 0 leaves v unchanged).
func roundTo(v, step float64) float64 {
	if step <= 0 {
		return v
	}
	return math.Round(v/step) * step
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// gauss draws a normal value clipped to ±limit standard deviations.
func gauss(r *rand.Rand, sd, limit float64) float64 {
	return clamp(r.NormFloat64(), -limit, limit) * sd
}

// weightCurve returns one morning weight per day (index 0 = oldest day) moving from start to end.
// ease > 0 front-loads the change (fast early water/fat loss that slows down), 0 is linear. Daily noise is
// Gaussian (sd) clipped to ±2 sd, and the mornings after the weekend (ISO weekday 7 and 1) carry +0.5 sd of
// extra water weight. firstWeekday is the ISO weekday (1 = Monday) of index 0. Values are rounded to 0.1 kg.
func weightCurve(start, end float64, days int, sd, ease float64, firstWeekday int, r *rand.Rand) []float64 {
	out := make([]float64, days)
	for i := range out {
		t := 0.0
		if days > 1 {
			t = float64(i) / float64(days-1)
		}
		frac := t
		if ease > 0 {
			frac = (1 - math.Exp(-ease*t)) / (1 - math.Exp(-ease))
		}
		v := start + (end-start)*frac + gauss(r, sd, 2)
		if wd := (firstWeekday-1+i)%7 + 1; wd == 7 || wd == 1 {
			v += 0.5 * sd
		}
		out[i] = round1(v)
	}
	return out
}

// liftSpec describes how one exercise is trained and how the simulated lifter starts.
type liftSpec struct {
	Target     workout.Target
	Lower      bool    // lower-body increments (workout.IsLower)
	Bodyweight bool    // no external load: progression adds reps
	StartKG    float64 // first working weight (0 for bodyweight)
	StepKG     float64 // smallest load change the lifter can make (plates / dumbbell pairs)
	MaxJumpKG  float64 // the lifter never adds more than this in one go (0 = follow the suggestion)
	GrowthWeek float64 // weekly relative gain in capacity, e.g. 0.02
}

// lifter is the simulated state of one exercise: capacity (e1RM in kg, or max reps for bodyweight work) and the
// logged sessions, most recent first (the shape workout.SuggestLoad expects).
type lifter struct {
	spec     liftSpec
	capacity float64
	history  [][]workout.SetLog
}

// newLifter calibrates the starting capacity so the first session at StartKG × reps_min feels like RPE ~7
// (about three reps in reserve).
func newLifter(s liftSpec) *lifter {
	repsMin := s.Target.RepsMin
	if repsMin <= 0 {
		repsMin = 8
	}
	c := float64(repsMin + 4)
	if !s.Bodyweight {
		c = s.StartKG * (1 + float64(repsMin+3)/30)
	}
	return &lifter{spec: s, capacity: c}
}

// prescribe returns today's working weight and rep goal: the app's own double-progression suggestion
// (workout.SuggestLoad), adjusted to the lifter's equipment steps and maximum jump.
func (l *lifter) prescribe() workout.Suggestion {
	s := workout.SuggestLoad(l.history, l.spec.Target, l.spec.Lower, l.spec.Bodyweight)
	if s.Note == "first_session" {
		s.WeightKG, s.Reps = l.spec.StartKG, l.spec.Target.RepsMin
	}
	if l.spec.Bodyweight {
		s.WeightKG = 0
		return s
	}
	if len(l.history) > 0 && l.spec.MaxJumpKG > 0 {
		last := topWeight(l.history[0])
		if s.WeightKG > last+l.spec.MaxJumpKG {
			s.WeightKG = last + l.spec.MaxJumpKG
		}
	}
	s.WeightKG = math.Max(l.spec.StepKG, roundTo(s.WeightKG, l.spec.StepKG))
	return s
}

func topWeight(sets []workout.SetLog) float64 {
	top := 0.0
	for _, s := range sets {
		if !s.IsWarmup {
			top = math.Max(top, s.WeightKG)
		}
	}
	return top
}

// session simulates one workout of this exercise `weeks` weeks after the start and records it.
// Each set is done at the prescribed weight; the lifter stops at the rep goal or one rep before failure,
// fatigue removes about half a rep per set, and RPE is 10 minus the reps left in reserve.
func (l *lifter) session(weeks float64, r *rand.Rand) (workout.Suggestion, []workout.SetLog) {
	p := l.prescribe()
	capToday := l.capacity * (1 + l.spec.GrowthWeek*weeks) * (1 + gauss(r, 0.025, 2))
	sets := performSets(capToday, p.WeightKG, p.Reps, l.spec.Target.Sets, l.spec.Bodyweight)
	l.history = append([][]workout.SetLog{sets}, l.history...)
	return p, sets
}

// performSets returns the working sets for a capacity (e1RM kg, or max reps when bodyweight).
func performSets(capacity, weight float64, goal, sets int, bodyweight bool) []workout.SetLog {
	if sets <= 0 {
		sets = 3
	}
	out := make([]workout.SetLog, 0, sets)
	for i := 0; i < sets; i++ {
		var toFailure float64
		if bodyweight {
			toFailure = capacity * (1 - 0.08*float64(i))
		} else {
			toFailure = 30*(capacity/weight-1) - 0.5*float64(i)
		}
		reps := goal
		if toFailure-float64(goal) < 1 {
			reps = int(math.Max(1, math.Floor(toFailure-0.5)))
		}
		rpe := clamp(math.Round((10-(toFailure-float64(reps)))*2)/2, 6, 10)
		out = append(out, workout.SetLog{Reps: reps, WeightKG: weight, RPE: &rpe})
	}
	return out
}

// pickActiveDays marks which of n days (index 0 = oldest) the user used the app. About missRate of the days
// are skipped, never more than two in a row, and the last `protect` days are always active (a live streak).
func pickActiveDays(n int, missRate float64, protect int, r *rand.Rand) []bool {
	out := make([]bool, n)
	run := 0
	for i := range out {
		miss := i < n-protect && run < 2 && r.Float64() < missRate
		out[i] = !miss
		if miss {
			run++
		} else {
			run = 0
		}
	}
	return out
}

// scaleGrams scales the portion sizes of a day so its energy lands on target: items marked fixed (drinks,
// condiments, supplements) keep their grams, the rest share the correction, limited to 0.6x-1.6x.
// Grams are rounded to 5 g (minimum 5 g).
func scaleGrams(grams, kcalPer100 []float64, fixed []bool, target float64) []float64 {
	var fixedKcal, varKcal float64
	for i, g := range grams {
		k := g * kcalPer100[i] / 100
		if fixed[i] {
			fixedKcal += k
		} else {
			varKcal += k
		}
	}
	f := 1.0
	if varKcal > 0 {
		f = clamp((target-fixedKcal)/varKcal, 0.6, 1.6)
	}
	out := make([]float64, len(grams))
	for i, g := range grams {
		if !fixed[i] {
			g *= f
		}
		out[i] = math.Max(5, roundTo(g, 5))
	}
	return out
}

// skinScore is the slowly improving skin condition (1-5) on day i of n with day-to-day noise.
func skinScore(start, end float64, i, n int, r *rand.Rand) int {
	t := float64(i) / math.Max(1, float64(n-1))
	v := start + (end-start)*t + gauss(r, 0.35, 2)
	return int(clamp(math.Round(v), 1, 5))
}
