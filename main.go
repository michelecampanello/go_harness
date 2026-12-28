package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

type App struct {
	db           *Store
	client       *Client
	tools        *Workspace
	current      Session
	input        *bufio.Scanner
	contextTurns int
	maxSteps     int
	stream       bool
}

const defaultModel = "ai/qwen3.5:9B-UD-Q4_K_XL"
const qwenWindow = 32768

func main() {
	model := flag.String("model", defaultModel, "Modello Docker Model Runner")
	workspace := flag.String("workspace", ".", "Cartella del progetto")
	turns := flag.Int("context-turns", 0, "Turni precedenti inviati al modello (0 = tutti)")
	stream := flag.Bool("stream", true, "Mostra la risposta durante la generazione")
	window := flag.Int("context-tokens", -1, "Finestra in token (-1 = 32768 per Qwen predefinito, 4096 per altri modelli, 0 = senza budget)")
	steps := flag.Int("max-steps", 32, "Iterazioni per chat e /improve (0 = senza limite)")
	flag.Parse()
	if *steps < 0 {
		fmt.Fprintln(os.Stderr, "-max-steps deve essere >= 0")
		os.Exit(2)
	}
	if *window == -1 {
		*window = 4096
		if strings.TrimPrefix(*model, "docker.io/") == defaultModel {
			*window = qwenWindow
		}
	}
	if *window != 0 && *window < 1024 {
		fmt.Fprintln(os.Stderr, "-context-tokens deve essere -1, 0 o almeno 1024")
		os.Exit(2)
	}
	if *turns < 0 {
		fmt.Fprintln(os.Stderr, "-context-turns deve essere >= 0")
		os.Exit(2)
	}
	if err := run(*model, *workspace, *turns, *window, *steps, *stream); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(model, workspace string, turns, window, steps int, stream bool) error {
	project, err := filepath.Abs(workspace)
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
	dir, err := dataDir()
	if err != nil {
		return err
	}
	db, err := openStore(dir, project)
	if err != nil {
		return err
	}
	defer db.Close()
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	app := App{maxSteps: steps, stream: stream, contextTurns: turns, db: db, client: NewClient(model), tools: &Workspace{Root: root}, input: scanner}
	app.client.Window = window
	if window > 0 {
		fmt.Printf("  Budget contesto · %d token\n", window)
	}
	fmt.Printf("\n  %s  %s\n  %s\n  /help per i comandi · /sessions per riprendere una chat\n", label("36", "◆ Go Harness"), model, project)
	for {
		fmt.Printf("\n  %s ", label("36", "❯ Tu"))
		if !scanner.Scan() {
			return scanner.Err()
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if line == "/exit" || line == "/quit" {
			return nil
		}
		if strings.HasPrefix(line, "/") && !strings.HasPrefix(line, "//") {
			err = app.command(line)
		} else {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
			err = app.ask(ctx, strings.TrimPrefix(line, "//"))
			stop()
			if errors.Is(err, context.Canceled) {
				fmt.Println("\n  Turno annullato.")
				continue
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, label("31", "Errore"), err)
		}
	}
}
func (a *App) commit(s Session) error {
	if err := a.db.save(&s); err != nil {
		return err
	}
	a.current = s
	return nil
}
func (a *App) ask(ctx context.Context, p string) error {
	s := a.current
	a.client.Thinking = s.Thinking
	a.client.Meter = Stats{}
	agent := Agent{MaxSteps: a.maxSteps, ContextTurns: a.contextTurns, Client: a.client, History: s.History, Tools: a.tools, Log: os.Stderr}
	printed := false
	if a.stream {
		a.client.OnText = func(text string) {
			if !printed {
				fmt.Println("\n  " + label("32", "✦ Assistente"))
				printed = true
			}
			fmt.Print(text)
		}
		if w, h := terminalSize(); w >= 24 && h >= 3 {
			if r := markdownRenderer(w); r != nil {
				preview := &streamPreview{out: os.Stdout, renderer: r, width: w, height: min(8, h-1)}
				a.client.OnText = preview.update
				a.client.OnStreamEnd = preview.finish
			}
		}
		defer func() { a.client.OnText = nil; a.client.OnStreamEnd = nil }()
	}
	start := time.Now()
	reply, err := agent.Ask(ctx, p)
	if printed {
		fmt.Println()
	}
	if err != nil {
		return err
	}
	s.History = agent.History
	for i := range s.History {
		s.History[i].Reasoning = ""
	}
	if s.Title == "" {
		s.Title = titleFor(p)
	}
	m := a.client.Meter
	m.Seconds = time.Since(start).Seconds()
	s.Stats.Requests += m.Requests
	s.Stats.Seconds += m.Seconds
	s.Stats.Input += m.Input
	s.Stats.Output += m.Output
	err = a.commit(s)
	if !printed {
		render(reply)
	}
	if err != nil {
		return fmt.Errorf("risposta non salvata, cronologia invariata: %w", err)
	}
	fmt.Printf("  #%d · ", a.current.ID)
	stats(m)
	return nil
}
