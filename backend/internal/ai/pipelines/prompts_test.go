package pipelines_test

import (
	"strings"
	"testing"

	"looksmax/internal/ai/prompts"
	"looksmax/internal/nutrition"
)

// Every domain prompt must render with exactly the data its caller passes (templates use missingkey=error),
// include the safety partial and ask for the user's language.
func TestDomainPromptsRender(t *testing.T) {
	base := func(extra map[string]any) map[string]any {
		m := map[string]any{"Locale": "id"}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	vision := map[string]any{"Coords": "pixels", "Width": 1000, "Height": 800, "MaxItems": 20}
	cases := map[string]map[string]any{
		"face_quality":            base(nil),
		"face_observe":            base(map[string]any{"Coords": "normalized_1000"}),
		"face_review":             base(map[string]any{"Profile": "p", "FaceShape": "oval", "Hairstyles": "a", "Products": "b"}),
		"food_detect":             base(vision),
		"food_detect_region":      base(vision),
		"food_parse_text":         base(nil),
		"product_scan":            base(map[string]any{"Coords": "pixels", "Width": 1, "Height": 1, "SkinType": "oily", "Concerns": "acne"}),
		"hair_recommend":          base(map[string]any{"Profile": "p", "FaceShape": "", "Texture": "wavy", "Length": "short", "Density": "thick", "Concerns": "", "Minutes": 20}),
		"skincare_routine":        base(map[string]any{"Profile": "p", "SkinType": "dry", "Concerns": "", "Budget": "low", "Minutes": 10}),
		"plan_builder":            base(map[string]any{"Profile": "p", "Minutes": 20, "Targets": "2000 kcal"}),
		"meal_planner":            base(map[string]any{"Profile": "p", "Targets": nutrition.Targets{Calories: 2000, Goal: "lose"}, "Budget": "low", "Halal": true, "Vegetarian": false, "Allergies": ""}),
		"workout_builder":         base(map[string]any{"Profile": "p", "Goal": "v_taper", "DaysPerWeek": 3, "Level": "beginner", "SessionMinutes": 45, "ParqFlagged": false, "MaxWeeklySets": 14.0}),
		"memory_extract":          base(map[string]any{"Known": "- goal: x"}),
		"plan_builder_agent":      base(nil),
		"workout_builder_agent":   base(nil),
		"meal_planner_agent":      base(nil),
		"analysis_reviewer_agent": base(nil),
		"food_logger_agent":       base(nil),
	}
	for name, data := range cases {
		text, version, err := prompts.Render(name, data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !strings.HasPrefix(version, name+"@v") {
			t.Errorf("%s: version %q", name, version)
		}
		if !strings.Contains(text, "Safety rules") || !strings.Contains(text, "Indonesian") {
			t.Errorf("%s: missing safety partial or output language", name)
		}
		if strings.Contains(text, "<no value>") {
			t.Errorf("%s: unresolved value", name)
		}
	}
}
