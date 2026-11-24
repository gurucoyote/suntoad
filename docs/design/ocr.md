# PDF lesen und OCR: was von ohkr herüberkommt

Stand 2026-11-24. Frage Martins: ohkr/gohkr kann in reinem Go OCR und macht aus
gescannten PDFs PDFs mit Text. Kann das in suntoad aufgehen und gibt es uns die
fehlende OCR?

Entschieden am 2026-11-24 (Martin): ingot ist als Abhängigkeit erlaubt, gohkr
wird vollständig übernommen und ~/ohkr danach nicht mehr gepflegt. Tickets:
Epic `suntoad-2g7` mit `suntoad-2g7.1` bis `.8`. Alles hier ist gemessen, die
Befehle stehen dabei.

## Befund 1: suntoad hat keinen Dokumentleser, aber ein Muster dafür

Gemessen: `st -plain seite.pdf` gibt den Rohbytesalat aus (`%PDF-1.4 ...`).
`browser.Load` kennt genau eine Sonderendung, `.md`.

Die volle Git-Historie dieses Repos (auch die Zeit vor der Umbenennung von
joshua) kennt genau EINEN Eingabefilter: `internal/mdhtml`, gebaut in `c8c726d`
für Ticket suntoad-ihr.13. Er wandelt Markdown in HTML und legt das Ergebnis in
denselben Weg wie eine Webseite - danach wirken h/H, l/L, Tab, Enter und
`:savePdf` unverändert.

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

Karte `testdata/cards/card-01.png` (599x993 px): fünf Blöcke, Ausrichtungen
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
das Testbild `testdata/cards/` und die Modellprüfung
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
                   +- docx:  docxmd  -> Markdown -> mdhtml   (aus akmesh)
                   +- epub:  epubmd  -> Markdown -> mdhtml   (aus akmesh)
                   +- rtf:   rtfmd   -> Markdown -> mdhtml   (aus akmesh)
                   +- pdf:   Textebene -> HTML               (extract)
                              ohne Text -> OCR -> HTML        (gohkrs Kette)

Der PDF-Weg hat zwei Stufen, und die erste ist die wichtigere, weil sie ohne
Modell auskommt:

1. **Textebene lesen** mit `github.com/go-pdfkit/extract` (BSD-3, gleiche Familie
   wie pdfkit): `Text`, `Runs` (Lage und Größe je Stück), `Images`, `Tables`.
   Ein Lauf, dessen Codes nicht lesbar sind, kommt als `Unreadable` zurück -
   damit ist "die Seite sagt nichts" von "die Seite war nicht lesbar"
   unterscheidbar. Aus Läufen und Schriftgrößen wird HTML; Absätze aus der Lage,
   Überschriften aus der Schriftgröße.
2. **OCR**, wenn keine Textebene da ist: die gohkr-Kette liest Blöcke, jeden in
   seiner Drehung, und daraus wird ebenfalls HTML. Kein OCR im Hintergrund und
   ohne Ansage - eine Seite kostet 2 Sekunden bis mehrere Minuten, das muss der
   Nutzer wollen.

Die zweite Ausgabe der OCR bleibt das durchsuchbare PDF (`-pdf out.pdf`): der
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
