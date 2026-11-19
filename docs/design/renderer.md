# Der Renderer als austauschbarer Teil

Stand: Entwurf, 2026-11-19. Nichts davon ist gebaut. Martins Anstoß: joshua soll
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
dieser Schnittstelle, und `cmd/joshua` kennt nur noch die Schnittstelle.

Neu gegenüber heute ist `Ref`: eine undurchsichtige Kennung je Zeile und je
bedienbarem Element. Die Engine-Fassung bildet sie aus dem DOM-Knoten, die
CDP-Fassung aus `backendNodeId`. Ohne Ref kann keine Taste auf etwas zeigen -
heute übernimmt das noch der Zeilenindex, und der ist nach jedem Skriptlauf weg.

## Was Roderik schon hat (nachgesehen 2026-11-19)

Roderik ist 67k Zeilen Go mit LLM-Provider, MCP-Server, Daemon und Makro-Engine
(goja). Das braucht joshua nicht. Interessant sind vier kleine Teile:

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
  AttributeModified, AttributeRemoved). joshua braucht dasselbe, sonst zeigt
  eine Taste nach einem Skriptlauf ins Leere.
- Roderik hat kein proaktives Settle (steht als offene Lücke in seiner
  Architektur): es wartet auf das Last-Ereignis und schläft sonst. Für einen
  Browser, der nach dem Laden liest, ist das der schwache Punkt - joshua muss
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
   Risiko: joshua hängt an einem 67k-Zeilen-Projekt mit eigener Roadmap - genau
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
`Page.captureScreenshot`, `Page.printToPDF`. Für joshua zählen die Bilddomänen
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
   schieben, `cmd/joshua` dagegen programmieren, `Ref` einführen (in der
   Engine-Fassung aus dem DOM-Knoten). Beweis: Verhaltensneutralität -
   dieselbe Ausgabe von `joshua -plain` auf testdata/probe.html, form.html,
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
5. Auswahl des Renderers: Schalter `-renderer=engine|cdp`, kein Automatismus am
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
