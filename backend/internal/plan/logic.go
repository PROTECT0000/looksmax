// Package plan owns the personal plan: AI-generated daily/weekly tasks, completion with XP and levels,
// streaks and the habit grid.
package plan

import (
	"math"
	"sort"
	"strings"
	"time"

	"looksmax/internal/app/kit"
)

// Schedule says on which days a task is due: {"type":"daily"} or {"type":"weekly","days":[1,3,5]} (ISO weekdays).
type Schedule struct {
	Type string `json:"type" jsonschema:"enum=daily,enum=weekly"`
	Days []int  `json:"days,omitempty" jsonschema:"description=ISO weekdays 1=Monday..7=Sunday\\, for weekly tasks"`
}

// Due reports whether the schedule includes date.
func (s Schedule) Due(date time.Time) bool {
	switch s.Type {
	case "weekly":
		wd := kit.ISOWeekday(date)
		for _, d := range s.Days {
			if d == wd {
				return true
			}
		}
		return false
	default:
		return true
	}
}

// Valid reports whether the schedule is well formed.
// Normalized repairs common model slips in a schedule: a missing or differently cased type when days are given,
// Sunday written as 0, duplicates and order. ok is false when no valid schedule can be recovered.
func (s Schedule) Normalized() (Schedule, bool) {
	t := strings.ToLower(strings.TrimSpace(s.Type))
	if t == "daily" {
		return Schedule{Type: "daily"}, true
	}
	if len(s.Days) == 0 { // weekly (or an unknown type) needs days
		return s, false
	}
	seen := map[int]bool{}
	var days []int
	for _, d := range s.Days {
		if d == 0 {
			d = 7
		}
		if d >= 1 && d <= 7 && !seen[d] {
			seen[d] = true
			days = append(days, d)
		}
	}
	if len(days) == 0 {
		return s, false
	}
	if len(days) == 7 {
		return Schedule{Type: "daily"}, true
	}
	sort.Ints(days)
	return Schedule{Type: "weekly", Days: days}, true
}

func (s Schedule) Valid() bool {
	switch s.Type {
	case "daily":
		return true
	case "weekly":
		if len(s.Days) == 0 || len(s.Days) > 7 {
			return false
		}
		seen := map[int]bool{}
		for _, d := range s.Days {
			if d < 1 || d > 7 || seen[d] {
				return false
			}
			seen[d] = true
		}
		return true
	}
	return false
}

// DayStat counts scheduled and completed tasks on a day.
type DayStat struct {
	Date      time.Time
	Completed int
	Total     int
}

// Qualifies: a day counts toward the streak when at least half of its scheduled tasks are done.
func (d DayStat) Qualifies() bool { return d.Total > 0 && d.Completed*2 >= d.Total }

// Streak counts consecutive qualifying days ending today (stats ascending, last = today).
// Days without scheduled tasks are neutral (rest days), and an unfinished today does not break the streak.
func Streak(stats []DayStat) int {
	streak := 0
	for i := len(stats) - 1; i >= 0; i-- {
		d := stats[i]
		if d.Total == 0 {
			continue
		}
		if d.Qualifies() {
			streak++
			continue
		}
		if i == len(stats)-1 {
			continue
		}
		break
	}
	return streak
}

// LevelThreshold is the total XP needed to reach level L: 50·L·(L−1) (L1=0, L2=100, L3=300, L4=600 ...).
func LevelThreshold(level int) int { return 50 * level * (level - 1) }

// Level returns the level for xp and the progress (0..1) toward the next level.
func Level(xp int) (int, float64) {
	if xp < 0 {
		xp = 0
	}
	l := 1
	for xp >= LevelThreshold(l+1) {
		l++
	}
	lo, hi := LevelThreshold(l), LevelThreshold(l+1)
	return l, math.Floor(float64(xp-lo)/float64(hi-lo)*100) / 100
}
