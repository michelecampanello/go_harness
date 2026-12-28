package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"charm.land/glamour/v2"
	"github.com/charmbracelet/x/ansi"

	"localharness/internal/config"
	"localharness/internal/llm"
)

func StartStream(client *llm.Client, printed *bool) func() {
	client.OnRetry = func() {
		if *printed {
			fmt.Println()
			*printed = false
		}
		fmt.Fprintln(os.Stderr, "  Contesto esaurito · riprovo con un budget ridotto")
	}
	client.OnText = func(text string) {
		if !*printed {
			fmt.Println("\n  " + Label("32", "✦ Assistente"))
			*printed = true
		}
		fmt.Print(text)
	}
	if w, h := terminalSize(); w >= 24 && h >= 3 {
		if r := markdownRenderer(w); r != nil {
			preview := &streamPreview{out: os.Stdout, renderer: r, width: w, height: min(config.UISettings().PreviewRows, h-1)}
			client.OnText = preview.update
			client.OnStreamEnd = preview.finish
		}
	}
	return func() { client.OnText = nil; client.OnStreamEnd = nil; client.OnRetry = nil }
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
	p.text.WriteString(Printable(delta))
	if time.Since(p.last) < time.Duration(config.UISettings().RefreshMS)*time.Millisecond {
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
