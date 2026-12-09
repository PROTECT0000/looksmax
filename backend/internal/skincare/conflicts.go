// Package skincare implements routines, the deterministic ingredient conflict checker, the product scanner,
// product search / dupe finder and skin logs.
package skincare

import (
	"regexp"
	"sort"
	"strings"
)

// Class is a functional ingredient class used by the conflict rules.
type Class string

const (
	Retinoid        Class = "retinoid"
	AHA             Class = "aha"
	BHA             Class = "bha"
	PHA             Class = "pha"
	BenzoylPeroxide Class = "benzoyl_peroxide"
	VitaminC        Class = "vitamin_c_laa" // pure L-ascorbic acid (low pH, unstable)
	CopperPeptide   Class = "copper_peptide"
	PhysicalScrub   Class = "physical_scrub"
	Sulfur          Class = "sulfur"
	AzelaicAcid     Class = "azelaic_acid"
)

// synonyms maps common names / abbreviations to a canonical ingredient name.
var synonyms = map[string]string{
	"bpo":                "benzoyl peroxide",
	"vitamin c":          "ascorbic acid",
	"vit c":              "ascorbic acid",
	"l ascorbic acid":    "ascorbic acid",
	"laa":                "ascorbic acid",
	"aha":                "glycolic acid",
	"bha":                "salicylic acid",
	"pha":                "gluconolactone",
	"retin a":            "tretinoin",
	"retinoic acid":      "tretinoin",
	"retinaldehyde":      "retinal",
	"vitamin a":          "retinol",
	"ghk cu":             "copper tripeptide 1",
	"copper peptides":    "copper tripeptide 1",
	"copper peptide":     "copper tripeptide 1",
	"niacinamide":        "niacinamide",
	"vitamin b3":         "niacinamide",
	"sulphur":            "sulfur",
	"hyaluronic acid":    "hyaluronic acid",
	"sodium hyaluronate": "hyaluronic acid",
	"beta hydroxy acid":  "salicylic acid",
	"alpha hydroxy acid": "glycolic acid",
	"physical scrub":     "physical scrub",
	"scrub":              "physical scrub",
	"walnut scrub":       "physical scrub",
}

var (
	percentRe = regexp.MustCompile(`\d+([.,]\d+)?\s*%`)
	nonWordRe = regexp.MustCompile(`[^a-z0-9]+`)
)

// Normalize lowercases an ingredient, strips concentrations and punctuation and applies synonyms.
func Normalize(ing string) string {
	s := strings.ToLower(ing)
	s = percentRe.ReplaceAllString(s, " ")
	s = nonWordRe.ReplaceAllString(s, " ")
	s = strings.Join(strings.Fields(s), " ")
	if c, ok := synonyms[s]; ok {
		return c
	}
	return s
}

type classPattern struct {
	class Class
	re    *regexp.Regexp
}

var classPatterns = []classPattern{
	{Retinoid, regexp.MustCompile(`\b(retinol|retinal|retinaldehyde|adapalene|tretinoin|tazarotene|trifarotene|retinyl \w+|hydroxypinacolone retinoate|retinoid)\b`)},
	{AHA, regexp.MustCompile(`\b(glycolic|lactic|mandelic|malic|tartaric) acid\b`)},
	{BHA, regexp.MustCompile(`\b(salicylic acid|betaine salicylate|willow bark)\b`)},
	{PHA, regexp.MustCompile(`\b(gluconolactone|lactobionic acid|polyhydroxy acid)\b`)},
	{BenzoylPeroxide, regexp.MustCompile(`\bbenzoyl peroxide\b`)},
	{VitaminC, regexp.MustCompile(`^(l )?ascorbic acid$`)},
	{CopperPeptide, regexp.MustCompile(`\bcopper (tripeptide|peptide)`)},
	{PhysicalScrub, regexp.MustCompile(`\b(shell powder|kernel powder|seed powder|pumice|microbeads?|jojoba beads|jojoba esters|physical scrub|scrub particles|perlite)\b`)},
	{Sulfur, regexp.MustCompile(`\bsulfur\b`)},
	{AzelaicAcid, regexp.MustCompile(`\b(azelaic acid|potassium azeloyl diglycinate)\b`)},
}

// Classify returns the canonical name and classes of an ingredient.
func Classify(ing string) (string, []Class) {
	n := Normalize(ing)
	var classes []Class
	for _, p := range classPatterns {
		if p.re.MatchString(n) {
			classes = append(classes, p.class)
		}
	}
	return n, classes
}

// Rule is one conflict rule between two classes.
type Rule struct {
	ID       string
	A, B     Class
	Severity string // high | medium | low
	Reason   string
	Advice   string
	// Skip excludes specific ingredient pairs (canonical names of the A and B ingredients).
	Skip func(a, b string) bool
}

// Rules is the conflict table. Pairs are only checked across different products/steps: ingredients
// formulated together in one product are assumed to be stabilised by the manufacturer.
var Rules = []Rule{
	{ID: "retinoid_aha", A: Retinoid, B: AHA, Severity: "high",
		Reason: "Retinoids and AHAs both increase cell turnover; layering them commonly causes irritation, peeling and barrier damage.",
		Advice: "Use them on alternate nights, or AHA in a separate routine from the retinoid."},
	{ID: "retinoid_bha", A: Retinoid, B: BHA, Severity: "high",
		Reason: "Retinoid plus salicylic acid in the same routine is very drying and irritating for most skin.",
		Advice: "Alternate nights, or use the BHA in the morning and the retinoid at night if your skin tolerates it."},
	{ID: "retinoid_bpo", A: Retinoid, B: BenzoylPeroxide, Severity: "high",
		Reason: "Benzoyl peroxide oxidizes and deactivates retinol and tretinoin, and the combination is irritating.",
		Advice: "Use benzoyl peroxide in the morning and the retinoid at night. (Adapalene is stable with benzoyl peroxide.)",
		Skip:   func(a, b string) bool { return strings.Contains(a, "adapalene") }},
	{ID: "retinoid_retinoid", A: Retinoid, B: Retinoid, Severity: "high",
		Reason: "Stacking two retinoid products increases irritation without extra benefit.",
		Advice: "Pick one retinoid product and use it consistently."},
	{ID: "retinoid_scrub", A: Retinoid, B: PhysicalScrub, Severity: "high",
		Reason: "Retinoid-sensitised skin is easily damaged by abrasive scrubs.",
		Advice: "Skip physical scrubs while using a retinoid; let the retinoid do the resurfacing."},
	{ID: "acid_scrub_aha", A: AHA, B: PhysicalScrub, Severity: "high",
		Reason: "Chemical plus physical exfoliation in one routine over-exfoliates and damages the skin barrier.",
		Advice: "Choose one exfoliation method per routine, at most 2-3 times a week."},
	{ID: "acid_scrub_bha", A: BHA, B: PhysicalScrub, Severity: "high",
		Reason: "Chemical plus physical exfoliation in one routine over-exfoliates and damages the skin barrier.",
		Advice: "Choose one exfoliation method per routine, at most 2-3 times a week."},
	{ID: "multiple_exfoliants_aha_bha", A: AHA, B: BHA, Severity: "medium",
		Reason: "Layering separate AHA and BHA products stacks strong exfoliants and often causes redness and sensitivity.",
		Advice: "Alternate days, or use a single product that combines them at balanced strengths."},
	{ID: "multiple_exfoliants_aha", A: AHA, B: AHA, Severity: "medium",
		Reason: "Two separate AHA products double the exfoliation load.",
		Advice: "Keep one AHA product in the routine."},
	{ID: "multiple_exfoliants_bha", A: BHA, B: BHA, Severity: "medium",
		Reason: "Two separate salicylic acid products double the exfoliation load and dry the skin.",
		Advice: "Keep one BHA product in the routine."},
	{ID: "bpo_aha", A: BenzoylPeroxide, B: AHA, Severity: "medium",
		Reason: "Benzoyl peroxide with acid exfoliants is very drying and irritating.",
		Advice: "Use them at different times of day or on different days."},
	{ID: "bpo_bha", A: BenzoylPeroxide, B: BHA, Severity: "medium",
		Reason: "Benzoyl peroxide with salicylic acid in one routine often over-dries the skin.",
		Advice: "Use one in the morning and the other at night, or alternate days."},
	{ID: "vitc_bpo", A: VitaminC, B: BenzoylPeroxide, Severity: "medium",
		Reason: "Benzoyl peroxide oxidizes L-ascorbic acid, making the vitamin C ineffective.",
		Advice: "Use vitamin C in the morning and benzoyl peroxide at night (or vice versa)."},
	{ID: "copper_aha", A: CopperPeptide, B: AHA, Severity: "medium",
		Reason: "Direct acids at low pH can break down copper peptides and reduce their effect.",
		Advice: "Use copper peptides in a different routine from acid exfoliants."},
	{ID: "copper_bha", A: CopperPeptide, B: BHA, Severity: "medium",
		Reason: "Direct acids at low pH can break down copper peptides and reduce their effect.",
		Advice: "Use copper peptides in a different routine from acid exfoliants."},
	{ID: "copper_vitc", A: CopperPeptide, B: VitaminC, Severity: "medium",
		Reason: "L-ascorbic acid and copper peptides can destabilise each other.",
		Advice: "Vitamin C in the morning, copper peptides at night."},
	{ID: "sulfur_retinoid", A: Sulfur, B: Retinoid, Severity: "medium",
		Reason: "Sulfur treatments plus retinoids are strongly drying.",
		Advice: "Spot-treat with sulfur on nights you skip the retinoid."},
	{ID: "retinoid_vitc", A: Retinoid, B: VitaminC, Severity: "low",
		Reason: "Low-pH vitamin C and retinoids together can sting sensitive skin.",
		Advice: "Vitamin C in the morning, retinoid at night works best."},
	{ID: "retinoid_pha", A: Retinoid, B: PHA, Severity: "low",
		Reason: "PHAs are gentle, but adding them to a retinoid routine can still irritate sensitive skin.",
		Advice: "Introduce slowly and watch for irritation."},
	{ID: "azelaic_acid_exfoliant", A: AzelaicAcid, B: AHA, Severity: "low",
		Reason: "Azelaic acid with AHAs may sting or redden sensitive skin.",
		Advice: "Apply at different times if you notice irritation."},
	{ID: "azelaic_bha", A: AzelaicAcid, B: BHA, Severity: "low",
		Reason: "Azelaic acid with salicylic acid may sting or redden sensitive skin.",
		Advice: "Apply at different times if you notice irritation."},
}

// Source is a product, routine step or loose ingredient that is applied together with the others.
type Source struct {
	Label       string   // shown in conflicts (product name or ingredient)
	Ingredients []string // INCI list or single ingredient
}

type Conflict struct {
	A        string `json:"a"`
	B        string `json:"b"`
	Severity string `json:"severity"`
	Reason   string `json:"reason"`
	Advice   string `json:"advice"`
	Rule     string `json:"rule"`
	// Ingredients are the canonical ingredient names that triggered the rule (a, b).
	Ingredients [2]string `json:"ingredients"`
}

type classified struct {
	name    string
	classes []Class
}

func classifyAll(ings []string) []classified {
	var out []classified
	for _, ing := range ings {
		if n, cs := Classify(ing); len(cs) > 0 {
			out = append(out, classified{n, cs})
		}
	}
	return out
}

var severityRank = map[string]int{"high": 0, "medium": 1, "low": 2}

// Check finds conflicts between every pair of different sources.
func Check(sources []Source) []Conflict {
	cls := make([][]classified, len(sources))
	for i, s := range sources {
		cls[i] = classifyAll(s.Ingredients)
	}
	seen := map[string]bool{}
	out := []Conflict{}
	for i := 0; i < len(sources); i++ {
		for j := i + 1; j < len(sources); j++ {
			for _, x := range cls[i] {
				for _, y := range cls[j] {
					for _, r := range Rules {
						a, b, ok := match(r, x, y)
						if !ok {
							continue
						}
						la, lb := sources[i].Label, sources[j].Label
						if a.name != x.name { // matched reversed
							la, lb = lb, la
						}
						key := r.ID + "|" + la + "|" + lb
						if seen[key] {
							continue
						}
						seen[key] = true
						out = append(out, Conflict{A: la, B: lb, Severity: r.Severity, Reason: r.Reason, Advice: r.Advice, Rule: r.ID,
							Ingredients: [2]string{a.name, b.name}})
					}
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return severityRank[out[i].Severity] < severityRank[out[j].Severity] })
	return out
}

func has(cs []Class, c Class) bool {
	for _, x := range cs {
		if x == c {
			return true
		}
	}
	return false
}

func match(r Rule, x, y classified) (classified, classified, bool) {
	try := func(a, b classified) bool {
		return has(a.classes, r.A) && has(b.classes, r.B) && (r.Skip == nil || !r.Skip(a.name, b.name))
	}
	if try(x, y) {
		return x, y, true
	}
	if try(y, x) {
		return y, x, true
	}
	return x, y, false
}

// activeVocabulary maps classified ingredient names to the canonical actives used in the catalog.
var activePatterns = []struct {
	active string
	re     *regexp.Regexp
}{
	{"retinol", regexp.MustCompile(`\bretinol\b`)},
	{"retinal", regexp.MustCompile(`\bretinal(dehyde)?\b`)},
	{"adapalene", regexp.MustCompile(`\badapalene\b`)},
	{"glycolic acid", regexp.MustCompile(`\bglycolic acid\b`)},
	{"lactic acid", regexp.MustCompile(`\blactic acid\b`)},
	{"mandelic acid", regexp.MustCompile(`\bmandelic acid\b`)},
	{"salicylic acid", regexp.MustCompile(`\bsalicylic acid\b`)},
	{"benzoyl peroxide", regexp.MustCompile(`\bbenzoyl peroxide\b`)},
	{"niacinamide", regexp.MustCompile(`\bniacinamide\b`)},
	{"ascorbic acid", regexp.MustCompile(`^(l )?ascorbic acid$`)},
	{"ascorbyl glucoside", regexp.MustCompile(`\bascorbyl glucoside\b`)},
	{"magnesium ascorbyl phosphate", regexp.MustCompile(`\bmagnesium ascorbyl phosphate\b`)},
	{"azelaic acid", regexp.MustCompile(`\bazelaic acid\b`)},
	{"hyaluronic acid", regexp.MustCompile(`\b(hyaluronic acid|sodium hyaluronate|hydrolyzed hyaluronic acid)\b`)},
	{"ceramides", regexp.MustCompile(`\bceramide`)},
	{"copper peptides", regexp.MustCompile(`\bcopper (tripeptide|peptide)`)},
	{"peptides", regexp.MustCompile(`\b(palmitoyl|acetyl hexapeptide|matrixyl|peptide)\b`)},
	{"zinc oxide", regexp.MustCompile(`\bzinc oxide\b`)},
	{"titanium dioxide", regexp.MustCompile(`\btitanium dioxide\b`)},
	{"centella asiatica", regexp.MustCompile(`\b(centella|madecassoside|asiaticoside|cica)\b`)},
	{"tranexamic acid", regexp.MustCompile(`\btranexamic acid\b`)},
	{"alpha arbutin", regexp.MustCompile(`\barbutin\b`)},
	{"urea", regexp.MustCompile(`^urea$`)},
	{"sulfur", regexp.MustCompile(`\bsulfur\b`)},
	{"tea tree oil", regexp.MustCompile(`\b(tea tree|melaleuca alternifolia)\b`)},
	{"panthenol", regexp.MustCompile(`\bpanthenol\b`)},
	{"squalane", regexp.MustCompile(`\bsqualane\b`)},
	{"bakuchiol", regexp.MustCompile(`\bbakuchiol\b`)},
	{"physical scrub", regexp.MustCompile(`\b(shell powder|kernel powder|pumice|jojoba beads|jojoba esters|physical scrub)\b`)},
	{"zinc pca", regexp.MustCompile(`\bzinc pca\b`)},
	{"polyhydroxy acid", regexp.MustCompile(`\b(gluconolactone|lactobionic acid)\b`)},
	{"allantoin", regexp.MustCompile(`\ballantoin\b`)},
	{"snail mucin", regexp.MustCompile(`\bsnail secretion filtrate\b`)},
	{"vitamin e", regexp.MustCompile(`\btocopherol\b`)},
	{"chemical uv filters", regexp.MustCompile(`\b(avobenzone|octocrylene|homosalate|octisalate|ethylhexyl methoxycinnamate|bis ethylhexyloxyphenol|tinosorb|uvinul|ethylhexyl triazone|diethylamino hydroxybenzoyl)\b`)},
}

// Actives derives the sorted canonical actives from an ingredient list.
func Actives(ingredients []string) []string {
	set := map[string]bool{}
	for _, ing := range ingredients {
		n := Normalize(ing)
		for _, p := range activePatterns {
			if p.re.MatchString(n) {
				set[p.active] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for a := range set {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

// Jaccard similarity of two string sets.
func Jaccard(a, b []string) float64 {
	sa := map[string]bool{}
	for _, x := range a {
		sa[x] = true
	}
	inter, union := 0, len(sa)
	seen := map[string]bool{}
	for _, y := range b {
		if seen[y] {
			continue
		}
		seen[y] = true
		if sa[y] {
			inter++
		} else {
			union++
		}
	}
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}
