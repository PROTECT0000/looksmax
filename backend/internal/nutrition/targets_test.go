package nutrition

import (
	"math"
	"testing"
)

func TestComputeTargets(t *testing.T) {
	cases := []struct {
		name string
		in   TargetInput
		want Targets
	}{
		{
			// BMR = 700 + 1093.75 - 150 + 5 = 1648.75; TDEE = 2555.6; -20% = 2044.5 -> 2040
			// protein 70*2.0 = 140; fat max(42, 2040*.25/9=56.7) = 57; carbs (2040-560-513)/4 = 241.75 -> 241
			name: "male lose", in: TargetInput{Sex: "male", Age: 30, HeightCM: 175, WeightKG: 70, Activity: "moderate", Goal: "lose"},
			want: Targets{Goal: "lose", BMR: 1649, TDEE: 2556, Calories: 2040, ProteinG: 140, CarbsG: 241, FatG: 57, FiberG: 29, SugarLimitG: 50, SodiumLimitMg: 2000},
		},
		{
			// BMR = 550 + 1000 - 125 - 161 = 1264; TDEE sedentary 1516.8; -20% = 1213.4 -> floor 1200 not hit -> 1210
			name: "female lose near floor", in: TargetInput{Sex: "female", Age: 25, HeightCM: 160, WeightKG: 55, Activity: "sedentary", Goal: "lose"},
			want: Targets{Goal: "lose", BMR: 1264, TDEE: 1517, Calories: 1210, ProteinG: 110, CarbsG: 116, FatG: 34, FiberG: 17, SugarLimitG: 50, SodiumLimitMg: 2000},
		},
		{
			// BMR = 450 + 937.5 - 300 - 161 = 926.5; TDEE 1111.8; -20% = 889 -> 25% cap 833 -> floor 1200
			name: "female floor clamp", in: TargetInput{Sex: "female", Age: 60, HeightCM: 150, WeightKG: 45, Activity: "sedentary", Goal: "lose"},
			want: Targets{Goal: "lose", BMR: 927, TDEE: 1112, Calories: 1200, ProteinG: 90, CarbsG: 135, FatG: 33, FiberG: 17, SugarLimitG: 50, SodiumLimitMg: 2000},
		},
		{
			name: "male gain", in: TargetInput{Sex: "male", Age: 22, HeightCM: 180, WeightKG: 65, Activity: "active", Goal: "gain"},
			// BMR = 650 + 1125 - 110 + 5 = 1670; TDEE 2880.75; +10% = 3168.8 -> 3170
			// protein 65*1.8=117; fat max(39, 88.06)=88; carbs (3170-468-792)/4=477.5 -> 477
			want: Targets{Goal: "gain", BMR: 1670, TDEE: 2881, Calories: 3170, ProteinG: 117, CarbsG: 477, FatG: 88, FiberG: 44, SugarLimitG: 50, SodiumLimitMg: 2000},
		},
		{
			name: "unknown goal falls back to maintain", in: TargetInput{Sex: "male", Age: 40, HeightCM: 170, WeightKG: 80, Activity: "light", Goal: "x"},
			// BMR = 800 + 1062.5 - 200 + 5 = 1667.5; TDEE 2292.8 -> 2290; protein 128; fat max(48, 63.6)=64; carbs (2290-512-576)/4=300.5
			want: Targets{Goal: "maintain", BMR: 1668, TDEE: 2293, Calories: 2290, ProteinG: 128, CarbsG: 300, FatG: 64, FiberG: 32, SugarLimitG: 50, SodiumLimitMg: 2000},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ComputeTargets(c.in)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Fatalf("got %+v\nwant %+v", got, c.want)
			}
		})
	}
}

func TestComputeTargetsInvariants(t *testing.T) {
	for _, sex := range []string{"male", "female"} {
		for _, goal := range Goals {
			for _, w := range []float64{45, 70, 120, 160} {
				in := TargetInput{Sex: sex, Age: 35, HeightCM: 168, WeightKG: w, Activity: "sedentary", Goal: goal}
				got, err := ComputeTargets(in)
				if err != nil {
					t.Fatal(err)
				}
				floor := 1500
				if sex == "female" {
					floor = 1200
				}
				if got.Calories < floor {
					t.Fatalf("%v below floor: %+v", in, got)
				}
				if float64(got.Calories) < float64(got.TDEE)*(1-MaxDeficit)-10 && got.Calories != floor {
					t.Fatalf("%v deficit > 25%%: %+v", in, got)
				}
				ref := ReferenceWeight(w, 168)
				if p := float64(got.ProteinG) / ref; p < ProteinMinPerKg-0.02 || p > ProteinMaxPerKg+0.02 {
					t.Fatalf("%v protein/kg %.2f", in, p)
				}
				if float64(got.FatG) < FatMinPerKg*ref-1 {
					t.Fatalf("%v fat below floor %+v", in, got)
				}
				kcal := 4*got.ProteinG + 4*got.CarbsG + 9*got.FatG
				if math.Abs(float64(kcal-got.Calories)) > 15 && got.CarbsG > 0 {
					t.Fatalf("%v macros %d kcal vs %d", in, kcal, got.Calories)
				}
			}
		}
	}
}

func TestComputeTargetsRejectsIncomplete(t *testing.T) {
	if _, err := ComputeTargets(TargetInput{Sex: "male", Age: 17, HeightCM: 170, WeightKG: 60}); err == nil {
		t.Fatal("minor must be rejected")
	}
	if _, err := ComputeTargets(TargetInput{Sex: "male", Age: 30}); err == nil {
		t.Fatal("missing body data must be rejected")
	}
}

func TestReferenceWeight(t *testing.T) {
	if ReferenceWeight(70, 175) != 70 {
		t.Fatal("normal BMI uses actual weight")
	}
	if got := ReferenceWeight(130, 170); math.Abs(got-72.25) > 1e-9 {
		t.Fatalf("obese reference = %v", got)
	}
}

func TestEMA(t *testing.T) {
	got := EMA([]float64{80, 81, 79, 80}, 0.1)
	want := []float64{80, 80.1, 79.99, 79.991}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-9 {
			t.Fatalf("EMA[%d] = %v want %v", i, got[i], want[i])
		}
	}
	if len(EMA(nil, 0.1)) != 0 {
		t.Fatal("empty")
	}
}

func TestGoalFromProfile(t *testing.T) {
	cases := map[string]string{"lose_fat": "lose", "build muscle": "gain", "recomp": "recomp", "better skin": "maintain", "": "maintain"}
	for in, want := range cases {
		if got := GoalFromProfile(in, nil); got != want {
			t.Errorf("GoalFromProfile(%q) = %q want %q", in, got, want)
		}
	}
}
