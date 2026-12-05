# pandoc als optionale Quelle (suntoad-3m8)

Stand 2026-11-26: gebaut und belegt.

## Was

suntoad liest PDF, EPUB, DOCX, RTF, HTML, Markdown und Text mit eigenen Lesern,
in reinem Go, ohne fremdes Programm. Fuer alles andere gibt es einen zweiten
Weg: pandoc. Er wird nicht verlangt, nicht mitgeliefert und nicht gebraucht.
Wenn das Programm im PATH steht, wird es einmal beim Start gefunden, nach seiner
Version und seiner eigenen Formatliste gefragt, und danach nur fuer Dateien
benutzt, deren Endung ein Format nennt, das suntoad selbst nicht liest.

Der Weg ist immer derselbe: Datei lesen, pandoc `-f <format> -t html5
--wrap=none`, und das HTML geht in die Engine wie jede andere Seite. Damit
bekommt ein ODT Ueberschriften, Listen, Tabellen und Links wie eine Webseite -
die Textschicht ist dieselbe.

`suntoad/internal/docread/pandoc.go` haelt alles dazu:

- `FindPandoc()` - PATH, `--version`, `--list-input-formats`; ein fehlendes
  Programm ist kein Fehler, nur ein leeres Ergebnis. Ein pandoc, das seine
  Formate nicht nennen kann, wird nicht benutzt: ohne Liste waere jedes Format
  geraten.
- `PandocFormatOfExtension(name)` - welche Endung auf welches pandoc-Format
  zeigt (`.tex` auf `latex`, `.odt` auf `odt`, `.wiki` auf `mediawiki`, ...).
- `ToHTML(raw, format)` - der Aufruf, mit 120 s Frist. Der Fehlertext ist die
  erste Zeile von pandoc, damit er in eine Statuszeile passt.

## Reihenfolge

1. Die Bytes entscheiden (PDF, EPUB, DOCX, RTF nennen sich selbst).
2. Der Name entscheidet fuer Markup (HTML, Markdown).
3. Erst dann pandoc, und nur wenn die Endung ein Format nennt, das pandoc
   anbietet. Markdown ist in `Detect` der Auffangwert fuer jeden Text; deshalb
   kommt die pandoc-Pruefung vor dem Markdown-Zweig, sonst wuerde ein ODT als
   Markdown gelesen.
4. Ohne pandoc: eine Meldung mit Dateiname und Format, kein Binaerzeug.
   Ein ODT mit NUL-Bytes als Text anzuzeigen ist schlimmer als eine Absage.

## Sichtbar

- `st --pandoc` - Pfad, Version, die Dateitypen, fuer die pandoc einspringt, und
  die ganze Formatliste, die pandoc selbst nennt. Eine Zeile je Aussage.
- `:pandoc` - dasselbe kurz in der Statuszeile, `:pandoc alle` ausfuehrlich.
- `--no-pandoc` - fuer einen Lauf aus. Dann bleibt ein ODT ungelesen und sagt
  das.
- `st any2html|any2pdf|any2md` lesen denselben Weg, weil sie `docread` rufen.

## Grenzen

- Bilder im Dokument werden nicht mitgenommen; pandoc schreibt nur HTML, und was
  in einem ODT als Bild steckt, bleibt im Text als Beschreibung oder leer.
- Fussnoten, Kommentare und Felder kommen so, wie pandoc sie nach HTML5 bringt.
- Zwei Leser fuer eine Datei gibt es nicht: was suntoad selbst liest, geht nie
  durch pandoc, auch nicht auf Wunsch.
- Ein Aufruf je Seite, kein Zwischenspeicher: ein Buch aus ODT wird bei jedem
  Oeffnen neu gewandelt.

## Belegt

- `internal/docread/pandoc_test.go`: fehlendes pandoc, gefundenes pandoc mit
  Version und Formatliste, ODT und `.tex` ueber pandoc, csv nicht (pandoc bot es
  nicht an), eigene Leser gewinnen, Fehlertext, Meldung ohne pandoc.
- Am echten Programm (pandoc 3.6.4, 47 Formate): `st --pandoc`, ODT im
  Terminalbrowser (`Bericht`, Absatz, Liste), `st --plain b.tex`, `st --plain
  t.csv`, `st --no-pandoc b.odt` mit klarer Absage, `st any2html b.odt`.
