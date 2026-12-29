package app

import (
	"fmt"
	"strings"
)

// Show the changed lines only, quoting controls and whitespace unambiguously.
func (a *App) confirmWrite(path, before, after string, create bool) bool {
	old, newLines := strings.SplitAfter(before, "\n"), strings.SplitAfter(after, "\n")
	if create {
		old = nil
		fmt.Printf("\n  Nuovo file %q\n", path)
	} else {
		fmt.Printf("\n  Modifica %q\n", path)
	}
	start := 0
	for start < len(old) && start < len(newLines) && old[start] == newLines[start] {
		start++
	}
	old, newLines = old[start:], newLines[start:]
	for len(old) > 0 && len(newLines) > 0 && old[len(old)-1] == newLines[len(newLines)-1] {
		old, newLines = old[:len(old)-1], newLines[:len(newLines)-1]
	}
	fmt.Printf("  @@ riga %d @@\n", start+1)
	for _, line := range old {
		fmt.Printf("- %q\n", line)
	}
	for _, line := range newLines {
		fmt.Printf("+ %q\n", line)
	}
	fmt.Printf("  Per salvare %q digita applica: ", path)
	return a.input.Scan() && a.input.Text() == "applica"
}
