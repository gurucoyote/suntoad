# Werkzeuge zur Laufzeit: ein generischer Server (help/run)

Martin, 07.12., nachdem das Fortsetzen einer alten Sitzung an der Werkzeugliste
scheiterte: "was dann auch heißt, dass wir die suntoad mcp tools ähnlich denen
von roderik aufsetzen müssen... einen generischen tool server, der auf list,
run, help etc reagiert, aber erst mal keine feste tools liste hat. nur so
können wir die eigentlich verfügbaren tools zur laufzeit verändern"

Martin, 08.12., zur ersten Fassung: "wir wollen die hermes configuration evtl
nicht modifizieren. das gilt ja auch genauso für lait und remote claude."
Damit fällt der Eintrag in hermes' config.yaml weg. Die Bindung bleibt der Weg,
den st heute schon geht - ein Eintrag in der Werkzeugliste beim `session/new`,
nur mit besserem Transport und zwei Werkzeugen statt sechs.

Dieses Dokument baut auf `docs/design/mcp-browser.md` auf (Werkzeuge,
Freigabe, Warteschlange in der Anzeige) und ersetzt dessen Werkzeugliste und
Transport.

## Warum überhaupt

Zwei Befunde vom 07.12., beide belegt:

1. hermes nimmt eine Werkzeugliste vom Editor (ACP) nur für Sitzungen an, die
   selbst über ACP begonnen haben. Bei einer per CLI angelegten Sitzung lehnt
   es sie ab (`gateway/session_local_editor.py`: "an editor policy is only
   accepted from an ACP launch, not cli"), und auf der Leitung steht nur
   "Internal error". st setzt solche Sitzungen seit `cd0fb02` ohne die Liste
   fort - sie laufen, aber ohne die Browser-Werkzeuge.
2. st meldet heute sechs feste Werkzeuge an (`cmd/st/mcp.go`: buffer_list,
   page_read, page_links, open, click, back), jedes Mal neu bei
   `session/new`. Was st kann, ändert sich aber mit jedem Befehl, den wir
   bauen.

Gelöst wird hier der zweite Punkt: die Oberfläche soll zur Laufzeit wachsen
können. Der erste bleibt eine Regel von hermes und wird nicht umgangen.

## Die Bindung bleibt, wie sie ist

Kein Eintrag in einer fremden Konfiguration. st gibt den Server weiterhin beim
`session/new` mit - und beim `session/resume` einer Sitzung, die selbst aus st
kommt. Das nimmt hermes an; am 08.12. an einer ACP-Sitzung belegt, auch mit
einem stdio-Eintrag.

Zwei Änderungen am Eintrag selbst:

    mcpServers: [{
      "name": "suntoad",
      "command": "/pfad/zu/st",
      "args": ["--mcp-bridge"],
      "env": []
    }]

- **stdio statt HTTP.** Bisher startet st einen HTTP-Server auf einem
  Zufallsport mit Zufallstoken. Mit `command` startet hermes die Brücke selbst
  und spricht über stdin/stdout. Kein Port, kein Token, nichts, was in einer
  Datei mitgelesen werden kann. hermes kann das (`McpServerStdio` im
  ACP-Adapter).
- **Der alte Einwand fällt.** mcp-browser.md sagte, ein Unterprozess müsste
  erst einen Kanal zurück in die Anzeige bauen, das sei mehr Arbeit als der
  HTTP-Server. Der Kanal ist ein Unix-Socket, und den brauchen wir ohnehin,
  damit die Brücke das richtige Fenster findet.

Für lait und remote claude gilt derselbe Eintrag, sofern der jeweilige
ACP-Server stdio-Server in `mcpServers` annimmt. Das ist je Harness einmal zu
prüfen, keine Codeänderung in st.

## Bauform

Ein stdio-Server, zwei Werkzeuge, die Oberfläche dahinter frei.

`st --mcp-bridge` kennt keine Browserzustände. Er findet die laufenden
st-Instanzen und reicht Aufrufe weiter.

### Die Registrierung

Jede laufende st-Instanz legt beim Start einen Unix-Socket an und trägt sich
ein:

- Socket: `~/.suntoad/<pid>.sock`, Rechte 0600, Verzeichnis 0700.
- Register: `~/.suntoad/windows.json`, geschrieben über eine temporäre Datei
  und `rename`, damit ein Leser nie eine halbe Datei sieht. Ein Eintrag nennt
  pid, Socketpfad, Fenstername (etwa `st-2`), Startzeit und die geteilten
  Puffer.
- Beim Beenden räumt st seinen Eintrag ab. Die Brücke prüft trotzdem: kein
  Socket, kein Prozess, oder ein Eintrag älter als der Socket - dann gilt er
  als veraltet und wird ignoriert, nicht gelöscht (zwei Schreiber, ein Leser).

Die Brücke liest das Register bei jedem Werkzeugaufruf neu, nicht beim Start:
hermes hält den stdio-Server unter Umständen lange am Leben, und ein Fenster,
das inzwischen geschlossen wurde, darf nicht als "keine Antwort" erscheinen.

### Die zwei Werkzeuge

`help` - was geht gerade:

- ohne Argument: die Fenster und je Fenster die Befehle, die dort jetzt gelten
  (Name, ein Satz, Argumente mit Typ und Pflichtfeld, ein Beispiel).
- mit `window`: nur die Befehle dieses Fensters.

Die Quelle ist eine Registry in st, nicht die Befehlszeile: die Registry darf
Einträge haben, die keine Zeile haben (page_read mit Puffername), und sie darf
wachsen, ohne dass ein Client neu verbindet.

`run` - eines davon ausführen:

- `command` (Pflicht) und `args` (optional), wie bei roderiks `agent_run`.
- `window` (optional): ohne Angabe das einzige laufende Fenster; bei mehreren
  antwortet `run` mit der Fensterliste statt zu raten.
- Ein Sonderbefehl `line` führt eine gewöhnliche Befehlszeile aus (`:open
  example.com`, `:linklist`) - damit ist alles erreichbar, was Martin auch
  tippt, ohne dass jede Befehlszeile ein eigenes Werkzeug wird.
- Antwort immer Text: was das Werkzeug getan hat, die neue Adresse, die
  Zeilenzahl. Nie Bilder.

Unbekannter Befehl: die drei nächsten Vorschläge, wie roderiks `agent_run`
("unknown command %q; did you mean %q?"). Ein Modell, das sich vertippt, soll
nicht raten müssen.

### Was der Server nicht kann

- Kein Netz: nur Unix-Sockets im eigenen Home.
- Keine Datei- oder Terminalfähigkeit; das bleibt bei sts `Initialize` (fs
  false, terminal false).
- Kein Zugriff auf einen Puffer, der nicht geteilt ist (`:share`, wie in
  mcp-browser.md entschieden). Ohne Freigabe antwortet jedes Werkzeug
  "nicht geteilt".
- Kein Absenden von Formularen, kein Passwortwert. Das bleibt bei Martin.

Zusätzlich zur Freigabe eine Sperrliste in `help`/`run`, weil die Brücke sonst
mehr könnte als der Agent braucht: `:q`, `:!` (Shell), `:saveHtml`,
`:saveMarkdown` und `:live` werden abgelehnt, mit dem Grund in der Antwort.
Diese Liste steht an einer Stelle im Code, nicht verteilt.

## Was das löst und was nicht

Gelöst:

- Die verfügbaren Befehle dürfen sich zur Laufzeit ändern: `help` liest die
  Registry bei jedem Aufruf, `run` führt aus, was gerade da ist. Kein neues
  `tools/list`, keine neue Verbindung, keine sechs Werkzeuge, die bei jedem
  `session/new` mitwandern.
- Kein Port und kein Token mehr; eine Werkzeugliste, die man lesen kann,
  verrät nichts.

Nicht gelöst, und mit Absicht nicht umgangen:

- Sitzungen, die nicht aus st stammen (CLI, andere Werkzeuge), und deren
  Fortsetzen, bekommen die Werkzeuge nicht. Das ist hermes' Regel; sie zu
  umgehen hieße, seine Konfiguration zu ändern, und das will Martin nicht.
  Solche Sitzungen laufen weiter ohne die Browser-Werkzeuge (`cd0fb02`).
- Eine Sitzung, die schon läuft, sieht geänderte Werkzeuge erst, wenn `help`
  das nächste Mal gefragt wird - das ist genau der Punkt, und mehr braucht es
  nicht.
- Zwei Fenster, ein Agent: `run` muss das Fenster nennen. Ein Agent, der das
  nicht tut, bekommt die Liste und muss sich entscheiden - das ist besser als
  ein stiller Zugriff auf das falsche Fenster.

## Weg eines Aufrufs

1. Das Modell ruft `run({"command": "page_read", "args": {"buffer": "st-2"}})`.
2. hermes schickt das an den stdio-Server `st --mcp-bridge`.
3. Die Brücke liest `~/.suntoad/windows.json`, wählt das Fenster, verbindet den
   Socket und schickt die Anfrage mit einem Zeitlimit (10 s).
4. In st nimmt die Anzeige-Schleife die Anfrage zwischen zwei Tasten an
   (derselbe Ort wie die ACP-Meldungen), prüft die Freigabe, führt aus und
   antwortet.
5. Die Brücke gibt den Text zurück; hermes zeigt ihn als Werkzeugblock
   ("suntoad run +"), `:focus` blendet ihn aus.

Damit bleibt die Anzeige die einzige Stelle, die den Browser bedient - keine
zwei Schreiber auf denselben Puffern.

## Was zuerst bewiesen wird

1. Register und Socket ohne Modell: zwei st-Instanzen in einem Teststart,
   `windows.json` nennt beide, `help` liefert beide, `run` ohne `window`
   antwortet mit der Liste statt zu raten.
2. stdio von Hand: `initialize`, `tools/list` (genau zwei Werkzeuge), `run`
   gegen eine Testseite; ein Passwortfeld taucht nicht auf.
3. Unbekannter Befehl und gesperrter Befehl: Vorschläge beziehungsweise
   Ablehnung mit Grund, und der Puffer bleibt, wie er ist.
4. Ein Lauf mit hermes: neue Sitzung aus st, `help` in der Werkzeugliste
   sichtbar, `run page_read` liefert die geteilte Seite - ohne jede Änderung an
   hermes' Konfiguration.
5. Dasselbe mit lait und remote claude, sofern sie stdio-Einträge annehmen.
6. Erst dann der Lauf mit Martin: geteilte Seite, Agent liest.

## Etappen

1. Register und Socket in st, ohne MCP: `st` schreibt `windows.json`, nimmt
   Anfragen am Socket an, eine Testanfrage liest die Pufferliste.
2. Brücke `st --mcp-bridge`: stdio, `initialize`, `tools/list` mit `help` und
   `run`, Weiterleitung an den Socket. Beweis: von Hand gegen eine laufende
   Instanz.
3. Registry: die sechs heutigen Werkzeuge werden Befehle, `help` gibt sie aus,
   `run` führt sie aus, `line` nimmt die Befehlszeile. Beweis: alle sechs über
   `run`, dazu ein gesperrter Befehl.
4. Der stdio-Eintrag statt des HTTP-Eintrags beim `session/new` und
   `session/resume`. Beweis: neue Sitzung aus st, Werkzeug benutzt, ohne
   Konfigurationsänderung.
5. Aufräumen: der alte HTTP-Server in `internal/mcp` fällt weg, wenn stdio
   steht (er wird dann nur noch von `Entry()` und den Tests gebraucht).

## Entschieden und offen

Entschieden:

- Generischer Server mit help/run statt fester Werkzeugliste (Martin, 07.12.).
- Vorbild ist roderiks `agent_help`/`agent_run` (Martin, 07.12.).
- Keine Änderung an der Konfiguration von hermes, lait oder claude; die Liste
  reist weiter mit dem `session/new` (Martin, 08.12.).

Offen:

- Ob `run` auch das Fenster wechseln darf (`window` als Ziel) oder ob das ein
  eigener Befehl wird.
- Wo die Sperrliste lebt: in st oder in der Brücke. In st, weil dort die
  Befehle ausgeführt werden - aber die Brücke kann früher ablehnen.
- Ob der HTTP-Weg als Rückfallebene bleibt, falls ein Harness keine
  stdio-Einträge annimmt.
