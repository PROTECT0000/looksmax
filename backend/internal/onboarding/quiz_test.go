package onboarding

import "testing"

func TestScoreSkin(t *testing.T) {
	a := func(shine, tight, breakouts, sens, flaking, pores int) map[string]int {
		return map[string]int{"shine_midday": shine, "tightness_after_wash": tight, "breakouts": breakouts, "sensitivity": sens, "flaking": flaking, "pores": pores}
	}
	cases := []struct {
		name     string
		answers  map[string]int
		concerns []string
		want     string
	}{
		{"very oily", a(4, 1, 3, 1, 1, 4), nil, "oily"},
		{"very dry", a(1, 4, 1, 2, 3, 1), nil, "dry"},
		{"both high", a(3, 3, 2, 2, 3, 3), nil, "combination"},
		{"oily with mild dryness", a(3, 3, 2, 1, 2, 3), nil, "combination"},
		{"balanced middle", a(3, 3, 1, 1, 2, 2), nil, "combination"},
		{"normal", a(2, 2, 1, 1, 1, 2), nil, "normal"},
		{"sensitive overrides", a(4, 1, 3, 4, 1, 4), nil, "sensitive"},
		{"sensitivity 3 with redness", a(2, 2, 1, 3, 1, 2), []string{"redness"}, "sensitive"},
		{"sensitivity 3 without redness", a(2, 2, 1, 3, 1, 2), []string{"acne"}, "normal"},
	}
	for _, c := range cases {
		got, sc := ScoreSkin(c.answers, c.concerns)
		if got != c.want {
			t.Errorf("%s: got %s (%+v) want %s", c.name, got, sc, c.want)
		}
	}
	_, sc := ScoreSkin(a(4, 1, 3, 1, 1, 4), nil)
	if sc.Oil != 8 || sc.Dryness != 2 || !sc.AcneProne {
		t.Fatalf("scores %+v", sc)
	}
}
