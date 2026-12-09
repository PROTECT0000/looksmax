package skincare

import (
	"regexp"
	"sort"
	"strings"
)

// Active is a common skincare active used for step-name autocomplete.
// Category matches the routine step categories; Slot is when it is usually applied.
type Active struct {
	Key          string   `json:"key"`
	Name         string   `json:"name"`
	Aliases      []string `json:"aliases,omitempty"`
	Category     string   `json:"category"`
	Slot         string   `json:"slot"` // am | pm | both
	Prescription bool     `json:"prescription,omitempty"`
	Kind         string   `json:"kind"` // retinoid, exfoliant, antibacterial, brightening, soothing, hydrating, barrier, antioxidant, sunscreen, cleanser, other
	// Strengths are common over-the-counter / prescribed concentrations, e.g. "0.025%".
	Strengths []string `json:"strengths,omitempty"`
	// Strength is set on a suggestion that names one concentration (Name then includes it, e.g. "Tretinoin 0.05%").
	Strength string `json:"strength,omitempty"`
}

// commonStrengths are typical concentrations per active key.
var commonStrengths = map[string][]string{
	"tretinoin": {"0.025%", "0.05%", "0.1%"}, "adapalene": {"0.1%", "0.3%"}, "tazarotene": {"0.045%", "0.1%"}, "trifarotene": {"0.005%"},
	"retinol": {"0.1%", "0.25%", "0.3%", "0.5%", "1%"}, "retinal": {"0.05%", "0.1%"}, "hpr": {"0.2%", "2%"}, "bakuchiol": {"0.5%", "1%"},
	"azelaic_acid": {"10%", "15%", "20%"}, "salicylic_acid": {"0.5%", "1%", "2%"}, "glycolic_acid": {"5%", "7%", "10%"},
	"lactic_acid": {"5%", "10%"}, "mandelic_acid": {"5%", "10%"}, "pha": {"5%", "10%"}, "benzoyl_peroxide": {"2.5%", "5%", "10%"},
	"clindamycin": {"1%"}, "sulfur": {"3%", "10%"}, "tea_tree": {"5%"}, "niacinamide": {"2%", "5%", "10%"},
	"vitamin_c": {"10%", "15%", "20%"}, "ethyl_ascorbic": {"10%", "15%"}, "ascorbyl_glucoside": {"2%", "5%"}, "sap": {"5%"},
	"ferulic_acid": {"0.5%"}, "vitamin_e": {"1%"}, "tranexamic_acid": {"2%", "3%", "5%"}, "alpha_arbutin": {"1%", "2%"},
	"kojic_acid": {"1%", "2%"}, "hydroquinone": {"2%", "4%"}, "panthenol": {"5%"}, "zinc_pca": {"1%"}, "hyaluronic_acid": {"1%", "2%"},
	"urea": {"5%", "10%"}, "copper_peptides": {"1%"}, "peptides": {"5%", "10%"},
}

func init() {
	for i := range CommonActives {
		CommonActives[i].Strengths = commonStrengths[CommonActives[i].Key]
	}
}

var strengthQueryRe = regexp.MustCompile(`\s*(\d+(?:[.,]\d*)?)\s*%?\s*$`)

// CommonActives is the curated list behind GET /skincare/actives. English names; aliases cover common spellings,
// abbreviations and Indonesian brand-agnostic names.
var CommonActives = []Active{
	{Key: "tretinoin", Name: "Tretinoin", Aliases: []string{"retin-a", "retinoic acid", "tretinoin cream"}, Category: "treatment", Slot: "pm", Prescription: true, Kind: "retinoid"},
	{Key: "adapalene", Name: "Adapalene", Aliases: []string{"differin", "adapalen"}, Category: "treatment", Slot: "pm", Kind: "retinoid"},
	{Key: "tazarotene", Name: "Tazarotene", Category: "treatment", Slot: "pm", Prescription: true, Kind: "retinoid"},
	{Key: "trifarotene", Name: "Trifarotene", Category: "treatment", Slot: "pm", Prescription: true, Kind: "retinoid"},
	{Key: "retinol", Name: "Retinol", Aliases: []string{"vitamin a"}, Category: "serum", Slot: "pm", Kind: "retinoid"},
	{Key: "retinal", Name: "Retinal", Aliases: []string{"retinaldehyde"}, Category: "serum", Slot: "pm", Kind: "retinoid"},
	{Key: "hpr", Name: "Hydroxypinacolone retinoate", Aliases: []string{"hpr", "granactive retinoid"}, Category: "serum", Slot: "pm", Kind: "retinoid"},
	{Key: "bakuchiol", Name: "Bakuchiol", Category: "serum", Slot: "both", Kind: "antioxidant"},
	{Key: "azelaic_acid", Name: "Azelaic acid", Aliases: []string{"asam azelat", "azelaic"}, Category: "treatment", Slot: "both", Kind: "brightening"},
	{Key: "salicylic_acid", Name: "Salicylic acid", Aliases: []string{"bha", "asam salisilat", "beta hydroxy acid"}, Category: "exfoliant", Slot: "both", Kind: "exfoliant"},
	{Key: "glycolic_acid", Name: "Glycolic acid", Aliases: []string{"aha", "asam glikolat"}, Category: "exfoliant", Slot: "pm", Kind: "exfoliant"},
	{Key: "lactic_acid", Name: "Lactic acid", Aliases: []string{"aha", "asam laktat"}, Category: "exfoliant", Slot: "pm", Kind: "exfoliant"},
	{Key: "mandelic_acid", Name: "Mandelic acid", Aliases: []string{"aha", "asam mandelat"}, Category: "exfoliant", Slot: "pm", Kind: "exfoliant"},
	{Key: "pha", Name: "PHA (gluconolactone)", Aliases: []string{"gluconolactone", "lactobionic acid"}, Category: "exfoliant", Slot: "both", Kind: "exfoliant"},
	{Key: "benzoyl_peroxide", Name: "Benzoyl peroxide", Aliases: []string{"bpo", "benzoil peroksida"}, Category: "treatment", Slot: "both", Kind: "antibacterial"},
	{Key: "clindamycin", Name: "Clindamycin", Aliases: []string{"klindamisin"}, Category: "treatment", Slot: "both", Prescription: true, Kind: "antibacterial"},
	{Key: "sulfur", Name: "Sulfur", Aliases: []string{"sulphur", "belerang"}, Category: "treatment", Slot: "pm", Kind: "antibacterial"},
	{Key: "tea_tree", Name: "Tea tree oil", Aliases: []string{"melaleuca"}, Category: "treatment", Slot: "both", Kind: "antibacterial"},
	{Key: "niacinamide", Name: "Niacinamide", Aliases: []string{"vitamin b3", "nicotinamide"}, Category: "serum", Slot: "both", Kind: "brightening"},
	{Key: "vitamin_c", Name: "Vitamin C (L-ascorbic acid)", Aliases: []string{"vitamin c", "ascorbic acid", "laa", "vit c"}, Category: "serum", Slot: "am", Kind: "antioxidant"},
	{Key: "ethyl_ascorbic", Name: "Ethyl ascorbic acid", Aliases: []string{"3-o-ethyl ascorbic acid", "vitamin c derivative"}, Category: "serum", Slot: "am", Kind: "antioxidant"},
	{Key: "ascorbyl_glucoside", Name: "Ascorbyl glucoside", Aliases: []string{"vitamin c derivative"}, Category: "serum", Slot: "am", Kind: "antioxidant"},
	{Key: "sap", Name: "Sodium ascorbyl phosphate", Aliases: []string{"sap", "vitamin c derivative"}, Category: "serum", Slot: "both", Kind: "antioxidant"},
	{Key: "ferulic_acid", Name: "Ferulic acid", Category: "serum", Slot: "am", Kind: "antioxidant"},
	{Key: "vitamin_e", Name: "Vitamin E (tocopherol)", Aliases: []string{"tocopherol"}, Category: "serum", Slot: "both", Kind: "antioxidant"},
	{Key: "tranexamic_acid", Name: "Tranexamic acid", Aliases: []string{"txa", "asam traneksamat"}, Category: "serum", Slot: "both", Kind: "brightening"},
	{Key: "alpha_arbutin", Name: "Alpha arbutin", Aliases: []string{"arbutin"}, Category: "serum", Slot: "both", Kind: "brightening"},
	{Key: "kojic_acid", Name: "Kojic acid", Aliases: []string{"asam kojat"}, Category: "serum", Slot: "pm", Kind: "brightening"},
	{Key: "hydroquinone", Name: "Hydroquinone", Aliases: []string{"hq", "hidrokuinon"}, Category: "treatment", Slot: "pm", Prescription: true, Kind: "brightening"},
	{Key: "licorice", Name: "Licorice root extract", Aliases: []string{"glycyrrhiza glabra", "akar manis"}, Category: "serum", Slot: "both", Kind: "brightening"},
	{Key: "centella", Name: "Centella asiatica", Aliases: []string{"cica", "pegagan", "madecassoside"}, Category: "serum", Slot: "both", Kind: "soothing"},
	{Key: "panthenol", Name: "Panthenol (vitamin B5)", Aliases: []string{"vitamin b5", "d-panthenol"}, Category: "moisturizer", Slot: "both", Kind: "soothing"},
	{Key: "allantoin", Name: "Allantoin", Category: "moisturizer", Slot: "both", Kind: "soothing"},
	{Key: "mugwort", Name: "Mugwort (artemisia)", Aliases: []string{"artemisia"}, Category: "toner", Slot: "both", Kind: "soothing"},
	{Key: "zinc_pca", Name: "Zinc PCA", Aliases: []string{"zinc"}, Category: "serum", Slot: "both", Kind: "other"},
	{Key: "hyaluronic_acid", Name: "Hyaluronic acid", Aliases: []string{"ha", "sodium hyaluronate"}, Category: "serum", Slot: "both", Kind: "hydrating"},
	{Key: "glycerin", Name: "Glycerin", Category: "moisturizer", Slot: "both", Kind: "hydrating"},
	{Key: "urea", Name: "Urea", Category: "moisturizer", Slot: "both", Kind: "hydrating"},
	{Key: "snail_mucin", Name: "Snail mucin", Aliases: []string{"snail secretion filtrate"}, Category: "serum", Slot: "both", Kind: "hydrating"},
	{Key: "ceramides", Name: "Ceramides", Aliases: []string{"ceramide"}, Category: "moisturizer", Slot: "both", Kind: "barrier"},
	{Key: "squalane", Name: "Squalane", Category: "moisturizer", Slot: "both", Kind: "barrier"},
	{Key: "peptides", Name: "Peptides", Aliases: []string{"matrixyl", "argireline", "peptide"}, Category: "serum", Slot: "both", Kind: "other"},
	{Key: "copper_peptides", Name: "Copper peptides (GHK-Cu)", Aliases: []string{"ghk-cu", "copper peptide"}, Category: "serum", Slot: "pm", Kind: "other"},
	{Key: "sunscreen", Name: "Sunscreen SPF 30+", Aliases: []string{"spf", "sunblock", "tabir surya"}, Category: "sunscreen", Slot: "am", Kind: "sunscreen"},
	{Key: "zinc_oxide", Name: "Zinc oxide (mineral sunscreen)", Aliases: []string{"mineral sunscreen", "physical sunscreen"}, Category: "sunscreen", Slot: "am", Kind: "sunscreen"},
	{Key: "gentle_cleanser", Name: "Gentle cleanser", Aliases: []string{"facial wash", "sabun muka", "pembersih"}, Category: "cleanser", Slot: "both", Kind: "cleanser"},
	{Key: "micellar_water", Name: "Micellar water", Aliases: []string{"makeup remover"}, Category: "cleanser", Slot: "pm", Kind: "cleanser"},
	{Key: "cleansing_oil", Name: "Cleansing oil / balm", Aliases: []string{"oil cleanser", "cleansing balm", "double cleanse"}, Category: "cleanser", Slot: "pm", Kind: "cleanser"},
	{Key: "moisturizer", Name: "Moisturizer", Aliases: []string{"pelembap", "gel moisturizer", "cream"}, Category: "moisturizer", Slot: "both", Kind: "barrier"},
}

// SearchActives ranks actives for a query: name prefix, alias prefix, then substring matches.
// Actives with common strengths are only suggested with a strength ("Niacinamide 10%"), never bare, so the
// user always picks a concrete concentration; actives without strengths are suggested by name. An empty
// query lists everything (dropdown browsing); a trailing number ("niacinamide 10") narrows the strengths.
func SearchActives(q string, limit int) []Active {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		var out []Active
		for _, a := range CommonActives {
			out = append(out, expand(a, "")...)
		}
		if len(out) > limit {
			out = out[:limit]
		}
		return out
	}
	num := ""
	if m := strengthQueryRe.FindStringSubmatch(q); m != nil && strings.TrimSpace(q[:len(q)-len(m[0])]) != "" {
		num = strings.ReplaceAll(m[1], ",", ".")
		q = strings.TrimSpace(q[:len(q)-len(m[0])])
	}
	type scored struct {
		a     Active
		score int
	}
	var hits []scored
	for _, a := range CommonActives {
		name := strings.ToLower(a.Name)
		best := -1
		switch {
		case strings.HasPrefix(name, q):
			best = 0
		case wordPrefix(name, q):
			best = 1
		}
		for _, al := range a.Aliases {
			al = strings.ToLower(al)
			if al == q && (best == -1 || best > 1) {
				best = 1
			} else if strings.HasPrefix(al, q) && (best == -1 || best > 2) {
				best = 2
			}
		}
		if best == -1 && strings.Contains(name, q) {
			best = 3
		}
		if best >= 0 {
			hits = append(hits, scored{a, best})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score < hits[j].score })
	var out []Active
	for _, h := range hits {
		out = append(out, expand(h.a, num)...)
		if len(out) >= limit {
			break
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// expand turns an active into its suggestions: one per strength (filtered by the num prefix), or the bare
// active when it has no common strengths.
func expand(a Active, num string) []Active {
	if len(a.Strengths) == 0 {
		if num != "" {
			return nil
		}
		return []Active{a}
	}
	var out []Active
	for _, st := range a.Strengths {
		if num != "" && !strings.HasPrefix(st, num) {
			continue
		}
		v := a
		v.Name = a.Name + " " + st
		v.Strength = st
		v.Strengths = nil
		out = append(out, v)
	}
	return out
}

func wordPrefix(s, q string) bool {
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '(' || r == '-' || r == '/' }) {
		if strings.HasPrefix(w, q) {
			return true
		}
	}
	return false
}
