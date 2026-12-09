package app

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"looksmax/internal/agent"
	"looksmax/internal/ai/prompts"
)

func TestRegisterToolsAndProfiles(t *testing.T) {
	reg := agent.NewRegistry()
	d := &Deps{}
	RegisterTools(reg, d)
	tools, err := reg.Subset(CoachTools)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != len(CoachTools) {
		t.Fatalf("coach tools = %d", len(tools))
	}
	for _, tool := range tools {
		var schema map[string]any
		if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
			t.Fatalf("%s schema: %v", tool.Name, err)
		}
		if schema["type"] != "object" || schema["additionalProperties"] != false {
			t.Errorf("%s: schema must be a closed object: %s", tool.Name, tool.InputSchema)
		}
		if tool.Label == "" || tool.Description == "" || tool.Kind == "" {
			t.Errorf("%s: label, description and kind are required", tool.Name)
		}
		if strings.Count(string(tool.InputSchema), "(") != strings.Count(string(tool.InputSchema), ")") {
			t.Errorf("%s: description truncated at a comma (escape commas in jsonschema tags): %s", tool.Name, tool.InputSchema)
		}
		if testing.Verbose() && tool.Name == "search_foods" {
			t.Logf("%s", tool.InputSchema)
		}
	}
	for _, kind := range []string{"plan_change", "routine_change", "workout_change"} {
		if _, ok := reg.Action(kind); !ok {
			t.Errorf("missing action executor %s", kind)
		}
	}
	for _, kind := range []string{"food_log", "workout_set", "memory"} {
		if _, ok := reg.Undo(kind); !ok {
			t.Errorf("missing undo executor %s", kind)
		}
	}
	names := make([]string, 0)
	for name, p := range Profiles() {
		names = append(names, name)
		if _, err := reg.Subset(p.Tools); err != nil {
			t.Errorf("profile %s: %v", name, err)
		}
		if name != "coach" { // coach prompt is owned by the AI core
			if _, _, err := prompts.Render(p.Prompt, map[string]any{"Locale": "en"}); err != nil {
				t.Errorf("profile %s prompt: %v", name, err)
			}
		}
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "analysis_reviewer,coach,food_logger,meal_planner,plan_builder,workout_builder" {
		t.Fatalf("profiles = %v", names)
	}
	if c := Profiles()["coach"]; !c.RiskCheck || c.MaxSteps != 8 || c.Effort != "medium" || c.Prompt != "coach" {
		t.Fatalf("coach profile %+v", c)
	}
}
