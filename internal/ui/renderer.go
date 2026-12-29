package ui

import (
	"fmt"
	"os"
	"strings"
	"unicode"

	"charm.land/glamour/v2"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"

	"localharness/internal/config"
	"localharness/internal/llm"
	"localharness/internal/session"
)

func colorEnabled() bool {
	return os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" && term.IsTerminal(int(os.Stdout.Fd()))
}

func style(code, s string) string {
	if !colorEnabled() || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func Label(code, s string) string { return style("1;"+code, s) }

func terminalSize() (int, int) {
	w, h, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || os.Getenv("TERM") == "dumb" {
		return 0, 0
	}
	return w, h
}

func markdownRenderer(width int) *glamour.TermRenderer {
	limit := config.UISettings().MarkdownWidth
	if limit <= 0 {
		limit = 88
	}
	r, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(min(max(20, width-4), max(20, limit))),
		glamour.WithTableWrap(true),
	)
	if err != nil {
		return nil
	}
	return r
}

func messageText(s string) string {
	return strings.Trim(Printable(strings.ReplaceAll(s, "\r\n", "\n")), "\n")
}

func plainMessage(s, prefix string, w int) {
	if w > 0 {
		s = strings.ReplaceAll(s, "\t", "    ")
		s = ansi.Hardwrap(s, max(2, w-ansi.StringWidth(prefix)), true)
	}
	fmt.Println(prefix + strings.ReplaceAll(s, "\n", "\n"+prefix))
}

func Render(content string) {
	w, _ := terminalSize()
	text := messageText(content)
	fmt.Println("\n  " + Label("32", "✦ Assistente"))
	if w >= 24 && colorEnabled() {
		if r := markdownRenderer(w); r != nil {
			if out, err := r.Render(text); err == nil {
				fmt.Println(strings.Trim(out, "\n"))
				return
			}
		}
	}
	plainMessage(text, "  ", w)
}

func ShowStats(m llm.Stats) {
	rate := 0.0
	if m.Seconds > 0 {
		rate = float64(m.Output) / m.Seconds
	}
	w, _ := terminalSize()
	parts := []string{
		fmt.Sprintf("%d richieste", m.Requests),
		fmt.Sprintf("%.2f s", m.Seconds),
		fmt.Sprintf("↑ %d", m.Input),
		fmt.Sprintf("↓ %d", m.Output),
		fmt.Sprintf("%.1f tok/s", rate),
	}
	if m.Requests == 1 {
		parts[0] = "1 richiesta"
	}
	line := ""
	for _, part := range parts {
		if line != "" {
			if w > 0 && ansi.StringWidth(line)+5+ansi.StringWidth(part) > w {
				fmt.Println("  " + style("2", line))
				line = ""
			} else {
				line += " · "
			}
		}
		line += part
	}
	fmt.Println("  " + style("2", line))
}

func History(s session.Session) {
	w, _ := terminalSize()
	for _, m := range s.History {
		switch m.Role {
		case "user":
			fmt.Println("\n  " + Label("36", "❯"))
			prefix := "  "
			if w > 0 {
				prefix += style("36", "│") + " "
			}
			plainMessage(messageText(m.Content), prefix, w)
		case "assistant":
			if len(m.ToolCalls) == 0 {
				Render(m.Content)
			}
		}
	}
}

func RenderSessions(sessions []session.Summary, active int64) {
	if len(sessions) == 0 {
		fmt.Println("  Nessuna conversazione salvata per questo progetto.")
		return
	}
	w, _ := terminalSize()
	idWidth := 2
	for _, s := range sessions {
		idWidth = max(idWidth, len(fmt.Sprint(s.ID)))
	}
	dateFormat := "02/01/2006 15:04"
	if w > 0 && w < idWidth+46 {
		dateFormat = "02/01 15:04"
	}
	if w > 0 && w < idWidth+32 {
		dateFormat = ""
	}
	dateWidth := len(dateFormat)
	header := fmt.Sprintf("    %*s  ", idWidth, "ID")
	if dateWidth > 0 {
		header += fmt.Sprintf("%-*s  ", dateWidth, "Aggiornata")
	}
	heading := "Conversazione"
	if w > 0 && len(header)+len(heading) > w {
		heading = "Titolo"
	}
	fmt.Println("\n" + style("2", header+heading))
	for _, s := range sessions {
		title := strings.Join(strings.Fields(Printable(s.Title)), " ")
		if title == "" {
			title = "Senza titolo"
		}
		if w > 0 {
			title = ansi.Truncate(title, max(1, w-len(header)), "…")
		}
		mark := " "
		id := fmt.Sprintf("%*d", idWidth, s.ID)
		if s.ID == active {
			mark = Label("32", "●")
			id = Label("32", id)
			title = Label("32", title)
		}
		row := "  " + mark + " " + id + "  "
		if dateWidth > 0 {
			row += style("2", s.Updated.Format(dateFormat)) + "  "
		}
		fmt.Println(row + title)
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
