package analysis

import "testing"

func TestTierFor(t *testing.T) {
	cases := []struct {
		score float64
		sex   string
		want  string
	}{
		{1.0, "male", "sub3"}, {2.9, "male", "sub3"}, {3.0, "male", "sub5"}, {3.9, "male", "sub5"},
		{4.0, "male", "ltn"}, {4.6, "male", "ltn"}, {4.7, "male", "mtn"}, {5.0, "male", "mtn"}, {5.4, "male", "mtn"},
		{5.5, "male", "htn"}, {6.1, "male", "htn"}, {6.2, "male", "chadlite"}, {6.9, "male", "chadlite"},
		{7.0, "male", "chad"}, {7.9, "male", "chad"}, {8.0, "male", "gigachad"}, {10, "male", "gigachad"},
		{5.0, "female", "mtb"}, {6.5, "female", "stacylite"}, {7.2, "female", "stacy"}, {8.4, "female", "gigastacy"},
		{0.5, "", "sub3"},
	}
	for _, c := range cases {
		if got := TierFor(c.score, c.sex); got.Code != c.want {
			t.Errorf("TierFor(%v, %q) = %s, want %s", c.score, c.sex, got.Code, c.want)
		}
	}
}

func TestLadderContiguous(t *testing.T) {
	l := Ladder("male")
	if len(l) != 8 || l[0].Min != 1 || l[len(l)-1].Max != 10 {
		t.Fatalf("bad ladder ends: %+v", l)
	}
	for i := 1; i < len(l); i++ {
		if d := l[i].Min - l[i-1].Max; d < 0.09 || d > 0.11 {
			t.Errorf("gap between %s and %s: %v", l[i-1].Code, l[i].Code, d)
		}
		if l[i].Rank != i+1 {
			t.Errorf("rank of %s = %d", l[i].Code, l[i].Rank)
		}
	}
}
