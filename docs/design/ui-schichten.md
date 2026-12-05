# Stufe 2: die Schreiber hinter die Naht

Stand 2026-11-28, Entwurf. Gegenstand von suntoad-dsj. Keine Zeile Code in diesem
Schritt: erst der Schnitt, dann die Tickets.

## Was heute steht

Die Naht fuer den Bildschirm existiert und ist erprobt. Sie heisst `pageSource`
in `cmd/st/render_cdp.go` und hat zwei Fassungen: `browser.Page` (Engine) und
`cdpSession` (Obscura ueber CDP). Sie gibt Zeilen mit Struktur, Titel, Adresse,
Relayout, Klick, Text setzen, absenden, Ref-Generation, HTML.

Die Schreiber haengen nicht an der Engine: `internal/pdfdoc`,
`internal/docx` und `internal/epub` nehmen alle drei HTML als Bytes und einen
Basis-Pfad:

    pdfdoc.BuildHTML(src []byte, base, fileRoot, fallbackTitle, outFile string, opts Options)
    docx.FromHTMLImages(w io.Writer, source []byte, baseURL string, load ImageLoader)
    epub.FromHTML(w io.Writer, source []byte, baseURL string, meta Meta, load ImageLoader)

Was fehlt, ist der Weg dorthin. Heute gibt es ihn dreimal:

1. `cmd/st/cdpsave.go` - der Lesebildschirm holt `HTML(ctx)` von der Seite (das
   lebende DOM), macht einen Dateinamen aus Titel und Adresse und ruft den
   Schreiber.
2. `cmd/st/pdfout.go` - der Kopfweg `st --pdf` baut das HTML je nach Weg selbst
   (Engine: Seite lesen und drucken, CDP: lebendes DOM) und ruft denselben
   Schreiber.
3. `cmd/st/convert.go` - `st any2pdf`, `st any2docx`, `st any2html` holen zuerst
   `docread.ToHTML` (welcher Leser, entscheidet die Datei) und rufen dann den
   Schreiber.

Dreimal derselbe Ablauf mit drei eigenen Fehlerwegen: Dateiname, Bilder laden,
Statistik, Meldung. Und die Leser (`internal/docread` und die fuenf Leser) sind
von keinem der beiden Wege aus erreichbar - sie liegen nur im `any2*`-Zweig.

## Der Schnitt

Zwei kleine Typen, ein Paket, das aus beiden Welten ein Dokument macht.

    package doc

    // Document is what a writer needs: the markup, where relative addresses
    // point, and a title for the file name.
    type Document struct {
        HTML  []byte
        Base  string  // base URL for relative references
        Title string  // for the file name and the PDF's title
    }

    // FromPage takes a page as it stands (live DOM for CDP, the laid-out page
    // for the engine) - the browser's way.
    func FromPage(ctx context.Context, p Page) (Document, error)

    // Page is the little a document needs from a page: nothing of the screen.
    type Page interface {
        HTML(ctx context.Context) (string, error)
        Title() string
        URL() string
    }

    // FromFile takes bytes and a name and lets docread decide which reader
    // reads them - the any2* way.
    func FromFile(path string, raw []byte) (Document, error)

Dazu ein Paket, das schreibt und dabei nichts von `cmd/st` weiss:

    package docout

    func PDF(ctx context.Context, d doc.Document, out string, opts pdfdoc.Options) (Result, error)
    func DOCX(ctx context.Context, d doc.Document, out string) (Result, error)
    func HTML(ctx context.Context, d doc.Document, out string) (Result, error)

`Result` traegt, was eine Meldung braucht (Seiten, Glyphen, Verweise, Bytes,
Dauer), und `docout` entscheidet die Endung, ergaenzt sie, macht den Dateinamen
aus Titel und Adresse - einmal, nicht dreimal.

Danach ist der Weg ueberall derselbe:

    Seite (Engine oder CDP) --FromPage--> Document --docout.PDF--> Datei
    Datei --docread--> Document --docout.PDF--> Datei

Das ist der ganze Schnitt. Er ist klein genug, dass ihn eine dritte Fassung
(echtes Chrome statt Obscura) nicht umwerfen kann, und er nimmt den Schreibern
nichts: sie bekommen weiter HTML als Bytes, genau wie heute.

## Was die Naht wirklich braucht (aufgeschrieben, weil es verstreut war)

Diese Punkte sind nicht Meinung, sondern aus dem CDP-Weg gelernt:

1. **Settle vor dem Lesen.** Eine Seite, die noch nachlaedt, wird sonst halb
   gelesen. `<script>`-Seiten (React, todomvc) brauchen das Netz still, sonst
   fehlen Zeilen. Der CDP-Weg wartet im Skript auf Ruhe mit einer Obergrenze; die
   Engine-Fassung hat das Problem nicht, weil sie das fertige Ergebnis bekommt.
2. **Refs halten ueber einen Umbau, nicht ueber einen Seitenwechsel.** Die Nummer
   lebt am Element (`data-st-ref`), ein Relayout zaehlt nicht als neuer
   Lesevorgang, ein Klick oder ein neues Dokument schon (2026-11-28, suntoad-6ao.7).
3. **Relayout ist ein Rueckruf, kein Neuladen.** Ein Breitenwechsel setzt das
   Ansichtsfenster neu (CDP) oder bricht die Zeilen neu um (Engine); die Seite
   wird nicht geholt.
4. **Das HTML ist das lebende DOM, nicht die Antwort des Servers.** Was ein
   PDF aus einer Skript-Seite braucht, steht nur im DOM nach dem Ausfuehren.
5. **Ein Puffer hat seine eigenen Zeilen.** Verlauf und Speichern arbeiten auf
   dem, was gelesen wurde, nicht auf dem, was gerade auf dem Bildschirm steht.
6. **Ein Fehler beim Schreiben ist eine Meldung, kein Absturz.** Kein Browser,
   kein Text, keine Datei: der Weg sagt es und kehrt zurueck.

## Was ausdruecklich nicht dazugehoert

- Kein Interface vor `textlayer`. Die Engine bleibt der Dokument-Renderer
  (Martins Entscheidung, 2026-11-27).
- Kein Anfassen von vannevar.
- Keine Umbenennung der Leser. `docread` entscheidet weiter, was ein Dokument
  ist; `doc.FromFile` ruft es nur.
- Keine neue Abhaengigkeit. Alles hier ist Handwerk im eigenen Haus.

## Geschnittene Tickets

1. **`internal/doc`: Dokument und zwei Wege hinein** (P3, klein). Der Typ, die
   beiden Adapter, Tests offline: `FromFile` auf `testdata/form.html` und auf
   einer DOCX-Probe; `FromPage` gegen einen Doppelgaenger mit HTML.
2. **`internal/docout`: PDF, DOCX, HTML schreiben, einmal** (P3). Der Ablauf aus
   `cdpsave.go` und `pdfout.go` an einer Stelle; Endung, Dateiname, Meldung,
   Statistik. Beweis: derselbe HTML-Eingang ergibt in beiden Wegen dasselbe PDF
   (Byte-Gleichheit ist zu streng - gleiche Seiten, gleiche Woerter, gleiche
   Verweise, wie bei der Gegenkontrolle 2026-11-27).
3. **`cmd/st` benutzt `doc` und `docout`** (P3). Die drei Stellen
   (`:savePdf/:saveDocx/:saveHtml`, `--pdf`, `any2*`) rufen denselben Weg; die
   alten Helfer in `cmd/st` verschwinden. Beweis: die bestehenden Tests bleiben
   gruen, und `st any2pdf` auf einer HTML-Datei sowie `st --cdp --pdf` auf
   derselben Datei liefern dasselbe Ergebnis wie vorher (Messung wie
   `docs/messungen.md`).
4. **Aufschreiben, was die Naht braucht** (P4). Die Liste oben gehoert neben
   `pageSource` in `docs/design/renderer.md`, damit sie nicht wieder in drei
   Dateien verstreut ist. Ergebnis ist Text, kein Code.

Reihenfolge: 1, dann 2, dann 3, dann 4. Kein Ticket haengt an einem anderen
Epic; 3 braucht 1 und 2.

## Offene Frage: der Engine-Eingang

**Offen:** `pdfdoc.BuildURL` holt die Seite selbst und baut das PDF aus dem
Layout der Engine - das ist der Grund, warum der Engine-Weg heute nur 1,3 s
braucht und das beste Ergebnis liefert (docs/messungen.md). Ob dieser Weg ueber
`doc` gehen soll (HTML aus der Engine, dann neu setzen) oder ob er ein eigener
Eingang in `docout` bleibt (`docout.PDFFromURL`), entscheidet die Messung in
Ticket 3. Vermutlich bleibt er ein eigener Eingang, weil das doppelte Setzen
Zeit kostet und nichts gewinnt.

## Wann dieser Entwurf falsch waere

Wenn Ticket 3 zeigt, dass die drei Wege wirklich verschieden sind (etwa weil
`any2*` Bilder in ein Verzeichnis schreibt und der Browser sie einbettet), dann
gehoert diese Verschiedenheit in `docout` als Option - nicht als drei Wege. Wenn
`doc.FromPage` die Engine-Fassung nicht sauber bedienen kann, weil ihr HTML erst
nach dem Layout entsteht, ist der Schnitt an der falschen Stelle: dann bleibt der
Engine-Weg bei `pdfdoc.BuildURL` und nur der CDP-Weg geht ueber `doc`.

Ein Entwurf, der jede Fassung gleich behandelt, ohne die Unterschiede zu nennen,
waere hier gelogen; der Unterschied steht deshalb oben als offene Frage.

## Stand 2026-12-01

Ticket 1 (`internal/doc`) gebaut: `Document`, `Page`, `FromPage`, `FromFile`,
`TitleOf`, `PlainText`. Tests offline (Doppelgaenger statt Browser,
`testdata/form.html` statt Netz).

Ticket 2 (`internal/docout`) gebaut: `PDF`, `PDFWith` (mit den Flags der
Kommandozeile und einem eigenen Bilderordner), `DOCX`, `HTMLFile`, `Name`,
`FileName`. Die Dateinamen-Regeln sind aus `cmd/st` hierher gewandert und haben
eigene Tests.

Ticket 3 (`cmd/st` benutzt beide) gebaut:

- `:savePdf`, `:saveDocx`, `:saveHtml` gehen ueber `doc.FromPage` und `docout`
- `st --pdf` (beide Wege) geht ueber `docout.PDF`
- `st any2pdf` geht ueber `docout.PDFWith` (Flags und Bilderordner bleiben)
- `st any2html` und `st any2md` bleiben bei `docread` und schreiben selbst: sie
  geben eine Datei aus, kein Dokument, und brauchen die Bildliste, die
  `doc.Document` nicht traegt. Das ist Absicht, kein Rest.

Beleg, dass es ein Weg ist: `st --pdf /tmp/p1 testdata/probe.html` und
`st any2pdf testdata/probe.html -o /tmp/p2.pdf` ergeben beide 34684 Bytes mit
139 Zeichen und einem Verweis.
