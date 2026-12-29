package app

import (
	"fmt"
	"strconv"
	"strings"

	"localharness/internal/improve"
	"localharness/internal/llm"
	"localharness/internal/session"
	"localharness/internal/ui"
)

const writeWarning = "  Scrittura diretta attiva · modifiche immediate senza conferma · /write off per disattivarla"

const help = `
  /write [on|off|confirm]  Mostra o cambia la scrittura diretta per questa esecuzione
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
  /compact [off]   Sintetizza la cronologia o ripristina il contesto originale
  /context         Stima il contesto della prossima richiesta
  /model, /stats   Mostra modello o statistiche
  /exit            Esci
  //testo          Invia testo senza interpretare i comandi`

func (a *App) command(line string) error {
	cmd, arg, _ := strings.Cut(line, " ")
	arg = strings.TrimSpace(arg)
	s := a.current
	switch cmd {
	case "/write":
		switch arg {
		case "on", "auto":
			a.tools.Confirm = nil
			a.tools.Writable = true
		case "confirm":
			a.tools.Writable = true
			a.tools.Confirm = a.confirmWrite
		case "off", "read":
			a.tools.Confirm = nil
			a.tools.Writable = false
		case "":
		default:
			return fmt.Errorf("uso: /write [on|off|confirm]")
		}
		if a.tools.Confirm != nil {
			fmt.Println("  Scrittura con conferma per ogni file")
		} else if a.tools.Writable {
			fmt.Println(writeWarning)
		} else {
			fmt.Println("  Chat in sola lettura")
		}
	case "/improve":
		return improve.Run(a.tools.Root, a.client, a.input, arg, a.maxSteps)
	case "/help":
		fmt.Println(help)
	case "/new", "/reset", "/clear":
		a.current = session.Session{Title: session.TitleFor(arg)}
		fmt.Println("  Nuova chat · thinking disattivato")
	case "/sessions":
		sessions, err := a.db.List()
		if err != nil {
			return err
		}
		ui.RenderSessions(sessions, s.ID)
	case "/resume", "/delete":
		id, err := strconv.ParseInt(arg, 10, 64)
		if err != nil || id < 1 {
			return fmt.Errorf("uso: %s ID", cmd)
		}
		target, err := a.db.Load(id)
		if err != nil {
			return err
		}
		if cmd == "/resume" {
			a.current = target
			fmt.Printf("  #%d %s · thinking %t\n", id, target.Title, target.Thinking)
			ui.History(target)
			return nil
		}
		fmt.Printf("  Eliminare #%d «%s»? Digita sì per confermare: ", id, target.Title)
		if !a.input.Scan() || strings.TrimSpace(a.input.Text()) != "sì" {
			fmt.Println("Annullato.")
			return nil
		}
		if err := a.db.Remove(target); err != nil {
			return err
		}
		if s.ID == id {
			a.current = session.Session{}
		}
		fmt.Println("  Sessione eliminata.")
	case "/rename", "/think":
		if cmd == "/rename" {
			if arg == "" {
				return fmt.Errorf("uso: /rename titolo")
			}
			s.Title = session.TitleFor(arg)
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
				if i < s.Summarized {
					s.Summary = ""
					s.Summarized = 0
				}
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
	case "/compact":
		return a.compact(arg)
	case "/context":
		window := a.client.Window
		history := a.chat().ContextHistory()
		used, turns, output, err := llm.PreviewContext(history, a.tools.Specs(), window)
		if err != nil {
			return err
		}
		if s.Summary != "" {
			fmt.Printf("  Sintesi attiva · %d messaggi originali sintetizzati\n", s.Summarized-1)
		}
		fmt.Printf("  Stima prima della domanda · %d turni precedenti · %d token inclusi strumenti e margine\n", turns, used)
		if window == 0 {
			fmt.Println("  Budget disattivato")
		} else {
			fmt.Printf("  Finestra %d · residui per domanda e risposta %d\n", window, window-used)
		}
		fmt.Printf("  Limite risposta stimato a domanda vuota · %d token\n", output)
	case "/stats":
		ui.ShowStats(s.Stats)
	case "/history":
		ui.History(s)
	default:
		return fmt.Errorf("comando sconosciuto, usa /help")
	}
	return nil
}
