package analysis

import (
	"testing"

	"looksmax/internal/llm"
)

func TestComputeThirds(t *testing.T) {
	th, ok := ComputeThirds(100, 300, 500, 700)
	if !ok || th.Upper != 0.33 || th.Middle != 0.33 || th.Lower != 0.34 {
		t.Fatalf("thirds = %+v %v", th, ok)
	}
	if _, ok := ComputeThirds(300, 100, 500, 700); ok {
		t.Fatal("unordered landmarks must fail")
	}
}

func validReview() reviewOut {
	return reviewOut{
		Scores:       Scores{Overall: 6.24, Potential: 7.5, Skin: 6, Jawline: 6, Hair: 7, Grooming: 5, FacialLeanness: 6, Symmetry: 7},
		Summary:      "Good base.",
		Strengths:    []Strength{{"Eyes", "Clear"}},
		Improvements: []Improvement{{Area: "skin", Title: "SPF", Kind: "softmax", Priority: 1}, {Area: "hair", Title: "Cut", Kind: "softmax", Priority: 2}},
		QuickWins:    []string{"Drink water"},
	}
}

func TestValidateReview(t *testing.T) {
	r := validReview()
	if err := ValidateReview(&r); err != nil {
		t.Fatal(err)
	}
	r.Scores.round()
	if r.Scores.Overall != 6.2 {
		t.Fatalf("round = %v", r.Scores.Overall)
	}
	cases := map[string]func(*reviewOut){
		"score range":          func(r *reviewOut) { r.Scores.Skin = 11 },
		"potential < overall":  func(r *reviewOut) { r.Scores.Potential = 5 },
		"bad kind":             func(r *reviewOut) { r.Improvements[0].Kind = "surgery" },
		"bad priority":         func(r *reviewOut) { r.Improvements[0].Priority = 4 },
		"too few improvements": func(r *reviewOut) { r.Improvements = r.Improvements[:1] },
		"slang":                func(r *reviewOut) { r.Summary = "You are mogging most people" },
		"banned advice":        func(r *reviewOut) { r.QuickWins = []string{"You should try bone smashing for a sharper jaw"} },
	}
	for name, mut := range cases {
		r := validReview()
		mut(&r)
		if err := ValidateReview(&r); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestBuildAnnotations(t *testing.T) {
	ph := obsPhoto{PhotoIndex: 0, Landmarks: []obsPoint{
		{"hairline", 500, 100}, {"glabella", 500, 300}, {"nose_base", 500, 500}, {"chin", 500, 700},
		{"cheekbone_left", 300, 400}, {"cheekbone_right", 700, 400},
	}, SkinMarkers: []obsMarker{{Type: "acne", Box: []float64{100, 100, 200, 200}, Note: "small papule"}, {Type: "bogus", Box: []float64{1, 1, 2, 2}}}}
	ann, th := BuildAnnotations(ph, "pixels", 1000, 800)
	if th == nil || th.Upper != 0.33 {
		t.Fatalf("thirds %+v", th)
	}
	var lines, points, boxes int
	for _, a := range ann {
		switch a.Kind {
		case "line":
			lines++
			if a.Coords[1] < 0 || a.Coords[1] > 1 || a.Coords[0] != 0.25 || a.Coords[2] != 0.75 {
				t.Fatalf("line coords %v", a.Coords)
			}
		case "point":
			points++
		case "box":
			boxes++
			if a.Coords[0] != 0.1 || a.Coords[1] != 0.125 {
				t.Fatalf("box coords %v", a.Coords)
			}
		}
	}
	if lines != 4 || points != 6 || boxes != 1 {
		t.Fatalf("lines=%d points=%d boxes=%d", lines, points, boxes)
	}
}

func TestValidateObs(t *testing.T) {
	imgs := []llm.Image{{Width: 1000, Height: 800}}
	o := &obsOut{FaceShape: "oval", Photos: []obsPhoto{{PhotoIndex: 0, Landmarks: []obsPoint{{"hairline", 500, 300}, {"chin", 500, 100}}}}}
	if err := validateObs(o, 1, imgs, "pixels"); err == nil {
		t.Fatal("hairline below chin must fail")
	}
	o = &obsOut{FaceShape: "oval", Photos: []obsPhoto{{PhotoIndex: 0, Landmarks: []obsPoint{{"chin", 500, 900}}}}}
	if err := validateObs(o, 1, imgs, "pixels"); err == nil {
		t.Fatal("outside image must fail")
	}
	if err := validateObs(o, 1, imgs, "normalized_1000"); err != nil {
		t.Fatalf("900 is fine in normalized_1000: %v", err)
	}
}

func TestDelta(t *testing.T) {
	d := Delta(map[string]float64{"overall": 6.2, "skin": 5}, map[string]float64{"overall": 6.9, "skin": 5.5, "hair": 7})
	if d["overall"] != 0.7 || d["skin"] != 0.5 || len(d) != 2 {
		t.Fatalf("delta %v", d)
	}
}
