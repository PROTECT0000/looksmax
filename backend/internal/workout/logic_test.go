package workout

import (
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func rpe(v float64) *float64 { return &v }

func sets(weight float64, reps ...int) []SetLog {
	var out []SetLog
	for _, r := range reps {
		out = append(out, SetLog{Reps: r, WeightKG: weight})
	}
	return out
}

func TestSuggestLoad(t *testing.T) {
	tgt := Target{Sets: 3, RepsMin: 8, RepsMax: 12}
	cases := []struct {
		name      string
		hist      [][]SetLog
		lower, bw bool
		want      Suggestion
	}{
		{"no history", nil, false, false, Suggestion{0, 8, "first_session"}},
		{"hit top upper", [][]SetLog{sets(40, 12, 12, 12)}, false, false, Suggestion{42.5, 8, "increase_load"}},
		{"hit top lower", [][]SetLog{sets(100, 12, 13, 12)}, true, false, Suggestion{105, 8, "increase_load"}},
		{"hit top but rpe 9", [][]SetLog{{{Reps: 12, WeightKG: 40, RPE: rpe(9)}, {Reps: 12, WeightKG: 40}, {Reps: 12, WeightKG: 40}}}, false, false, Suggestion{40, 12, "add_reps"}},
		{"too few sets", [][]SetLog{sets(40, 12, 12)}, false, false, Suggestion{40, 12, "add_reps"}},
		{"mid range adds a rep", [][]SetLog{sets(40, 10, 9, 9)}, false, false, Suggestion{40, 11, "add_reps"}},
		{"missed bottom once repeats", [][]SetLog{sets(40, 8, 7, 6), sets(40, 9, 9, 8)}, false, false, Suggestion{40, 8, "repeat"}},
		{"missed bottom twice deloads", [][]SetLog{sets(50, 7, 6, 6), sets(50, 8, 7, 6)}, false, false, Suggestion{45, 8, "deload"}},
		{"deload rounds to 0.5", [][]SetLog{sets(42.5, 6, 6, 6), sets(42.5, 7, 6, 5)}, false, false, Suggestion{38.5, 8, "deload"}},
		{"bodyweight progression", [][]SetLog{sets(0, 12, 12, 12)}, false, true, Suggestion{0, 13, "add_reps"}},
		{"warmups ignored", [][]SetLog{append([]SetLog{{Reps: 5, WeightKG: 60, IsWarmup: true}}, sets(40, 12, 12, 12)...)}, false, false, Suggestion{42.5, 8, "increase_load"}},
		{"only top weight sets count", [][]SetLog{append(sets(30, 6), sets(40, 12, 12, 12)...)}, false, false, Suggestion{42.5, 8, "increase_load"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := SuggestLoad(c.hist, tgt, c.lower, c.bw); got != c.want {
				t.Fatalf("got %+v want %+v", got, c.want)
			}
		})
	}
}

func TestE1RMAndPRs(t *testing.T) {
	if E1RM(100, 1) != 100 || E1RM(100, 10) != 133.3 || E1RM(0, 10) != 0 || E1RM(80, 0) != 0 {
		t.Fatal("e1rm")
	}
	got := DetectPRs(SetLog{Reps: 5, WeightKG: 100}, map[string]float64{"e1rm": 110, "max_weight": 105})
	if !reflect.DeepEqual(got, []PR{{"e1rm", 116.7}}) {
		t.Fatalf("PRs = %+v", got)
	}
	if got := DetectPRs(SetLog{Reps: 20, WeightKG: 0}, map[string]float64{"max_reps": 15}); !reflect.DeepEqual(got, []PR{{"max_reps", 20}}) {
		t.Fatalf("bodyweight PR = %+v", got)
	}
	if got := DetectPRs(SetLog{Reps: 15, WeightKG: 50}, map[string]float64{}); !reflect.DeepEqual(got, []PR{{"max_weight", 50}}) {
		t.Fatalf("high-rep set has no e1rm: %+v", got)
	}
	if DetectPRs(SetLog{Reps: 5, WeightKG: 200, IsWarmup: true}, nil) != nil {
		t.Fatal("warmups never PR")
	}
}

func TestEstimateKcal(t *testing.T) {
	if EstimateKcal(5, 70, 1) != 350 || EstimateKcal(3.5, 80, 0.75) != 210 || EstimateKcal(0, 70, 1) != 0 {
		t.Fatal("kcal")
	}
}

func TestValidateProgram(t *testing.T) {
	bench := ExerciseInfo{ID: uuid.New(), Name: "Bench press", Category: "strength", Level: "intermediate", Primary: []string{"chest"}, Secondary: []string{"triceps"}}
	row := ExerciseInfo{ID: uuid.New(), Name: "Row", Category: "strength", Level: "beginner", Primary: []string{"lats"}}
	snatch := ExerciseInfo{ID: uuid.New(), Name: "Snatch", Category: "strength", Level: "advanced", Primary: []string{"full_body"}}
	walk := ExerciseInfo{ID: uuid.New(), Name: "Walk", Category: "cardio", Level: "beginner", Tags: []string{"low_impact"}}
	mob := ExerciseInfo{ID: uuid.New(), Name: "Cat-cow", Category: "mobility", Level: "beginner"}
	lib := map[uuid.UUID]ExerciseInfo{bench.ID: bench, row.ID: row, snatch.ID: snatch, walk.ID: walk, mob.ID: mob}
	pe := func(e ExerciseInfo, sets int) ProgramExercise {
		return ProgramExercise{ExerciseID: e.ID, Sets: sets, RepsMin: 8, RepsMax: 12, RPE: 7, RestSeconds: 90}
	}
	day := func(i int, ex ...ProgramExercise) ProgramDay {
		return ProgramDay{DayIndex: i, Name: "Day", Exercises: ex}
	}
	rules := ProgramRules{DaysPerWeek: 2, Level: "beginner", Exercises: lib}

	ok := []ProgramDay{day(0, pe(bench, 3), pe(row, 3)), day(1, pe(bench, 3), pe(row, 3))}
	if err := ValidateProgram(ok, rules); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		days []ProgramDay
		r    ProgramRules
		want string
	}{
		{"wrong day count", ok[:1], rules, "expected 2"},
		{"too much volume", []ProgramDay{day(0, pe(bench, 6), pe(row, 3)), day(1, pe(bench, 6), pe(row, 3)), day(2, pe(bench, 6), pe(row, 3))},
			ProgramRules{DaysPerWeek: 3, Level: "beginner", Exercises: lib}, "weekly sets for chest"},
		{"advanced exercise for beginner", []ProgramDay{day(0, pe(snatch, 3), pe(row, 3)), day(1, pe(bench, 3), pe(row, 3))}, rules, "too advanced"},
		{"parq requires low impact", ok, ProgramRules{DaysPerWeek: 2, Level: "beginner", ParqFlagged: true, Exercises: lib}, "not low-impact"},
		{"duplicate exercise", []ProgramDay{day(0, pe(row, 3), pe(row, 3)), day(1, pe(bench, 3), pe(row, 3))}, rules, "appears twice"},
		{"bad reps", []ProgramDay{day(0, ProgramExercise{ExerciseID: row.ID, Sets: 3, RepsMin: 12, RepsMax: 8, RPE: 7, RestSeconds: 60}, pe(bench, 3)), day(1, pe(bench, 3), pe(row, 3))}, rules, "reps must satisfy"},
		{"duplicate day index", []ProgramDay{day(0, pe(bench, 3), pe(row, 3)), day(0, pe(bench, 3), pe(row, 3))}, rules, "unique"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateProgram(c.days, c.r)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
	parqOK := []ProgramDay{day(0, pe(walk, 1), pe(mob, 2)), day(1, pe(walk, 1), pe(mob, 2))}
	if err := ValidateProgram(parqOK, ProgramRules{DaysPerWeek: 2, Level: "beginner", ParqFlagged: true, Exercises: lib}); err != nil {
		t.Fatal(err)
	}
}

func TestEquipmentAndInjuries(t *testing.T) {
	if !EquipmentOK(nil, nil) || !EquipmentOK([]string{"cable"}, []string{"gym"}) || EquipmentOK([]string{"barbell"}, []string{"dumbbells"}) {
		t.Fatal("equipment")
	}
	if !EquipmentOK([]string{"pullup_bar", "bands"}, []string{"bands", "pullup_bar"}) {
		t.Fatal("multiple items")
	}
	got := ContraindicationCodes([]string{"Old knee injury", "lower back pain", "sakit bahu"}, true, false)
	want := []string{"shoulder_injury", "lower_back_pain", "knee_pain", "hypertension"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("codes = %v", got)
	}
}

func TestApplyChanges(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	day := ProgramDay{ID: uuid.New(), Name: "A", Exercises: []ProgramExercise{{ExerciseID: a, Sets: 3}, {ExerciseID: b, Sets: 3}}}
	sets := 2
	got, err := ApplyChanges([]ProgramDay{day}, []ChangeOp{
		{Op: "swap", DayID: day.ID.String(), ExerciseID: a.String(), ToExerciseID: c.String()},
		{Op: "update", DayID: day.ID.String(), ExerciseID: b.String(), Sets: &sets},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Exercises[0].ExerciseID != c || got[0].Exercises[1].Sets != 2 || day.Exercises[0].ExerciseID != a {
		t.Fatalf("apply = %+v (original must be untouched)", got)
	}
	if _, err := ApplyChanges([]ProgramDay{day}, []ChangeOp{{Op: "remove", DayID: day.ID.String(), ExerciseID: c.String()}}); err == nil {
		t.Fatal("removing a missing exercise must fail")
	}
	got, _ = ApplyChanges([]ProgramDay{day}, []ChangeOp{{Op: "add", DayID: day.ID.String(), ExerciseID: c.String()}})
	if len(got[0].Exercises) != 3 {
		t.Fatal("add")
	}
}
