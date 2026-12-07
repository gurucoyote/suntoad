# Handoff-Archiv: die Chronik bis 2026-12-05

Das ist der alte HANDOFF.md, am 2026-12-07 unverändert hierher verschoben, als
der laufende Handoff auf einen lesbaren Stand gekürzt wurde. Er bleibt als
Geschichte stehen: jede Station mit Datum, Beleg und dem, was damals offen war.
Der aktuelle Stand steht in ../HANDOFF.md.

Alte Einträge nennen teils noch deutsche Befehlsnamen (:display artikel,
:sitzungen, :teilen) und die Einstrich-Flagform (-ai). Das ist so gelaufen und
wird hier nicht nachträglich geglättet.

# Handoff

Stand 2026-11-22, 17:40. Wer hier weitermacht, braucht diesen Text und das
Repo /root/suntoad.

## Stand 2026-11-24, 20:30: Dokumentleser und OCR-Kern

Fertig und belegt (Commits 82cc71c bis d453872):

- OCR-Kern aus ohkr übernommen: `internal/ocr/{engine,cv,imgx,blocks}`, dazu
  `github.com/giraffesyo/ingot v0.1.1` als dritte Abhängigkeit (Apache-2.0,
  NOTICE liegt im Repo, AGENTS.md nennt die Pflichten). Tests laufen nur mit
  `SUNTOAD_OCR_MODELS`, sonst Skip.
- PDF, EPUB und DOCX gehen als HTML durch dieselbe Engine wie eine Webseite:
  `internal/pdfmd` (Strukturbaum, jetzt auch Linkziele über /OBJR und /URI),
  `internal/epubmd` (XHTML-Kapitel), `internal/docxhtml` (Leseteil aus notker,
  Bearbeitungsbefehle entfernt). Die Anbindung ist `internal/browser/docformat.go`
  plus die drei Zweige in `browser.Load`; `fetch.Session.GetRaw` holt Bytes,
  ohne sie als Seite zu lesen.
- Belegt mit leerem PATH (kein pandoc, kein pdftotext): `st -plain` auf docx,
  pdf und epub gibt Überschriften, Listen und Text; eine PDF ohne Textebene
  meldet das im Klartext.

Entschieden, aber nicht gebaut:

- RTF bekommt einen eigenen HTML-Renderer; Plan in `docs/design/rtf2html.md`,
  Ticket `suntoad-2g7.10`. Rückfluss nach akmesh ist Bedingung, Träger
  `acmesh-crc9` (Parser gehört akmesh, HTML-Renderer suntoad).
- OCR-Kette als Tickets: `.2` Modelle holen, `.4` Textlayer mit pdfkit, `.3`
  Rastern, `.5` Kommando, `.8` Abnahme.

Nächster Schritt: `suntoad-2g7.8` (Abnahme gegen gohkr messen),
`2g7.10` (rtf2html) und der Renderer-Epic `suntoad-6ao`.

## Stand 2026-11-24, 23:59: der OCR-Weg steht

    st -fetch-ocr-models          # einmal, 31 MB, Prüfsummen im Repo
    stocr scan.png seite.pdf      # Bild -> PDF mit Textlayer
    stocr -pages 1-3 scan.pdf mit-text.pdf
    st -plain mit-text.pdf        # der Browser liest das Ergebnis

Fertig und belegt: `.2` Modelle (`internal/ocr/models`), `.4` Textlayer
(`internal/ocr/textpdf`, mehrseitig), `.3` Rasterer (`internal/ocr/pdfpage`,
reines Go, 0,45 s je Blatt bei 300 dpi, 99,7 Prozent Übereinstimmung mit
poppler), `.5` Kommando (`cmd/stocr`). Belegt an card-01.png und an einem
gescannten PDF: pdftotext findet die Zeilen samt Umlauten, pdffonts zeigt die
Schrift eingebettet mit ToUnicode, `st -plain` liest das Ergebnis als Seite.

Offen im Epic: `.8` Abnahme gegen gohkr, `.10` RTF als HTML.

Lehren aus dem docx-Teil, die Zeit kosteten:

- notkers HTML-Renderer lässt sich nicht als einzelne Datei holen; das
  Leser-Modell steckt in doc.go, read.go, xml.go, style.go, numbering.go.
  Kopieren, dann die CLI- und Speicherfunktionen per AST entfernen
  (`go/ast` + `go/printer`, ein Wegwerf-Werkzeug reicht). Klammenzählen per
  Skript scheitert an Runen-Literalen.
- Ein DOCX-Fixture ohne `word/styles.xml` ergibt keine Überschrift: die Stufe
  kommt aus dem Stilnamen, nicht aus der ID (`Heading1` allein reicht nicht).


## Umbenannt: joshua -> suntoad (2026-11-22)

Martin hat das Projekt umbenannt. Was jetzt gilt:

- Modul `suntoad`, alle Importpfade `suntoad/...`.
- `cmd/joshua` heißt `cmd/st`; das Binary heißt `st` (verkürzt, Martins
  Entscheidung), nicht `suntoad`.
- Profil: `profile.AppName` ist `suntoad`, die Umgebungsvariable heißt
  `SUNTOAD_STATE_HOME`. Das Profil liegt damit unter
  `~/.local/state/suntoad/<name>/`. Der alte Stand aus
  `~/.local/state/joshua/` (Verlauf, leere Cookies, imgsave) wurde von Hand
  übernommen und das alte Verzeichnis in `joshua.bak` umbenannt; `st` liest und
  schreibt seitdem dort (nachgeprüft: fünf Einträge im Verlauf nach einem Lauf).
- Tickets: Präfix `suntoad`, alle 58 offenen/geschlossenen IDs umbenannt
  (`bd rename-prefix suntoad-`), auch in den Beschreibungen.
- Doku, Skripte und Kommentare tragen den neuen Namen; Messungen von vor der
  Umbenennung nennen in `docs/messungen.md` jetzt ebenfalls die neuen Pfade
  und das Binary `st`.

Zwei Eigenheiten von bd, die dabei Zeit kosteten:

- Ein Import brach mit "sqlite3: database is locked" ab, weil vier
  Tombstone-Tickets (suntoad-6ao.1 bis .4) als "Umbenennung" erkannt wurden.
  Lösung: `beads.db` aus dem JSONL neu bauen (`rm .beads/beads.db*`, dann
  `bd import -i .beads/issues.jsonl --no-daemon`), danach umbenennen. Sicherung
  des alten Stands lag unter /tmp/bdsave.
- `bd export` setzt die Datenbank auf "out of sync"; ein
  `bd sync --import-only --no-daemon` danach räumt das auf. Vor `bd list` also
  erst synchronisieren.

Der Gate-Lauf nach der Umbenennung war grün: gofmt leer, `go build ./...`,
`go vet ./...`, `go test ./...` (alle Pakete ok), `st -plain` auf
testdata/probe.html gibt wie vorher den Text.

## Stand 2026-11-21 (später)

- PDF/UA-1 ist eine Option (`-ua`) und besteht veraPDF für Probe, Figur,
  Überschriften- und Sprachprobe sowie eine echte Wikipedia-Seite, wenn
  `--normalize-headings` und `--normalize-lang` mitlaufen. Zeuge ist der
  veraPDF-Container, Aufruf in `scripts/verify-ua.sh` (`--user 0:0`, das Image
  kann /root nicht durchqueren).
- Formulare (Epic suntoad-kpo): entschieden ist Weg A, ein eigener Writer.
  pdfkit v0.21.0 ist dafür gepatcht (`docs/design/patches/`, anwenden mit
  `scripts/apply-pdfkit-patch.sh`, sonst fehlt `pdfkit.NewRawDict`): Rohobjekte,
  Katalog-Haken, Seiten-Annotation mit /P, Referenzauflösung, Rolle Form. Ein
  Programm außerhalb des Repos beweist es, go-pdfkit/forms liest das Feld
  zurück.
- kpo.2 ist fertig: `textlayer.Field`/`Fields` mit Art, Name, Label, Wert,
  Rechteck; der Browser nutzt dieselbe Sammlung. Der Live-Lauf für die Rechtecke
  sitzt auf einer eigenen Kopie der Seite, der Layout-Pfad des PDF ist
  unverändert (ein Layout ohne Skripte verlor ein Bild, eines mit Skripten
  zeichnete es doppelt). Offen und als suntoad-0u7 notiert: Seiten, deren Inhalt
  aus externen Skripten kommt, bleiben leer, weil der PDF-Bau von einer Datei
  ausgeht.
- kpo.4 (Stufe 1) ist fertig: aus einem HTML-Formular wird ein ausfüllbares
  PDF (/AcroForm, Feld und Widget in einem Objekt, /TU mit dem Label, Kästchen
  mit beiden Darstellungen, Form-Tag mit /OBJR und ParentTree). forms.Read liest
  Namen, Arten und Werte zurück; veraPDF bemängelt nur noch die Schriften im
  /DR (7.21.4.1-1, 7.21.7-1) - das ist Stufe 2, suntoad-cfa. Epic suntoad-kpo
  geschlossen.
- 0u7 ist fertig: `-url <adresse>` baut aus einer Adresse, das Layout läuft
  gegen die echte Adresse, damit Skripte und Bilder über http kommen. Von einer
  Datei bleibt es, wie es war: dort erreicht die Engine nichts, was sie nachladen
  müsste. Offen bleibt, dass die hydratisierte App-Seite bei uns dünner ist als
  der Serverstand (vuejs.org 139 gegen 293 Wörter) - eine Frage an die
  Engine-Treue, in docs/messungen.md notiert.
- cfa ist fertig: jedes Feld zeichnet sich selbst (/AP), die Schrift ist
  eingebettet (Lora, /FontFile2, /Widths, eigene /ToUnicode-Abbildung),
  Kästchen kommen mit beiden Zuständen, das Häkchen sind zwei Striche.
  Formularseite besteht PDF/UA-1, verify-ua.sh prüft fünf Dokumente. Damit ist
  die Formulararbeit abgeschlossen; offen bleibt nur, was die Seite mitbringt
  (kein lang -> Sprache unbestimmt, an lite.duckduckgo.com gemessen).
- Die Sprachleiter ist gebaut (lang, meta, Content-Language, --lang), und ohne
  bekannte Sprache wird PDF/UA nicht mehr behauptet. An DDG gemessen: mit
  --lang de bleibt von sechs Regeln eine (Tabellenstruktur), alle fünf
  Sprachregeln sind weg. Eine Heuristik auf dem Text ist bewusst nicht gebaut -
  als Ticket notiert, mit Messplan.
- Nächster Schritt: suntoad-cp4 (Text zerfällt in Ein-Wort-Zeilen, Messzahlen im
  Ticket), danach die Sprach-Heuristik oder das Renderer-Epic suntoad-6ao.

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
  dazu die ganze Kette Abruf, Layout, Text. Sechs Tests (suntoad-ihr.2),
  gemessen auch am echten Netz.
- cmd/st: der Browser. Anzeige aus dem vannevar-Code (internal/viewer,
  tcell), Bedienung wie w3m (j k, Leertaste b, g G, Tab, Enter, B F, / n N, q),
  -plain für die Ausgabe ohne Bildschirm. In tmux mit Tasten geprüft; drei
  Tests in internal/browser (suntoad-ihr.3).
- Formulare (suntoad-ihr.4): Felder kommen aus LiveDocument.Elements(), weil
  der Paint-Strom sie nicht kennt; jede Feldzeile steht unter ihrem Label,
  Enter öffnet den Editor und schickt ab, S schickt ohne Editor ab, GET und
  POST über fetch. Ende zu Ende in tmux gegen einen lokalen Server geprüft;
  drei Tests, Mutation bei den versteckten Feldern rot.
- Die Zahlen stehen in docs/messungen.md, jede mit ihrem Befehl.

## Nächster Schritt

suntoad-ihr.5: die Abnahme an einer Suchmaschine - Suche abschicken, Liste lesen, Treffer
öffnen, zurück, zweiter Treffer. Alles dafür ist gebaut; ob Google mitspielt
(JavaScript, Einwilligungsseite, Bot-Prüfung), ist offen und ist genau der
Punkt dieses Tickets. Wenn Google sperrt: DuckDuckGo-Lite oder Bing als
Ausweichziel festhalten, ohne das Ziel zu verwandeln.

Offen und benannt, nicht gebaut: die Spaltenbreite ist geschaetzt (8 Geraete-
pixel je Spalte, gemessen werden muss sie an einem echten Terminal); ein Link
ueber zwei Zeilen erscheint zweimal; Links ohne Text (Bilder) fehlen; der
Verlauf lebt nur im Speicher.

Im PDF-Strang liegt als Nächstes suntoad-05f.4: veraPDF als fremder Zeuge, per
podman (podman ist da, alpine liegt lokal). Ohne ihn bleibt PDF/UA eine
Behauptung, und bis dahin schreibt das Werkzeug bewusst KEIN pdfuaid:part 1.

Eigenständig: Epic suntoad-kpo, ausfüllbare PDF-Formulare (AcroForm). Plan in
docs/design/pdf-forms.md. suntoad-kpo.1 ist eine Messung, suntoad-kpo.3 eine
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

- Neue Abhaengigkeiten seit 2026-11-19: tcell/v2 v2.9.0, go-runewidth,
  x/term (aus dem vannevar-Code). Alle drei kamen mit dem Kopieren; Martin
  hat das Kopieren erlaubt, die Abhaengigkeiten sind damit mitgekommen.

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

## Stand 2026-11-25, 13:40: pdfkit nachgezogen, cp4 bewusst offen

Fertig und belegt:

- pdfkit von v0.21.0 auf v0.26.0. Der AcroForm-Patch liegt neu als
  `docs/design/patches/pdfkit-0.26.0-raw-objects.patch` (gleicher Inhalt, gegen
  v0.26.0 neu geschnitten, zehn Hunks auf vier Dateien), der alte ist weg,
  `scripts/apply-pdfkit-patch.sh` kennt nur noch 0.26.0. `--check` meldet
  "already applied", der Build laeuft, das Tagging und die Formulare sind im
  Test gruen.
- Der Patch bleibt noetig: pdfkits neues `form.go` ist ein Form-XObject (eine
  eingebettete Seite), kein AcroForm. Es ueberschneidet sich nicht mit unserem
  Patch.
- Engine-Fehler wortweiser Umbruch: benannt in `docs/design/engine-linewrap.md`,
  Tickets `suntoad-c2u` und `suntoad-cp4`. Upstream v0.49.0 bringt dazu nichts
  (vier Commits, alle Doku, goja und WebGPU-Tests).

Entschieden, aber nicht gebaut: cp4 selbst. Martin am 2026-11-25: "den cp4
fehler bei uns dokumentieren, wir fixen das erst mal nicht". Kein Umbruch von
Hand im Browser, weil eine solche Regel Listen aus einwortigen Links zu Saetzen
zusammenziehen kann. Die Messung
(`SUNTOAD_MEASURE_URL=https://vuejs.org/ go test ./internal/browser -run LineShape -v`,
am 25.11. 41 Prozent Ein-Wort-Zeilen) ist der Stand, an dem ein spaeterer Fix
gemessen wird.

Naechster Schritt: offen ist der Bildzweig des RTF-Lesers (Stufe 6), der
Glyphenfall `suntoad-dkj`, und die Epics `suntoad-ihr` und `suntoad-6ao`.

## Stand 2026-11-25, 14:20: Umwandlung unter st, OCR im Lesepfad

Fertig und belegt (Commits 28c071f und 1bcab11):

- `st any2html`, `st any2pdf`, `st any2md` (Epic suntoad-b23, alle Kinder zu).
  Eingabeformat an den Bytes (`internal/docread`), Flags vor oder hinter dem
  Dateinamen, Doku in `docs/design/convert-commands.md`.
- any2md ist die eigentliche Arbeit davon: ein Schreiber statt vier, weil alle
  Leser HTML geben - `internal/htmlmd` aus akmesh uebernommen.
- OCR im Lesepfad (suntoad-o80): ein gescanntes PDF wird gelesen statt gemeldet,
  Modelle werden beim ersten Lesen geholt, eine Statuszeile je Seite.

Offen, benannt: gemischte PDFs (Textseiten plus Scans) werden als Textdokument
gelesen; der aus einem PDF gelesene Text traegt die Kolumnentitel mit; Bilder
gehen nur bei any2html mit.

Naechster Schritt: nichts davon ist Pflicht. Die naechsten Kandidaten sind der
Bildzweig des RTF-Lesers (Stufe 6 in docs/design/rtf2html.md), `suntoad-dkj`
(Glyphen), `suntoad-2l0` (Sprachschaetzung) und die Epics suntoad-ihr und
suntoad-6ao.


## Stand 2026-11-25, 17:30: Go-Modernisierung, toter Code, Binary im Wurzelverzeichnis

Fertig und belegt (Commits 2c6da35, 154f092, 1d0f453):

- `go fix` in zwei Durchläufen bis zum Leerlauf: strings.Cut, slices.Backward,
  `for range n`, maps.Copy, SplitSeq, eingebaute min/max, any, errors.AsType.
  Eine Stelle von Hand: `storedCookie.Expires` nutzt `omitzero` statt des von
  go fix gestrichenen omitempty, damit das Cookie-Dateiformat gleich bleibt
  (TestJarRoundTrip deckt den Sitzungscookie ab).
- staticcheck ist leer. Es fand 818 Zeilen toten Portcode aus notker in
  `internal/docxhtml` (Bearbeitungsbefehle, Adressparser, JSON-Ausgabe) - das
  Paket ist von 2366 auf 1208 Zeilen geschrumpft, `style.go`, `errors.go` und
  `helpers.go` sind weg. Dazu drei Fehlertexte klein und englisch (ST1005),
  zwei ungenutzte Zuweisungen (SA4006).
- `scripts/build.sh` legt `st`, `html2pdf` und `stocr` ins Wurzelverzeichnis
  (gitignoriert, AGENTS.md-Abschnitt "Lauffähiges Binary im
  Wurzelverzeichnis"). `scripts/install.sh` baut und installiert in den PATH,
  warnt wenn das Ziel nicht im PATH steht; belegt an einem Testverzeichnis.
- govulncheck: keine erreichte Schwachstelle.

Prüfkette am Ende: gofmt -l leer, build, vet, test ./... grün (25 Pakete ok),
staticcheck leer, govulncheck leer.

Entschieden, nicht gebaut: Ticket `suntoad-re5` nennt die Einstiegspunkte ohne
eigene Tests (cmd/st/commands.go und docxhtml.HTML zuerst).

Nächster Schritt: unverändert die Kandidaten von 14:20 (RTF-Bildzweig,
suntoad-dkj, suntoad-2l0, Epics ihr/6ao) - der Aufräumschritt hat daran
nichts verschoben.

## Stand 2026-11-25, 17:45: Testabdeckung der Einstiegspunkte (suntoad-re5)

Fertig und belegt (Commit c6a5c6a), jeder Test mit Rotbeweis per Sabotage:

- cmd/html2pdf hatte null Tests: jetzt durch `run()` - Exit 2 bei falscher
  Flagge, Exit 1 bei fehlender Datei (kein PDF entsteht), `-tag=false` schreibt
  wirklich keinen Strukturbaum, der Standardlauf einen, und der Text der mit
  `-file` genannten Datei steht im PDF (zurückgelesen über `pdfmd.HTML`, nicht
  per Byte-Suche im gepackten Strom).
- internal/docxhtml: eigener Test des Lesers aus einem selbst gebauten ZIP
  (h2 bleibt h2, bold wird strong, erste Tabellenzeile thead/th), Fehler bei
  fehlendem `word/document.xml`, kein Panik auf Müll.
- internal/ui/width: 100 Prozent - Breite heißt Spalten, `TrimToWidth` halbiert
  kein breites Zeichen, `PadOrTrim` füllt auf genau maxWidth.
- internal/viewer/document.go: Umbruch am Wort, ein Link bleibt eine eigene
  Zeile, der Zeilen-Cache hängt an der Breite.
- Reparatur, die ein Test aufdeckte: `:savePdf` ohne Namen nahm den Titel als
  Dateinamen; ein Titel wie "TCP/IP" legte die Datei in einem Unterverzeichnis
  ab. `safeFileName` ersetzt jetzt die Zeichen, die ein Dateisystem verweigert.

Coverage als Anzeige, nicht als Sicherheit: width 100, viewer 9,7, docxhtml
53,4, html2pdf 73,7, cmd/st 12,4 Prozent.

Offen und als Ticket `suntoad-el4` benannt: die Bildschirmschicht
(cmd/st/main.go, internal/viewer/viewer.go) braucht tmux plus capture-pane,
keinen Unit-Test. Kandidaten dort: die `:save*`-Befehle mit `cmp` gegen die
ausgelieferte Datei, die Sprungtasten und `:display`.

Prüfkette: gofmt leer, build, vet, test ./... grün (29 Pakete, jetzt alle mit
Tests), staticcheck leer.

## Stand 2026-11-25, 17:40: Laden lesbar und abbrechbar (Commit d2947be)

Gemeldet: keine Fortschrittsanzeige, q/Ctrl+C brechen das Laden nicht ab,
Beenden dauert lange. Zwei Ursachen, zwei Behebungen:

- Das Binary im PATH war veraltet: `st` -> /usr/local/bin/st -> /root/bin/st,
  gebaut 16:22, also vor suntoad-3yu. /root/bin/st ist jetzt ein SYMLINK auf
  /root/suntoad/st, ein alter Einzelbau unter /tmp/st ist gelöscht. Der
  Projektbau zeigt die Fortschrittszeilen seit jeher ("loading ...", "laying
  out the page ...", "ready in 10.5 s: 257 lines"). Regel im Skill
  suntoad-development: erst `command -v st && ls -l`, dann dem Code glauben.
- Der Abbruch fehlte wirklich: `run()` lud im Hauptstrang, Tasten wurden erst
  danach gelesen. Jetzt liest `pump` als EINZIGER die Tasten und legt sie in
  `a.events`; `load()` lässt Holen und Satz in einer Goroutine laufen und wartet
  auf Ergebnis, Fortschrittszeile oder Tastendruck. q, Q (neu) und Ctrl+C
  verwerfen das Warten und beenden sofort; das Laden wird nicht abgewartet, weil
  der Engine-Satz keinen Halteschalter hat. Fortschritt läuft über einen Kanal,
  der Bildschirm gehört einer Goroutine; `pump` schließt den Kanal, damit
  niemand an einem toten Terminal hängt. Die Statuszeile sagt während des
  Ladens "q bricht ab".

Belegt in tmux gegen den PATH-Befehl: Fortschrittszeile nach 2 s sichtbar, q
beendet in 0 ms (vorher erst nach dem Satz), Q und Ctrl+C ebenso, Durchlauf
ohne Abbruch liefert "ready in 9.5 s: 257 lines" und q schließt sauber.

Prüfkette: gofmt leer, build, vet, test ./... grün (29 Pakete), staticcheck
leer, `go test -race ./cmd/st` grün (neue Goroutine plus Kanal).

Offen: suntoad-el4 bleibt für die übrige Bildschirmschicht (:save* mit cmp
gegen die ausgelieferte Datei, Sprungtasten, :display).

## Stand 2026-11-25, 18:40: Anzeige-Prüfung, Inlining-Messung, PDF-Leser

Anzeige-Tickets (suntoad-el4 geschlossen), in tmux gegen den PATH-Befehl:

- Speichern belegt: `:saveHtml` byte-identisch zur ausgelieferten Datei (cmp
  gegen curl), `:savePdf` getaggt (%PDF-1.7, /StructTreeRoot), `:saveDocx`
  13 Teile mit word/document.xml, `:saveEpub` 11 Teile, mimetype als erster,
  unkomprimierter Eintrag.
- Sprungtasten belegt: gg/h/H/l/L/e/E/G landen auf den erwarteten Zeilen, die
  Meldungen ("keine weitere Überschrift", "kein früheres Feld") stimmen,
  Tab zeigt das Linkziel, Enter öffnet.
- `:display md|html|read` wechselt, die Suche folgt dem Schirm (`<h1` in der
  Quelltextsicht gefunden, in der Leseansicht "nicht gefunden").

Zwei Fehler dabei gefunden und behoben (0cc03c1): der Zeitgeber galt für die
ganze Sitzung, sodass nach einer Minute jeder Verweis mit "context deadline
exceeded" scheiterte - jetzt hat jeder Vorgang seine eigene Frist. Und `st` im
PATH war eine Kopie von 17:44 statt der Projektbau; /usr/local/bin/st und
/root/bin/st zeigen jetzt auf /root/suntoad/st.

Inlining-Messung (docs/messungen.md): Standard 3,20 s Median, ohne Inlining
3,80 s, mit PGO 4,30 s (Streuung größer als der Unterschied). Kein Flag
übernommen; die Zeit liegt im Satz der Engine.

PDF-Leser (414f277), gemeldet von Martin an cnc.pdf ("no pages found"):
zwei Fehler - Objekt-Streams wurden ungefiltert gelesen, und Unicode-Paare ohne
Leerzeichen ("<01><0041>") wurden nicht erkannt, was Steuerzeichen statt Text
ergab. Jetzt 484 Seiten, 10365 Zeilen in 3,4 s, lesbar. Beide mit Test und
Rotbeweis.

Offen und benannt: `suntoad-a6g` (im getaggten PDF steht das Formularfeld im
Strukturbaum vor dem Text), `suntoad-qmf` (Trennstrich am Zeilenende wird mit
Leerzeichen verbunden: "Wey- odi"), `suntoad-c2u` (minimales Beispiel für den
Engine-Bericht fehlt weiterhin).

Prüfkette: gofmt leer, build, vet, test ./... grün (29 Pakete), staticcheck
leer.

## Stand 2026-11-25, 20:05: RTF-Parser aus akmesh übernommen (suntoad-ahy zu)

parse.go ist neu aus akmesh/internal/rtfmd kopiert (akmesh 6cee189,
acmesh-crc9), der HTML-Schreiber blieb unverändert. Damit sind die vier Fehler
weg: leere dritte Zelle (jetzt schließt nur \cell), Tabelle am Dokumentende
(jetzt an ihrer Stelle), \ucN-Ersatzzeichen im Textlauf, verlorener Zelltext
bei Absatzende in einer Zelle. Die Liste trägt ihr Merkmal jetzt bis zum
Absatz.

Belegt an /root/.hermes/cache/scratch/tab.rtf mit st any2html, vorher und
nachher im Commit-Text; neuer Test TestTableStaysWhereItIs mit Rotbeweis gegen
den alten Parser. Neun bestehende Tests bleiben grün, go fix sauber,
staticcheck leer nach Entfernen des ungenutzten Felds cellStart (steht in
akmesh genauso ungenutzt - ein Kandidat für den Rückfluss dorthin).

Prüfkette: build, vet, test ./... grün (29 Pakete), gofmt leer.

## Stand 2026-11-25, 20:45: UI-Ausbau aus vannevar beschlossen, Eingabezeile gebaut

Martins Entscheidung (20:28): alles aus /root/vannevar nach suntoad, was
suntoad nicht schon besser hat - auch der Editor. Danach die Frage, ob
Leser/Schreiber von der UI getrennt werden. Entwurf und Reihenfolge:
`docs/design/ui-aus-vannevar.md`. Epic `suntoad-5ah` mit `.1` bis `.11`,
Stufe 2 als `suntoad-dsj` (hängt an der Abnahme `.10`).

Fertig und belegt (Commits 2fa3b72, 8e65e06):

- `suntoad-5ah.1`: `internal/ui/{input,prompt,wordbreak}` aus vannevar
  übernommen, die eigenen Prompt-Schleifen in cmd/st ersetzt. In tmux belegt
  an testdata/probe.html: `/Absatz` sucht, `/` + Pfeil hoch holt `Absatz`,
  `:re` + Tab ergibt `: reload`, Ctrl-W löscht ein Wort; testdata/form.html:
  das Feld öffnet mit `Terminalemulator` vorbelegt. Zwei Änderungen gegen
  vannevar: `SetValue` (Vorbelegung) und Ctrl-C bricht ab, statt ein `c` zu
  tippen.
- Nicht übernommen, mit Grund im Entwurf: Loader (pandoc/pdftotext),
  ExtractURL-Raten, Verlauf nach Adresse.

Offene Entscheidung im Ticket `.11` (nur Martin): vannevar stilllegen oder als
Datei-Betrachter behalten, wenn st dessen Funktionen hat.

Nächster Schritt: `suntoad-5ah.2` (keymap-Dispatcher: Sequenzen,
Zählpräfixe, Esc setzt zurück), danach `.3` (shell, Ctrl-Z, `:sl`).

Was man nicht annehmen darf:

- vannevar bleibt bis zur Abnahme die Quelle des Verhaltens. Was dort
  geändert wird, wandert NICHT automatisch nach st; beide Bäume können
  auseinanderlaufen, und die Viewer-Kopien tun es schon (drei Stellen).
- Der Editor hängt an `.7` (Rohzeilen): suntoad hat keine Rohzeilen eines
  Dokuments, nur Quelltext und ausgelegte Zeilen. Ohne `.7` kein `.8`.
- Ein neuer `:`-Befehl braucht jetzt fünf Stellen: `command()`, `helpPage()`,
  die saveName-Umgebung, `commandNames` für die Tab-Vervollständigung und -
  wenn er auf der Cursorzeile arbeitet - `a.view.CursorRow`.

Prüfkette: gofmt leer, build, vet, test ./... grün (32 Pakete),
`scripts/build.sh` gelaufen (st, html2pdf, stocr im Wurzelverzeichnis).

## Stand 2026-11-25, 20:52: Tastentabelle, Fortschrittsmeldungen, Ziffern-Entscheidung

Fertig und belegt (Commit 9e0fe69):

- `suntoad-5ah.2`: `keymap/` aus vannevar übernommen (key, keymap, dispatch,
  Tests), `cmd/st/keys.go` ist die eine Tabelle aller Tasten der Lesesicht.
  gg und dd sind Sequenzen, Esc verwirft die offene Sequenz, q/Q/Ctrl-C setzen
  ein quit-Flag; `pendingG`/`pendingD` sind weg, `dropVisit` nimmt keinen
  zweiten Parameter mehr. Tests in `cmd/st/keys_test.go`: gg, Esc, dd auf
  fremder Seite, Stufen 1 und 2 samt Rückwärts, quit, unbelegte Taste.
  In tmux belegt: 2 springt auf Stufe 2, H zurück, g sagt an, gg an den
  Anfang, G ans Ende, d auf einer Webseite sagt "dd löscht nur im Verlauf",
  dd löscht im Verlauf, Esc verwirft ein offenes g.
- `suntoad-1ib` (neu, gefunden und behoben): die erste Zeile der Verlaufsseite
  zeigte "(ohnerTitel)infile" statt "(ohne Titel)  file", sobald zwei Einträge
  im Verlauf standen. Das Binary von 8e65e06 zeigte es auch, es war also kein
  Rückschritt des keymap-Umbaus. Ursache belegt: der Text im Speicher war
  korrekt (Probe-Test gegen `historyPage`), der Schirm nicht. Die
  Fortschrittsmeldungen des Laders schrieben auf stderr, während tcell den
  Schirm hielt; danach übersprang der nächste Frame Zellen, die tcell für
  aktuell hielt. Ein Resize reparierte es. Fix: `app.progress()` legt die
  Meldung in die Statuszeile (`st: ...`), alle drei Aufrufer (Bildtext,
  `More`, `open`) nutzen sie; `-plain` behält `statusLine` auf stderr. Test:
  `TestProgressUsesTheStatusRow` auf einem Simulationsschirm.

Martins Entscheidung zu den Ziffern (20:46): in der Lesesicht bleiben 1 bis 6
die Überschriftstufen, Zähler (3j) entfallen dort. Zähler werden erst im
Bearbeiten-Modus eingeschaltet (`keymap.SetCountDigits`) und beim Verlassen
wieder aus, also in `.8`. Steht in `docs/design/ui-aus-vannevar.md` und im
Ticket `.8`.

Martins Hinweis zur Architektur (20:35), aufgenommen in den Entwurf und in
`.7`: vannevar trennt die gespeicherte Zeile (`Document.RawLines`) von der
sichtbaren (`FormatLines`). suntoad hat nur die Anzeigezeile plus Metadaten.
`.7` muss beide Ebenen samt Zuordnung über Umbrüche liefern, `.8` schreibt die
Quelle (sonst geht jedes nie gezeigte Link-Ziel beim `:w` verloren), Suche und
Filter lesen die Quelle, Yank kopiert die Anzeige.

Nächster Schritt: `suntoad-5ah.3` (shell-Kapselung, Ctrl-Z, Statusmeldungen
`:sl`), danach `.4` (Puffer).

Was man nicht annehmen darf:

- Der keymap-Paket-Import heisst `suntoad/keymap` (Wurzelverzeichnis, wie
  `nav/`), damit vannevar es unverändert übernehmen könnte.
- `a.progress` ohne `a.page` zeichnet nicht; die Meldung wartet in `msg` auf
  den ersten Frame. Wer dort etwas zeichnet, muss den nil-Fall beachten.
- Unbelegte Tasten bleiben still (kein Beep, keine Meldung), wie vorher.

Prüfkette: gofmt leer, build, vet, test ./... grün (33 Pakete),
`scripts/build.sh` exit 0 (st, html2pdf, stocr im Wurzelverzeichnis).

## Stand 2026-11-25, 21:15: Ctrl-Z, :sl, :s; shell-Paket bewusst nicht

Fertig und belegt (Commit 951dc82), Ticket `suntoad-5ah.3` zu:

- Ctrl-Z: `cmd/st/suspend_unix.go` (build tag unix) - Fini, SIGTSTP an sich
  selbst, nach dem Aufwachen Init und Sync; `suspend_other.go` sagt auf
  Systemen ohne Job-Control, dass es das nicht gibt. In tmux belegt: Prozess
  steht in T, die Shell zeigt Prompt und "[1]+ Stopped", `fg` holt st mit
  vollständigem Bild zurück, Tasten wirken sofort.
- Fallstrick dabei: `pump()` las ein Fini'des Terminal als geschlossenes
  Terminal und hätte die Sitzung beendet. `a.suspending` (atomic.Bool) hält
  den Leser an, solange Ctrl-Z gilt.
- `:sl` (`:status`, `:meldungen`): die letzten 50 Meldungen als eigene Seite,
  neueste zuerst, B zurück. `draw()` sammelt jede Meldung über
  `viewer.SetStatus`/`appendMessage`, mit Dedupe gegen die letzte.
- `:s <zeile>` (`:position`, `:goto`): springt zu einer Zeilennummer, ohne
  Zahl nennt es die Position ("Zeile 10 von 23").
- `helpPage` und `commandNames` nachgezogen.

Nicht gebaut, mit Grund im Entwurf (Abschnitt "Was aus .3 nicht kam"): das
shell-Paket aus vannevar. Es vereinigt Loop und Tastenverteilung; in suntoad
liegt die Verteilung seit `.2` in `cmd/st/keys.go` und der Loop ist rund 40
Zeilen. Übernehmen hieße, die Verteilung wieder herauszuziehen und pump,
Abbruch mit q, Fortschrittszeile und Resize-Relayout zu verlieren.

Nächster Schritt: `suntoad-5ah.4` (Puffer: `:ls`, `:b`, Shift-Enter), danach
`.5` (Öffnen-Dialog, `:fzopen`).

Was man nicht annehmen darf:

- Ctrl-Z ist nur unter Unix da; `suspend_other.go` meldet es als nicht
  vorhanden. Ein Test dafür gibt es nicht - der Weg ist nur in tmux belegt.
- `:sl` sammelt nur, was über die Statuszeile geht. Meldungen, die nur in
  `a.msg` landen und nie gezeichnet werden, fehlen (praktisch: keine).

Prüfkette: gofmt leer, build, vet, test ./... grün (33 Pakete),
`scripts/build.sh` exit 0.

## Stand 2026-11-25, 21:32: Puffer (suntoad-5ah.4)

Fertig und belegt (Commit b7f161a), Ticket `.4` zu:

- `cmd/st/buffers.go`: ein `buffer` hält Page, Name, Cursorzeile, Topzeile und
  die beiden Stapel (`hist`, `fwd`). Der Wechsel speichert den einen und lädt
  den anderen; der Rest der App liest unverändert `a.page`/`a.hist`/`a.fwd`.
- `:ls` (`:buffers`, `:puffer`): Liste mit Stern auf dem aktuellen Puffer,
  Enter wechselt, B kommt zurück. `:b <nr|name>` (Nummer oder Stück von Name
  bzw. Adresse), `:bn`, `:bp`.
- `:onew <adresse>` und Shift-Enter: der Link unter dem Cursor in einem neuen
  Puffer, die Seite davor bleibt stehen. tmux kann Shift-Enter ohne
  kitty-Protokoll nicht senden; der Weg ist über `:onew` und einen Unit-Test
  belegt (`TestFollowNewOpensASecondBuffer`).
- Eine auf der Platte geänderte Datei wird beim Zurückwechseln gemeldet
  ("Datei auf der Platte geaendert, :reload laedt neu"), nicht still alt
  gezeigt. mtime wird beim Laden gemerkt (`fileMod`).
- Der Puffer-Name liegt getrennt von der Seite: `:ls`, `:sl` und `:help`
  umbenennen den Puffer nicht (vorher hieß Puffer 2 nach `:ls` "Puffer").
- `pageWidth()` lässt `openInNewBuffer` ohne Bildschirm laufen, damit Tests
  ohne tcell gehen.

Tests: `cmd/st/buffers_test.go`, sieben Fälle (Cursor je Puffer, Nummer
außerhalb, Suchen nach Nummer/Name, geänderte Datei, `:ls`-Stern, Shift-Enter).
In tmux belegt: `:onew` legt Puffer 2 an, `:ls` zeigt beide mit Stern, `:b 1`
kehrt zurück, `:s 5` + `:onew` + `:b 1` + `j` ergibt 6/23 (Cursorzeile blieb).

Nebenbefund als Ticket `suntoad-5k9` (P3): eine lokale HTML-Datei hat keinen
Titel, deshalb zeigen Statuszeile, Verlauf und `:ls` nur die Adresse.

Nächster Schritt: `suntoad-5ah.5` (Öffnen-Dialog mit Dateibaum, `:fzopen`).

Was man nicht annehmen darf:

- Shift-Enter kommt nur an, wenn das Terminal den Modifier meldet (kitty /
  CSI-u). Sonst ist es ein normales Enter; `:onew` ist der verlässliche Weg.
- Ein Puffer hält seine Seiten im Speicher; viele große PDFs kosten Speicher.
  Ein Verwerfen (wie vannevars Buffer schließen) gibt es nicht.
- `:ls`, `:sl` und `v` werden als Seite im aktuellen Puffer gezeigt (mit
  B zurück); der Name des Puffers bleibt der des Dokuments.

Prüfkette: gofmt leer, build, vet, test ./... grün (33 Pakete),
`scripts/build.sh` exit 0.

## Stand 2026-11-25, 22:20: Öffnen-Dialog und Fuzzy-Öffnen (suntoad-5ah.5)

Fertig und belegt (Commit 2900a2f), Ticket `.5` zu:

- `cmd/st/open.go`: `:open` ohne Adresse zeigt das Verzeichnis der Seite als
  Seite. Verzeichnisse zuerst, dann Dateien, `..` als erster echter Eintrag.
  Enter steigt ab oder öffnet die Datei über denselben Leser wie `:open`
  (also auch PDF, DOCX, EPUB); die Zeile trägt ihr Ziel in `a.dlg`, aus dem
  Text wird nichts geraten.
- `:fzopen <wort>` (auch `:fz`, `:fuzzy`): rekursiver Lauf ab dem Verzeichnis
  der Seite, Treffer als Subsequenz ohne Rücksicht auf Groß/Klein, 200 Treffer
  und 20000 besuchte Einträge als Grenze, `.git`, `node_modules`, `vendor`,
  `dist`, `target`, `.svn`, `.cache` übersprungen, Symlinks nicht verfolgt.
- Esc schließt eine Seite, die der Browser selbst gebaut hat (Verlauf, `:ls`,
  `:sl`, `:open`, `:fzopen`, Hilfe) und lässt eine geladene Seite stehen. Der
  keymap gibt Esc ohne wartende Sequenz unhandled zurück; `dispatch` fängt es
  dort ab.
- `open()` nimmt die Breite jetzt aus `pageWidth()`, damit Tests ohne tcell
  laufen (wie `openInNewBuffer` in `.4`).

Tests: `cmd/st/open_test.go`, sieben Fälle (Subsequenz, Lauf mit ignorierten
Verzeichnissen, Dialogaufbau und Abstieg, Enter auf Datei, Esc schließt, Esc
lässt eine geladene Seite). In tmux belegt: `:open` zeigt testdata mit `..`
und Ordnern, `:fzopen probe` findet probe.html, Enter öffnet es, Esc kehrt
zurück.

Nächster Schritt: `suntoad-5ah.6` (Suche: Regex, Fuzzy, Suchverlauf,
Filteransicht `:fv`).

Was man nicht annehmen darf:

- Der Dateibaum listet alles im Verzeichnis, auch was kein Leser lesen kann;
  erst Enter sagt dann, dass es nicht geht.
- `:fzopen` startet beim Verzeichnis der Seite, nicht beim Arbeitsverzeichnis,
  sobald die Seite eine Datei ist.
- Ein Dialog liegt wie `:ls` im aktuellen Puffer (B oder Esc geht zurück).

Prüfkette: gofmt leer, build, vet, test ./... grün (33 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-25, 23:15: Suche und Filteransicht (suntoad-5ah.6)

Fertig und belegt (Commit 75e19ee), Ticket `.6` zu:

- `/` und `?` suchen wörtlich wie bisher; Backslash und Pipe suchen als
  regulären Ausdruck vorwärts und rückwärts; `:fzs <wort>` sucht fuzzy
  (Buchstaben in Reihenfolge, unabhängig von Groß/Klein). n/N wiederholen die
  letzte Suche in ihrer Art (`viewer.RepeatSearch`). Die Tastenbelegung steht
  im Entwurf, weil die Tasten knapp sind.
- `:fv [wort]` zeigt nur die Trefferzeilen mit drei Zeilen Kontext je Seite -
  Martins Vorgabe. `:fvr` filtert nach Regex, `:fvf` fuzzy.
- Der Kontext lässt sich WÄHREND der Ansicht ändern: `+` und `-` um eine Zeile,
  `:fc <n>` setzt ihn fest. Beim Neuzeichnen bleibt die Quellzeile unter dem
  Cursor.
- Enter in der Ansicht springt zur Quellzeile zurück; die Ansicht bleibt über
  B erreichbar.
- Eine Suche IN der Ansicht läuft auf dem Quelldokument und baut die Ansicht
  neu; sonst fände sie nur, was schon sichtbar ist. n/N wandern dort durch die
  Trefferzeilen.

Tests: `cmd/st/filter_test.go`, sechs Fälle. In tmux belegt: Regex findet
`(?i)kapitel`, `:fzs Unterkapitel` springt, `:fv Absatz` zeigt zwei Treffer mit
Kontext, `+`/`-` ändern ihn, Enter springt auf Zeile 3, `/Verweis` im Filter
findet einen Treffer, der vorher nicht sichtbar war.

Nächster Schritt: `suntoad-5ah.7` (Rohzeilen-Dokument für lokale Dateien,
Voraussetzung für den Editor). Der Entwurf verlangt Quellzeile UND Anzeigezeile
samt Zuordnung (Martins Hinweis vom 20:35).

Was man nicht annehmen darf:

- `:fv` und die Sucharten arbeiten auf dem, was auf dem Schirm steht
  (`view.Lines`), nicht auf der Quelle einer Webseite. Für eine Seite aus HTML
  ist das die Anzeigezeile; `.7` bringt die Quellzeile.
- Der Filterkontext gilt auch für die nächste Ansicht (`a.filterCtx`).
- Ohne Treffer entsteht keine Ansicht, nur eine Meldung.

Prüfkette: gofmt leer, build, vet, test ./... grün (33 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-25, 23:50: Rohzeilen-Dokument (suntoad-5ah.7)

Fertig und belegt (Commit 041f020), Ticket `.7` zu:

- `internal/browser/source.go`: `Source` hält die Zeilen einer Text- oder
  Markdown-Datei so, wie die Datei sie hat - `Lines` ohne Zeilenende, `Ends`
  mit dem Zeilenende jeder Zeile. `Bytes()` gibt die Datei byte-gleich zurück,
  auch bei gemischten Zeilenenden; nichts wird normalisiert. `View(cols)` legt
  für den Schirm aus und nennt zu jeder Anzeigezeile die Quellzeile.
  `EditableName` erlaubt nur Text und Markdown.
- `Page.Src` wird beim Laden einer lokalen Textdatei gefüllt und bleibt sonst
  nil (Seite aus dem Netz, PDF, DOCX, EPUB).
- Taste `R` und `:raw` zeigen die Quelle mit den Zeilen, die die Leseansicht
  verbirgt (etwa das Linkziel); `R`, `B` oder Esc gehen zurück. Ein Resize legt
  neu aus und hält die Quellzeile unter dem Cursor. Ein Pufferwechsel behält
  die Rohzeilen, weil sie an der Seite hängen.
- Nebenbei repariert: `reflow` schickte Filter-, Dialog- und Quellansicht beim
  Resize in die Verlaufsseite. Jetzt baut jede Ansicht sich selbst neu auf.

Tests: `internal/browser/source_test.go` (Byte-Rückweg für acht Zeilenende-
Arten, Lines und Ends getrennt, EditableName, Umbruch samt Zuordnung, Tabs,
Markdown-Datei mit Quelle, PDF ohne Quelle) und `cmd/st/raw_test.go`
(Umschalten, Meldung ohne Quelle, Cursorzeile über Umbrüche, neue Breite).
In tmux belegt: notiz.md zeigt mit R das Linkziel, Resize auf 40 bricht neu um,
R kehrt zurück, Pufferwechsel behält die Quelle.

Nächster Schritt: `suntoad-5ah.8` (Editor: Edit-Modus auf diesen Zeilen,
Undo/Redo, `:w`, `:new`).

Was man nicht annehmen darf:

- `:w` gibt es noch nicht; die Quelle ist bis .8 nur lesbar.
- Eine *.txt-Datei wird weiterhin durch den Leser und die Engine gelegt; `R`
  zeigt die Rohfassung, nicht die Leseansicht.
- Suche und Filter arbeiten in der Quellansicht auf den Anzeigezeilen. Ein
  Begriff, der über einen Umbruch verteilt ist, wird dort nicht gefunden.
- Eine Datei ohne Zeilenende am Ende behält das beim Schreiben (Ends ist "").

Prüfkette: gofmt leer, build, vet, test ./... grün (33 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-26, 09:30: Editor (suntoad-5ah.8)

Fertig und belegt (Commit c2aebea), Ticket `.8` zu:

- `internal/editor`: vannevars `run/editor.go` als eigenes Paket - nur
  Zeilenbearbeitung, keine UI, mit seinen Tests übernommen.
- `cmd/st/edit.go`: `a.edit` hält Editor, Textstand, Einfüge-Modus und die
  Zeilenenden. `i` `a` `A` `I` öffnen das Einfügen, `o`/`O` legen eine Zeile an
  und öffnen es, `x` `X` `dd` `dw` `diw` `daw` ändern, `u` und Ctrl-R nehmen
  zurück und wieder her.
- `:w` schreibt byte-gleich mit den eigenen Zeilenenden; `:w datei` schreibt
  eine Kopie und bindet den Puffer an die Datei; `:w >>datei` hängt an;
  `:w !befehl` gibt den Puffer an eine Shell (bewusst, steht in der Hilfe);
  `:new` legt einen leeren Puffer an.
- Zählpräfixe nur im Edit-Modus (3dd, d2w); die Lesesicht behält 1 bis 6 als
  Überschriftstufen.
- Esc beendet das Einfügen, ein zweites Esc warnt bei Änderungen, ein drittes
  verwirft sie. Ein Pufferwechsel oder Seitenaufruf mit ungeschriebenen
  Änderungen wird gestoppt statt still zu verwerfen. `:q` beendet das
  Bearbeiten, nicht den Browser.
- `browser.WrapOffsets` bildet eine Bildschirmzeile auf die Quellspalte zurück,
  damit der Cursor im umbrochenen Text an der richtigen Stelle steht.

Tests: `cmd/st/edit_test.go`, elf Fälle (Tippen und Schreiben, Undo/Redo, Kopie,
Anhängen, dd mit Rückfrage, 3dd, read only, CRLF und Datei ohne letztes
Zeilenende, Esc-Regel, `:new`, blockierter Wechsel) plus das übernommene
Editor-Paket. In tmux belegt: tippen und `:w` (Datei geprüft), u und Ctrl-R,
`:w kopie.txt`, `:w >>anhang.txt`, dd mit Frage, `:new` bis `:w`, `:q` lässt den
Browser leben, `i` auf einer Webseite sagt read only.

Nächster Schritt: `suntoad-5ah.9` (Auswahl, Yank und Register).

Was man nicht annehmen darf:

- Kein `y`/`p`, kein Register, keine visuelle Auswahl: das ist .9.
- `dw`, `diw` und `daw` löschen alle das Wort links vom Cursor samt Leerzeichen.
- `:w !befehl` führt eine Shell aus. Es steht in der Hilfe, ist aber die eine
  Stelle, an der st einen fremden Befehl startet.
- Ein Editor gehört dem Puffer, der gerade vorn ist; ein Wechsel beendet ihn,
  wenn nichts ungeschrieben ist.
- `:edit`/`:e` gibt es nicht.

Prüfkette: gofmt leer, build, vet, test ./... grün (34 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-26, 12:45: Auswahl und Register (suntoad-5ah.9)

Fertig und belegt (Commit bb7be0b), Ticket `.9` zu:

- `V` wählt ganze Zeilen (Lesesicht und Editor), `v` wählt zeichenweise im
  Editor. In der Lesesicht bleibt `v` der Verlauf - das ist seit .1 belegt und
  steht als Abweichung von vim im Entwurf. Die Statuszeile zeigt
  `VISUAL LINE 3-5`, auch wenn eine Meldung ansteht. Esc hebt eine Auswahl auf,
  bevor es eine gebaute Seite schließt.
- `y` legt die Auswahl ins Register (unnamed, mit Buchstabe auch nach `a`-`z`);
  ohne Auswahl sagt es das. `:y [a-z] datei` schreibt die Auswahl in eine
  Datei, `:pa [a-z] datei` hängt ein Register an eine Datei (`:p` ist die
  vorige Seite).
- `p` setzt das Register an den Cursor - im Editor; außerhalb sagt es, dass es
  nur dort einsetzt.

Zwei Fehler dabei gefunden und behoben:

- vannevars `InsertNewline` verschmolz den rechten Teil einer geteilten Zeile
  mit der nächsten und löschte damit einen Zeilenumbruch; sein Test schrieb das
  fest. Jetzt wird eine echte Zeile eingefügt (Test korrigiert).
- Beim Wechsel ins Einfügen übernahm der Editor den Cursor nicht vom Bild, also
  tippte `i` nach einer Bewegung an der alten Stelle. `setInsert(true)` gleicht
  jetzt ab.

Tests: `cmd/st/yank_test.go` (Zeilenauswahl bis `:y`, `y` ohne Auswahl, `p` im
Editor, `p` außerhalb, `:pa` anhängen, Esc hebt die Auswahl, Registerbuchstabe)
und zwei neue in `edit_test.go` (Enter mitten in der Zeile, Tippen am sichtbaren
Cursor). In tmux belegt: `R`, `V` über drei Zeilen, `y`, `:y` schreibt genau
diese drei Zeilen; `p` im Editor; Enter mitten in Zeile 1 teilt sie und lässt
die folgenden Zeilen stehen.

Nächster Schritt: `suntoad-5ah.10` (Abnahme: vannevars Funktionsliste gegen st).

Was man nicht annehmen darf:

- Eine Zeilenauswahl in der Lesesicht einer .txt-Datei wählt die *Anzeigezeilen*
  der Engine, und die ist eine Zeile. Für echte Zeilen erst `R` (Quelle).
- `y` kopiert immer die Anzeigezeilen; für das Schreiben ist der Editor
  zuständig (`:w` schreibt die Quelle).
- `:w` mit Auswahl schreibt weiterhin die ganze Datei, nicht nur die Auswahl.
- `d` mit Auswahl löscht nicht (das gibt es nur in vannevar); Löschen im Editor
  geht über `dd`/`x`.

Prüfkette: gofmt leer, build, vet, test ./... grün (34 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-26, 13:00: Abnahme der Funktionsliste (suntoad-5ah.10)

Fertig und belegt (Commit c4760e7), Ticket `.10` zu:

- `docs/design/ui-aus-vannevar.md` hat jetzt zu jeder Zeile der vier Tabellen
  einen Stand (übernommen / bewusst eingeschränkt / nicht übernommen mit Grund)
  und dahinter eine Abnahmetabelle mit der Terminalprobe je Zeile.
- In der Abnahme nachgeholt: `f`/`t` (Zeichensprung, beide Modi, `cmd/st/
  motion.go`), `:e` lädt jetzt auch aus der Quellansicht die Datei hinter der
  Ansicht nach, `^` springt im Editor an die erste Spalte ohne Leerraum.
- Bewusste Einschränkung: Zählpräfixe nur im Edit-Modus (in der Lesesicht sind
  1 bis 6 die Überschriftstufen). Shift-Enter bleibt ohne Terminalprobe, weil
  tmux ohne kitty-Protokoll keinen Shift sendet; belegt über `:onew` und einen
  Unit-Test.
- Nicht übernommen, jeweils mit Grund in der Tabelle: vannevars `loader`
  (pandoc, pdftotext), das Raten des Ziels aus der Zeile, Verlauf mit Neuladen.
- Offen und jetzt geticktet statt still: `st -` von stdin, `suntoad-v66` (P3).

Proben (tmux, gebautes Binary): j/k 2/23 und 3/23, C-n/C-p, Space 23/23,
b 1/23, gg/G, `fa` mit Treffer und mit Meldung, `V`+j `VISUAL LINE 3-4`,
y 47 Bytes, `/Absatz`, Regex 7/23, `:fzs`, `:`+Tab → `:bn`, `/`+Pfeil hoch →
`/ Absatz`, `:fv` 2 Treffer mit Kontext, `:s 9`, `:sl`, `:ls` mit Stern,
geänderte Datei gemeldet, `:open`, `:fzopen`, `v`, Esc, Ctrl-Z mit
`[1]+ Stopped` und `fg`, `R`, Editor mit `:w`, `dd`/`3dd`/`d2d` mit Rückfrage,
u/Ctrl-R, `:w`/`:w >>`/`:new`, Dirty-Sperre, `:e`.

Nächster Schritt: `suntoad-5ah.11` (Entscheidung, ob vannevar stillgelegt oder
als Betrachter behalten wird). Danach ist das Epic zu.

Was man nicht annehmen darf:

- Die Abnahme sagt, was in tmux sichtbar war, nicht mehr. Ein Fehler, der nur
  unter einem anderen Terminal auftritt (Shift-Enter, kitty-Protokoll), ist
  damit nicht ausgeschlossen.
- `f`/`t` suchen nur nach rechts; ein Fehlschlag sagt es.
- `:e` lädt die Datei neu und verwirft dabei den Editorstand des Puffers.

Prüfkette: gofmt leer, build, vet, test ./... grün (34 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-26, 13:45: pandoc als optionale Quelle (suntoad-3m8)

Fertig und belegt (Commit f1b0f88), Ticket `suntoad-3m8` zu. Eigenes Ticket,
nicht Teil von Epic 5ah.

- `internal/docread/pandoc.go` findet pandoc im PATH, fragt `--version` und
  `--list-input-formats` und benutzt es nur fuer Dateien, deren Endung ein
  Format nennt, das suntoad selbst nicht liest (ODT, DOC, LaTeX, Org, Textile,
  CSV, IPYNB und andere) und das pandoc selbst anbietet.
- Der Weg ist immer derselbe: `pandoc -f <format> -t html5 --wrap=none`, und das
  HTML geht in die Engine wie jede andere Seite. Deshalb tragen ODT und LaTeX
  Ueberschriften, Listen und Links wie eine Webseite.
- Reihenfolge: Bytes, dann Name, dann pandoc; die pandoc-Pruefung steht vor dem
  Markdown-Zweig, weil Markdown in `Detect` der Auffangwert fuer jeden Text ist.
- Ohne pandoc: Dateiname und Format in der Meldung, kein Binaerzeug als Text.
- Sichtbar: `st -pandoc` (Pfad, Version, 32 Dateitypen, 47 Formate, eine Zeile
  je Aussage), `:pandoc` kurz, `:pandoc alle` ausfuehrlich, `-no-pandoc` fuer
  einen Lauf aus. Die Erkennung laeuft vor `any2html`/`any2pdf`/`any2md`.
- Sieben Tests mit einem vorgetaeuschten pandoc im PATH; am echten pandoc 3.6.4
  belegt: ODT im Terminalbrowser, `st -plain b.tex`, `t.csv`, `-no-pandoc` mit
  klarer Absage, `st any2html b.odt`.

Grenzen: Bilder im Dokument werden nicht mitgenommen, nur Text und Struktur;
ein Aufruf je Seite, kein Zwischenspeicher; was suntoad selbst liest, geht nie
durch pandoc. Alles in `docs/design/pandoc.md`.

Naechster Schritt: offen bleibt die Entscheidung zu vannevar
(`suntoad-5ah.11`) - Martin hat sie zurueckgestellt, bis er suntoad in der
Praxis benutzt.

Was man nicht annehmen darf:

- pandoc ist nicht Teil des Projekts: ohne das Programm bleiben ODT, DOC,
  LaTeX und Verwandte ungelesen, und das ist ein gueltiger Zustand.
- Ein Aufruf je Oeffnen heisst: ein grosses ODT ist beim ersten Anzeigen
  langsam.
- `-no-pandoc` gilt fuer den ganzen Lauf, auch fuer `any2*`.

Pruefkette: gofmt leer, build, vet, test ./... gruen (34 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 00:35: Entscheidung gegen stdin

Martin hat am 27.11. entschieden: st liest nicht von der Standardeingabe.
Ticket `suntoad-v66` ist zu, im Entwurf (`docs/design/ui-aus-vannevar.md`) steht
die Zeile jetzt als "nicht uebernommen" mit Grund.

Die Gruende, kurz: st ist ein Browser, kein Filter; eine temporaere Datei hat
alles, was eine Pipe nicht hat (Pfad, Name, `:w`, `:e`, Meldung bei Aenderung
von aussen, Verlauf); das pandoc-Routing haengt am Dateinamen, ein Pipe-ODT
braeuchte ein `-f`; ohne Pipe haengt der Aufruf bis zum Dateiende, und ein
Fehlgriff dabei ist ein stilles Warten. Wer Text vorbereitet, schreibt ihn in
eine Datei oder nimmt `st any2html` / `st -pandoc`.

Damit ist keine Entscheidung mehr offen ausser der zu vannevar
(`suntoad-5ah.11`, zurueckgestellt) und der Renderer-Frage (Epic `suntoad-6ao`,
beschlossen, nicht gebaut).


## Stand 2026-11-27, 00:50: Plan fuer den Renderer-Austausch

Martins Vorgabe: Roderiks Code und Ansaetze wiederverwenden, Obscura als
headless Standard, und moeglichst frueh einen laufenden Beweis. Der Plan steht
in `docs/design/renderer.md`, Abschnitt "Plan 2026-11-27"; Ticket-Notizen
haengen an Epic `suntoad-6ao`.

Gemessen (nicht geschaetzt), obscura 0.1.0-dev+3bae609:

- `obscura serve --port 9333` spricht CDP 1.3, `Target.createTarget` +
  `attachToTarget` + `Page.navigate` bis load 0,26 s, `getFullAXTree` 0,01 s.
- Der AX-Baum liefert `InlineTextBox`-Knoten, also die Zeilenboxen des
  Layouts: de.wikipedia Feuilleton bei Breite 480 -> 720 Boxen, laengste Zeile
  74 Zeichen; bei 1280 -> 689 Boxen, laengste 206. Die Breite kommt ueber
  `Emulation.setDeviceMetricsOverride`. Damit faellt der eigene Umbruch weg,
  und die alte Zeile "Chrome hat keine Textzeilen-API" ist ueberholt.
- Zu beachten: `StaticText` (Absatz) und `InlineTextBox` (Zeile) stehen beide
  im Baum, Dopplung muss der Zeilenbau aktiv fallen lassen.

Reuse aus roderik: `browserdriver/navigate.go` (vier gemessene Faelle),
Teile von `agent/snapshot/snapshot.go` (Rollen, Stufen, Refs),
`markdown/ax.go`, die Ref-Generationen, trusted Input. Nicht: Daemon, MCP, LLM,
goja, wand-Alias-Schicht. Settle fehlt bei roderik und wird selbst gebaut.

Stufen: P0 Proof (`internal/render/cdp`, `st -renderer=cdp -plain URL`),
P1 Obscura-Dienst (`suntoad-6ao.1`), P2 Schnittstelle (`.5`), P3 Zeilenbau
(`.7`), P4 Settle/Refs (`.9`), P5 Formulare (`.6`), P6 Schalter (`.8`).

Naechster Schritt: P0 bauen - example.com, eine Wikipedia-Seite und todomvc
durch den CDP-Weg, mit Zeilenzahl und Zeit gegen den Engine-Weg.

Was man nicht annehmen darf:

- Auf 127.0.0.1:9333 antwortet ein CDP-Dienst, der nicht aus dieser Sitzung
  stammt (vermutlich aus einer frueheren); er ist nicht beendet worden, weil
  fremde Prozesse nicht ohne Rueckfrage gekillt werden.
- Obscura-PDF ist rasterbasiert; fuer getaggte PDFs bleibt die eigene Engine
  der einzige Weg.
- Der AX-Baum ist sprachreich (example.com enthaelt acht Sprachfassungen) -
  was der Zeilenbau auswaehlt, ist eine eigene Entscheidung, keine Mechanik.

Pruefkette: unveraendert gruen (34 Pakete); dieser Stand ist Doku und Tickets,
kein Code.


## Stand 2026-11-27, 01:00: P0 gebaut, CDP-Leser mit Obscura

Commit 2fc701b. `internal/render/cdp` liest eine Seite durch das DevTools-
Protokoll; ohne `-cdp-url` startet st Obscura selbst und beendet es wieder.

    ./st -renderer=cdp -plain https://de.wikipedia.org/wiki/Feuilleton
    ./st -renderer=cdp -cdp-url=http://127.0.0.1:9333 -plain URL   # an Chrome

Gemessen (80 Spalten, obscura 0.1.0-dev, fresh gestartet):

- wikipedia Feuilleton: 349 Zeilen, 15 Ueberschriften, 42 Linkzeilen, 174
  Listenzeilen, 2,8 s. Engine-Weg: 301 Zeilen.
- todomvc.com/examples/react/dist: 27 Zeilen, 0,6 s; der App-Text (All, Active,
  Completed, Clear completed), den die Engine nicht hat, ist da.
- example.com: 7 Bloecke, 0,3 s.

Wichtige Korrektur (am selben Tag gemessen, steht im Entwurf): die
InlineTextBox-Zeilenboxen gibt es nur in Chrome. Der Dienst auf 9333 ist echtes
Chrome (Chrome/158, File-Path-Style windows, chrome.exe laeuft), nicht Obscura.
Ein frisches Obscura liefert 0 Zeilenboxen (auch nach Page.getLayoutMetrics,
Screenshot und 15 s) und meldet ein <h1> als Rolle "generic". Deshalb: Text und
Struktur aus dem DOM (domScript), Umbruch bei uns auf die Spaltenbreite, AX-Baum
nur als Rueckfall. InlineTextBox bleibt eine Verfeinerung fuer den Chrome-Weg.

Transport: eigener Websocket-Client, keine neue Abhaengigkeit (AGENTS.md bleibt
unberuehrt). Tests: fake_test.go spielt einen CDP-Endpunkt mit echtem Handshake
und Frames durch; live_test.go ist die skippbare Probe (SUNTOAD_LIVE_URL).

Naechster Schritt: P1 (Obscura-Dienst haerten: Aufraeumen bei Strg-C und
Absturz, siehe suntoad-6ao.1), dann P2 (Schnittstelle, 6ao.5) - dort kommt der
Bildschirmweg dazu; heute gibt es -renderer=cdp nur mit -plain.

Was man nicht annehmen darf:

- Der Bildschirmweg mit -renderer=cdp sagt heute nur, dass er mit der
  Schnittstelle kommt.
- Obscuras AX-Baum ist aermer als Chromes (keine Ueberschriftsrollen, keine
  Zeilenboxen); jede Struktur, die wir brauchen, muss aus dem DOM kommen.
- formularseitig ist noch nichts gebaut (Input.insertText/dispatchKeyEvent
  fehlen, das ist P5 in 6ao.6).
- Auf 9333 laeuft Martins Chrome-Anbindung; nicht anfassen.

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete, eins mehr),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 09:20: P1 fertig, obscura als Dienst gehaertet

Commit 41e083d, Ticket `suntoad-6ao.1` zu.

- `cdp.Service`: eigener freier Port, eigene Prozessgruppe, `Pdeathsig =
  SIGKILL` - stirbt st (auch per `kill -9`), stirbt obscura mit; gemessen.
- `Stop` schickt SIGTERM an die Gruppe und nach zwei Sekunden SIGKILL, ist
  mehrfach aufrufbar; `Attach` prueft einen benannten Endpunkt (`-cdp-url`,
  `SUNTOAD_CDP_URL`) und lehnt Schweigen nach drei Sekunden mit klarer Meldung
  ab, ohne den fremden Prozess anzufassen.
- `SIGTERM` beendet st so sauber wie Strg-C: Exit 130, keine Fehlermeldung.
- obscura laeuft mit `--allow-private-network` und `--allow-file-access`, sonst
  verweigert es `http://127.0.0.1` und `file://`. Port bleibt Loopback.
- Statuszeile nennt den Browser: "Chrome/145.0.0.0 started in 0.2 s, 2 lines in
  8.3 s".
- Tests: eine in der Testdatei gebaute `fakeobscura` (antwortet `/json/version`)
  fuer Launch/Stop/doppelten Stop, toter Port, `OBSCURA_PATH`.

Naechster Schritt: P2, die Schnittstelle `Renderer`/`View` (`suntoad-6ao.5`) -
dort bekommt der CDP-Weg auch den Bildschirm statt nur `-plain`.

Was man nicht annehmen darf:

- `--allow-private-network` und `--allow-file-access` sind Zugestaendnisse an
  einen lokalen Browser; wer obscura fernbedienbar macht, muss sie wieder
  wegnehmen.
- Der CDP-Weg liest weiter nur mit `-plain`; der Bildschirm kommt mit P2.
- Die Test-fakeobscura baut beim Test ein kleines Go-Programm; das kostet eine
  Sekunde und braucht die Go-Toolchain (kein Netz).

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 09:40: P2 erster Schnitt, CDP auf dem Bildschirm

Commit 4ab950f. `st -renderer=cdp URL` (ohne `-plain`) zeigt jetzt einen
Lesebildschirm: Zeilen mit Struktur (`Überschrift 2: ...`, `* Punkt`), Scrollen
(j/k, Space/b, Pfeile, PgUp/PgDn, g/G, 0/$), Literalsuche mit `/`, `n`, `N`,
Neulesen bei Fenstergroesse, Statuszeile mit der Position zuerst.

- Die Schnittstelle heisst vorlaeufig `pageSource` (`cmd/st/render_cdp.go`):
  Lines, Title, URL, Relayout, Browser. `cdpSession` erfuellt sie, Tests nutzen
  eine `fakeSource` mit SimulationScreen.
- `cdp.Page.Relayout` setzt die Breite neu und liest die Seite erneut.
- Der Engine-Weg ist unangetastet; Neutralitaets-Baseline nach dem Schritt
  (`st -plain`, Zeilen): probe.html 23, form.html 23, Wikipedia 301,
  DuckDuckGo lite 102, todomvc/react 44.

Was der CDP-Lesebildschirm bewusst nicht kann: Link folgen, Formulare, Verlauf,
Puffer, `:Befehle`. Das ist der Rest von `suntoad-6ao.5`, zusammen mit dem
eigentlichen Umbau (`browser.Page` hinter `Renderer`/`View`, `Ref` als Feld).

Naechster Schritt: entweder `.5` zu Ende (Interface + Link folgen im CDP-Weg)
oder P3 (Zeilenbau vollstaendig, `6ao.7`) - P3 ist noetig, bevor Linkfolgen
Sinn hat, weil Links heute nur als Text mit Ziel je Zeile vorliegen.

Was man nicht annehmen darf:

- Die CDP-Seite ist ein Lesebildschirm, kein Browser: keine Links, keine
  Formulare, keine Historie.
- `pageSource` ist ein erster Schnitt, nicht die endgueltige Schnittstelle.
- Ein Fenster-Resize liest die Seite neu (ein CDP-Aufruf), nicht nur umbrechen.

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 09:55: P3, Links mit Spanne je Zeile

Commit e6b6c30, Ticket `suntoad-6ao.7` mit Notiz (noch offen: Felder,
Tabellenzellen, Ref, Textverlust-Messung).

- `cdp.Line.Links []LinkSpan{Start, End, Href}` in Runen, `LinkAt(col)`. Die
  Spanne ist der Punkt, an dem "Enter auf diesem Link" moeglich wird - das Ziel
  steht im Speicher, nicht in der Anzeige.
- Der DOM-Auszug nennt je Block die Linktexte in Dokumentreihenfolge; die
  Spannen sucht Go. Grund: JavaScript zaehlt UTF-16-Einheiten, Go Runen; die
  Suche in Reihenfolge setzt auch doppelten Linktext richtig.
- `wrapLines` verschiebt die Spannen mit dem Umbruch und kuerzt sie an der
  Zeilengrenze; `shiftSpans` ist die Stelle dafuer.
- `cdp.Page.Navigate` und `Relayout` arbeiten auf demselben Tab.
- Lesebildschirm: Statuszeile nennt Linktext und Ziel (`[Jetzt spenden]
  https://donate... | 23/349 | Enter:folgen`); Enter folgt, `u` geht zurueck;
  das Zeilenpraefix (Ueberschrift, Punkt) wird von der Spalte abgezogen; bei
  mehreren Links wandert die Auswahl beim Weiterschalten nach rechts.

Gemessen: Wikipedia Feuilleton 42 Linkzeilen, Spanne deckt genau den Linktext;
lokale Seite mit zwei Links in einem Absatz: `hier klicken` (eins.test), nach 18x
`l` `dort klicken` (zwei.test); Enter auf der Hauptseite laedt sie, `u` bringt
zurueck zum Feuilleton.

Naechster Schritt: P4 (Settle und Ref-Gueltigkeit, `suntoad-6ao.9`) - bevor
Formulare Sinn haben; oder Felder je Zeile aus `.7` nachziehen.

Was man nicht annehmen darf:

- Tabellenzellen sind heute Zeilen wie jede andere, ohne Spaltenbezug.
- Formularelemente sind noch nicht erfasst: kein Feld, kein Absenden.
- `Ref` ist gesetzt, aber nicht benutzt; es gibt noch keinen Schluessel, der auf
  einen Knoten zeigt.

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0. Meine tmux-Sitzungen (p3-p6) sind zu; die alten
Sitzungen x1, s1, s2, e2 von Martin bleiben unberuehrt.


## Stand 2026-11-27, 10:20: P4, Settle, Refs, Klick per Ref

Commit a8957a8, Ticket `suntoad-6ao.9` zu.

- Vor dem Lesen wartet der Seitenbau auf Ruhe im DOM: `readyState` vollstaendig,
  300 ms ohne Mutation, Untergrenze 900 ms, Obergrenze 2500 ms.
- Die Untergrenze war noetig: eine lokale Seite, die ihren Text per
  `setTimeout(800)` einsetzt, wurde vorher als "leer" gelesen, jetzt steht der
  Text da.
- Preise dafuer, gemessen: Wikipedia Feuilleton 3,9 s statt 2,8 s (Engine 2,0 s),
  todomvc 1,75 s statt 0,6 s.
- Refs: jeder Block bekommt beim Lesen `data-st-ref="n"`, `Line.Ref` traegt die
  Nummer, `Page.RefGen` zaehlt die Lesevorgaenge. Ein Ref aus einem aelteren
  Stand wird abgelehnt ("die Seite hat sich geaendert - neu lesen"), statt
  irgendwohin zu klicken.
- `Page.Click(ref)` klickt einen Knopf oder Skript-Link ohne Adresse; der
  Lesebildschirm zeigt `[Druecken] | 3/3 | Enter:druecken` und liest danach neu
  (Knopfprobe: "noch nicht gedrueckt" wird zu "gedrueckt").

Naechster Schritt: P5, Formulare (Klick auf die Mitte, `Input.insertText`,
Enter absenden, `suntoad-6ao.6`); danach P6, der Schalter
(`-renderer=cdp` als Standard, `suntoad-6ao.8`).

Was man nicht annehmen darf:

- Das Ruhefenster ist eine Heuristik, keine Garantie: was nach 2,5 s kommt,
  fehlt in der Anzeige. Ein Neuladen gibt es im Lesebildschirm noch nicht.
- Ein Klick wartet nur 1,5 s auf ein Ladeereignis; Seiten mit langsamer
  Folgenavigation koennen danach noch nachladen.
- Formulare sind weiter offen: Felder werden als Text gelesen, nicht als Feld.

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 11:45: P5, Formulare ueber CDP

Commit 2140966, Ticket `suntoad-6ao.6` zu (P0 und P5).

- Formularelemente sind eigene Zeilen mit Klartext: `Eingabe: Wikipedia
  durchsuchen: xyz`, `[x] Kaestchen: Angemeldet bleiben`, `Auswahlliste: Sprache:
  de`, `Passwort: Passwort: ******` (nie der Wert).
- Enter auf einem Feld oeffnet die Eingabezeile mit dem aktuellen Wert; getippt
  wird per `Input.insertText` nach Fokus und `select()`, also als Eingabe - eine
  Zuweisung an `.value` sehen React-Seiten nicht.
- Kaestchen und Auswahlknoepfe werden mit Enter geschaltet (ueber den Ref).
- `S` sendet das Formular ab (`form.requestSubmit`), derselbe Schluessel wie im
  Engine-Weg.
- Vor jedem langen Aufruf sagt die Statuszeile, was laeuft ("lade ...",
  "schreibe in ...", "sende ... ab") - auf dem Screenreader ist das der einzige
  Hinweis, dass der Browser arbeitet.

Beleg (echter Lauf in tmux): de.wikipedia.org/wiki/Feuilleton, Suchfeld als
`[Wikipedia durchsuchen] | Enter:aendern S:absenden`, `xyz` eingetippt, Wert
steht im Feld, `S` schickt ab, die Ergebnisseite "XYZ – Wikipedia" laedt.

Naechster Schritt: P6, der Schalter (`suntoad-6ao.8`): `-renderer=auto`,
CDP als Vorgabe, Engine als Rueckfall; danach die Reste aus `.6`: Felder an
ihrer Stelle im Absatz, Auswahl aus Select-Listen, `dispatchKeyEvent` fuer
Seiten ohne `requestSubmit`.

Was man nicht annehmen darf:

- Felder stehen hinter dem Text, nicht an ihrer Stelle im Absatz (bewusst:
  Lesereihenfolge vor Nachbau des Layouts).
- Eine Auswahlliste zeigt nur die gewaehlte Option; eine andere Option ist noch
  nicht waehlbar.
- Seiten, die auf echte Tastendruecke statt auf `requestSubmit` hoeren, koennen
  das Absenden verweigern - dann fehlt `dispatchKeyEvent`.
- Der Lesebildschirm hat weiterhin keinen Verlauf ueber mehrere Puffer, kein
  `:Befehl`, kein Speichern; das ist der Rest von `suntoad-6ao.5`.

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 12:10: P6, der Schalter

Commit folgt mit diesem Handoff, Ticket `suntoad-6ao.8` zu.

`-renderer=auto|engine|cdp`, Vorgabe `auto`. Die Regel:

- Webadresse mit `-plain`: CDP (vollstaendigerer Text: Wikipedia 349 statt 301
  Zeilen, todomvc mit App-Text)
- Webadresse am Bildschirm: Engine (der CDP-Bildschirm ist ein Lesebildschirm;
  Puffer, Verlauf, `:Befehle` hat nur der Engine-Weg, `suntoad-6ao.5`)
- lokale Datei, PDF, EPUB, DOCX, Markdown: Engine (unsere Leser sind besser und
  ein lokales HTML hat kein Skript, auf das man warten muesste)
- obscura fehlt: Engine mit Meldung; obscura startet nicht: Engine mit Meldung
- `-renderer=engine` und `-renderer=cdp` ueberschreiben alles

Damit ist die ganze Kette P0 bis P6 gebaut. Was jetzt noch fehlt, in der
Reihenfolge, in der es weh tut:

1. `suntoad-6ao.5` zu Ende: Puffer, Verlauf, `:Befehle`, Speichern im
   CDP-Lesebildschirm - dann kann `auto` auch am Bildschirm CDP nehmen.
2. Die drei Reste aus `.6`: Felder an ihrer Stelle im Absatz, Auswahl aus
   Select-Listen, `dispatchKeyEvent` fuer Seiten ohne `requestSubmit`.
3. `suntoad-5k9`: lokale HTML-Dateien ohne Titel (Engine-Weg).
4. `suntoad-5ah.11` (vannevar stilllegen) wartet weiter auf Martins Entscheidung.

Was man nicht annehmen darf:

- `st -plain URL` liest Webseiten jetzt anders als vorher (CDP statt Engine,
  andere Zeilenzahl). Wer die alte Ausgabe braucht: `-renderer=engine`.
- Der Rueckfall auf die Engine ist nicht stumm: er sagt in der Statuszeile, was
  passiert ist.
- Ein unbekannter `-renderer`-Wert bricht nicht ab, er liest mit der Engine und
  sagt es. Das ist Absicht (ein Tippfehler soll nicht die Seite kosten), aber es
  ist eine Entscheidung, die man anders treffen kann.

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 12:55: Doppelpunktbefehle im CDP-Bildschirm, Aufraeumen gehaertet

Commit 350b78e.

- Der CDP-Lesebildschirm hat jetzt eine Doppelpunktzeile: `:e URL` lesen,
  `:r` neu laden, `:ls` Verlauf mit Nummern, `:b N` dorthin, `:w DATEI` den
  Text auf dem Schirm speichern, `:help`, `:q`. Die Befehlsliste steht als
  eigene Seite im Programm (`cmd/st/cdpcmds.go`), damit sie nicht im
  Tastenhueter verstreut ist.
- `:w` schreibt, was auf dem Schirm steht - mit Ueberschrifts- und
  Listenpraefixen. Wer den nackten Text will, nimmt `st -plain URL > datei`.
- Nach `:ls` oder `:help` wird der Schirm einmal vollstaendig neu gezeichnet:
  sonst bleiben Reste einer breiteren oder rechtslaeufigen Seite stehen
  (gesehen an arabischem Text von example.com).
- Aufraeumen: `Pdeathsig` haengt in Go am Thread, der das Kind startet, und ist
  damit unzuverlaessig - nach `tmux kill-session` lagen vier obscura-Prozesse.
  Jetzt schreibt `Launch` eine Notiz `~/.cache/suntoad-cdp/<pid>.pid`, `Stop`
  loescht sie, und der naechste Start raeumt verwaiste Prozesse weg
  (`Sweep()`). Gemessen: drei normale Laeufe hinterlassen nichts; nach `kill -9`
  raeumt der naechste Start.
- Zombies bleiben moeglich (niemand kann ein totes Kind reapen), halten aber
  weder Port noch Speicher.

Naechster Schritt: der Rest von `suntoad-6ao.5` - Puffer, Verlauf ueber mehrere
Seiten, Speichern als PDF/HTML im CDP-Bildschirm. Danach duerfte `auto` auch am
Bildschirm CDP nehmen.

Was man nicht annehmen darf:

- Die Befehlsliste des CDP-Bildschirms ist kuerzer als die des Engine-Wegs
  (kein `:savePdf`, kein `:new`, kein `:ls` ueber Puffer, kein `:fc`).
- `:w` speichert die Anzeige, nicht den Seitentext; `:w` nach `:ls` speichert
  die Liste.
- Vier Zombies aus dieser Sitzung koennen in der Prozesstabelle stehen; sie
  sind harmlos und verschwinden mit dem naechsten Neustart des Systems.

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 13:20: CDP auf Anfrage (Martins Korrektur zu 6ao.8)

- Der eigene Browser ist immer die Vorgabe. `-cdp` (oder `-renderer=cdp`) nimmt
  den kopflosen Browser fuer einen Lauf; `:cdp` schaltet im Betrieb um, `:cdp on`
  und `:cdp off` ausdruecklich.
- Die beiden Bildschirme geben sich die Seite unter derselben Adresse weiter;
  die Leseposition geht beim Umschalten verloren.
- `st -plain URL` liest wieder mit dem eigenen Browser (wie vor dem Umbau),
  `-cdp -plain URL` mit dem kopflosen.
- Gemessen: eigener Browser 264 Zeilen (Feuilleton), :cdp 359, :cdp zurueck 264.

Was als Naechstes ansteht (Reihenfolge nach Schmerz):

1. Der Rest von `suntoad-6ao.5`: Puffer, Verlauf ueber mehrere Seiten,
   `:savePdf` im CDP-Lesebildschirm - erst dann ist der kopflose Browser ein
   vollwertiger zweiter Leser.
2. Die drei Reste aus `.6`: Felder an ihrer Stelle im Absatz, Auswahl aus
   Select-Listen, `dispatchKeyEvent` fuer Seiten ohne `requestSubmit`.
3. `suntoad-5k9`: lokale HTML-Datei ohne Titel.

Was man nicht annehmen darf:

- Zwei Bildschirme mit getrennten Zustaenden: Puffer, Verlauf und Position
  gelten je Weg, nicht ueber das Umschalten hinweg.
- `-renderer=auto` wird noch angenommen, bedeutet aber jetzt die Vorgabe
  (eigener Browser), nicht mehr "CDP fuer Webseiten".
- `:cdp` im eigenen Browser liest die Seite neu; was im Formular stand, ist
  damit weg, solange es nicht abgeschickt war.

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 13:55: die drei Reste aus 6ao.6

Commit d1dfa56.

- Formularelemente stehen jetzt an ihrer Stelle im Dokument, nicht hinter dem
  Text. An `testdata/form.html` gemessen: Überschrift, Eingabe, Knopf, Eingabe,
  Passwort, Kästchen, Auswahlliste, Notiz, Knopf, Absatz.
- Auswahllisten sind wählbar: Enter öffnet die Zeile mit den Optionen im
  Klartext ("Sprache (Deutsch, Englisch):"), die Eingabe wählt über den Text.
  Dabei zwei Eigenheiten von Obscura gefunden: es meldet keine
  `selectedOptions`, und sein `selectedIndex` bewegt sich nicht (nach dem Setzen
  von 1 stand `value` auf "en", der Index weiter auf 0). Deshalb wird die
  gewählte Option über ihren Wert gefunden, beim Setzen werden Index und Wert
  geschrieben. Gemessen: Deutsch wird zu Englisch (2 von 2).
- Ein Formularelement ohne `<form>` bekommt echte Tastendrücke
  (`Input.dispatchKeyEvent`: keyDown, char, keyUp) statt eines synthetischen
  Klicks.
- Der Test-Fake im CDP-Paket entscheidet jetzt nach der Reihenfolge der Marker,
  weil das DOM-Skript selbst `selectedIndex` nennt; ein doppelter Handler-Block
  ist weg.

Damit ist 6ao.6 wirklich zu. Offen bleibt:

1. `suntoad-6ao.5`: Puffer, Verlauf über mehrere Seiten, `:savePdf` im
   CDP-Bildschirm - dann kann `:cdp` ein vollwertiger zweiter Leser sein.
2. `suntoad-5k9`: lokale HTML-Datei ohne Titel (Engine-Weg).
3. `suntoad-cp4` und `suntoad-c2u`: der Engine bricht Absätze wortweise um.

Was man nicht annehmen darf:

- Die Auswahlliste wählt über den Optionstext, nicht über den Index: "de" findet
  Deutsch nur, weil der Text passt. Ein Tippfehler gibt "keine solche Auswahl".
- Ein Formular ohne `<form>` bekommt Enter, aber die Seite muss auf Enter hören;
  manche Seiten brauchen einen Klick auf einen Knopf.
- Zwei Bildschirme, zwei Zustände: `:cdp` liest die Seite neu.

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 14:40: Puffer im CDP-Lesebildschirm (Teil von 6ao.5)

- `:ls` zeigt jetzt die offenen Puffer (mit `*` am aktuellen), `:b 2` wechselt,
  `:bn`/`:bp` blättern, `:onew URL` oeffnet eine Seite in einem neuen Puffer,
  `:bd` schliesst den aktuellen (der letzte bleibt).
- Ein Wechsel behaelt alles, was den Puffer ausmacht: Zeilen, Leseposition,
  Verlauf und Meldung. Belegt: example.com und Feuilleton nebeneinander,
  `:b 1` zurueck auf example.com, `:bn` wieder zum Feuilleton.
- Der Verlauf des Puffers heisst jetzt `:hist`, und `:tb 2` springt dorthin -
  `:ls`/`:b` sind fuer Puffer, wie im eigenen Browser.
- Alle Puffer teilen sich einen Browser: `NewPage` oeffnet einen weiteren Tab am
  selben Endpunkt, `Close` nimmt sie mit.

Was daran noch fehlt (Rest von 6ao.5):

- `:savePdf`, `:saveHtml`, `:saveDocx` im CDP-Bildschirm. Der Weg dafuer ist
  klar (das DOM als `outerHTML` holen und durch denselben PDF-Bau schicken, der
  heute in `cmd/html2pdf` steckt), aber der Bau muss dafuer aus `package main`
  in ein eigenes Paket wandern - das ist der naechste Schritt.
- Verlauf ueber Puffer hinweg (ein Seitenverlauf wie `v` im eigenen Browser).

Was man nicht annehmen darf:

- `:onew` liest die Seite sofort; es gibt kein Tab, das nur vorbereitet wartet.
- Ein Puffer ohne Titel zeigt seine Adresse.
- Die Anzahl Puffer ist unbegrenzt; jeder kostet einen Tab im Browser.

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 15:05: Speichern im CDP-Bildschirm

Commit 60904c2.

- `:saveHtml DATEI` schreibt das lebende DOM (nach den Skripten), `:savePdf
  DATEI` baut daraus ein getaggtes PDF über `internal/pdfdoc` - denselben Bau,
  den `html2pdf` benutzt.
- Ohne Dateinamen fällt der Name auf den Titel zurück, befreit von Zeichen, die
  ein Dateiname nicht halten kann.
- Beleg: Wikipedia/Feuilleton als PDF 675 KB, 7 Seiten, `pdfinfo` sagt
  "Tagged: yes", Titel "Feuilleton - Wikipedia", Text mit `pdftotext` lesbar,
  0,9 s. `todomvc/react` gespeichert: 3 KB mit dem fertig gebauten Formular, das
  die Serverantwort nicht enthält.
- Der PDF-Bau lag schon als Paket vor; neu sind nur das Herausholen des DOM und
  das Benennen.

Damit ist vom Rest aus 6ao.5 noch offen:

1. `:saveDocx` im CDP-Weg (der DOCX-Bau hängt heute am Engine-Weg).
2. Ein Seitenverlauf über Puffer hinweg (wie `v` im eigenen Browser).

Danach bleiben die Punkte, die nichts mit dem Renderer zu tun haben:
`suntoad-cp4` und `suntoad-c2u` (die Engine bricht Absätze wortweise um),
`suntoad-5ah.11` (vannevar stilllegen, wartet auf Martin).

Was man nicht annehmen darf:

- Das PDF entsteht aus dem DOM, nicht aus dem Layout des kopflosen Browsers: das
  Layout ist wieder das der Engine. Das ist Absicht - getaggte Struktur gibt es
  nur dort.
- Bilder eines fernen Servers holt der Bau beim Setzen; ohne Netz fehlen sie.
- `:savePdf` dauert je Seite unterschiedlich (Wikipedia 0,9 s für den Bau, das
  Holen des DOM kommt dazu).

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 15:40: 6ao.5 zu - saveDocx und der Verlauf

Commit 16efc76, Ticket `suntoad-6ao.5` zu.

- `:saveDocx DATEI` baut ein Word-Dokument aus dem lebenden DOM über
  `internal/docx`, mit Bildern; Schriften nur, wenn die Seite eine Google-Schrift
  nennt. Beleg: Wikipedia/Feuilleton 324 KB, 15 Dateien im ZIP, zwei Bilder,
  Text in `word/document.xml`.
- `v` zeigt alle gelesenen Seiten des Bildschirms über alle Puffer; Enter öffnet
  die Zeile unter dem Cursor im aktuellen Puffer. Beleg: example.com und
  Feuilleton in einem Lauf.
- Fehler dabei gefunden: die erste gelesene Seite fehlte im Verlauf, weil sie nie
  durch `afterLoad` geht; jetzt nimmt `fill()` sie auf.

Der Renderer-Strang ist damit an dem Punkt, an dem er für den Alltag reicht:

- eigener Browser als Vorgabe, `-cdp`/`:cdp` auf Anfrage
- der CDP-Lesebildschirm kann folgen, zurück, Knöpfe drücken, Felder füllen,
  absenden, Puffer, Verlauf, speichern als PDF/HTML/DOCX

Bewusst offen im CDP-Weg: kein `:saveEpub`, kein Bildspeichern, kein Bearbeiten
von Textpuffern. Danach bleiben die Punkte ohne Renderer-Bezug: `suntoad-cp4` und
`suntoad-c2u` (die Engine bricht Absätze wortweise um), `suntoad-5ah.11`
(vannevar stilllegen, wartet auf Martins Wort).

Was man nicht annehmen darf:

- Schriften einer Seite, die nur lokal heißen (Menlo, Helvetica), werden nicht
  eingebettet; das steht als kurzer Zusatz in der Meldung.
- Bilder holt der Bau beim Setzen; ohne Netz fehlen sie im Dokument.
- Der Verlauf ist eine Liste, kein Baum: er zeigt die Seiten in Lesereihenfolge.

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 16:15: Umbruchvergleich Engine gegen CDP

Commit 176c1bb, Messung in `docs/messungen.md`, Ticket `suntoad-cp4` mit dem
Befund, neues Ticket `suntoad-m0n` fuer zwei Schwaechen des CDP-Wegs.

Kurz: der Ein-Wort-Fehler ist die Engine. vuejs.org bei 100 Spalten gibt in der
Engine 108 Zeilen und 56 Ein-Wort-Zeilen, die laengste Kette 40 (der Absatz
"Versatile" allein 14 Zeilen mit je einem Wort); derselbe Absatz im kopflosen
Browser ist eine Zeile mit 13 Woertern. Die Ein-Wort-Zahlen der beiden Wege sind
sonst nicht vergleichbar: der kopflose Browser setzt jede Verknuepfung auf eine
eigene Zeile, eine Sprachenliste ergibt also 14 Ein-Wort-Zeilen ohne Schaden
(an Wikipedia nachgesehen).

Zwei Unterschiede, die im CDP-Weg schlechter sind (`suntoad-m0n`):

- keine Leerzeile zwischen Absaetzen: sie kleben aneinander
- ein 70-Zeichen-Kompositum wird bei 40 Spalten zerschnitten, waehrend die
  Engine die Zeile ueberstehen laesst

Nebenfund und behoben: `st -plain -cdp <pfad>` gab null Zeilen (Pfad statt
Adresse), jetzt ueber `cdpAddress` als `file://`.

Naechster Schritt: `suntoad-m0n` bauen (Leerzeile zwischen Absaetzen, lange
Woerter nicht trennen) - beide Punkte sind im Umbruch des CDP-Wegs zu Hause, also
in `internal/render/cdp/ax.go`.


## Stand 2026-11-27, 18:55: m0n zu - Leerzeile und lange Woerter im CDP-Weg

Commit 56ec49b, Ticket `suntoad-m0n` zu, Messung in `docs/messungen.md`
nachgezogen.

- Jede Zeile trägt jetzt ihr Element (`Line.Tag`); `blankBefore` setzt eine
  Leerzeile zwischen Absätze und Überschriften, aber nicht vor Verknüpfungen,
  Knöpfen, Tabellenzellen und nicht zwischen Listeneinträgen. Navigation und
  Tabellen bleiben zusammen.
- Ein Wort, das nicht in die Zeile passt, wird nicht mehr zerschnitten: es steht
  allein, die Zeile läuft über die Breite - genau wie bei der Engine.
- Beleg: dieselbe Kontrollseite bei 40 Spalten ist in beiden Wegen jetzt gleich
  (Kompositum ungeteilt, Leerzeile zwischen den Absätzen); Wikipedia/Feuilleton
  im CDP-Weg 322 Inhaltszeilen und 34 Leerzeilen statt 0.

Damit ist der Umbruchvergleich abgeschlossen: der Ein-Wort-Fehler bleibt ein
Engine-Fehler (`suntoad-cp4`), die beiden Schwächen des CDP-Wegs sind weg.

Nächste Schritte, wenn es weitergehen soll:

1. `suntoad-c2u`: den Engine-Fehler upstream melden, mit dem Absatzbeispiel aus
   `docs/messungen.md` (14 Zeilen gegen 1) und einem minimalen HTML, das den
   Fehler zeigt - das minimale Beispiel fehlt noch.
2. `suntoad-5qb`: Engine-Klon auf v0.49.0 ziehen (Rückstand v0.48.0).
3. `suntoad-jil`: den interaktiven Bildschirm in einem echten Windows-Fenster
   prüfen.

Was man nicht annehmen darf:

- Eine Zeile kann jetzt breiter als das Fenster sein; der Text ist vollständig,
  die Anzeige schneidet nur ab.
- Die Leerzeilen hängen am Element: wo eine Seite ihre Absätze als DIV ohne P
  baut, bleibt es beim Block ohne Luft.
- Die Zahl der Leerzeilen ist zwischen den Wegen nicht vergleichbar (der CDP-Weg
  stellt mehr Elemente als eigene Zeile).

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 19:20: die beiden Bug-Tickets bearbeitet

Commits d7c8d8a (0qg) und be80740 (cp4-Bericht).

0qg ist zu

- Vor dem Bildschirm wird unter Windows geprüft, ob eine Ein- und Ausgabekonsole
  da ist. Fehlt sie: Meldung im Klartext, exit 1. Gemessen durch die WSL-Pipe,
  in unter einer Sekunde; Gegenprobe `-plain` läuft weiter
- Nebenfund, der wichtiger war: der Windows-Build war seit der CDP-Arbeit
  kaputt (Unix-Systemaufrufe in launch.go und sweep.go). Jetzt getrennte
  Dateien für Unix und Windows (process_*, sweep_*), `GOOS=windows` baut wieder

c2u ist zu, cp4 hat jetzt seine Ursache

- Der Ein-Wort-Umbruch hängt an den Web-Schriften: die Engine nimmt die erste
  @font-face-Regel einer Familie und ignoriert unicode-range. Fehlen die
  Glyphen in dieser Datei, steht jedes der ersten Wörter allein
- Belege: eine Regel mit lateinischen Glyphen 2 Zeilen / 0 einwortig, cyrillisch
  statt lateinisch 5 / 4, Reihenfolge entscheidet; unter 20 px kein Fehler, ab
  20 px jeder Lauf
- Die echte Seite lokal (CSS und 14 woff2 als data:-URLs) bricht wie im Netz:
  108 Zeilen, 56 einwortig bei 100 Spalten, stabil über fünf Läufe
- Abnahme in einem Befehl: `scripts/repro-fontfaces.py`
- Die Engine kennt die Grenze selbst: FIDELITY.md zu LoadFontFaces sagt, dass
  unicode-range nicht modelliert ist und die erste erfolgreiche Regel gewinnt

cp4 bleibt offen, und das ist eine Entscheidung Martins

Drei Wege, alle ehrlich:

1. liegen lassen: der Fehler ist beschrieben, upstream bekannt, der Pin wird
   beim nächsten Update gezogen und die Seite neu gemessen
2. den Engine-Klon selbst um ein unicode-range-Modell erweitern: ein echter
   Eingriff in ein fremdes Repository, der beim nächsten Klon verloren ist
3. bei uns vor der Engine eingreifen: nur eine @font-face-Regel je Familie
   durchlassen. Dafür müssten wir das CSS der Seite selbst holen und einbetten -
   viel Eigenbau für einen Fremdfehler

Was man nicht annehmen darf:

- 0qg ist nur unter Windows geprüft, mit der gebauten st.exe durch die
  WSL-Pipe; ein echtes Konsolenfenster (jil) steht weiter aus
- Der Repro-Befehl braucht Netz, um zwei Schriftdateien zu holen
- Der Fehler betrifft nur Seiten mit mehreren @font-face-Regeln je Familie und
  Schriftgrößen ab 20 px; die meisten Textseiten bleiben richtig

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0, `GOOS=windows go build ./cmd/st` baut.


## Stand 2026-11-27, 20:05: cp4 dokumentiert zu, der Rest abgearbeitet

Commits 7882ddb, 5e2d7e5, 70bcb8f, 7da1c98.

Entscheidung Martin: der Ein-Wort-Fehler ist upstream bekannt, wir
dokumentieren ihn und belassen es dabei. `suntoad-cp4` ist damit zu (Begründung
im Ticket), der Bericht steht in `docs/design/engine-linewrap.md`, die Abnahme
läuft mit `scripts/repro-fontfaces.py` in einem Befehl.

Fertig in dieser Runde

- 0qg (gestern offen): st.exe sagt ohne Konsole, was fehlt, und endet mit
  exit 1; der Windows-Build war dabei kaputt und baut wieder
- 5qb: Engine-Klon auf v0.49.0, Prüfkette grün, Abnahme gemessen (vuejs.org
  108 Zeilen / 56 einwortig, unverändert - wie erwartet)
- 6ao.7 Punkt 1: Tabellenzeilen sind Zeilen, Zellen mit " | " verbunden; der
  DOM-Auszug nummeriert Tabellenzeilen. Belegt an probe.html und an Wikipedia
  (Liste der Staaten Europas: 101 Zeilen mit " | ")
- 6ao.7 Punkt 3: Textverlust gemessen (`scripts/measure-text.py`) - der CDP-Weg
  liest mehr, nicht weniger (+22 % Wikipedia, +37 % vuejs.org); die Zahlen
  stehen samt Grenze in `docs/messungen.md`
- 6ao.7 und dsj neu geschrieben: sie nennen jetzt den echten Rest (Ref als
  Schlüssel; Schreiber hinter die Naht) statt des überholten Plans

Offen

1. `suntoad-6ao.7` Punkt 2: Ref als stabiler Schlüssel über Lesevorgänge
2. `suntoad-jil`: Bildschirm in einem echten Windows-Fenster - gestartet, Martin
   liest mit; das Urteil steht aus
3. `suntoad-5bh`: Ersatzschriften bündeln (Vorgabe: Nachladen bleibt Standard,
   Bündeln als Option). Offen ist die Bauform: eigenes Binary oder Build-Tag
4. `suntoad-dsj`: Schreiber (pdfdoc, docx, epub) hinter die Naht ziehen
5. `suntoad-5ah.11`: vannevar stilllegen - Martins Entscheidung

Was man nicht annehmen darf:

- Der Windows-Lauf von jil geht über den WSL-Pfad (\\wsl.localhost\golang\tmp);
  ein echtes `C:`-Verzeichnis ist für einen Dauertest besser
- Die Textverlust-Zahl sagt nur, dass nichts verschwindet, nicht dass mehr Text
  besser liest
- Die Engine-Abhängigkeiten (goja, regexp2, metal) sind mit dem Pin auf neuere
  Versionen gehoben; alle drei waren vorher schon im Baum

Pruefkette: gofmt leer, build, vet, test ./... grün (35 Pakete),
`scripts/build.sh` exit 0, `GOOS=windows go build ./cmd/st` baut.


## Stand 2026-11-27, 20:45: Gegenkontrolle CDP gegen Engine, als PDF

Commit 9c417ba (plus 5d76288, e3c8533).

Entscheidungen dieser Runde

- der Engine-Renderer bleibt der Dokument-Renderer; "nicht loesen". Aufgezeichnet
  in renderer.md, samt den gemessenen Zahlen von vorher (5641 von 46127 Zeilen
  beruehren die Engine, davon textlayer zu 100 Prozent)
- Schriften werden nicht gebuendelt (21,9 MB). Nachladen mit SHA-256 ist schon
  der Standard (internal/ocr/models, `st -fetch-ocr-models`), 5bh ist damit zu
- das vannevar-Ticket ist geloescht; vannevar bleibt unangetastet

Gebaut: -pdf FILE, die Gegenkontrolle

    st        -pdf FILE URL|FILE     getaggtes PDF ueber die Engine
    st -cdp   -pdf FILE URL|FILE     getaggtes PDF ueber den kopflosen Browser

- cmd/st/pdfout.go, ein Schalter fuer beide Wege, `browser.Page.HTML()` dafuer
  neu als Zugang zum Quell-HTML
- Tests offline: TestPDFOutOfALocalFile, TestPDFOutSaysWhenThereIsNothingToBuild
- Messung (docs/messungen.md): Wikipedia Feuilleton in beiden Wegen 6 Seiten,
  tagged, 1515 Woerter, 10638 Zeichen, ein Verweis Unterschied, 1,3 s gegen 3,9 s
- Grenze im Text: gleicher Text heisst nicht gleiches Layout; das PDF wird in
  beiden Wegen neu gesetzt

Offen

1. `suntoad-6ao.7` Punkt 2: Ref als stabiler Schluessel ueber Lesevorgaenge
2. `suntoad-dsj`: Schreiber (pdfdoc, docx, epub) hinter die Naht - jetzt
   ausdruecklich ohne die Absicht, den Renderer zu loesen, sondern nur als
   Ordnung
3. Ein Gegenkontrolle-Lauf auf einer Seite, die ohne Skripte leer ist, waere die
   interessantere Messung als Wikipedia (dort sind beide Wege gleich)

Pruefkette: gofmt leer, build, vet, test ./... gruen (35 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-27, 21:30: Artikelansicht und Formeln

Commits 3899b78 (Handoff), 515f3be (Artikelansicht), 4251783 (Formeln).

Artikelansicht (suntoad-ztf, zu)

- `:display artikel` und `st -plain -read URL`: nur der Artikel, eigene Zeilen,
  eigener Index, Suche und Sprungtasten wie in jeder Ansicht
- Portiert aus lait pkg/webfetch: readeck go-readability (MIT, Go-Port von
  Mozillas Readability.js) mit der Notbremse - unter 40 Prozent der Woerter gilt
  die Auswahl als Fehlgriff und die Seite bleibt ganz
- Messung: Wikipedia Feuilleton 264 auf 156 Zeilen, vuejs 168 auf 116,
  go.dev 2624 auf 2355, heise-Startseite abgelehnt (Netz greift)

Formeln (suntoad-hhx, zu)

- `internal/mathml`: MathML zu LaTeX vor dem Lesen, im Markdown-Weg und vor der
  Extraktion; `unescapeMath` gegen die Markdown-Schraegstriche
- Messung: Wikipedia Standardabweichung 101 Formelzeilen in der Artikelansicht,
  Beleg `$\sqrt{\frac{9+1+1+1+0+0+4+16}{8}}$` statt der Zahlenkette

Was offen bleibt

1. `suntoad-6ao.7` Punkt 2: Ref als stabiler Schluessel ueber Lesevorgaenge
2. Fussnoten als Markdown-Fussnoten (Punkt 3 der Defuddle-Notiz) - im
   Artikel-Weg bleiben sie als Zahlen im Text stehen
3. Tabellen im Markdown-Schreiber (Punkt 2 der Notiz): htmlmd verliert
   Tabellenzeilen, wo Defuddle sie behaelt
4. `suntoad-dsj`: Schreiber hinter die Naht, ausdruecklich nur als Ordnung

Was man nicht annehmen darf

- Die Notbremse misst Menge, nicht Richtigkeit: eine Seite, die fast nur aus
  Navigation besteht, hat dann die Navigation als "Artikel". Auf Nachrichten-
  Startseiten greift sie und laesst die Seite ganz
- Die Leseansicht der Engine zeigt weiter ihre eigenen MathML-Zeichen; LaTeX
  gibt es im Markdown- und Artikel-Weg
- Defuddle wurde nicht portiert; es gibt keinen Go-Port und die Notiz riet davon ab

Pruefkette: gofmt leer, build, vet, test ./... gruen (36 Pakete, internal/mathml
neu), `scripts/build.sh` exit 0.


## Stand 2026-11-28, 04:30: Fussnoten, Tabellen geprueft

Commits 9bf2916 (Fussnoten), 43d4b3d (Tabellen-Befund).

Fussnoten (suntoad-cds, zu)

- `internal/footnotes`: `[^n]` im Text, `[^n]: Text` am Ende; der Notiz-Eintrag
  verschwindet, aber nur wenn er einen Rueckpfeil traegt
- `unescapeFootnotes` nimmt die Markdown-Schraegstriche von den Klammern
- neu: `st -plain -display read|md|html|artikel URL` - eine Ansicht ohne Bildschirm
- Messung: Feuilleton 5 Definitionen, Marker `[^1]`/`[^2]`, keine Rueckpfeile

Tabellen (suntoad-9tq, offen - Entscheidung Martins)

- Punkt 2 der Defuddle-Notiz galt fuer html-to-markdown ohne Tabellen-Plugin;
  unser `internal/htmlmd` gibt Tabellen richtig aus (probe.html, 275 Zellenzeilen
  auf der Wikipedia-Staatenliste bei 120 und 200 Spalten)
- was auffaellt: eine Zeile breiter als das Fenster wird umbrochen, die
  Fortsetzung beginnt mit " | ", und eine siebenfeldrige Kopfzeile sieht dann wie
  mehrere Zellen aus
- zwei Wege, beide mit Preis: ungebrochen lassen (Bildschirm schneidet ab, der
  Screenreader bekommt den Rest nicht) oder je Zeile ein Feld pro Zeile
  (schmal gut lesbar, Zeilenzusammenhang verloren)

Offen

1. `suntoad-9tq` Tabellenumbruch - Martins Entscheidung
2. `suntoad-6ao.7` Punkt 2: Ref als stabiler Schluessel ueber Lesevorgaenge
3. `suntoad-dsj`: Schreiber hinter die Naht (nur Ordnung)

Danach ist die Defuddle-Notiz abgearbeitet: MathML zu LaTeX (zu),
Tabellen (geprueft, Umbruch offen), Fussnoten (zu), Nachlade-Aufloesung (der
CDP-Weg deckt das ab).

Pruefkette: gofmt leer, build, vet, test ./... gruen (37 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-28, 11:00: breite Tabellen senkrecht (suntoad-045 zu)

Commit 0a2f585.

Entscheidung Martins: senkrechte Form mit Feldnamen. Gebaut in beiden Wegen:

- Markdown: `flattenWideTables` setzt die Tabelle im DOM um - eine Zelle kann
  einen Zeilenumbruch enthalten, im Markdown-Text schnitte ein Schnitt an "|"
  durch Zellen
- CDP: `setTablesUpright` in `wrapLines`, die Kopfzeile traegt dort "TH", damit
  die Spaltennamen bekannt sind
- eine Tabelle, die ins Fenster passt, bleibt Tabelle; sonst je Zeile ein Block,
  je Feld eine Zeile "Feldname: Wert"
- nur regelmaessige Tabellen (eine Kopfzeile, keine verbundenen Zellen, gleiche
  Zellenzahl in jeder Zeile). Wikipedias Staatenliste hat rowspan/colspan und
  bleibt Raster - dort stuenden Werte sonst unter falschem Namen; ihre
  Fortsetzungszeilen tragen jetzt vier Leerzeichen Einzug

Belege: testdata/wide-table.html bei 40 Spalten senkrecht, bei 100 Spalten
Raster, in beiden Wegen; Tests `TestWideTableIsSetUpright` in
internal/browser und internal/render/cdp.

Damit ist die Defuddle-Notiz abgearbeitet: MathML (zu), Fussnoten (zu), Tabellen
(zu, mit der Einschraenkung oben), Nachlade-Aufloesung (deckt der CDP-Weg ab).

Offen

1. `suntoad-6ao.7` Punkt 2: Ref als stabiler Schluessel ueber Lesevorgaenge
2. `suntoad-dsj`: Schreiber hinter die Naht (nur Ordnung)
3. Neue Ansicht `-display` steht in der Hilfe; eine kurze Beschreibung im
   Handbuch fehlt noch (README oder docs/design/artikelansicht.md ist da)

Pruefkette: gofmt leer, build, vet, test ./... gruen (37 Pakete),
`scripts/build.sh` exit 0.


## Stand 2026-11-28, 22:00: Ref-Schluessel und Stufe-2-Entwurf

Commits eeb9d1c (Ref), a35fe39 (Entwurf).

Ref haelt ueber einen Umbau (suntoad-6ao.7 zu, damit auch der Epic-Punkt)

- die Ref-Nummer lebt auf `window.__stRefSeq`; ein Element mit `data-st-ref`
  behaelt seine Nummer ueber Lesevorgaenge
- ein Relayout zaehlt nicht als neuer Lesevorgang (`RefGen` bleibt), ein Klick
  oder ein neues Dokument schon - sonst verweigert die Ansicht das Tippen in ein
  Feld, das noch dasteht
- Click, SetText, SubmitField, SetChoice haengen alle an `data-st-ref`
- live belegt: `TestLiveRefsSurviveARelayout` (Obscura, testdata/form.html):
  Feld "Suchbegriff" behaelt Ref 2 ueber 80 auf 40 Spalten und nimmt danach Text
  an; ein nie vergebener Ref wird nicht geklickt
- Doku: docs/design/renderer.md, "Der Ref-Schluessel haelt ueber einen Umbau"

Stufe 2 (suntoad-dsj zu, Entwurf, kein Code)

- `docs/design/ui-schichten.md`: Befund - die Schreiber (pdfdoc, docx, epub)
  nehmen schon HTML als Bytes, dreimal da ist der Weg dorthin (cdpsave.go,
  pdfout.go, convert.go), und docread ist von keinem der beiden Wege erreichbar
- Schnitt: `doc.Document` mit `FromPage`/`FromFile`, `docout` mit PDF/DOCX/HTML
  aus einem Eingang, plus die sechs Punkte, die die Naht wirklich braucht
- vier Tickets geschnitten: suntoad-dcw (internal/doc, zuerst), suntoad-sg3
  (docout), suntoad-5zm (cmd/st benutzt beide), suntoad-dh0 (Punkte nach
  renderer.md); Abhaengigkeiten gesetzt
- offene Frage im Dokument: bleibt `pdfdoc.BuildURL` ein eigener Eingang in
  docout (vermutlich ja - doppeltes Setzen kostet Zeit und gewinnt nichts)

Naechster Schritt: suntoad-dcw bauen (klein, offline pruefbar).

Pruefkette: gofmt leer, vet, test ./... gruen (37 Pakete), `scripts/build.sh`
exit 0. Arbeitsbaum sauber.


## Stand 2026-12-01, 09:00: Naht gebaut (doc, docout), Renderer gemessen

Commits f77d15a (Naht), dazu der Renderer-Vergleich in docs/messungen.md.

Naht, drei Tickets zu

- `internal/doc`: `Document {HTML, Base, Title}`, `Page`, `FromPage`,
  `FromFile` (docread entscheidet weiter), `TitleOf`, `PlainText`
- `internal/docout`: `PDF`, `PDFWith`, `DOCX`, `HTMLFile`, `Name`, `FileName`;
  Dateinamen-Regeln und Bildlader sind aus cmd/st hierher gewandert
- `cmd/st`: `:savePdf/:saveDocx/:saveHtml`, `-pdf` und `any2pdf` gehen ueber
  beide; `docName`, `absName`, `loadImage` sind aus cmd/st verschwunden
- `any2html` und `any2md` bleiben bei docread (schreiben eine Datei, kein
  Dokument, und brauchen die Bildliste) - im Entwurf notiert
- Beleg: `st -pdf` und `st any2pdf` auf testdata/probe.html ergeben beide 34684
  Bytes, 139 Zeichen, 1 Verweis

Renderer-Geschwindigkeit (docs/messungen.md)

    example.com         Engine 0,3 s     CDP 1,2 s
    Wikipedia           Engine 3,1 s     CDP 3,6 s
    earthsky.org        Engine 19,6 s    CDP 6,7 s

Leichte Seiten: Engine. Volle Seiten: Obscura deutlich vorne, weil der Browser
schon gerendert hat und nur noch das DOM gelesen wird.

Offen

1. `suntoad-dh0`: die sechs Punkte der Naht nach `docs/design/renderer.md`
   schreiben (Text, klein)
2. Neue Ansicht `-display` steht noch nicht im Handbuch/README

Pruefkette: gofmt leer, build, vet, test ./... gruen (39 Pakete),
`scripts/build.sh` exit 0. Arbeitsbaum sauber.


## Nachtrag 01.12. 10:50: README ist auf Stand

Commit 624e1a4. Neu im README: der Abschnitt "Ansichten" (read, md, html,
artikel; `:display`, `-display`, `-read`; Notbremse der Artikelansicht; LaTeX;
senkrechte Tabellen) und "Der zweite Renderer" (-cdp auf Anfrage, lebendes DOM,
-pdf als Gegenkontrolle, gemessene Zeiten). Hilfe im Programm nennt jetzt auch
`artikel`.

Damit ist der UI-Strang ohne offene Textreste: Epic 5ah bleibt nur als Klammer
offen.

Offen bleibt: `suntoad-dh0` (die sechs Naht-Punkte nach renderer.md).


## Stand 2026-12-01, 11:05: Aufraeumen erledigt

Commit 8a363cb.

- docs/design/renderer.md: die sechs Punkte, die die Naht braucht, an einer
  Stelle (Settle, Refs, Relayout als Rueckruf, lebendes DOM, Puffer-Zeilen,
  Schreibfehler als Meldung). suntoad-dh0 zu.
- docs/design/terminal-browser.md: der Abschnitt "Offene Fragen" vom 19.11. auf
  Stand gebracht. Entschieden bzw. gebaut: Breite (Terminalbreite, Tabellen
  senkrecht), Formulare bis auf Mehrfachauswahl und Datei-Upload, JavaScript
  (zwei Wege statt Schalter), Cookies im Profil, Abnahme bei DuckDuckGo lite,
  ein Kommando st. Offen bleiben nur diese zwei Formularfaelle.
- docs/design/artikelansicht.md: veraltete Ticketnummer und offene Frage
  ersetzt; die Tabellenfrage ist suntoad-045 und gebaut.

Damit ist kein Ticket mehr offen ausser den drei Epics als Klammern
(suntoad-ihr, 5ah, 6ao).

Naechste sinnvolle Schritte

1. doppelbreite Zeichen messen (CJK, Emoji, Kombinationszeichen) - die benannte
   Grenze in terminal-browser.md ist ungemessen
2. Chrome als dritte Renderer-Fassung, geprueft an den sechs Naht-Punkten
3. NVDA-Durchgang des ganzen Bildschirms, Abnahme mit Martin

Pruefkette: gofmt leer, vet, test ./... gruen, `scripts/build.sh` exit 0,
Arbeitsbaum sauber.


## Stand 2026-12-01, 12:00: Epics zu, doppelbreite Zeichen gemessen und behoben

Commits: edfdb52 (doppelbreite Zeichen), davor README und Aufraeumen.

Tickets

- geschlossen: suntoad-ihr, suntoad-5ah, suntoad-6ao (Klammern, alle Kinder waren
  zu), suntoad-7xu
- neu: suntoad-7xu (zu, doppelbreite Zeichen), suntoad-6x6 (NVDA-Durchgang, P2),
  suntoad-pdk (dritte Renderer-Fassung mit echtem Chrome, P3), suntoad-p39
  (Mehrfachauswahl und Datei-Upload, P4)

Doppelbreite Zeichen (suntoad-7xu, Zahlen in docs/messungen.md)

Drei Fehler, alle behoben:

1. `wrapRunes` (Markdown-Ansicht) und `splitText` (CDP) zaehlten Runen statt
   Spalten; 40 japanische Zeichen sind 80 Spalten.
2. Der CDP-Weg brach innerhalb eines Worts nie - richtig fuer Deutsch (m0n),
   falsch fuer Japanisch ohne Leerzeichen: ein Absatz ging als eine Zeile
   hinaus. Jetzt bricht er im Wort, wenn im Fenster ein breites Zeichen steht.
3. Der CDP-Weg las Stylesheets als Seitentext (1496 von 5306 Zeilen auf
   ja.wikipedia.org). Jetzt sammelt `visibleText` ohne SCRIPT/STYLE/NOSCRIPT/
   TEMPLATE/SVG; die Seite hat 3812 Zeilen statt 5306 (Engine 3126).

Belege: `testdata/mixed-width.html` und ja.wikipedia.org in vier Wegen; sechs
neue Tests. Offen und benannt: lange URL wird nicht zerschnitten (67 Zeilen zu
breit bei 40 Spalten, 13 bei 80), Kinsoku fehlt, Bildbeschreibungen der
Engine-Leseansicht ungebrochen (2 Zeilen).

Naechster Schritt

Der naechste eigene Schritt ist offen: suntoad-6x6 (NVDA, braucht Martin),
suntoad-pdk (Chrome), suntoad-p39 (seltene Formularfaelle). Wenn nichts davon
gerufen wird, ist die naheliegende Arbeit: die gebrochene URL-Frage entscheiden
(zerschneiden oder nicht) und Kinsoku als Grenze in terminal-browser.md
festhalten.

Pruefkette: gofmt leer, vet, test ./... gruen, `scripts/build.sh` exit 0.


## Stand 2026-12-01, 13:45: Adressen lesbar (suntoad-mgg zu)

Commit 1244b68. Martins Entscheidung vom Nachmittag: Adressen im Seitentext
zurueckuebersetzen, lange in der Mitte kuerzen (Anfang und Ende bleiben, ein
Verweis bleibt), und nach einer Adresse umbrechen.

- `internal/urltext`: `Decode` (UTF-8 aus %XX), `Shorten` (Auslassung in der
  Mitte), `Display`, `IsURL`
- CDP: `isolateAddresses` macht aus Text-Adresse-Text drei Zeilen; die Adresse
  behaelt Link und Ref
- Engine-Leseansicht: `readableAddresses` macht eine Zeile, die ganz aus einer
  Adresse besteht, lesbar
- gemessen: ja.wikipedia.org, CDP 13 zu breite Zeilen bei 80 Spalten (bis 207)
  und 67 bei 40, danach 0; Fixture testdata/reference.html in beiden Wegen

Nebenbefund, dokumentiert und nicht gepatcht: die Engine-Leseansicht verliert
japanischen Text ("コトバンクより2026年11月16日閲覧。" kommt als "20261116" an),
der CDP-Weg zeigt ihn vollstaendig. Das ist eine Engine-Schwaeche bei der
Glyphenzuordnung; nach der Regel vom 2026-11-27 wird sie dokumentiert.

Offene Tickets: suntoad-6x6 (NVDA, P2), suntoad-pdk (Chrome, P3), suntoad-p39
(Mehrfachauswahl und Datei-Upload, P4).

Pruefkette: gofmt leer, vet, test ./... gruen, `scripts/build.sh` exit 0,
Arbeitsbaum sauber.


## Stand 2026-12-01, 17:20: Formulare vollstaendig (suntoad-p39 zu)

Commit 5e8eaec. Die zwei seltenen Formularfaelle sind gebaut, in beiden Wegen.

Engine-Weg
- `textlayer`: `select[multiple]` ist ein eigener Feldtyp
- `browser.Field`: `Options`, `optionValues`, `Chosen`, `Path`; die Zeile zeigt
  alle gewaehlten Werte ("[Mehrfachauswahl: Faecher: Mathe, Physik (2 von 3)]")
  und den Dateipfad
- `Page.Submit`: die Auswahl geht als mehrere Parameter hinaus, eine Datei ueber
  `fetch.PostMultipart` (neu: multipart mit Dateipart, Type-Erkennung, Quoting)

CDP-Weg
- `fieldEntry` kennt `multiselect` und `file`
- `SetChoices` (Flags setzen, kein value-Schreiben) und `SetFiles`
  (`DOM.setFileInputFiles`)
- Lesebildschirm: Mehrfachauswahl fragt Zahlen mit Komma, Dateifeld einen Pfad

Obscura-Eigenheiten, gemessen und im Code vermerkt: `select.multiple` fehlt
(`hasAttribute` entscheidet), `select.selectedOptions` fehlt (TypeError),
`select.value = ...` setzt eine Mehrfachauswahl auf einen Wert zurueck.

Belege: `internal/browser/multi_test.go` gegen einen echten HTTP-Server
(multipart, `fach=m` und `fach=p`, Datei mit Namen und Inhalt, leeres Textfeld
als leerer Wert), `internal/render/cdp/live_multi_test.go` gegen Obscura (beide
Annahmen halten), `testdata/multi.html` in beiden Wegen.

Nicht gemessen: der CDP-Weg bis zu einem Server (nur bis zum Browser); Obscura
blockiert lokale Adressen ohne `--allow-private-network`.

Pruefkette: gofmt leer, vet, test ./... gruen, `scripts/build.sh` exit 0.

Offene Tickets: suntoad-6x6 (NVDA, P2), suntoad-h9u (Engine-Textverlust bei
Japanisch, P3), suntoad-pdk (Chrome, P3).


## Stand 2026-12-02, 12:55: Agenten-Sitzungen in st (erster Durchstich)

Commits: edb1271 (Leser), 386b18a (Faltung), ca7ca85 (Enter), cadeb1b (Baum),
e1488a1 (mehrzeilige Eingabe), 30132b4 (Gruppennamen), 6259a58 (Waehler).

Gebaut und belegt

- internal/transcript: Claude-Code-Sitzungen lesen (Prompt, Prosa, Denken,
  Werkzeugaufruf mit Ergebnis). Buchhaltung wird verworfen und gezaehlt.
  docread erkennt das Format an den Bytes (sessionId plus ein Merker), damit
  ein fremdes JSONL nicht als Gespraech gelesen wird.
- cmd/st/aiview.go: die Sitzung wird aus ihren Bloecken gebaut, nicht durch die
  Engine - nur so gehoert jede Zeile zu einem Block und kann gefaltet werden.
  Baumdreistufig: Laeufe gleicher Art, Uebergruppe "Weitere Ausgaben" (Werkzeug
  und Denken in Zeitfolge), fruehere Zuege als geschlossene Gruppe mit
  Zeitspanne. Werkzeug und Denken standardmaessig zu (Martins Entscheidung).
  Tasten: Enter auf der Kopfzeile, za/zo/zc/zR/zM; z allein nennt sie.
- internal/ui/prompt: Multi-Zeile. Enter macht eine Zeile, Ctrl+D sendet,
  Ctrl+Enter sendet nur wo das Terminal den Modifier meldet (im tmux nicht -
  ungemessen bleibt, ob kitty-Protokoll das hier loest). Kommandos werden beim
  Absenden auf eine Zeile gebracht.
- internal/sessions + cmd/st/aisessions.go: Waehler. st -ai claude zeigt die
  Sitzungen des aktuellen Verzeichnisses, a zeigt alle, Enter oeffnet. Claude
  liest ~/.claude/projects, die letzte Aussage aus den letzten 256 KB. hermes
  und lait lesen ihre sqlite ueber sqlite3 -readonly.

Messungen

- 4,1-MB-Sitzung: 6192 Zeilen, ohne Engine-Satz, Picker-Liste ohne spuerbare
  Wartezeit (nur die letzten 256 KB je Datei).
- tmux belegt: Liste -> Enter -> 310 Bloecke, Fruehere Interaktionen zu,
  Enter oeffnet sie, Werkzeugbloecke zu, za oeffnet an ihrer Stelle.

Offen und benannt

- Sitzungen aus einer Datenbank (hermes, lait) lassen sich noch nicht OEFFNEN:
  der Waehler zeigt sie, Enter sagt, dass der Leser fehlt. Claude ist der
  vollstaendige Weg.
- Kein Live-Aufruf: gelesen wird eine abgeschlossene Sitzung.
- Kein "voriger/naechster Zug" als Sprung; fruehere Zuege oeffnen sich nur als
  ganze Gruppe oder gar nicht.
- sqlite3 ist eine Annahme im PATH; ohne es sagen hermes/lait es ehrlich.

Naechster Schritt: Live-Aufruf (claude -p --output-format stream-json) oder
erst der Datenbank-Leser fuer hermes.

## Stand 2026-12-02, 13:05: Live gegen hermes ueber ACP

Gebaut und belegt

- internal/acp: Client fuer das Agent Client Protocol. JSON-RPC 2.0, eine
  Nachricht je Zeile, ueber stdin/stdout eines Kindprozesses. initialize
  (protocolVersion 1), session/new (cwd, mcpServers), session/prompt
  (Rueckkehr bei end_turn), und session/update als Benachrichtigung waehrend
  der Zug offen ist: agent_message_chunk, agent_thought_chunk, tool_call,
  usage_update. session/request_permission wird beantwortet.
  Gemessen gegen hermes acp 0.22.5 am 02.12. mit einem Python-Probe
  (Skript: /root/.hermes/cache/scratch/acp_probe.py).
- cmd/st/live.go: st -ai live:hermes. Der Agent laeuft in eigener Goroutine;
  seine Meldungen werden in eine Warteschlange gelegt und ueber
  Screen.PostEvent geweckt, angewendet wird nur auf dem Hauptgoroutine - so
  zeichnet nie ein Draw waehrend ein Chunk ankommt. ':' schreibt die Nachricht,
  Ctrl+D sendet; ':!' bleibt fuer die Befehle des Browsers. Denken und Werkzeug
  starten zugeklappt, der Cursor folgt der neuesten Antwort.

Belegt in tmux (drei Laeufe)

- "Antworte mit genau einem Wort: bereit" -> "bereit" erscheint gestreamt.
- "Nenne in einem Satz, was suntoad ist." -> Antwort gestreamt, Denkblock
  "[+] Denken (3 Zeilen)" zugeklappt, Statuszeile danach "bereit, : schreibt
  die naechste Nachricht".

Fehler beim Bauen, beide behoben

- Die Begruessung einer Live-Sitzung landete in "Fruehere Interaktionen". Jetzt
  zaehlt ein Zug nur als Interaktion, wenn der Besucher darin gesprochen hat.
- Die Statuszeile blieb auf "gesendet, der Agent arbeitet" stehen; der
  Zugabschluss setzt sie jetzt.

Offen und benannt

- Freigaben werden ohne Rueckfrage mit allow_once beantwortet. Ein
  Freigabedialog im Browser fehlt; die Regel steht an einer Stelle
  (live.go, Permission-Handler).
- Nur hermes: lait hat keinen ACP-Server, claude braucht seinen Adapter.
- Kein Abbrechen eines laufenden Zuges (session/cancel fehlt).
- Kein Zuruecknehmen einer Nachricht, keine Modellwahl, keine Plaene
  (sessionUpdate plan wird verworfen).

## Freigaben: abgelehnt bis zum Dialog (suntoad-drt, P1)

Jede session/request_permission wird mit reject_once beantwortet. Grund: ein
blinder Bediener sieht nicht, was der Agent angelegt hat; ein Testlauf hat ohne
Rueckfrage eine Datei geschrieben. Die Ablehnung steht mit Dateiname und
Ticketnummer im Gespraech. Belegt in tmux: Schreibauftrag -> abgelehnt, keine
Datei entstanden (weder im Projekt noch im Scratch-Verzeichnis), der Agent
antwortet danach normal.

Offen: der Dialog (Titel, Befehl, Optionen einmal/immer/ablehnen, tastatur-
bedienbar, vorlesbar). Die Regel steht an einer Stelle: cmd/st/live.go.

## Freigabe-Dialog (suntoad-drt geschlossen)

Eine Anfrage wird eine Seite: Titel, Ziel, Art, dann die Antworten als
nummerierte Zeilen - einmal, in dieser Sitzung, immer, ablehnen. Enter auf einer
Zeile antwortet, Esc lehnt ab. Timeout (10 Min) und ein beendeter Agent zaehlen
als Nein; Schweigen ist nie Erlaubnis.

Stufen: ACP kennt nur allow_once und deny (gemessen). Sitzung und immer sind
unsere eigenen Scopes in internal/perm, gespeichert in <profil>/permissions.json,
benannt nach Harness|Werkzeug|Ziel. Dem Agenten wird allow_once geantwortet.

Belegt in tmux: vier Zeilen im Dialog; "Immer erlauben" schreibt und legt den
Grant ab; nach Neustart keine Frage mehr fuer dieselbe Datei; anderer Name
wird weiter gefragt; Esc lehnt ab und kehrt ins Gespraech zurueck.

BEFUND, der ein eigenes Ticket braucht: Ablehnen ist kein Wall. Nach einer
abgelehnten Bearbeitung hat hermes die Datei ueber das Terminal geschrieben -
ohne Freigabeanfrage. Was der Agent ohne Anfrage tun darf, entscheidet der
Agent, nicht st. Zu pruefen: hermes' Freigabemodus im ACP (alle Werkzeuge
anfragen lassen), damit Ablehnen wirklich bedeutet, dass nichts passiert.

## Freigabe: die Anfrage selbst ist die Wahrheit (89bf7c0)

Der Dialog baut seine Zeilen aus den Optionen, die der Agent schickt - in seiner
Reihenfolge, mit seiner optionId, nur die Namen uebersetzt. Ein bekannter Name
kommt aus der ID, nicht aus dem kind: hermes schickt allow_session mit
kind allow_always, weil ACP keinen Sitzungs-Kind kennt.

Eigene Zeilen ("st merkt es sich") nur, wenn der Agent nichts Dauerhaftes
anbietet (der Bearbeiten-Weg schickt nur allow_once und deny). Esc nimmt die
Ablehn-Option des Agenten. Timeout und Agentenende sind Nein.

Ob und wann ein Agent ueberhaupt fragt, ist seine Sache (Martins Hinweis
02.12.); st antwortet richtig, wenn gefragt wird. Belegt: Sitzungsgabe wirkt
beim zweiten Schreiben ohne Dialog, Ablehnen nimmt deny, vier Tests mit dem
echten Optionssatz aus acp_adapter/permissions.py.

## Claude Code ueber ssh-ACP in st (02.12.)

Belegt: `./st -ai live:claude@martin@localhost` zeigt auf dem anderen Rechner
Claudes Gespraech; "Antworte mit genau einem Wort: bereit" kommt als "bereit"
zurueck. Ebenso mit hermes im selben Muster.

Was dafuer auf der Ubuntu-Seite noetig war:
- Schluessel /root/.ssh/id_rsa.pub in /home/martin/.ssh/authorized_keys.
- sshd laeuft dort (Port 22 offen); nach einem Neustart der Distribution
  eventuell "sudo service ssh start".
- npm-Registry dort ist ein lokaler Spiegel (172.16.6.40:4873), der das Paket
  nicht hat und nicht antwortet: Installation gegen
  --registry=https://registry.npmjs.org/.
- Node 22 kommt aus nvm (~/.nvm/versions/node/v22.20.0) und wird nur in der
  interaktiven Shell geladen; /usr/bin/node ist 18. Der Adapter verlangt >= 22,
  deshalb ~/.local/bin/claude-agent-acp als Starter mit festem Node-22-Pfad.
- claude-agent-acp 0.114.0: initialize 1,8 s, session/new, prompt, end_turn.
  session/list meldet es nicht (Ubuntu-hermes 0.19.0 ebenfalls nicht).

Auf st-Seite: Ziel ist harness@[user@]host, Fernbefehl in einer Login-Shell,
BatchMode (kein Passwortdialog), cwd = fernes $HOME (SUNTOAD_ACP_CWD
uebersteuert), Nicht-JSON-Zeilen der fernen Shell werden verworfen.

## Stand 2026-12-02, 19:20: lait als zweiter ACP-Server, Notiz docs/acp-live.md

Neu: docs/acp-live.md sagt, wie `st -ai live:lait` und `st -ai live:hermes`
laufen, was jeder Server kann und was der naechste echte Client-Schritt ist.
Der Client selbst wurde in diesem Schritt nicht geaendert.

Fakten, an lait gemessen (02.12.):

- `-ai live:lait` landet ueber acpCommand im Zweig "unbekannter Harness" auf
  `lait acp`, ohne Codeaenderung; `lait@host` laeuft ueber ssh mit Login-Shell.
- initialize von lait: loadSession true, promptCapabilities image/embeddedContext,
  sessionCapabilities list, mcpCapabilities leer.
- session/new, session/prompt und Streaming funktionieren; Sitzungen liegen
  als JSONL, Name ist der Ordnername, `_meta.sessionName` erlaubt eigene Namen.
- Bilder: prompt nimmt image-Bloecke, Updates koennen image-Bloecke tragen
  (Base64 bis 4 MB, sonst file-URI). lait fragt nie nach Freigabe.

Naechster Schritt: session/list und session/load im Browser (Waehler oeffnet
alte lait-Sitzungen), danach Bildblaetter als Zeile mit Pfad und Groesse,
danach session/cancel beim Verlassen.

## Sitzungswaehler liest den fernen .claude (02.12.)

`st -ai claude@martin@localhost` listet jetzt die Sitzungen der
Ubuntu-Distribution: dieselbe Auswertung wie lokal (Titel, letzte Aussage,
Zweig), nur kommen die Daten ueber ssh.

Wie: ein ssh-Aufruf je Projektverzeichnis holt Kopfzeilen (@@F name groesse
zeit) und die letzten 256 KB jeder Datei; parseDump und parseTail sind fuer
lokal und fern dieselben. ssh-Optionen mit ControlMaster/ControlPersist=120,
damit dreissig Dateien nicht dreissig Handshakes kosten.

Findet sich das Projektverzeichnis dort nicht (die Pfade sind andere), wird
alles gelistet und die Statuszeile sagt es. Enter laedt die Datei ueber ssh
(head -c 4 MB) und baut die Seite; belegt: 310 Bloecke, Zweig
feature/go-installer, Faltung wie gewohnt.

## Fortsetzen einer gespeicherten Sitzung (02.12., abends)

`:fortsetzen` (auch :weiter) auf einer geoeffneten Sitzung haengt sich an
dieselbe Sitzung beim Agenten: session/load mit ihrer id, dann geht die
naechste Nachricht dorthin. Belegt an der fernen Claude-Sitzung
61262107-5ecb-42d8-95ff-931dcf225553: der ferne Prozess lief mit
--resume=61262107..., und die Sitzungsdatei wuchs von 310 auf 313 Bloecke und
enthaelt den neuen Zug. Fortsetzen ist also echt, keine neue Sitzung.

Zwei Eigenheiten:
- Bei grossem Verlauf kehrt session/load lange nicht zurueck. Die id wird
  deshalb sofort gesetzt, das Laden laeuft im Hintergrund, und die Statuszeile
  sagt es. Waehrend des Ladens werden Updates verworfen (der Verlauf steht schon
  auf dem Bild).
- Ein Befehl aus der mehrzeiligen Eingabe endet mit einem Zeilenumbruch; command()
  trimmt die Zeile jetzt. Und ein Fall im switch muss zurueckkehren, sonst faellt
  er in "unbekannter Befehl" (das ist mir passiert).

Ferner: der Claude-Adapter meldet loadSession, list, resume, fork, close, delete,
title - mein frueherer Befund "list=False" war falsch, weil der Probe die Form
von hermes erwartete. Gueltig bleibt: session/list traegt keinen Text, deshalb
liest der Waehler weiter die Dateien.

## Aufraeumen und hermes fortsetzen (02.12., 21:50)

In der Sitzungsliste steht jetzt hinter der Sitzung, die hier laeuft, "- laeuft
hier" (Vergleich ueber die Kennung der Live-Sitzung). Aus einem Live-Gespraech
oeffnet :!sitzungen die Liste des laufenden Ziels (:sitzungen auf der
Kommandozeile, auch mit ! davor aus dem Gespraech heraus).

Datenbank-Sitzungen (hermes) haben keinen lesbaren Text; Enter merkt sie sich
und sagt ":fortsetzen schreibt in diese Sitzung". :fortsetzen nimmt dann die id
aus der Liste.

hermes fortsetzen: ueber session/resume; st uebernimmt die zurueckgegebene
Kennung, weil hermes bei unbekannter id eine neue Sitzung anlegt. Claude geht
weiter ueber session/load. Der Verlauf, den der Agent beim Anhaengen
nachliefert, wird uebernommen, wenn wir nichts zu zeigen haben.

WARNUNG, gemessen: hermes hat die Sitzung ohne Nachfrage weitergedrueckt. Im
Test war die neueste Sitzung zufaellig diese laufende hier; der angehaengte
Prozess begann sofort, mit unserem Prompt Werkzeuge auszufuehren (agent.log:
terminal-Aufrufe, API-Aufrufe 64-66 in derselben id). Zwei Prozesse auf einer
Sitzung heisst zwei Agenten. Abgebrochen und die verwaisten ssh-Prozesse
beendet. Vor dem naechsten Schritt braucht es eine Sperre: eine Sitzung, die
schon laeuft, darf nicht ein zweites Mal angehaengt werden.

## Sichtbarkeit statt Sperre (03.12.)

Entschieden mit Martin: keine Merkdatei in fremden Konfigurationsbereichen
(~/.claude, Hermes-Profil) und keine Sperre. Statt dessen Sichtbarkeit:

- Jede Zeile der Sitzungsliste nennt die Idle-Zeit ("vor 12 Min.", "vor 3 Std.",
  "gestern", "vor 5 Tagen"), also wie lange dort niemand geschrieben hat.
- "offen" steht bei Sitzungen ohne Endeintrag (hermes: ended_at NULL). Claude
  Code fuehrt kein Ende, dort steht kein "offen" - gesagt wird nur, was das
  Harness belegt.
- Kopfzeile der Liste erklaert das in einem Satz.

Begruendung: es gibt keinen lesbaren Besitz. Gemessen am 03.12.: waehrend
Prozess 1 in einer Sitzung "sleep 75" per Bash laufen liess, meldete Prozess 2
fuer dieselbe Sitzung status "saved". Ein zweites st erkennt den fremden
Schreiber also nicht vorher; es sieht ihn an der Idle-Zeit und am Verlauf und
kann selbst entscheiden. Der echte Fehlerfall bleibt: ein st, das in einen
laufenden Agenten hineinschreibt. Das wird nicht verhindert, nur sichtbar
gemacht.

Offen (bewusst nicht gebaut): Warnung, wenn die Sitzungsdatei ohne eigenes
Senden waechst, mit anschliessendem vollstaendigem Nachladen des Verlaufs. Das
ist die naechste Stufe, falls sich der 2x-st-Fall in der Praxis zeigt.

## hermes-Verlauf gelesen, Q statt q (03.12.)

internal/transcript/hermes.go liest eine Sitzung aus ~/.hermes/state.db. Die
Zeilen kommen als JSON (sqlite3 -json), weil der Nachrichtentext Zeilenumbrüche
und Anführungszeichen jeder Art enthält - ein eigener Trenner bricht daran (an
einer echten Sitzung mit 1426 Zeilen gemessen). Werkzeugaufruf und Antwort
werden über tool_call_id verbunden. Angezeigt wird wie eine Claude-Sitzung:
Baum, Faltung, "Sitzung: 1371 Blöcke".

q beendet st nicht mehr. Q fragt ("Q noch einmal beendet st"), ein zweites Q
innerhalb von 1,5 Sekunden beendet; Ctrl+C beendet sofort. Grund: in einer
Agenten-Sitzung hängt ein laufender Zug und ungesendete Arbeit daran.

lait: eigene Tabellen (messages mit ts und tool_use_id; große Werkzeugausgaben
in ccr_blocks, verbunden über token/tool_use_id). Braucht einen eigenen Leser,
weil die Form abweicht - noch nicht gebaut.

## lait lesbar, lait-Pfad war falsch (03.12.)

internal/transcript/lait.go liest eine lait-Sitzung aus ihrer Datenbank. Die
Form weicht von hermes ab: messages trägt ts und tool_use_id, der Werkzeugaufruf
ist gar nicht gespeichert, nur das Ergebnis als eigene Zeile mit role tool.
Deshalb wird daraus ein Werkzeugblock mit leerem Aufruf und dem Ergebnis; große
Ausgaben liegen in ccr_blocks, erreichbar über tool_use_id. Die Speisung, die
lait sich selbst gibt (<memory stand=...> und die ACP-Backend-Vorrede), wird
verworfen - sie gehört nicht zum Gespräch.

Dabei ein alter Fehler gefunden: suntoad suchte laits Datenbank unter
~/.local/share/lait/sessions.db. Die gibt es nicht. lait legt sie nach seinen
eigenen Regeln ab: LAIT_HOME, sonst Nutzer-Konfigurationsverzeichnis, dann
<base>/data/state/search.db - hier also
/root/.config/lait/data/state/search.db (169 MB). sessions.Lait.db() probiert
jetzt die Kandidaten der Reihe nach und nimmt den ersten, der existiert.

Belegt: ./st -ai lait listet die echten Sitzungen mit ihrer letzten Aussage
(JSON gelesen, weil eine Nachricht ein Absatz ist und kein Zeilenende hat), und
öffnet eine mit 8 Blöcken. Ein Test liest zusätzlich die größte echte Sitzung,
wenn die Datenbank vorhanden ist.

## Zwei Fehler behoben (03.12., 11:50)

Der Verzeichnisfilter für ferne Sitzungen griff nicht: beim ersten Neuzeichnen
baute main.go die Liste mit os.Getwd() neu, und damit fiel jede gefilterte
Ansicht auf das lokale Verzeichnis zurück. Die Liste merkt sich jetzt ihr
Verzeichnis (picker.cwd), der Rebuild nimmt es. Belegt: SUNTOAD_ACP_CWD=
/home/martin/work-admin mit claude@martin@localhost zeigt die Kopfzeile
/home/martin/work-admin und nur die Sitzungen dieses Projekts.

Der Hinweis bei einem Werkzeugaufruf ohne Freigabe sagte immer "hermes fragt
nur, was es für gefährlich hält", auch unter lait. Er nennt jetzt das Harness,
das wirklich läuft.

Nebenbei: die Wartezeit für das zweite Q ist von 1,5 auf 2 Sekunden gewachsen -
für einen Screenreader-Nutzer ist schnelleres Doppeldrücken nicht verlässlich.
Belegt: einzelnes Q fragt ("Q noch einmal beendet st"), das zweite innerhalb von
zwei Sekunden beendet (tmux-Sitzung endet).

## Mehrere Gespräche gleichzeitig (03.12., 12:10)

Der Agentenzustand hing an der Anwendung (a.ai, a.live), deshalb konnte ein st
nur ein Gespräch führen. Jetzt gehört er zum Puffer: buffers.go hat `conversation`
(ai + live), und buffer.conv hält sie. a.ai/a.live bleiben die Zeiger auf das,
was vorne liegt; switchBuffer setzt sie um, und die Verbindung des anderen
Puffers läuft weiter, ihre Updates warten in live.q, bis er wieder vorne ist.

Wichtig dabei: die Goroutine eines Gesprächs hält jetzt ihren eigenen Zeiger
(live, ai als lokale Variablen), sonst hätte ein Hintergrund-Agent in den
vorderen Puffer geschrieben. Ebenso: putPage() ersetzt keine buffer-Struktur
mehr, sonst wäre das Gespräch beim Neuzeichnen abgefallen.

Neu: :live <harness> öffnet ein zweites Gespräch in einem neuen Puffer,
:sitzungen <harness> zeigt dessen Sitzungsliste. Belegt in tmux: hermes und lait
gleichzeitig, beide antworten in ihrem eigenen Puffer ("eins" bzw. "zwei"), und
beim Zurückschalten steht der alte Verlauf unverändert da.

Falle für den Bediener: in einem laufenden Gespräch gehen Befehle nur mit
vorangestelltem ! (:!live lait), sonst geht die Zeile als Nachricht an den
Agenten.

Offen (Ticket suntoad-y29): dasselbe für die Browser-Quelle. Eine Obscura-Sitzung
neben einer Engine-Sitzung braucht die Quelle am Puffer statt an a.sess.

## Obscura je Puffer, neben der Engine (03.12., 12:35)

Die Leseweise hängt jetzt am Puffer: buffer.way ("engine" oder "cdp"), und
:cdp on/off schaltet den Puffer vorne um statt das ganze Programm zu verlassen.
Ein neuer Puffer nimmt die Weite des Laufs (-renderer=cdp/-cdp), sonst engine.
:ls nennt sie je Puffer, etwa "1 [cdp] Example Domain" und "2 [engine] ...".

Technisch: internal/browser hat LoadHTML, das fremdes HTML (das DOM, das obscura
liefert) genauso auslegt wie eine geholte Seite; cmd/st/ways.go hält den Weg,
startet obscura einmal (a.cdp) und benutzt es für alle cdp-Puffer.

Belegt in tmux: Puffer 1 auf example.org mit :cdp on, dann :r - Status "cdp:
reading https://example.org", obscura läuft (pid), die Seite steht da; Puffer 2
über :onew example.com liest mit der Engine, beide gleichzeitig, :ls zeigt die
Weisen. Ein zweiter Test hält fest, dass :cdp nur den Puffer umschaltet.

Fallstrick für später: die Weite wird in command() vor dem switch entschieden,
weil der case "cdp" im switch nicht griff (unerklärt, ein Fall für die nächste
Sitzung, falls es wieder auftaucht).

## Registratur der Leseweisen (03.12., 13:50)

buffer.way ist ein Name, die Anwendung haelt eine Tabelle Name -> renderer, und
loadWay fragt die Tabelle. Ein dritter Renderer ist damit ein Eintrag, keine
weitere Verzweigung: der Test TestRendererIsChosenByName haengt eine Attrappe
unter dem Namen "dritte" ein und belegt, dass der Ladeweg sie nimmt.

Die Verbindungen liegen in den Eintraegen: engineRenderer haelt unsere
fetch.Session, cdpRenderer die eine Obscura (beim ersten Gebrauch gestartet, dann
von allen cdp-Puffern geteilt). Ein Name, den niemand registriert hat, wird
abgelehnt (:cdp mondlandung sagt es) und im Ladeweg faellt ein unbekannter Name
auf die Engine zurueck, damit ein Puffer immer lesbar bleibt.

Belegt: Zeile/cmd/st/ways_test.go (drei Tests), tmux R1: :cdp on, :r, obscura
startet und liest; Word in Puffer 2 neben Webseite in Puffer 1 (Test 13:30).

## Shell-Puffer in st (03.12., 14:05)

:sh [befehl] oeffnet einen Shell-Puffer: externe Programme laufen ueber
/bin/sh -lc, ihre Ausgabe wird die Seite des Puffers und wird mit den normalen
Tasten gelesen. Es ist bewusst keine Integration von akmesh oder anderen
Werkzeugen; st startet fremde Programme und zeigt, was sie sagen.

In einem Shell-Puffer fuehrt :!befehl aus (vim-Form), cd X wechselt den Ordner
(auch cd .. und cd ~), und :ls nennt den Puffer [shell] mit dem letzten Befehl
als Namen. Der Eintrag "shell" liegt in derselben Registratur wie engine und cdp;
damit ist die Naht nicht mehr nur im Test, sondern im Betrieb belegt.

Test: cmd/st/shell_test.go (Ausgabe, Fehlerfall, cd), tmux: :sh, :!ls -d cmd/*
zeigt die Ordner, :!pwd zeigt /root/suntoad, cd internal/browser wirkt.

Offen (Ticket suntoad-u9k): die direkte Eingabezeile ueber i im Shell-Puffer malt
sich im Test ueber den ganzen Schirm; bis dahin ist :! der Weg.

## Shell-Puffer: Befehlszeilen als Sprungziele (03.12., 14:20)

Ein Shell-Puffer fuehrt jetzt einen Verlauf: jede Eingabe steht als "$ befehl"
mit Stufe 1 (Ueberschrift) in der Seite, darunter die Ausgabe. Damit sind die
Eingaben die Navigationspunkte: h/H springen von Befehl zu Befehl, 1..6 auf die
Stufe, und die Statuszeile zeigt die Zeile. Belegt in tmux: h springt 1 -> 9 ->
11 -> 13, also zu den drei Befehlen.

Nach jedem Lauf steht der Zeiger auf der neuen Befehlszeile, und die Zeile ist
die oberste auf dem Schirm, damit die Ausgabe darunter gelesen wird. Der Verlauf
bleibt bei 4000 Zeilen (shellScrollback), aeltere Befehle fallen vorne weg.

cd erscheint im Verlauf als "$ cd <ordner>" mit der Antwort "shell in <ordner>".

Offen: Suche und Filter laufen ueber dieselbe Page wie in jeder Ansicht und
sollten damit gehen; im tmux-Test war die Eingabe der Suchzeile nicht sauber zu
setzen (Enter erreichte den Prompt nicht zuverlaessig). Das ist dieselbe Baustelle
wie suntoad-u9k, bitte dort mitpruefen.

## Eingabezeilen repariert: Multi blieb haengen (03.12., 14:35, suntoad-u9k)

Ursache gefunden: prompt.State.Start() setzte das Flag Multi nicht zurueck. Der
erste :Befehl schaltet es ein (mehrzeilige Befehlszeile, Enter = neue Zeile,
Ctrl+D sendet), und danach war es fuer jeden weiteren Prompt an - Suchzeile,
Feldzeile und die neue Shell-Zeile. Folge: Enter fuegte eine Leerzeile ein statt
zu senden, und der Schirm fuellte sich mit dem Prefix ($ je Zeile), was ich im
Shell-Test fuer einen Zeichenfehler hielt.

Jetzt: Start setzt Multi immer auf false, und nur a.ask() schaltet es fuer die
Befehlszeile ein. Damit bleibt die mehrzeilige Befehlszeile, wie sie war, und
jede andere Zeile sendet mit Enter. Der cdp-Leser hatte dasselbe Problem
(TestCDPReaderTypesIntoAField hing, weil Enter nicht mehr sendete) - jetzt wieder
gruen.

Belegt: internal/ui/prompt/kind_test.go (Start setzt zurueck, Enter sendet
einzeilig, Ctrl+D sendet in der Befehlszeile), cmd/st gruen in 0,5 s, und in tmux:
i im Shell-Puffer tippt, Enter fuehrt aus, / findet, :fv filtert.

Damit ist auch im Shell-Puffer i die Eingabezeile (eine Zeile, Enter sendet), und
:! bleibt als vim-Form.

## Shell-Puffer mit bleibender Sitzung (03.12., 14:50)

Jede Shell-Puffer-Zeile fuehrt jetzt in dieselbe offene /bin/sh (cmd/st/shellsess.go)
statt in ein neues sh -lc. Damit bleiben Zustand: cd, Variablen, exportierte
Umgebung. Nach jeder Zeile kommt eine Markerzeile zurueck (Ordner, Rueckgabewert),
so kennt der Puffer den Ordner ohne nachzufragen; buffer.dir und b.term wandern
mit.

Es gibt kein PTY: Vollbildprogramme (vim, less, top) gehen nicht, und ein Befehl,
der auf Eingabe wartet, laesst die Shell nach 120 s beenden (naechste Zeile startet
eine frische). Als suntoad-z3s (P2) festgehalten, inklusive der Lizenzfrage fuer
github.com/creack/pty.

cd ist kein Sonderfall mehr, es laeuft in der Shell. Belegt: shellsess_test.go
(Variable, cd ueber zwei Befehle, Rueckgabewert, leere Ausgabe), cmd/st gruen, und
in tmux: MERKE=hallo, dann echo $MERKE -> hallo; cd internal, dann pwd ->
/root/suntoad/internal.

## PTY fuer den Shell-Puffer (03.12., 15:20)

Der Shell-Puffer laeuft jetzt auf einem PTY: /dev/ptmx per syscall geoeffnet
(cmd/st/term.go), keine neue Abhaengigkeit. Damit finden Programme, die ein
Terminal fragen, eines - tty zeigt /dev/pts/N.

Die Ausgabe wird zweigeteilt: reiner Text bleibt Text und behaelt seinen
Verlauf; Farbcodes werden abgestreift (stripANSI), weil ein Screenreader von
Farben nichts hat. Erst wenn ein Programm den Schirm uebernimmt (CUP, ED, K,
Alt-Screen), zeigt st das Bild aus cmd/st/term.go (termScreen: Cursor, Loeschen,
Zeilen einfuegen/loeschen, Zeilenumbruch).

Ein Programm, das nach 900 ms nicht zurueck ist, besitzt die Zeile: weitere
Eingaben gehen hinein (ein Zeichen allein, laengere Zeilen mit Enter), und die
Seite zeigt den Schirm. Das Echo der Eingabe ist am Slave abgeschaltet, damit
die Befehlszeile nicht doppelt erscheint; PS1/PS2 sind leer.

Belegt: TestShellSessionGivesARealTerminal (tty -> /dev/pts/), term_test.go
(Cursor, Loeschen, Farben), shellsess_test.go (Zustand, Rueckgabewert, leere
Ausgabe), und tmux: less cmd/st/term.go zeigt die Datei als Bild, q beendet.

Offen (suntoad-z3s bleibt auf): nach einem Vollbildprogramm ist die naechste
Seite unsauber, weil die Reste des Programms noch im Ausgabestrom stehen, und
waehrend ein Programm laeuft zeichnet st erst beim naechsten Tastendruck neu.
Beides braucht eine eigene Live-Ansicht.

## Live-Ansicht des Schirms und Eingaben im Programm (03.12., 15:35)

Zwei Aenderungen, die zusammengehoeren:

1. Die Shell liest ihre Befehle aus einer Pipe (mkfifo), nicht aus dem Terminal.
   Jeder Befehl laeuft mit </dev/tty >/dev/tty 2>&1. Damit gehoert das Terminal
   dem Programm: read, less und vim bekommen die Tasten, und die Shell klaut
   keine Zeile mehr. (Vorher lief "read x" leer und "hallo" wurde als Befehl
   ausgefuehrt.) Ctty zaehlt in den fds des Kindes, also 1, weil stdin die Pipe ist.

2. Solange ein Programm laeuft, fragt st den Schirm alle 200 ms ab
   (a.startShellWatch, eventShell, a.shellRefresh) und zeichnet nur bei
   Aenderung neu. Ist das Programm weg, schliesst sich der Block mit
   "$ befehl" + letztem Bild + "(beendet)".

Belegt in tmux: vim /tmp/probe-vim.txt zeigt die Datei als Bild, ":q" beendet
es, danach steht der Block mit (beendet); less ebenso. Headless: read x mit
"hallo" antwortet "got hallo" und der Befehl endet.

Grenze: Tasten gehen zeilenweise hinein, nicht als Rohzeichen (Pfeiltasten,
Esc-Sequenzen fehlen), und waehrend ein Programm laeuft, ist die Seite sein
Schirm - der Verlauf kommt erst nach dem Ende zurueck.

## Rohzeichen im Programm (03.12., 15:50)

Solange ein Programm die Shell-Zeile hat, geht jede Taste als Rohzeichen an das
Programm: Buchstaben als UTF-8, Enter als \r, Esc als \x1b, Pfeile als
ESC[A..D, Bild auf/ab, Pos1/Ende, Entf, Einfg, Tab, Rueck, und Strg-A..Z als
Steuerbytes (rawKey in cmd/st/shell.go, dispatch fragt zuerst shellRawKey).

Strg-\\ ist die Ausnahme und gehoert st: es oeffnet die Befehlszeile, damit man
waehrend eines laufenden Programms an st herankommt (:!q geht an das Programm,
:q beendet st).

Belegt in tmux: vim /tmp/x-vim.txt, dann i, "hallo welt", Esc, :wq - die Datei
enthaelt "hallo welt", vim endet, der Block schliesst mit (beendet).
Test: raw_test.go prueft die Zuordnung der Tasten.

## Strg-Z haelt an, :fg holt zurueck (03.12., 16:00)

Strg-Z im laufenden Programm: st schickt 0x1a an das Terminal und zusaetzlich
SIGTSTP an die Prozessgruppe der Shell (Session Leader, also Pid == Pgid). Das
Programm steht, und die Seite ist wieder der Verlauf: die Befehlszeile mit dem
Befehl und darunter "(angehalten - :fg holt es zurück ...)". Lesen, suchen und
filtern gehen in dieser Zeit wie immer.

:fg in einem Shell-Puffer schickt SIGCONT an dieselbe Gruppe und zeigt wieder
den Schirm; Strg-Z haelt erneut an. Auch waehrend ein Programm steht, gehen die
Tasten an st (`b.susp` schaltet den Rohzeichenweg ab).

Belegt in tmux: less, Strg-Z -> "angehalten: less cmd/st/term.go", Verlauf
lesbar; :fg -> "weiter: less cmd/st/term.go", Schirm wieder da; q beendet.

## Jobs, und die Plattform-Trennung (03.12., 16:30)

Jobkontrolle: die Shell startet mit "set -m". Strg-Z geht als 0x1a an das
Terminal, das stoppt den Vordergrund-Job, die Shell meldet "[1]+ Stopped ..."
und nimmt die Zeile zurueck (pump erkennt "Stopped"/"Suspended" und loescht busy).
:jobs fuehrt "jobs" in der Shell aus und zeigt die Liste im Verlauf; :fg 1 holt
den Job zurueck. Wichtig: eingebaute Befehle (fg, bg, jobs, cd, set, export,
unset, alias, wait) laufen NICHT in einer Subshell, sonst kann fg den Job nicht
uebernehmen (builtinLine/script in cmd/st/shellsess.go).

platform: die PTY-Helfer liegen in cmd/st/pty_linux.go (openPTY, ioctl,
setWindow, quietSlave, shellSysProcAttr, signalGroup, shellExe, devTTYRedirect),
und cmd/st/pty_other.go haelt dieselben Namen als Stubs (openPTY liefert
errNoPTY). startShell prueft ptySupported und antwortet sonst mit einer klaren
Meldung. GOOS=windows go build ./... ist gruen; der Shell-Puffer dort sagt, dass
ConPTY fehlt (Ticket suntoad-59k). GOOS=darwin bricht unabhaengig davon in
internal/render/cdp/process_unix.go an Pdeathsig.

Belegt: less, Strg-Z -> "[1]+ Stopped less cmd/st/term.go"; :jobs zeigt die
Zeile; :fg 1 bringt less zurueck (Schirm wieder da); Tests gruen.

## Naht fuer mehrere Plattformen, ConPTY noch nicht (03.12., 16:45)

Der Shell-Puffer haengt jetzt an einer kleinen Schnittstelle (shellTerm: Run,
Keys, Screen, Running, Dir, Pid, Resize, Close). buffer.term ist diese
Schnittstelle, nicht mehr *shellSession. Je Plattform liegen die Helfer:
startShell, wrapCommand, setWindow, signalGroup - in pty_linux.go echt, in
pty_other.go als Stubs, die errNoPTY liefern. Linux laeuft voll (PTY, Jobs,
Strg-Z); GOOS=windows go build ./... ist gruen, und ein Shell-Puffer sagt dort
klar, dass das Terminal fehlt.

Ein ConPTY-Versuch (CreatePseudoConsole, CreateProcessW, Pseudokonsole als
Attribut) wurde gebaut und wieder entfernt, weil er keine Ausgabe lieferte und
ich die Ursache hier nicht sicher klaeren konnte. Die Befunde stehen in
suntoad-59k: CreateProcess ueberschreibt Cb (also CreateProcessW direkt rufen),
Rohre muessen vererbbar sein, die Enden der Pseudokonsole nach dem Erzeugen
schliessen, unsere offen lassen; danach kam CreateProcessW mit Fehler 0 zurueck.
Wichtig: die Pruefung ist moeglich - GOOS=windows go test -c und das .exe ueber
die WSL-Bruecke starten geht; der Prozess startete und lieferte eine pid.

Naechster Schritt dort: ein minimales Windows-Programm, das nur die beiden
Aufrufe macht und seine Fehlercodes in eine Datei unter %TEMP% schreibt.

## ConPTY: Befund mit einem Pruefprogramm (03.12., 17:30)

WSL kann Windows-Programme starten, also habe ich ConPTY isoliert geprueft:
/root/.hermes/cache/scratch/conptyprobe/main.go, gebaut mit GOOS=windows und als
.exe ueber die Bruecke gestartet, Protokoll nach %TEMP%\st-conpty-probe.log.

Ergebnis: CreatePseudoConsole hr=0x0, InitAttr/UpdateAttr ok, STARTUPINFOEX mit
cb=112 (Go sizeof syscall.StartupInfo = 104), CreateProcessW ok mit pid - aber
das Kind stirbt sofort mit 0xC0000142 (STATUS_DLL_INIT_FAILED), es liest nichts
und schreibt nichts. Gegentest im selben Programm: ohne Pseudokonsole
(syscall.CreateProcess, cmd.exe /c echo) laeuft das Kind mit Exit 0 durch.

Damit ist es kein allgemeines Interop-Problem, sondern ConPTY spezifisch; am
plausibelsten startet conhost in dieser Sitzung nicht. Naechster Schritt: dasselbe
Programm auf einer echten Windows-Konsole laufen lassen (cmd.exe auf dem Desktop),
Protokoll ansehen; erst dann pty_windows.go bauen.

Im Baum steht weiter nur die Naht (shellTerm) und der Windows-Stub; pty_windows.go
ist nicht im Repo.

## Windows-Programme von hier starten: scripts/winrun.sh (03.12., 17:35)

Windows-Code laesst sich hier bauen, aber nicht hier laufen. Deshalb gibt es
jetzt scripts/winrun.sh: es kopiert ein .exe in den Windows-Temp-Ordner,
startet es ueber cmd.exe und gibt den Bericht aus, den das Programm geschrieben
hat. Jedes Windows-Programm, das geprueft werden soll, schreibt also sein
Protokoll auf die Platte - das ist die einzige Spur, die ein Programm hinterlaesst,
das ohne Bildschirm stirbt.

Damit ist der Entwicklungsweg fuer Windows-Seite: .exe bauen (GOOS=windows),
ueber winrun.sh starten, Bericht lesen. SpaeTESTENS bei ConPTY und Jobkontrolle
braucht es zusaetzlich eine echte Desktop-Sitzung (Doppelklick auf das .exe).

ConPTY-Befund bleibt: Kind stirbt mit 0xC0000142, auch wenn der Start ueber
cmd.exe geht (dreimal geprueft). Ob das die Interop-Sitzung ist oder ein Fehler
im Aufruf, entscheidet ein Lauf auf dem Desktop.

## ConPTY: grosser Schritt, Konsole verstummt noch (03.12., 17:50)

Der Durchbruch: PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE nimmt den Handle SELBST als
Wert, nicht die Adresse des Handles. Mit der Adresse starb das Kind sofort mit
0xC0000142 (STATUS_DLL_INIT_FAILED); das war der Fehler, der auch auf dem Desktop
auftrat, also kein Interop-Problem. Ausserdem: CreateProcessW direkt rufen (Go
setzt Cb auf sizeof STARTUPINFO und ignoriert dann die Attributliste), und dem
Kind KEINE Standardhandles geben - sonst schreibt es an der Konsole vorbei.

Danach antwortet die Konsole: 54 Bytes Banner kommen an. Dann bricht das Lesen
ab ("Das Handle ist ungültig"), und der Shell-Puffer bleibt leer. Vermutlich
beendet sich cmd.exe gleich wieder (Konsole ohne Client) oder die Rohrenden
werden geschlossen; offen. pty_windows.go samt Test liegt als Arbeitsstand in
/root/.hermes/cache/scratch/pty_windows_work.go und ist NICHT im Baum.

Pruefwerkzeug: /root/.hermes/cache/scratch/conptyprobe/main.go plus
scripts/winrun.sh (kopiert .exe in den Windows-Temp-Ordner, startet ueber
cmd.exe, gibt den Bericht aus). So wird Windows-Code von hier geprueft.

## Handoff 03.12., 17:45 - wo wir stehen

### Fertig und belegt (heute)

- **Shell-Puffer mit Jobkontrolle.** Shell startet mit `set -m`. Strg-Z stoppt
  den Vordergrund-Job, die Shell meldet `[1]+ Stopped ...` und nimmt die Zeile
  zurueck (pump erkennt "Stopped"/"Suspended"). `:jobs` listet, `:fg 1` holt
  zurueck. Eingebaute Befehle (fg, bg, jobs, cd, set, export, unset, alias,
  wait) laufen NICHT in einer Subshell, sonst kann fg den Job nicht uebernehmen
  (`builtinLine`, `wrapCommand`). Belegt in tmux: less, Strg-Z, `:jobs`,
  `:fg 1`, Schirm wieder da, `q` beendet.
- **Strg-Z allein** (vorher): anhalten mit SIGTSTP an die Prozessgruppe, `:fg`
  mit SIGCONT.
- **Rohzeichen, Live-Ansicht, PTY** (frueher heute): Tasten gehen an das
  laufende Programm, `Ctrl-\` holt st zurueck; Schirm wird alle 200 ms
  abgefragt; less und vim laufen auf einem eigenen PTY.
- **Naht fuer mehrere Plattformen.** `shellTerm` (Run, Keys, Screen, Running,
  Dir, Pid, Resize, Close) ist der Vertrag; `buffer.term` ist diese
  Schnittstelle. Je Plattform: `startShell`, `wrapCommand`, `setWindow`,
  `signalGroup` - echt in `pty_linux.go`, Stubs in `pty_other.go` (!linux).
  `GOOS=windows go build ./...` ist gruen; dort sagt der Shell-Puffer klar, dass
  das Terminal fehlt.
- **Pruefweg fuer Windows-Code.** `scripts/winrun.sh <exe> [log] [args]`
  kopiert ein .exe in den Windows-Temp-Ordner, startet es ueber cmd.exe und gibt
  den Bericht aus, den das Programm geschrieben hat. Windows-Code schreibt sein
  Protokoll also immer auf die Platte.
- **Alle Tests gruen**: `go build ./...`, `go vet ./...`, `go test ./...`.
  Binaries `st`, `html2pdf`, `stocr` im Wurzelverzeichnis neu gebaut.

### ConPTY: zwei Fehler gefunden, der dritte offen

1. **Behoben (Erkenntnis):** `PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE` nimmt den
   HANDLE SELBST als Wert, nicht die Adresse. Mit der Adresse stirbt das Kind
   sofort mit `0xC0000142` (STATUS_DLL_INIT_FAILED) - auch auf dem echten
   Desktop, also kein Interop-Problem.
2. **Behoben (Erkenntnis):** `CreateProcessW` direkt ueber LazyDLL rufen, weil
   Go's `syscall.CreateProcess` `Cb` auf `sizeof(STARTUPINFO)` setzt und die
   Attributliste dann ignoriert. `Cb` muss `sizeof(STARTUPINFOEX)` sein (112).
   Dem Kind KEINE Standardhandles geben, sonst schreibt es an der Konsole vorbei.
3. **Offen:** Danach meldet sich die Konsole (54 Bytes Banner), aber das Lesen
   bricht mit "Das Handle ist ungueltig" ab, der Puffer bleibt leer. Verdacht:
   cmd.exe endet gleich wieder, oder die Rohrenden werden zu frueh geschlossen.
   Naechster Schritt: in `startShell` nach dem Start `GetExitCodeProcess` pollen
   und den Code ins Protokoll schreiben; dann weiss man, ob das Kind stirbt.

Der Arbeitsstand liegt als `/root/.hermes/cache/scratch/pty_windows_work.go`
(NICHT im Baum). Das Pruefprogramm: `/root/.hermes/cache/scratch/conptyprobe/`,
Berichte unter `%TEMP%\st-conpty-probe.log` bzw. `st-conpty-win.log`.

### Was bewusst NICHT im Baum ist

`pty_windows.go` ist entfernt, weil es nicht funktioniert; Windows baut mit dem
Stub. Wer den Versuch wieder aufnimmt, holt die Datei aus dem Scratch und baut
den Test `pty_windows_test.go` zurueck (Muster stand schon: `startShell` in
`C:\Windows\Temp`, `echo hallo`, `cd`, `cd` lesen, Bericht nach
`%TEMP%\st-win-test.log`).

### Offene Tickets

- `suntoad-59k` (P2) Shell-Puffer unter Windows / ConPTY - Stand im Ticket.
- `suntoad-6x6` (P2) NVDA-Durchgang des ganzen Bildschirms.
- `suntoad-pdk` (P3) dritte Renderer-Fassung (echtes Chrome).
- `GOOS=darwin` bricht unabhaengig in `internal/render/cdp/process_unix.go` an
  `Pdeathsig` (nicht der Shell-Puffer).

### Naechster Schritt

ConPTY-Punkt 3: Kind-Lebenszeichen und Exit-Code ins Protokoll, dann entscheiden,
ob das Rohrende zu frueh zu ist oder cmd.exe stirbt. Danach `pty_windows.go`
zurueckholen, Windows-Test ueber `scripts/winrun.sh` gruen machen, Ticket zu.

## Stand 2026-12-03, 19:00: ConPTY laeuft (suntoad-59k zu)

Die Ursache war nicht die Konsole, sondern die Vererbung: das Kind bekam die
Standardhandles des aufrufenden Prozesses (hier ein schon geschlossenes Rohr aus
der WSL-Seite), las sofort EOF und endete nach 13 ms mit Code 0. Die Konsole
zeigte nur ihr Banner, und das Lesen brach danach ab.

Fix, dreifach gemessen:
- bInheritHandles = FALSE beim CreateProcessW
- STARTF_USESTDHANDLES mit INVALID_HANDLE_VALUE auf stdin/stdout/stderr; dann
  setzt Windows die Handles der Pseudokonsole ein
- die uebergebenen Rohrenden (inR, outW) nach CreatePseudoConsole schliessen,
  die eigenen (inW, outR) behalten

Weitere Befunde, die Zeit kosteten:
- Ein zweites Leerzeichen im Marker half nicht: die Konsole echot die getippte
  Zeile, deshalb wird der Marker ueber eine Shell-Variable gebaut
  ("echo %STM%id:%ERRORLEVEL%:%CD%"), so steht der Markertext nicht in der
  Eingabezeile. Status zuerst, weil ein Ordner wie C:\Windows selbst einen
  Doppelpunkt traegt.
- cmd.exe behaelt bei leerem PROMPT seinen Standardprompt; "prompt $S" (ein
  Leerzeichen) loest es, und stripEcho trimmt ihn weg.
- Die Konsole setzt den Fenstertitel aus der Befehlszeile; die OSC-Sequenz steht
  mitten in der Markerzeile und muss vor dem Zerlegen abgestreift werden.
- drawsScreen taugt auf Windows nicht (die Konsole bewegt fast immer den
  Cursor). Regel dort: Alternativschirm (?1049h, ?1047h, ?47h) heisst Bild,
  sonst Text.

Im Baum: cmd/st/pty_windows.go mit allen Helfern und der Schnittstelle
shellTerm, cmd/st/pty_other.go auf !linux && !windows, und
cmd/st/pty_windows_test.go. Belegt ueber scripts/winrun.sh: echo hallo ->
"hallo", Variable haelt ueber zwei Zeilen, cd /d C:\Windows meldet C:\Windows,
cd .. meldet C:\, cmd /c exit 3 meldet Status 3, Alternativschirm-Regel sechs
Faelle. Nebenbefund aufgeraeumt: der Debug-Rest logDbg (schrieb bei jedem
Befehl nach /tmp/dbg-shell.log) ist aus shellsess.go weg.

Was man nicht annehmen darf:
- Ein echtes Vollbildprogramm (vim, less) ist auf Windows NICHT live gelaufen;
  belegt ist nur die Regel, nach der Schirm und Text getrennt werden.
- Jobkontrolle gibt es unter Windows nicht; das ist jetzt auch gesagt (siehe
  naechster Abschnitt).
- Die Pakettests von cmd/st sind unter Windows nicht gruen (Pfade, /root) -
  das war vorher unsichtbar, weil kein Windows-Lauf moeglich war.

## Stand 2026-12-03, 19:15: Jobkontrolle wird erfragt (suntoad-5si zu)

Der Shell-Puffer nahm an, dass /bin/sh Jobs kann. akmesh's sh (mvdan.cc/sh)
sagt zu "set -m": "invalid option", und dann haette Strg-Z die Shell mit
angehalten, weil mvdan keine Prozessgruppen setzt.

Gebaut:
- shellTerm.JobControl(); shellSession traegt das Ergebnis der Startprobe.
- jobControlProbe: "set -m 2>/dev/null; echo __ST_JOBCTL__=$?"; nur
  __ST_JOBCTL__=0 gilt als ja (jobControlFromAnswer).
- Ohne Jobkontrolle: Strg-Z sendet NICHTS (suspendShell sagt es), :jobs und :fg
  erklaeren sich statt zu laufen, ein frischer Shell-Puffer schreibt es einmal
  in den Verlauf.
- Windows meldet immer false (cmd.exe hat keine Jobkontrolle dieser Art).
- shellExe ist auf Linux eine Variable, damit ein Test eine fremde Shell
  einsetzen kann; der Browser aendert sie nie.

Belegt:
- cmd/st/shell_jobs_test.go: Antwort-Auswertung sechs Faelle, Strg-Z sendet
  nichts, :jobs/:fg laufen nicht, und mit Jobkontrolle geht das Ctrl-Z-Byte
  weiterhin hinaus.
- cmd/st/shell_jobs_linux_test.go: startet /root/akmesh/akmesh-shell sh und
  erwartet JobControl false (gruen, 0,9 s); die echte /bin/sh meldet true.
- gofmt leer, build, vet, test ./... gruen, GOOS=windows build und vet gruen,
  scripts/build.sh gelaufen.

Offen: st hat keine waehlbare Shell (SUNTOAD_SHELL o. ae.); im akmesh-Image ist
/bin/sh die akmesh-Shell, dort also keine Jobs - richtig erkannt, aber nicht
abschaltbar.

## Stand 2026-12-03, 19:45: Agent stoppen und beenden (suntoad-1ta zu)

Martins Entscheidung: Esc bricht einen Zug NICHT ab. In einem Programm aus vims
Familie beendet Esc das Einfuegen, und wer Esc drueckt, meint das nicht als
"Agent stoppen". Stop ist allein Strg-C.

Gebaut:
- Esc im Agentenmodus tut nichts mehr; die Freigabe-Antwort mit Esc bleibt
  (das ist ein Dialog, kein Zug).
- Strg-C bei laufendem Zug: Abbruch angefragt (session/cancel). Ohne laufenden
  Zug beendet Strg-C st wie bisher. turnRunning() entscheidet, EIN Schluessel
  macht nie beides.
- shutdownAgents beim Beenden (defer in run()): jeder laufende Zug bekommt
  session/cancel, nach 400 ms werden die Verbindungen geschlossen und die
  Prozesse beendet. Vorher blieb der Kindprozess uebrig, weil niemand
  Client.Close() aufrief.
- Der Hinweis im Gespraech sagt jetzt "Zug abgebrochen (Strg-C)".

Belegt: cmd/st/keys_test.go (Esc stoppt nicht, Strg-C setzt quit nicht, solange
ein Zug laeuft; Strg-C ohne Zug setzt quit weiterhin). In tmux: `st -ai
live:hermes`, Agentenprozess laeuft (pid 438325), Q Q, danach kein
Agentenprozess mehr.

Was man nicht annehmen darf:
- Der Beleg gilt fuer den ruhenden Fall. Ein Zug, der beim Beenden noch laeuft,
  wird angefragt und nach 400 ms beendet; ob ein Agent in dieser Zeit sauber
  aufhoert, ist ungemessen.
- Pufferwechsel bricht weiterhin nichts ab (gewollt, belegt 03.12. 12:10).
- Es gibt keine Statuszeile beim Beenden; die Zeit geht ohne Meldung herum.

Naechster Schritt in der ACP-Arbeit: Bildblaetter (image-Block als Zeile
"Bild: <Pfad>, <KB>"); siehe docs/acp-live.md.

## Stand 2026-12-03, 20:00: Bildblaetter im Agentenmodus

Ein Agent kann statt Text ein Bild schicken. Bisher fiel der Block still weg -
fuer einen blinden Leser hiess das: nichts. Jetzt:

- internal/acp: `Update.Image` (Data als Base64, MimeType, URI).
  `decodeContent` liest einen Block oder eine Liste von Bloecken; ein Bild
  ohne Inhalt bleibt Text und wird nicht erfunden.
- cmd/st: `showAgentImage` haengt eine Zeile an das Gespraech,
  "Bild: <Pfad>, <Groesse>" (imageLine/sizeText in cmd/st/images.go). Bytes
  gehen nach `<profil>/images/<sha256[:12]><ext>`; gleiche Bytes, eine Datei.
  Eine file://-URI wird nicht kopiert, ihre Groesse gemessen.
- appendToBlock haengt Prosa nicht mehr an eine Bildzeile; isImageLine trennt.

Belegt: internal/acp/content_test.go (sieben Faelle), cmd/st/images_test.go
(Ablage einmal, kaputte Daten als Fehler, Zeilenform, Bytes- und Dateiweg,
Prosa nach dem Bild), und ein Lauf mit einem Fake-Agenten
(/root/.hermes/cache/scratch/fakeacp.py, SUNTOAD_ACP_CMD): auf dem Schirm
"Hier ist das Bild:", "Bild: .../images/7890f25cd6a63aec87448c18.png, 66 B",
"Bild: /tmp/fake-bild.png", "Fertig." - vier Bloecke, nichts verschluckt.
Die Testdatei im echten Profil wurde wieder geloescht.

Offen: keine Beschreibung von selbst; ein `:bild` fuer das letzte Bild waere
der naechste Schritt. Und ob lait oder hermes Bilder wirklich schicken, ist
nicht gemessen - belegt ist der Protokollweg.

Regel zu Bildern (Martin, 03.12., nach dem Einbau): eine Bildbeschreibung kostet
Tokens und wird NIE automatisch erzeugt. st nennt Pfad und Groesse und laesst
das Deuten beim Leser; ein ausdruecklicher Befehl waere erlaubt, ein
automatischer Hinweis nicht. Steht in docs/acp-live.md und im Paketkommentar
von cmd/st/images.go.

## Stand 2026-12-03, 20:20: ":" in einer gespeicherten Sitzung erklaert sich

Dogfood-Befund von Martin: `st -ai hermes`, eine gespeicherte Sitzung geoeffnet,
":" gedrueckt, Nachricht getippt, Strg+D - Antwort "unbekannter Befehl". Richtig
ist: in einer gespeicherten Sitzung ist ":" die Befehlszeile, und der
Nachrichtenmodus entsteht erst, wenn ein Agent haengt (:fortsetzen).

Gebaut: `storedAgentView()` (cmd/st/live.go) und ein Hinweis in der
Befehlskette vor dem Adress- und dem Unbekannt-Zweig (cmd/st/commands.go):
"Nachricht? Hier laeuft kein Agent - :fortsetzen haengt ihn an". Kurz genug fuer
die Statuszeile, sonst wird er abgeschnitten. Echte Befehle bleiben unberuehrt
(:help oeffnet weiter die Liste).

Belegt: commands_test.go (Hinweis statt "unbekannter Befehl", :help unberuehrt)
und ein Lauf im tmux: st -ai hermes, Enter, ":hallo, mach weiter bitte", Strg+D,
Statuszeile zeigt den Hinweis vollstaendig.

Nicht gebaut, bewusst: das Fortsetzen von selbst anzubieten ("fortsetzen und
senden?") - das kostet Tokens und startet einen Agenten ohne Ansage.

## Stand 2026-12-03, 20:30: Sitzung laden heisst fortsetzen; Abschicken ist Strg+D

Zweiter Dogfood-Befund von Martin: eine gespeicherte Sitzung zu oeffnen und dann
erst :fortsetzen tippen zu muessen, ist keine sinnvolle Vorgabe - wer laedt, will
weiterreden.

Gebaut: `aiOpenPicked` (cmd/st/aisessions.go) haengt bei hermes und lait den
Agenten sofort an (startLive mit der Sitzungs-ID; der Verlauf bleibt stehen, weil startLive
a.ai.sess wiederverwendet). ":" ist damit ab der ersten Taste die
Nachricht. Bei Sitzungen aus Dateien (Claude) bleibt :fortsetzen ein eigener
Schritt, weil session/load dort den Verlauf einspielt.

Belegt im tmux: st -ai hermes, dritter Eintrag, Enter - Statuszeile "Sitzung
wird fortgesetzt: Verlauf laedt, die naechste Nachricht geht schon", die alten
Bloecke stehen oben.

Strg+Enter: ist in internal/ui/prompt verdrahtet (ModCtrl auf KeyEnter), aber ein
Terminal liefert ein modifiziertes Enter als einfaches Enter - in tmux gemessen,
Alt+Enter kam ebenso wenig an (Versuch wieder zurueckgenommen). Abschicken
bleibt Strg+D, so steht es in der Statuszeile. Wer es anders will, braucht
modifyOtherKeys oder eine eigene Taste.

Nebenwirkung, die im Kopf bleiben muss: wer eine Sitzung nur LESEN will, startet
jetzt einen Agenten. shutdownAgents beim Beenden raeumt ihn weg (belegt
03.12. 19:45).

## Stand 2026-12-03, 20:45: Strg+Enter sendet

Martins Befund: in lait und in seiner gepatchten hermes funktioniert Strg+Enter
im Windows Terminal. In st kam es nicht an, weil tcell fuer Strg+Enter keinen
Keycode kennt - die Terminalantwort kam als gewoehnliche Zeichen an
("[13;5u" stand im Eingabefeld).

Gebaut:
- cmd/st/ttyctl.go: beim Start "\x1b[>4;1m" (modifyOtherKeys Level 1) direkt auf
  /dev/tty, beim Ende "\x1b[>4m". Level 1 laesst jede Taste mit eigenem Code in
  Ruhe, nur eindeutig fehlende (Strg+Enter, Strg+Tab) bekommen eine Sequenz. Auf
  Windows ist das ein No-op.
- cmd/st/ctrlenter.go: ctrlEnterFilter haelt einen Zeichenburst, der mit "["
  beginnt, 40 ms und macht aus "[13;5u" (kitty/CSI-u) und "[27;5;13~" (xterm)
  ein Enter mit Strg. Ein einzelnes "[" geht danach normal durch.
- Verdrahtet in pump(), also vor jedem Verbraucher; prompt.go nimmt Enter+Strg
  schon als Abschicken an.

Belegt: ctrlenter_test.go (beide Formen, einzelnes "[", Fremdereignis mitten im
Burst, "[x]" ungebremst) und im tmux mit den rohen Bytes einer echten
Terminalantwort - beide Formen haben die Nachricht abgeschickt.

Was offen bleibt: ob ein Terminal die modifyOtherKeys-Anfrage beachtet, entscheidet
das Terminal; im tmux ist das nicht nachstellbar, im Windows Terminal muss es
Martin probieren. Und: Level 1 ist bewusst gewaehlt, Level 2 wuerde auch
Strg+W und Strg+N umkodieren und die vorhandenen Bindungen brechen.

## Stand 2026-12-03, 21:00: Strg+Enter sendet wirklich (es war LF, nicht ESC)

Martins Test im Windows Terminal: Strg+Enter schickte nicht, Strg+D schon. Die
Ursache war nicht die Escape-Form, sondern die einfache: in WSL/Windows Terminal
sendet Enter CR (0x0d) und Strg+Enter LF (0x0a). So steht es auch in lait, und
dort funktioniert es bei Martin (internal/cli/rawline_test.go).

tcell meldet 0x0a als Ctrl+J, das kam als Rune "j" mit Strg an. Das Eingabefeld
(prompt.go) liest Strg+J jetzt als Abschicken, wie Strg+D. Der Status sagt
"Strg+D oder Strg+Enter sendet".

Der ctrlEnterFilter aus a49cb85 bleibt: er deckt Terminals ab, die stattdessen
ESC[13;5u oder ESC[27;5;13~ schicken. Er war nur nicht die Ursache.

Belegt im tmux: ":zeile eins" + 0x0d + "zeile zwei" + 0x0a - die Nachricht ging
als EINE Nachricht an den Fake-Agenten. Dazu prompt_test.go
TestCtrlJSubmitsLikeCtrlD.

Zu wissen: schickt ein Terminal Enter als LF (selten, etwa manche Telnet-Clients),
dann schickt Enter dort ab statt eine neue Zeile zu machen.

## Stand 2026-12-03, 21:10: Der Cursor folgt der Antwort

Martins Befund: nach dem Absenden blieb der Lesecursor irgendwo im Fenster; er
braucht ihn dort, wo die Antwort entsteht.

Ursache: der Update-Pfad folgte nur, wenn der Cursor schon nahe am Seitenende
stand (CursorRow >= len(Lines)-3). Eine Antwort, die in einem Stueck kommt, macht
die Seite viel laenger - dann war "near end" falsch und der Cursor blieb am
alten Block.

Gebaut: liveState.follow. liveSend setzt es und ruft cursorToEnd(); der
Update-Pfad folgt damit unabhaengig von der Naehe (follow = near end ODER
follow-Flag) und setzt den Cursor auf die letzte Zeile mit Inhalt. Jede Taste,
die der Leser selbst drueckt (ausser ":"), nimmt ihm den Cursor zurueck:
follow = false in dispatch, solange kein Prompt offen ist.

Belegt: keys_test.go (cursorToEnd setzt ans Ende; j/k/G beenden das Folgen) und
im tmux: g g (Cursor 1/8), Nachricht, Strg+D - danach Status "21/21".

## Stand 2026-12-04, 09:20: Ruhiger Stream - die wachsende Zeile bleibt weg

Martins Auftrag: st soll so ruhig wie unsere gepatchte Hermes-CLI werden. Der
laute Teil war eine Zeile, die mit jedem Wort waechst und von NVDA jedes Mal neu
vorgelesen wird. Vorbild ist laits WordWrap (internal/cli/wrap.go): eine Zeile
wird erst ausgegeben, wenn sie voll ist.

Gebaut:
- aiView.streamBlock (Index des Blocks, der gerade streamt). pageWriter.add
  haelt bei diesem Block die letzte umbrochene Zeile zurueck; endet der Text mit
  einem Zeilenumbruch, ist die Zeile fertig und erscheint. Auch die erste Zeile
  wird zurueckgehalten - sonst waechst genau sie.
- liveUpdate setzt streamBlock (letzter Block, waehrend der Zug laeuft),
  liveSend und das Zug-Ende loeschen ihn.
- liveLayout = 120 ms: hoechstens eine Layoutrunde in dieser Zeit. Wichtig war
  der Fehler in der ersten Fassung: sie hat die Frist bei jedem Chunk weiter
  nach hinten geschoben und damit das Zeichnen fast bis zum Zugende verhindert
  (im tmux gesehen: bei 1,5 s war noch nichts da). Jetzt bleibt die Frist
  stehen, ein Timer zeichnet nach (layoutPending).

Gemessen im tmux mit einem wortweise streamenden Fake-Agenten (50 ms pro Wort),
Bildschirmwechsel in 2 s: 11 mit wachsender Zeile, 4 mit der neuen Regel.
Mit gelten: bei 1,2 s steht die erste volle Zeile, bei 1,5 s noch keine
halbe - Teilzeilen sind nie zu sehen.

Denk- und Toolausgaben sind schon vorher eingeklappt ("[+] Denken, N Blöcke",
"[+] Werkzeug, N Blöcke") - das war nicht zu bauen, nur zu pruefen.

Offen und bewusst nicht angefasst: die Kopfzeile der Gespraechsseite
("<Titel> | <Meta> | N Blöcke, Enter oder za klappt") ist selbst Rauschen.

## Stand 2026-12-04, 12:35: Die Metazeile ist ein eingeklappter "Info"-Block

Martins Wunsch: das volle Datum, die Uhrzeit, der Pfad und die Blockzahl nicht
als Zeile unter dem Titel, sondern eingeklappt und nur auf Wunsch sichtbar.

Gebaut: neuer Knoten nodeInfo (cmd/st/aiview.go), angelegt in build (v.info,
bleibt ueber Neuaufbauten erhalten, damit ein aufgeklappter Info-Block offen
bleibt). Zugeklappt steht dort "[+] Info"; Enter auf der Zeile klappt auf
("[-] Info" plus je eine Zeile fuer Pfad, Zweig, Zeitraum, Blockzahl), Enter
schliesst wieder. foldable() kennt nodeInfo.

Belegt: TestInfoIsClosedUntilAsked (zugeklappt keine Metadaten, aufgeklappt
alles, aufgeklappt mehr Zeilen) und im tmux: g g j j Enter -> "[-] Info" mit
"/root/suntoad", "04.12. 12:22 bis 04.12. 12:22", "2 Blöcke"; Enter schliesst.

## Stand 2026-12-04, 12:40: Jede Kopfzeile ist die Ausklappzeile

Martins bessere Idee: statt eines eigenen Info-Blocks soll die Kopfzeile der
Nachricht selbst die Ausklappzeile sein. Der eigene "[+] Info" ist damit weg.

Gebaut (cmd/st/aiview.go):
- Der Seitentitel ist der Faltknoten fuer die Sitzungsdaten (Pfad, Zweig,
  Zeitraum, Blockzahl). Enter auf dem Titel klappt sie auf.
- Prompts heissen "[+] Du, 02.01. 15:04", Antworten "[+] Assistent, 02.01. 15:04".
  Enter darauf zeigt Zeit (vollstaendig), "Block N von M" und Umfang
  ("N Zeichen, N Zeilen"), Enter schliesst wieder.
- Antworten bekommen EINE Kopfzeile pro Prosa-Strecke, nicht pro Block: sonst
  waere jede Textfortsetzung wieder Rauschen.
- Die Marke "[+]"/"[-]" steht wie bei jedem anderen Faltknoten davor, damit ein
  Screenreader hoert, wo etwas zu oeffnen ist.
- lineCount sagt "1 Zeile" statt "1 Zeilen" (kleine Sprachkorrektur am Rande).

Belegt: TestTitleFoldsTheSessionFacts, TestMessageHeadersOpenTheirDetails, und im
tmux: Enter auf dem Titel zeigt die Sitzungsdaten, Enter auf "[+] Assistent,
04.12. 12:26" zeigt Zeit, Block 1 von 4, 30 Zeichen, 1 Zeile.

## Stand 2026-12-04, 12:45: Die Kopfzeile sagt nur noch, wer spricht

Martins Punkt: Klammern und Uhrzeit in der Kopfzeile werden Zeichen fuer Zeichen
vorgelesen und nehmen den Fokus weg. Waehrend des Gespraechs will er nur wissen,
wer spricht; die Details beim Aufklappen.

Gebaut:
- Kopfzeilen heissen nur "Du" und "Assistent"; ein " +" am Ende zeigt, dass sich
  etwas aufklappen laesst (foldMark in cmd/st/aiview.go). Aufgeklappt steht "Du"
  ohne Plus und darunter Zeit, Blocknummer und Umfang.
- Der Seitentitel traegt das Plus ebenso, weil Enter darauf die Sitzungsdaten
  zeigt.
- Uhrzeit ist aus den Kopfzeilen raus (sie steht im aufgeklappten Teil).

Belegt im tmux: Seite zeigt "kopf, live +", "Assistent +", "Du +", "test";
Enter auf "Assistent +" zeigt "Assistent", Zeit, "Block 1 von 4",
"30 Zeichen, 1 Zeile".

Noch mit Klammern: die Gruppen "..." ([+] Denken, [+] Werkzeug, [+] Frühere
Interaktionen, [+] Weitere Ausgaben). Martin hat dazu noch nichts gesagt; wenn
sie auch stoeren, werden sie genauso zu "Denken +" usw.

## Stand 2026-12-04, 12:50: Keine Klammern mehr, kurze Gruppenlabels

Martins Regel: kein "[+]" und kein "[-]" mehr, das "+" immer ans Ende der Zeile,
und die eingeklappte Zeile so knapp wie moeglich - sie wird bei jedem Durchlauf
der Seite mit vorgelesen.

Gebaut (cmd/st/aiview.go):
- foldMark liefert " +" im zugeklappten Zustand, nichts im offenen. Alle
  Kopfzeilen benutzen ihn: Titel, "Du", "Assistent", "Denken", "Werkzeug: Bash",
  "Denken", "Werkzeug" (Gruppen), "Frühere Interaktionen", "Ausgaben".
- closedBlockLabel: kein Zeilenzaehler mehr, Werkzeugbefehl auf 40 Zeichen
  gekuerzt, Fehler als ", Fehler".
- Gruppenlabels ohne Anzahl ("Denken", "Werkzeug"); die fruehere
  Zusammenfassung "Weitere Ausgaben (2 Werkzeuge, 1 Denken)" heisst jetzt nur
  "Ausgaben"; "Frühere Interaktionen (3 Züge, 02.12.)" nur noch
  "Frühere Interaktionen".
- turnSpan und overgroupName sind damit unbenutzt und entfernt.

Belegt: TestGroupLabelsStayShort (keine Klammern, hoechstens 22 Zeichen),
TestEarlierTurnsAreOneShortLine, tmux ("eck, live +", "Assistent +", "Du +").

## Stand 2026-12-04, 16:55: Fenstertitel mit Statusmarke

Martins Auftrag: wie die gepatchte Hermes-CLI und lait soll st den Fenstertitel
setzen, mit einem Icon, das den Zustand zeigt: "<marke> st <sitzung> <pfad>".

Vorbilder gelesen:
- hermes_cli/terminal_title.py: OSC 0 auf /dev/tty (nie stdout, weil dort Pipes
  und Logs landen), Marken ✓ wartet / ⏳ arbeitet / ⚠ Freigabe offen, Marke nur
  bei Aenderung schreiben, Clear beim Verlassen, Steuerzeichen rausfiltern.
- lait internal/cli/title.go: dasselbe in Go (TitleWriter mit Set/Clear, ~-
  Kuerzung, Schwanz eines langen Pfads behalten, isatty-Pruefung).

Gebaut (cmd/st/title.go): titleWriter auf /dev/tty, OSC 0, Dedupe, Clear beim
Ende; titleText(marke, name, pfad); clipRunes (Schwanz behalten, 40 Zeichen);
displayPath (~); sanitizeTitle (C0/DEL/C1 raus). updateTitle() laeuft am Ende
von draw() und waehlt die Marke: permDlg -> ⚠, laufender Zug -> ⏳, sonst ✓.
Name ist der Seitentitel, Pfad das Startverzeichnis von st.

Belegt im tmux ueber pane_title: "✓ st titel, live ~/suntoad", waehrend des
Zuges "⏳ st titel, live ~/suntoad", danach wieder ✓. Dazu vier Tests (Form,
Pfad-Kuerzung, Steuerzeichen, nur einmal schreiben, Marke je Zustand).
Windows: kein /dev/tty, der Schreiber bleibt leer - dort passiert nichts.

## Stand 2026-12-04, 16:55 (Nachtrag): Die Statuszeile schweigt, wenn sie nichts zu sagen hat

Martins Beobachtung: NVDA springt bei jedem Tastendruck, weil die Statuszeile
neu gezeichnet wird, obwohl sie fast gleich bleibt. Auch gemessen: ein "j"
schrieb 210 Byte, davon fast alles die Statuszeile mit Position und Tastenliste
("ss, live - | 16/16 | q:End Enter:offen Tab:Link ...").

Gebaut:
- cmd/st/main.go: statusText() ist die einzige Quelle der letzten Zeile: die
  Meldung (a.msg) und, waehrend einer Auswahl, deren Angabe. Keine Position, kein
  "16/16", keine Tastenliste, kein Link-/Feldhinweis mehr.
- Meldungen sind jetzt kurz und ohne Tastenberatung: "fertig", "Zug
  abgebrochen", "Zug beendet: <grund>", "Sitzung fortgesetzt",
  "Sitzung: N Blöcke", "N Sitzungen von hermes". Das alte
  "bereit, : schreibt die nächste Nachricht" ist weg.
- Der Hinweis "N Blöcke, Enter oder za klappt" im aufgeklappten Info-Block ist
  zu "N Blöcke" geworden.

Belegt: drei Tastendruecke (j j k) schreiben nur noch 113 Byte - Cursorpositionen
und einmal das Loeschen der Statuszeile, kein Seiteninhalt. Dazu der Test
TestStatusRowSaysOnlyWhatChanged (leer ohne Meldung, "fertig" mit Meldung).

## Stand 2026-12-04, 18:20: Fokus-Befehl und warum der Text wortweise kam

Martins Frage: wie laufen st-Befehle im Agentenmodus? Antwort im Code: ':' schickt
eine Nachricht, ein fuehrendes '!' macht aus derselben Zeile einen st-Befehl
(cmd/st/commands.go:37). Also ":!sitzungen", ":!focus".

Neu: ":focus [an|aus]" (cmd/st/focus.go). Ohne Wort schaltet es um, "aus"
blendet die Denkbloecke ganz aus (buildTree(sess, true) laesst sie weg - nicht
eingeklappt, sondern fort), "an" zeigt sie wieder. Startzustand: sichtbar.
Belegt: TestFocusLeavesTheThoughtsOut und im tmux (":!focus" -> "Denken aus",
nochmal -> "Denken an").

Wortweiser Text waehrend des Streamens: Ursache gefunden im ACP-Protokoll
(SUNTOAD_ACP_LOG, neu in cmd/st/live.go). Die Stuecke sind 2 bis 20 Zeichen, und
zwischen ihnen kommen Denk- und Werkzeugmeldungen. Die Zurueckhaltung hing aber
an "der letzte Block ist der Text" - sobald ein Denkblock folgte, war sie aus und
die Zeile wuchs Wort fuer Wort. Jetzt merkt sich liveApply den Block, in den das
letzte Textstueck ging (streamBlockAfter). Belegt: TestTheTextBlockStaysTheStreamingOne,
TestGrowingLineStaysHiddenAfterAThought, und ein echter hermes-Lauf, in dem die
Zeilen vollstaendig erschienen.

Ausserdem: die 120-ms-Drossel ist aus (liveLayout = 0); sie hat jede fertige
Zeile noch einmal verzoegert.

## Stand 2026-12-04, 19:30: Die Eingabezeile schreibt nur noch das neue Zeichen

Martins Beobachtung: in st wird beim Tippen der komplette Eingabetext von vorne
vorgelesen, in der Hermes-CLI bleibt es still. Genau dieses Problem hatten wir
in lait schon (Skill lait-development, references/quiet-input-echo.md: bei jedem
Tastendruck die ganze Zeile neu = NVDA liest alles ab dem ersten Zeichen).

Messung wie dort (tmux pipe-pane, Bytes pro Tastendruck): vorher 58, 59, 60, 61,
62 Byte - wachsend mit der Zeilenlaenge, und im Strom stand jedesmal der ganze
Text. Ursache gefunden mit einer Zellenabfrage (GetContent) im draw:
viewer.RenderScreen schrieb die letzte Zeile jeden Bildes mit Leerzeichen voll
(Statuszeile, leer), der Prompt schrieb danach seinen Text darueber - tcell sah
jede dieser Zellen als geaendert und schrieb die ganze Zeile neu.

Fix: viewer.Viewer.OmitStatusRow; draw setzt es auf a.ps.Active. Solange die
Eingabe offen ist, laesst die Seite die letzte Zeile in Ruhe.
Gemessen danach: 50 Byte je Tastendruck, davon genau EIN Zeichen; der Rest sind
Cursor- und Farbfolgen.

Nebenbei: der Freigabedialog wurde in Martins Sitzung erfolgreich bedient (er
sieht brauchbar aus). Die dort laufende st-Sitzung hat allerdings angefangen,
Code zu aendern - Martin hat sie beendet; gearbeitet wird in der Hermes-Sitzung.

## Ablage der Screenreader-Regeln

Die vier Regeln (Statuszeile, Eingabezeile ohne Volltext-Echo, zeilenweises
Streaming, kurze Faltzeilen), die Messungen und das Messrezept stehen jetzt als
eigene Datei im Skill suntoad-development: references/screenreader-terminal.md.
Wer hier an der Anzeige arbeitet, liest die zuerst.

Hinweis: SKILL.md ist an der Grenze von 100.000 Zeichen; neue Erklaerung gehoert
deshalb in references/, nicht in den Rumpf.

## Stand 2026-12-04, 19:45: Cursor ans Seitenende, Eingabezeile ohne Farbwechsel

Martins zwei Meldungen:

1. Nach dem Absenden stand der Lesecursor nicht dort, wo der neue Text kommt.
   Ursache in liveApply: bei follow ging er an den ANFANG des neuesten Blocks.
   Bei einer langen Antwort liegt der weit oben. Jetzt a.cursorToEnd(): ans Ende
   der Seite, wo die naechsten Woerter landen. Belegt im tmux mit dem
   streamenden Fake-Agenten: Cursor lief 14, 15, 16 mit und blieb am Ende.

2. Die ganze Eingabezeile wurde weiter vorgelesen, obwohl pro Taste nur ein
   Zeichen geschrieben wird. Naechster Verdacht: die Stilwechsel. Die
   Eingabezeile hatte schwarze Schrift auf weissem Grund; tcell schickte je
   Taste eine SGR-Folge, und das Terminal meldet die Zeile dann als geaendert.
   Jetzt tcell.StyleDefault in prompt.Render und renderMulti - die Zeile nutzt
   die Farben des Terminals. Gemessen: 50 auf 41 Byte je Taste, davon genau ein
   Zeichen; der Rest sind Cursorfolgen von tcell.

   Bleibt es trotzdem laut, ist der naechste Schritt, die getippten Zeichen
   direkt ins Terminal zu schreiben statt durch den Zellpuffer - so wie lait es
   macht (delta, ein Byte). tcell zeigt den Cursor in jedem Bild neu an
   (/x1b[?25h, /x1b[0 q), und das ist der verbleibende Unterschied zu lait.

Neuer Waechter: internal/viewer/statusrow_test.go (TestTheInputLineKeepsItsRow)
haelt fest, dass die Seite die Eingabezeile nicht ueberschreibt.

## Stand 2026-12-04, 20:12: Die Eingabe haelt ihren ganzen Block frei

Martins Beobachtung: in der ersten Zeile ist beim Tippen Ruhe, ab der zweiten
Zeile liest NVDA wieder alles von vorne.

Gemessen (tmux pipe-pane, Breite 60): bis zum Umbruch 43 Byte je Taste, ab der
zweiten Zeile 114 und mehr, und im Strom stand die ERSTE Zeile jedesmal komplett.
Ursache: Viewer.OmitStatusRow schuetzte nur die letzte Zeile; die Eingabe
braucht ab dem Umbruch zwei, und die vorletzte gehoert der Seite.

Fix: Viewer.ReservedRows (Anzahl der Zeilen, die der Aufrufer malt) statt eines
Schalters fuer eine Zeile. contentHeight = height-1-ReservedRows, Statuszeile nur
bei ReservedRows == 0. draw setzt ReservedRows = a.ps.Rows(width)-1; prompt.Rows
sagt, wie viele Zeilen die Eingabe bei dieser Breite braucht.
Gemessen danach: 41 bis 43 Byte je Taste auch in der zweiten und dritten Zeile;
nur der Umbruch selbst kostet einmalig ein Neuzeichnen (179 Byte).

Waechter: internal/viewer/statusrow_test.go prueft beide Zeilen.

Ein Testlauf ./... schlug einmal an TestSecondReadComesFromTheCache fehl
(OCR-Modell: stream error, CANCEL vom Peer - Netz); einzeln wiederholt: gruen.

## Stand 2026-12-04, 20:30: Die Eingabe steht in einem festen Block unten

Martins Beobachtungen aus dem Eingabefeld (er tippte sie hinein statt sie zu
senden): in der ersten Zeile wieder das Echo der ganzen Zeile, ab der zweiten
still - aber beim Umbruch selbst liest NVDA wieder von ganz vorne.

Zwei Ursachen, beide behoben:

1. Das Echo in der ersten Zeile war mein Fehler: draw setzte ReservedRows auf
   "Zeilen - 1", bei einer Zeile also 0, und 0 hiess fuer den Viewer "keine
   Reservierung" - die Seite malte die Statuszeile wieder voll. Jetzt zaehlt
   ReservedRows ALLE Zeilen der Eingabe; der Viewer rechnet
   contentHeight = height - ReservedRows und malt die Statuszeile nur bei 0.
2. Der Umbruch: die Eingabe war unten verankert und wuchs nach OBEN, also
   verschob jede neue Zeile alle Zeilen darueber - ein einziges grosses
   Neuzeichnen (179 Byte), und NVDA las alles. Jetzt steht die Eingabe in einem
   festen Block von inputBlockRows = 6 Zeilen am unteren Rand und waechst in
   ihm nach unten (prompt.State.Block, blockTop, blockClear raeumt die
   unbenutzten Zeilen des Blocks).

Gemessen (Breite 60 und 70, ueber den Umbruch hinweg): 41 bis 43 Byte je
Tastendruck, kein Ausreisser mehr (vorher 179 am Umbruch).

Nebenwirkung, bewusst: die Eingabe sitzt sechs Zeilen ueber dem unteren Rand,
darunter bleibt der Block leer, und die Seite hat so lange sechs Zeilen weniger.

Dazu in der Wartung: die Eingabezeile nutzt tcell.StyleDefault (keine eigenen
Farben), weil ein Stilwechsel je Taste eine SGR-Folge schickt.

## Nachtrag 20:40: Martins Abnahme und die Grenze des Blocks

Martin: "sieht eigentlich gut aus, bis zur 7 zeile, dann jeweils beim betreten 1x
ansage gesamter text, aber nicht mehr beim tippen. wuerde sagen das hat es soweit
geloest."

Damit ist das Tippen ruhig. Die eine Ansage beim Betreten der siebten Zeile ist
die Grenze des festen Blocks (inputBlockRows = 6): waechst der Text darueber
hinaus, muss der Block hoeher werden, und dabei verschiebt sich alles darueber -
einmal, dann wieder still bis zur naechsten Stufe. Wer das seltener will, setzt
inputBlockRows in cmd/st/main.go groesser (kostet der Seite entsprechend viele
Zeilen, solange die Eingabe offen ist).

## Stand 2026-12-04, 21:40: Die Spur des streamenden Blocks kommt aus appendToBlock

Martins Meldung: Eingabe still, Gruppen still, aber die Zwischentexte des
Agenten kamen wieder wortweise.

Beim Nachmessen mit echtem hermes (SUNTOAD_ACP_LOG, Bildschirmabgriffe alle
80 ms) kamen die Zeilen vollstaendig. Im Protokoll war aber zu sehen, dass die
Spur des streamenden Blocks nur zufaellig stimmte: lastProse wurde als
"len(Blocks)-1" geraten, und appendToBlock haengt Text auch an einen BESTEHENDEN
Block an. Stimmt das nicht, zeigt die Spur auf einen Denk- oder Werkzeugblock,
kein Prosablock wird zurueckgehalten - und der Text waechst wortweise.

Jetzt gibt appendToBlock den Index zurueck, in den es geschrieben hat, und
streamBlockAfter prueft ihn: zeigt er nicht auf einen Assistentenblock, nimmt es
den letzten Assistentenblock ohne abschliessenden Zeilenumbruch.

Dazu eine Spurdatei: mit SUNTOAD_ACP_LOG=/pfad schreibt liveApply jede Runde
"apply blocks=N lastProse=X stream=Y kinds=..." nach /pfad.blocks. Damit ist
beim naechsten Mal sofort sichtbar, ob die Spur stimmt.

Gemessen: 13 Bildschirmwechsel fuer eine Antwort von zehn Zeilen, jede Zeile
vollstaendig.

## Stand 2026-12-04, 21:50: Eine unveraenderte Seite wird nicht neu gezeichnet

Martins Meldung nach der Block-Spur-Korrektur: Text kommt weiter wortweise.
Die Spur stand diesmal richtig (stream=4 auf den Assistentenblock), also lag es
nicht mehr am Zurueckhalten, sondern am Zeichnen: jede Textstuecke-Runde baute
die Seite neu und rief setPage - tcell zeigte den Cursor neu an, und der
Screenreader liest dann die Zeile am Cursor noch einmal.

Jetzt vergleicht liveApply die neu gebaute Seite mit der angezeigten (sameLines)
und kehrt zurueck, solange sich nichts sichtbar geaendert hat. Damit aendert
sich der Bildschirm nur noch, wenn eine volle Zeile dazukommt.
Gemessen mit dem streamenden Fake-Agenten: vier Zeilen Antwort, vier
Bildwechsel, jeder mit einer vollen Zeile.
Waechter: cmd/st/samelines_test.go.

Sitzung neu gestartet mit SUNTOAD_ACP_LOG=/root/.hermes/cache/scratch/live.log.

## Stand 2026-12-04, 22:55: Was die Spur ueber die stueckweise Ausgabe sagt

Martins Turn mit SUNTOAD_ACP_LOG ergab in live.log.draw 194 Eintraege: 166
"skip" (nichts gezeichnet, nur die zurueckgehaltene Zeile wuchs) und 28 "draw".
Die Zeichnungen kamen in der Antwortphase genau dann, wenn die Seitenzeilen
22, 24, 25, 26, 27, 28, 30, ... 44 dazukamen - also eine Zeichnung pro fertiger
Zeile, nie ein halbes Wort. Die frueheren Zeichnungen (7 bis 19) sind
Verbindungsmeldungen und die Gruppenkoepfe Denken und Werkzeug.

Farben sind nicht die Ursache: die Seite wurde schon immer mit dem
Standardstil gezeichnet. Nur die Statuszeile hatte schwarz auf weiss, und das
ist jetzt auch weg (der Leser hoert, er sieht nicht).

Damit ist die Ausgabe zeilenweise, nicht wortweise. Wer sie ganz still haben
will, muss die Zeilen selbst zurueckhalten, bis der Zug vorbei ist - dann gibt
es waehrend des Zuges gar keine Aenderung, aber auch keinen Fortschritt.

## Stand 2026-12-04, 23:20: Zeilen mit der veraenderlichen Info zuerst, :focus ohne !

Martins drei Wuensche zur Ausgabe. Was davon jetzt gilt:

1. :focus blendet alles aus, was nicht Unterhaltung ist - Denken, Werkzeuge,
   deren Ausgaben. Vorher verschwanden nur die Denkbloecke. Der Befehl geht im
   Gespraech jetzt auch ohne '!' (":focus", ":focus aus", ":focus an"); andere
   Befehle brauchen weiter das '!'. Meldung: "nur Gespraech" / "alles an".
2. Gruppierung: Der "Ausgaben"-Mantel um die Laeufe ist weg. Je Art bleibt ein
   Lauf eine Zeile: "Denken +", "2 Werkzeuge +"; ein einzelner Werkzeugaufruf
   steht fuer sich, weil ein Lauf aus einem Block keinen Mantel braucht.
3. Die veraenderliche Info steht vorn: aus "Werkzeug: search_files: *.go" wurde
   "search_files *.go", aus dem Lauf "Werkzeug" wurde "2 Werkzeuge" (die Zahl
   ist das Veraenderliche), Denkbloecke zaehlen als "2 Denkbloecke".

Beispiel, wie die Seite jetzt aussieht (60 Spalten, ausgerollt):
    Du +
    pruef mal die dateien
    Denken +
    2 Werkzeuge +
    Assistent +
    Ich habe zwei Dateien angesehen.
    bash go build ./... +
    Assistent +
    Der Build ist gruen.
Mit ":focus aus" bleibt davon nur Du und Assistent samt Text.
Waechter: TestTreeGroupsRunsAndTurns (kein Mantel), TestTheChangedPartStandsFirst,
TestFocusLeavesTheThoughtsOut (Werkzeugzeile verschwindet mit).

## Stand 2026-12-04, 23:35: Plan, den Browser an den Agenten zu geben

Martins Frage: kann der Agent den Browser in st benutzen, ueber ACP?
Antwort: ja, ueber MCP-Server, die st beim session/new mitgibt - der
Hermes-ACP-Adapter bindet sie je Unterhaltung (acp_adapter/server.py,
_register_session_mcp_servers). Der Plan steht in docs/design/mcp-browser.md,
die Tickets unter dem Epic suntoad-28h:

- suntoad-3md  MCP-Grundgeruest und Anbindung an session/new
- suntoad-45r  seite_lesen und seite_links ueber die Warteschlange
- suntoad-w71  oeffne, klick, zurueck im Agenten-Puffer
- suntoad-k3b  formular und tabs, danach Aufraeumen

Jeweils blockierend nacheinander, dazu suntoad-7vo (Freigabe pro Puffer).
Martins Entscheidungen vom 04.12. sind eingearbeitet: kein eigener
Agenten-Puffer, sondern ein geteiltes Fenster - ":teilen" gibt den aktuellen
Puffer frei, ":teilen aus" nimmt sie zurueck, Vorgabe nichts geteilt, "geteilt"
steht in der Kopfzeile. Erste Stufe: lesen und klicken; Passwortfelder nie mit
Wert in der Antwort; Formulare fuellt und sendet Martin selbst. Gebaut ist noch
nichts.

## Stand 2026-12-05, 10:40: :links und :felder mit Nummern

suntoad-xlo gebaut. Zwei Listen wie :ls, aus dem, was die Seite schon weiss:

- :links - alle Links der Seite, in Lesereihenfolge nummeriert:
  "1  Verweis  ->  https://example.com/". Enter springt zur Zeile mit dem Link,
  B kommt zur Liste zurueck.
- :felder - alle Eingabefelder: "1  Benutzername, text, martin",
  "2  Passwort, password, (gesetzt)", "3  Anmelden, submit, Anmelden".
  Ein Passwort zeigt nie seinen Wert.

Die Nummerierung ist die gemeinsame Sprache mit dem Agenten: was :links als 1
zeigt, ist spaeter "klick 1" (suntoad-w71). Deshalb liegen pageLinks und
pageFields in cmd/st/lists.go und nicht in der Anzeige.

Bau: cmd/st/lists.go (pageLinks, pageFields, listJump, openListPage, listEnter),
Verdrahtung in follow() vor currentLink, setPage raeumt listJump ab.
Waechter: cmd/st/lists_test.go (Reihenfolge, Passwort ohne Wert, Enter springt
zur Zeile). In tmux geprueft: :links auf probe.html springt auf die Zeile des
Verweises, :felder auf einer Anmeldeseite zeigt (gesetzt) statt des Passworts.

## Stand 2026-12-05, 11:05: Die Listen sind rot-geprueft, nicht nur gruen

Nach dem Test-Skill (writing-meaningful-tests) nachgezogen, weil die Tests zur
Liste NACH dem Code entstanden waren:

Neue Behauptungen, jede einzeln durch den echten Weg:
- :links erreicht die Liste ueber die Befehlstabelle (a.command), nicht nur die
  Hilfsfunktion; die Zuordnung hat so viele Zeilen wie die Seite Links.
- :felder nennt Nummer, Beschriftung und Typ; der Passwortwert steht nicht drin,
  "(gesetzt)" schon (positiv und negativ geprueft).
- Enter auf der Liste laeuft ueber follow(), nicht nur ueber listEnter.
- Ein Seitenwechsel raeumt die Zuordnung ab (setPage).
- Eine Seite ohne Links sagt es und laesst die Seite stehen.
- Eigenschaft: fuer jede Seitenform laufen die Nummern 1..n und jeder Eintrag
  zeigt auf eine Zeile, die genau diesen Link traegt.

Rot-Beweise per Hand-Sabotage (Quelltext brechen, einen Test laufen lassen,
zuruecknehmen), alle sechs plus die Eigenschaft:
- Nummer um eins verschoben: "Link 0 hat Nummer 0".
- Passwortwert durchgereicht: "Passwortwert steht in der Liste: geheim".
- Sprungziel auf 0: "Cursor auf Zeile 0, erwartet 1".
- listEnter-Aufruf aus follow entfernt: "Enter hat die Seite nicht zurueckgebracht".
- Befehlszweig umbenannt: ":links hat keine Listenseite gesetzt".
- setPage-Aufraeumen entfernt: "Zuordnung blieb nach dem Seitenwechsel stehen".

go test ./... rc=0, 45 Pakete ok; go vet gruen; Binary neu gebaut.

## Stand 2026-12-05, 11:40: suntoad-bw9 umgesetzt

Englische Projektsprache durchgesetzt. Deutsche Befehlswörter entfernt:
fokus, auftraege, sitzungen, liste, gespraech, fortsetzen, weiter, ansicht,
links/linkliste, felder/formulare, puffer, neu, quelle, meldungen. Neu wirken
:linklist und :fields. :focus nimmt nur on/off, :pandoc nur full, :display nur
read/md/html/article. Die CDP-Tabelle kennt kein puffer mehr.

Ausgaben und Hilfe sind englisch: helpPage in cmd/st/commands.go und CDP-Hilfe
in cmd/st/cdpcmds.go, Statusmeldungen in cmd/st, Berechtigungsdialog in
cmd/st/perm.go, Sitzungsliste in cmd/st/aisessions.go, Bildzeilen mit Image
statt Bild, Checkboxwerte mit on/off. Der MCP-Plan nennt die Werkzeuge jetzt
buffer_list, page_read, page_links, open, click, back, share und form.

Waechter: cmd/st/lang_test.go (TestGermanCommandWordsAreGone). Endlauf
proc_a555: go test ./... rc=0, 45 Pakete ok, go vet ok, Build und Install ok.
In tmux geprueft: :help englisch, :linklist zeigt "1 Verweis", :buffers zeigt
die Pufferliste, -display article laeuft.

## Stand 2026-12-05, 12:40: Zahlen belegt, MCP-Grundgeruest (suntoad-3md)

Nummern: cmd/st/numbers_test.go beweist, dass die Nummer auf :linklist/:fields
dieselbe ist wie die in pageLinks/pageFields, stabil zwischen zwei Stufen und
Enter auf Zeile N genau auf der Zeile des Links/Feldes N landet. Hand-
Sabotage (Number: len(out)) macht den Test rot, danach gruen.

MCP: neu internal/mcp (Server, 127.0.0.1, 32-Byte-Token, initialize/tools-list/
tools-call, falsches Token 404). internal/acp: NewSession/Resume/Load nehmen
mcpServers entgegen. cmd/st/live.go: startMCP mit buffer_list, shutdownAgents
schliesst den Server. Tests: internal/mcp (Init/List/Call/404/Entry), cmd/st
(numbers_test). Endlauf: go test ./... rc=0, 46 Pakete ok, vet ok, Build/Install ok.

Offen: echter Hermes-Beweis (mcp-suntoad in der Werkzeugliste), danach
page_read/page_links ueber die Warteschlange (suntoad-45r), Freigabe :share
(suntoad-7vo).

## Stand 2026-12-05, 13:20: MCP-Ausbau (45r, w71, 7vo)

Werkzeuge: buffer_list, page_read, page_links, open, click, back in
cmd/st/mcp.go. Warteschlange eventMCP: HTTP-Handler postet, loop() und load()
fuehren auf der Anzeige-Schleife aus (eventMCP -> serveMCP). Freigabe :share /
:share off in commands.go, Marker "shared" in buffers.go. Nur geteilte Puffer
antworten, sonst Fehler "is not shared - :share in st shares it".
Test: TestMCPToolsNeedSharing. Endlauf rc=0, 46 Pakete ok, vet ok, Build/Install ok.

Tickets 45r, w71, 7vo umgesetzt, Schliessen blockiert von suntoad-3md (echter Hermes-Beweis
durch Martin), suntoad-k3b (Aufraeumen). Pruefung durch Martin spaeter.

## Stand 2026-12-05, 13:50: Inline-Kommentare (suntoad-15k umgesetzt)

cmd/st/comment.go: diffAdditions (LCS, nur Ergaenzungen, Loeschungen still),
commentFor (Kontext 2 davor/1 danach), buildCommentMessage (mehrere Bloecke,
leere Edits fallen weg). Auf der Unterhaltung: i/o oeffnet den Block unter
dem Cursor in der Eingabezeile, Strg+Enter speichert den Edit, ein weiteres
Strg+Enter sendet alle Kommentare per liveSend. Tests: comment_test.go,
Sabotage "Kontext zu breit" macht TestCommentCarriesNarrowContext rot.
Endlauf rc=0, 46 Pakete ok, vet ok, Build/Install ok.

Tickets: suntoad-15k umgesetzt, echter Test durch Martin offen (er sagte
spaeter). suntoad-3md bleibt offen (Hermes-Beweis), suntoad-k3b Aufraeumen.
