# joshua

Ein terminal-basierter Browser auf einer eigenen, in Go geschriebenen
Web-Engine. Ziel ist ein Browser, den ein Screenreader-Nutzer wirklich
bedienen kann: Text zuerst, Tasten wie bei w3m oder lynx, und genug Können
für echte Seiten, nicht nur für eine Beispielseite.

Der Name kommt aus WarGames (1983): der Rechner heißt WOPR, Joshua ist der
Name, den Falken ihm gab.

## Stand

Das Projekt ist am 2026-11-19 aus dem Startpad gezogen. Fertig ist das erste
nutzbare Artefakt: `cmd/html2pdf` schreibt ein getaggtes PDF aus HTML, seit
dem 2026-11-19 auch mehrseitig; die Schnitte fallen zwischen Zeilen, nie
innerhalb einer. Die Textschicht `textlayer` steht ebenfalls: sie liest aus
dem Paint-Strom eines fertigen Layouts die Zeilen in Lesereihenfolge, die
Blöcke mit Rolle und Überschriftsebene, die Links mit Ziel und die Kandidaten
für Seitenumbrüche. Der Browser selbst ist Absicht, nicht Code.

- Erster Artefakt, gemessen: siehe `docs/messungen.md`.
- Plan und Stufen für das getaggte PDF: `docs/design/tagged-pdf.md`.
- Ziel und offene Fragen für den Browser: `docs/design/terminal-browser.md`.
- Wo es weitergeht: `HANDOFF.md`, Tickets im Repo (bd, Prefix `joshua`).

## Bauen und prüfen

    export GOTOOLCHAIN=auto
    go build ./...
    go test ./...
    go vet ./...

`GOTOOLCHAIN=auto` ist nötig, weil die gepinnte Engine Go 1.27.4 verlangt;
die installierte Toolchain wird beim ersten Bau nachgeladen.

Getaggtes PDF aus einer Datei:

    go run ./cmd/html2pdf -file testdata/probe.html -out /tmp/probe.pdf
    go run ./cmd/html2pdf -file testdata/probe.html -out /tmp/leer.pdf -tag=false

`-tag=false` ist die Gegenprobe: dasselbe Dokument ohne Strukturbaum.

Textschicht prüfen (Zeilen, Blöcke, Überschriften, Links, Seitenschnitte):

    go test ./textlayer/ -v

## Prüfen, dass das PDF wirklich getaggt ist

    pdfinfo /tmp/probe.pdf                         # Title, "Tagged: yes"
    pdftotext /tmp/probe.pdf -                      # Text vorhanden
    pdffonts /tmp/probe.pdf                         # eingebettet, uni=yes
    qpdf --qdf --object-streams=disable /tmp/probe.pdf /tmp/out.pdf
    grep -ao "/S /[A-Za-z0-9]*" /tmp/out.pdf | sort | uniq -c
    grep -a "/Lang\|/Title\|/DisplayDocTitle" /tmp/out.pdf
    grep -a "/Subtype /Link\|/OBJR\|/Contents" /tmp/out.pdf   # Link klickbar

## Was das Projekt nicht ist

Kein Fork von go-webengine. Die Engine liegt als Fremd-Repo unter
`/root/3rd/engine` und wird über `replace` gepinnt; unsere Arbeit liegt in
diesem Repo.
