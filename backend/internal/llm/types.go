// Package llm is a provider-neutral client for chat models (Anthropic-compatible and OpenAI-compatible APIs)
// and OpenAI-compatible embedding endpoints.
//
// CONTRACT (Wave 0): the types and interfaces in this file are shared by every module. Provider adapters,
// structured-output helpers, routing and instrumentation are implemented in sibling files.
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

type BlockType string

const (
	BlockText       BlockType = "text"
	BlockImage      BlockType = "image"
	BlockToolUse    BlockType = "tool_use"
	BlockToolResult BlockType = "tool_result"
	// BlockOpaque carries provider-specific blocks (e.g. Anthropic thinking blocks) that must be replayed
	// unchanged on later turns. Other providers ignore them.
	BlockOpaque BlockType = "opaque"
)

// Block is one piece of message content. Exactly one payload field is set, matching Type.
type Block struct {
	Type       BlockType   `json:"type"`
	Text       string      `json:"text,omitempty"`
	Image      *Image      `json:"image,omitempty"`
	ToolUse    *ToolUse    `json:"tool_use,omitempty"`
	ToolResult *ToolResult `json:"tool_result,omitempty"`
	Opaque     *Opaque     `json:"opaque,omitempty"`
	// Citations are the sources a text block cites (e.g. web search results). Text blocks only.
	Citations []Citation `json:"citations,omitempty"`
}

// Image is sent inline (base64). When persisted, Data is dropped and StorageKey is used to reload it.
type Image struct {
	MediaType  string `json:"media_type"`
	Data       []byte `json:"data,omitempty"`
	StorageKey string `json:"storage_key,omitempty"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
}

type ToolUse struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

type ToolResult struct {
	ToolUseID string `json:"tool_use_id"`
	Content   string `json:"content"` // usually JSON text
	IsError   bool   `json:"is_error,omitempty"`
}

type Opaque struct {
	Provider string          `json:"provider"`
	Raw      json.RawMessage `json:"raw"`
}

type Message struct {
	Role   Role    `json:"role"`
	Blocks []Block `json:"blocks"`
}

// Convenience constructors.
func TextBlock(s string) Block      { return Block{Type: BlockText, Text: s} }
func ImageBlock(img Image) Block    { return Block{Type: BlockImage, Image: &img} }
func UserText(s string) Message     { return Message{Role: RoleUser, Blocks: []Block{TextBlock(s)}} }
func UserBlocks(b ...Block) Message { return Message{Role: RoleUser, Blocks: b} }
func AssistantText(s string) Message {
	return Message{Role: RoleAssistant, Blocks: []Block{TextBlock(s)}}
}
func ToolResultBlock(r ToolResult) Block { return Block{Type: BlockToolResult, ToolResult: &r} }

// Text concatenates the text blocks of a message.
func (m Message) Text() string {
	var sb strings.Builder
	for _, b := range m.Blocks {
		if b.Type == BlockText {
			sb.WriteString(b.Text)
		}
	}
	return sb.String()
}

// ToolUses returns the tool calls in a message, in order.
func (m Message) ToolUses() []ToolUse {
	var out []ToolUse
	for _, b := range m.Blocks {
		if b.Type == BlockToolUse && b.ToolUse != nil {
			out = append(out, *b.ToolUse)
		}
	}
	return out
}

// ToolDef describes a tool to the model. InputSchema is a JSON Schema object with additionalProperties:false.
type ToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
}

// Effort maps to Anthropic output_config.effort; OpenAI-compatible adapters map it to reasoning_effort when supported.
type Effort string

const (
	EffortLow    Effort = "low"
	EffortMedium Effort = "medium"
	EffortHigh   Effort = "high"
	EffortXHigh  Effort = "xhigh"
	EffortMax    Effort = "max"
)

// Schema constrains the final answer to JSON matching Schema (structured output).
type Schema struct {
	Name   string          `json:"name"`
	Schema json.RawMessage `json:"schema"`
}

type Request struct {
	// Task names the feature making the call (e.g. "coach", "food_detect", "face_observe").
	// It selects the model via LLM_MODEL_OVERRIDES and labels metrics, traces and quotas.
	Task string
	// Model overrides routing when non-empty.
	Model     string
	System    string
	Messages  []Message
	Tools     []ToolDef
	MaxTokens int
	Effort    Effort
	// Fast requests faster output (Anthropic speed "fast" on supported models); others ignore it.
	Fast bool
	// ResponseSchema requests structured output (see GenerateJSON).
	ResponseSchema *Schema
	// CacheSystem marks the system prompt + tools as a stable, cacheable prefix (Anthropic prompt caching).
	CacheSystem bool
	// ServerTools are provider-executed tools (e.g. Anthropic web search). Adapters without support ignore them.
	ServerTools []ServerTool
	// Container is the provider container id to reuse (server tools with code execution / dynamic
	// filtering); pass Response.Container from the previous call of the same turn.
	Container string
}

type StopReason string

const (
	StopEndTurn   StopReason = "end_turn"
	StopToolUse   StopReason = "tool_use"
	StopMaxTokens StopReason = "max_tokens"
	StopRefusal   StopReason = "refusal"
	// StopPauseTurn: a server-tool loop paused; re-send the conversation including the paused assistant
	// message (no new user message) to let the provider resume.
	StopPauseTurn StopReason = "pause_turn"
	StopOther     StopReason = "other"
)

type Usage struct {
	InputTokens      int `json:"input_tokens"`
	OutputTokens     int `json:"output_tokens"`
	CacheReadTokens  int `json:"cache_read_tokens"`
	CacheWriteTokens int `json:"cache_write_tokens"`
	// WebSearchRequests counts server-side web searches (billed per search).
	WebSearchRequests int `json:"web_search_requests,omitempty"`
}

func (u *Usage) Add(o Usage) {
	u.InputTokens += o.InputTokens
	u.OutputTokens += o.OutputTokens
	u.CacheReadTokens += o.CacheReadTokens
	u.CacheWriteTokens += o.CacheWriteTokens
	u.WebSearchRequests += o.WebSearchRequests
}

type Response struct {
	Message    Message    `json:"message"` // role assistant; includes opaque blocks that must be replayed
	StopReason StopReason `json:"stop_reason"`
	Usage      Usage      `json:"usage"`
	Provider   string     `json:"provider"`
	Model      string     `json:"model"`
	// Container is the provider container id used by server tools, if any (see Request.Container).
	Container string `json:"container,omitempty"`
}

func (r *Response) Text() string        { return r.Message.Text() }
func (r *Response) ToolUses() []ToolUse { return r.Message.ToolUses() }

type EventType string

const (
	EventTextDelta    EventType = "text_delta"
	EventToolUseStart EventType = "tool_use_start" // ToolUse has ID and Name
	EventToolUseStop  EventType = "tool_use_stop"  // ToolUse is complete (Input set)
	// EventServerToolUse: a provider-executed tool call is complete (ServerTool: ID, Name, Input).
	EventServerToolUse EventType = "server_tool_use"
	// EventServerToolResult: a provider-executed tool returned (ServerTool: ID = tool use id, Name,
	// Results or ErrorCode).
	EventServerToolResult EventType = "server_tool_result"
)

type StreamEvent struct {
	Type    EventType
	Text    string
	ToolUse *ToolUse
	// ServerTool is set for EventServerToolUse / EventServerToolResult.
	ServerTool *ServerToolEvent
}

// Client talks to one chat model provider.
type Client interface {
	Generate(ctx context.Context, req Request) (*Response, error)
	// Stream calls onEvent for incremental output and returns the complete response.
	Stream(ctx context.Context, req Request, onEvent func(StreamEvent)) (*Response, error)
	Provider() string
}

// Embedder turns texts into vectors (OpenAI-compatible /embeddings).
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
	Dim() int
	Model() string
}

var (
	// ErrRefusal is returned when the model declines (stop_reason "refusal") and no fallback answered.
	ErrRefusal = errors.New("llm: model refused the request")
	// ErrQuotaExceeded is returned by the instrumented client when the user's daily AI quota is used up.
	ErrQuotaExceeded = errors.New("llm: daily AI quota exceeded")
	// ErrInvalidStructuredOutput is returned when structured output still fails validation after repair.
	ErrInvalidStructuredOutput = errors.New("llm: structured output failed validation")
)
