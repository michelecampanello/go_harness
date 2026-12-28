package main

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPersistence(t *testing.T) {
	dir := t.TempDir()
	open := func(project string) *Store {
		db, e := openStore(dir, project)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	a := App{db: open("A"), input: bufio.NewScanner(strings.NewReader("no\nsì\n")), client: NewClient("test"), tools: testWorkspace(t)}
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
	a.db.Close()
	a.db = open("A")
	cmd("/new")
	cmd("/sessions")
	cmd("/resume 1")
	s := a.current
	if s.Title != "Prova SQLite" || !s.Thinking || s.Stats.Output != 4 || len(s.History) != 3 || s.History[2].Content != "**Ciao**" {
		t.Fatal(s)
	}
	if _, err := open("B").load(1); err == nil {
		t.Fatal("workspace errato")
	}
	cmd("/undo")
	if err := a.db.save(&s); err == nil {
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
	db, e := openStore(t.TempDir(), "A")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	a := App{db: db}
	s := Session{History: []Message{{Role: "system"}, {Role: "user"}, {Role: "assistant"}, {Role: "user"}, {Role: "assistant", ToolCalls: []ToolCall{{ID: "call"}}}, {Role: "tool", ToolCallID: "call"}, {Role: "assistant"}}}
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
