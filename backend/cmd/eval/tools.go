package main

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"looksmax/internal/agent"
)

// toolDescriptions mirrors the coach tool set implemented by the domain modules, so evals exercise tool
// selection with realistic names and descriptions. Handlers are stubs returning fixture data.
var toolDescriptions = map[string]string{
	"get_profile":                "Get the user's profile: age, sex, height, weight, activity level, goals, focus areas, budget, diet preferences, skin type and hair attributes.",
	"get_active_plan":            "Get the user's active improvement plan with its modules and recurring tasks.",
	"get_today_tasks":            "Get today's checklist tasks and their completion status.",
	"get_latest_analysis":        "Get the latest face analysis: area scores, strengths, improvements and quick wins.",
	"get_recent_logs":            "Get the user's recent logs of one kind (food, skin, workout, body) for the last N days.",
	"search_my_history":          "Search the user's own history (food, skin and workout logs, notes, past chats) by meaning.",
	"recall_memories":            "Recall long-term memories about the user relevant to a query.",
	"save_memory":                "Save a durable fact about the user (preference, constraint, goal, insight or event).",
	"forget_memory":              "Forget a saved memory by id.",
	"search_foods":               "Search the food catalog (Indonesian and common foods) with nutrition per portion.",
	"search_hairstyles":          "Search the hairstyle library by description, face shape, texture and maintenance.",
	"search_products":            "Search the skincare product catalog by need, ingredient or price tier.",
	"find_product_dupes":         "Find cheaper products with similar active ingredients to a given product.",
	"search_exercises":           "Search the exercise library by goal, muscle, equipment or level.",
	"find_exercise_alternatives": "Find alternative exercises for an exercise given available equipment and injuries.",
	"get_workout_history":        "Get the user's workout sessions and sets for the last N days.",
	"suggest_next_loads":         "Compute next-session weight and reps per exercise from the user's logs (progressive overload).",
	"log_workout_set":            "Log a completed workout set (exercise, reps, weight, RPE). Applied immediately; the user can undo.",
	"propose_workout_change":     "Propose a change to the workout program (deload, swap exercise, add or remove a day). The user must approve it.",
	"compute_nutrition_targets":  "Compute daily calorie and macro targets from the user's profile and goal, with safety floors applied.",
	"check_ingredient_conflicts": "Check skincare ingredients or products for conflicts and irritation risks when used together.",
	"analyze_food_photo":         "Analyze a food photo the user sent: detect items, portions and nutrition.",
	"prepare_food_log":           "Prepare foods the user ate (items with portions) as a meal draft. Not saved: the user reviews and saves it in Nutrition.",
	"propose_plan_change":        "Propose a change to the user's improvement plan (add, remove or reschedule tasks). The user must approve it.",
	"propose_routine_change":     "Propose a change to the user's AM/PM skincare routine. The user must approve it.",
}

// stubRegistry registers every coach tool with a permissive object schema and a handler that returns the
// scenario's mocked result for that tool (or an empty-data note).
func stubRegistry(mocks map[string]any) *agent.Registry {
	reg := agent.NewRegistry()
	for name, desc := range toolDescriptions {
		name, desc := name, desc
		kind, approval := agent.KindRead, agent.ApprovalAuto
		switch {
		case strings.HasPrefix(name, "propose_"):
			kind, approval = agent.KindWrite, agent.ApprovalConfirm
		case strings.HasPrefix(name, "log_"), name == "save_memory", name == "forget_memory":
			kind = agent.KindWrite
		case strings.HasPrefix(name, "compute_"), strings.HasPrefix(name, "check_"), strings.HasPrefix(name, "suggest_"):
			kind = agent.KindCompute
		}
		reg.Register(agent.Tool{
			Name: name, Description: desc, Label: name, Kind: kind, Approval: approval, Timeout: 10 * time.Second,
			InputSchema: json.RawMessage(`{"type":"object","additionalProperties":true}`),
			Handler: func(ctx context.Context, env agent.ToolEnv, input json.RawMessage) (agent.ToolResult, error) {
				result, ok := mocks[name]
				if !ok {
					result = map[string]any{"note": "no data available for this user"}
				}
				if approval == agent.ApprovalConfirm {
					var in map[string]any
					_ = json.Unmarshal(input, &in)
					summary, _ := in["summary"].(string)
					if summary == "" {
						summary = "Proposed change"
					}
					return agent.ToolResult{Content: result, Action: &agent.ProposedAction{
						Kind: strings.TrimPrefix(name, "propose_"), Summary: summary, Payload: in,
					}}, nil
				}
				return agent.ToolResult{Content: result}, nil
			},
		})
	}
	return reg
}
