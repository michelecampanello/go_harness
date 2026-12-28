# Go Harness con SQLite

## Avvio su CachyOS

Usa Go 1.25.8 o successivo e GCC con CGO attivo. Il driver go-sqlite3 include SQLite. Al primo avvio Go scarica i moduli. Avvia Docker Model Runner con il modello disponibile sul tuo PC.

```fish
go test ./...
go run . -workspace .
```

Per usare un altro progetto sostituisci il punto dopo -workspace con il percorso della cartella. Il modello predefinito è ai/qwen3.5:9B-UD-Q4_K_XL. Puoi cambiarlo con -model. Il client contatta il backend llama.cpp su 127.0.0.1:12434. Il terminale mostra in tempo reale le ultime otto righe della risposta e poi il Markdown completo formattato da Glamour, come in `/history`. Con `-stream=false` salti l’anteprima. L’output reindirizzato rimane in testo semplice. Imposta NO_COLOR=1 per il testo semplice.

## Contesto e interruzioni

La chat e /improve usano 32768 token per il modello Qwen predefinito e 4096 per gli altri modelli. Su una nuova installazione configura anche Docker Model Runner prima di avviare la chat.

```fish
docker model configure --context-size 32768 ai/qwen3.5:9B-UD-Q4_K_XL
docker model configure show ai/qwen3.5:9B-UD-Q4_K_XL
```

Il budget del client è visibile all’avvio. Puoi cambiarlo con `-context-tokens 8192` se hai configurato il runner per quella capacità. Il flag regola solo il client. A ogni richiesta il client stima il costo del prompt e degli strumenti usando circa tre byte JSON per token più un margine. Mantiene i turni recenti che entrano nella finestra, riservando da 512 a 4096 token per la risposta (massimo 2048 sotto i 16384 token). Se uno scambio precedente non entra per via degli strumenti, prova a includere solo la domanda e la risposta finale. Se il turno corrente supera il budget, il client omette dalla richiesta i gruppi di chiamate e risultati più vecchi. Conserva la domanda e il gruppo più recente. Se necessario, abbrevia i risultati più lunghi indicando quanti byte sono stati omessi. La cronologia salvata conserva i risultati originali. Se anche la domanda e le chiamate con i risultati ridotti superano il budget, la richiesta si ferma. La stima può differire dal conteggio del modello. Usa `-context-tokens 0` per disattivarla.

Per ridurre ulteriormente il testo inviato a ogni richiesta, avvia ad esempio `go run . -workspace . -context-turns 4`. Il modello riceve il messaggio di sistema, gli ultimi quattro turni completi e il turno in corso. Ogni turno include le chiamate agli strumenti e i risultati. Il limite conta gli scambi, non i token. Con il valore predefinito 0 si applica solo il budget in token. SQLite e /history conservano comunque tutti gli scambi completati.

Durante una richiesta al modello, Ctrl+C annulla il turno e ti riporta al prompt senza salvarlo. Al prompt Ctrl+C chiude il programma.

## Iterazioni

Chat e /improve hanno un limite predefinito di 32 iterazioni. Per aumentarlo usa `go run . -max-steps 64`. Con `go run . -max-steps 0` disattivi il limite numerico. Rimane il controllo delle ripetizioni. Usa Ctrl+C per interromperlo.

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
- /think cambia il thinking, inizialmente disattivato. /model e /stats mostrano i dati della sessione. /help elenca i comandi.
- /exit chiude il programma. Per inviare un percorso assoluto come testo scrivi ad esempio // /home/nome.

## Dati locali

Il database si trova in $XDG_DATA_HOME/go-harness/sessions.db oppure ~/.local/share/go-harness/sessions.db. Contiene testo in chiaro, inclusi frammenti di file letti dai tool. Non condividerlo. La cancellazione è logica e non garantisce la sovrascrittura dei dati. Ogni turno completato aggiorna il record in una singola operazione. Se una seconda istanza modifica lo stesso record, ricaricalo con /resume prima di continuare.

Gli strumenti list_directory e read_file operano in sola lettura tramite os.OpenRoot. Scegli un progetto fidato senza segreti. Ogni lettura restituisce fino a 4096 byte di testo. Se il file continua, il modello riceve il valore di `offset` in byte per la lettura successiva. Ogni elenco contiene fino a 100 elementi. La cronologia non viene compressa. Ogni chiamata può generare fino a 4096 token. I test usano un server HTTP simulato e database temporanei.

## Migliorare la harness con /improve

Avvia `go run . -workspace .` nella radice di questa harness su CachyOS. Servono Bubblewrap (`bwrap`), GNU diff e le dipendenze Go già presenti nella cache. La chat ordinaria rimane in sola lettura.

```text
/improve Aggiungi un test per /rename senza titolo in storage_test.go
```

Senza argomento il modello cerca un piccolo problema di affidabilità. Lavora sul progetto scelto con `-workspace`, in una copia temporanea separata dalla chat. La modalità è pensata per questa struttura Go a una sola directory. Include go.mod e go.sum in sola lettura e file regolari .go e .md nella radice, anche se non tracciati da Git, fino a 1 MiB ciascuno. I nomi devono iniziare con una lettera ASCII o cifra e contenere solo lettere ASCII, cifre, punti, trattini o underscore. Sottocartelle, risorse esterne e file nascosti restano esclusi.

Il modello può cercare testo con search_code, leggere, sostituire testo univoco con edit_file e creare file con write_file. Il codice Go viene formattato dopo ogni modifica. git_diff confronta la copia con lo stato iniziale senza usare l'indice Git. rollback scarta la proposta corrente. Il limite di tempo è di 10 minuti anche con `-max-steps 0`. Se si raggiunge il limite di iterazioni, la proposta parziale passa alla revisione solo dopo il superamento dei test. Ctrl+C interrompe il lavoro.

run_tests esegue `go test -mod=readonly -count=1 -timeout=45s ./...` dentro Bubblewrap, con rete isolata, /usr, cache dei moduli e copia del progetto in sola lettura. I test possono leggere i moduli locali e consumare risorse del computer. Usa solo progetti fidati. Se i test falliscono il modello può correggere la proposta. Senza verifica riuscita non viene offerta l'integrazione.

Esamina il diff completo, inclusi eventuali cambiamenti ai test. Digita esattamente `applica` per scrivere i file. Qualunque altra risposta scarta la copia. Se i file considerati sono cambiati nel frattempo l'integrazione si ferma. Non vengono creati commit. /undo riguarda solo la chat. Riavvia il programma per eseguire il codice aggiornato.

Per verificare anche la sandbox esegui `env HARNESS_TEST_SANDBOX=1 go test -run TestSandboxHarness -v`.
