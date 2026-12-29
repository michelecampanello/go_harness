package llm

import (
	"strings"
	"testing"
)

func TestFitRequestKeepsLatestTools(t *testing.T) {
	history := []Message{{Role: "system"}, {Role: "user", Content: "domanda"},
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "a"}, {ID: "b"}}},
		{Role: "tool", ToolCallID: "a", Content: strings.Repeat("x", 7000)}, {Role: "tool", ToolCallID: "b"},
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "c"}}}, {Role: "tool", ToolCallID: "c", Content: "ultimo"}}
	got, _, err := fitRequest(history, nil, 1400)
	if err != nil || len(got) != 4 || got[1].Content != "domanda" || got[2].ToolCalls[0].ID != "c" || got[3].Content != "ultimo" || history[2].ToolCalls[0].ID != "a" {
		t.Fatal(err, len(got))
	}
}

func TestOversizedToolResult(t *testing.T) {
	large := strings.Repeat("🌍", 4000)
	h := []Message{{Role: "system"}, {Role: "user", Content: "leggi"}, {Role: "assistant", ToolCalls: []ToolCall{{ID: "a"}, {ID: "b"}}}, {Role: "tool", ToolCallID: "a", Content: large}, {Role: "tool", ToolCallID: "b", Content: "ok"}}
	got, _, err := fitRequest(h, nil, 1400)
	if err != nil || len(got) != 5 || !strings.Contains(got[3].Content, "parziale") || strings.Contains(got[3].Content, "�") || got[4].Content != "ok" || h[3].Content != large {
		t.Fatal(err, len(got))
	}
}

func TestPreviewContext(t *testing.T) {
	h := []Message{{Role: "system"}, {Role: "user", Content: strings.Repeat("x", 9000)}, {Role: "assistant", Content: "ok"}}
	used, turns, output, err := PreviewContext(h, nil, 1400)
	if err != nil || turns != 0 || used <= 0 || output <= 0 || used+output > 1400 {
		t.Fatal(used, turns, output, err)
	}
	if _, turns, _, err := PreviewContext(h, nil, 0); err != nil || turns != 1 {
		t.Fatal(turns, err)
	}
}
