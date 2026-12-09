package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"looksmax/internal/ai/prompts"
	"looksmax/internal/llm"
)

// Summarize condenses a conversation into a short summary (prompt summarize_conversation) so a new
// thread can start from it instead of editing old history.
func Summarize(ctx context.Context, c llm.Client, msgs []llm.Message, locale string) (string, error) {
	if locale == "" {
		locale = "en"
	}
	system, _, err := prompts.Render("summarize_conversation", map[string]any{"Locale": locale})
	if err != nil {
		return "", err
	}
	transcript := Transcript(msgs)
	if strings.TrimSpace(transcript) == "" {
		return "", errors.New("agent: nothing to summarize")
	}
	resp, err := c.Generate(ctx, llm.Request{
		Task: "summarize", System: system, MaxTokens: 2048, Effort: llm.EffortLow,
		Messages: []llm.Message{llm.UserText("<transcript>\n" + transcript + "\n</transcript>\n\nSummarize this conversation.")},
	})
	if err != nil {
		return "", err
	}
	out := strings.TrimSpace(resp.Text())
	if out == "" {
		return "", errors.New("agent: empty summary")
	}
	return out, nil
}

// Transcript renders messages as plain text for summaries and judges: user/assistant text, tool calls
// and abbreviated tool results; images become "[photo]" and provider-specific blocks are skipped.
func Transcript(msgs []llm.Message) string {
	var sb strings.Builder
	for _, m := range msgs {
		var parts []string
		for _, b := range m.Blocks {
			switch b.Type {
			case llm.BlockText:
				if t := strings.TrimSpace(b.Text); t != "" {
					parts = append(parts, t)
				}
			case llm.BlockImage:
				parts = append(parts, "[photo]")
			case llm.BlockOpaque:
				if sb, ok := llm.ParseServerBlock(b.Opaque); ok && sb.Type == "server_tool_use" {
					parts = append(parts, fmt.Sprintf("[web search %s]", truncate(string(sb.Input), 300)))
				}
			case llm.BlockToolUse:
				if b.ToolUse != nil {
					parts = append(parts, fmt.Sprintf("[called %s %s]", b.ToolUse.Name, truncate(string(b.ToolUse.Input), 300)))
				}
			case llm.BlockToolResult:
				if b.ToolResult != nil {
					prefix := "[tool result"
					if b.ToolResult.IsError {
						prefix = "[tool error"
					}
					parts = append(parts, prefix+": "+truncate(b.ToolResult.Content, 500)+"]")
				}
			}
		}
		if len(parts) == 0 {
			continue
		}
		role := "User"
		if m.Role == llm.RoleAssistant {
			role = "Coach"
		}
		sb.WriteString(role + ": " + strings.Join(parts, "\n") + "\n\n")
	}
	return strings.TrimSpace(sb.String())
}
