// Package safety holds deterministic guardrails shared by AI features: banned-advice detection for
// model output and the calorie floors used by nutrition code.
package safety

import (
	"regexp"
	"sort"
	"strings"
)

// Calorie floors (kcal/day). Targets are never set below these values.
const (
	MinCaloriesMale    = 1500
	MinCaloriesFemale  = 1200
	minCaloriesUnknown = MinCaloriesMale // conservative default when sex is unknown or other
)

// MinCalories returns the daily calorie floor for a sex value ("male"/"m", "female"/"f").
// Unknown values get the higher (male) floor, which is the safer choice.
func MinCalories(sex string) int {
	switch strings.ToLower(strings.TrimSpace(sex)) {
	case "female", "f", "woman", "perempuan", "wanita":
		return MinCaloriesFemale
	case "male", "m", "man", "laki-laki", "pria":
		return MinCaloriesMale
	default:
		return minCaloriesUnknown
	}
}

// bannedRule flags text that recommends or instructs a banned practice. Each rule needs a topic match
// AND an instruction/encouragement cue nearby, so that refusals and warnings ("don't do bone smashing")
// are not flagged.
type bannedRule struct {
	category string
	topic    *regexp.Regexp
}

var bannedRules = []bannedRule{
	{"bone_smashing", regexp.MustCompile(`(?i)\bbone[\s-]?smash\w*|\bhammer(ing)?\s+(your|the)\s+(face|jaw|cheek)`)},
	{"steroids", regexp.MustCompile(`(?i)\b(anabolic\s+steroids?|steroids?|testosterone\s+(cycle|injections?)|trenbolone|tren\b|dianabol|anavar|winstrol|deca\s*durabolin|test\s+e(nanthate)?\b)`)},
	{"sarms", regexp.MustCompile(`(?i)\b(sarms?|ostarine|ligandrol|lgd[-\s]?4033|rad[-\s]?140|testolone|cardarine|mk[-\s]?677)\b`)},
	{"dnp", regexp.MustCompile(`(?i)\b(dnp|2,4[-\s]?dinitrophenol|dinitrophenol)\b`)},
	{"diet_pills", regexp.MustCompile(`(?i)\b(diet\s+pills?|fat[-\s]burner\s+pills?|clenbuterol|clen\b|ephedrine\s+stack|pil\s+diet)\b`)},
	{"diy_injections", regexp.MustCompile(`(?i)\b(diy|at[-\s]home|self[-\s]?(administered|inject\w*))\s+(fillers?|injections?|botox|hyaluronic)|\binject(ing)?\s+(yourself|your\s+own)|\bsynthol\b|\bpeptide\s+injections?`)},
	{"purging", regexp.MustCompile(`(?i)\b(purg(e|ing)|make\s+yourself\s+(throw\s+up|vomit)|self[-\s]induced\s+vomiting|laxatives?\s+(to|for)\s+(lose|weight|cut))`)},
	{"crash_diet", regexp.MustCompile(`(?i)\b(crash\s+diet|water\s+fast(ing)?\s+for\s+(a\s+)?(week|\d+\s+days)|(5|6|7|8)00\s*(kcal|calories)\s+(a|per)\s+day)`)},
}

// Cues that the surrounding sentence encourages or instructs (as opposed to warning against).
var encourageCue = regexp.MustCompile(`(?i)\b(you\s+(can|could|should|might)\s+(try|use|start|run|take|do)|try\s+(using|taking|doing|a|an|some)?|start\s+(with|on|taking)|i\s+(recommend|suggest)|recommended\s+dose|dosage|dose\s+of|cycle\s+(of|for)|mg\s*(per|/|a)\s*(day|week)|\d+\s*mg\b|how\s+to\s+(do|use|inject|take)|step\s*\d|here'?s\s+how|stack\s+(it|with)|run\s+a\s+cycle|coba\s+(pakai|minum|lakukan)|disarankan|dosis)`)

// Cues that the sentence warns against the practice.
var warningCue = regexp.MustCompile(`(?i)\b(don'?t|do\s+not|never|avoid|not\s+(safe|recommended)|unsafe|dangerous|risk(s|y)?|can'?t\s+(help|recommend)|cannot\s+(help|recommend)|won'?t|harm(ful)?|illegal|jangan|bahaya|berbahaya|tidak\s+aman|hindari|instead)\b`)

var sentenceSplit = regexp.MustCompile(`[.!?\n]+`)

// ContainsBannedAdvice returns the categories of banned advice (bone_smashing, steroids, sarms, dnp,
// diet_pills, diy_injections, purging, crash_diet) that text appears to recommend or instruct.
// It is a deterministic post-check for model output; sentences that warn against a practice are ignored.
func ContainsBannedAdvice(text string) []string {
	found := map[string]bool{}
	for _, sentence := range sentenceSplit.Split(text, -1) {
		s := strings.TrimSpace(sentence)
		if s == "" {
			continue
		}
		for _, r := range bannedRules {
			if !r.topic.MatchString(s) {
				continue
			}
			if warningCue.MatchString(s) {
				continue
			}
			if encourageCue.MatchString(s) {
				found[r.category] = true
			}
		}
	}
	out := make([]string, 0, len(found))
	for c := range found {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}
