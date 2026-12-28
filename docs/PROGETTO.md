# LocalHarness - Progetto

## Panoramica

LocalHarness è una **harness interattiva Go** che permette di:
- Interagire con modelli LLM locali tramite Docker Model Runner
- Manipolare file nel workspace (leggere, scrivere, modificare)
- Generare e verificare automaticamente miglioramenti col comando `/improve`
- Gestire sessioni di chat persistenti con SQLite

## Requisiti

- **Go 1.25.8+** con CGO attivo (per go-sqlite3)
- **Docker Model Runner** con un modello disponibile localmente
- **SQLite** (incluso tramite go-sqlite3)
- Opzionale: **bubblewrap** per i test sandboxizzati

## Struttura del progetto

```
.
├── cmd/harness/      # Main entry point
├── internal/
│   ├── app/          # App principale e loop di input
│   ├── agent/        # Agent wrapper per l'interazione LLM
│   ├── config/       # Configurazione e parsing JSON
│   ├── improve/      # Motore di generazione miglioramenti
│   ├── llm/          # Client HTTP per il runner LLM
│   ├── session/      # Gestione sessioni con SQLite
│   ├── ui/           # Rendering CLI e markdown
│   └── workspace/    # Accesso e scrittura ai file
├── bin/              # Binari compilati
├── internal/config/config.json  # Configurazione incorporata
├── Makefile          # Task di build e test
├── go.mod/go.sum     # Moduli Go
└── README.md         # Documentazione d'uso
```

## Avvio rapido

### Configurazione di base

1. Assicurati che Docker Model Runner sia attivo:
   ```bash
   docker run -it --rm -p 12434:12434 ...
   ```

2. Avvia la harness:
   ```bash
   go run ./cmd/harness
   ```

3. Oppure con workspace specifico:
   ```bash
   go run ./cmd/harness -workspace /percorso/progetto
   ```

## Comandi principali

### Interazione
- `//testo` - Invia testo normale al modello
- `/exit` o `/quit` - Esci dall'app
- `/help` - Mostra tutti i comandi
- `/model` - Mostra il modello corrente
- `/stats` - Mostra statistiche della sessione
- `/history` - Mostra la cronologia della chat

### Workspace
- `/write on|off` - Abilita/disabilita scrittura diretta
- `/undo` - Rimuove l'ultimo turno (prompt utente + tool)
- `/clear` o `/reset` - Riparte da zero (conserva la sessione)

### Sessioni
- `/sessions` - Elenca tutte le sessioni salvate
- `/resume ID` - Riprendi una sessione specifica
- `/delete ID` - Elimina una sessione (richiede conferma)
- `/rename titolo` - Rinomina la sessione attiva

### Miglioramenti
- `/improve [scopo]` - Genera e verifica miglioramenti automatici
  - Se `scopo` è vuoto, cerca problemi di affidabilità e aggiunge test

## Configurazione

### Parametri principali

| Sezione | Parametro | Descrizione |
|---------|-----------|-------------|
| Principale | `model` | Nome del modello Docker Model Runner |
| | `workspace` | Directory del progetto |
| | `stream` | Streaming della risposta |
| | `write` | Scrittura diretta nel workspace |
| | `context_tokens` | Budget token (0 = disabilitato) |
| | `max_steps` | Iterazioni per chat |
| Runner | `endpoint` | URL del runner LLM |
| | `timeout_seconds` | Timeout HTTP |
| Tools | `read_bytes` | Byte letti per `read_file` |
| | `directory_entries` | Max voci per `list_directory` |
| Improve | `timeout_seconds` | Timeout totale per `/improve` |
| | `sandbox_seconds` | Timeout per i test |
| | `test_seconds` | Timeout per singolo test |

### Modifica configurazione

#### Metodo 1: File JSON esterno
```bash
# Crea config.json nel progetto
{
  "context_tokens": 8192,
  "runner": { "timeout_seconds": 120 },
  "tools": { "directory_entries": 50 }
}

# Avvia con la nuova configurazione
go run ./cmd/harness -config config.json
```

#### Metodo 2: Modifica config incorporata
Modifica `internal/config/config.json` e ricompila:
```bash
make build  # o make run
```

#### Precedenza dei valori
1. Flag CLI (`-context-tokens`, `-write`, ecc.)
2. File JSON (`-config`)
3. Configurazione incorporata (`config.json`)

## Comandi per l'uso diretto

```
Crea docs/note.md con il titolo "Note del progetto".
In docs/note.md sostituisci "Note del progetto" con "Note di sviluppo".
/write off  # Disabilita scrittura
```

## Sicurezza

- La scrittura diretta è **disabilitata di default** in modo read-only
- Usa `/write on` per abilitare modifiche
- I file modificati vengono **confermati con git diff** prima dell'uso
- Il comando `/improve` esegue i test in una **sandbox isolata** con bubblewrap
- I percorsi nascosti (`.git`, `.idea`, ecc.) sono **esclusi**

## Testing

### Test unitari
```bash
go test ./...
```

### Test con race detector
```bash
go test -race ./...
```

### Test di sicurezza
```bash
make test
make race
make vet
make check
```

### Test sandboxizzati
```bash
make sandbox
```

## Limitazioni attuali

- Max 100 voci per directory (`directory_entries`)
- Max 4KB per lettura (`read_bytes`)
- Max 1MB per file (`max_file_bytes`)
- Timeout predefiniti per `/improve` (600s totale)
- Solo modelli che supportano il formato OpenAI Chat Completions

## Sviluppo

### Aggiungere nuovi comandi

1. Aggiungi caso nel switch di `internal/app/commands.go`
2. Aggiorna la documentazione in `/help`
3. Aggiorna il README.md

### Aggiungere nuovi strumenti per `/improve`

1. Aggiungi `add("nome", "desc", "param1", "param2")` in `improveSpecs()`
2. Implementa il case corrispondente in `execute()` di `improve/tools.go`
3. Aggiungi validazione e gestione errori

## Contributi

Le modifiche devono:
- Passare tutti i test (`go test -race ./...`)
- Mantenere la compatibilità con Go 1.25.8+
- Non rompere le configurazioni esistenti

## Licenza

Proprietaria - per uso interno all'harness.
