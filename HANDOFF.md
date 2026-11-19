# Handoff

Stand 2026-11-19, 14:50. Wer hier weitermacht, braucht diesen Text und das
Repo /root/joshua.

## Woher

Aus dem Startpad gezogen am 2026-11-19, aus dem Prototyp
getaggt-pdf-probe (Startpad-Commit 0f38c69). Die Notiz, die dorthin führte,
liegt weiter in /root/docs/getaggte-pdfs.md; der Plan lebt jetzt hier in
docs/design/tagged-pdf.md.

## Was steht

- cmd/html2pdf baut aus HTML ein getaggtes PDF, mehrseitig seit 2026-11-19.
  Die Schnitte kommen aus textlayer, gemalt wird je Seite mit einem sheet
  (Y-Versatz, alles andere fällt weg). Elf Tests; Negativfall, Blatt-Regel
  und die Sprachregel per Mutation geprüft.
- Der Katalog trägt /Lang aus dem lang-Attribut, /Title aus title (sonst der
  Dateiname) und /ViewerPreferences mit /DisplayDocTitle true (joshua-05f.3).
- textlayer: Zeilen in Lesereihenfolge, Blöcke mit Rolle und
  Überschriftsebene, Links mit Ziel und Text, Kandidaten für Seitenumbrüche.
  Vier Tests, per Mutation geprüft.
- Die Zahlen stehen in docs/messungen.md, jede mit ihrem Befehl.

## Nächster Schritt

joshua-05f.2: Link-Annotationen. Der Link steht als Rolle im Baum, aber ohne
Rechteck zum Anklicken; PageLayout.Links() liefert Rect, Href und Node, und
pdfkit hat das Werkzeug dafür (linkannot-Tests im Fremdrepo). Zusätzlich zum
Link-Tag, ohne den Baum zu ändern.

Danach joshua-05f.4: veraPDF als fremder Zeuge. Ohne ihn bleibt PDF/UA eine
Behauptung; bis dahin schreibt das Werkzeug bewusst KEIN pdfuaid:part 1.

Der geteilte Absatz bleibt eine offene Design-Frage und braucht keine Eile:
ein Absatz über eine Seitengrenze wird zu zwei P-Elementen, weil pdfcanvas
seine Elementtabelle je Seite führt. Ein einzelnes P über zwei Seiten ginge
nur an pdfcanvas vorbei, direkt auf pdfkit.

## Was man nicht annehmen darf

- Ein Absatz, der über eine Seitengrenze läuft, steht als ZWEI P-Elemente im
  Baum, nicht als eines. Inhaltlich verloren geht nichts (gemessen: 1800
  Wörter, keine Dublette).
- Die Zeilenhöhe ist geschätzt (Ascender 0,80, Descender 0,25 der
  Schriftgröße); die Schnitte sind Kandidaten. Floats, mehrspaltiger Satz
  und absolut Positioniertes sind ungemessen, ebenso zwei Zellen einer
  Tabellenzeile auf derselben Grundlinie: sie werden zwei Blöcke.
- Ein farbiger html/body-Hintergrund wird nicht auf jeder Seite wiederholt;
  weiss ist unsichtbar, weil die Seite von sich aus weiss ist.
- Formularfelder fehlen in der Textschicht.
- PDF/UA ist NICHT belegt. Metadaten sind gesetzt, aber es gibt keinen
  XMP-Strom mit pdfuaid:part 1, keinen /RoleMap (unnötig, die Rollen sind
  standardisiert) und keinen fremden Zeugen: veraPDF und Java fehlen.
  Belegt ist "getaggt", nicht "konform".
- Ein Bild mit Alt-Text ist NICHT geprüft; die Probe enthält keins.
- Die Engine ist ein Fremd-Repo unter /root/3rd/engine, per replace
  gepinnt. Bis jetzt ist dort nichts geändert.

## Umgebung, die Zeit kostet

- GOTOOLCHAIN=auto ist Pflicht: die Engine verlangt Go 1.27.4, installiert
  ist 1.25.7.
- busybox grep kennt kein --include; für Suche search_files nutzen.
- .gitignore-Muster immer auf die Wurzel ankern (/html2pdf statt html2pdf);
  ein nacktes Muster trifft auch Verzeichnisse mit gleichem Namen.
- Ein Mark trägt oft einen Textknoten, nicht das Element. textlayer löst ihn
  über elementOf zum nächsten Element auf; ohne das zerfällt jeder Absatz in
  einen Block je Wort.
- Ein Zeilentest nur über die Grundlinie schreibt die Zeile an einer
  Seitengrenze auf beide Seiten; die Unterkante gehört dazu
  (textlayer.Descender). Ohne das: 9 Wörter doppelt im Messlauf.
- Titel und Sprache gibt PageLayout nicht heraus; cmd/html2pdf parst die
  Quelle ein zweites Mal (cmd/html2pdf/meta.go). Der Test auf das
  Klammer-Escaping im Titel steht, weil ein Titel mit Klammern sonst den
  PDF-String vorzeitig beendet.
