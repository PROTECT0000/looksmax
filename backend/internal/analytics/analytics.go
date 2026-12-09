// Package analytics records product analytics events (no PII in props).
package analytics

import (
	"context"

	"github.com/google/uuid"
)

// Event names are an allowlist; clients may only send names listed in ClientEvents.
const (
	EventSignup              = "signup"
	EventLogin               = "login"
	EventOnboardingStep      = "onboarding_step_completed"
	EventOnboardingCompleted = "onboarding_completed"
	EventBaselineReady       = "baseline_report_ready"
	EventPlanGenerated       = "plan_generated"
	EventTaskCompleted       = "task_completed"
	EventFoodScan            = "food_scan"
	EventFoodLogged          = "food_logged"
	EventWorkoutStarted      = "workout_started"
	EventWorkoutCompleted    = "workout_completed"
	EventCoachMessage        = "coach_message"
	EventActionDecided       = "agent_action_decided"
	EventAnalysisCompleted   = "analysis_completed"
	EventProductScanned      = "product_scanned"
	EventSearch              = "personal_search"
	EventFeedback            = "ai_feedback"
	EventScreenView          = "screen_view"
	EventFeatureOpened       = "feature_opened"
)

// ClientEvents are the events the frontend is allowed to send through POST /api/events.
var ClientEvents = map[string]bool{
	EventScreenView:     true,
	EventFeatureOpened:  true,
	EventWorkoutStarted: true,
}

// Tracker records events. Implementations must never block the request path for long.
type Tracker interface {
	Track(ctx context.Context, userID *uuid.UUID, name string, props map[string]any)
}

// Noop discards events (tests, CLI tools).
type Noop struct{}

func (Noop) Track(context.Context, *uuid.UUID, string, map[string]any) {}
