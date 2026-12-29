package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"localharness/internal/config"
	"localharness/internal/llm"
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
	if got := w.Execute(llm.FunctionCall{Name: "read_file", Arguments: `{"path":"hello.txt"}`}); got != "ciao dal progetto" {
		t.Fatal(got)
	}
	for _, path := range []string{"../outside", "/etc/passwd", ".env"} {
		arg, _ := json.Marshal(map[string]string{"path": path})
		if got := w.Execute(llm.FunctionCall{Name: "read_file", Arguments: string(arg)}); !strings.HasPrefix(got, "Errore:") {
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
	if got := w.Execute(llm.FunctionCall{Name: "read_file", Arguments: `{"path":"escape"}`}); !strings.HasPrefix(got, "Errore:") {
		t.Fatal("symlink escape: ", got)
	}
}

func TestReadFileOffset(t *testing.T) {
	w := testWorkspace(t)
	prefix := strings.Repeat("a", 4095)
	if err := os.WriteFile(filepath.Join(w.Root.Name(), "long.txt"), []byte(prefix+"🌍 fine"), 0600); err != nil {
		t.Fatal(err)
	}
	read := func(args string) string { return w.Execute(llm.FunctionCall{Name: "read_file", Arguments: args}) }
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

func TestDirectWrites(t *testing.T) {
	w := testWorkspace(t)
	create := llm.FunctionCall{Name: "write_file", Arguments: `{"path":"docs/a.txt","content":"uno due due"}`}
	if len(w.Specs()) != 4 || !strings.HasPrefix(w.Execute(create), "Errore:") {
		t.Fatal("scrittura in sola lettura")
	}
	w.Writable = true
	if len(w.Specs()) != 6 {
		t.Fatal("strumenti mancanti")
	}
	if result := w.Execute(create); !strings.HasPrefix(result, "File salvato:") {
		t.Fatal(result)
	}
	edit := func(old string) string {
		return w.Execute(llm.FunctionCall{Name: "edit_file", Arguments: `{"path":"docs/a.txt","old":"` + old + `","new":"tre"}`})
	}
	for _, old := range []string{"due", "assente", ""} {
		if got := edit(old); !strings.HasPrefix(got, "Errore:") {
			t.Fatal(got)
		}
	}
	if err := w.Root.Chmod("docs/a.txt", 0750); err != nil {
		t.Fatal(err)
	}
	if got := edit("uno"); !strings.HasPrefix(got, "File salvato:") {
		t.Fatal(got)
	}
	if got := w.Execute(create); !strings.HasPrefix(got, "Errore:") {
		t.Fatal(got)
	}
	if data, err := w.Root.ReadFile("docs/a.txt"); err != nil || string(data) != "tre due due" {
		t.Fatal(string(data), err)
	}
	if info, err := w.Root.Stat("docs/a.txt"); err != nil || info.Mode().Perm() != 0750 {
		t.Fatal(info, err)
	}
}

func TestWriteBoundaries(t *testing.T) {
	w := testWorkspace(t)
	w.Writable = true
	if err := w.Root.Mkdir(".secret", 0700); err != nil {
		t.Fatal(err)
	}
	if err := w.Root.Symlink(".secret", "alias"); err != nil {
		t.Fatal(err)
	}
	if err := w.Root.Symlink("hello.txt", "link"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"../bad", "/bad", "x/../bad", ".git/config", "a/.env", "alias/file", "link", "a//b"} {
		if err := w.saveText(path, "", "data", true); err == nil {
			t.Fatal(path)
		}
	}
	if err := w.saveText("link", "ciao", "x", false); err == nil {
		t.Fatal("symlink")
	}
	for _, data := range []string{"a\x00b", strings.Repeat("x", config.ToolSettings().MaxFileBytes+1)} {
		if err := w.saveText("bad", "", data, true); err == nil {
			t.Fatal("contenuto non valido")
		}
	}
}

func TestSearch(t *testing.T) {
	w := testWorkspace(t)
	for name, text := range map[string]string{".hidden": "needle", "binary": "needle\x00", "code.go": "first\nneedle🌍"} {
		if err := w.Root.WriteFile(name, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Root.Symlink(".hidden", "alias"); err != nil {
		t.Fatal(err)
	}
	call := llm.FunctionCall{Name: "search_code", Arguments: `{"query":"needle"}`}
	if got := w.Execute(call); got != "code.go:2: needle🌍\n" {
		t.Fatal(got)
	}
	w.SearchBytes = 19
	if got := w.Execute(call); got != "code.go:2: needle\n[risultati troncati]" {
		t.Fatal(got)
	}
	call = llm.FunctionCall{Name: "find_files", Arguments: `{"query":".go"}`}
	if got := w.Execute(call); got != "code.go\n" {
		t.Fatal(got)
	}
	call.Arguments = `{"query":""}`
	if !strings.HasPrefix(w.Execute(call), "Errore:") {
		t.Fatal("query vuota accettata")
	}
}
