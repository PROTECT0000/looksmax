// Package imagegen edits images with a generative model (e.g. the hairstyle try-on). The OpenRouter client is
// used when an API key is configured; otherwise a deterministic offline placeholder stands in.
package imagegen

import (
	"context"
	"errors"
	"fmt"
	"time"

	"looksmax/internal/config"
	"looksmax/internal/metrics"
)

// Input is one source image.
type Input struct {
	Bytes []byte
	MIME  string
}

// EditRequest asks the model to edit the input images according to Prompt.
type EditRequest struct {
	Task   string // metrics label, e.g. hair_preview
	Prompt string
	Images []Input
}

// Result is the edited image.
type Result struct {
	Bytes []byte
	MIME  string
	Model string
}

// Editor edits images.
type Editor interface {
	Edit(ctx context.Context, req EditRequest) (Result, error)
	Name() string
}

// Provider names.
const (
	ProviderOpenRouter  = "openrouter"
	ProviderPlaceholder = "placeholder"
)

// ErrNoImage means the provider answered without an image.
var ErrNoImage = errors.New("imagegen: the model returned no image")

// StatusError is a non-2xx provider response.
type StatusError struct {
	Code    int
	Message string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("imagegen: provider returned %d: %s", e.Code, e.Message)
}

// Retryable reports whether an edit error may succeed on retry (timeouts, rate limits, 5xx).
func Retryable(err error) bool {
	if errors.Is(err, ErrNoImage) {
		return false
	}
	var se *StatusError
	if errors.As(err, &se) {
		return se.Code == 429 || se.Code >= 500
	}
	return true
}

// New builds the configured editor (instrumented): OpenRouter when an API key is set, else the placeholder.
func New(cfg config.ImageGenConfig) Editor {
	if cfg.APIKey == "" {
		return Instrument(Placeholder{}, "")
	}
	return Instrument(&OpenRouter{BaseURL: cfg.BaseURL, APIKey: cfg.APIKey, Model: cfg.Model}, cfg.Model)
}

// Instrument records imagegen_requests_total and imagegen_duration_seconds around e.
func Instrument(e Editor, model string) Editor {
	return instrumented{e, model}
}

type instrumented struct {
	Editor
	model string
}

func (i instrumented) Edit(ctx context.Context, req EditRequest) (Result, error) {
	start := time.Now()
	res, err := i.Editor.Edit(ctx, req)
	model, status := i.model, "ok"
	if res.Model != "" {
		model = res.Model
	}
	if err != nil {
		status = "error"
	}
	metrics.ImageGenRequests.WithLabelValues(i.Name(), model, req.Task, status).Inc()
	metrics.ImageGenDuration.WithLabelValues(i.Name(), req.Task).Observe(time.Since(start).Seconds())
	return res, err
}
