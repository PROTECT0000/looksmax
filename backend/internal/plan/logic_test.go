package plan

import (
	"fmt"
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

func TestScheduleNormalized(t *testing.T) {
	cases := []struct {
		in   Schedule
		want Schedule
		ok   bool
	}{
		{Schedule{Type: "daily"}, Schedule{Type: "daily"}, true},
		{Schedule{Type: "Daily "}, Schedule{Type: "daily"}, true},
		{Schedule{Type: "weekly", Days: []int{5, 2, 2}}, Schedule{Type: "weekly", Days: []int{2, 5}}, true},
		{Schedule{Type: "weekly", Days: []int{0, 3}}, Schedule{Type: "weekly", Days: []int{3, 7}}, true},
		{Schedule{Days: []int{2, 4}}, Schedule{Type: "weekly", Days: []int{2, 4}}, true},
		{Schedule{Type: "weekly", Days: []int{1, 2, 3, 4, 5, 6, 7}}, Schedule{Type: "daily"}, true},
		{Schedule{Type: "weekly"}, Schedule{}, false},
		{Schedule{Type: "weekly", Days: []int{8, 9}}, Schedule{}, false},
		{Schedule{Type: "monthly"}, Schedule{}, false},
	}
	for _, c := range cases {
		got, ok := c.in.Normalized()
		if ok != c.ok {
			t.Errorf("%+v: ok=%v, want %v", c.in, ok, c.ok)
			continue
		}
		if ok && (got.Type != c.want.Type || fmt.Sprint(got.Days) != fmt.Sprint(c.want.Days)) {
			t.Errorf("%+v: got %+v, want %+v", c.in, got, c.want)
		}
		if ok && !got.Valid() {
			t.Errorf("%+v: normalized schedule %+v is not valid", c.in, got)
		}
	}
}

func TestNormalizePlanDropsUnrecoverableTasks(t *testing.T) {
	task := func(title string, s Schedule) TaskSpec {
		return TaskSpec{Module: "skin", Title: title, Slot: "pm", Schedule: s, XP: 10}
	}
	g := &genPlan{Summary: Summary{Headline: "Plan"}, Tasks: []TaskSpec{
		task("Cleanse", Schedule{Type: "daily"}),
		task("Moisturise", Schedule{Type: "daily"}),
		task("Sunscreen", Schedule{Type: "daily"}),
		task("Exfoliate", Schedule{Type: "weekly", Days: []int{0, 3}}),
		task("Broken", Schedule{Type: "weekly"}),
	}}
	NormalizePlan(g)
	if len(g.Tasks) != 4 {
		t.Fatalf("tasks = %d, want 4 (unrecoverable one dropped)", len(g.Tasks))
	}
	if fmt.Sprint(g.Tasks[3].Schedule.Days) != "[3 7]" {
		t.Fatalf("exfoliate days = %v, want [3 7]", g.Tasks[3].Schedule.Days)
	}
	if err := ValidatePlan(g, 20); err != nil {
		t.Fatalf("normalized plan should validate: %v", err)
	}
}
