package main

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestProposal(t *testing.T) {
	w := testWorkspace(t)
	if err := w.Root.WriteFile("go.mod", []byte("module example\n"), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := newProposal(w.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(p.dir)
	if p.change("../bad.go", "", "package main", true) == nil || p.change("go.mod", "", "bad", true) == nil {
		t.Fatal("percorso non valido")
	}
	if err = p.change("a.go", "", "package main\nconst X=1", true); err != nil {
		t.Fatal(err)
	}
	if err = p.change("a.go", "X = 1", "X = 2", false); err != nil {
		t.Fatal(err)
	}
	if d, e := p.diff(); e != nil || !strings.Contains(d, "+const X = 2") {
		t.Fatal(d, e)
	}
	if _, err = w.Root.Stat("a.go"); !os.IsNotExist(err) {
		t.Fatal("modifica prematura")
	}
	if err = p.apply(w.Root); err != nil {
		t.Fatal(err)
	}
	if err = p.apply(w.Root); err == nil {
		t.Fatal("conflitto ignorato")
	}
}

func TestSandboxHarness(t *testing.T) {
	if os.Getenv("HARNESS_TEST_SANDBOX") != "1" {
		t.Skip("test di integrazione Bubblewrap")
	}
	root, err := os.OpenRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	p, err := newProposal(root)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(p.dir)
	if out, err := p.test(context.Background()); err != nil {
		t.Fatal(out, err)
	}
}

func TestRollbackAndSearch(t *testing.T) {
	w := testWorkspace(t)
	if err := w.Root.WriteFile("go.mod", []byte("module example\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := w.Root.WriteFile("README.md", []byte("prima"), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := newProposal(w.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(p.dir)
	root, err := os.OpenRoot(p.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	call := func(name, args string) string {
		t.Helper()
		got, e := p.execute(context.Background(), &Workspace{Root: root}, FunctionCall{Name: name, Arguments: args})
		if e != nil {
			t.Fatal(e)
		}
		return got
	}
	call("edit_file", `{"path":"README.md","old":"prima","new":"dopo"}`)
	call("write_file", `{"path":"extra.md","content":"nuovo"}`)
	if !strings.Contains(call("search_code", `{"query":"dopo"}`), "README.md:1: dopo") {
		t.Fatal("ricerca")
	}
	call("rollback", "{}")
	if len(p.changes) != 0 || call("git_diff", "{}") != "" {
		t.Fatal("diff residuo")
	}
	if b, e := root.ReadFile("README.md"); e != nil || string(b) != "prima" {
		t.Fatal(e, string(b))
	}
	if _, e := root.Stat("extra.md"); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}
