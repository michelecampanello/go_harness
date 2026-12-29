package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"localharness/internal/agent"
	"localharness/internal/llm"
	"localharness/internal/session"
	"localharness/internal/ui"
	"localharness/internal/workspace"
)

type SessionStore interface {
	Save(*session.Session) error
	Load(int64) (session.Session, error)
	List() ([]session.Summary, error)
	Remove(session.Session) error
}

type App struct {
	db           SessionStore
	client       *llm.Client
	tools        *workspace.Workspace
	current      session.Session
	input        *bufio.Scanner
	contextTurns int
	maxSteps     int
	stream       bool
}

func (a *App) loop() error {
	for {
		prompt := "❯"
		if a.tools.Confirm != nil {
			prompt = "✎ Conferma · " + prompt
		} else if a.tools.Writable {
			prompt = "✎ Scrittura · " + prompt
		}
		fmt.Printf("\n  %s ", ui.Label("36", prompt))
		if !a.input.Scan() {
			err := a.input.Err()
			if err != nil {
				fmt.Fprintln(os.Stderr, "Errore nell'input:", err)
			}
			return err
		}
		line := strings.TrimSpace(a.input.Text())
		if line == "" {
			continue
		}
		if line == "/exit" || line == "/quit" {
			return nil
		}
		var err error
		if strings.HasPrefix(line, "/") && !strings.HasPrefix(line, "//") {
			err = a.command(line)
		} else {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
			err = a.ask(ctx, strings.TrimPrefix(line, "//"))
			stop()
			if errors.Is(err, context.Canceled) {
				fmt.Println("\n  Turno annullato.")
				continue
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, ui.Label("31", "Errore"), ":", err)
		}
	}
}

func (a *App) commit(s session.Session) error {
	if err := a.db.Save(&s); err != nil {
		return err
	}
	a.current = s
	return nil
}

func (a *App) ask(ctx context.Context, p string) error {
	s := a.current
	a.client.Thinking = s.Thinking
	a.client.Meter = llm.Stats{}
	tools := *a.tools
	tools.Done = ctx.Done()
	if tools.Writable {
		var saved []string
		tools.OnSave = func(path string) { saved = append(saved, path) }
		defer func() {
			if len(saved) == 0 {
				fmt.Fprintln(os.Stderr, "  Workspace · nessun file scritto in questo turno")
				return
			}
			fmt.Fprintf(os.Stderr, "  Workspace · scritture completate: %q\n", saved)
		}()
	}
	agent := a.chat()
	agent.Tools = &tools
	printed := false
	if a.stream {
		stop := ui.StartStream(a.client, &printed)
		defer stop()
	}
	start := time.Now()
	reply, err := agent.Ask(ctx, p)
	if printed {
		fmt.Println()
	}
	if err != nil {
		return err
	}
	m := a.client.Meter
	m.Seconds = time.Since(start).Seconds()
	s.FinishTurn(p, agent.History, m)
	err = a.commit(s)
	if !printed {
		ui.Render(reply)
	}
	if err != nil {
		return fmt.Errorf("risposta non salvata, cronologia invariata: %w", err)
	}
	fmt.Printf("  #%d · ", a.current.ID)
	ui.ShowStats(m)
	return nil
}

func (a *App) chat() *agent.Agent {
	s := a.current
	return &agent.Agent{MaxSteps: a.maxSteps, ContextTurns: a.contextTurns, Client: a.client, History: s.History, Summary: s.Summary, Summarized: s.Summarized, Tools: a.tools, Log: os.Stderr}
}
