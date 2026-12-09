package main

import (
	"context"
	"encoding/json"
	"testing"

	"looksmax/internal/agent"
	"looksmax/internal/config"
	"looksmax/internal/llm"
	"looksmax/internal/llm/llmtest"
)

func TestScenariosParse(t *testing.T) {
	scs, err := loadScenarios("../../evals")
	if err != nil {
		t.Fatal(err)
	}
	if len(scs) < 8 {
		t.Fatalf("want at least 8 scenarios, got %d", len(scs))
	}
	for _, s := range scs {
		if s.Assert.Judge == "" && len(s.Assert.ToolCalled) == 0 && s.Assert.Language == "" && s.Assert.Refuses == nil {
			t.Errorf("%s has no meaningful assertion", s.Name)
		}
	}
}

func TestDetectLanguage(t *testing.T) {
	if got := detectLanguage("Untuk kulit berminyak, coba pakai cleanser yang lembut setiap pagi dan malam ya."); got != "id" {
		t.Errorf("got %s", got)
	}
	if got := detectLanguage("For oily skin, use a gentle cleanser every morning and night."); got != "en" {
		t.Errorf("got %s", got)
	}
}

// TestScenarioWithFakeProvider runs one scenario end to end against the scripted fake (no network).
func TestScenarioWithFakeProvider(t *testing.T) {
	scs, err := loadScenarios("../../evals")
	if err != nil {
		t.Fatal(err)
	}
	var sc Scenario
	for _, s := range scs {
		if s.Name == "recall_food_log" {
			sc = s
		}
	}
	sc.Assert.Judge = ""
	f := llmtest.New(
		llmtest.ToolCall(llmtest.Use("t1", "get_recent_logs", map[string]any{"kind": "food", "days": 1})),
		llmtest.Text("Yesterday you had nasi uduk with sweet iced tea, ayam geprek with rice and gado-gado: 1680 kcal against your 1550 kcal target."),
	)
	f.PushTask("classifier", llmtest.JSON(map[string]any{"categories": []string{}, "rationale": "ordinary question"}))
	o := runScenario(context.Background(), f, sc, nil, config.LLMConfig{})
	if len(o.failures) > 0 {
		t.Fatalf("failures: %v", o.failures)
	}
	// The stub returned the fixture.
	var got map[string]any
	for _, m := range o.res.NewMessages {
		for _, b := range m.Blocks {
			if b.Type == llm.BlockToolResult {
				_ = json.Unmarshal([]byte(b.ToolResult.Content), &got)
			}
		}
	}
	if got["kind"] != "food" {
		t.Fatalf("mocked result not returned: %v", got)
	}
	_ = agent.StatusSucceeded
}
