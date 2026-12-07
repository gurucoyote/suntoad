# PDF lesen und OCR: was von ohkr herüberkommt

Stand 2026-11-24. Frage Martins: ohkr/gohkr kann in reinem Go OCR und macht aus
gescannten PDFs PDFs mit Text. Kann das in suntoad aufgehen und gibt es uns die
fehlende OCR?

Entschieden am 2026-11-24 (Martin): ingot ist als Abhängigkeit erlaubt, gohkr
wird vollständig übernommen und ~/ohkr danach nicht mehr gepflegt. Tickets:
Epic `suntoad-2g7` mit `suntoad-2g7.1` bis `.8`. Alles hier ist gemessen, die
Befehle stehen dabei.

## Befund 1: suntoad hat keinen Dokumentleser, aber ein Muster dafür

Gemessen: `st --plain seite.pdf` gibt den Rohbytesalat aus (`%PDF-1.4 ...`).
`browser.Load` kennt genau eine Sonderendung, `.md`.

Die volle Git-Historie dieses Repos (auch die Zeit vor der Umbenennung von
joshua) kennt genau EINEN Eingabefilter: `internal/mdhtml`, gebaut in `c8c726d`
für Ticket suntoad-ihr.13. Er wandelt Markdown in HTML und legt das Ergebnis in
denselben Weg wie eine Webseite - danach wirken h/H, l/L, Tab, Enter und
`:savePdf` unverändert.

Stand 2026-11-24: PDF (`internal/pdfmd`), EPUB (`internal/epubmd`) und docx
(`internal/docxhtml`, der Leseteil aus notker) sind hier und hängen in
`browser.Load`; RTF fehlt noch (`suntoad-2g7.10`, Plan in
`docs/design/rtf2html.md`).

Die Leser für PDF, docx, EPUB und RTF liegen also NICHT in diesem Repo, sondern
in `/root/akmesh/internal/{pdfmd,docxmd,epubmd,rtfmd,htmlmd,anymd}` (reines Go,
ohne pdftotext und ohne pandoc). vannevar liest PDFs über `pdftotext` und docx
über `pandoc` - das ist der Zustand, den suntoad nicht kopieren soll.

Daraus folgt der Aufbau, den Martin meint: **Leser sind Eingabefilter, die HTML
liefern.** Kein zweiter Anzeigeweg, keine zweite Tastenbelegung.

## Befund 2: gohkr ist kein Prototyp mehr, die Kette läuft

`~/ohkr/gohkr`, Modul `gohkr`, 3.790 Zeilen Go, `CGO_ENABLED=0`, Binary 19,9 MB
statisch. Nachgemessen am 2026-11-24:

    export GOTOOLCHAIN=auto
    cd ~/ohkr/gohkr && go build -o /tmp/gohkr ./cmd/gohkr

Modelle (PP-OCRv6 small, ONNX, von Hugging Face, zusammen 30 MB; tiny wäre ein
Drittel davon):

    det: PaddlePaddle/PP-OCRv6_small_det_onnx  inference.onnx      9,9 MB
    rec: PaddlePaddle/PP-OCRv6_small_rec_onnx  inference.onnx     21,2 MB
    dict: character_dict aus der inference.yml des rec-Repos, 18.708 Zeichen
          (enthält ä ö ü ß)

Damalige Karte (`testdata/cards/card-01.png`, 599x993 px, am 2026-12-07 aus dem
Repo entfernt): fünf Blöcke, Ausrichtungen
0/90/180 Grad richtig, Umlaute richtig, 2,2 s. Ohne Modelle bricht es sauber ab:
`engine: detector: open det_small.onnx: no such file or directory`.

PDF rein, PDF raus (`testdata/pdf/karte-01.pdf`, 200 dpi): 1,9 s je Seite
inklusive Rastern; `pdftotext` findet den Text samt Umlauten, `pdffonts` zeigt
`emb=yes uni=yes`. Das Rastern ist reines Go (`go-pdfkit/reader` + `render`),
poppler ist nur Rückfallweg.

Qualität aus `~/ohkr/docs/messungen.md` (Datum dort): 80 Seiten 94,9
ausgeglichen, zehn Karten 92,2, pdf-inspector-Seiten 94,2; der Rust-Weg (ohkr
mit rusto) liegt auf den pdf-inspector-Seiten bei 96,6. Der Abstand entsteht auf
dichten mehrspaltigen Tabellen, wo der Zuschnitt mehrere leicht verschobene
Blockvarianten desselben Bereichs liefert (24 statt 10 Blöcke auf einer
Preisliste).

## Befund 3: Lizenzen der Fremdmodule

    go list -m -f '{{.Dir}}' <modul>   # dann LICENSE im Modulverzeichnis

    github.com/giraffesyo/ingot     Apache-2.0, mit NOTICE-Datei
    github.com/go-pdf/fpdf          MIT
    github.com/go-pdfkit/reader     BSD-3-Clause
    github.com/go-pdfkit/render     BSD-3-Clause
    github.com/go-pdfkit/extract    BSD-3-Clause (nur im Modul-Cache, nicht geladen)

Apache-2.0 heißt nach AGENTS.md: NOTICE mitliefern, Änderungen kennzeichnen,
Lizenztext weitergeben. Umgesetzt: `NOTICE` nennt ingot mit seiner
Copyright-Zeile, ingot steht unverändert in `go.mod` (Modul-Cache, kein Patch).
`go-pdf/fpdf` kommt NICHT dazu, weil gohkrs `textlayer` nicht übernommen wird.

## Befund 4: wo die Pakete hingehören (übernommen am 2026-11-24)

    gohkr/internal/engine     ingot-Wrapper; ist jetzt suntoad/internal/ocr/engine
    gohkr/internal/cv         Konturen, MinAreaRect, Unclip (nur Standardbibliothek)
    gohkr/internal/imgx       Mat, Resize, Rotate, WarpPerspective
    gohkr/internal/blocks     Blöcke aus Zeilenboxen, Ausrichtung je Block
    gohkr/internal/pdfpage    Seiten zählen und rastern (reader + render)
    gohkr/internal/textlayer  NEIN - fpdf; der Textlayer wird mit pdfkit neu
                              geschrieben

Übertragen sind `engine`, `cv`, `imgx` und `blocks`: reine Rechnung ohne
Projektkenntnis, genau der Zuschnitt, den `nav/` schon hat ("bauen, um es zu
verschieben"). Importpfade sind auf `suntoad/internal/ocr/...` umgeschrieben,
das Testbild (heute zeichnet es `internal/ocrtest` im Test) und die Modellprüfung
(`SUNTOAD_OCR_MODELS`) sind mitgekommen.

Textlayer mit pdfkit statt fpdf: pdfkit kann das Nötige bereits -
`Page.DrawImage`, `Page.SetFont`, `Page.SetRenderMode(3)` (unsichtbar),
`Page.Text` mit ToUnicode und eingebetteter Schrift, `Page.Save/Transform` für
gedrehte Textmatrizen.

## Der Aufbau: eine Filterkette vor die Engine

    Datei/URL  ->  Filter  ->  HTML  ->  engine (DOM, Layout)  ->  Zeilen
                   |
                   +- md:    mdhtml (gebaut, Ticket .ihr.13)
                   +- html:  keiner nötig
                   +- pdf:   pdfmd.HTML   - Strukturbaum, sonst Heuristik  (übernommen)
                              ohne Textebene -> OCR -> HTML                (gohkrs Kette)
                   +- epub:  epubmd.HTML  - die XHTML-Kapitel direkt      (übernommen)
                   +- docx:  internal/docxhtml - Leseteil aus notker        (gebaut, .7)
                   +- rtf:   rtfhtml      - eigener Plan, docs/design/rtf2html.md (offen, .10)

Entschieden am 2026-11-24 (Martin): kein Umweg über Markdown, wo HTML erreichbar
ist. EPUB *ist* XHTML, ein PDF trägt bei uns einen Strukturbaum, und ein
Markdown-Zwischenschritt würde Tabellenkopf, verschachtelte Listen und
Inline-Auszeichnung nur wieder zusammensetzen müssen. Wo nur ein
Markdown-Renderer existiert (docx, rtf), kommt ein zweiter Renderer über
denselben Walker dazu - nicht ein Umweg.

Gemessen 2026-11-24 (Rundlauf, `internal/pdfmd/roundtrip_test.go`): das eigene
getaggte PDF aus `testdata/probe.html` kommt als

    <h1>Kapitel eins</h1>
    <p>Der erste Absatz steht unter der Ueberschrift.</p>
    <h2>Unterkapitel</h2>
    <ul><li>Erster Punkt</li>...</ul>
    <table><thead><tr><th>Name</th><th>Wert</th></tr></thead>...

zurück - also mit denselben Strukturen, die die Seite hatte. Ein Link verliert
dabei sein Ziel (`<a>` fehlt), das ist als `suntoad-2g7.9` notiert.

Der PDF-Weg hat zwei Stufen:

1. **Textebene** (`internal/pdfmd`, Kopie aus akmesh): Strukturbaum, wenn das PDF
   getaggt ist; sonst Text aus den Content-Streams und eine Heuristik. Kein
   Modell nötig.
2. **OCR**, wenn keine Textebene da ist: die gohkr-Kette liest Blöcke, jeden in
   seiner Drehung, und daraus wird ebenfalls HTML. Kein OCR im Hintergrund und
   ohne Ansage - eine Seite kostet 2 Sekunden bis mehrere Minuten, das muss der
   Nutzer wollen.

`github.com/go-pdfkit/extract` bleibt eine Option für ungetaggte PDFs, wo
Positionen und Schriftgrößen gebraucht werden; erst messen, dann entscheiden.

Die zweite Ausgabe der OCR bleibt das durchsuchbare PDF (`--pdf out.pdf`): der
Scan bleibt sichtbar, der Text liegt unsichtbar darunter, wie bei FineReader.

## Grenzen

- OCR-Text trägt Text, Lage und Größe, aber keine Struktur. Aus der
  Schriftgröße lässt sich eine Überschrift raten, mehr nicht; PDF/UA wird für
  OCR-Seiten nicht behauptet.
- Modelle gehören nicht ins Repo (AGENTS.md, "Sicherheit"): Vorgabe
  `$SUNTOAD_STATE_HOME/ocr`, geholt per Befehl mit SHA-256-Prüfung.
- Die Blockbildung ist eine Heuristik über Zeilenhöhe und Nachbarschaft; dichte
  mehrspaltige Seiten liefern verschobene Varianten.
- ingot ist v0.1.1 von einem Autor - dieselbe Reiferisiko-Klasse, die AGENTS.md
  für die Engine benennt. Das ONNX-Format bleibt offen, ein anderer Laufzeitkern
  wäre möglich.

## Reihenfolge (Tickets)

1. `suntoad-2g7.1` OCR-Kern: engine, cv, imgx, blocks plus ingot - erledigt am
   2026-11-24; `go test ./internal/ocr/...` läuft mit Gewichten grün
   (`TestLinesOnCardOne` 0,89 s, `TestOwnPostProcessMatchesIngot` 9 von 9).
2. `suntoad-2g7.2` Modelle: Pfad im Profil, Holbefehl mit Prüfsumme.
3. `suntoad-2g7.3` PDF-Seiten zählen und rastern.
4. `suntoad-2g7.4` Textlayer mit pdfkit.
5. `suntoad-2g7.5` Kommando: Bild oder PDF nach PDF mit Textlayer.
6. `suntoad-2g7.6` Browser liest PDFs (Textebene, Hinweis ohne Text).
7. `suntoad-2g7.7` Dokumentleser aus akmesh als HTML-Filter.
8. `suntoad-2g7.8` Abnahme gegen gohkr, Zahlen in `docs/messungen.md`.

## Der Weg steht (2026-11-24)

    st --fetch-ocr-models                      # einmal, 31 MB, mit Pruefsumme
    stocr scan.png seite.pdf                  # Bild -> PDF mit Textlayer
    stocr --pages 1-3 scan.pdf mit-text.pdf     # PDF ohne Text -> PDF mit Text
    st --plain mit-text.pdf                     # der Browser liest das Ergebnis

Gemessen an `/root/ohkr/gohkr/testdata/pdf/karte-01.pdf` und
`testdata/cards/card-01.png` (beide nicht mehr im Repo): 1 Seite, 5 Bloecke, 10 Zeilen, danach findet
pdftotext den Kartentext samt Umlauten, die Schrift steht
eingebettet mit ToUnicode, und `st --plain` gibt den Text als Seite aus.

## OCR im Lesepfad (2026-11-25, suntoad-o80)

Ein gescanntes PDF ist fuer einen Leser kein Sonderfall mehr. `browser.Load`
liest erst die Textschicht; ist keine da, werden die Seiten gerastert und
erkannt, und die Woerter werden die Seite. Kein Handbefehl, kein zweiter
Anzeigeweg: was herauskommt, ist HTML wie bei jedem anderen Leser.

    st --plain bericht.pdf
    st: the PDF has no text layer, reading its pages
    st: page 1 of 3: 5 block(s) read
    ...

Entscheidungen dabei:

- **Modelle werden geholt, nicht verlangt.** Fehlen sie, laedt `st` sie beim
  ersten Lesen nach (31 MB, einmalig, Fortschritt auf stderr). Wer einen Scan
  oeffnet, will lesen - nicht einen Hinweis auf einen Holbefehl.
- **Statuszeilen auf stderr, eine je Seite.** 1,7 s je Seite sind lang genug,
  dass ein stilles Terminal wie ein Absturz aussieht. Kein Watch-Ticker, nur
  eine Zeile pro Seite (Martins Regel: nichts Dauerhaftes beobachten).
- **Ein Block wird ein Absatz.** Die Zeilen eines Blocks werden mit einem
  Leerzeichen verbunden: die Zeilen sind das Layout, der Absatz ist der Text,
  und umbrechen tut der Browser.
- **Nichts bleibt stillschweigend leer.** Findet auch die Erkennung nichts,
  meldet der Leser "PDF has no text layer, and the pages held nothing to read".

Grenze, die bleibt: hat ein PDF Text auf einer Seite und Scans auf anderen,
wird es als Textdokument gelesen - die leeren Seiten bleiben leer. Die Erkennung
greift nur, wenn das Dokument insgesamt keine Textschicht hat; das ist im Ticket
als offener Punkt benannt, nicht als erledigt ausgegeben.

## Schriften: eingebettet, und bei Bedarf nachgeladen (2026-11-25)

Ein PDF muss seine Schriften mitbringen - anders als eine Webseite, die die
Schriften des Betriebssystems benutzen darf. Tut es das nicht, sieht die Seite
auf jedem Rechner anders aus, und ein Zeichen, das die Ersatzschrift nicht hat,
verschwindet beim Lesen. Deshalb liegt die Schrift im Dokument, nicht beim Host.

Die eingebettete Schrift (Lora) deckt Latein, Griechisch und Kyrillisch. Fuer
alles andere gibt es eine zweite Schrift, und sie wird **erst geholt, wenn eine
Zeile sie braucht**:

- `stocr` reicht eine Funktion an `textpdf` weiter (`Options.Fallback`), die erst
  beim ersten Zeichen ohne Glyphe laeuft.
- Sie holt die Schrift **des Zeichens** (Tabelle in `internal/ocr/models`:
  Noto Sans SC/JP/KR, Arabic, Hebrew, Devanagari, Thai, Georgian, Armenian;
  jede mit Pruefsumme, `.part` + rename) in denselben Ordner wie die
  OCR-Modelle. `st --fetch-ocr-models` fuellt sie nicht mit, und ein Scan
  lateinischer Schrift zahlt sie nie.
- Das PDF bleibt klein, weil pdfkit die Schrift auf die benutzten Zeichen
  schrumpft: 17,8 MB Schrift ergeben 3,4 KB PDF, und `pdftotext` liest `冰`.

### Die Schrift wechselt je Zeichen, nicht je Zeile

Eine Zeile wird dort geteilt, wo die Schrift wechselt: in "Ein Wort 冰 und mehr"
stehen die lateinischen Woerter in Lora und nur das chinesische Zeichen in Noto.
Die Laenge eines Laufs kommt aus den Vorschueben der Schrift selbst
(`AdvanceIndexUnits`), damit der naechste Lauf dort anfaengt, wo der vorige
aufhoert. Eine ganze Zeile umzustellen waere einfacher, aendert aber das Bild
aller Woerter neben der Luecke - und die haben daran keinen Anteil.

Das Aussehen der Seite aendert sich ohnehin nicht: die Textschicht ist unsichtbar
(Zeichenmodus 3), die Seite ist das Bild. Sichtbar wird der Unterschied nur mit
`--visible`, dem Pruefmodus fuer die Platzierung.

### Rechts-nach-links

Arabisch und Hebraeisch werden in **visueller** Reihenfolge gesetzt und der Leser
spiegelt sie zurueck. In logischer Reihenfolge gesetzt kam die Extraktion
verkehrt heraus ("ابحرم" statt "مرحبا") - die Zeichen waren da, aber in falscher
Leserichtung, was fuer einen Screenreader dasselbe ist wie falsch. Belegt fuer
Arabisch und Hebraeisch; die Formung (verbundene Buchstaben) macht pdfkit nicht,
die unsichtbaren Glyphen stehen also einzeln da, der Text ist trotzdem richtig.

Was keine Schrift deckt, meldet `stocr` weiterhin am Ende (suntoad-dkj):
`1 character(s) had no glyph in the font and are not in the text layer: ...`

## Lizenz der Ersatzschriften (geprueft 2026-11-25)

Alle neun sind **SIL Open Font License 1.1**, gelesen aus der Namenstabelle der
Dateien selbst (IDs 0, 13, 14), nicht aus einer Beschreibung:

- Noto Sans SC/JP/KR: "(c) 2014-2021 Adobe (http://www.adobe.com/), with Reserved
  Font Name 'Source'." - die Noto-CJK-Reihe stammt von Adobes Source Han ab.
- Arabic, Hebrew, Devanagari, Thai, Georgian, Armenian: "Copyright ... The Noto
  Project Authors".
- `fsType` ist bei allen 0: Einbetten und Weitergeben ist erlaubt (kein Bit 1).

Pflichten aus der OFL, wenn wir die Dateien weitergeben - und nur dann:

1. Die Copyright-Zeile und der Lizenztext reisen mit der Schrift.
2. Die Schrift allein darf nicht verkauft werden (Beigabe zur Software ist ok).
3. Eine geaenderte Fassung darf den reservierten Namen nicht tragen. Wir aendern
   nichts, also bleibt "Noto" im Namen.
4. Die Schrift bleibt unter der OFL.

Solange wir nichts weitergeben - der Rechner laedt selbst von Google -, entsteht
keine Pflicht. Wir halten sie trotzdem ein, damit ein spaeteres Paket nicht an
einer vergessenen Datei scheitert: `writeFontNotice` schreibt bei jedem
Nachladen `FONT-LICENSES.txt` neben die Schriften, mit Copyright, Lizenzname und
URL aus der Namenstabelle der Schrift. Kein handgetippter Text, also bringt eine
andere Schrift ihre Bedingungen selbst mit.

### Koennten wir sie buendeln?

Ja, rechtlich wie technisch, auf drei Wegen:

- **Als Teil des Programms** (embed): +21,9 MB fuer alle neun (SC allein 17,8),
  Vorteil: funktioniert ohne Netz. Pflicht: OFL-Texte mitliefern.
- **Als eigenes Paket** neben dem Programm: `github.com/go-opentype/fonts`, das
  wir ohnehin schon benutzen, enthaelt alle neun Dateien UND je eine
  `NotoSansXX-OFL.txt` unter `licenses/`. Ein Import, keine neue Abhaengigkeit,
  Lizenzpflicht schon vom Modul mitgebracht (aber beim Ausliefern eines Binaries
  muessen diese Dateien beiliegen).
- **Nachladen wie bisher** (Standard): nichts wird weitergegeben, keine Pflicht,
  das Programm bleibt klein, das erste Zeichen einer neuen Schrift kostet einen
  Download.

Empfehlung: Nachladen als Standard, und fuer Maschinen ohne Netz ein Paket bauen,
das die Dateien aus `go-opentype/fonts` einbettet - dieselben Bytes, dieselbe
Lizenz, nur eine Entscheidung ueber die Groesse.

## Lesen, wenn es gebraucht wird - mit Vorwarnung und Cache (2026-11-25, suntoad-ehc)

Drei Aenderungen an dem, was oben steht, nach Martins Entscheidung am 25.11.:

**Seitenweise.** Beim Oeffnen werden `FirstPages` (2) Seiten gelesen, nicht das
ganze Dokument; `Page.More` liest auf Taste `r` die naechsten `NextPages` (5)
und legt die Seite neu aus. Bis dahin steht am Ende der Seite: "pages 3 to 12 of
12 are not read yet: press r to read them". Ein 300-Seiten-Scan kostet beim
Oeffnen also zwei Seiten, nicht sieben Minuten.

Begruendung: OCR ist teuer (gemessen 1,7 s je Seite, 80 Seiten = 137 s). Nur das
zu lesen, was angezeigt wird, ist die einzige Variante, die bei grossen Scans
nicht in eine stumme Sitzung laeuft.

**Vorwarnung.** Vor der ersten wirklich zu lesenden Seite eine Statuszeile:
"this PDF is a scan without a text layer: reading it needs OCR, about 2 minutes
for 71 page(s)". Die Schaetzung kommt aus der gemessenen Zeit je Seite
(`secPerPage`), nicht aus einer Vermutung. Danach je Seite eine Zeile mit dem
Stand. Kommt die Seite aus dem Cache, kommt keine Warnung - es gibt nichts zu
warten.

**Cache.** Jede gelesene Seite liegt als JSON im Profilordner (`ocr-cache/`),
Schluessel: SHA-256 der Dokumentbytes + Seitenzahl + dpi. Ein anderes Dokument
oder eine andere Aufloesung ist ein anderer Schluessel, ein veraendertes PDF
also kein alter Text. Abschalten nur ausdruecklich: `st --ocr-cache=false`. Ein
Cache-Treffer braucht die OCR-Modelle nicht einmal zu laden.

Gemessen am Blatt `scan.pdf`: erster Lauf "5 block(s) read", zweiter Lauf
"5 block(s) from the cache", ohne Warnung und ohne Modellstart.

## Text in Bildern, auf Anfrage (2026-11-25, suntoad-rnj)

Ein Bild kann die Woerter der Seite tragen - ein Foto eines Schildes, ein
Diagramm, ein Screenshot. Ein Screenreader findet dort nichts, oder nur das
alt-Attribut, das jemand geschrieben hat.

Taste `o` liest das Bild der aktuellen Zeile: `browser.PictureText` holt die
Bytes (URL ueber die Sitzung, Datei von der Platte), decodiert sie, erkennt die
Bloecke und gibt HTML-Absaetze zurueck; `browser.TextPage` legt daraus eine
eigene Seite, `B` fuehrt zurueck.

Entscheidungen:

- **Nicht automatisch.** Eine Seite mit zwanzig Bildern wuerde zwanzig Bilder
  lesen, die niemand angefordert hat, fuer je ein bis zwei Sekunden. Die Taste
  gehoert dem Leser.
- **Erst decodieren, dann Modelle.** Wer eine Datei oeffnet, die kein Bild ist,
  bekommt die Meldung sofort, nicht nach dem Laden von 31 MB Modellen.
- **Gecacht wie eine Seite.** Schluessel sind die Bytes des Bildes selbst, also
  dasselbe Bild beim zweiten Mal ohne Rechenzeit.
- Grenze: nur Raster (PNG/JPEG/GIF). Ein Canvas ohne Rasterweg bleibt leer, wie
  im Browser ohne Screenshot.

Damit ist OCR an drei Stellen erreichbar: beim Lesen eines gescannten PDFs
(automatisch, seitenweise), beim Nachlesen weiterer Seiten (`r`), und fuer ein
einzelnes Bild (`o`).

