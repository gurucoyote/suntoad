# Der Renderer als austauschbarer Teil

Stand: Entwurf, 2026-11-19. Nichts davon ist gebaut. Martins Anstoß: suntoad soll
intern so etwas wie CDP werden, damit ein Obscura- oder Chrome-Renderer
einspringen kann, wo die eigene Engine nicht weiterkommt. Nachgesehen bei
`/root/roderik`, weil dort seit Monaten ein CDP-Browser-Automat läuft.

## Warum überhaupt

Die eigene Engine trägt, was sie trägt, und wir haben die Grenzen gemessen: Google
liefert ohne Skript-Treffer keine Ergebnisse, React-Seiten bleiben leer, und ein
Formular ohne `<form>` braucht einen eigenen Weg (PressField). Ein zweiter Renderer
ist keine Kapitulation, sondern eine Rückfallebene - und er ist nur dann billig,
wenn die Naht zwischen "Seite holen und darstellen" und "Browser bedienen" schon
existiert.

Heute ist sie nicht gezogen. `internal/browser` macht in einem Rutsch: holen
(fetch), parsen, Skript laufen lassen, Layout, Paint-Strom zu Zeilen, DOM zu
Feldern, Absenden per fetch, Tippen per `Eval` in eine lebende Sitzung. Wer eine
andere Engine will, müsste diese Dateien umschreiben.

## Die Form der Naht

Vorbild ist CDP, aber nicht CDP selbst: eine kleine Schnittstelle in unserer
Sprache. Sie spricht von Zeilen, Überschriften, Listen, Links und Feldern - nicht
von JSON-Domänen. Was ein Renderer dahinter tut, ist seine Sache.

    type Renderer interface {
        Open(ctx context.Context, url string) (View, error)
        Close() error
    }

    type View interface {
        URL() string
        Title() string
        Lines() []Line              // Text mit Rolle, Stufe, Linkzielen, Ref
        Fields() []Field            // Art, Name, Wert, Zeile, Ref
        Relayout(ctx context.Context, cols int) error
        Follow(ctx context.Context, href string) (*View, error)  // Link folgen
        Submit(ctx context.Context, f Field) (*View, error)      // Formular
        Press(ctx context.Context, f Field, value string) (*View, error) // Feld ohne Formular
        Keys(ctx context.Context, ...)                            // Tasten in die Seite
        Close()
    }

Das ist fast wörtlich, was `browser.Page` heute schon kann. Der erste Schritt
ist deshalb kein Umbau, sondern ein Ausschneiden: `Page` wird die Engine-Fassung
dieser Schnittstelle, und `cmd/st` kennt nur noch die Schnittstelle.

Neu gegenüber heute ist `Ref`: eine undurchsichtige Kennung je Zeile und je
bedienbarem Element. Die Engine-Fassung bildet sie aus dem DOM-Knoten, die
CDP-Fassung aus `backendNodeId`. Ohne Ref kann keine Taste auf etwas zeigen -
heute übernimmt das noch der Zeilenindex, und der ist nach jedem Skriptlauf weg.

## Was Roderik schon hat (nachgesehen 2026-11-19)

Roderik ist 67k Zeilen Go mit LLM-Provider, MCP-Server, Daemon und Makro-Engine
(goja). Das braucht suntoad nicht. Interessant sind vier kleine Teile:

- Transport: `github.com/headlesslab/wand` v0.1.0-rc.4 plus `lib/proto`
  (bare CDP-Aufrufe, `proto.*.Call(page)`). Liegt schon im Modul-Cache, 5,0 MB
  mit den Nachbarmodulen. go-rod ist bei Roderik vollständig darauf umgestellt.
- Navigations-Wrapper `internal/browserdriver/navigate.go`, 63 Zeilen, mit
  gemessenem Verhalten: eine Navigation ist bei Rückkehr committet, eine
  Weiterleitungskette noch nicht, ein Download committet nie (Meldung nach
  18 ms), und wand sagt bei Zeitüberschreitung nur "context deadline exceeded" -
  der Wrapper hängt Ziel und Wartezeit an.
- Snapshot `internal/agent/snapshot/snapshot.go`, 705 Zeilen: baut aus dem
  AX-Tree Text UND Refs (`BackendNodeID`, `Role`, `Name`, `Selector`), mit Modi
  für "nur Bedienbares", kompakt, Tiefe, Selektor. Das ist die Antwort auf die
  Zeilenfrage aus dem AX-Tree - nicht als Theorie, sondern als laufender Code
  mit eigenen Tests.
- AX-zu-Markdown-Umsetzer `internal/markdown/ax.go`, 137 Zeilen: Rollen und
  Namen, Attributabfrage über `DOM.resolveNode`, Sonderfälle für Überschriften,
  Listen, Links, Tabellen.

Dazu drei Erkenntnisse, die Arbeit sparen:

- Ref-Gültigkeit ist ein eigenes Problem. Roderik zählt Generationen hoch und
  erklärt Refs bei sechs DOM-Mutationsereignissen für ungültig
  (DocumentUpdated, ChildNodeInserted, ChildNodeRemoved, CharacterDataModified,
  AttributeModified, AttributeRemoved). suntoad braucht dasselbe, sonst zeigt
  eine Taste nach einem Skriptlauf ins Leere.
- Roderik hat kein proaktives Settle (steht als offene Lücke in seiner
  Architektur): es wartet auf das Last-Ereignis und schläft sonst. Für einen
  Browser, der nach dem Laden liest, ist das der schwache Punkt - suntoad muss
  vor dem Textaufnehmen auf DOM-Ruhe warten (MutationObserver, kurze Frist).
- Trusted Events: `Input.insertText` und `Input.dispatchKeyEvent` sind
  `isTrusted = true`, `dispatchEvent` aus JS ist es nicht. Unser
  PressField-Weg ist die unzuverlässige Variante; über CDP wird getippt und
  gedrückt, nicht simuliert.

## Drei Wege, den CDP-Renderer anzuschließen

A. Eigener Client auf `wand` + `proto`, gebaut nach Roderiks Muster.
   Kosten: eine Abhängigkeit (5 MB, schon im Cache), etwa 400 Zeilen Adapter
   und 200 Zeilen AX-zu-Zeilen. Kein fremder Prozess, kein Protokoll.
   Risiko: wir wiederholen Arbeit, die bei Roderik schon getestet ist.

B. Roderik als Dienst: `roderik_linux agent-daemon` starten und über sein
   Protokoll oder MCP `open`, `snapshot`, `click`, `fill`, `press` aufrufen.
   Kosten: ein Prozess mit Socket, ein Protokoll, Versionen; Roderiks
   Ref-Generationen und Settle-Verhalten werden unsere Semantik. Nutzen: kein
   eigener CDP-Code, Snapshot ist fertig.
   Risiko: suntoad hängt an einem 67k-Zeilen-Projekt mit eigener Roadmap - genau
   die Kopplung, die AGENTS.md beim Engine verbietet.

C. Roderik-Code herausziehen in ein gemeinsames Modul, wie `/root/3rd/engine`.
   Sauberste Trennung, aber `internal/` ist von außen nicht importierbar: das
   heißt neues Repo, Umzug, und zwei Projekte, die es pflegen müssen.

Empfehlung: A, mit Blicken auf Roderik statt Copy-Paste. Begründung: die
Abhängigkeit ist eine Bibliothek, kein Projekt; der Umfang ist klein genug, um
ihn zu verstehen; und "wiederverwenden" bedeutet heute faktisch B oder C, weil
`internal/` nichts hergibt. Der Vergleich bleibt offen, bis der erste Prüfstein
steht: dieselbe Seite durch beide Wege, Text und Zeilenzahl gegenübergestellt.

## Was ein CDP-Renderer dafür liefern muss

An Obscura gemessen (Skill obscura-alpine-build): `obscura serve --port 9333`
spricht CDP, `Target.createTarget`, `Target.attachToTarget`, `Page.navigate`,
`Page.captureScreenshot`, `Page.printToPDF`. Für suntoad zählen die Bilddomänen
nicht, sondern diese vier Gruppen:

- `Page.navigate` und `Page.frameNavigated` - holen.
- `Accessibility.enable` und `getFullAXTree` - Rollen und Namen: heading mit
  `level`, list und listitem, link, textbox, checkbox, button. Das ist der
  Sprungindex, den `nav` schon baut, nur aus anderer Quelle.
- `DOM.getDocument`, `DOM.resolveNode`, `DOM.querySelector` - stabile Kennungen
  (`backendNodeId`) für alles, was ein Feld oder ein Link ist.
- `Input.insertText`, `Input.dispatchKeyEvent`, `Input.dispatchMouseEvent` -
  tippen, drücken, klicken, ohne Vertrauensverlust.

Die Zeilen sind die offene Frage. Chrome hat keine Textzeilen-API: `innerText`
verliert die Struktur, der AX-Tree hat Rollen und Namen, aber keine
Zeilenumbrüche. Roderik baut aus dem AX-Tree trotzdem lesbaren Text, mit
Stufen, Listen und Refs - der Weg ist also erprobt, nur eben strukturtreu statt
layoutsgetreu: kein Umbruch nach Spaltenbreite, keine Spalten, keine
Tabellenform. Für blindes Lesen ist das der kleinere Verlust, und es ist eine
Messung wert, bevor es jemand entscheidet.

## Was die Schnittstelle NICHT verspricht

- Keine DOM-Knoten nach außen, nur Refs.
- Keine Bildpunkte. Ein Textbrowser, der auf Bilder wartet, ist keiner.
- Kein gleiches Verhalten. Zwei Renderer werden nie dieselben Zeilen liefern; das
  steht in der Dokumentation, nicht in einer Testzusage.
- Kein stiller Wechsel. Fällt der eigene Renderer aus, sagt die Statuszeile das
  und fragt nicht heimlich einen zweiten.

## Schritte, in dieser Reihenfolge

1. Schnittstelle und Engine-Fassung: `browser.Page` hinter `Renderer`/`View`
   schieben, `cmd/st` dagegen programmieren, `Ref` einführen (in der
   Engine-Fassung aus dem DOM-Knoten). Beweis: Verhaltensneutralität -
   dieselbe Ausgabe von `st --plain` auf testdata/probe.html, form.html,
   DuckDuckGo lite, Wikipedia und todomvc.com/examples/vue/dist/.
2. CDP-Client als eigenes Paket (`renderer/cdp`) auf `wand`/`proto`: Attach an
   `obscura serve` (Port 9333) oder an Chrome mit `--remote-debugging-port`,
   Navigations-Wrapper nach Roderiks gemessenem Verhalten, `Page.navigate`,
   `Accessibility.getFullAXTree`, `DOM.resolveNode` für Refs, `Input.*`.
   Erster Prüfstein: `example.com` und Wikipedia durch den Obscura-Renderer,
   Zeilenzahl und Text gegen die Engine-Fassung.
3. Zeilenbau aus dem AX-Tree nach dem Muster von Roderiks Snapshot (Rollen,
   Namen, Stufen, Listen, Links, Tabellen), dann messen: welche Seiten verlieren
   wie viel Text gegenüber der Engine, und wo gewinnt der CDP-Weg (React,
   Google, Apps). Ergebnis ist eine Tabelle mit Gewinn und Verlust.
4. Settle und Ref-Gültigkeit: vor dem Textaufnehmen auf DOM-Ruhe warten
   (MutationObserver mit kurzer Frist), Refs bei DOM-Mutation für ungültig
   erklären und in der Statuszeile zeigen, wenn eine Taste nach einem Skriptlauf
   nicht mehr greift. Ohne das ist der CDP-Renderer bei jeder modernen Seite ein
   Glücksspiel.
5. Auswahl des Renderers: Schalter `--renderer=engine|cdp`, kein Automatismus am
   Anfang. Später, wenn gemessen: eine Regel "Seite liefert unter N Zeichen Text,
   obwohl sie Inhalt hat" - und auch dann sichtbar in der Statuszeile.
6. Felder und Formulare über CDP: Klick auf die Mitte per
   `Input.dispatchMouseEvent`, Text per `Input.insertText`, Enter per
   `Input.dispatchKeyEvent`. Prüfstein ist dieselbe TodoMVC-Seite, die den
   Engine-Weg schon belegt hat.

## Kosten, die jetzt schon absehbar sind

- Zwei Renderer heißt zwei Fehlerquellen. Jede Messung muss sagen, welcher Weg
  gemeint ist.
- Ein CDP-Renderer braucht einen laufenden Prozess (obscura serve oder Chrome mit
  `--remote-debugging-port`). Das ist ein Dienst mehr im Betrieb, mit Port, mit
  Lebenszyklus, mit Abstürzen.
- Der Text aus dem AX-Tree ist ärmer als der aus dem Paint-Strom: keine Zeilen-
  umbrüche, keine Spaltenbreite. Ob das für Martin besser oder schlechter liest,
  ist die eine Frage, die nur er beantworten kann - mit zwei Ausgaben derselben
  Seite in der Hand.
- Roderik ist Vorbild, nicht Abhängigkeit. Wird dort etwas verbessert (Settle,
  Snapshot-Modi), kommt es bei uns nicht an - und umgekehrt.

## Plan 2026-11-27: Obscura als Kopf, Roderik als Vorlage

Martins Vorgabe (27.11.): Roderiks Code und Ansätze wiederverwenden, Obscura als
headless Standard einbinden, und möglichst früh einen laufenden Beweis haben.
Dieser Abschnitt ersetzt die Reihenfolge oben, nicht das Ziel.

### Was am 2026-11-27 gemessen ist

Auf diesem Host, obscura 0.1.0-dev+3bae609 aus `/usr/local/bin`:

- `obscura serve --port 9333 --host 127.0.0.1` spricht CDP 1.3 und meldet sich
  als Chrome/158 mit eigenem `webSocketDebuggerUrl`.
- example.com: `Target.createTarget` + `attachToTarget` + `Page.navigate` bis
  `Page.loadEventFired` 0,26 s, `Accessibility.getFullAXTree` 0,01 s, 38
  Knoten, 29 mit Namen.
- **Korrektur, am selben Tag gemessen:** Zeilenboxen (`InlineTextBox`) liefert
  **Chrome**, nicht Obscura. Der Dienst auf 127.0.0.1:9333, an dem die ersten
  Zahlen entstanden, ist echtes Chrome (Chrome/158, `File-Path-Style: windows`,
  `chrome.exe` läuft). Ein frisch gestartetes Obscura (145, Linux) liefert auf
  derselben Seite **0** InlineTextBox-Knoten, auch nach `Page.getLayoutMetrics`,
  nach einem Screenshot und über 15 Sekunden - und es meldet ein `<h1>` als
  Rolle `generic`, also ohne Überschrift und ohne Stufe.
- Damit gilt: mit Chrome gibt es echte Zeilenboxen (Feuilleton: bei 480 px 720
  Boxen mit längster Zeile 74 Zeichen, bei 1280 px 689 Boxen mit 206 Zeichen),
  mit Obscura nicht. Ein Zeilenbau, der darauf baut, wäre bei Obscura blind.
- **Entscheidung für P0:** Text und Struktur kommen aus dem DOM (eine
  `Runtime.evaluate`-Reise, die Überschriften mit Stufe, Listen, Blöcke und
  Links liefert), umbrochen wird bei uns auf die Spaltenbreite. Das ist in jedem
  Browser gleich und unabhängig davon, wie vollständig der AX-Baum ist. Der
  AX-Baum bleibt Rückfall für Seiten, deren DOM nichts hergibt.
- Die InlineTextBox-Ebene bleibt eine spätere Verfeinerung (P3): nur für den
  Chrome-Weg, und dann als Genauigkeitsgewinn, nicht als Grundlage.

### Was aus Roderik kommt - und wie

Kopie mit Herkunft im Commit, kein Import: `internal/` ist von außen nicht
importierbar, und ein zweiter Dienst (Roderiks Daemon) wäre genau die Kopplung,
die AGENTS.md verbietet.

| Teil | Aufwand | Was wir übernehmen |
| --- | --- | --- |
| `internal/browserdriver/navigate.go` (63 Z.) | kopieren, Importe anpassen | die vier gemessenen Fälle: Navigation committet, Weiterleitungskette nicht, Download committet nie, Zeitüberschreitung trägt Ziel und Wartezeit |
| `internal/agent/snapshot/snapshot.go` (705 Z.) | als Vorlage lesen, Teilkopie | Rollen- und Namensabbildung, Stufen bei Überschriften, Listen, Links, Tabellen; die Refs (`backendNodeId`, Rolle, Name) |
| `internal/markdown/ax.go` (137 Z.) | kopieren, kürzen | Attributabfrage über `DOM.resolveNode`, Sonderfälle der Rollen |
| Ref-Generationen und ihre sechs Mutationsereignisse | übernehmen | Gültigkeit einer Ref als eigenes Feld, nicht als Zeilenindex |
| Settle | **nicht** vorhanden | bauen wir selbst (MutationObserver, kurze Frist) - steht bei Roderik als offene Lücke |
| Trusted Input (`Input.insertText`, `Input.dispatchKeyEvent`) | übernehmen | Tippen und Drücken über CDP, nicht per `dispatchEvent` |

Nicht kopiert: Daemon, MCP-Server, LLM-Teil, goja-Makros, die Alias-Schicht auf
`wand`. Den Transport schreiben wir selbst, etwa 250 Zeilen auf einer
Websocket-Bibliothek: wir brauchen zwölf CDP-Methoden, keine rod-kompatible API.

### Obscura als headless Standard

- Obscura ist der Standardweg für den CDP-Renderer, Chrome die Ausnahme
  (`--cdp-url` für ein laufendes Chrome mit `--remote-debugging-port`).
- `st` startet `obscura serve` selbst, wenn es die Binary findet und ein
  CDP-Weg verlangt wird: freier Port, `--host 127.0.0.1`, Prozess an st
  gebunden, beim Beenden von st beendet. Ein schon laufender Dienst wird
  benutzt, nicht verdoppelt.
- Fehlt Obscura, sagt die Statuszeile das einmal und bleibt beim Engine-Weg. Kein
  stiller Wechsel, kein Nachladen im Hintergrund.
- Die Binary wird gesucht wie pandoc: `OBSCURA_PATH`, `~/.lait/bin/obscura`,
  `/usr/local/bin/obscura`, dann PATH.

### Stufen, Proof zuerst

**P0 - Proof (gebaut am 2026-11-27, Paket `internal/render/cdp`)**
Transport (HTTP `/json/version` → WebSocket, eigener Framer), `Target.createTarget`
und `attachToTarget`, `Page.enable`, `Emulation.setDeviceMetricsOverride`,
`Page.navigate` mit Warten auf `Page.loadEventFired`, Text und Struktur aus dem
DOM, Umbrechen auf die Spaltenbreite, Rückfall auf den AX-Baum. Sichtbar als
`st --renderer=cdp --plain URL`; ohne `--cdp-url` startet st Obscura selbst und
beendet es wieder.

Gemessene Belege (80 Spalten, obscura 0.1.0-dev):

| Seite | CDP-Weg | Engine-Weg |
| --- | --- | --- |
| example.com | 7 Blöcke, 0,3 s | - |
| de.wikipedia Feuilleton | 349 Zeilen, 15 Überschriften, 42 Linkzeilen, 174 Listenzeilen, 2,8 s | 301 Zeilen |
| todomvc.com/examples/react | 27 Zeilen, 0,6 s, App-Text da | App-Text fehlt |

Der Bildschirmweg (`--renderer=cdp` ohne `--plain`) kommt mit der Schnittstelle
(P2): dort wird aus den Zeilen ein `View`.

**P1 - Obscura als Dienst** (gebaut am 2026-11-27, `suntoad-6ao.1`):
`cdp.Service` kapselt den Prozess - eigener freier Port, eigene Prozessgruppe,
`Pdeathsig = SIGKILL` (stirbt st, stirbt obscura mit; mit `kill -9` gemessen),
Stop schickt SIGTERM an die Gruppe und nach zwei Sekunden SIGKILL, mehrfach
aufrufbar. Ein vom Aufrufer benannter Endpunkt (`--cdp-url`, `SUNTOAD_CDP_URL`)
wird nur geprüft, nicht beendet, und nach drei Sekunden Schweigen mit klarer
Meldung abgelehnt. `SIGTERM` beendet st so sauber wie Strg-C (Exit 130, ohne
Fehlermeldung).

**Speichern im CDP-Bildschirm** (`:savePdf`, `:saveHtml`): Quelle ist das
lebende DOM (`document.documentElement.outerHTML`), nicht die Antwort des
Servers. Damit wird aus einer Seite, die erst durch Skripte entsteht, ebenfalls
ein Dokument: gemessen an `todomvc.com/examples/react`, wo der gespeicherte
Quelltext das fertig gebaute Formular enthält und die Serverantwort es nicht
tut. `:savePdf` schickt den Auszug durch `internal/pdfdoc`, denselben Bau, den
`html2pdf` benutzt: gemessen an Wikipedia/Feuilleton - 675 KB, 7 Seiten,
`pdfinfo` sagt "Tagged: yes", Titel "Feuilleton – Wikipedia", der Text ist mit
`pdftotext` lesbar, Dauer 0,9 s. Ein eigener Bauschritt war nicht nötig, der Bau
lag schon als Paket vor; nur das Herausholen des DOM und das Dateibenennen
(`:savePdf` ohne Namen nimmt den Titel, ohne was ein Dateiname nicht kann) sind
neu.

**`saveDocx` und der Verlauf im CDP-Bildschirm**, noch am selben Tag: das Word-
Dokument entsteht aus demselben DOM-Auszug über `internal/docx` (Bilder werden
geholt, Schriften nur eingebettet, wenn die Seite eine Google-Schrift nennt -
eine Systemschrift wie Menlo lässt sich nicht holen, und das steht kurz da).
Gemessen an Wikipedia/Feuilleton: 324 KB, 15 Dateien im ZIP, zwei Bilder,
Text in `word/document.xml`. Der Verlauf (`v`) sammelt jede gelesene Seite des
Bildschirms über alle Puffer, Enter öffnet die Zeile unter dem Cursor im
aktuellen Puffer - belegt mit example.com und Feuilleton in einem Lauf.

**Nachtrag 2026-11-27: Pdeathsig reicht nicht, es gibt ein Verzeichnis der Kinder.**
Gemessen nach harten Abbrüchen (`tmux kill-session`, `kill -9`): vier
obscura-Prozesse blieben liegen. Der Grund ist eine Eigenheit von Go:
`Pdeathsig` hängt an dem Thread, der das Kind gestartet hat, und die Laufzeit
verschiebt Goroutinen zwischen Threads - der Kernel sieht dann keinen sterbenden
Elternteil. Deshalb schreibt `Launch` jetzt eine Notiz
`~/.cache/suntoad-cdp/<pid>.pid`, `Stop` löscht sie, und jeder Start ruft
`Sweep()`: Notizen ohne Prozess werden entfernt, Notizen mit einem verwaisten
Prozess (`ppid == 1`) werden beendet, Notizen mit lebendem Elternteil bleiben
unangetastet. Gemessen: nach drei normalen Läufen bleiben null Notizen und kein
laufender obscura-Prozess; nach `kill -9` bleibt eine Notiz liegen und der
nächste Start räumt sie weg.

Zombies sind damit nicht wegzubekommen: tötet der Kernel das Kind, während der
Elternteil schon tot ist, kann niemand mehr `wait()` rufen. Ein Zombie hält
weder Port noch Speicher, nur einen Eintrag in der Prozesstabelle.

Zwei Zugeständnisse, bewusst: obscura läuft mit `--allow-private-network` und
`--allow-file-access`. Ohne sie verweigert es `http://127.0.0.1` und `file://`,
was für einen Browser auf dem eigenen Rechner falsch wäre; der Port bleibt auf
Loopback, und die Schalter weiten nur aus, was diese eine Instanz darf.



**P2 - Schnittstelle** (`suntoad-6ao.5`, erster Schnitt gebaut am
2026-11-27): `st --renderer=cdp URL` zeigt jetzt einen Lesebildschirm - Zeilen mit
Struktur ("Überschrift 2: ...", "* Punkt"), Scrollen, Suchen, g/G, Neulesen bei
Fenstergroesse. Dafuer gibt es in `cmd/st` die kleine Schnittstelle `pageSource`
(Lines, Title, URL, Relayout, Browser), die `cdpSession` erfuellt; der
Engine-Weg bleibt unangetastet, `browser.Page` ist noch nicht dahinter.

Was der Lesebildschirm bewusst nicht kann: Link folgen, Formulare, Verlauf,
Puffer, `:Befehle`. Das ist der Rest von `.5`.

Neutralitaets-Baseline nach diesem Schritt (gemessen, `st --plain`, Zeilen):
probe.html 23, form.html 23, Wikipedia Feuilleton 301, DuckDuckGo lite 102,
todomvc/react 44 - dieselben Werte wie vor dem Schritt.

**P3 - Zeilenbau** (`suntoad-6ao.7`, Stand 2026-11-27): Stufen, Listen und
Links sind gebaut - jede Zeile trägt ihre Links mit Spanne
(`LinkSpan{Start,End,Href}`), damit "Enter auf diesem Link" möglich ist, ohne das
Ziel aus dem Text zu raten. Der Umbruch verschiebt die Spannen mit, und eine
Spanne wird gekürzt, wenn ein Link über die Zeilengrenze fällt. Gemessen an
de.wikipedia.org/wiki/Feuilleton: 42 Linkzeilen, die Spanne deckt genau den
Linktext ("Jetzt spenden", Spalte 0-13, Ziel donate.wikimedia.org), und im
Lesebildschirm wandert die Statuszeile beim Weiterschalten von einem Link zum
nächsten (`hier klicken` → `dort klicken`, gemessen an einer lokalen Seite mit
zwei Links in einem Absatz).

Noch offen in diesem Ticket: Felder (Formularelemente) je Zeile, Tabellenzellen
als Struktur, `Ref` als Schlüssel auf einen Knoten, und die Messung "welche
Seiten verlieren wie viel Text gegenüber dem Engine-Weg".

**P4 - Settle und Ref-Gültigkeit** (`suntoad-6ao.9`, gebaut am 2026-11-27):
Vor dem Lesen wartet der Seitenbau auf Ruhe im DOM: `readyState` vollständig,
dann 300 ms ohne Mutation, mit einer Untergrenze von 900 ms und einer Obergrenze
von 2500 ms. Die Untergrenze ist nötig und war es wert: eine Seite, die ihren
Text erst nach 800 ms per `setTimeout` einsetzt, hat beim Ende des reinen
Ruhefensters noch gar nichts geändert - ohne Untergrenze las suntoad "leer" statt
"nach acht Zehnteln da" (gemessen an einer lokalen Seite, vorher/nachher
gesehen). Kosten: Wikipedia Feuilleton 3,9 s statt 2,8 s, todomvc 1,75 s statt
0,6 s - der Engine-Weg liegt bei 2,0 s für dieselbe Wikipedia-Seite.

Refs: jeder Block bekommt beim Lesen `data-st-ref="n"`, `Line.Ref` trägt die
Nummer, und `Page.RefGen` zählt die Lesevorgänge. Der Lesebildschirm merkt sich
die Generation beim Füllen und lehnt eine Taste auf einem Ref aus einem älteren
Stand ab ("die Seite hat sich geändert - neu lesen"), statt irgendwohin zu
klicken. `Page.Click(ref)` klickt das Element über diesen Ref - das ist der Weg
für Knöpfe und Skript-Links ohne Adresse; die Statuszeile zeigt sie als
`[Druecken] | 3/3 | Enter:drücken`, und nach dem Klick wird die Seite neu gelesen
(gemessen: Knopf ändert den Text von "noch nicht gedrueckt" auf "gedrueckt").

**P5 - Formulare über CDP** (gebaut am 2026-11-27, `suntoad-6ao.6`): Formulare
sind eigene Zeilen, nicht Prosa - `Eingabe: Wikipedia durchsuchen`,
`[x] Kästchen: Angemeldet bleiben`, `Auswahlliste: Sprache: de`,
`Passwort: Passwort: ******` (ein Passwort zeigt nie seinen Wert). Eingetippt
wird über `Input.insertText` nach Fokus und `select()`, also als Eingabe und
nicht als Zuweisung an `.value`; wo ein Browser das nicht kann, gibt es einen
Rückfall über den Property-Setter samt `input`/`change`-Ereignissen.
Abgeschickt wird mit `S` über `form.requestSubmit()` - derselbe Schlüssel wie im
Engine-Weg, damit die Tasten zwischen den beiden Wegen nicht auseinanderlaufen.
Knöpfe und Skript-Links ohne Adresse gehen über den Ref (P4).

Prüfstein und Beleg (27.11., echter Lauf in tmux): de.wikipedia.org/wiki/Feuilleton,
Suchfeld als Zeile 356 `[Wikipedia durchsuchen] | Enter:ändern S:absenden`,
`xyz` eingetippt, danach steht der Wert im Feld, `S` schickt ab und die
Ergebnisseite "XYZ – Wikipedia" (127 Zeilen) lädt mit Verlauf.

Nachgezogen am selben Tag (die drei Reste):

- Felder stehen jetzt an ihrer Stelle im Dokument, nicht hinter dem Text: der
  DOM-Auszug nimmt ein Formularelement auf, wo er es antrifft
  (gemessen an `testdata/form.html`: Überschrift, Eingabe, Knopf, Eingabe,
  Passwort, Kästchen, Auswahlliste, Notiz, Knopf, Absatz - in dieser Folge).
- Eine Auswahlliste ist wählbar: Enter öffnet die Zeile mit den Optionen im
  Klartext ("Sprache (Deutsch, Englisch):"), die Eingabe wählt die Option über
  ihren Text. Zwei Eigenheiten von Obscura dabei gefunden und umgangen: es
  meldet keine `selectedOptions` und sein `selectedIndex` bewegt sich nicht
  (nach dem Setzen von 1 stand `value` auf "en", der Index aber weiter auf 0).
  Deshalb wird die gewählte Option über ihren Wert gefunden und beim Setzen
  beides geschrieben. Gemessen: Deutsch -> Englisch (2 von 2).
- Ein Formularelement ohne `<form>` bekommt echte Tastendrücke
  (`Input.dispatchKeyEvent`: keyDown, char, keyUp) statt eines synthetischen
  Klicks, weil solche Seiten auf Tasten hören und nichts anderes.

**P6 - Schalter und Regel** (`suntoad-6ao.8`, gebaut am 2026-11-27, am selben
Tag von Martin korrigiert): Der eigene Browser ist immer die Vorgabe. Der
kopflose Browser wird auf Anfrage genommen, nie von selbst:

- `--cdp` (gleichbedeutend `--renderer=cdp`) für einen Lauf
- `:cdp` im laufenden Browser schaltet um: die Seite geht an den kopflosen
  Browser, `:cdp` im Lesebildschirm gibt sie an den eigenen Browser zurück.
  `:cdp on` und `:cdp off` sagen ausdrücklich, was gemeint ist; ein Wort, das
  schon gilt, wird nur gemeldet.
- Beim Umschalten wird die Seite unter derselben Adresse neu gelesen. Die
  Leseposition geht dabei verloren - zwei Bildschirme, zwei Zustände; das ist
  ehrlicher als eine Position, die auf der anderen Seite nichts bedeutet.

Ein erster Entwurf hatte CDP als Vorgabe für Webadressen mit `--plain`. Martin
hat das am 2026-11-27 zurückgenommen: "cdp soll nicht auto default sein, das ist
immer der eigene browser." Der Grund liegt auf der Hand - der eigene Browser ist
das Produkt, der kopflose Browser ein zweiter Leser, der noch nicht alles kann
(keine Puffer, kein Verlauf über mehrere Seiten, kein Speichern als PDF).

`st --plain URL` liest damit wieder mit dem eigenen Browser, wie vor dem
26.11.-Umbau. `--cdp --plain URL` gibt den Text des kopflosen Browsers.

### Kosten und Fallen, die jetzt schon feststehen

- Zwei Renderer, zwei Fehlerquellen; jede Messung nennt den Weg.
- Obscura ist ein zweiter Prozess mit Port und Lebenszyklus; er muss auch bei
  Absturz oder Strg-C verschwinden.
- Der AX-Baum ist größer als der Text: `InlineTextBox` und `StaticText`
  beschreiben dasselbe, Dopplung muss aktiv weg.
- Obscura ist 0.1.0-dev, ein Fremdprojekt wie die Engine; der CDP-Weg darf
  nicht mehr können müssen als CDP selbst, damit Chrome einspringen kann.
- PDF aus Obscura ist rasterbasiert (JPEG-Seiten). Für getaggte PDFs bleibt
  die eigene Engine der einzige Weg.

## Wie tief der Eingriff wirklich geht (gemessen 2026-11-27)

Frage Martins: "wie tief ist der Eingriff, den Renderer völlig zu lösen?" Die
Zahlen aus dem Baum, nicht aus dem Gefühl:

    package             Zeilen mit Engine-Bezug   Zeilen im Paket
    internal/browser         1980                    5244
    textlayer                1194                    1194
    internal/pdfdoc           864                    3368
    internal/epub             620                     944
    internal/docx             525                    1849
    fetch                     357                     728
    cmd/_probe                101                     101
    zusammen                 5641 von 46127 Go-Zeilen (12 Prozent)

Die Bezüge sind erstaunlich schmal: 268 Stellen, 25 verschiedene Bezeichner aus
sechs Paketen. Davon ist der Löwenanteil der Baum (`dom.Node` 133 mal,
`dom.Element` 30, `dom.Parse` 17) - das ist der normale DOM, den jeder Renderer
liefert. Der Male-Strom ist der zweite Block (`paint.GlyphRun`, `paint.Path`,
`paint.Rect`, `paint.Mark`, `paint.StructuredCanvas`, zusammen etwa 40 Stellen),
und genau daran hängen `textlayer` und `internal/pdfdoc`: sie schneiden den
Strom mit, weil die Engine keinen öffentlichen Weg in ihr Layout gibt.

Drei Tiefen, drei Preise:

1. Bildschirm (Lesen, Verweise, Formulare). Heute schon gelöst: die Naht heißt
   `pageSource` und hat zwei Fassungen. Ein dritter Renderer kostet hier Fast
   nichts, weil er nur `Lines`, `Title`, `URL`, `Relayout`, `Click`, `SetText`,
   `HTML`, `Navigate`, `NewPage` erfüllen muss. Das ist gebaut und erprobt.
2. Dokumente (PDF getaggt, docx, epub). Das ist die teure Stelle: `textlayer`
   ist zu 100 Prozent Engine-bezogen, es ist der Mitschneider des Male-Stroms.
   Ein anderer Renderer mit Tagging müsste denselben Strom in einer gemeinsamen
   Sprache liefern - ein eigenes Paket für die Aufzeichnung, nicht nur eine
   Methode in der Naht. Größenordnung: `textlayer` (1194 Zeilen) und der
   Engine-Teil von `pdfdoc` (864) müssen sich von `paint` lösen können, ohne
   dass das getaggte PDF ärmer wird. Das ist Wochen, nicht Tage, und der
   Ausgang (bleibt es so gut lesbar?) ist offen.
3. Den Renderer ganz durch eigenen Code ersetzen (CSS, Layout, Textmessung).
   Das ist die Engine neu schreiben - zwei Jahre Arbeit eines fremden Projekts.
   Dafür gibt es keinen Grund: der Austausch genügt, wenn er an der Naht sitzt.

Ehrlich dazugesagt: Punkt 1 ist fertig, das war der billige Teil. Wer "den
Renderer völlig lösen" sagt, meint Punkt 2, und dort hängt alles am Male-Strom
der Engine. Solange `textlayer` den Strom mitschneiden muss, ist der Renderer
nicht austauschbar, sondern nur die Lesefläche.

## Entscheidung 2026-11-27: die Engine bleibt der Dokument-Renderer

Martin, nach den Zahlen oben: "der engine renderer gehoert fest zu den dokument
teilen, also nicht loesen." Damit ist Punkt 2 der drei Tiefen gestrichen - kein
eigenes Aufzeichnungspaket, kein interface vor `textlayer`. Die Dokumente (PDF
getaggt, docx, epub) bleiben am Male-Strom der Engine, und `textlayer` darf ihn
weiter mitschneiden; die Alternative wäre Wochen Arbeit mit offenem Ausgang
gewesen.

Was stattdessen ausgebaut wurde: der CDP-Weg als Gegenkontrolle zu Dokumenten.

    st        --pdf FILE URL|FILE     getaggtes PDF ueber die Engine
    st --cdp   --pdf FILE URL|FILE     getaggtes PDF ueber den kopflosen Browser

Ein Schalter, beide Wege, gebaut am 2026-11-27 (cmd/st/pdfout.go). Beide bauen
das Dokument mit `internal/pdfdoc` aus dem HTML der Seite - bei `--cdp` aus dem
lebenden DOM. Damit laesst sich dieselbe Seite von beiden Wegen in dasselbe
Format schreiben und Zeile fuer Zeile lesen; die erste Messung steht in
docs/messungen.md (Wikipedia Feuilleton: 6 Seiten, tagged, 1515 Woerter,
10638 Zeichen in beiden Wegen).

Was das nicht ist: kein Bildvergleich. Zwei PDFs mit gleichem Text koennen
verschieden umbrechen, weil beide Wege das Dokument neu setzen.

## Der Ref-Schluessel haelt ueber einen Umbau (2026-11-28, platte 2 von 6ao.7)

Der Ref einer Zeile ist eine Nummer, die der DOM-Auszug an das Element schreibt
(`data-st-ref`). Frueher wurde bei jedem Lesevorgang neu durchnummeriert; damit
war ein Ref nach einem Relayout (Fensterbreite geaendert) nichts mehr wert, und
die Ansicht verweigerte das Tippen mit "die Seite hat sich geaendert".

Jetzt gilt:

- die Nummer lebt auf dem Fenster (`window.__stRefSeq`), und ein Element, das
  schon eine Nummer traegt, behaelt sie - ein Ref zeigt nach einem Relayout auf
  dasselbe Feld, denselben Knopf
- `data-st-ref` ist der einzige Schluessel, den `Click`, `SetText`,
  `SubmitField` und `SetChoice` benutzen; alle vier arbeiten also nach einem
  Umbau weiter
- ein Relayout zaehlt nicht als neuer Lesevorgang (`RefGen` bleibt), ein Klick
  oder ein neues Dokument zaehlt
- wer auf ein Element zeigt, das die Seite verlassen hat, bekommt eine Meldung
  ("element N is not on the page any more - read it again"), keine stille
  Wirkung auf einen Fremden

Beleg: `TestLiveRefsSurviveARelayout` (mit Obscura, `SUNTOAD_LIVE_URL` auf
`testdata/form.html`) - Feld "Suchbegriff" behaelt Ref 2 ueber einen Umbau von
80 auf 40 Spalten, nimmt danach Text an, und ein nie vergebener Ref (999999)
wird nicht geklickt.


## Was die Naht wirklich braucht (2026-12-01, suntoad-dh0)

Sechs Punkte, aus dem CDP-Weg gelernt, an einer Stelle. Vorher standen sie
zwischen drei Dateien verstreut (Entwurf: docs/design/ui-schichten.md).

1. **Settle vor dem Lesen.** Eine Seite, die noch nachlaedt, wird sonst halb
   gelesen; bei Skript-Seiten (React, todomvc) fehlen dann Zeilen. Der CDP-Weg
   wartet im Skript auf Ruhe mit einer Obergrenze (3 s), die Engine-Fassung hat
   das Problem nicht, weil sie das fertige Ergebnis bekommt.
2. **Refs halten ueber einen Umbau, nicht ueber einen Seitenwechsel.** Die Nummer
   lebt am Element (`data-st-ref`), ein Relayout zaehlt nicht als neuer
   Lesevorgang, ein Klick oder ein neues Dokument schon. Ein Ref auf ein
   Element, das die Seite verlassen hat, meldet das und wirkt auf nichts.
3. **Relayout ist ein Rueckruf, kein Neuladen.** Ein Breitenwechsel setzt das
   Ansichtsfenster neu (CDP) oder bricht die Zeilen neu um (Engine); die Seite
   wird nicht geholt.
4. **Das HTML ist das lebende DOM, nicht die Antwort des Servers.** Was ein PDF
   aus einer Skript-Seite braucht, steht nur im DOM nach dem Ausfuehren.
5. **Ein Puffer hat seine eigenen Zeilen.** Verlauf und Speichern arbeiten auf
   dem, was gelesen wurde, nicht auf dem, was gerade auf dem Schirm steht.
6. **Ein Fehler beim Schreiben ist eine Meldung, kein Absturz.** Kein Browser,
   kein Text, keine Datei: der Weg sagt es und kehrt zurueck.

Wer eine dritte Fassung baut (Chrome statt Obscura), prueft an diesen sechs
Punkten, ob die Naht wirklich eine ist.
