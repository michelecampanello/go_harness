package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"localharness/internal/app"
	"localharness/internal/config"
)

func main() {
	cfg, err := config.Load(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Errore di configurazione:", err)
		os.Exit(2)
	}
	if err := app.Run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "Errore dell'applicazione:", err)
		os.Exit(1)
	}
}
