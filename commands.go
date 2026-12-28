package main

import (
	"fmt"
	"strconv"
	"strings"
)

const help = `
  /improve [scopo] Proponi modifiche isolate e verificate al progetto Go
  /new [titolo]    Apri una chat, salvata al primo scambio
  /sessions        Elenca le chat del progetto (* indica quella attiva)
  /resume ID       Riprendi la chat e mostra la cronologia
  /rename titolo   Rinomina la chat attiva
  /delete ID       Elimina una chat dopo conferma
  /undo            Rimuovi l'ultimo scambio, inclusi i tool
  /clear, /reset   Riparti da zero conservando la chat salvata
  /history         Mostra i messaggi
  /think           Attiva o disattiva il thinking
  /model, /stats   Mostra modello o statistiche
  /exit            Esci
  //testo          Invia testo senza interpretare i comandi`

func (a *App) command(line string) error {
	cmd, arg, _ := strings.Cut(line, " ")
	arg = strings.TrimSpace(arg)
	s := a.current
	switch cmd {
	case "/improve":
		return a.improve(arg)
	case "/help":
		fmt.Println(help)
	case "/new", "/reset", "/clear":
		a.current = Session{Title: titleFor(arg)}
		fmt.Println("  Nuova chat · thinking disattivato")
	case "/sessions":
		return a.db.list(s.ID)
	case "/resume", "/delete":
		id, err := strconv.ParseInt(arg, 10, 64)
		if err != nil || id < 1 {
			return fmt.Errorf("uso: %s ID", cmd)
		}
		target, err := a.db.load(id)
		if err != nil {
			return err
		}
		if cmd == "/resume" {
			a.current = target
			fmt.Printf("  #%d %s · thinking %t\n", id, target.Title, target.Thinking)
			history(target)
			return nil
		}
		fmt.Printf("  Eliminare #%d «%s»? Digita sì per confermare: ", id, target.Title)
		if !a.input.Scan() || strings.TrimSpace(a.input.Text()) != "sì" {
			fmt.Println("Annullato.")
			return nil
		}
		if err := a.db.remove(target); err != nil {
			return err
		}
		if s.ID == id {
			a.current = Session{}
		}
		fmt.Println("  Sessione eliminata.")
	case "/rename", "/think":
		if cmd == "/rename" {
			if arg == "" {
				return fmt.Errorf("uso: /rename titolo")
			}
			s.Title = titleFor(arg)
		} else {
			s.Thinking = !s.Thinking
		}
		if s.ID == 0 {
			a.current = s
		} else if err := a.commit(s); err != nil {
			return err
		}
		if cmd == "/think" {
			fmt.Printf("  Thinking: %t\n", s.Thinking)
		} else {
			fmt.Println("  Titolo:", s.Title)
		}
	case "/undo":
		for i := len(s.History) - 1; i >= 0; i-- {
			if s.History[i].Role == "user" {
				s.History = s.History[:i]
				if err := a.commit(s); err != nil {
					return err
				}
				fmt.Println("  Ultimo scambio rimosso.")
				return nil
			}
		}
		return fmt.Errorf("nessuno scambio da rimuovere")
	case "/model":
		fmt.Println(a.client.Model)
	case "/stats":
		stats(s.Stats)
	case "/history":
		history(s)
	default:
		return fmt.Errorf("comando sconosciuto, usa /help")
	}
	return nil
}
