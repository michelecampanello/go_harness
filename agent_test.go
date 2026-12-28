package main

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
)

func testWorkspace(t *testing.T) *Workspace {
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
	return &Workspace{Root: root}
}
func TestWorkspace(t *testing.T) {
	w := testWorkspace(t)
	if got := w.Execute(FunctionCall{Name: "read_file", Arguments: `{"path":"hello.txt"}`}); got != "ciao dal progetto" {
		t.Fatal(got)
	}
	for _, path := range []string{"../outside", "/etc/passwd", ".env"} {
		arg, _ := json.Marshal(map[string]string{"path": path})
		if got := w.Execute(FunctionCall{Name: "read_file", Arguments: string(arg)}); !strings.HasPrefix(got, "Errore:") {
			t.Fatalf("unexpected access: %s", got)
		}
	}
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(w.Root.Name(), "escape")); err != nil {
		t.Fatal(err)
	}
	if got := w.Execute(FunctionCall{Name: "read_file", Arguments: `{"path":"escape"}`}); !strings.HasPrefix(got, "Errore:") {
		t.Fatal("symlink escape: ", got)
	}
}
func TestAgentToolRoundtrip(t *testing.T) {
	w := testWorkspace(t)
	count := 0
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []Message  `json:"messages"`
			Tools    []ToolSpec `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			http.Error(rw, "bad JSON", 400)
			return
		}
		if len(req.Tools) != 2 {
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
	c := NewClient("mock")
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

type completionFunc func([]Message) Message

func (f completionFunc) Complete(_ context.Context, messages []Message, _ []ToolSpec) (Message, string, error) {
	return f(messages), "stop", nil
}

func TestContextTurns(t *testing.T) {
	a := Agent{ContextTurns: 1, History: []Message{
		{Role: "system"}, {Role: "user", Content: "vecchia"}, {Role: "assistant"},
		{Role: "user", Content: "recente"}, {Role: "assistant", ToolCalls: []ToolCall{{ID: "1"}}}, {Role: "tool", ToolCallID: "1"}, {Role: "assistant"},
	}}
	a.Client = completionFunc(func(m []Message) Message {
		if len(m) != 6 || m[0].Role != "system" || m[1].Content != "recente" || m[2].ToolCalls[0].ID != m[3].ToolCallID || m[5].Content != "ora" {
			t.Fatalf("%+v", m)
		}
		return Message{Role: "assistant", Content: "ok"}
	})
	if _, err := a.Ask(context.Background(), "ora"); err != nil {
		t.Fatal(err)
	}
	if len(a.History) != 9 || a.History[1].Content != "vecchia" {
		t.Fatal(a.History)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.Client = completionFunc(func([]Message) Message {
		cancel()
		return Message{Role: "assistant", Content: "tardi"}
	})
	if _, err := a.Ask(ctx, "annulla"); err != context.Canceled || len(a.History) != 9 {
		t.Fatal(err, a.History)
	}
}

func TestReadFileOffset(t *testing.T) {
	w := testWorkspace(t)
	prefix := strings.Repeat("a", 4095)
	if err := os.WriteFile(filepath.Join(w.Root.Name(), "long.txt"), []byte(prefix+"🌍 fine"), 0600); err != nil {
		t.Fatal(err)
	}
	read := func(args string) string { return w.Execute(FunctionCall{Name: "read_file", Arguments: args}) }
	if got := read(`{"path":"long.txt"}`); got != prefix+"\n[continua con offset=4095]" {
		t.Fatal(got)
	}
	if got := read(`{"path":"long.txt","offset":4095}`); got != "🌍 fine" {
		t.Fatal(got)
	}
	for _, offset := range []string{"-1", "4096", "9999"} {
		if got := read(`{"path":"long.txt","offset":` + offset + `}`); !strings.HasPrefix(got, "Errore:") {
			t.Fatal(got)
		}
	}
}

func TestLongAgentTurn(t *testing.T) {
	for _, steps := range []int{0, 32, 9} {
		calls := 0
		a := Agent{MaxSteps: steps, Tools: testWorkspace(t)}
		a.Client = completionFunc(func(history []Message) Message {
			calls++
			if calls == 10 {
				if len(history) != 20 || history[19].Content != "ciao dal progetto" {
					t.Fatal("risultati persi")
				}
				if strings.Contains(history[0].Content, "limite di iterazioni") != (steps == 9) {
					t.Fatal("sintesi inattesa")
				}
				return Message{Role: "assistant", Content: "finito"}
			}
			return Message{Role: "assistant", ToolCalls: []ToolCall{{ID: "call", Function: FunctionCall{Name: "read_file", Arguments: fmt.Sprintf(`{"path":"hello.txt","offset":%d}`, 9-calls)}}}}
		})
		got, err := a.Ask(context.Background(), "leggi")
		if err != nil || got != "finito" || len(a.History) != 21 || a.History[0].Content != systemPrompt {
			t.Fatal(err, got)
		}
	}
}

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

func TestRepeatedCallsConclude(t *testing.T) {
	a := Agent{Tools: testWorkspace(t)}
	n := 0
	a.Client = completionFunc(func(h []Message) Message {
		n++
		if n == 3 && !strings.Contains(h[0].Content, "cambia strategia") {
			t.Fatal("avviso assente")
		}
		if n == 4 {
			if !strings.Contains(h[0].Content, "senza progressi") {
				t.Fatal("sintesi assente")
			}
			return Message{Role: "assistant", Content: "fine"}
		}
		return Message{Role: "assistant", ToolCalls: []ToolCall{{ID: fmt.Sprint(n), Function: FunctionCall{Name: "read_file", Arguments: `{"path":"hello.txt"}`}}}}
	})
	if got, err := a.Ask(context.Background(), "leggi"); err != nil || got != "fine" || a.History[0].Content != systemPrompt {
		t.Fatal(got, err)
	}
}

func TestAlternatingCalls(t *testing.T) {
	var p progressState
	for i := 0; i < 6; i++ {
		p.observe([]ToolCall{{Function: FunctionCall{Name: fmt.Sprint(i % 2)}}}, []Message{{Content: "uguale"}})
	}
	if p.repeats != 3 {
		t.Fatal(p.repeats)
	}
	p.observe([]ToolCall{{Function: FunctionCall{Name: "0"}}}, []Message{{Content: "diverso"}})
	if p.repeats != 1 {
		t.Fatal(p.repeats)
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
