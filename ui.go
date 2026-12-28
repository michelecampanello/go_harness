package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"charm.land/glamour/v2"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"
)

func label(code, s string) string {
	if !term.IsTerminal(int(os.Stdout.Fd())) || os.Getenv("NO_COLOR") != "" {
		return s
	}
	return "\033[1;" + code + "m" + s + "\033[0m"
}
func markdownRenderer(width int) *glamour.TermRenderer {
	r, err := glamour.NewTermRenderer(glamour.WithStandardStyle("dark"), glamour.WithWordWrap(max(20, min(width-4, 100))), glamour.WithTableWrap(true))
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

func render(content string) {
	fmt.Println("\n  " + label("32", "✦ Assistente"))
	if w, _ := terminalSize(); w > 0 {
		if r := markdownRenderer(w); r != nil {
			if out, err := r.Render(printable(content)); err == nil {
				fmt.Println(out)
				return
			}
		}
	}
	fmt.Println(content)
}

// Keep the preview within the visible screen so even long replies can be
// replaced by one complete Markdown document without touching scrollback.
type streamPreview struct {
	out                 io.Writer
	renderer            *glamour.TermRenderer
	width, height, rows int
	text                strings.Builder
	last                time.Time
}

func (p *streamPreview) update(delta string) {
	p.text.WriteString(printable(delta))
	if time.Since(p.last) < 100*time.Millisecond {
		return
	}
	p.last = time.Now()
	out, err := p.renderer.Render(p.text.String())
	if err != nil {
		return
	}
	lines := strings.Split(strings.Trim(out, "\n"), "\n")
	lines = lines[max(0, len(lines)-p.height):]
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, p.width-1, "")
	}
	p.erase()
	fmt.Fprint(p.out, strings.Join(lines, "\n"))
	p.rows = len(lines)
}

func (p *streamPreview) erase() {
	if p.rows == 0 {
		return
	}
	if p.rows > 1 {
		fmt.Fprintf(p.out, "\033[%dA", p.rows-1)
	}
	fmt.Fprint(p.out, "\r\033[J")
	p.rows = 0
}

func (p *streamPreview) finish() {
	p.erase()
	p.text.Reset()
	p.last = time.Time{}
}

func stats(m Stats) {
	rate := 0.0
	if m.Seconds > 0 {
		rate = float64(m.Output) / m.Seconds
	}
	fmt.Printf("Richieste %d · %.2f s · ↑ %d · ↓ %d · %.1f tok/s\n", m.Requests, m.Seconds, m.Input, m.Output, rate)
}
func history(s Session) {
	for _, m := range s.History {
		if m.Role == "user" {
			fmt.Println("\n  " + label("36", "❯ Tu") + " " + m.Content)
		}
		if m.Role == "assistant" && len(m.ToolCalls) == 0 {
			render(m.Content)
		}
	}
}
