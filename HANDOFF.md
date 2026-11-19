# Handoff

Stand 2026-11-19, 13:05. Wer hier weitermacht, braucht diesen Text und das
Repo /root/joshua.

## Woher

Aus dem Startpad gezogen am 2026-11-19, aus dem Prototyp
getaggt-pdf-probe (Startpad-Commit 0f38c69). Die Notiz, die dorthin führte,
liegt weiter in /root/docs/getaggte-pdfs.md; der Plan lebt jetzt hier in
docs/design/tagged-pdf.md.

## Nächster Schritt

joshua-pyp: der aufzeichnende Canvas. Er ist die gemeinsame Grundlage, auf
der joshua-ihr.1 (Textschicht) und joshua-05f.1 (Mehrseitigkeit) hängen;
beide sind jetzt per bd dep an ihm blockiert.

Warum nicht paginate: paginate.Paginate braucht *layout.Box, und PageLayout
gibt den Box nicht heraus (exportiert sind nur Info, Links, Paint, Page,
PaintVector). Damit ist der alte Satz "paginate liegt schon da" widerlegt;
gemessen in docs/messungen.md, Abschnitt "Aufzeichnender Canvas". Der
belegte Weg ist ein eigener paint.Canvas, der Mark und Glyphs mitschreibt.
Die Probe liegt in cmd/_probe (Verzeichnis mit Unterstrich, von go build
./... ignoriert, aber mitversioniert) und lieferte 27 Läufe, 9 Grundlinien
in Lesereihenfolge, die Knoten und den Link.

Damit ist auch die Engine-Frage beantwortet: kein Patch am Fremd-Repo nötig.

## Was steht

- cmd/html2pdf baut aus HTML ein getaggtes PDF, eine Seite, mit
  Strukturbaum. Drei Tests: Struktur vollständig, Negativfall leer (per
  Mutation geprüft), Text extrahierbar. Der Code liegt seit Commit 21254d2
  im Git; vorher war er es nicht (joshua-gc6, geschlossen).
- Die Zahlen stehen in docs/messungen.md, jede mit ihrem Befehl.
- Das Ziel des Browsers und die offenen Fragen stehen in
  docs/design/terminal-browser.md. Es gibt noch keinen Browser-Code.

## Was man nicht annehmen darf

- Mehrseitigkeit ist NICHT gebaut. Es wird genau eine Seite angelegt.
- PDF/UA ist NICHT belegt. /Lang, /Title, /DisplayDocTitle und /RoleMap
  fehlen; veraPDF und Java sind auf dem Rechner nicht installiert. Belegt
  ist "getaggt", nicht "konform".
- Ein Bild mit Alt-Text ist NICHT geprüft; die Probe enthält keins.
- Die Engine ist ein Fremd-Repo unter /root/3rd/engine, per replace
  gepinnt. Änderungen dort sind nicht unser Code und gehen beim nächsten
  Klon verloren. Bis jetzt ist dort nichts geändert.
- Die Messung am aufzeichnenden Canvas deckt ein Dokument ab: keine
  Floats, keine mehrspaltigen Sätze, und die Zeilenhöhe ist nicht gemessen,
  nur die Grundlinie.
- Risiko 2 des PDF-Plans (ein Absatz über zwei Seiten) ist für die
  Bibliothek beantwortet: pdfkit schreibt den Inhalt weiterer Seiten als
  MCR mit eigenem /Pg (structure.go, fillStruct). Ungemessen bleibt, ob
  unsere Tagging-Schicht das richtig auslöst.

## Umgebung, die Zeit kostet

- GOTOOLCHAIN=auto ist Pflicht: die Engine verlangt Go 1.27.4, installiert
  ist 1.25.7.
- busybox grep kennt kein --include; für Suche search_files nutzen.
- .gitignore-Muster immer auf die Wurzel ankern (/html2pdf statt html2pdf);
  ein nacktes Muster trifft auch Verzeichnisse mit gleichem Namen.
