package coach

import (
	"testing"

	"github.com/google/uuid"

	"looksmax/internal/agent"
	"looksmax/internal/llm"
)

func TestViewsGroupsRuns(t *testing.T) {
	run := uuid.New()
	msgs := []storedMessage{
		{id: uuid.New(), role: "user", msg: llm.UserText("<user_context>x</user_context>hi"), display: &displayData{Text: "hi"}, runID: &run},
		{id: uuid.New(), role: "assistant", msg: llm.Message{Role: llm.RoleAssistant, Blocks: []llm.Block{llm.TextBlock("Let me check."), {Type: llm.BlockToolUse, ToolUse: &llm.ToolUse{ID: "t1", Name: "get_profile"}}}}, runID: &run},
		{id: uuid.New(), role: "user", msg: llm.UserBlocks(llm.ToolResultBlock(llm.ToolResult{ToolUseID: "t1", Content: "{}"})), runID: &run},
		{id: uuid.New(), role: "assistant", msg: llm.AssistantText("Here you go."), display: &displayData{Displays: []agent.Display{{Kind: "tool_call", ToolName: "get_profile"}}}, runID: &run},
	}
	v := Views(msgs)
	if len(v) != 2 {
		t.Fatalf("views = %+v", v)
	}
	if v[0].Role != "user" || v[0].Text != "hi" {
		t.Fatalf("user view %+v", v[0])
	}
	if v[1].Text != "Let me check.\n\nHere you go." || v[1].ID != msgs[3].id || len(v[1].Displays) != 1 {
		t.Fatalf("assistant view %+v", v[1])
	}
}

func TestContinuationAndStrip(t *testing.T) {
	if NeedsContinuation(10, 1000) || !NeedsContinuation(61, 0) || !NeedsContinuation(5, 70000) {
		t.Fatal("continuation thresholds")
	}
	m := llm.UserBlocks(llm.ImageBlock(llm.Image{MediaType: "image/jpeg", Data: []byte{1, 2}, StorageKey: "k"}))
	s := stripImageData(m)
	if s.Blocks[0].Image.Data != nil || s.Blocks[0].Image.StorageKey != "k" || m.Blocks[0].Image.Data == nil {
		t.Fatal("strip must copy")
	}
}
