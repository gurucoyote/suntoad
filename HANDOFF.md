# Handoff

Stand 2026-11-19, 13:20. Wer hier weitermacht, braucht diesen Text und das
Repo /root/joshua.

## Woher

Aus dem Startpad gezogen am 2026-11-19, aus dem Prototyp
getaggt-pdf-probe (Startpad-Commit 0f38c69). Die Notiz, die dorthin führte,
liegt weiter in /root/docs/getaggte-pdfs.md; der Plan lebt jetzt hier in
docs/design/tagged-pdf.md.

## Was steht

- cmd/html2pdf baut aus HTML ein getaggtes PDF, eine Seite, mit
  Strukturbaum. Drei Tests: Struktur vollständig, Negativfall leer (per
  Mutation geprüft), Text extrahierbar. Im Git seit 21254d2 (vorher war er
  es nicht, joshua-gc6).
- textlayer: Zeilen in Lesereihenfolge, Blöcke mit Rolle und
  Überschriftsebene, Links mit Ziel und Text, Kandidaten für Seitenumbrüche.
  Vier Tests, per Mutation geprüft (joshua-pyp, joshua-ihr.1).
- Die Zahlen stehen in docs/messungen.md, jede mit ihrem Befehl.

## Nächster Schritt

joshua-05f.1: das mehrseitige PDF. Der Weg ist offen, weil textlayer die
Schnitte liefert (Doc.Breaks) und pdfkit den Inhalt einer Rolle über mehrere
Seiten schreiben kann (MCR mit eigenem /Pg, structure.go fillStruct). Zu
bauen: je Seite eine pdfkit-Seite, ein pdfcanvas.Canvas mit Y-Versatz um den
Seitenanfang, und ein Test über drei Seiten, der die Rollen je Seite und
pdftotext über alle Seiten prüft.

Alternativ, ohne Vorbedingung: joshua-05f.3 (PDF/UA-Metadaten, klein und
messbar) oder joshua-05f.2 (Link-Annotationen, PageLayout.Links liefert die
Rechtecke).

## Was man nicht annehmen darf

- Mehrseitigkeit ist NICHT gebaut. Es wird genau eine Seite angelegt.
- textlayer kennt die Zeilenhöhe nur geschätzt (ascent 0,80, descent 0,25
  der Schriftgröße). Die Schnitte sind Kandidaten, keine Messung. Floats,
  mehrspaltiger Satz und absolut Positioniertes sind ungemessen, ebenso
  zwei Zellen einer Tabellenzeile auf derselben Grundlinie: sie werden zwei
  Blöcke, nicht eine Zeile.
- Formularfelder fehlen in der Textschicht; das Ticket nennt sie als
  späteren Teil.
- PDF/UA ist NICHT belegt. /Lang, /Title, /DisplayDocTitle und /RoleMap
  fehlen; veraPDF und Java sind auf dem Rechner nicht installiert. Belegt
  ist "getaggt", nicht "konform".
- Ein Bild mit Alt-Text ist NICHT geprüft; die Probe enthält keins.
- Die Engine ist ein Fremd-Repo unter /root/3rd/engine, per replace
  gepinnt. Bis jetzt ist dort nichts geändert: textlayer kommt ohne
  Engine-Patch aus, und das ist der Punkt des Pakets.

## Umgebung, die Zeit kostet

- GOTOOLCHAIN=auto ist Pflicht: die Engine verlangt Go 1.27.4, installiert
  ist 1.25.7.
- busybox grep kennt kein --include; für Suche search_files nutzen.
- .gitignore-Muster immer auf die Wurzel ankern (/html2pdf statt html2pdf);
  ein nacktes Muster trifft auch Verzeichnisse mit gleichem Namen.
- Ein Mark trägt oft einen Textknoten, nicht das Element. textlayer löst ihn
  über elementOf zum nächsten Element auf; ohne das zerfällt jeder Absatz in
  einen Block je Wort.
