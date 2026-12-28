package main

import (
	"fmt"
	"os"
	"strings"

	"charm.land/glamour/v2"
	"golang.org/x/term"
)

const (
	reset = "\033[0m"
	bold  = "\033[1m"
	dim   = "\033[2m"

	cyan  = "\033[38;2;103;232;249m"
	green = "\033[38;2;134;239;172m"
	gray  = "\033[38;2;148;163;184m"
	red   = "\033[38;2;252;165;165m"
)

func renderMarkdown(content string) string {
	width, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil {
		width = 80
	}

	width = max(20, min(width-4, 100))

	renderer, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(width),
		glamour.WithTableWrap(true),
	)
	if err != nil {
		return content
	}

	rendered, err := renderer.Render(content)
	if err != nil {
		return content
	}

	return strings.Trim(rendered, "\n")
}

func printWelcome(model string) {
	fmt.Println()
	fmt.Printf("  %s%s◆ Local Harness%s\n", bold, cyan, reset)
	fmt.Printf("  %s%s%s\n", gray, model, reset)
	fmt.Println()
	fmt.Printf("  %sDigita /exit per uscire%s\n", dim, reset)
	printDivider()
}

func printDivider() {
	fmt.Printf("\n  %s%s%s\n", dim, strings.Repeat("─", 56), reset)
}

func printPrompt() {
	fmt.Printf("\n  %s%s❯ Tu%s\n\n  ", bold, cyan, reset)
}

func printResponse(content string) {
	fmt.Printf("\n  %s%s✦ Qwen%s\n\n", bold, green, reset)

	fmt.Println(renderMarkdown(content))

	fmt.Println()
}

func printStats(elapsed float64, usage Usage) {
	var tps float64

	if elapsed > 0 {
		tps = float64(usage.CompletionTokens) / elapsed
	}

	fmt.Printf(
		"  %s◷ %.2fs  ·  ↑ %d  ·  ↓ %d  ·  %.1f tok/s%s\n",
		gray,
		elapsed,
		usage.PromptTokens,
		usage.CompletionTokens,
		tps,
		reset,
	)
}

func printError(err error) {
	fmt.Printf("\n  %s%s✕ Errore%s\n\n", bold, red, reset)
	fmt.Printf("  %s%v%s\n\n", red, err, reset)
}

func printGoodbye() {
	fmt.Printf("\n  %sSessione terminata.%s\n\n", gray, reset)
}
