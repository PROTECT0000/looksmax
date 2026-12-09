// Package metrics defines every Prometheus metric exported by the backend.
// All metrics live in one registry so dashboards (deploy/grafana) have a single source of truth.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

const ns = "looksmax"

var Registry = prometheus.NewRegistry()

var (
	// HTTP
	HTTPRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "http_requests_total", Help: "HTTP requests by chi route pattern.",
	}, []string{"route", "method", "status"})
	HTTPDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: ns, Name: "http_request_duration_seconds", Help: "HTTP request latency by route.",
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30},
	}, []string{"route", "method"})
	HTTPInFlight = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: ns, Name: "http_requests_in_flight", Help: "In-flight HTTP requests.",
	})

	// Jobs
	JobsProcessed = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "jobs_processed_total", Help: "Jobs processed by kind and outcome.",
	}, []string{"kind", "status"})
	JobDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: ns, Name: "job_duration_seconds", Help: "Job processing duration.",
		Buckets: []float64{.1, .5, 1, 2.5, 5, 10, 20, 30, 60, 120, 300},
	}, []string{"kind"})
	JobQueueDepth = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: ns, Name: "job_queue_depth", Help: "Queued/running jobs by kind.",
	}, []string{"kind", "status"})

	// LLM
	LLMRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "llm_requests_total", Help: "LLM calls by provider, model, task and status (ok|error|refusal|repaired).",
	}, []string{"provider", "model", "task", "status"})
	LLMDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: ns, Name: "llm_request_duration_seconds", Help: "LLM call latency.",
		Buckets: []float64{.25, .5, 1, 2, 4, 8, 15, 30, 60, 120, 300},
	}, []string{"provider", "model", "task"})
	LLMTimeToFirstToken = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: ns, Name: "llm_time_to_first_token_seconds", Help: "Streaming time to first token.",
		Buckets: []float64{.1, .25, .5, 1, 2, 4, 8, 15, 30},
	}, []string{"provider", "model", "task"})
	LLMTokens = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "llm_tokens_total", Help: "LLM tokens by direction (input|output|cache_read|cache_write).",
	}, []string{"provider", "model", "task", "direction"})
	LLMCostUSD = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "llm_cost_usd_total", Help: "Estimated LLM spend in USD.",
	}, []string{"provider", "model", "task"})
	LLMStructuredRepairs = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "llm_structured_repairs_total", Help: "Structured outputs that needed a repair retry, by outcome.",
	}, []string{"task", "outcome"})
	EmbeddingDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: ns, Name: "embedding_duration_seconds", Help: "Embedding request latency.",
		Buckets: []float64{.01, .05, .1, .25, .5, 1, 2, 5},
	}, []string{"model"})
	ImageGenRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "imagegen_requests_total", Help: "Image edit calls by provider, model, task and status (ok|error).",
	}, []string{"provider", "model", "task", "status"})
	ImageGenDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: ns, Name: "imagegen_duration_seconds", Help: "Image edit latency.",
		Buckets: []float64{.05, .25, 1, 2, 5, 10, 20, 30, 60, 90, 120},
	}, []string{"provider", "task"})

	// Agent harness
	AgentRuns = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "agent_runs_total", Help: "Agent runs by profile and final status.",
	}, []string{"profile", "status"})
	AgentRunSteps = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: ns, Name: "agent_run_steps", Help: "Model turns per agent run.",
		Buckets: []float64{1, 2, 3, 4, 5, 6, 8, 10, 12},
	}, []string{"profile"})
	AgentRunDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: ns, Name: "agent_run_duration_seconds", Help: "Agent run wall-clock time.",
		Buckets: []float64{1, 2, 5, 10, 20, 30, 60, 120, 300},
	}, []string{"profile"})
	AgentToolCalls = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "agent_tool_calls_total", Help: "Tool calls by tool and status (ok|error|invalid_input|timeout|pending_approval).",
	}, []string{"tool", "status"})
	AgentToolDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: ns, Name: "agent_tool_duration_seconds", Help: "Tool execution latency.",
		Buckets: []float64{.005, .01, .05, .1, .25, .5, 1, 2.5, 5, 10, 30},
	}, []string{"tool"})
	SafetyFlags = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "safety_flags_total", Help: "Risk classifier flags by category.",
	}, []string{"category"})
	PendingActions = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "pending_actions_total", Help: "Agent-proposed actions by kind and decision.",
	}, []string{"kind", "decision"})

	// Vector search
	VectorSearchDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: ns, Name: "vector_search_duration_seconds", Help: "Hybrid search latency by corpus.",
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1},
	}, []string{"corpus"})

	// Business
	Signups = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: ns, Name: "signups_total", Help: "User registrations.",
	})
	OnboardingCompleted = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: ns, Name: "onboarding_completed_total", Help: "Completed onboardings.",
	})
	TasksCompleted = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "tasks_completed_total", Help: "Daily plan tasks completed by module.",
	}, []string{"module"})
	FoodLensScans = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "foodlens_scans_total", Help: "Food Lens scans by outcome (ready|rejected|failed|logged).",
	}, []string{"status"})
	FoodLensCorrection = prometheus.NewHistogram(prometheus.HistogramOpts{
		Namespace: ns, Name: "foodlens_kcal_correction_ratio", Help: "abs(final-ai)/ai kcal per logged item, a proxy for estimation accuracy.",
		Buckets: []float64{0, .05, .1, .2, .3, .5, .75, 1, 2},
	})
	WorkoutSessions = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: ns, Name: "workout_sessions_total", Help: "Completed workout sessions.",
	})
	AnalyticsEvents = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: ns, Name: "analytics_events_total", Help: "Product analytics events ingested by source.",
	}, []string{"source"})
)

func init() {
	Registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		HTTPRequests, HTTPDuration, HTTPInFlight,
		JobsProcessed, JobDuration, JobQueueDepth,
		LLMRequests, LLMDuration, LLMTimeToFirstToken, LLMTokens, LLMCostUSD, LLMStructuredRepairs, EmbeddingDuration,
		ImageGenRequests, ImageGenDuration,
		AgentRuns, AgentRunSteps, AgentRunDuration, AgentToolCalls, AgentToolDuration, SafetyFlags, PendingActions,
		VectorSearchDuration,
		Signups, OnboardingCompleted, TasksCompleted, FoodLensScans, FoodLensCorrection, WorkoutSessions, AnalyticsEvents,
	)
}
