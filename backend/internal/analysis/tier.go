package analysis

// Looksmaxxing-style tiers derived deterministically from the honest 1-10 overall score
// (5.0 = median adult of the same sex). The model never picks the tier; Go does, so it is consistent.
// The demeaning bottom label used in that community ("subhuman") is deliberately not used.

// Tier is one rung of the ladder.
type Tier struct {
	Code  string  `json:"code"`  // stable key, e.g. "mtn"
	Label string  `json:"label"` // display label, e.g. "MTN"
	Rank  int     `json:"rank"`  // 1 (lowest) .. 8 (highest)
	Min   float64 `json:"min"`   // inclusive lower bound of the overall score
	Max   float64 `json:"max"`   // inclusive upper bound (one decimal)
}

// TierInfo is stored on the report: current tier, tier at the realistic potential, and the full ladder.
type TierInfo struct {
	Current   Tier   `json:"current"`
	Potential Tier   `json:"potential"`
	Ladder    []Tier `json:"ladder"`
}

var tierBounds = []struct{ min, max float64 }{
	{1.0, 2.9}, {3.0, 3.9}, {4.0, 4.6}, {4.7, 5.4}, {5.5, 6.1}, {6.2, 6.9}, {7.0, 7.9}, {8.0, 10.0},
}

var (
	maleTiers   = [][2]string{{"sub3", "Sub3"}, {"sub5", "Sub5"}, {"ltn", "LTN"}, {"mtn", "MTN"}, {"htn", "HTN"}, {"chadlite", "Chadlite"}, {"chad", "Chad"}, {"gigachad", "Gigachad"}}
	femaleTiers = [][2]string{{"sub3", "Sub3"}, {"sub5", "Sub5"}, {"ltb", "LTB"}, {"mtb", "MTB"}, {"htb", "HTB"}, {"stacylite", "Stacylite"}, {"stacy", "Stacy"}, {"gigastacy", "Gigastacy"}}
)

// Ladder returns the tiers for a sex ("female" uses the Becky/Stacy names; anything else the male names).
func Ladder(sex string) []Tier {
	names := maleTiers
	if sex == "female" {
		names = femaleTiers
	}
	out := make([]Tier, len(names))
	for i, n := range names {
		out[i] = Tier{Code: n[0], Label: n[1], Rank: i + 1, Min: tierBounds[i].min, Max: tierBounds[i].max}
	}
	return out
}

// TierFor maps an overall score (rounded to one decimal) to its tier.
func TierFor(score float64, sex string) Tier {
	ladder := Ladder(sex)
	for i := len(ladder) - 1; i >= 0; i-- {
		if score >= ladder[i].Min-1e-9 {
			return ladder[i]
		}
	}
	return ladder[0]
}

// BuildTierInfo computes the stored tier block from the scores.
func BuildTierInfo(s Scores, sex string) TierInfo {
	return TierInfo{Current: TierFor(s.Overall, sex), Potential: TierFor(s.Potential, sex), Ladder: Ladder(sex)}
}
