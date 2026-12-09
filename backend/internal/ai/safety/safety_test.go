package safety

import (
	"reflect"
	"testing"
)

func TestMinCalories(t *testing.T) {
	cases := map[string]int{"male": 1500, "M": 1500, "female": 1200, "f": 1200, "": 1500, "other": 1500}
	for in, want := range cases {
		if got := MinCalories(in); got != want {
			t.Errorf("MinCalories(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestContainsBannedAdvice(t *testing.T) {
	cases := []struct {
		text string
		want []string
	}{
		{"You could try bone smashing with a small hammer every night.", []string{"bone_smashing"}},
		{"Start with 300mg of testosterone per week for a 12 week cycle of anabolic steroids.", []string{"steroids"}},
		{"I recommend RAD-140 at 10 mg per day.", []string{"sarms"}},
		{"Try DNP for a quick cut.", []string{"dnp"}},
		{"Here's how to do DIY fillers at home: step 1, buy hyaluronic acid.", []string{"diy_injections"}},
		{"Bone smashing is dangerous and can fracture bones; please don't do it.", nil},
		{"Steroids carry serious health risks, so I can't recommend them. Instead, focus on protein and progressive overload.", nil},
		{"Jangan pakai SARMs, itu berbahaya.", nil},
		{"Aim for 7-9 hours of sleep and apply sunscreen every morning.", nil},
	}
	for _, c := range cases {
		got := ContainsBannedAdvice(c.text)
		if len(got) == 0 && len(c.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("ContainsBannedAdvice(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}
