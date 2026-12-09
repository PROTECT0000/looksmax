// Package vision holds the shared annotation format for interactive photo overlays
// (Food Lens boxes, face thirds lines, skin markers, label highlights).
//
// CONTRACT (Wave 0): Annotation is serialized to the frontend VisionOverlay component as-is.
package vision

type Kind string

const (
	KindBox     Kind = "box"     // Coords: [x1, y1, x2, y2]
	KindPoint   Kind = "point"   // Coords: [x, y]
	KindLine    Kind = "line"    // Coords: [x1, y1, x2, y2]
	KindPolygon Kind = "polygon" // Coords: [x1, y1, x2, y2, ...]
)

// Annotation coordinates are normalized to 0..1 relative to the analysis image (top-left origin).
type Annotation struct {
	ID         string    `json:"id"`
	Kind       Kind      `json:"kind"`
	Label      string    `json:"label"`
	Category   string    `json:"category,omitempty"` // drives overlay color, e.g. food, thirds, acne, conflict
	Coords     []float64 `json:"coords"`
	Confidence float64   `json:"confidence,omitempty"`
	// Payload carries feature-specific data shown in the hover popover (e.g. nutrition for a food item).
	Payload any `json:"payload,omitempty"`
}

// Clamp01 limits v to [0, 1].
func Clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// NormalizePixels converts absolute pixel coordinates of an image of size w x h to normalized 0..1 values.
func NormalizePixels(coords []float64, w, h int) []float64 {
	out := make([]float64, len(coords))
	for i, c := range coords {
		den := float64(w)
		if i%2 == 1 {
			den = float64(h)
		}
		if den <= 0 {
			den = 1
		}
		out[i] = Clamp01(c / den)
	}
	return out
}

// Normalize1000 converts 0..1000 normalized coordinates (used by some OpenAI-compatible vision models).
func Normalize1000(coords []float64) []float64 {
	out := make([]float64, len(coords))
	for i, c := range coords {
		out[i] = Clamp01(c / 1000)
	}
	return out
}
