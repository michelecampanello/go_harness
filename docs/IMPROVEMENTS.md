# Proposte di miglioramento per LocalHarness

## 1. Miglioramenti critici (priorità alta)

### 1.1 Aggiungere test per moduli critici

**File da creare:**
- `internal/session/session_test.go`
- `internal/improve/improve_test.go`
- `internal/config/config_test.go`

**Obiettivo:** Copertura > 80% sui moduli con:
- Validazione input
- Gestione errori
- Comportamento edge case

### 1.2 Tipizzazione degli errori

**File da modificare:**
- `internal/app/app.go`
- `internal/improve/improve.go`
- `internal/workspace/workspace.go`

**Obiettivo:** Sostituire stringhe error con tipizzazione:
```go
type HarnessError struct {
    Code    string
    Message string
}
```

### 1.3 Migliorare gestione timeout

**File da modificare:**
- `internal/improve/improve.go`
- `internal/app/commands.go`

**Obiettivo:**
- Timeout escalanti per `/improve`
- Cancelazione più rapida per `/resume`, `/delete`
- Feedback utente in tempo reale

## 2. Miglioramenti funzionali (priorità media)

### 2.1 Nuovi comandi utili

| Comando | Descrizione |
|---------|-------------|
| `/save` | Salva snapshot della sessione attuale |
| `/export` | Esporta sessione in file JSON |
| `/import file.json` | Importa sessione |
| `/backup` | Crea backup della cartella workspace |
| `/restore` | Ripristina da backup |

### 2.2 Migliorare `/improve`

**Funzionalità aggiuntive:**
- `/improve --dry-run` - Mostra proposta senza applicarla
- `/improve --verbose` - Dettagli aggiuntivi sui passaggi
- `/improve --keep` - Mantieni file non modificati per confronto
- `/improve --test-only` - Esegui solo test, nessuna modifica

### 2.3 Migliorare la validazione config

**File da creare:**
- `internal/config/validator.go`

**Funzionalità:**
- Validazione schemi JSON
- Suggerimenti per valori errati
- Checksum per rilevare modifiche non autorizzate

## 3. Miglioramenti UX (priorità bassa)

### 3.1 Migliorare il rendering markdown

**File da modificare:**
- `internal/ui/preview.go`

**Obiettivo:**
- Indicatore di caricamento per streaming
- Scroll sincronizzato con output
- Supporto per blocchi codice con highlighting

### 3.2 Migliorare feedback errori

**File da modificare:**
- `internal/ui/renderer.go`
- `internal/workspace/tools.go`

**Obiettivo:**
- Errori categorizzati (syntax, permission, network, ecc.)
- Suggerimenti di correzione
- Stack trace opzionale con flag `--debug`

### 3.3 Migliorare la UI

**Obiettivo:**
- Barra di stato fissa (token usati, tempo, velocità)
- Indicatore progresso per `/improve`
- Hotkey per comandi frequenti (`Ctrl+S` per `/save`, ecc.)

## 4. Miglioramenti performance

### 4.1 Ottimizzazioni I/O

**File da modificare:**
- `internal/workspace/write.go`
- `internal/workspace/tools.go`

**Obiettivo:**
- Buffering asincrono per letture multiple
- Caching per file non modificati
- Parallelizzazione per `list_directory`

### 4.2 Ottimizzazioni LLM

**File da modificare:**
- `internal/llm/client.go`

**Obiettivo:**
- Batch requests per tool calls paralleli
- Compressione risposte grandi
- Retry con backoff esponenziale

## 5. Miglioramenti sicurezza

### 5.1 Validazione percorsi estesa

**File da modificare:**
- `internal/workspace/tools.go`

**Obiettivo:**
- Controllo symlink per prevenire escapes
- Whitelist di directory accessibili
- Quota di spazio disponibile

### 5.2 Audit trail

**File da creare:**
- `internal/audit/audit.go`

**Obiettivo:**
- Log di tutte le modifiche ai file
- Hash checksum per rilevare tampering
- Rotazione log automatiche

## 6. Documentazione mancante

### 6.1 Documentazione API

**File da creare:**
- `docs/API.md`

**Contenuto:**
- Tipi pubblici
- Interfacce implementabili
- Esempi di uso avanzato

### 6.2 Esempi

**File da creare:**
- `examples/basic.md`
- `examples/improve.md`
- `examples/custom_tools.md`

### 6.3 Troubleshooting

**File da creare:**
- `docs/TROUBLESHOOTING.md`

**Contenuto:**
- Problemi comuni e soluzioni
- Debug mode
- Log locations

## Roadmap suggerita

### Sprint 1 (1-2 settimane)
- [ ] 1.1 Test per moduli critici
- [ ] 1.2 Tipizzazione errori
- [ ] 2.1 Comandi `/save`, `/export`, `/import`
- [ ] 3.1 Rendering markdown migliorato

### Sprint 2 (2-3 settimane)
- [ ] 1.3 Migliorare `/improve`
- [ ] 2.2 Validazione config
- [ ] 3.2 Feedback errori migliorato
- [ ] 4.1 Ottimizzazioni I/O

### Sprint 3 (2-4 settimane)
- [ ] 5.1 Validazione percorsi
- [ ] 5.2 Audit trail
- [ ] 6.1 Documentazione API
- [ ] 6.2 Esempi

## Note per i contributori

1. **Tutti i cambiamenti devono passare:** `go test -race ./...`
2. **Usa PR con test aggiuntivi** prima di push
3. **Mantieni la compatibilità** con Go 1.25.8+
4. **Aggiorna README.md** per comandi nuovi
5. **Commenta il codice** in italiano

## Priorità attuali

Basandomi sull'analisi, le modifiche più urgenti sono:

1. **Test coverage** - Rischio di regressioni non rilevate
2. **Tipizzazione errori** - Difficoltà di debugging
3. **Documentazione** - Difficoltà di onboarding
4. **Comandi utili** - `/save`, `/export` sono richiesti dall'utente

Vuoi che implementi uno di questi miglioramenti?
