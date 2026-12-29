package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localharness/internal/config"
	"localharness/internal/llm"
	"localharness/internal/workspace"
)

func testWorkspace(t *testing.T) *workspace.Workspace {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("ciao dal progetto"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return &workspace.Workspace{Root: root}
}

func TestAgentToolRoundtrip(t *testing.T) {
	w := testWorkspace(t)
	count := 0
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []llm.Message  `json:"messages"`
			Tools    []llm.ToolSpec `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			http.Error(rw, "bad JSON", 400)
			return
		}
		if len(req.Tools) != len(w.Specs()) {
			t.Error("missing tools")
		}
		count++
		rw.Header().Set("Content-Type", "application/json")
		if count == 1 {
			rw.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call1","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"hello.txt\"}"}}]},"finish_reason":"tool_calls"}]}`))
			return
		}
		last := req.Messages[len(req.Messages)-1]
		if last.Role != "tool" || last.ToolCallID != "call1" || last.Content != "ciao dal progetto" {
			t.Errorf("wrong tool result: %+v", last)
		}
		rw.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"Letto!"},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()
	c := llm.NewClient("mock")
	c.Endpoint = server.URL
	a := Agent{Client: c, Tools: w}
	got, err := a.Ask(context.Background(), "Leggi hello.txt")
	if err != nil || got != "Letto!" {
		t.Fatalf("reply=%q err=%v", got, err)
	}
	if len(a.History) != 5 {
		t.Fatalf("unexpected history size: %d", len(a.History))
	}
	a.Reset()
	if len(a.History) != 1 {
		t.Fatal("reset failed")
	}
}

type completionFunc func([]llm.Message) llm.Message

func (f completionFunc) Complete(_ context.Context, messages []llm.Message, _ []llm.ToolSpec) (llm.Message, string, error) {
	return f(messages), "stop", nil
}

func TestContextTurns(t *testing.T) {
	a := Agent{ContextTurns: 1, History: []llm.Message{
		{Role: "system"}, {Role: "user", Content: "vecchia"}, {Role: "assistant"},
		{Role: "user", Content: "recente"}, {Role: "assistant", ToolCalls: []llm.ToolCall{{ID: "1"}}}, {Role: "tool", ToolCallID: "1"}, {Role: "assistant"},
	}}
	a.Client = completionFunc(func(m []llm.Message) llm.Message {
		if len(m) != 6 || m[0].Role != "system" || m[1].Content != "recente" || m[2].ToolCalls[0].ID != m[3].ToolCallID || m[5].Content != "ora" {
			t.Fatalf("%+v", m)
		}
		return llm.Message{Role: "assistant", Content: "ok"}
	})
	if _, err := a.Ask(context.Background(), "ora"); err != nil {
		t.Fatal(err)
	}
	if len(a.History) != 9 || a.History[1].Content != "vecchia" {
		t.Fatal(a.History)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.Client = completionFunc(func([]llm.Message) llm.Message {
		cancel()
		return llm.Message{Role: "assistant", Content: "tardi"}
	})
	if _, err := a.Ask(ctx, "annulla"); err != context.Canceled || len(a.History) != 9 {
		t.Fatal(err, a.History)
	}
}

func TestLongAgentTurn(t *testing.T) {
	for _, steps := range []int{0, 32, 9} {
		calls := 0
		a := Agent{MaxSteps: steps, Tools: testWorkspace(t)}
		a.Client = completionFunc(func(history []llm.Message) llm.Message {
			calls++
			if calls == 10 {
				if len(history) != 20 || history[19].Content != "ciao dal progetto" {
					t.Fatal("risultati persi")
				}
				if strings.Contains(history[0].Content, "limite di iterazioni") != (steps == 9) {
					t.Fatal("sintesi inattesa")
				}
				return llm.Message{Role: "assistant", Content: "finito"}
			}
			return llm.Message{Role: "assistant", ToolCalls: []llm.ToolCall{{ID: "call", Function: llm.FunctionCall{Name: "read_file", Arguments: fmt.Sprintf(`{"path":"hello.txt","offset":%d}`, 9-calls)}}}}
		})
		got, err := a.Ask(context.Background(), "leggi")
		if err != nil || got != "finito" || len(a.History) != 21 || a.History[0].Content != systemPrompt {
			t.Fatal(err, got)
		}
	}
}

func TestRepeatedCallsConclude(t *testing.T) {
	a := Agent{Tools: testWorkspace(t)}
	n := 0
	a.Client = completionFunc(func(h []llm.Message) llm.Message {
		n++
		if n == 3 && !strings.Contains(h[0].Content, "cambia strategia") {
			t.Fatal("avviso assente")
		}
		if n == 4 {
			if !strings.Contains(h[0].Content, "senza progressi") {
				t.Fatal("sintesi assente")
			}
			return llm.Message{Role: "assistant", Content: "fine"}
		}
		return llm.Message{Role: "assistant", ToolCalls: []llm.ToolCall{{ID: fmt.Sprint(n), Function: llm.FunctionCall{Name: "read_file", Arguments: `{"path":"hello.txt"}`}}}}
	})
	if got, err := a.Ask(context.Background(), "leggi"); err != nil || got != "fine" || a.History[0].Content != systemPrompt {
		t.Fatal(got, err)
	}
}

func TestAlternatingCalls(t *testing.T) {
	var p Progress
	for i := 0; i < 6; i++ {
		p.Observe([]llm.ToolCall{{Function: llm.FunctionCall{Name: fmt.Sprint(i % 2)}}}, []llm.Message{{Content: "uguale"}})
	}
	if p.repeats != 3 {
		t.Fatal(p.repeats)
	}
	p.Observe([]llm.ToolCall{{Function: llm.FunctionCall{Name: "0"}}}, []llm.Message{{Content: "diverso"}})
	if p.repeats != 1 {
		t.Fatal(p.repeats)
	}
}

func TestRetryOversizedBatch(t *testing.T) {
	attempts := 0
	a := Agent{Tools: testWorkspace(t)}
	a.Client = completionFunc(func(history []llm.Message) llm.Message {
		attempts++
		if attempts == 1 {
			return llm.Message{ToolCalls: make([]llm.ToolCall, config.ToolSettings().CallsPerStep+1)}
		}
		if len(history) != 2 || !strings.Contains(history[0].Content, "un solo strumento") {
			t.Fatal(history)
		}
		return llm.Message{Role: "assistant", Content: "ok"}
	})
	if _, err := a.Ask(context.Background(), "test"); err != nil || attempts != 2 || len(a.History) != 3 || a.History[0].Content != systemPrompt {
		t.Fatal(err, attempts, a.History)
	}
}
