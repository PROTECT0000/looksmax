package vision

import (
	"reflect"
	"testing"
)

func TestResizedSize(t *testing.T) {
	cases := []struct {
		name         string
		w, h         int
		tier         Tier
		wantW, wantH int
	}{
		{"landscape standard", 1920, 1080, TierStandard, 1456, 819},
		{"portrait standard", 1075, 1520, TierStandard, 924, 1307},
		{"small image untouched", 640, 480, TierStandard, 640, 480},
		{"small image high", 1000, 1000, TierHigh, 1000, 1000},
		{"square standard", 2000, 2000, TierStandard, 1092, 1092},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, h := ResizedSize(c.w, c.h, c.tier)
			if w != c.wantW || h != c.wantH {
				t.Fatalf("ResizedSize(%d,%d) = %dx%d, want %dx%d", c.w, c.h, w, h, c.wantW, c.wantH)
			}
		})
	}
}

func TestResizedSizeAlwaysFits(t *testing.T) {
	for _, tier := range []Tier{TierStandard, TierHigh} {
		for _, sz := range [][2]int{{4032, 3024}, {3024, 4032}, {8000, 500}, {500, 8000}, {2576, 2576}, {6000, 4000}} {
			w, h := ResizedSize(sz[0], sz[1], tier)
			cw, ch := (w+27)/28, (h+27)/28
			if cw*28 > tier.MaxEdge || ch*28 > tier.MaxEdge || cw*ch > tier.MaxTokens {
				t.Fatalf("%s %v -> %dx%d does not fit", tier.Name, sz, w, h)
			}
			if w > sz[0] || h > sz[1] {
				t.Fatalf("%s %v -> %dx%d upscaled", tier.Name, sz, w, h)
			}
		}
	}
}

func TestNormalize(t *testing.T) {
	if got := NormalizePixels([]float64{50, 25, 200, 150}, 200, 100); !reflect.DeepEqual(got, []float64{0.25, 0.25, 1, 1}) {
		t.Fatalf("NormalizePixels = %v", got)
	}
	if got := Normalize1000([]float64{0, 500, 1000, 1200, -5}); !reflect.DeepEqual(got, []float64{0, 0.5, 1, 1, 0}) {
		t.Fatalf("Normalize1000 = %v", got)
	}
	if got := NormalizeBox([]float64{300, 400, 100, 200}, "pixels", 400, 400); !reflect.DeepEqual(got, []float64{0.25, 0.5, 0.75, 1}) {
		t.Fatalf("NormalizeBox reorder = %v", got)
	}
	if got := NormalizeBox([]float64{100, 100, 100, 300}, "pixels", 400, 400); got != nil {
		t.Fatalf("empty box should be nil, got %v", got)
	}
	if got := NormalizeBox([]float64{250, 250, 750, 500}, "normalized_1000", 999, 999); !reflect.DeepEqual(got, []float64{0.25, 0.25, 0.75, 0.5}) {
		t.Fatalf("NormalizeBox 1000 = %v", got)
	}
	if got := PadBox([]float64{0.1, 0.1, 0.5, 0.5}, 0.5); !reflect.DeepEqual(got, []float64{0, 0, 0.7, 0.7}) {
		t.Fatalf("PadBox = %v", got)
	}
}
