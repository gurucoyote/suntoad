# ACP live: lait und hermes als Agent im Browser

Stand 2026-12-03, 19:20. Diese Notiz sagt, wie der ACP-Client in
`internal/acp` heute gegen die zwei Server laeuft, die es gibt, was jeder
Server kann und was der naechste echte Client-Schritt ist.

## Wie man es startet

    st --ai live:lait            # lait acp, lokal
    st --ai live:lait@linux      # lait acp ueber ssh auf einem anderen Rechner
    st --ai live:hermes          # hermes acp, lokal, wie bisher
    st --ai live:hermes@linux    # hermes acp ueber ssh

`acpCommand` in `cmd/st/live.go` bildet den Namen auf das Programm ab: alles
andere als `hermes` und `claude` wird als Kommandoname genommen und mit `acp`
ergaenzt, also `lait` zu `lait acp`. Ein neuer Harness braucht deshalb keine
Zeile Code, nur ein Programm, das ACP spricht.

Wenn `lait` nicht im PATH liegt:

    SUNTOAD_ACP_CMD='/root/lait/lait acp' st --ai live:lait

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
- Ein Zug, drei Aufrufe: `st --ai live:lait` startet, `session/new` legt eine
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
  Werkzeugbloecken, Statuszeile.
- `session/load` (Claude) und `session/resume` (hermes) ueber `:fortsetzen`: der
  Agent haengt sich an eine gespeicherte Sitzung, und der naechste Zug geht
  dorthin. Belegt an einer fernen Claude-Sitzung (310 auf 313 Bloecke).
- `session/list` ist im Client gebaut (`SessionList`), wird aber bewusst nicht
  benutzt: die Antwort traegt keinen Text, deshalb liest der Waehler die Dateien
  beziehungsweise die Datenbank des Harness (suntoad-ai-waehler).
- Freigaben: Dialog mit Ziel, Art und den Optionen des Agenten, eigene Scopes
  ("einmal", "diese Sitzung", "immer") in `<profil>/permissions.json`; Esc ist
  Nein, Timeout und Agentenende sind Nein.
- `session/cancel` auf **Strg-C** waehrend eines Zuges (`liveCancel`): "Abbruch
  angefragt", und der Agent meldet `stopReason: cancelled`. Esc bricht NICHT ab:
  in einem Programm aus vims Familie beendet Esc das Einfuegen, und ein Leser
  drueckt es ohne die Absicht, den Agenten zu stoppen (Martin, 03.12.).
- Beim Beenden von st gehen die Agenten mit: `shutdownAgents` fragt einen
  laufenden Zug ab (session/cancel), wartet kurz, schliesst dann die Verbindung
  und beendet den Prozess. Gemessen: nach Q Q ist kein Agentenprozess uebrig.
- Eine gespeicherte Sitzung zu oeffnen heisst sie fortzusetzen: Enter haengt
  den Agenten gleich an (hermes und lait aus ihrer Datenbank, kostenlos).
  Wer nur lesen will, blaettert, ohne zu schreiben; das Gespraech laeuft dann
  ohne Zug. Nur bei Sitzungen aus Dateien (Claude) bleibt das Anhaengen ein
  eigener Schritt, weil `session/load` dort den Verlauf einspielt.
- `:` ist ueberall in st die Befehlszeile, auch in einem Gespraech. Eine
  Nachricht geht per Kommentar (`i`/`o`, der uebliche Weg) oder per
  `:msg <text>` hinaus; `:msg` nimmt den Text mit Zeilenumbruechen, ein
  Mehrzeiler verliert sie also nicht. Ohne angehaengten Agenten sagt `:msg`,
  dass `:live <harness>` einen startet und `:continue` anhaengt. Die alte
  Regel (":" ist die Nachricht, Befehle brauchen ein "!" davor) ist am
  07.12. auf Martins Entscheidung gefallen: das Ausrufezeichen war
  verwirrend, und mit den Inline-Kommentaren braucht es den Nachrichtenweg
  ueber ":" nicht mehr.
- Abschicken im Eingabefeld: Strg+D und Strg+Enter. In WSL und im Windows
  Terminal kommt Strg+Enter als Zeilenvorschub (Ctrl+J) an, nicht als
  Escape-Sequenz - Enter sendet CR, Strg+Enter LF (so macht es lait, und dort
  laeuft es bei Martin). Deshalb liest das Eingabefeld Strg+J als Abschicken.
  Zusaetzlich erkennt st die Escape-Formen anderer Terminals (ESC[13;5u,
  ESC[27;5;13~): beim Start wird modifyOtherKeys Level 1 auf /dev/tty
  angefragt, ein einzelnes "[" wird 40 ms gehalten. Belegt im tmux mit 0x0d,
  0x0a und beiden Escape-Formen.
- Inline-Kommentare (suntoad-15k): `i` oeffnet den Block unter dem Cursor in
  der Eingabezeile (Cursor nach dem ersten Zeichen), `o` eine neue Zeile
  darunter. Enter macht eine weitere Zeile, Strg+D, Strg+Enter und Esc
  speichern; danach schliesst die Zeile wieder. Mit angehaengtem Agenten geht
  der Kommentar sofort hinaus - ein einziges Strg+Enter, kein zweites
  (Martins Befund, 07.12.: die erste Bestaetigung merkte nur, die zweite
  sendete). Strg+C verwirft mit "comment discarded". Geht das Senden nicht
  (Agent arbeitet noch, Verbindung baut auf), bleibt der Kommentar gemerkt,
  die Statuszeile sagt "comment kept", und Strg+Enter oder Strg+J senden ihn
  spaeter - in WSL kommt Strg+Enter als Strg+J an, deshalb beide Tasten.
  Belegt in cmd/st/comment_test.go und keys_test.go und im tmux mit einem
  Fake-Agenten: ein Strg+D nach dem Tippen schickte den Kommentar in einem
  Zug hinaus.
- Mehrere Gespraeche gleichzeitig, eines je Puffer (`:live <harness>`); ein
  Hintergrund-Agent schreibt in seinen eigenen Puffer.
- Je Harness ein Ziel: lokal oder ueber ssh (`harness@[user@]host`), BatchMode,
  Login-Shell, `SUNTOAD_ACP_CMD` uebersteuert alles.

- Bilder: ein `image`-Block wird eine Zeile "Bild: <Pfad>, <Groesse>". Bytes
  landen unter `<profil>/images/<hash>.<ext>` (gleiche Bytes, eine Datei); eine
  `file://`-URI wird nur genannt und ihre Groesse gemessen, nicht kopiert.
  Eine folgende Prosa beginnt einen eigenen Block, haengt also nicht am Bild.
  Belegt mit einem Fake-Agenten (Text, Bild mit Bytes, Bild als Datei, Text).

Nicht gebaut: Modellwahl, Plaene (`sessionUpdate plan` wird verworfen), und
keine Bildbeschreibung von selbst - der Pfad steht da, das Deuten bleibt beim
Leser.

## Wenn die Werkzeuge nicht mitkommen

hermes nimmt eine Werkzeugliste vom Editor nur fuer Sitzungen an, die selbst
ueber ACP begannen (im Log: "an editor policy is only accepted from an ACP
launch, not cli"). Wird eine aeltere Sitzung uebernommen, wiederholt st das
Fortsetzen ohne die Liste und sagt in drei Zeilen, was los ist:

    session continued without the tools st brings: this session did not start in st
    an editor hands its tools only to a session it opened itself, so they cannot be attached here
    start a new conversation (:live hermes) to have them; this one keeps its history

Die Form ist Absicht (Martin, 08.12.): was passiert ist, warum, und der Ausweg.
"Die Werkzeuge, die st mitbringt" statt der Namen der Browsertools, weil
dieselbe Liste spaeter mehr traegt (docs/design/mcp-laufzeit.md). Belegt:
TestRefusedToolsNotesNameCauseAndWayOut.

## Der naechste echte Client-Schritt

Reihenfolge nach Nutzen fuer einen blinden Leser:

1. Bilder bleiben ohne Beschreibung, bis jemand sie verlangt. Eine
   Bildbeschreibung kostet Tokens und wird deshalb NIE von selbst erzeugt
   (Martin, 03.12.). Der Pfad steht da, das Deuten bleibt beim Leser; ein
   ausdruecklicher Befehl (`:bild`) waere erlaubt, ein automatischer Hinweis
   nicht.
2. Der Abbruch beim Verlassen ist gebaut: Strg-C stoppt, Pufferwechsel laesst
   absichtlich weiterlaufen, und beim Beenden wird abgebrochen und geschlossen.
   Offen bleibt die Feinheit, wie lange auf einen Agenten gewartet wird, der
   cancel ignoriert (heute 400 ms, danach wird der Prozess beendet).
3. Den Waehler aus `session/list` speisen, sobald ein Harness Text mitliefert;
   bis dahin bleibt es bei den Dateien (Grund oben).

## Fallstricke

- `lait acp` hat keine `--help`: es spricht sofort Protokoll. Wer wissen will,
  ob es da ist, prueft `command -v lait`, nicht `lait acp --help`.
- `lait acp` verlangt ein bildfaehiges Modell fuer Bildbloecke. Das
  Repo-Standardmodell `deepseek/deepseek-v4-flash` nimmt keine Bilder;
  `~deepseek/deepseek-flash-latest` schon.
- Ein Modell-Client fuer Werkzeuge entsteht in lait aus derselben Konfiguration
  wie die REPL. Fehlt der Schluessel, scheitern Werkzeuge, die ein Modell
  brauchen, erst beim Aufruf.
- Bei `--ai live:lait@host` laeuft `bash -lc 'exec lait acp'`, damit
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
