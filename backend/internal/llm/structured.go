package llm

import (
	"context"
	"encoding/json"
	"errors"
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

// generateJSON is replaced by the full implementation (structured mode handling + repair).
var generateJSON = func(ctx context.Context, c Client, req Request, schema Schema, out any, validate func() error) (*Response, error) {
	req.ResponseSchema = &schema
	resp, err := c.Generate(ctx, req)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(resp.Text()), out); err != nil {
		return resp, errors.Join(ErrInvalidStructuredOutput, err)
	}
	if err := validate(); err != nil {
		return resp, errors.Join(ErrInvalidStructuredOutput, err)
	}
	return resp, nil
}
