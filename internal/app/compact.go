package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"time"

	"localharness/internal/llm"
	"localharness/internal/ui"
)

func (a *App) compact(arg string) error {
	s := a.current
	switch arg {
	case "off":
		if s.Summary == "" {
			return fmt.Errorf("nessuna sintesi attiva")
		}
		s.Summary = ""
		s.Summarized = 0
		if err := a.commit(s); err != nil {
			return err
		}
		fmt.Println("  Contesto originale ripristinato.")
		return nil
	case "":
	default:
		return fmt.Errorf("uso: /compact [off]")
	}
	start := max(1, s.Summarized)
	if start >= len(s.History) {
		return fmt.Errorf("nessun nuovo turno da sintetizzare")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	client := *a.client
	client.Thinking = false
	client.Meter = llm.Stats{}
	begin := time.Now()
	fmt.Println("  Sintesi in corso · Ctrl+C per annullare")
	summary, err := client.Summarize(ctx, s.Summary, s.History[start:])
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.Summary = summary
	s.Summarized = len(s.History)
	client.Meter.Seconds = time.Since(begin).Seconds()
	s.AddStats(client.Meter)
	if err := a.commit(s); err != nil {
		return err
	}
	fmt.Println("  Sintesi salvata · /compact off per ripristinare il contesto originale")
	fmt.Println(ui.Printable(summary))
	return nil
}
