package main

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestMarkdownPreview(t *testing.T) {
	var out strings.Builder
	p := streamPreview{out: &out, renderer: markdownRenderer(64), width: 64, height: 3}
	if p.renderer == nil {
		t.Fatal("renderer assente")
	}
	p.update("**cia")
	p.last = time.Time{}
	out.Reset()
	p.update("o**")
	if text := ansi.Strip(out.String()); !strings.Contains(text, "ciao") || strings.Contains(text, "**") {
		t.Fatal(text)
	}
	p.last = time.Time{}
	p.update("\n\n" + strings.Repeat("riga\n\n", 20))
	if p.rows != 3 {
		t.Fatal(p.rows)
	}
	out.Reset()
	p.finish()
	if out.String() != "\033[2A\r\033[J" || p.rows != 0 || p.text.Len() != 0 {
		t.Fatalf("%q", out.String())
	}
	p.update("**nuovo**")
	if !strings.Contains(ansi.Strip(out.String()), "nuovo") {
		t.Fatal(out.String())
	}
}
