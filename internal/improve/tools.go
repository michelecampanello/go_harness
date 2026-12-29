package improve

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"localharness/internal/llm"
	"localharness/internal/workspace"
)

func improveSpecs(w *workspace.Workspace) []llm.ToolSpec {
	specs := w.Specs()
	add := func(name, desc string, keys ...string) {
		t := workspace.Spec(name, desc)
		props := map[string]any{}
		for _, k := range keys {
			props[k] = map[string]any{"type": "string"}
		}
		t.Function.Parameters["properties"] = props
		t.Function.Parameters["required"] = append([]string{}, keys...)
		specs = append(specs, t)
	}
	add("edit_file", "Sostituisci una sola occorrenza esatta in .go o .md.", "path", "old", "new")
	add("write_file", "Crea un nuovo file .go o .md.", "path", "content")
	add("git_diff", "Mostra le modifiche della proposta.")
	add("run_tests", "Compila ed esegui go test e go vet nella sandbox.")
	add("rollback", "Annulla tutte le modifiche della proposta.")
	return specs
}

func (p *proposal) execute(ctx context.Context, w *workspace.Workspace, call llm.FunctionCall) (string, error) {
	var a struct{ Path, Old, New, Content string }
	if err := json.Unmarshal([]byte(call.Arguments), &a); err != nil {
		return "", err
	}
	switch call.Name {
	case "read_file", "list_directory", "search_code", "find_files":
		return w.Execute(call), nil
	case "edit_file":
		return "Modifica effettuata", p.change(a.Path, a.Old, a.New, false)
	case "write_file":
		return "File creato", p.change(a.Path, "", a.Content, true)
	case "git_diff":
		return p.diff()
	case "run_tests":
		return p.test(ctx)
	case "rollback":
		for name := range p.changes {
			path := filepath.Join(p.dir, name)
			var err error
			if original, ok := p.base[name]; ok {
				err = os.WriteFile(path, []byte(original), 0600)
			} else {
				err = os.Remove(path)
			}
			if err != nil {
				return "", err
			}
			delete(p.changes, name)
		}
		return "Proposta annullata", nil
	}
	return "", fmt.Errorf("strumento sconosciuto")
}
