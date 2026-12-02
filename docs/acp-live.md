# ACP live: lait und hermes als Agent im Browser

Stand 2026-12-02, 19:20. Diese Notiz sagt, wie der ACP-Client in
`internal/acp` heute gegen die zwei Server laeuft, die es gibt, was jeder
Server kann und was der naechste echte Client-Schritt ist.

## Wie man es startet

    st -ai live:lait            # lait acp, lokal
    st -ai live:lait@linux      # lait acp ueber ssh auf einem anderen Rechner
    st -ai live:hermes          # hermes acp, lokal, wie bisher
    st -ai live:hermes@linux    # hermes acp ueber ssh

`acpCommand` in `cmd/st/live.go` bildet den Namen auf das Programm ab: alles
andere als `hermes` und `claude` wird als Kommandoname genommen und mit `acp`
ergaenzt, also `lait` zu `lait acp`. Ein neuer Harness braucht deshalb keine
Zeile Code, nur ein Programm, das ACP spricht.

Wenn `lait` nicht im PATH liegt:

    SUNTOAD_ACP_CMD='/root/lait/lait acp' st -ai live:lait

`SUNTOAD_ACP_CMD` gewinnt immer, auch gegen ssh-Ziele. Gut fuer Spuren.

## Was beide Server gemeinsam haben

- JSON-RPC 2.0 ueber stdio, eine Nachricht je Zeile, keine Content-Length.
- `initialize` mit `protocolVersion: 1`, danach `session/new` mit `cwd` und
  `mcpServers`, dann `session/prompt`. Der Prompt-Aufruf kehrt erst zurueck,
  wenn der Zug fertig ist; alles waehrenddessen kommt als
  `session/update`-Benachrichtigung.
- Updates: `agent_message_chunk`, `agent_thought_chunk`, `tool_call`,
  `tool_call_update`. Beide Server liefern Text in `content.text`.
- stdout traegt ausschliesslich Protokoll. Diagnosen gehen nach stderr. Wer
  beim Start etwas anderes auf stdout schreibt, bricht ACP.

## Was lait zusaetzlich kann

- `session/list`: die vorhandenen Sitzungen mit Kennung. Damit kann ein Client
  "fortsetzen" von "neu" unterscheiden, statt zu raten.
- `session/load`: laedt eine Sitzung und spielt ihre Historie als
  `user_message_chunk` und `agent_message_chunk` ab. Voraussetzung ist die
  Kennung aus `session/list` oder aus dem eigenen `session/new`.
- Sitzungsnamen: `session/new` nimmt optional `_meta.sessionName`. Ohne Namen
  heisst die Sitzung `acp-<zufall>`. Der Name ist zugleich der Ordnername unter
  dem lait-Datenverzeichnis, also stabil ueber Prozessneustarts.
- Bilder hinein: `session/prompt` nimmt neben `text` auch `image`-Bloecke
  (`data` plus `mimeType`, oder `uri`). lait legt Base64 unter
  `<data>/images/<sha256>.<ext>` ab, gleicher Inhalt ergibt dieselbe Datei.
  Ist das Modell blind fuer Bilder, antwortet lait mit einem klaren Fehler
  ("this model does not accept images"), nicht mit einem leeren Zug.
- Bilder heraus: meldet ein Werkzeug ein gespeichertes Bild ("saved: /pfad.png"),
  schickt lait zusaetzlich einen `image`-Block im `agent_message_chunk`, als
  Base64 bis 4 MB, darueber nur die `file`-URI.
- Kein `request_permission`: lait fuehrt seine Werkzeuge selbst aus und prueft
  Schreiben ueber seine Wurzelpolitik. Ein Client kann also ohne
  Permission-Handling gegen lait arbeiten; suntoad beantwortet Anfragen
  trotzdem, das schadet nicht.

## Was hermes zusaetzlich kann

- `session/request_permission` mit Optionsliste; suntoad beantwortet heute
  allow_once (siehe `cmd/st/perm.go`).
- Sitzungsverwaltung auf Serverseite: UUID-Kennungen, `session/load`,
  `list_sessions` mit Seiten, Kompression und `/reset` verschieben den Verlauf,
  nicht die Kennung.
- Werkzeuge mit eigenen Titeln und Status, `usage_update`.

## Gemessene Fakten zu lait, 02.12.2026

- Handshake: `initialize` meldet `loadSession: true`,
  `promptCapabilities.text/image/embeddedContext`,
  `sessionCapabilities.list`.
- Ein Zug, drei Aufrufe: `st -ai live:lait` startet, `session/new` legt eine
  gespeicherte Sitzung an, `session/prompt` liefert Chunks und dann
  `stopReason: end_turn`.
- Fortsetzen nach Neustart: dieselbe Kennung, `session/load` spielt die
  Historie ab, und der neue Zug enthaelt nur die neue Nachricht. Das ist auf
  lait-Seite geprueft; der Browser nutzt es noch nicht.
- Sitzungsdatei: JSONL unter dem lait-Datenverzeichnis, Bilder als Pfad plus
  Hash, nie als Base64.
- Kosten: ein Bild verstehen kostet rund 0,0002 USD, ein Bild erzeugen mit
  google/gemini-2.5-flash-image rund 0,039 USD.

## Was suntoad heute kann, gegen beide Server

- `initialize`, `session/new`, `session/prompt`, Streaming von Text, Denken,
  Werkzeugbloecken, Statuszeile, Freigabeantwort.
- Nicht: `session/load`, `session/list`, Anzeige von Bildbloecken,
  Abbruch (`session/cancel`).

## Der naechste echte Client-Schritt

Reihenfolge nach Nutzen fuer einen blinden Leser:

1. `session/list` und `session/load` gegen lait: der Waehler kann dann eine
   alte Sitzung wirklich oeffnen statt zu sagen, dass der Leser fehlt. lait
   liefert beides schon; es fehlt nur die Client-Seite in `internal/acp`.
2. Bildblaetter: `image`-Block im Update erkennen. Fuer den Screenreader ist
   der Text die Hauptsache; das Bild braucht eine Zeile "Bild: <Pfad>, <KB>"
   und, wenn lait eine Beschreibung mitgeschickt hat, deren Text. Der Pfad
   laesst sich notfalls mit `lait tool describe_image` beschreiben.
3. `session/cancel` beim Verlassen einer Live-Sitzung, damit kein Zug
   weiterlaeuft, den niemand mehr liest.
4. Freigaben: gegen lait gibt es keine, gegen hermes bleiben sie wie jetzt.

## Fallstricke

- `lait acp` hat keine `--help`: es spricht sofort Protokoll. Wer wissen will,
  ob es da ist, prueft `command -v lait`, nicht `lait acp --help`.
- `lait acp` verlangt ein bildfaehiges Modell fuer Bildbloecke. Das
  Repo-Standardmodell `deepseek/deepseek-v4-flash` nimmt keine Bilder;
  `~deepseek/deepseek-flash-latest` schon.
- Ein Modell-Client fuer Werkzeuge entsteht in lait aus derselben Konfiguration
  wie die REPL. Fehlt der Schluessel, scheitern Werkzeuge, die ein Modell
  brauchen, erst beim Aufruf.
- Bei `-ai live:lait@host` laeuft `bash -lc 'exec lait acp'`, damit
  `~/.local/bin` im PATH ist. Ohne Login-Shell findet ssh das Programm nicht.
- Zwei Sitzungen, eine Wahrheit: `sessionId` ist bei lait der Sitzungsname. Wer
  ihn selbst vergibt (`_meta.sessionName`), kann eine Sitzung ueber Neustarts
  hinweg wiederfinden, ohne `session/list` zu brauchen.

## Verweise

- lait: `/root/lait/docs/design/acp.md` (Protokoll, Bilder, Sitzungsmodell).
- lait, Bildpfad: `/root/lait/docs/design/bildpfad.md`.
- suntoad, Client: `internal/acp/acp.go`, `cmd/st/live.go`.
- suntoad, Freigaben: `cmd/st/perm.go`.
- Probe gegen hermes, 02.12.: `/root/.hermes/cache/scratch/acp_probe.py`.
