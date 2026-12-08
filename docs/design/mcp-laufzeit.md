# Werkzeuge zur Laufzeit: ein generischer Server (help/run)

Martin, 07.12., nachdem das Fortsetzen einer alten Sitzung an der Werkzeugliste
scheiterte: "was dann auch heißt, dass wir die suntoad mcp tools ähnlich denen
von roderik aufsetzen müssen... einen generischen tool server, der auf list,
run, help etc reagiert, aber erst mal keine feste tools liste hat. nur so
können wir die eigentlich verfügbaren tools zur laufzeit verändern"

Dieses Dokument ist der Entwurf dazu. Es baut auf `docs/design/mcp-browser.md`
auf (dort: Werkzeuge, Freigabe, Warteschlange in der Anzeige) und ersetzt
dessen Anbindung: nicht mehr der Editor gibt die Werkzeugliste mit, sondern ein
Eintrag in hermes' eigener Konfiguration.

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

Der Punkt, der beides zugleich löst, ist nicht die Form der Werkzeuge, sondern
der Ort der Bindung: hermes liest `mcp_servers` aus seiner config.yaml
(`tools/mcp/config.py`), Einträge entweder mit `command` (stdio) oder mit `url`
(HTTP). Diese Server gelten für jede Sitzung, unabhängig davon, wer sie
gestartet hat. `hermes mcp` verwaltet sie.

## Bauform

Ein Eintrag in der Konfiguration, zwei Werkzeuge, die Oberfläche dahinter frei.

    mcp_servers:
      suntoad:
        command: st
        args: ["--mcp-bridge"]

`st --mcp-bridge` ist ein stdio-MCP-Server, den hermes selbst startet. Er ist
nur eine Brücke: er kennt keine Browserzustände, sondern findet die laufenden
st-Instanzen und reicht die Aufrufe weiter.

Warum stdio und nicht HTTP mit fester Adresse: bei stdio gibt es keinen Port
und keinen Token in der Konfiguration, den jemand mitlesen könnte. hermes
startet den Prozess, spricht mit ihm über stdin/stdout und beendet ihn wieder.
Was bleibt, ist die Frage, welches Fenster gemeint ist - und die beantwortet
eine Datei, kein Netz.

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

- Alte Sitzungen bekommen die Werkzeuge, weil sie aus der Konfiguration kommen
  und nicht vom Editor. Fortsetzen in einem neuen hermes-Prozess heißt: die
  Werkzeuge sind da.
- Die verfügbaren Befehle dürfen sich zur Laufzeit ändern: `help` liest die
  Registry bei jedem Aufruf, `run` führt aus, was gerade da ist. Kein neues
  `tools/list`, keine neue Verbindung.

Nicht gelöst:

- Eine Sitzung, die schon läuft, während wir den Server einrichten, sieht ihn
  erst beim nächsten Start. Das ist die Grenze jeder Konfiguration.
- Der Eintrag in config.yaml ist statisch (ein Befehl, kein Port). Das ist
  gewollt: das Dynamische liegt hinter `help`/`run`, nicht in der Adresse.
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
4. Ein Lauf mit hermes: Eintrag in config.yaml, neue Sitzung, `help` in der
   Werkzeugliste sichtbar, `run page_read` liefert die geteilte Seite.
5. Erst dann der Lauf mit Martin: alte Sitzung vom 5.12. fortsetzen und dort
   `page_read` benutzen - das ist der Beweis, um den es ging.

## Etappen

1. Register und Socket in st, ohne MCP: `st` schreibt `windows.json`, nimmt
   Anfragen am Socket an, eine Testanfrage liest die Pufferliste.
2. Brücke `st --mcp-bridge`: stdio, `initialize`, `tools/list` mit `help` und
   `run`, Weiterleitung an den Socket. Beweis: von Hand gegen eine laufende
   Instanz.
3. Registry: die sechs heutigen Werkzeuge werden Befehle, `help` gibt sie aus,
   `run` führt sie aus, `line` nimmt die Befehlszeile. Beweis: alle sechs über
   `run`, dazu ein gesperrter Befehl.
4. Eintrag in hermes' config.yaml (`hermes mcp` oder von Hand) und der Lauf in
   einer alten Sitzung. Beweis: Martin setzt das Gespräch vom 5.12. fort und
   liest die Seite über das Werkzeug.
5. Aufräumen: der alte HTTP-Weg (Editor-Policy) bleibt für den Normalfall
   bestehen oder fällt - diese Entscheidung erst nach Schritt 4.

## Entschieden und offen

Entschieden (Martin, 07.12.):

- Generischer Server mit help/run statt fester Werkzeugliste.
- Vorbild ist roderiks `agent_help`/`agent_run`.

Offen:

- Ob der alte HTTP-Server mit Editor-Policy danach noch gebraucht wird, oder ob
  ein Weg genügt (wahrscheinlich genügt einer, aber erst nach dem Beweis).
- Ob `run` auch das Fenster wechseln darf (`window` als Ziel) oder ob das ein
  eigener Befehl wird.
- Wo die Sperrliste lebt: in st oder in der Brücke. In st, weil dort die
  Befehle ausgeführt werden - aber die Brücke kann früher ablehnen.
