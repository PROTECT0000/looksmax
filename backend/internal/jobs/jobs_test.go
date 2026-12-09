package jobs

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"looksmax/internal/llm"
)

func TestBackoff(t *testing.T) {
	want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute}
	for i, w := range want {
		if got := Backoff(i + 1); got != w {
			t.Fatalf("attempt %d: %v want %v", i+1, got, w)
		}
	}
	if Backoff(30) != 30*time.Minute {
		t.Fatal("cap")
	}
}

func TestPermanent(t *testing.T) {
	if !IsPermanent(Permanent(errors.New("x"))) || !IsPermanent(fmt.Errorf("wrap: %w", Permanent(errors.New("x")))) {
		t.Fatal("permanent")
	}
	if !IsPermanent(fmt.Errorf("q: %w", llm.ErrQuotaExceeded)) {
		t.Fatal("quota is permanent")
	}
	if IsPermanent(errors.New("transient")) {
		t.Fatal("transient")
	}
}
