package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"looksmax/internal/ai/prompts"
	"looksmax/internal/metrics"
)

// GenerateJSON asks the model for JSON matching schema, decodes it into out and runs validate.
// On decode/validation failure it retries once with the error fed back to the model ("repair").
//
// CONTRACT (Wave 0): signature is fixed. Agent A owns the implementation (native vs prompt mode).
func GenerateJSON[T any](ctx context.Context, c Client, req Request, schema Schema, out *T, validate func(*T) error) (*Response, error) {
	return generateJSON(ctx, c, req, schema, out, func() error {
		if validate == nil {
			return nil
		}
		return validate(out)
	})
}

// generateJSON implements structured output for every provider:
//
//  1. the request carries ResponseSchema; each adapter applies it natively (constrained decoding) or, in
//     "prompt" mode, appends the schema to the system prompt;
//  2. the reply text is stripped of code fences, validated against the JSON Schema, decoded into out and
//     passed to validate;
//  3. on failure, ONE repair turn is sent (the model's reply + a user message rendered from the
//     structured_repair prompt with the error); a second failure returns ErrInvalidStructuredOutput.
//
// The returned Response is the last one received, with Usage summed over both calls.
var generateJSON = func(ctx context.Context, c Client, req Request, schema Schema, out any, validate func() error) (*Response, error) {
	req.ResponseSchema = &schema
	resp, err := c.Generate(ctx, req)
	if err != nil {
		return resp, err
	}
	perr := decodeStructured(resp, schema, out, validate)
	if perr == nil {
		return resp, nil
	}

	repairText, _, rerr := prompts.Render("structured_repair", map[string]any{
		"Locale":     "en",
		"Error":      truncateRunes(perr.Error(), 2000),
		"SchemaName": schema.Name,
		"Schema":     string(compactJSON(schema.Schema)),
	})
	if rerr != nil {
		return resp, errors.Join(ErrInvalidStructuredOutput, perr, rerr)
	}
	repair := req
	repair.Messages = append(append([]Message(nil), req.Messages...), repairAssistant(resp.Message), UserText(repairText))
	resp2, err := c.Generate(ctx, repair)
	if err != nil {
		metrics.LLMStructuredRepairs.WithLabelValues(req.Task, "error").Inc()
		if resp2 == nil {
			return resp, err
		}
		return resp2, err
	}
	resp2.Usage.Add(resp.Usage)
	if perr2 := decodeStructured(resp2, schema, out, validate); perr2 != nil {
		metrics.LLMStructuredRepairs.WithLabelValues(req.Task, "failed").Inc()
		return resp2, fmt.Errorf("%w: %v", ErrInvalidStructuredOutput, perr2)
	}
	metrics.LLMStructuredRepairs.WithLabelValues(req.Task, "repaired").Inc()
	return resp2, nil
}

// repairAssistant returns the model's previous turn for the repair conversation. Provider blocks
// (thinking) are kept unchanged; an empty reply becomes a placeholder so roles still alternate.
func repairAssistant(m Message) Message {
	if m.Role == "" {
		m.Role = RoleAssistant
	}
	hasText := strings.TrimSpace(m.Text()) != ""
	if !hasText {
		m = Message{Role: RoleAssistant, Blocks: append(append([]Block(nil), m.Blocks...), TextBlock("(no output)"))}
	}
	return m
}

func decodeStructured(resp *Response, schema Schema, out any, validate func() error) error {
	text := StripCodeFences(resp.Text())
	if text == "" {
		return errors.New("the reply was empty; expected a JSON object")
	}
	if !json.Valid([]byte(text)) {
		return fmt.Errorf("the reply is not valid JSON (starts with %q)", truncateRunes(text, 80))
	}
	if len(schema.Schema) > 0 {
		if err := ValidateJSON(schema.Schema, []byte(text)); err != nil {
			return err
		}
	}
	resetValue(out)
	if err := json.Unmarshal([]byte(text), out); err != nil {
		return fmt.Errorf("decode JSON: %v", err)
	}
	if validate != nil {
		if err := validate(); err != nil {
			return fmt.Errorf("validation: %v", err)
		}
	}
	return nil
}

func resetValue(out any) {
	v := reflect.ValueOf(out)
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v.Elem().SetZero()
	}
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
