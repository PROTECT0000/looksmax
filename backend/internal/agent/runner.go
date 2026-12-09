package agent

import (
	"context"

	"github.com/google/uuid"

	"looksmax/internal/llm"
)

// Profile configures one kind of agent (coach, plan_builder, workout_builder, ...).
type Profile struct {
	Name string
	// Prompt is the prompt template name under internal/ai/prompts (latest version is used).
	Prompt    string
	Task      string // llm.Request.Task for routing/metrics
	Tools     []string
	Effort    llm.Effort
	MaxSteps  int // model turns per run; default 8
	MaxTokens int // per model turn
	// TokenBudget caps input+output tokens across the whole run; 0 = no cap.
	TokenBudget int
	// Structured, when set, makes the final answer a JSON object matching this schema.
	Structured *llm.Schema
	// RiskCheck runs the safety classifier on the latest user message before the loop.
	RiskCheck bool
	// ServerTools are provider-executed tools (e.g. {Type: "web_search", MaxUses: 5}); Anthropic only.
	ServerTools []llm.ServerTool
}

type RunInput struct {
	Profile        string
	UserID         uuid.UUID
	Locale         string
	ConversationID *uuid.UUID
	// History is the prior conversation (append-only, replayed unchanged).
	History []llm.Message
	// Input is the new user message for this run.
	Input llm.Message
	// Context is the per-user dynamic context (profile snapshot, date/time) rendered after the cached prefix.
	Context string
	// PromptData is passed to the profile's prompt template.
	PromptData map[string]any
	// Instant runs a fast turn: low effort and no web search. Regular tools stay available.
	Instant bool
}

type RunResult struct {
	RunID uuid.UUID
	// NewMessages are the messages produced in this run, starting with Input; append them to History.
	NewMessages []llm.Message
	FinalText   string
	Usage       llm.Usage
	Steps       int
	Status      string // succeeded | limited | failed | cancelled
	SafetyFlags []string
	// Displays are UI payloads produced by tools during the run (cards, overlays, action proposals).
	Displays []Display
}

// Display is a UI artifact produced during a run, persisted alongside the assistant message.
type Display struct {
	Kind      string `json:"kind"` // tool_call | action | card | undo
	ToolName  string `json:"tool_name,omitempty"`
	ToolUseID string `json:"tool_use_id,omitempty"`
	Data      any    `json:"data,omitempty"`
}

// EventType values are sent to the browser over SSE.
type EventType string

const (
	EvRunStarted     EventType = "run_started"
	EvTextDelta      EventType = "text_delta"
	EvToolStarted    EventType = "tool_started"
	EvToolFinished   EventType = "tool_finished"
	EvActionProposed EventType = "action_proposed"
	EvCard           EventType = "card"
	EvSafety         EventType = "safety"
	EvMessageDone    EventType = "message_done"
	EvError          EventType = "error"
)

type Event struct {
	Type EventType `json:"type"`
	Data any       `json:"data,omitempty"`
}

// Runner executes agent runs.
type Runner interface {
	Run(ctx context.Context, in RunInput, emit func(Event)) (*RunResult, error)
	// DecideAction approves or rejects a pending action; approval runs its ActionExecutor.
	DecideAction(ctx context.Context, userID uuid.UUID, actionID uuid.UUID, approve bool) (status string, result any, err error)
}
