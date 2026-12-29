package improve

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localharness/internal/llm"
	"localharness/internal/workspace"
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
	if p.change("../bad.go", "", "package improve", true) == nil || p.change("go.mod", "", "bad", true) == nil {
		t.Fatal("percorso non valido")
	}
	if err = p.change("a.go", "", "package improve\nconst X=1", true); err != nil {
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
	root, err := os.OpenRoot("../..")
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
		got, e := p.execute(context.Background(), &workspace.Workspace{Root: root}, llm.FunctionCall{Name: name, Arguments: args})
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

func TestNestedProposal(t *testing.T) {
	root := testWorkspace(t).Root
	for name, data := range map[string]string{
		"go.mod": "module example\n", "internal/lib/lib.go": "package lib\nconst X = 1\n",
		".git/info.md": "hidden", "internal/secrets/key.md": "private", "vendor/lib/lib.go": "package lib",
	} {
		if err := writeCopy(root.Name(), name, data); err != nil {
			t.Fatal(err)
		}
	}
	p, err := newProposal(root)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(p.dir)
	if len(p.base) != 2 {
		t.Fatal(names(p.base))
	}
	for _, name := range []string{"internal/../bad.go", "a//b.go", "/bad.go", ".git/info.md", "internal/secrets/new.md", "vendor/a.go", "a/.env.md", "a/go.mod"} {
		if p.change(name, "", "package lib", true) == nil {
			t.Errorf("percorso accettato: %s", name)
		}
	}
	if err := p.change("internal/lib/lib.go", "X = 1", "X = 2", false); err != nil {
		t.Fatal(err)
	}
	if err := p.change("cmd/example/main.go", "", "package main", true); err != nil {
		t.Fatal(err)
	}
	if d, err := p.diff(); err != nil || !strings.Contains(d, "b/internal/lib/lib.go") || !strings.Contains(d, "b/cmd/example/main.go") {
		t.Fatal(d, err)
	}
	if err := p.apply(root); err != nil {
		t.Fatal(err)
	}
	for name, want := range p.changes {
		if b, err := root.ReadFile(name); err != nil || string(b) != want {
			t.Fatal(name, err)
		}
	}
}

func TestApplyRejectsDirectoryAliasAndRollsBack(t *testing.T) {
	root := testWorkspace(t).Root
	if err := root.WriteFile("go.mod", []byte("module example\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := root.Mkdir(".hidden", 0700); err != nil {
		t.Fatal(err)
	}
	if err := root.Symlink(".hidden", "z"); err != nil {
		t.Fatal(err)
	}
	p, err := newProposal(root)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(p.dir)
	for _, name := range []string{"a/b/file.md", "z/file.md"} {
		if err := p.change(name, "", "data", true); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.apply(root); err == nil {
		t.Fatal("alias accettato")
	}
	for _, name := range []string{"a", ".hidden/file.md"} {
		if _, err := root.Stat(name); !os.IsNotExist(err) {
			t.Fatal(name, err)
		}
	}
}

func TestApplyReplacesFileAndKeepsPermissions(t *testing.T) {
	root := testWorkspace(t).Root
	if err := root.WriteFile("go.mod", []byte("module example\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("original.md", []byte("prima"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := root.Link("original.md", "other.md"); err != nil {
		t.Fatal(err)
	}
	p, err := newProposal(root)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(p.dir)
	if err := p.change("original.md", "prima", "dopo", false); err != nil {
		t.Fatal(err)
	}
	if err := p.apply(root); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"original.md": "dopo", "other.md": "prima"} {
		if data, err := root.ReadFile(name); err != nil || string(data) != want {
			t.Fatal(name, string(data), err)
		}
		if info, err := root.Stat(name); err != nil || info.Mode().Perm() != 0700 {
			t.Fatal(name, info, err)
		}
	}
}
