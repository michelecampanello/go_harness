# Testing LocalHarness

## Panoramica

Il progetto include test per verificare:
- Funzionalità dell'app principale
- Gestione workspace e tool
- Validazione configurazione
- Sessioni SQLite
- Comportamento `/improve`

## Tipi di test

### Unit Test
Test isolati per singole funzioni senza dipendenze esterne.

### Integration Test
Test che coinvolgono più componenti (es. LLM client + agent).

### Sandbox Test
Test che eseguono codice in ambiente isolato (bubblewrap).

## Esecuzione test

### Tutti i test
```bash
go test ./...
```

### Test con race detector
```bash
go test -race ./...
```

### Test specifici per modulo
```bash
go test ./internal/app/...
go test ./internal/improve/...
go test ./internal/llm/...
```

### Test con debug
```bash
go test -v -count=1 ./internal/app
```

## Copertura test

### Generare report
```bash
go test -cover ./...
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out -o coverage.html
```

### Obiettivi minimi
- `app`: 80%
- `improve`: 85%
- `workspace`: 90%
- `session`: 80%
- `config`: 90%

## Test esistenti

### `app_test.go`
- Test `Run()` con configurazioni varie
- Test `/help`, `/exit`, `/quit`
- Test `/resume`, `/delete` con validazione

### `tools_test.go`
- Test `read_file` con offset
- Test `list_directory` con limitazioni
- Test `edit_file` con testo ambiguo
- Test `write_file` con percorsi invalidi

## Test mancanti da aggiungere

### `session/session_test.go`
```go
// Test per:
// - Open/Close database
// - Save/Load sessione
// - List/Remove sessioni
// - Gestione errori
```

### `improve/improve_test.go`
```go
// Test per:
// - newProposal() snapshot
// - execute() tool calls
// - run_tests() in sandbox
// - apply() modifiche
// - rollback() annullamento
```

### `config/config_test.go`
```go
// Test per:
// - Load() con file JSON validi
// - Parse() flag CLI
// - Precedenza valori (CLI > file > embedded)
// - Validazione campi
```

### `llm/client_test.go`
```go
// Test per:
// - Complete() con history
// - Gestione timeout
// - parseOverflow() errori contesto
// - record() usage stats
```

### `workspace/workspace_test.go`
```go
// Test per:
// - safePath() validazione
// - Execute() tool calls
// - Writable on/off
// - OnSave callback
```

## Test di integrazione

### `internal/app/integration_test.go` (da creare)
```go
// Test end-to-end:
// - Avvio app completa
// - Ciclo completo di chat
// - Uso tool read_file, edit_file
// - Comando /improve
// - Gestione sessioni
```

## Test di sicurezza

### `internal/improve/sandbox_test.go` (da creare)
```go
// Test bubblewrap:
// - Timeout enforceato
// - Isolation processi
// - File system boundaries
// - Resource limits
```

### `internal/workspace/security_test.go` (da creare)
```go
// Test sicurezza:
// - Blocco symlink escape
// - Blocco percorsi nascosti
// - Limiti dimensioni file
// - Validazione UTF-8
```

## Fixtures e setup

### Creare fixture
```bash
# Cartella fixtures per dati di test
mkdir -p internal/fixtures/{sessions,config,workspace}

# Esempio: fixture di sessione
cat > internal/fixtures/sessions/normal.json << 'EOF'
{
  "Title": "Test Session",
  "History": [
    {"Role": "user", "Content": "Hello"},
    {"Role": "assistant", "Content": "Hi!"}
  ]
}
EOF
```

### Setup test
```go
func setup(t *testing.T) func() {
    t.Helper()
    dir := t.TempDir()
    return func() {
        // Cleanup
    }
}
```

## Best practices

### Nome test
```go
// Buono:
func TestWorkspace_Execute_ReadFile(t *testing.T)

// Cattivo:
func TestReadFile(t *testing.T)
```

### Assertion
```go
// Buono:
assert.ErrorIs(t, err, context.DeadlineExceeded)

// Cattivo:
if err != nil {
    t.Fatal(err)
}
```

### Table-driven tests
```go
func TestConfig_Load(t *testing.T) {
    tests := map[string]struct {
        input    string
        expect   Config
        expectErr bool
    }{
        "valid": {input: "{}", expect: Config{}},
        "invalid": {input: "not json", expectErr: true},
    }
    
    for name, tc := range tests {
        t.Run(name, func(t *testing.T) {
            // test
        })
    }
}
```

## Debugging test falliti

### Panico in test
```bash
go test -v -p 1 ./internal/app
```

### Log dettagliati
```bash
go test -v -count=1 -run TestSpecific ./internal/app 2>&1 | tee test.log
```

### Breakpoint
```bash
go test -test.run=TestSpecific -test.bash-debug ./internal/app
```

## CI/CD

### GitHub Actions (da configurare)
```yaml
name: Tests
on: [push, pull_request]
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/setup-go@v5
        with:
          go-version: '1.25.8'
      - uses: actions/checkout@v4
      - run: go test -race ./...
      - run: go vet ./...
      - run: go fmt $(go list ./...)
```

## Checklist prima di merge

- [ ] Tutti i test passano (`go test ./...`)
- [ ] Niente warning race (`go test -race ./...`)
- [ ] Niente warning vet (`go vet ./...`)
- [ ] Codice formato (`gofmt -l .` vuoto)
- [ ] Copertura test migliorata (o mantenuta)
- [ ] Documentazione aggiornata
- [ ] README.md aggiornato con comandi nuovi

## Report test

### Comandi utili
```bash
# Summary
go test -cover -coverprofile=coverage.out ./...

# Details
go test -v -cover ./internal/app/...

# Generate HTML
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out -o coverage.html

# Per modulo specifico
go test -cover ./internal/improve/...
```

### Obiettivi di copertura target
| Modulo | Target | Attuale |
|--------|--------|---------|
| app | 80% | TBD |
| improve | 85% | TBD |
| workspace | 90% | TBD |
| session | 80% | TBD |
| config | 90% | TBD |
| llm | 75% | TBD |
| ui | 70% | TBD |
| agent | 75% | TBD |
| **Totale** | **~80%** | **~45%** |
