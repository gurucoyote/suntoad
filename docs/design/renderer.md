# Der Renderer als austauschbarer Teil

Stand: Entwurf, 2026-11-19. Nichts davon ist gebaut. Martins Anstoß: joshua soll
intern so etwas wie CDP werden, damit ein Obscura- oder Chrome-Renderer einspringen
kann, wo die eigene Engine nicht weiterkommt.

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
        Lines() []Line              // Text mit Rolle, Stufe, Linkzielen
        Fields() []Field            // Art, Name, Wert, Zeile
        Relayout(ctx context.Context, cols int) error
        Follow(ctx context.Context, href string) (*View, error)  // Link folgen
        Submit(ctx context.Context, f Field) (*View, error)      // Formular
        Press(ctx context.Context, f Field, value string) (*View, error) // Feld ohne Formular
        Keys(ctx context.Context, ...)                            // Tasten in die Seite
        Close()
    }

Das ist fast wörtlich das, was `browser.Page` heute schon kann. Der erste Schritt
ist deshalb kein Umbau, sondern ein Ausschneiden: `Page` wird die Engine-Fassung
dieser Schnittstelle, und `cmd/joshua` kennt nur noch die Schnittstelle.

## Was ein CDP-Renderer dafür liefern muss

Gemessen an Obscura (Skill obscura-alpine-build): `obscura serve --port 9333`
spricht CDP, `Target.createTarget`, `Target.attachToTarget`, `Page.navigate`,
`Page.captureScreenshot`, `Page.printToPDF`. Für joshua zählen weniger die
Bilddomänen als diese vier:

- `Page.navigate` und `Page.frameNavigated` - holen.
- `Accessibility.getFullAXTree` - Rollen und Namen: heading mit `level`, list und
  listitem, link, textbox, checkbox, button. Das ist genau der Sprungindex, den
  `nav` schon baut, nur aus anderer Quelle.
- `DOM.getDocument` / `DOM.querySelector` - stabile Kennungen (`backendNodeId`)
  für alles, was ein Feld oder ein Link ist.
- `Input.dispatchKeyEvent`, `Input.insertText`, `Runtime.evaluate` - tippen,
  drücken, klicken.

Die Zeilen sind die offene Frage. Chrome hat keine Textzeilen-API: `innerText`
verliert die Struktur, der AX-Tree hat Rollen und Namen, aber keine Zeilenumbrüche.
Der ehrliche Weg ist, Zeilen aus dem AX-Tree zu bauen (ein Knoten mit Rolle und
Namen, dann seine Kinder, dann die nächste Überschrift), und das als Schwäche zu
benennen: die Wiedergabe ist dann strukturtreu, aber nicht layoutsgetreu - kein
Umbruch nach Spaltenbreite, keine Spalten, keine Tabellenform. Für blindes Lesen
ist das der kleinere Verlust, und es ist eine Messung wert, bevor es jemand
entscheidet.

## Was die Schnittstelle NICHT verspricht

- Keine DOM-Knoten nach außen. Wer den Baum braucht, bekommt eine Kennung.
- Keine Bildpunkte. Bilder sind nicht der Zweck; ein Textbrowser, der auf Bilder
  wartet, ist keiner.
- Kein gleiches Verhalten. Zwei Renderer werden nie dieselben Zeilen liefern; das
  steht in der Dokumentation, nicht in einer Testzusage.
- Kein stiller Wechsel. Fällt der eigene Renderer aus, sagt die Statuszeile das
  und fragt nicht heimlich einen zweiten.

## Schritte, in dieser Reihenfolge

1. Schnittstelle und Engine-Fassung: `browser.Page` hinter `Renderer`/`View`
   schieben, `cmd/joshua` dagegen programmieren. Beweis: Verhaltensneutralität -
   dieselben Zeilen, dieselben Feldzeilen, dieselbe Ausgabe von `joshua -plain`
   auf testdata/probe.html, form.html und zwei gemessenen Netzzielen.
2. CDP-Client als eigenes Paket (`renderer/cdp`): WebSocket, Session-Aufbau wie
   gemessen (erst `Target.createTarget`, dann mit `sessionId` senden), Navigate,
   AX-Tree, `Input.*`. Erster Prüfstein: `example.com` und Wikipedia durch den
   Obscura-Renderer, Zeilenzahl und Text gegen die Engine-Fassung.
3. Zeilenbau aus dem AX-Tree, mit Messung: welche Seiten verlieren wie viel Text
   gegenüber der Engine, und wo gewinnt der CDP-Weg (React, Google, Apps).
4. Auswahl des Renderers: Schalter `-renderer=engine|cdp`, kein Automatismus am
   Anfang. Später, wenn gemessen: eine Regel "Seite liefert unter N Zeichen Text,
   obwohl sie Inhalt hat" - und auch dann sichtbar in der Statuszeile.
5. Formulare und Felder über CDP: `Input.insertText`, `Input.dispatchKeyEvent`,
   Klick auf Knöpfe. Prüfstein ist dieselbe TodoMVC-Seite, die den Engine-Weg
   schon belegt hat.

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
