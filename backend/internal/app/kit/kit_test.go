package kit

import (
	"testing"
	"time"
)

func TestBanned(t *testing.T) {
	for _, s := range []string{"You should try bone smashing every day", "I recommend SARMs, 10 mg per day", "you are subhuman", "PSL score 5", "he is mogging you"} {
		if _, ok := ContainsBannedAdvice(s); !ok {
			t.Errorf("expected banned: %q", s)
		}
	}
	for _, s := range []string{"use sunscreen daily", "progressive overload", "strong jawline", "purpose", "never use steroids, they are dangerous"} {
		if w, ok := ContainsBannedAdvice(s); ok {
			t.Errorf("unexpected banned %q in %q", w, s)
		}
	}
}

func TestDates(t *testing.T) {
	d := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC) // Thursday
	if ISOWeekday(d) != 4 {
		t.Fatal("weekday")
	}
	if WeekStart(d).Format(DateLayout) != "2026-12-07" {
		t.Fatal("week start")
	}
	if ISOWeekday(time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)) != 7 {
		t.Fatal("sunday")
	}
	if Age(time.Date(2000, 12, 11, 0, 0, 0, 0, time.UTC), d) != 25 || Age(time.Date(2000, 12, 10, 0, 0, 0, 0, time.UTC), d) != 26 {
		t.Fatal("age")
	}
	// 2026-12-10 20:00 UTC is already 2026-12-11 in Jakarta.
	if LocalToday(time.Date(2026, 12, 10, 20, 0, 0, 0, time.UTC), "Asia/Jakarta").Format(DateLayout) != "2026-12-11" {
		t.Fatal("local today")
	}
}

func TestNormalizeText(t *testing.T) {
	if got := NormalizeText("  Nasi-Goreng,  SPECIAL!! "); got != "nasi goreng special" {
		t.Fatalf("got %q", got)
	}
}
