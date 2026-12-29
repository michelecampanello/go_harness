package workspace

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"localharness/internal/config"
	"localharness/internal/llm"
)

type Workspace struct {
	Confirm     func(path, before, after string, create bool) bool
	Root        *os.Root
	Writable    bool
	OnSave      func(string)
	Done        <-chan struct{}
	SearchBytes int
}

func Spec(name, desc string) llm.ToolSpec {
	var t llm.ToolSpec
	t.Type = "function"
	t.Function.Name = name
	t.Function.Description = desc
	t.Function.Parameters = map[string]any{
		"type": "object", "properties": map[string]any{"path": map[string]any{"type": "string", "description": "Percorso relativo alla root del progetto. Usa . per la directory principale."}},
		"required": []string{"path"}, "additionalProperties": false,
	}
	return t
}

func (w *Workspace) Specs() []llm.ToolSpec {
	read := Spec("read_file", fmt.Sprintf("Legge fino a %d byte di testo. Per continuare usa l'offset indicato nel risultato.", config.ToolSettings().ReadBytes))
	properties := read.Function.Parameters["properties"].(map[string]any)
	properties["offset"] = map[string]any{"type": "integer", "minimum": 0, "description": "Posizione in byte, inizialmente 0."}
	specs := []llm.ToolSpec{Spec("list_directory", "Elenca file e directory del progetto in sola lettura."), read}
	for _, item := range []struct{ name, desc string }{
		{"search_code", "Cerca testo letterale nei file del progetto. Restituisce percorso, riga e testo."},
		{"find_files", "Cerca file per sottostringa letterale del percorso relativo."},
	} {
		t := Spec(item.name, item.desc)
		t.Function.Parameters["properties"] = map[string]any{"query": map[string]any{"type": "string", "minLength": 1}}
		t.Function.Parameters["required"] = []string{"query"}
		specs = append(specs, t)
	}
	if w.Writable {
		specs = append(specs, writeSpec("edit_file", "Modifica subito un file esistente sostituendo un testo esatto univoco.", "old", "new"), writeSpec("write_file", "Crea subito un nuovo file di testo senza sovrascrivere.", "content"))
	}
	return specs
}

func safePath(p string) (string, error) {
	if p == "" || !filepath.IsLocal(p) {
		return "", fmt.Errorf("specifica un percorso relativo interno al progetto")
	}
	p = filepath.Clean(p)
	for _, part := range strings.Split(p, string(filepath.Separator)) {
		if strings.HasPrefix(part, ".") && part != "." {
			return "", fmt.Errorf("file e directory nascosti non accessibili")
		}
	}
	return p, nil
}

func (w *Workspace) Execute(call llm.FunctionCall) (result string) {
	defer func() {
		if r := recover(); r != nil {
			result = "Errore interno dello strumento"
		}
	}()
	if call.Name == "search_code" || call.Name == "find_files" {
		return w.search(call)
	}
	if w.Writable && (call.Name == "edit_file" || call.Name == "write_file") {
		return w.write(call)
	}
	var args struct {
		Path   string `json:"path"`
		Offset *int64 `json:"offset,omitempty"`
	}
	d := json.NewDecoder(strings.NewReader(call.Arguments))
	d.DisallowUnknownFields()
	if err := d.Decode(&args); err != nil {
		return "Errore: argomenti JSON non validi"
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return "Errore: argomenti JSON non validi"
	}
	var offset int64
	if args.Offset != nil {
		if call.Name != "read_file" || *args.Offset < 0 {
			return "Errore: offset non valido"
		}
		offset = *args.Offset
	}
	p, err := safePath(args.Path)
	if err != nil {
		return "Errore: " + err.Error()
	}
	switch call.Name {
	case "list_directory":
		info, e := w.Root.Stat(p)
		if e != nil || !info.IsDir() {
			return "Errore: directory non disponibile"
		}
		f, e := w.Root.Open(p)
		if e != nil {
			return "Errore: " + e.Error()
		}
		defer f.Close()
		entries, e := f.ReadDir(config.ToolSettings().DirectoryEntries + 1)
		if e != nil && e != io.EOF {
			return "Errore: " + e.Error()
		}
		var b strings.Builder
		for i, entry := range entries {
			if i >= config.ToolSettings().DirectoryEntries {
				b.WriteString("[elenco troncato]\n")
				break
			}
			if strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			name := entry.Name()
			if entry.IsDir() {
				name += "/"
			}
			fmt.Fprintln(&b, name)
		}
		if b.Len() == 0 {
			return "Directory vuota o senza elementi visibili"
		}
		return b.String()
	case "read_file":
		info, e := w.Root.Stat(p)
		if e != nil || !info.Mode().IsRegular() {
			return "Errore: file regolare non disponibile"
		}
		f, e := w.Root.Open(p)
		if e != nil {
			return "Errore: " + e.Error()
		}
		defer f.Close()
		if offset > info.Size() {
			return "Errore: offset oltre la fine del file"
		}
		if _, e := f.Seek(offset, io.SeekStart); e != nil {
			return "Errore: offset non disponibile"
		}
		limit := config.ToolSettings().ReadBytes
		data, e := io.ReadAll(io.LimitReader(f, int64(limit+1)))
		if e != nil {
			return "Errore: " + e.Error()
		}
		truncated := len(data) > limit
		if truncated {
			end := limit
			for end > limit-utf8.UTFMax && !utf8.RuneStart(data[end]) {
				end--
			}
			data = data[:end]
		}
		if !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
			return "Errore: file non UTF-8 o binario"
		}
		if truncated {
			return fmt.Sprintf("%s\n[continua con offset=%d]", data, offset+int64(len(data)))
		}
		return string(data)
	default:
		return "Errore: strumento non autorizzato"
	}
}
