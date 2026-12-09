// Package agent is the self-hosted agent harness: tool registry, validated parallel tool execution,
// approval-gated writes, loop limits, SSE events and tracing.
//
// CONTRACT (Wave 0): Tool, ToolEnv, ToolResult, Registry, Profile, Runner, Event and ActionExecutor are shared
// by every module that exposes tools. The run loop itself is implemented in runtime.go (Agent A).
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/invopop/jsonschema"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/db"
)

type ToolKind string

const (
	KindRead    ToolKind = "read"    // no side effects; may run in parallel
	KindCompute ToolKind = "compute" // deterministic computation; may run in parallel
	KindWrite   ToolKind = "write"   // side effects; runs sequentially
)

type ApprovalPolicy string

const (
	// ApprovalAuto applies the write immediately (low-risk, undoable).
	ApprovalAuto ApprovalPolicy = "auto"
	// ApprovalConfirm turns the call into a pending action the user must approve in the UI.
	ApprovalConfirm ApprovalPolicy = "confirm"
)

// ToolEnv is everything a tool handler may use. Handlers must do all DB access through Tx (RLS scoped).
type ToolEnv struct {
	UserID         uuid.UUID
	Locale         string
	RunID          uuid.UUID
	ConversationID *uuid.UUID
	DB             *db.DB
	Logger         *slog.Logger
}

// Tx runs fn in a transaction bound to the tool's user.
func (e ToolEnv) Tx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	return e.DB.WithUserTx(ctx, e.UserID, fn)
}

// ProposedAction is returned by confirm-policy tools instead of performing the write.
type ProposedAction struct {
	Kind    string `json:"kind"`    // must have a registered ActionExecutor
	Summary string `json:"summary"` // one-line, user-facing, in the user's locale
	Payload any    `json:"payload"`
}

// ToolResult is what a handler returns.
type ToolResult struct {
	// Content is marshalled to JSON and shown to the model.
	Content any
	// Display is an optional UI payload streamed to the client (e.g. a Food Lens overlay card).
	Display any
	// Action, when set, is persisted as a pending action and surfaced as an approval card.
	Action *ProposedAction
	// Undo, when set, lets the user revert an auto-applied write ({kind, target_id}).
	Undo *UndoRef
}

type UndoRef struct {
	Kind     string    `json:"kind"`
	TargetID uuid.UUID `json:"target_id"`
}

type HandlerFunc func(ctx context.Context, env ToolEnv, input json.RawMessage) (ToolResult, error)

type Tool struct {
	Name        string
	Description string
	// Label is a short progress text for the UI, e.g. "Checking your food log". English; the client translates by tool name.
	Label       string
	Kind        ToolKind
	Approval    ApprovalPolicy
	Timeout     time.Duration
	InputSchema json.RawMessage
	Handler     HandlerFunc
}

// Spec is the declarative part of a tool definition used by NewTool.
type Spec struct {
	Name        string
	Description string
	Label       string
	Kind        ToolKind
	Approval    ApprovalPolicy
	Timeout     time.Duration
}

// NewTool builds a Tool whose input schema is generated from In (use `json` and `jsonschema` struct tags,
// e.g. `jsonschema:"description=...,enum=a,enum=b,minimum=1"`). Input is decoded strictly into In.
func NewTool[In any](spec Spec, fn func(ctx context.Context, env ToolEnv, in In) (ToolResult, error)) Tool {
	if spec.Timeout == 0 {
		spec.Timeout = 20 * time.Second
	}
	if spec.Approval == "" {
		spec.Approval = ApprovalAuto
	}
	return Tool{
		Name: spec.Name, Description: spec.Description, Label: spec.Label,
		Kind: spec.Kind, Approval: spec.Approval, Timeout: spec.Timeout,
		InputSchema: SchemaFor[In](),
		Handler: func(ctx context.Context, env ToolEnv, raw json.RawMessage) (ToolResult, error) {
			var in In
			if len(raw) == 0 {
				raw = json.RawMessage("{}")
			}
			if err := json.Unmarshal(raw, &in); err != nil {
				return ToolResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
			}
			return fn(ctx, env, in)
		},
	}
}

// SchemaFor generates a strict JSON Schema (additionalProperties:false, all non-omitempty fields required).
func SchemaFor[T any]() json.RawMessage {
	r := &jsonschema.Reflector{
		DoNotReference:             true,
		ExpandedStruct:             true,
		AllowAdditionalProperties:  false,
		RequiredFromJSONSchemaTags: false,
	}
	var zero T
	s := r.ReflectFromType(reflect.TypeOf(zero))
	s.Version = ""
	s.ID = ""
	b, err := json.Marshal(s)
	if err != nil {
		panic(fmt.Sprintf("agent: schema for %T: %v", zero, err))
	}
	return b
}

// ErrInvalidInput marks tool input that does not match the schema; it is returned to the model as an error result.
var ErrInvalidInput = fmt.Errorf("invalid tool input")

// Registry holds every tool by name. Profiles select a subset.
type Registry struct {
	tools   map[string]Tool
	actions map[string]ActionExecutor
	undos   map[string]UndoExecutor
}

func NewRegistry() *Registry {
	return &Registry{tools: map[string]Tool{}, actions: map[string]ActionExecutor{}, undos: map[string]UndoExecutor{}}
}

// Register adds tools; duplicate names panic (programming error).
func (r *Registry) Register(tools ...Tool) {
	for _, t := range tools {
		if _, dup := r.tools[t.Name]; dup {
			panic("agent: duplicate tool " + t.Name)
		}
		r.tools[t.Name] = t
	}
}

func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

// Subset returns the named tools in a stable order (stable order keeps the prompt-cache prefix stable).
func (r *Registry) Subset(names []string) ([]Tool, error) {
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	out := make([]Tool, 0, len(sorted))
	for _, n := range sorted {
		t, ok := r.tools[n]
		if !ok {
			return nil, fmt.Errorf("agent: unknown tool %q", n)
		}
		out = append(out, t)
	}
	return out, nil
}

// ActionExecutor applies an approved pending action deterministically (never via the LLM).
type ActionExecutor func(ctx context.Context, env ToolEnv, payload json.RawMessage) (result any, err error)

// RegisterAction binds a pending-action kind to its executor.
func (r *Registry) RegisterAction(kind string, exec ActionExecutor) {
	if _, dup := r.actions[kind]; dup {
		panic("agent: duplicate action " + kind)
	}
	r.actions[kind] = exec
}

func (r *Registry) Action(kind string) (ActionExecutor, bool) {
	a, ok := r.actions[kind]
	return a, ok
}

// UndoExecutor reverts an auto-applied write.
type UndoExecutor func(ctx context.Context, env ToolEnv, targetID uuid.UUID) error

// RegisterUndo binds an undo kind (ToolResult.Undo.Kind) to its executor.
func (r *Registry) RegisterUndo(kind string, exec UndoExecutor) {
	if _, dup := r.undos[kind]; dup {
		panic("agent: duplicate undo " + kind)
	}
	r.undos[kind] = exec
}

func (r *Registry) Undo(kind string) (UndoExecutor, bool) {
	u, ok := r.undos[kind]
	return u, ok
}

// Card is a typed UI card a tool may return as ToolResult.Display; the runner streams it as
// `card {kind, data}` and stores it as a Display of kind "card". Any other Display value is sent with the
// tool name as its kind (or its own "kind"/"data" keys when it is a map with those keys).
type Card struct {
	Kind string `json:"kind"`
	Data any    `json:"data"`
}
