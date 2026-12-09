// Package onboarding implements the onboarding wizard (validated per step), the deterministic skin quiz and the
// baseline job that produces the first analysis, targets, plan, hair, skincare and workout program.
package onboarding

import "looksmax/internal/app/kit"

// SkinQuestions are the quiz keys; each answer is 1 (never) .. 4 (very often / very much).
var SkinQuestions = []string{"shine_midday", "tightness_after_wash", "breakouts", "sensitivity", "flaking", "pores"}

// SkinScores are the derived sub-scores.
type SkinScores struct {
	Oil         int  `json:"oil"`         // shine_midday + pores (2..8)
	Dryness     int  `json:"dryness"`     // tightness_after_wash + flaking (2..8)
	Sensitivity int  `json:"sensitivity"` // 1..4
	AcneProne   bool `json:"acne_prone"`  // breakouts >= 3
}

// ScoreSkin classifies skin type deterministically:
//
//  1. sensitive   if sensitivity = 4, or sensitivity = 3 and "redness" is a concern;
//  2. combination if oil >= 6 and dryness >= 6, or one axis >= 6 while the other is exactly 5,
//     or both axes are exactly 5;
//  3. oily        if oil >= 6 (dryness <= 4);
//  4. dry         if dryness >= 6 (oil <= 4);
//  5. normal      otherwise.
//
// oil = shine_midday + pores, dryness = tightness_after_wash + flaking (each 2..8).
func ScoreSkin(answers map[string]int, concerns []string) (string, SkinScores) {
	sc := SkinScores{
		Oil:         answers["shine_midday"] + answers["pores"],
		Dryness:     answers["tightness_after_wash"] + answers["flaking"],
		Sensitivity: answers["sensitivity"],
		AcneProne:   answers["breakouts"] >= 3,
	}
	switch {
	case sc.Sensitivity == 4 || (sc.Sensitivity == 3 && kit.Contains(concerns, "redness")):
		return "sensitive", sc
	case sc.Oil >= 6 && sc.Dryness >= 6,
		sc.Oil >= 6 && sc.Dryness == 5,
		sc.Dryness >= 6 && sc.Oil == 5,
		sc.Oil == 5 && sc.Dryness == 5:
		return "combination", sc
	case sc.Oil >= 6:
		return "oily", sc
	case sc.Dryness >= 6:
		return "dry", sc
	}
	return "normal", sc
}
