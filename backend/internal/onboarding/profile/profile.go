// Package profile loads the user's profile (onboarding answers) and renders the compact, deterministic
// snapshot used by AI features. It sits below every domain module so all of them can import it.
package profile

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/app/kit"
)

type Parq struct {
	ChestPain               bool `json:"chest_pain"`
	Dizziness               bool `json:"dizziness"`
	HeartCondition          bool `json:"heart_condition"`
	JointProblem            bool `json:"joint_problem"`
	BloodPressureMedication bool `json:"blood_pressure_medication"`
	OtherReason             bool `json:"other_reason"`
}

// Flagged reports whether any PAR-Q answer suggests medical clearance before vigorous exercise.
func (p Parq) Flagged() bool {
	return p.ChestPain || p.Dizziness || p.HeartCondition || p.JointProblem || p.BloodPressureMedication || p.OtherReason
}

type Fitness struct {
	Level          string   `json:"level"`
	DaysPerWeek    int      `json:"days_per_week"`
	SessionMinutes int      `json:"session_minutes"`
	Equipment      []string `json:"equipment"`
	Injuries       []string `json:"injuries"`
	Parq           Parq     `json:"parq"`
}

type Skin struct {
	Answers  map[string]int `json:"answers,omitempty"`
	SkinType string         `json:"skin_type,omitempty"`
	Concerns []string       `json:"concerns"`
	Scores   map[string]any `json:"scores,omitempty"`
}

type Hair struct {
	Texture  string   `json:"texture,omitempty"`
	Length   string   `json:"length,omitempty"`
	Density  string   `json:"density,omitempty"`
	Concerns []string `json:"concerns"`
}

type Diet struct {
	Halal      bool     `json:"halal"`
	Vegetarian bool     `json:"vegetarian"`
	Allergies  []string `json:"allergies"`
}

type Lifestyle struct {
	SleepHours  float64 `json:"sleep_hours"`
	WaterLiters float64 `json:"water_liters"`
	Smoking     bool    `json:"smoking"`
	Diet        Diet    `json:"diet"`
}

type Consents struct {
	AgeConfirmed bool       `json:"age_confirmed"`
	Disclaimer   bool       `json:"disclaimer"`
	PhotoStorage bool       `json:"photo_storage"`
	AcceptedAt   *time.Time `json:"accepted_at,omitempty"`
}

type BaselinePhotos struct {
	Front   *uuid.UUID `json:"front,omitempty"`
	Side    *uuid.UUID `json:"side,omitempty"`
	Angle45 *uuid.UUID `json:"angle45,omitempty"`
}

// IDs returns the set photo ids in front, side, 45° order.
func (b BaselinePhotos) IDs() []uuid.UUID {
	var out []uuid.UUID
	for _, p := range []*uuid.UUID{b.Front, b.Side, b.Angle45} {
		if p != nil {
			out = append(out, *p)
		}
	}
	return out
}

type Profile struct {
	UserID                uuid.UUID      `json:"-"`
	DisplayName           string         `json:"display_name"`
	Locale                string         `json:"locale"`
	OnboardingStep        int            `json:"-"`
	OnboardingCompletedAt *time.Time     `json:"-"`
	Sex                   string         `json:"sex,omitempty"`
	BirthDate             *time.Time     `json:"-"`
	HeightCM              float64        `json:"height_cm,omitempty"`
	WeightKG              float64        `json:"weight_kg,omitempty"`
	ActivityLevel         string         `json:"activity_level,omitempty"`
	FocusAreas            []string       `json:"focus_areas"`
	PrimaryGoal           string         `json:"primary_goal,omitempty"`
	DailyMinutes          int            `json:"daily_minutes,omitempty"`
	BudgetTier            string         `json:"budget_tier,omitempty"`
	Fitness               Fitness        `json:"fitness"`
	Skin                  Skin           `json:"skin"`
	Hair                  Hair           `json:"hair"`
	Lifestyle             Lifestyle      `json:"lifestyle"`
	Consents              Consents       `json:"consents"`
	Timezone              string         `json:"timezone"`
	DashboardLayout       []string       `json:"-"`
	XP                    int            `json:"-"`
	BaselinePhotos        BaselinePhotos `json:"-"`
}

// Load reads the profile of the user bound to tx.
func Load(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (Profile, error) {
	p := Profile{UserID: userID}
	var (
		sex, activity, goal, budget             *string
		height, weight                          *float64
		minutes                                 *int
		fitness, skin, hair, life, cons, layout []byte
		photos                                  []byte
	)
	err := tx.QueryRow(ctx, `SELECT u.display_name, u.locale, p.onboarding_step, p.onboarding_completed_at, p.sex, p.birth_date,
			p.height_cm::float8, p.weight_kg::float8, p.activity_level, p.focus_areas, p.primary_goal, p.daily_minutes, p.budget_tier,
			p.fitness, p.skin, p.hair, p.lifestyle, p.consents, p.timezone, p.dashboard_layout, p.xp, p.baseline_photos
		FROM users u JOIN profiles p ON p.user_id = u.id WHERE u.id = $1`, userID).Scan(
		&p.DisplayName, &p.Locale, &p.OnboardingStep, &p.OnboardingCompletedAt, &sex, &p.BirthDate,
		&height, &weight, &activity, &p.FocusAreas, &goal, &minutes, &budget,
		&fitness, &skin, &hair, &life, &cons, &p.Timezone, &layout, &p.XP, &photos)
	if err != nil {
		return p, err
	}
	p.Sex, p.ActivityLevel, p.PrimaryGoal, p.BudgetTier = deref(sex), deref(activity), deref(goal), deref(budget)
	if height != nil {
		p.HeightCM = *height
	}
	if weight != nil {
		p.WeightKG = *weight
	}
	if minutes != nil {
		p.DailyMinutes = *minutes
	}
	for _, x := range []struct {
		b []byte
		v any
	}{{fitness, &p.Fitness}, {skin, &p.Skin}, {hair, &p.Hair}, {life, &p.Lifestyle}, {cons, &p.Consents}, {layout, &p.DashboardLayout}, {photos, &p.BaselinePhotos}} {
		if len(x.b) > 0 {
			if err := json.Unmarshal(x.b, x.v); err != nil {
				return p, fmt.Errorf("decode profile json: %w", err)
			}
		}
	}
	// Prefer the latest logged body weight over the onboarding answer.
	var latest *float64
	if err := tx.QueryRow(ctx, `SELECT weight_kg::float8 FROM body_metrics WHERE weight_kg IS NOT NULL ORDER BY measured_on DESC LIMIT 1`).Scan(&latest); err == nil && latest != nil {
		p.WeightKG = *latest
	}
	if p.Timezone == "" {
		p.Timezone = "Asia/Jakarta"
	}
	return p, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Age in full years at now (0 when unknown).
func (p Profile) Age(now time.Time) int {
	if p.BirthDate == nil {
		return 0
	}
	return kit.Age(*p.BirthDate, now)
}

// Today is the user's local date.
func (p Profile) Today(now time.Time) time.Time { return kit.LocalToday(now, p.Timezone) }

// HasFocus reports whether the user selected a focus area.
func (p Profile) HasFocus(area string) bool { return kit.Contains(p.FocusAreas, area) }

// Summary is a compact, deterministic, English description of the profile for prompts.
func (p Profile) Summary(now time.Time) string {
	var parts []string
	if age := p.Age(now); age > 0 {
		parts = append(parts, fmt.Sprintf("age %d", age))
	}
	if p.Sex != "" {
		parts = append(parts, p.Sex)
	}
	if p.HeightCM > 0 {
		parts = append(parts, fmt.Sprintf("%.0f cm", p.HeightCM))
	}
	if p.WeightKG > 0 {
		parts = append(parts, fmt.Sprintf("%.1f kg", p.WeightKG))
	}
	if p.ActivityLevel != "" {
		parts = append(parts, "activity "+p.ActivityLevel)
	}
	lines := []string{"Basics: " + strings.Join(parts, ", ")}
	if len(p.FocusAreas) > 0 || p.PrimaryGoal != "" {
		lines = append(lines, fmt.Sprintf("Goals: focus %s; primary goal %q; %d min/day; budget %s",
			strings.Join(p.FocusAreas, ", "), p.PrimaryGoal, p.DailyMinutes, orNA(p.BudgetTier)))
	}
	if p.Skin.SkinType != "" {
		lines = append(lines, fmt.Sprintf("Skin: %s; concerns %s", p.Skin.SkinType, orNA(strings.Join(p.Skin.Concerns, ", "))))
	}
	if p.Hair.Texture != "" {
		lines = append(lines, fmt.Sprintf("Hair: %s, %s length, %s density; concerns %s", p.Hair.Texture, p.Hair.Length, p.Hair.Density, orNA(strings.Join(p.Hair.Concerns, ", "))))
	}
	if p.Fitness.Level != "" {
		f := p.Fitness
		eq := strings.Join(f.Equipment, ", ")
		lines = append(lines, fmt.Sprintf("Training: %s, %d days/week, %d min sessions, equipment %s, injuries %s, PAR-Q flagged: %t",
			f.Level, f.DaysPerWeek, f.SessionMinutes, orNA(eq), orNA(strings.Join(f.Injuries, ", ")), f.Parq.Flagged()))
	}
	l := p.Lifestyle
	if l.SleepHours > 0 || l.WaterLiters > 0 {
		var diet []string
		if l.Diet.Halal {
			diet = append(diet, "halal")
		}
		if l.Diet.Vegetarian {
			diet = append(diet, "vegetarian")
		}
		if len(l.Diet.Allergies) > 0 {
			diet = append(diet, "allergies: "+strings.Join(l.Diet.Allergies, ", "))
		}
		lines = append(lines, fmt.Sprintf("Lifestyle: sleep %.1f h, water %.1f L, smoking %t, diet %s", l.SleepHours, l.WaterLiters, l.Smoking, orNA(strings.Join(diet, "; "))))
	}
	return strings.Join(lines, "\n")
}

func orNA(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// Timezone returns the timezone of the user bound to tx (default Asia/Jakarta).
func Timezone(ctx context.Context, tx pgx.Tx) string {
	var tz string
	if err := tx.QueryRow(ctx, `SELECT timezone FROM profiles`).Scan(&tz); err != nil || tz == "" {
		return "Asia/Jakarta"
	}
	return tz
}
