# Messungen

Jede Zahl mit dem Befehl, der sie erzeugt hat. Stand 2026-11-19.

## Getaggtes PDF, eine Seite (cmd/html2pdf)

Probe: testdata/probe.html (h1, h2, zwei Absätze, Link, Liste mit zwei
Punkten, Tabelle mit Kopfzeile und zwei Datenzeilen), A4, eine Seite.

    go run ./cmd/html2pdf -file testdata/probe.html -out /tmp/p.pdf
    qpdf --qdf --object-streams=disable /tmp/p.pdf /tmp/o.pdf
    grep -ao "/S /[A-Za-z0-9]*" /tmp/o.pdf | sort | uniq -c

Gemessen:

    Document 1, H1 1, H2 1, P 2, L 1, LI 2, Lbl 2, LBody 2,
    Link 1, Table 1, TR 3, TH 2, TD 4

Das entspricht dem Dokument: 3 Tabellenzeilen (1 Kopf, 2 Daten), 2 TH,
4 TD.

Weitere Funde in derselben Datei:

- /StructTreeRoot, /ParentTree, /StructParents: vorhanden
- /MarkInfo mit /Marked true: vorhanden
- /Lang, /Title, /ViewerPreferences, /DisplayDocTitle, /RoleMap: fehlen
  (PDF/UA-1 verlangt sie)

## Gegenprobe ohne Tag

    go run ./cmd/html2pdf -file testdata/probe.html -out /tmp/u.pdf -tag=false

- /StructTreeRoot: 0, Rollen: 0
- Der Test TestUntaggedHasNoStructure wird rot, wenn man Tag fest einschaltet
  (per Mutation geprüft am 2026-11-19).

## Text und Schrift

    pdftotext /tmp/p.pdf -

Gibt alle Wörter in Lesereihenfolge aus: Überschriften, Absätze, Listenpunkte,
Tabellenzellen.

    pdffonts /tmp/p.pdf

    Inter-Regular, CID TrueType, Identity-H, emb yes, sub yes, uni yes

Das uni=yes ist die Bedingung dafür, dass Text kopierbar und vorlesbar
bleibt.

## Skalierung

    pdftotext -bbox /tmp/p.pdf -

Erstes Wort ("Kapitel") bei xMin 30,000 pt, yMin 29,901 pt. Das Dokument hat
40 px Rand; 40 px * 0,75 = 30 pt. Die Skalierung stimmt also exakt, die
y-Achse ist gespiegelt.

## Laufzeit

Eine Seite, Probe, ohne Font-Download: 50 bis 70 ms (In-Prozess-Änderung des
Umbaus, gemessen über die Ausgabe des Kommandos).

## Aufzeichnender Canvas statt Engine-Patch (2026-11-19)

Frage: kommt man an Textzeilen und Seitenschnitte heran, ohne das Fremd-Repo
zu ändern? PageLayout exportiert nur Info, Links, Paint, Page, PaintVector;
paginate.Paginate braucht *layout.Box, und den gibt PageLayout nicht heraus.

Probe: cmd/_probe (eigener paint.Canvas, der Mark und Glyphs mitschreibt),
über lay.PaintVector auf testdata/probe.html.

    go run ./cmd/_probe testdata/probe.html

Gemessen:

    glyph runs: 27, distinct baselines: 9, content height: 395 px, links: 1

Die Grundlinien stehen in Lesereihenfolge (67, 111, 142, 188, 230, 249, 289,
318, 347), jeder Lauf trägt seinen DOM-Knoten (h1, p, a, li, th, td), der
Link ist am a-Knoten erkennbar. Damit sind Zeilen, Blöcke und Schnitt-
kandidaten aus dem Paint-Strom zu gewinnen, ohne die Engine anzufassen.
Grenze der Messung: nur ein Dokument, ohne Floats, ohne mehrspaltigen Satz,
und die Zeilenhöhe ist noch nicht gemessen, nur die Grundlinie.

## Prüfwerkzeuge auf diesem Rechner

- pdftotext, pdffonts, qpdf: vorhanden
- veraPDF: nicht vorhanden, java nicht vorhanden
- pypdf: nicht vorhanden
