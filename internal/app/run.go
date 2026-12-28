package app

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"

	"localharness/internal/config"
	"localharness/internal/llm"
	"localharness/internal/session"
	"localharness/internal/ui"
	"localharness/internal/workspace"
)

func Run(cfg config.Config) error {
	project, err := filepath.Abs(cfg.Workspace)
	if err != nil {
		return err
	}
	project, err = filepath.EvalSymlinks(project)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(project)
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := session.DataDir()
	if err != nil {
		return err
	}
	db, err := session.Open(dir, project)
	if err != nil {
		return err
	}
	defer db.Close()
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, min(4096, cfg.UI.InputBytes)), cfg.UI.InputBytes)
	app := App{
		db:           db,
		client:       llm.NewClient(cfg.Model),
		tools:        &workspace.Workspace{Root: root, Writable: cfg.Write},
		input:        scanner,
		maxSteps:     cfg.MaxSteps,
		stream:       cfg.Stream,
		contextTurns: cfg.ContextTurns,
	}
	app.client.Window = cfg.ContextTokens
	if cfg.ContextTokens > 0 {
		fmt.Printf("  Budget contesto · %d token\n", cfg.ContextTokens)
	}
	fmt.Printf("\n  %s  %s\n  %s\n  /help per i comandi · /sessions per riprendere una chat\n", ui.Label("36", "◆ Go Harness"), cfg.Model, project)
	if cfg.Write {
		fmt.Println(writeWarning)
	}
	return app.loop()
}
