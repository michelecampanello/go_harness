package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/format"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var sourceName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*\.(go|md)$`)

type proposal struct {
	dir     string
	base    map[string]string
	changes map[string]string
}

func snapshot(root *os.Root) (map[string]string, error) {
	entries, err := os.ReadDir(root.Name())
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, entry := range entries {
		name := entry.Name()
		if !sourceName.MatchString(name) && name != "go.mod" && name != "go.sum" {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
			return nil, fmt.Errorf("file non supportato: %s", name)
		}
		b, err := root.ReadFile(name)
		if err != nil {
			return nil, err
		}
		files[name] = string(b)
	}
	if files["go.mod"] == "" {
		return nil, fmt.Errorf("go.mod assente nella directory del progetto")
	}
	return files, nil
}

func newProposal(root *os.Root) (*proposal, error) {
	base, err := snapshot(root)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "harness-")
	if err != nil {
		return nil, err
	}
	p := &proposal{dir, base, map[string]string{}}
	for name, data := range base {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			os.RemoveAll(dir)
			return nil, err
		}
	}
	return p, nil
}

func (p *proposal) change(name, old, replacement string, create bool) error {
	if !sourceName.MatchString(name) {
		return fmt.Errorf("usa un nome .go o .md nella directory principale")
	}
	original, exists := p.base[name]
	current, changed := p.changes[name]
	if !changed {
		current = original
	}
	if create {
		if exists || changed || replacement == "" {
			return fmt.Errorf("serve un file nuovo con contenuto")
		}
	} else {
		if old == "" || strings.Count(current, old) != 1 {
			return fmt.Errorf("testo da sostituire assente o ambiguo")
		}
		replacement = strings.Replace(current, old, replacement, 1)
	}
	if len(replacement) > 1<<20 || !utf8.ValidString(replacement) || strings.ContainsRune(replacement, 0) {
		return fmt.Errorf("contenuto non valido")
	}
	if strings.HasSuffix(name, ".go") {
		formatted, err := format.Source([]byte(replacement))
		if err != nil {
			return err
		}
		replacement = string(formatted)
	}
	if err := os.WriteFile(filepath.Join(p.dir, name), []byte(replacement), 0600); err != nil {
		return err
	}
	if exists && replacement == original {
		delete(p.changes, name)
	} else {
		p.changes[name] = replacement
	}
	return nil
}

func names(files map[string]string) []string {
	var list []string
	for k := range files {
		list = append(list, k)
	}
	sort.Strings(list)
	return list
}

func (p *proposal) diff() (string, error) {
	var out strings.Builder
	for _, name := range names(p.changes) {
		label := "a/" + name
		if _, ok := p.base[name]; !ok {
			label = "/dev/null"
		}
		cmd := exec.Command("diff", "-u", "--label", label, "--label", "b/"+name, "-", filepath.Join(p.dir, name))
		cmd.Stdin = strings.NewReader(p.base[name])
		cmd.Stdout = &out
		err := cmd.Run()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
			return "", fmt.Errorf("diff non disponibile per %s: %v", name, err)
		}
	}
	return out.String(), nil
}

func (p *proposal) apply(root *os.Root) (err error) {
	current, err := snapshot(root)
	if err != nil {
		return err
	}
	if !maps.Equal(current, p.base) {
		return fmt.Errorf("progetto cambiato durante la revisione, riprova")
	}
	var applied []string
	defer func() {
		if err == nil {
			return
		}
		for _, name := range applied {
			if data, ok := p.base[name]; ok {
				err = errors.Join(err, root.WriteFile(name, []byte(data), 0600))
			} else {
				err = errors.Join(err, root.Remove(name))
			}
		}
	}()
	for _, name := range names(p.changes) {
		flags := os.O_WRONLY | os.O_TRUNC
		if _, ok := p.base[name]; !ok {
			flags = os.O_WRONLY | os.O_CREATE | os.O_EXCL
		}
		f, e := root.OpenFile(name, flags, 0644)
		if e != nil {
			return e
		}
		applied = append(applied, name)
		_, e = f.WriteString(p.changes[name])
		if e = errors.Join(e, f.Close()); e != nil {
			return e
		}
	}
	return nil
}

type limitedLog struct{ bytes.Buffer }

func (l *limitedLog) Write(b []byte) (int, error) {
	n := len(b)
	l.Buffer.Write(b[:min(n, 8192-l.Len())])
	return n, nil
}

func (p *proposal) test(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cache, err := exec.CommandContext(ctx, "go", "env", "GOMODCACHE").Output()
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "bwrap", "--unshare-all", "--die-with-parent", "--new-session",
		"--ro-bind", "/usr", "/usr", "--symlink", "usr/bin", "/bin", "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib", "/lib64",
		"--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp", "--ro-bind", strings.TrimSpace(string(cache)), "/modules",
		"--ro-bind", p.dir, "/project", "--chdir", "/project",
		"/usr/bin/go", "test", "-mod=readonly", "-count=1", "-timeout=45s", "./...")
	cmd.Env = []string{"PATH=/usr/bin", "HOME=/tmp", "GOCACHE=/tmp/cache", "GOMODCACHE=/modules", "GOPROXY=off", "GOTOOLCHAIN=local", "GOTELEMETRY=off"}
	var log limitedLog
	cmd.Stdout, cmd.Stderr = &log, &log
	err = cmd.Run()
	return log.String(), errors.Join(ctx.Err(), err)
}
