package vision

import "math"

// Tier describes the image limits of a vision model family. Images that fit are not resized again by the
// provider, so pixel coordinates returned by the model map 1:1 onto the image we sent.
type Tier struct {
	Name        string
	MaxEdge     int // max long edge in pixels (after rounding up to 28 px patches)
	MaxTokens   int // max visual tokens = ceil(w/28) * ceil(h/28)
	PatchPixels int
}

var (
	// TierHigh matches Claude 4.7+ high-resolution vision.
	TierHigh = Tier{Name: "high", MaxEdge: 2576, MaxTokens: 4784, PatchPixels: 28}
	// TierStandard matches earlier Claude models and is a safe default for other providers.
	TierStandard = Tier{Name: "standard", MaxEdge: 1568, MaxTokens: 1568, PatchPixels: 28}
)

// TierByName returns the tier for "high" or "standard" (default high).
func TierByName(name string) Tier {
	if name == "standard" {
		return TierStandard
	}
	return TierHigh
}

// ResizedSize returns the largest size with the same aspect ratio that fits the tier limits.
// It is a port of the reference algorithm: binary search on width, Python-style round-half-even height.
func ResizedSize(w, h int, t Tier) (int, int) {
	if w <= 0 || h <= 0 {
		return w, h
	}
	patch := t.PatchPixels
	if patch <= 0 {
		patch = 28
	}
	ceilDiv := func(a int) int { return (a + patch - 1) / patch }
	fits := func(w, h int) bool {
		return ceilDiv(w)*patch <= t.MaxEdge && ceilDiv(h)*patch <= t.MaxEdge && ceilDiv(w)*ceilDiv(h) <= t.MaxTokens
	}
	if fits(w, h) {
		return w, h
	}
	if h > w {
		rh, rw := ResizedSize(h, w, t)
		return rw, rh
	}
	aspect := float64(w) / float64(h)
	heightFor := func(width int) int {
		v := int(math.RoundToEven(float64(width) / aspect))
		if v < 1 {
			v = 1
		}
		return v
	}
	lo, hi := 1, w
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if fits(mid, heightFor(mid)) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo, heightFor(lo)
}

// NormalizeCoords converts model coordinates to normalized 0..1 values. mode is "pixels" (absolute pixels of a
// w x h image) or "normalized_1000" (0..1000 on both axes).
func NormalizeCoords(coords []float64, mode string, w, h int) []float64 {
	if mode == "normalized_1000" {
		return Normalize1000(coords)
	}
	return NormalizePixels(coords, w, h)
}

// NormalizeBox normalizes a [x1,y1,x2,y2] box and orders its corners. It returns nil for malformed or empty boxes.
func NormalizeBox(box []float64, mode string, w, h int) []float64 {
	if len(box) != 4 {
		return nil
	}
	n := NormalizeCoords(box, mode, w, h)
	x1, x2 := math.Min(n[0], n[2]), math.Max(n[0], n[2])
	y1, y2 := math.Min(n[1], n[3]), math.Max(n[1], n[3])
	if x2-x1 <= 0.001 || y2-y1 <= 0.001 {
		return nil
	}
	return []float64{round4(x1), round4(y1), round4(x2), round4(y2)}
}

// ValidBox reports whether b is a normalized [x1,y1,x2,y2] box with positive area.
func ValidBox(b []float64) bool {
	if len(b) != 4 {
		return false
	}
	for _, v := range b {
		if v < 0 || v > 1 || math.IsNaN(v) {
			return false
		}
	}
	return b[2] > b[0] && b[3] > b[1]
}

// PadBox grows a normalized box by pad (fraction of its size) on each side, clamped to the image.
func PadBox(b []float64, pad float64) []float64 {
	w, h := b[2]-b[0], b[3]-b[1]
	return []float64{Clamp01(b[0] - w*pad), Clamp01(b[1] - h*pad), Clamp01(b[2] + w*pad), Clamp01(b[3] + h*pad)}
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
