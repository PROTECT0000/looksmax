package memory

import (
	"testing"
	"time"
)

func TestRecallScore(t *testing.T) {
	day := 24 * time.Hour
	fresh := RecallScore(0.8, 0, 3)
	near := func(a, b float64) bool { return a-b < 1e-9 && b-a < 1e-9 }
	if !near(fresh, 0.72) {
		t.Fatalf("fresh = %v", fresh)
	}
	if old := RecallScore(0.8, 120*day, 3); old >= fresh || !near(old, 0.36) {
		t.Fatalf("half-life: %v", old)
	}
	if ancient := RecallScore(1, 3650*day, 1); !near(ancient, 0.245) {
		t.Fatalf("floor: %v", ancient)
	}
	if RecallScore(0.8, 0, 5) <= RecallScore(0.8, 0, 1) {
		t.Fatal("importance must raise the score")
	}
}

func TestValidate(t *testing.T) {
	if Validate("preference", "Likes spicy food", 3) != nil {
		t.Fatal("valid")
	}
	if Validate("secret", "x", 3) == nil || Validate("goal", "", 3) == nil || Validate("goal", "x", 6) == nil {
		t.Fatal("invalid accepted")
	}
}
