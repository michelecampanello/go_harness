package workspace

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"unicode/utf8"

	"localharness/internal/config"
	"localharness/internal/llm"
)

func (w *Workspace) search(call llm.FunctionCall) string {
	var args map[string]string
	if json.Unmarshal([]byte(call.Arguments), &args) != nil || len(args) != 1 || args["query"] == "" {
		return "Errore: serve una query non vuota"
	}
	query := args["query"]
	limit := w.SearchBytes
	if limit == 0 {
		limit = config.ToolSettings().ReadBytes
	}
	var out strings.Builder
	truncated := false
	const marker = "[risultati troncati]"
	add := func(line string) error {
		if len(line) <= limit-out.Len() {
			out.WriteString(line)
			return nil
		}
		truncated = true
		n := limit - out.Len()
		for n > 0 && !utf8.RuneStart(line[n]) {
			n--
		}
		out.WriteString(line[:n])
		return fs.SkipAll
	}
	visited := 0
	var remaining int64 = 64 << 20
	err := fs.WalkDir(w.Root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		select {
		case <-w.Done:
			return fs.SkipAll
		default:
		}
		visited++
		if visited > 10000 {
			truncated = true
			return fs.SkipAll
		}
		if err != nil {
			truncated = true
			return nil
		}
		if path == "." {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "vendor" {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if call.Name == "find_files" {
			if strings.Contains(path, query) {
				return add(path + "\n")
			}
			return nil
		}
		info, e := d.Info()
		if e != nil || !info.Mode().IsRegular() || info.Size() > int64(config.ToolSettings().MaxFileBytes) {
			return nil
		}
		if info.Size() > remaining {
			truncated = true
			return fs.SkipAll
		}
		remaining -= info.Size()
		text, e := w.readText(path)
		if e != nil {
			return nil
		}
		i := 0
		for line := range strings.SplitSeq(text, "\n") {
			i++
			if strings.Contains(line, query) {
				if err := add(fmt.Sprintf("%s:%d: %s\n", path, i, line)); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return "Errore: " + err.Error()
	}
	if truncated {
		return out.String() + "\n" + marker
	}
	if out.Len() == 0 {
		return "Nessun risultato"
	}
	return out.String()
}
