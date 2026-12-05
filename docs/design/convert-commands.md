# Umwandlung unter st: any2html, any2pdf, any2md

Stand 2026-11-25, gebaut. Wunsch Martins: die Dokumentleser sollen als direkte
Befehle erreichbar sein, aber im akmesh-Stil als wenige any2*-Befehle - "dieses
Toolkit ist eher fuer Menschen gedacht als fuer Agenten". Epic `suntoad-b23`.

    st any2html [-o FILE] DOCUMENT     PDF, EPUB, DOCX, RTF, Markdown, HTML -> HTML
    st any2pdf  [-o FILE] [--ua] [--bare] [--tag=false] [--lang xx] DOCUMENT -> getaggtes PDF
    st any2md   [-o FILE] DOCUMENT     dieselben Eingaben -> Markdown

Das Eingabeformat wird an den Bytes erkannt, der Name ist nur ein Hinweis: eine
Datei "buch.epub", die ein PDF ist, wird als PDF gelesen. Das entscheidet
`internal/docread`, und zwar als einziger Ort - Browser und Befehl koennen so
nicht auseinanderlaufen.

## Warum drei Befehle

Jede weitere Kombination waere ein Befehl mehr, den ein Mensch sich merken muss.
Drei Ziele decken alles ab, was suntoad lesen und schreiben kann. Die Eingabe
ist frei, weil sie erkannt wird.

## any2html

Das HTML ist die Eingabe der Engine, also auch der Weg zu sehen, was ein Leser
aus einer Datei gemacht hat. Ohne `-o` nach stdout; mit `-o` werden die Bilder
eines EPUB in `<name>-bilder` geschrieben, sonst steht ihre Beschreibung im
Text (was ein Terminalleser ohnehin will).

## any2pdf

Geht durch denselben Layoutweg wie der Browser (`pdfdoc.BuildHTML`, neu: baut
aus HTML im Speicher, weil ein aus einem anderen Format gelesenes Dokument keine
eigene Datei hat). Die Flags sind dieselben Woerter wie bei `html2pdf`.
Ohne `-o` heisst die Ausgabe wie das Dokument, daneben.

Bilder eines EPUB koennen noch nicht platziert werden; das wird auf stderr
gesagt, statt still zu fehlen.

## any2md

Ein Schreiber, nicht vier: alle Leser geben HTML, also geht das HTML durch
`internal/htmlmd` (aus akmesh uebernommen, mit Quellenangabe im Commit). Tabellen
werden als GFM-Tabellen geschrieben (Kopfzeile, Trennzeile, Koerper).

Was ein Dokument als Titel traegt, ist nicht sein Text: `bodyOf` schneidet Kopf
und Titzelement ab, auch bei Lesern, die kein `<body>` schreiben (RTF).

Feinheit, die bleibt: eine Ueberschrift, deren Text im Dokument fett gesetzt ist
(LibreOffice schreibt das bei jeder RTF-Ueberschrift), wird zu `# **Titel**`.
Das ist Turndown-Verhalten und ehrlich - der Text ist dort fett.

## Grenzen

- Eingaben sind Dateien, keine Adressen. Ein Dokument im Netz holt man erst
  herunter, dann wandelt man es um.
- Bilder: any2html schreibt sie, any2md und any2pdf nicht (Beschreibung statt
  Bild).
- Der aus dem PDF gelesene Text enthaelt die Kolumnentitel des PDF (laufender
  Titel, Seitenzahl), weil sie im Layout Text sind - beim eigenen Erzeugnis
  sichtbar ("Getaggte PDF Probe Seite 1 von 1" in der letzten Tabellenzelle).
  Das ist aelter als diese Befehle und steht in `docs/messungen.md`.

## Belegt

- `st any2html` an PDF, DOCX, RTF, EPUB, Markdown und HTML; unbekannte und leere
  Dateien melden Klartext und enden mit exit 1.
- `st any2pdf` an HTML (139 Glyphen, 1 Link, getaggt) und an der Formularseite
  (6 Felder, unabhaengig mit qpdf gezaehlt), mit `--ua` (Behauptung geschrieben)
  und mit einer DOCX.
- `st any2md` an PDF, DOCX, RTF, EPUB und HTML; aus `testdata/probe.html`
  Ueberschriften, Link, Liste und GFM-Tabelle.
- Tests: `internal/docread`, `internal/htmlmd` (aus akmesh mitgenommen),
  `cmd/st` (splitFlags, pdfFlags, any2pdf schreibt getaggt, any2md-Formen,
  bodyOf).

## Der Weg von einer Adresse zum PDF: `--pdf` (2026-11-27)

Die drei Befehle oben lesen Dateien. Fuer eine Seite im Netz, oder fuer den
Vergleich der beiden Wege, gibt es einen Schalter am Hauptbefehl:

    st        --pdf FILE URL|FILE     getaggtes PDF ueber unseren Browser (Engine)
    st --cdp   --pdf FILE URL|FILE     getaggtes PDF ueber den kopflosen Browser

Gleicher Befehl, gleiche Ausgabeform, nur der Weg ist ein anderer - genau
deshalb ist er als Gegenkontrolle brauchbar (Martin, 2026-11-27). Das PDF baut
in beiden Faellen `internal/pdfdoc` aus dem HTML der Seite; bei `--cdp` ist das
das lebende DOM, bei der Engine das, was der Server geschickt hat (oder was ein
Leser aus PDF/DOCX/EPUB gemacht hat). Damit gilt `--pdf` auch fuer Dokumente:

    st --pdf buch.pdf buch.epub

Grenze: das ist ein Dokument aus dem Seiten-HTML, keine Nachbildung des
Bildschirms. Was die Engine auf dem Bildschirm umbricht, steht im PDF neu
gesetzt - und das ist gewollt: das PDF soll lesbar sein, nicht die Anzeige
kopieren.
