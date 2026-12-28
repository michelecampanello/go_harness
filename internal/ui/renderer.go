package ui

import (
	"fmt"
	"os"
	"strings"
	"unicode"

	"charm.land/glamour/v2"
	"golang.org/x/term"

	"localharness/internal/config"
	"localharness/internal/llm"
	"localharness/internal/session"
)

func Label(code, s string) string {
	if !term.IsTerminal(int(os.Stdout.Fd())) || os.Getenv("NO_COLOR") != "" {
		return s
	}
	return "\033[1;" + code + "m" + s + "\033[0m"
}

func markdownRenderer(width int) *glamour.TermRenderer {
	r, err := glamour.NewTermRenderer(glamour.WithStandardStyle("dark"), glamour.WithWordWrap(max(20, min(width-4, config.UISettings().MarkdownWidth))), glamour.WithTableWrap(true))
	if err != nil {
		return nil
	}
	return r
}

func terminalSize() (int, int) {
	w, h, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return 0, 0
	}
	return w, h
}

func Render(content string) {
	fmt.Println("\n  " + Label("32", "✦ Assistente"))
	if w, _ := terminalSize(); w > 0 {
		if r := markdownRenderer(w); r != nil {
			if out, err := r.Render(Printable(content)); err == nil {
				fmt.Println(out)
				return
			}
		}
	}
	fmt.Println(content)
}

func ShowStats(m llm.Stats) {
	rate := 0.0
	if m.Seconds > 0 {
		rate = float64(m.Output) / m.Seconds
	}
	fmt.Printf("Richieste %d · %.2f s · ↑ %d · ↓ %d · %.1f tok/s\n", m.Requests, m.Seconds, m.Input, m.Output, rate)
}

func History(s session.Session) {
	for _, m := range s.History {
		if m.Role == "user" {
			fmt.Println("\n  " + Label("36", "❯ Tu") + " " + m.Content)
		}
		if m.Role == "assistant" && len(m.ToolCalls) == 0 {
			Render(m.Content)
		}
	}
}

func RenderSessions(sessions []session.Summary, active int64) {
	if len(sessions) == 0 {
		fmt.Println("  Nessuna conversazione salvata per questo progetto.")
		return
	}
	for _, item := range sessions {
		mark := " "
		if item.ID == active {
			mark = "*"
		}
		fmt.Printf(" %s %4d   %s   %s\n", mark, item.ID, item.Updated.Format("02/01/2006 15:04"), item.Title)
	}
}

func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			return '�'
		}
		return r
	}, s)
}
