# Handoff

Stand 2026-11-19, 15:35. Wer hier weitermacht, braucht diesen Text und das
Repo /root/joshua.

## Woher

Aus dem Startpad gezogen am 2026-11-19, aus dem Prototyp
getaggt-pdf-probe (Startpad-Commit 0f38c69). Die Notiz, die dorthin führte,
liegt weiter in /root/docs/getaggte-pdfs.md; der Plan lebt jetzt hier in
docs/design/tagged-pdf.md.

## Was steht

- cmd/html2pdf baut aus HTML ein getaggtes PDF, mehrseitig, mit klickbaren
  Links (2026-11-19). Schnitte aus textlayer, je Seite ein sheet, danach
  eine /Link-Annotation je Link und Seite mit /URI, /Contents und /OBJR.
  Fünfzehn Tests; Negativfall, Blatt-Regel, Sprachregel und die getaggte
  Annotation per Mutation geprüft.
- Katalog: /Lang aus dem lang-Attribut, /Title aus title (sonst der
  Dateiname), /ViewerPreferences mit /DisplayDocTitle true.
- textlayer: Zeilen in Lesereihenfolge, Blöcke mit Rolle und
  Überschriftsebene, Links mit Ziel, Text und Knoten, Kandidaten für
  Seitenumbrüche. Vier Tests, per Mutation geprüft.
- fetch: eine Sitzung mit Cookie-Jar, Weiterleitungen, GET und Formular-POST,
  dazu die ganze Kette Abruf, Layout, Text. Sechs Tests (joshua-ihr.2),
  gemessen auch am echten Netz.
- Die Zahlen stehen in docs/messungen.md, jede mit ihrem Befehl.

## Nächster Schritt

joshua-ihr.3: die Anzeige. Die Kette Abruf, Layout, Text steht (fetch.Session,
2026-11-19 gemessen: Wikipedia-Artikel als 123 Zeilen, 77 Blöcke, 140 Links).
Offen ist die Frage aus dem Designdokument: eigenes Zeichnen (TUI) oder
zeilenweise Ausgabe mit Nachladen. Für NVDA ist das der wichtigste
Unterschied, und er ist ungemessen - also erst ein kleiner Versuch mit beiden,
an derselben Seite, bevor die Bedienung gebaut wird.

Danach joshua-ihr.4 (Formulare; die Engine hat dafür LiveDocument.Submit, das
muss noch geprüft werden) und joshua-ihr.5 als Abnahme an Google.

Im PDF-Strang liegt als Nächstes joshua-05f.4: veraPDF als fremder Zeuge, per
podman (podman ist da, alpine liegt lokal). Ohne ihn bleibt PDF/UA eine
Behauptung, und bis dahin schreibt das Werkzeug bewusst KEIN pdfuaid:part 1.

Eigenständig: Epic joshua-kpo, ausfüllbare PDF-Formulare (AcroForm). Plan in
docs/design/pdf-forms.md. joshua-kpo.1 ist eine Messung, joshua-kpo.3 eine
Entscheidung, die Martin treffen muss (eigener Writer oder go-pdfkit/forms als
Abhängigkeit); der Writer (.4) hängt an beiden.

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
- PDF/UA ist NICHT belegt. Metadaten und Link-Annotationen sind gesetzt, aber
  es gibt keinen XMP-Strom mit pdfuaid:part 1, keinen /RoleMap (unnötig, die
  Rollen sind standardisiert) und keinen fremden Zeugen: veraPDF und Java
  fehlen. Belegt ist "getaggt", nicht "konform".
- Ein Bild mit Alt-Text ist NICHT geprüft; die Probe enthält keins.
- Link auf ein Sprungziel im selben Dokument (GoTo) ist nicht gebaut;
  engine.Links liefert nur Adressen. Ein Link über eine Seitengrenze ist nur
  im Unit-Test belegt, nicht an einem echten Dokument.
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
  Quelle ein zweites Mal (cmd/html2pdf/meta.go).
- Der Rollen-Test darf nicht jede "/S /X"-Zeichenfolge im PDF zählen: eine
  Link-Annotation trägt "/S /URI" als Aktionstyp. Nur Objekte mit
  "/Type /StructElem" zählen (roles() in main_test.go).
