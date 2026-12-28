package workspace

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"localharness/internal/config"
	"localharness/internal/llm"
)

func writeSpec(name, desc string, fields ...string) llm.ToolSpec {
	spec := Spec(name, desc)
	props := spec.Function.Parameters["properties"].(map[string]any)
	for _, key := range fields {
		props[key] = map[string]any{"type": "string"}
	}
	spec.Function.Parameters["required"] = append([]string{"path"}, fields...)
	return spec
}

func (w *Workspace) write(call llm.FunctionCall) string {
	var args map[string]*string
	if !utf8.ValidString(call.Arguments) || json.Unmarshal([]byte(call.Arguments), &args) != nil || args["path"] == nil {
		return "Errore: argomenti non validi"
	}
	path := *args["path"]
	create := call.Name == "write_file"
	var old, content string
	if create {
		if len(args) != 2 || args["content"] == nil {
			return "Errore: servono path e content"
		}
		content = *args["content"]
	} else {
		if len(args) != 3 || args["old"] == nil || *args["old"] == "" || args["new"] == nil {
			return "Errore: servono path, old non vuoto e new"
		}
		old, content = *args["old"], *args["new"]
	}
	if err := w.saveText(path, old, content, create); err != nil {
		return "Errore: " + err.Error()
	}
	if w.OnSave != nil {
		w.OnSave(path)
	}
	return "File salvato: " + path
}

func validText(s string) bool {
	return len(s) <= config.ToolSettings().MaxFileBytes && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

func (w *Workspace) saveText(path, old, text string, create bool) error {
	if _, err := safePath(path); err != nil || !fs.ValidPath(path) || path == "." || strings.IndexFunc(path, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
		return fmt.Errorf("percorso non consentito")
	}
	if !validText(text) {
		return fmt.Errorf("serve testo UTF-8 fino a %d byte", config.ToolSettings().MaxFileBytes)
	}
	dir := ""
	parts := strings.Split(path, "/")
	for _, part := range parts[:len(parts)-1] {
		dir = filepath.Join(dir, part)
		info, err := w.Root.Lstat(dir)
		if create && os.IsNotExist(err) {
			if err := w.Root.Mkdir(dir, 0755); err != nil {
				return err
			}
			continue
		}
		if err != nil || !info.IsDir() {
			return fmt.Errorf("directory non valida: %s", dir)
		}
	}
	mode := os.FileMode(0600)
	var original string
	if !create {
		info, err := w.Root.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > int64(config.ToolSettings().MaxFileBytes) || info.Mode().Perm()&0222 == 0 {
			return fmt.Errorf("serve un file regolare scrivibile fino a %d byte", config.ToolSettings().MaxFileBytes)
		}
		mode = info.Mode().Perm()
		original, err = w.readText(path)
		if err != nil {
			return err
		}
		if strings.Count(original, old) != 1 {
			return fmt.Errorf("testo assente o ambiguo, rileggi il file")
		}
		text = strings.Replace(original, old, text, 1)
		if !validText(text) {
			return fmt.Errorf("risultato oltre %d byte", config.ToolSettings().MaxFileBytes)
		}
	}
	// Publish only a complete file. Link refuses to replace an existing name.
	tmp := filepath.Join(dir, ".harness-"+rand.Text())
	f, err := w.Root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer w.Root.Remove(tmp)
	_, err = f.WriteString(text)
	if err == nil {
		err = f.Chmod(mode)
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if create {
		return w.Root.Link(tmp, path)
	}
	current, err := w.readText(path)
	if err != nil || current != original {
		return fmt.Errorf("file cambiato durante la modifica, rileggilo")
	}
	return w.Root.Rename(tmp, path)
}

func (w *Workspace) readText(path string) (string, error) {
	f, err := w.Root.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(config.ToolSettings().MaxFileBytes+1)))
	if err != nil {
		return "", err
	}
	s := string(b)
	if !validText(s) {
		return "", fmt.Errorf("file binario o oltre %d byte", config.ToolSettings().MaxFileBytes)
	}
	return s, nil
}
