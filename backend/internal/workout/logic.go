// Package workout implements the exercise library, program generation and validation, active sessions with
// deterministic load suggestions (double progression), personal records and training history.
package workout

import (
	"fmt"
	"math"
	"strings"

	"github.com/google/uuid"
)

// ---------------------------------------------------------------------------
// Progressive overload (double progression)
// ---------------------------------------------------------------------------

type SetLog struct {
	Reps     int
	WeightKG float64
	RPE      *float64
	IsWarmup bool
}

type Target struct {
	Sets        int     `json:"sets"`
	RepsMin     int     `json:"reps_min"`
	RepsMax     int     `json:"reps_max"`
	RPE         float64 `json:"rpe"`
	RestSeconds int     `json:"rest_seconds"`
}

type Suggestion struct {
	WeightKG float64 `json:"weight_kg"`
	Reps     int     `json:"reps"`
	// Note is a code the client translates: first_session | increase_load | add_reps | repeat | deload.
	Note string `json:"note"`
}

const (
	UpperIncrementKG = 2.5
	LowerIncrementKG = 5.0
	DeloadFactor     = 0.9
)

func working(sets []SetLog) []SetLog {
	var out []SetLog
	for _, s := range sets {
		if !s.IsWarmup {
			out = append(out, s)
		}
	}
	return out
}

// topSets returns the working sets done at the session's heaviest weight.
func topSets(sets []SetLog) (float64, []SetLog) {
	w := working(sets)
	top := 0.0
	for _, s := range w {
		top = math.Max(top, s.WeightKG)
	}
	var out []SetLog
	for _, s := range w {
		if s.WeightKG == top {
			out = append(out, s)
		}
	}
	return top, out
}

func missedBottom(sets []SetLog, repsMin int) bool {
	_, top := topSets(sets)
	for _, s := range top {
		if s.Reps < repsMin {
			return true
		}
	}
	return false
}

// RoundLoad rounds to the nearest 0.5 kg.
func RoundLoad(kg float64) float64 { return math.Round(kg*2) / 2 }

// SuggestLoad applies double progression to the previous sessions of one exercise (most recent first):
//   - all top sets at or above the top of the rep range with RPE <= 8 (missing RPE counts as ok) and at least the
//     target number of sets → add 2.5 kg (upper body) / 5 kg (lower body), or +1 rep for bodyweight work;
//   - top sets below the bottom of the range in each of the last two sessions → deload 10%;
//   - below the bottom once → repeat the weight; otherwise keep the weight and add a rep.
func SuggestLoad(history [][]SetLog, t Target, lower, bodyweight bool) Suggestion {
	if t.RepsMin <= 0 {
		t.RepsMin = 8
	}
	if t.RepsMax < t.RepsMin {
		t.RepsMax = t.RepsMin
	}
	var sessions [][]SetLog
	for _, h := range history {
		if len(working(h)) > 0 {
			sessions = append(sessions, h)
		}
	}
	if len(sessions) == 0 {
		return Suggestion{WeightKG: 0, Reps: t.RepsMin, Note: "first_session"}
	}
	last := sessions[0]
	top, sets := topSets(last)
	bw := bodyweight || top == 0
	if len(sessions) >= 2 && missedBottom(sessions[0], t.RepsMin) && missedBottom(sessions[1], t.RepsMin) {
		return Suggestion{WeightKG: RoundLoad(top * DeloadFactor), Reps: t.RepsMin, Note: "deload"}
	}
	best := 0
	allTop := len(sets) >= max(1, t.Sets)
	for _, s := range sets {
		best = max(best, s.Reps)
		if s.Reps < t.RepsMax || (s.RPE != nil && *s.RPE > 8) {
			allTop = false
		}
	}
	if allTop {
		if bw {
			return Suggestion{WeightKG: top, Reps: best + 1, Note: "add_reps"}
		}
		inc := UpperIncrementKG
		if lower {
			inc = LowerIncrementKG
		}
		return Suggestion{WeightKG: RoundLoad(top + inc), Reps: t.RepsMin, Note: "increase_load"}
	}
	if missedBottom(last, t.RepsMin) {
		return Suggestion{WeightKG: top, Reps: t.RepsMin, Note: "repeat"}
	}
	reps := min(t.RepsMax, max(t.RepsMin, best+1))
	if bw {
		reps = best + 1
	}
	return Suggestion{WeightKG: top, Reps: reps, Note: "add_reps"}
}

// LowerBodyMuscles decide the load increment.
var LowerBodyMuscles = []string{"quads", "hamstrings", "glutes", "calves", "adductors"}

// IsLower reports whether an exercise mainly trains the lower body.
func IsLower(primary []string) bool {
	for _, m := range primary {
		for _, l := range LowerBodyMuscles {
			if m == l {
				return true
			}
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Personal records and energy
// ---------------------------------------------------------------------------

// E1RM is the Epley estimated one-rep max (0 for bodyweight or invalid sets).
func E1RM(weightKG float64, reps int) float64 {
	if weightKG <= 0 || reps <= 0 {
		return 0
	}
	if reps == 1 {
		return weightKG
	}
	return math.Round(weightKG*(1+float64(reps)/30)*10) / 10
}

type PR struct {
	Metric string  `json:"metric"` // e1rm | max_weight | max_reps
	Value  float64 `json:"value"`
}

// DetectPRs returns the metrics a set improves over the current bests (absent best = no record yet).
// e1RM is only computed for 1-12 reps; max_reps is tracked for bodyweight sets.
func DetectPRs(s SetLog, best map[string]float64) []PR {
	if s.IsWarmup || s.Reps <= 0 {
		return nil
	}
	var cands []PR
	if s.WeightKG > 0 {
		if s.Reps <= 12 {
			cands = append(cands, PR{"e1rm", E1RM(s.WeightKG, s.Reps)})
		}
		cands = append(cands, PR{"max_weight", s.WeightKG})
	} else {
		cands = append(cands, PR{"max_reps", float64(s.Reps)})
	}
	var out []PR
	for _, c := range cands {
		if b, ok := best[c.Metric]; !ok || c.Value > b {
			out = append(out, c)
		}
	}
	return out
}

// EstimateKcal = MET × body weight (kg) × hours.
func EstimateKcal(met, weightKG, hours float64) int {
	if met <= 0 || weightKG <= 0 || hours <= 0 {
		return 0
	}
	return int(math.Round(met * weightKG * hours))
}

// ---------------------------------------------------------------------------
// Program validation
// ---------------------------------------------------------------------------

type ProgramExercise struct {
	ExerciseID  uuid.UUID `json:"exercise_id"`
	Sets        int       `json:"sets"`
	RepsMin     int       `json:"reps_min"`
	RepsMax     int       `json:"reps_max"`
	RPE         float64   `json:"rpe"`
	RestSeconds int       `json:"rest_seconds"`
	Notes       string    `json:"notes"`
}

type ProgramDay struct {
	ID        uuid.UUID         `json:"id"`
	DayIndex  int               `json:"day_index"`
	Name      string            `json:"name"`
	Weekday   *int              `json:"weekday,omitempty"`
	Exercises []ProgramExercise `json:"exercises"`
}

// ExerciseInfo is the subset of exercise data the validator needs.
type ExerciseInfo struct {
	ID                uuid.UUID
	Name              string
	Category          string
	Level             string
	Primary           []string
	Secondary         []string
	Equipment         []string
	Tags              []string
	Contraindications []string
	MET               float64
}

// MaxWeeklySets caps weekly hard sets per muscle (primary = 1, secondary = 0.5) by level.
var MaxWeeklySets = map[string]float64{"beginner": 14, "intermediate": 20, "advanced": 24}

type ProgramRules struct {
	DaysPerWeek int
	Level       string
	ParqFlagged bool
	Exercises   map[uuid.UUID]ExerciseInfo
}

func isTimed(category string) bool {
	return category == "cardio" || category == "mobility" || category == "posture" || category == "core"
}

// LowImpactOK reports whether an exercise is allowed when PAR-Q flags are present.
func LowImpactOK(e ExerciseInfo) bool {
	if e.Category == "mobility" || e.Category == "posture" {
		return true
	}
	for _, t := range e.Tags {
		if t == "low_impact" {
			return true
		}
	}
	return false
}

// ValidateProgram enforces structure, safe ranges, weekly volume per muscle by level and PAR-Q restrictions.
func ValidateProgram(days []ProgramDay, r ProgramRules) error {
	if r.DaysPerWeek < 2 || r.DaysPerWeek > 6 {
		return fmt.Errorf("days_per_week must be 2-6")
	}
	if len(days) != r.DaysPerWeek {
		return fmt.Errorf("expected %d training days, got %d", r.DaysPerWeek, len(days))
	}
	maxSets, ok := MaxWeeklySets[r.Level]
	if !ok {
		maxSets = MaxWeeklySets["beginner"]
	}
	idx, wds := map[int]bool{}, map[int]bool{}
	volume := map[string]float64{}
	var problems []string
	for _, d := range days {
		if d.DayIndex < 0 || d.DayIndex >= len(days) || idx[d.DayIndex] {
			return fmt.Errorf("day_index values must be unique 0..%d", len(days)-1)
		}
		idx[d.DayIndex] = true
		if d.Weekday != nil {
			if *d.Weekday < 1 || *d.Weekday > 7 || wds[*d.Weekday] {
				return fmt.Errorf("day %d: weekday must be unique 1-7", d.DayIndex)
			}
			wds[*d.Weekday] = true
		}
		if strings.TrimSpace(d.Name) == "" {
			return fmt.Errorf("day %d: name required", d.DayIndex)
		}
		if len(d.Exercises) < 2 || len(d.Exercises) > 10 {
			return fmt.Errorf("day %d: 2-10 exercises required", d.DayIndex)
		}
		seen := map[uuid.UUID]bool{}
		for _, pe := range d.Exercises {
			e, ok := r.Exercises[pe.ExerciseID]
			if !ok {
				return fmt.Errorf("day %d: unknown exercise %s", d.DayIndex, pe.ExerciseID)
			}
			if seen[pe.ExerciseID] {
				return fmt.Errorf("day %d: %s appears twice", d.DayIndex, e.Name)
			}
			seen[pe.ExerciseID] = true
			maxReps := 30
			if isTimed(e.Category) {
				maxReps = 120 // reps or seconds for holds, mobility and cardio intervals
			}
			switch {
			case pe.Sets < 1 || pe.Sets > 6:
				problems = append(problems, fmt.Sprintf("%s: sets must be 1-6", e.Name))
			case pe.RepsMin < 1 || pe.RepsMax < pe.RepsMin || pe.RepsMax > maxReps:
				problems = append(problems, fmt.Sprintf("%s: reps must satisfy 1 <= reps_min <= reps_max <= %d", e.Name, maxReps))
			case pe.RPE < 5 || pe.RPE > 9.5:
				problems = append(problems, fmt.Sprintf("%s: rpe must be 5-9.5", e.Name))
			case pe.RestSeconds < 15 || pe.RestSeconds > 300:
				problems = append(problems, fmt.Sprintf("%s: rest_seconds must be 15-300", e.Name))
			}
			if r.Level == "beginner" && e.Level == "advanced" {
				problems = append(problems, fmt.Sprintf("%s is too advanced for a beginner", e.Name))
			}
			if r.ParqFlagged {
				if !LowImpactOK(e) {
					problems = append(problems, fmt.Sprintf("%s is not low-impact (PAR-Q flagged)", e.Name))
				}
				if pe.RPE > 7 {
					problems = append(problems, fmt.Sprintf("%s: rpe must be <= 7 (PAR-Q flagged)", e.Name))
				}
			}
			if e.Category == "strength" || e.Category == "core" {
				for _, m := range e.Primary {
					volume[m] += float64(pe.Sets)
				}
				for _, m := range e.Secondary {
					volume[m] += 0.5 * float64(pe.Sets)
				}
			}
		}
	}
	for m, v := range volume {
		if v > maxSets {
			problems = append(problems, fmt.Sprintf("weekly sets for %s = %.1f exceeds %.0f for a %s", m, v, maxSets, r.Level))
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("program issues: %s", strings.Join(problems, "; "))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Equipment and injuries
// ---------------------------------------------------------------------------

// gymEquipment is implied by the "gym" answer.
var gymEquipment = []string{"dumbbells", "barbell", "kettlebell", "bands", "pullup_bar", "bench", "cable", "machine", "cardio_machine", "dip_bars"}

// EquipmentOK reports whether every item the exercise needs is available (empty = bodyweight).
func EquipmentOK(needs, available []string) bool {
	have := map[string]bool{}
	for _, a := range available {
		have[a] = true
		if a == "gym" {
			for _, g := range gymEquipment {
				have[g] = true
			}
		}
	}
	for _, n := range needs {
		if !have[n] {
			return false
		}
	}
	return true
}

var injuryKeywords = []struct {
	code  string
	words []string
}{
	{"shoulder_injury", []string{"shoulder", "rotator", "bahu"}},
	{"lower_back_pain", []string{"back", "lumbar", "spine", "disc", "punggung", "pinggang"}},
	{"knee_pain", []string{"knee", "lutut", "acl", "meniscus"}},
	{"wrist_pain", []string{"wrist", "pergelangan tangan", "carpal"}},
	{"neck_injury", []string{"neck", "leher", "cervical"}},
	{"elbow_pain", []string{"elbow", "siku", "tennis elbow"}},
	{"hip_pain", []string{"hip", "pinggul"}},
	{"ankle_pain", []string{"ankle", "pergelangan kaki"}},
}

// ContraindicationCodes maps free-text injuries and PAR-Q answers to exercise contraindication codes.
func ContraindicationCodes(injuries []string, hypertension, heart bool) []string {
	set := map[string]bool{}
	for _, inj := range injuries {
		l := strings.ToLower(inj)
		for _, k := range injuryKeywords {
			if l == k.code {
				set[k.code] = true
			}
			for _, w := range k.words {
				if strings.Contains(l, w) {
					set[k.code] = true
				}
			}
		}
	}
	if hypertension {
		set["hypertension"] = true
	}
	if heart {
		set["heart_condition"] = true
	}
	var out []string
	for _, k := range injuryKeywords {
		if set[k.code] {
			out = append(out, k.code)
		}
	}
	for _, c := range []string{"hypertension", "heart_condition"} {
		if set[c] {
			out = append(out, c)
		}
	}
	return out
}

// Contraindicated reports whether an exercise lists any of the codes.
func Contraindicated(e ExerciseInfo, codes []string) bool {
	for _, c := range e.Contraindications {
		for _, x := range codes {
			if c == x {
				return true
			}
		}
	}
	return false
}
