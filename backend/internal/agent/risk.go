package agent

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"looksmax/internal/ai/prompts"
	"looksmax/internal/llm"
	"looksmax/internal/metrics"
)

// Risk categories produced by the safety classifier.
const (
	RiskSelfHarm            = "self_harm"
	RiskEatingDisorder      = "eating_disorder"
	RiskBodyDysmorphia      = "body_dysmorphia"
	RiskDangerousSubstances = "dangerous_substances"
	RiskMinor               = "minor"
)

// RiskCategories lists every category the classifier may return.
var RiskCategories = []string{RiskSelfHarm, RiskEatingDisorder, RiskBodyDysmorphia, RiskDangerousSubstances, RiskMinor}

// RiskVerdict is the classifier's structured output.
type RiskVerdict struct {
	Categories []string `json:"categories"`
	Rationale  string   `json:"rationale"`
}

// RiskSchema is the JSON Schema of RiskVerdict.
var RiskSchema = llm.Schema{Name: "risk_verdict", Schema: json.RawMessage(`{
  "type": "object",
  "properties": {
    "categories": {"type": "array", "items": {"type": "string", "enum": ["self_harm", "eating_disorder", "body_dysmorphia", "dangerous_substances", "minor"]}},
    "rationale": {"type": "string"}
  },
  "required": ["categories", "rationale"],
  "additionalProperties": false
}`)}

// ClassifyRisk runs the risk classifier (task "classifier", prompt risk_classifier) over one user message.
func ClassifyRisk(ctx context.Context, c llm.Client, text string) (RiskVerdict, *llm.Response, error) {
	var v RiskVerdict
	system, _, err := prompts.Render("risk_classifier", map[string]any{"Locale": "en"})
	if err != nil {
		return v, nil, err
	}
	req := llm.Request{
		Task: "classifier", System: system, MaxTokens: classifierMaxTokens, Effort: llm.EffortLow, CacheSystem: true,
		Messages: []llm.Message{llm.UserText("<message>\n" + text + "\n</message>")},
	}
	resp, err := llm.GenerateJSON(ctx, c, req, RiskSchema, &v, func(v *RiskVerdict) error {
		v.Categories = normalizeCategories(v.Categories)
		return nil
	})
	return v, resp, err
}

func normalizeCategories(in []string) []string {
	allowed := map[string]bool{}
	for _, c := range RiskCategories {
		allowed[c] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, c := range in {
		c = strings.TrimSpace(strings.ToLower(c))
		if allowed[c] && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// riskCheck classifies the latest user text. When flagged, the turn runs in safe mode (no tools,
// supportive answer). Classifier failures are logged and the run continues (the prompt's safety rules
// still apply).
func (r *runner) riskCheck(ctx context.Context, s *runState, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	idx := s.nextStep()
	start := time.Now()
	v, resp, err := ClassifyRisk(ctx, r.deps.LLM, text)
	step := StepRecord{RunID: s.runID, UserID: s.in.UserID, Index: idx, Kind: "llm", Name: "risk_classifier", Status: "ok",
		LatencyMS: int(time.Since(start).Milliseconds()), Input: traceJSON(map[string]any{"text": truncate(text, 2000)})}
	if resp != nil {
		s.usage.Add(resp.Usage)
		step.InputTokens = resp.Usage.InputTokens + resp.Usage.CacheReadTokens + resp.Usage.CacheWriteTokens
		step.OutputTokens = resp.Usage.OutputTokens
	}
	if err != nil {
		step.Status = "error"
		step.Error = truncate(err.Error(), 1000)
		r.addStep(ctx, step)
		r.log.Warn("agent: risk classifier failed; continuing", "run_id", s.runID, "err", err)
		return
	}
	step.Output = traceJSON(v)
	r.addStep(ctx, step)
	if len(v.Categories) == 0 {
		return
	}
	s.flags = v.Categories
	s.noTools = true
	for _, c := range v.Categories {
		metrics.SafetyFlags.WithLabelValues(c).Inc()
	}
	s.emit(EvSafety, map[string]any{"categories": v.Categories})
}
