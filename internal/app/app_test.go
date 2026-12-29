package app

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"localharness/internal/llm"
	"localharness/internal/session"
	"localharness/internal/workspace"
)

func TestPersistence(t *testing.T) {
	dir := t.TempDir()
	open := func(project string) *session.Store {
		db, e := session.Open(dir, project)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	first := open("A")
	a := App{db: first, input: bufio.NewScanner(strings.NewReader("no\nsì\n")), client: llm.NewClient("test"), tools: &workspace.Workspace{}}
	cmd := func(c string) {
		t.Helper()
		if err := a.command(c); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"choices":[{"message":{"content":"**Ciao**"}}],"usage":{"completion_tokens":4}}`)
	}))
	defer server.Close()
	a.client.Endpoint = server.URL
	cmd("/new Test")
	cmd("/think")
	if err := a.ask(context.Background(), "Domanda"); err != nil {
		t.Fatal(err)
	}
	cmd("/rename Prova SQLite")
	first.Close()
	a.db = open("A")
	cmd("/new")
	cmd("/sessions")
	cmd("/resume 1")
	s := a.current
	if s.Title != "Prova SQLite" || !s.Thinking || s.Stats.Output != 4 || len(s.History) != 3 || s.History[2].Content != "**Ciao**" {
		t.Fatal(s)
	}
	if _, err := open("B").Load(1); err == nil {
		t.Fatal("workspace errato")
	}
	cmd("/undo")
	if err := a.db.Save(&s); err == nil {
		t.Fatal("scrittura concorrente")
	}
	cmd("/resume 1")
	if len(a.current.History) != 1 {
		t.Fatal("undo")
	}
	cmd("/delete 1")
	if a.current.ID != 1 {
		t.Fatal("annullamento")
	}
	cmd("/delete 1")
	if a.current.ID != 0 || a.command("/resume 1") == nil {
		t.Fatal("eliminazione")
	}
}

func TestUndoTools(t *testing.T) {
	db, e := session.Open(t.TempDir(), "A")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	a := App{db: db}
	s := session.Session{History: []llm.Message{{Role: "system"}, {Role: "user"}, {Role: "assistant"}, {Role: "user"}, {Role: "assistant", ToolCalls: []llm.ToolCall{{ID: "call"}}}, {Role: "tool", ToolCallID: "call"}, {Role: "assistant"}}}
	if err := a.commit(s); err != nil {
		t.Fatal(err)
	}
	if err := a.command("/undo"); err != nil {
		t.Fatal(err)
	}
	if len(a.current.History) != 3 {
		t.Fatal(a.current)
	}
}

func TestWriteMode(t *testing.T) {
	a := App{tools: &workspace.Workspace{}}
	for _, enabled := range []bool{true, false} {
		cmd := "/write off"
		if enabled {
			cmd = "/write on"
		}
		if err := a.command(cmd); err != nil || a.tools.Writable != enabled {
			t.Fatal(cmd, err)
		}
	}
	if a.command("/write yes") == nil || a.tools.Writable {
		t.Fatal("argomento non valido")
	}
}

func TestContextCommand(t *testing.T) {
	a := App{tools: &workspace.Workspace{}, client: &llm.Client{}}
	for _, window := range []int{4096, 0} {
		a.client.Window = window
		if err := a.command("/context"); err != nil {
			t.Fatal(err)
		}
		if a.current.History != nil || a.client.Meter.Requests != 0 {
			t.Fatal("anteprima con effetti sulla sessione")
		}
	}
}

func TestConfirmWrites(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	a := App{tools: &workspace.Workspace{Root: root}, input: bufio.NewScanner(strings.NewReader("no\napplica\nno\napplica\n"))}
	if err := a.command("/write confirm"); err != nil {
		t.Fatal(err)
	}
	create := llm.FunctionCall{Name: "write_file", Arguments: `{"path":"docs/a","content":"prima"}`}
	edit := llm.FunctionCall{Name: "edit_file", Arguments: `{"path":"docs/a","old":"prima","new":"dopo"}`}
	a.tools.Execute(create)
	if _, err := root.Stat("docs"); !os.IsNotExist(err) {
		t.Fatal("creazione senza conferma")
	}
	for i, call := range []llm.FunctionCall{create, edit, edit, edit} {
		result := a.tools.Execute(call)
		want := []string{"prima", "prima", "dopo", "dopo"}[i]
		if b, err := root.ReadFile("docs/a"); err != nil || string(b) != want {
			t.Fatal(result, string(b), err)
		}
	}
	if err := a.command("/write off"); err != nil || a.tools.Confirm != nil || a.tools.Writable {
		t.Fatal(err)
	}
}

func TestCompactSession(t *testing.T) {
	db, err := session.Open(t.TempDir(), "test")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"sintesi"}}]}`)
	}))
	defer server.Close()
	a := App{db: db, client: llm.NewClient("test"), tools: &workspace.Workspace{}}
	a.client.Endpoint = server.URL
	a.client.Window = 4096
	original := []llm.Message{{Role: "system"}, {Role: "user", Content: "prima"}, {Role: "assistant", Content: "risposta"}, {Role: "user", Content: "seconda"}, {Role: "assistant", Content: "fine"}}
	if err := a.commit(session.Session{History: original}); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"/compact", "/new", "/resume 1"} {
		if err := a.command(cmd); err != nil {
			t.Fatal(cmd, err)
		}
	}
	if got := a.chat().ContextHistory(); len(got) != 3 || got[2].Content != "sintesi" || len(a.current.History) != 5 || a.current.Stats.Requests != 1 {
		t.Fatal(got, a.current)
	}
	if err := a.command("/compact off"); err != nil || len(a.chat().ContextHistory()) != 5 {
		t.Fatal(err)
	}
	if err := a.command("/compact"); err != nil {
		t.Fatal(err)
	}
	if err := a.command("/undo"); err != nil || a.current.Summary != "" || len(a.current.History) != 3 {
		t.Fatal(err, a.current)
	}
}
