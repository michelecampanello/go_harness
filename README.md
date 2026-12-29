# Go Harness con SQLite

## Avvio su CachyOS

Usa Go 1.25.8 o successivo e GCC con CGO attivo. Il driver go-sqlite3 include SQLite. Al primo avvio Go scarica i moduli. Avvia Docker Model Runner con il modello disponibile sul tuo PC.

```fish
go test ./...
go run ./cmd/harness -workspace .
```

Per usare un altro progetto sostituisci il punto dopo -workspace con il percorso della cartella. Il modello predefinito è `hf.co/Qwen/Qwen3-0.6B`. Puoi cambiarlo con -model. Docker Model Runner seleziona il backend su 127.0.0.1:12434. Per questa versione BF16 serve vLLM. Con `-stream` il terminale mostra in tempo reale le ultime otto righe della risposta e poi il Markdown completo formattato da Glamour, come in `/history`. Per impostazione predefinita l’anteprima è disattivata. L’output reindirizzato rimane in testo semplice. Imposta NO_COLOR=1 per il testo semplice.

## Configurazione

I parametri predefiniti sono in [internal/config/config.json](internal/config/config.json). Go incorpora il file nel binario durante la compilazione. Dopo una modifica, usa `make run` o ricompila con `make build`.

Per cambiare i parametri senza ricompilare passa un file JSON con `-config`. Puoi specificare solo i campi da cambiare, anche nelle sezioni annidate. Per esempio, salva questo contenuto in `locale.json`.

```json
{
  "context_tokens": 4096,
  "stream": false,
  "runner": { "timeout_seconds": 180 },
  "tools": { "directory_entries": 50 }
}
```

```sh
bin/harness -config locale.json
make run ARGS="-config locale.json -max-steps 12"
```

I flag espliciti hanno precedenza sul file indicato con `-config`, che a sua volta ha precedenza sui valori incorporati. Il programma legge la configurazione all’avvio. I percorsi relativi partono dalla directory di esecuzione. Il workspace non viene esaminato alla ricerca di configurazioni. Usa soltanto file fidati, perché `write` può attivare la scrittura diretta.

| Sezione | Parametri |
| --- | --- |
| Principale | Modello, workspace, streaming, scrittura, contesto e iterazioni |
| `runner` | Endpoint HTTP(S) su IP di loopback, timeout, dimensione della risposta e budget in token |
| `tools` | Chiamate per passo, byte per lettura, voci per elenco e dimensione massima dei file |
| `improve` | Timeout della proposta, di Bubblewrap e dei test, limiti dei log e dei risultati |
| `ui` | Dimensione dell’input, lunghezza dei titoli, righe e frequenza dell’anteprima, larghezza Markdown |

Con `context_tokens` a -1, il modello identificato da `runner.qwen_model` usa `runner.qwen_context`. Gli altri modelli usano `runner.fallback_context`. Il valore 0 disattiva il budget. I limiti descritti di seguito sono quelli predefiniti.

### Profili per modello

Puoi inserire `profiles` nel file passato a `-config`. Esempio facoltativo per limitare le chiamate simultanee del modello piccolo e usare una finestra più ampia per il secondo modello se il runner la supporta.

```json
{
  "profiles": {
    "hf.co/Qwen/Qwen3-0.6B": {
      "context_tokens": 4096,
      "context_turns": 4,
      "max_steps": 12,
      "calls_per_step": 1
    },
    "ai/qwen3.5:9B-UD-Q4_K_XL": {
      "context_tokens": 32768,
      "max_steps": 32,
      "calls_per_step": 8
    }
  }
}
```

Il modello selezionato con `-model` ha precedenza su quello nel file. La ricerca usa prima il nome esatto, poi prova senza il prefisso `docker.io/`. Le opzioni del profilo prevalgono sui valori generali del file, mentre i flag espliciti prevalgono sul profilo. I campi omessi mantengono il valore generale. Senza profilo corrispondente restano attive le impostazioni generali.

## Modifiche dirette

La chat parte in sola lettura nella cartella scelta con `-workspace` (di default quella corrente). Per abilitare la scrittura usa `go run ./cmd/harness -write`. Durante la chat, `/write` mostra la modalità, `/write off` disattiva la scrittura e `/write on` la riattiva. La scelta vale per l’intera esecuzione, anche cambiando chat.

Con `/write confirm` il terminale mostra il percorso e le righe modificate prima di ogni scrittura. Le righe sono tra virgolette e i caratteri di controllo sono visibili come sequenze di escape. Digita esattamente `applica` per autorizzare il singolo file. Qualsiasi altra risposta rifiuta l’operazione. `/write read` e `/write auto` sono sinonimi di `/write off` e `/write on`.

```text
/write on
Crea docs/note.md con il titolo "Note del progetto".
In docs/note.md sostituisci "Note del progetto" con "Note di sviluppo".
/write off
```

Con `/write on` il modello può applicare modifiche immediate senza conferma e senza test automatici. Usa un workspace fidato e controlla le differenze con `git diff` e i file nuovi con `git status`. Le modifiche restano su disco anche dopo Ctrl+C, errori o `/undo`. Per una proposta da verificare e approvare usa `/improve`.

Lo strumento `write_file` crea nuovi file e le directory mancanti. `edit_file` sostituisce una sola occorrenza esatta in un file esistente. Sono ammessi file di testo UTF-8 fino a 1 MiB con percorsi relativi, senza componenti nascosti o link simbolici. La sostituzione conserva i bit di permesso del file, ma può cambiare altri metadati e separa eventuali collegamenti fisici.

## Contesto e interruzioni

La chat e /improve usano il budget indicato nella configurazione per il modello selezionato. Se il runner segnala un limite inferiore, il client con budget attivo lo adotta per le richieste successive e riprova una sola volta se può ridurre il prompt. Se il runner segnala un contesto esaurito senza specificare il limite, anche durante lo streaming, il client con budget attivo riprova una sola volta con meno spazio per la risposta e, quando possibile, meno cronologia. La cronologia salvata resta integra.

Per usare 32768 token, configura prima il runner e poi avvia il client con lo stesso limite.

```fish
docker model configure --context-size 32768 hf.co/Qwen/Qwen3-0.6B
docker model configure show hf.co/Qwen/Qwen3-0.6B
go run ./cmd/harness -context-tokens 32768
```

Il budget del client è visibile all’avvio. Puoi cambiarlo con `-context-tokens 8192` se hai configurato il runner per quella capacità. Il flag regola solo il client. A ogni richiesta il client stima il costo del prompt e degli strumenti usando circa tre byte JSON per token più un margine. Mantiene i turni recenti che entrano nella finestra, riservando da 512 a 4096 token per la risposta (massimo 2048 sotto i 16384 token). Se uno scambio precedente non entra per via degli strumenti, prova a includere solo la domanda e la risposta finale. Se il turno corrente supera il budget, il client omette dalla richiesta i gruppi di chiamate e risultati più vecchi. Conserva la domanda e il gruppo più recente. Se necessario, abbrevia i risultati più lunghi indicando quanti byte sono stati omessi. La cronologia salvata conserva i risultati originali. Se anche la domanda e le chiamate con i risultati ridotti superano il budget, la richiesta si ferma. La stima può differire dal conteggio del modello. Usa `-context-tokens 0` per disattivarla.

Per ridurre ulteriormente il testo inviato a ogni richiesta, avvia ad esempio `go run ./cmd/harness -workspace . -context-turns 4`. Il modello riceve il messaggio di sistema, gli ultimi quattro turni completi e il turno in corso. Ogni turno include le chiamate agli strumenti e i risultati. Il limite conta gli scambi, non i token. Con il valore predefinito 0 si applica solo il budget in token. SQLite e /history conservano comunque tutti gli scambi completati.

Durante una richiesta al modello, Ctrl+C annulla il turno e ti riporta al prompt senza salvarlo. Al prompt Ctrl+C chiude il programma.

## Iterazioni

Chat e /improve hanno un limite predefinito di 32 iterazioni. Per aumentarlo usa `go run ./cmd/harness -max-steps 64`. Con `go run ./cmd/harness -max-steps 0` disattivi il limite numerico. Rimane il controllo delle ripetizioni. Usa Ctrl+C per interromperlo.

Il terminale mostra il numero del passo e il nome dello strumento. Se una sequenza di uno, due o tre passi produce due volte gli stessi risultati con gli stessi argomenti, il modello riceve un invito a cambiare strategia. Alla terza sequenza identica la chat passa alla sintesi e /improve verifica la proposta parziale. Una modifica effettiva nella copia di lavoro azzera il conteggio.

Se la chat esaurisce le iterazioni esegue una richiesta aggiuntiva senza strumenti per riassumere i risultati. In una singola iterazione il modello può richiedere fino a 8 chiamate agli strumenti.

## Sessioni

All'avvio parti con una chat vuota. Esempio di utilizzo in due avvii nella stessa cartella di progetto.

```text
/new Studio Go
Spiegami le goroutine
/rename Concorrenza in Go
/sessions
/exit
```

Al riavvio digita /sessions e poi /resume 1 sostituendo 1 con l'ID mostrato. Il percorso assoluto del progetto determina quali chat vedrai. Il modello resta quello scelto all'avvio.

- /new [titolo] apre una chat. La prima risposta completa crea il record e assegna un ID. Senza titolo viene usata la prima domanda abbreviata.
- /sessions mostra i titoli dal più recente. /history mostra lo scambio attivo.
- /resume ID ripristina messaggi, chiamate e risultati dei tool, statistiche e scelta del thinking.
- /rename titolo aggiorna il titolo attivo.
- /delete ID richiede di digitare sì. Se elimini la chat attiva riparti da zero.
- /undo annulla l'ultimo turno inclusi i tool, mantenendo le statistiche cumulative.
- /reset e /clear aprono una chat vuota lasciando recuperabile la precedente.
- `/compact` chiede al modello una sintesi dei turni completati, senza strumenti. Per conversazioni lunghe può richiedere più chiamate. Considera domande, risposte finali e conferme di salvataggio dei file. Il modello può omettere dettagli. Controlla la sintesi stampata prima di continuare.
- La sintesi è salvata nella sessione e sostituisce i turni sintetizzati nel contesto come uno scambio precedente, soggetto al budget in token. `/history` conserva la cronologia originale. Un altro `/compact` aggiorna la sintesi con i turni nuovi. `/compact off` ripristina il contesto originale con i limiti configurati. `/undo` invalida la sintesi se rimuove un turno già sintetizzato.
- `/context` stima i token della prossima richiesta a domanda vuota, i turni inclusi e il limite di risposta. Tiene conto degli strumenti attivi e del budget corrente senza contattare il modello.
- /think cambia il thinking, inizialmente disattivato. /model e /stats mostrano i dati della sessione. /help elenca i comandi.
- /exit chiude il programma. Per inviare un percorso assoluto come testo scrivi ad esempio // /home/nome.

## Dati locali

Il database si trova in $XDG_DATA_HOME/go-harness/sessions.db oppure ~/.local/share/go-harness/sessions.db. Contiene testo in chiaro, inclusi frammenti di file letti dai tool. Non condividerlo. La cancellazione è logica e non garantisce la sovrascrittura dei dati. Ogni turno completato aggiorna il record in una singola operazione. Se una seconda istanza modifica lo stesso record, ricaricalo con /resume prima di continuare.

La chat e `/improve` offrono due ricerche letterali sensibili alle maiuscole. `find_files` cerca nel percorso relativo e `search_code` restituisce le righe corrispondenti con percorso e numero. Entrambi accettano `{"query":"testo"}` e ignorano elementi nascosti, link simbolici, vendor e node_modules. La ricerca visita fino a 10.000 elementi. Per il contenuto considera file UTF-8 fino a `tools.max_file_bytes` e legge fino a 64 MiB complessivi. I risultati sono limitati da `tools.read_bytes` in chat e `improve.search_bytes` nella proposta.

Gli strumenti list_directory e read_file operano in sola lettura tramite os.OpenRoot. Scegli un progetto fidato senza segreti. Ogni lettura restituisce fino a 4096 byte di testo. Se il file continua, il modello riceve il valore di `offset` in byte per la lettura successiva. Ogni elenco contiene fino a 100 elementi. La cronologia salvata rimane completa. Ogni chiamata può generare fino a 4096 token. I test usano un server HTTP simulato e database temporanei.

## Migliorare la harness con /improve

Avvia `go run ./cmd/harness -workspace .` nella radice di questa harness su CachyOS. Servono Bubblewrap (`bwrap`), GNU diff e le dipendenze Go già presenti nella cache. Le modifiche approvate vengono pubblicate atomicamente per singolo file. Su errore il programma tenta il ripristino. Un’interruzione improvvisa può lasciare applicata parte di una proposta con più file. La modalità di proposta funziona anche con la scrittura diretta disattivata.

```text
/improve Aggiungi un test per /rename senza titolo in internal/app/app_test.go
```

Senza argomento il modello cerca un piccolo problema di affidabilità. Lavora sul progetto scelto con `-workspace`, in una copia temporanea separata dalla chat. Copia i file regolari .go e .md anche nelle sottocartelle, inclusi quelli non tracciati da Git, fino a 1 MiB ciascuno. Include in sola lettura go.mod e go.sum della radice e il file incorporato internal/config/config.json, se presente. Usa percorsi relativi come `internal/app/commands.go`. Ogni componente deve iniziare con una lettera ASCII o cifra e contenere solo lettere ASCII, cifre, punti, trattini o underscore. La copia esclude file e directory nascosti e le directory vendor, node_modules, secrets, credentials, private e keys. Non segue le directory simboliche. Verifica che le altre directory non contengano informazioni riservate. I progetti che richiedono risorse esterne, altri moduli locali o file incorporati non inclusi nella copia potrebbero non superare i controlli.

Il modello può cercare testo con search_code, leggere, sostituire testo univoco con edit_file e creare file con write_file. Il codice Go viene formattato dopo ogni modifica. git_diff confronta la copia con lo stato iniziale senza usare l'indice Git. rollback scarta la proposta corrente. Il limite di tempo è di 10 minuti anche con `-max-steps 0`. Se si raggiunge il limite di iterazioni, la proposta parziale passa alla revisione solo dopo il superamento dei test. Ctrl+C interrompe il lavoro.

run_tests esegue `go test -mod=readonly -count=1 -timeout=45s ./...` e poi `go vet -mod=readonly ./...` dentro Bubblewrap, con rete isolata, /usr, cache dei moduli e copia del progetto in sola lettura. I test possono leggere i moduli locali e consumare risorse del computer. Usa solo progetti fidati. Se i test falliscono il modello può correggere la proposta. Senza verifica riuscita non viene offerta l'integrazione.

Esamina il diff completo, inclusi eventuali cambiamenti ai test. Digita esattamente `applica` per scrivere i file. Qualunque altra risposta scarta la copia. Se i file considerati sono cambiati nel frattempo l'integrazione si ferma. Non vengono creati commit. /undo riguarda solo la chat. Riavvia il programma per eseguire il codice aggiornato.

Per verificare anche la sandbox esegui `make sandbox`.

## Struttura del codice

| Percorso | Responsabilità |
| --- | --- |
| `cmd/harness` | Avvio della CLI e lettura dei flag |
| `internal/config` | Parametri, lettura JSON, flag e validazione |
| `internal/app` | Risorse, ciclo della chat e comandi |
| `internal/agent` | Turni, chiamate agli strumenti e rilevamento delle ripetizioni |
| `internal/llm` | Protocollo, budget delle richieste, client HTTP e streaming |
| `internal/session` | Cronologia, statistiche e persistenza SQLite |
| `internal/workspace` | Lettura, elenco delle directory e scrittura diretta opzionale |
| `internal/improve` | Copia temporanea, modifiche, diff, verifica e applicazione |
| `internal/ui` | Rendering Markdown, anteprima e formattazione per il terminale |

## Sviluppo con Make

Dalla radice usa `make run` oppure `make run ARGS="-workspace . -stream=false"`. Il comando `make build` genera `bin/harness`.

- `make test` esegue i test ordinari.
- `make race` verifica le race condition.
- `make vet` esegue l’analisi statica.
- `make fmt` formatta i sorgenti.
- `make check` esegue vet, test, race, build e controlla la formattazione senza riscrivere i file.
- `make sandbox` verifica separatamente il progetto copiato in Bubblewrap.
