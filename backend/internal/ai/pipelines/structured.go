// Package pipelines holds helpers shared by the non-chat AI pipelines (structured calls with prompts).
package pipelines

import (
	"context"
	"fmt"

	"looksmax/internal/agent"
	"looksmax/internal/ai/prompts"
	"looksmax/internal/llm"
)

// Call describes one structured LLM call.
type Call struct {
	Task      string // llm.Request.Task (routing, metrics, quota)
	Prompt    string // prompt template name; rendered with Data
	Data      map[string]any
	Locale    string      // added to Data as "Locale"
	User      llm.Message // the user turn (text and/or images)
	MaxTokens int
	Effort    llm.Effort
}

// Result carries metadata for tracing.
type Result struct {
	PromptVersion string
	Model         string
	Response      *llm.Response
}

// Structured renders the prompt, asks for JSON matching T's schema and validates it (one repair retry inside
// llm.GenerateJSON). The schema name is the task name.
func Structured[T any](ctx context.Context, c llm.Client, call Call, out *T, validate func(*T) error) (Result, error) {
	if c == nil {
		return Result{}, fmt.Errorf("pipelines: no LLM client configured")
	}
	data := map[string]any{}
	for k, v := range call.Data {
		data[k] = v
	}
	if call.Locale == "" {
		call.Locale = "en"
	}
	data["Locale"] = call.Locale
	system, version, err := prompts.Render(call.Prompt, data)
	if err != nil {
		return Result{}, err
	}
	if call.MaxTokens == 0 {
		call.MaxTokens = 8000
	}
	req := llm.Request{
		Task:      call.Task,
		System:    system,
		Messages:  []llm.Message{call.User},
		MaxTokens: call.MaxTokens,
		Effort:    call.Effort,
	}
	schema := llm.Schema{Name: call.Task, Schema: agent.SchemaFor[T]()}
	resp, err := llm.GenerateJSON(ctx, c, req, schema, out, validate)
	res := Result{PromptVersion: version, Response: resp}
	if resp != nil {
		res.Model = resp.Model
	}
	return res, err
}
