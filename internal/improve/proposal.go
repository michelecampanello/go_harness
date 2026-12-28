package improve

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"localharness/internal/config"
)

var sourceName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*\.(go|md)$`)

type proposal struct {
	dir     string
	base    map[string]string
	changes map[string]string
}

var dirName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func allowedDir(name string) bool {
	switch strings.ToLower(name) {
	case "vendor", "node_modules", "secrets", "credentials", "private", "keys":
		return false
	}
	return dirName.MatchString(name)
}

func validSource(path string) bool {
	dirs, file := filepath.Split(path)
	if !fs.ValidPath(path) || !sourceName.MatchString(file) {
		return false
	}
	for name := range strings.SplitSeq(strings.TrimSuffix(dirs, "/"), "/") {
		if name != "" && !allowedDir(name) {
			return false
		}
	}
	return true
}

func snapshot(root *os.Root) (map[string]string, error) {
	files := map[string]string{}
	err := fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != "." && !allowedDir(entry.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !sourceName.MatchString(entry.Name()) && path != "go.mod" && path != "go.sum" && path != "internal/config/config.json" {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > int64(config.ToolSettings().MaxFileBytes) {
			return fmt.Errorf("file non supportato: %s", path)
		}
		b, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		files[path] = string(b)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if files["go.mod"] == "" {
		return nil, fmt.Errorf("go.mod assente nella directory del progetto")
	}
	return files, nil
}

func writeCopy(dir, name, data string) error {
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(data), 0600)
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
		if err := writeCopy(dir, name, data); err != nil {
			os.RemoveAll(dir)
			return nil, err
		}
	}
	return p, nil
}

func (p *proposal) change(name, old, replacement string, create bool) error {
	if !validSource(name) {
		return fmt.Errorf("usa un nome .go o .md con percorso relativo consentito")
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
	if len(replacement) > config.ToolSettings().MaxFileBytes || !utf8.ValidString(replacement) || strings.ContainsRune(replacement, 0) {
		return fmt.Errorf("contenuto non valido")
	}
	if strings.HasSuffix(name, ".go") {
		formatted, err := format.Source([]byte(replacement))
		if err != nil {
			return err
		}
		replacement = string(formatted)
	}
	if err := writeCopy(p.dir, name, replacement); err != nil {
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
	var applied, createdDirs []string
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
		for i := len(createdDirs) - 1; i >= 0; i-- {
			err = errors.Join(err, root.Remove(createdDirs[i]))
		}
	}()
	for _, name := range names(p.changes) {
		// Never follow a directory alias into an excluded subtree.
		dir := ""
		parts := strings.Split(name, "/")
		for _, part := range parts[:len(parts)-1] {
			dir = filepath.Join(dir, part)
			info, e := root.Lstat(dir)
			if os.IsNotExist(e) {
				if e := root.Mkdir(dir, 0755); e != nil {
					return e
				}
				createdDirs = append(createdDirs, dir)
			} else if e != nil {
				return e
			} else if !info.IsDir() {
				return fmt.Errorf("directory non valida: %s", dir)
			}
		}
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
	l.Buffer.Write(b[:min(n, config.ImproveSettings().LogBytes-l.Len())])
	return n, nil
}

func (p *proposal) test(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(config.ImproveSettings().SandboxSeconds)*time.Second)
	defer cancel()
	cache, err := exec.CommandContext(ctx, "go", "env", "GOMODCACHE").Output()
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "bwrap", "--unshare-all", "--die-with-parent", "--new-session",
		"--ro-bind", "/usr", "/usr", "--symlink", "usr/bin", "/bin", "--symlink", "usr/lib", "/lib", "--symlink", "usr/lib", "/lib64",
		"--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp", "--ro-bind", strings.TrimSpace(string(cache)), "/modules",
		"--ro-bind", p.dir, "/project", "--chdir", "/project",
		"/bin/sh", "-ec", fmt.Sprintf("go test -mod=readonly -count=1 -timeout=%ds ./... && go vet -mod=readonly ./...", config.ImproveSettings().TestSeconds))
	cmd.Env = []string{"PATH=/usr/bin", "HOME=/tmp", "GOCACHE=/tmp/cache", "GOMODCACHE=/modules", "GOPROXY=off", "GOTOOLCHAIN=local", "GOTELEMETRY=off"}
	var log limitedLog
	cmd.Stdout, cmd.Stderr = &log, &log
	err = cmd.Run()
	return log.String(), errors.Join(ctx.Err(), err)
}
