package plan

import (
	"testing"
	"time"
)

func d(s string) time.Time { t, _ := time.Parse("2006-01-02", s); return t }

func TestScheduleDue(t *testing.T) {
	thu := d("2026-12-10")
	cases := []struct {
		s    Schedule
		want bool
	}{
		{Schedule{Type: "daily"}, true},
		{Schedule{Type: "weekly", Days: []int{1, 4}}, true},
		{Schedule{Type: "weekly", Days: []int{1, 3}}, false},
		{Schedule{Type: "weekly", Days: []int{7}}, false},
	}
	for _, c := range cases {
		if got := c.s.Due(thu); got != c.want {
			t.Errorf("%+v Due(thu) = %v", c.s, got)
		}
	}
	if !(Schedule{Type: "weekly", Days: []int{7}}).Due(d("2026-12-13")) {
		t.Fatal("sunday = 7")
	}
	if (Schedule{Type: "weekly", Days: []int{0}}).Valid() || (Schedule{Type: "weekly", Days: []int{1, 1}}).Valid() || (Schedule{Type: "monthly"}).Valid() {
		t.Fatal("invalid schedules accepted")
	}
}

func TestStreak(t *testing.T) {
	st := func(c, tot int) DayStat { return DayStat{Completed: c, Total: tot} }
	cases := []struct {
		name  string
		stats []DayStat
		want  int
	}{
		{"empty", nil, 0},
		{"three days incl today", []DayStat{st(0, 4), st(2, 4), st(3, 4), st(4, 4)}, 3},
		{"today unfinished does not break", []DayStat{st(4, 4), st(4, 4), st(0, 4)}, 2},
		{"missed yesterday breaks", []DayStat{st(4, 4), st(1, 4), st(4, 4)}, 1},
		{"rest days are neutral", []DayStat{st(4, 4), st(0, 0), st(3, 4)}, 2},
		{"half counts", []DayStat{st(2, 4)}, 1},
		{"below half today and yesterday", []DayStat{st(1, 4), st(1, 4)}, 0},
	}
	for _, c := range cases {
		if got := Streak(c.stats); got != c.want {
			t.Errorf("%s: Streak = %d want %d", c.name, got, c.want)
		}
	}
}

func TestLevel(t *testing.T) {
	cases := []struct {
		xp    int
		level int
		prog  float64
	}{{0, 1, 0}, {50, 1, 0.5}, {100, 2, 0}, {299, 2, 0.99}, {300, 3, 0}, {450, 3, 0.5}, {600, 4, 0}, {-10, 1, 0}}
	for _, c := range cases {
		l, p := Level(c.xp)
		if l != c.level || p != c.prog {
			t.Errorf("Level(%d) = %d, %v want %d, %v", c.xp, l, p, c.level, c.prog)
		}
	}
}

func TestValidatePlan(t *testing.T) {
	task := func(title string, sched Schedule) TaskSpec {
		return TaskSpec{Module: "skin", Title: title, Slot: "am", Schedule: sched, XP: 10}
	}
	daily := Schedule{Type: "daily"}
	ok := &genPlan{Summary: Summary{Headline: "Go"}, Tasks: []TaskSpec{task("a", daily), task("b", daily), task("c", daily), task("d", Schedule{Type: "weekly", Days: []int{1}})}}
	if err := ValidatePlan(ok, 20); err != nil {
		t.Fatal(err)
	}
	if err := ValidatePlan(ok, 10); err != nil {
		t.Fatal("3 daily tasks fit 10 minutes:", err)
	}
	many := &genPlan{Summary: Summary{Headline: "Go"}}
	for _, s := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		many.Tasks = append(many.Tasks, task(s, daily))
	}
	if err := ValidatePlan(many, 20); err == nil {
		t.Fatal("7 daily tasks exceed 20 minutes")
	}
	dup := &genPlan{Summary: Summary{Headline: "Go"}, Tasks: []TaskSpec{task("a", daily), task("A!", daily), task("c", daily), task("d", daily)}}
	if err := ValidatePlan(dup, 20); err == nil {
		t.Fatal("duplicates")
	}
	wk := &genPlan{Summary: Summary{Headline: "Go"}, Tasks: append(ok.Tasks[:3:3], TaskSpec{Module: "workout", Title: "Lift", Slot: "pm", Schedule: daily, XP: 20})}
	if err := ValidatePlan(wk, 20); err == nil {
		t.Fatal("workout tasks come from the program")
	}
}

func TestDefaultWeekdays(t *testing.T) {
	if got := DefaultWeekdays(3); len(got) != 3 || got[0] != 1 || got[2] != 5 {
		t.Fatalf("%v", got)
	}
}
