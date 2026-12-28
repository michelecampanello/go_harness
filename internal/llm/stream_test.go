package llm

import (
	"fmt"
	"localharness/internal/config"
	"strings"
	"testing"
)

func TestStream(t *testing.T) {
	var visible strings.Builder
	c := NewClient("test")
	c.OnText = func(s string) { visible.WriteString(s) }
	input := `data: {"choices":[{"delta":{"reasoning_content":"privato","content":"Ci"}}]}

data: {"choices":[{"delta":{"content":"ao","tool_calls":[{"index":0,"id":"x","function":{"name":"read_file","arguments":"{"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"}"}}]},"finish_reason":"tool_calls"}]}

data: {"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":3}}

data: [DONE]

`
	m, finish, err := c.readStream(strings.NewReader(input))
	if err != nil || finish != "tool_calls" || visible.String() != "Ciao" || m.Content != "Ciao" || m.Reasoning != "privato" || len(m.ToolCalls) != 1 || m.ToolCalls[0].Function.Arguments != "{}" || c.Meter != (Stats{Requests: 1, Input: 12, Output: 3}) {
		t.Fatal(m, finish, err, c.Meter)
	}
	for _, bad := range []string{strings.Split(input, "data: [DONE]")[0], "data: [DONE]", "data: invalid", "data: {\"error\":{\"message\":\"errore\"}}"} {
		if _, _, err := c.readStream(strings.NewReader(bad)); err == nil || c.Meter.Requests != 1 {
			t.Fatal(bad)
		}
	}
}

func TestBudget(t *testing.T) {
	messages := []Message{{Role: "system"}, {Role: "user"}, {Role: "assistant", ToolCalls: []ToolCall{{ID: "a"}}}, {Role: "tool", ToolCallID: "a", Content: strings.Repeat("x", 6000)}, {Role: "assistant"}, {Role: "user", Content: "ora"}}
	got, limit, err := fitPrompt(messages, nil, 1600)
	if err != nil || len(got) != 2 || got[0].Role != "system" || got[1].Content != "ora" || limit < 512 || limit >= 1600 {
		t.Fatal(got, limit, err)
	}
	if _, _, err := fitPrompt(messages[:4], nil, 1600); err == nil {
		t.Fatal("turno in corso troncato")
	}
	if got, limit, err := fitPrompt(messages, nil, 8192); err != nil || len(got) != 6 || limit != 2048 {
		t.Fatal(len(got), limit, err)
	}
}

func TestExpandedContext(t *testing.T) {
	messages := []Message{{Role: "system"}, {Role: "user", Content: "prima"}, {Role: "assistant", ToolCalls: []ToolCall{{ID: "a"}}}, {Role: "tool", ToolCallID: "a", Content: strings.Repeat("x", 60000)}, {Role: "assistant", Content: "risposta"}, {Role: "user", Content: "ora"}}
	got, limit, err := fitPrompt(messages, nil, 32768)
	if err != nil || len(got) != 6 || limit != 4096 {
		t.Fatal(len(got), limit, err)
	}
	got, _, err = fitPrompt(messages, nil, 4096)
	if err != nil || len(got) != 4 || got[1].Content != "prima" || got[2].Content != "risposta" || got[3].Content != "ora" || messages[2].ToolCalls[0].ID != "a" {
		t.Fatal(len(got), err)
	}
}

func TestStreamToolIndices(t *testing.T) {
	var input strings.Builder
	add := func(index int, fragment string) {
		fmt.Fprintf(&input, `data: {"choices":[{"delta":{"tool_calls":[{"index":%d,"function":{"arguments":%q}}]},"finish_reason":"tool_calls"}]}`+"\n", index, fragment)
	}
	add(1000000000, "{")
	add(8, "[]")
	add(1000000000, "}")
	input.WriteString("data: [DONE]\n")
	c := NewClient("test")
	m, _, err := c.readStream(strings.NewReader(input.String()))
	if err != nil || len(m.ToolCalls) != 2 || m.ToolCalls[0].Function.Arguments != "[]" || m.ToolCalls[1].Function.Arguments != "{}" {
		t.Fatal(m, err)
	}
	input.Reset()
	for i := 0; i <= config.ToolSettings().CallsPerStep; i++ {
		add(i, "{}")
	}
	if m, _, err := c.readStream(strings.NewReader(input.String())); err != ErrToolLimit || len(m.ToolCalls) != 0 {
		t.Fatal(m, err)
	}
	input.Reset()
	add(-1, "{}")
	if _, _, err := c.readStream(strings.NewReader(input.String())); err == nil || err == ErrToolLimit {
		t.Fatal(err)
	}
}
