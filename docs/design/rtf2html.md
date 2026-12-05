# rtf2html: RTF als Seite im Browser lesen

Stand 2026-11-25: **gebaut**, Stufen 1 bis 5 und 7 (siehe „Was gebaut ist“ am
Ende). Auftrag Martins war ein rtf2html-Leser für suntoad, möglichst auf dem
rtf2md-Code aus akmesh aufbauend. Dieser Text ist der Plan.
Ticket: `suntoad-2g7.10` unter Epic `suntoad-2g7`.

## Warum überhaupt, und warum HTML

RTF ist das letzte Format ohne HTML-Vorstufe. EPUB ist XHTML, PDF hat bei uns
einen Strukturbaum, und für docx gibt es den HTML-Renderer in notker
(`html.go`, Ticket `b132228`). Für RTF existiert nur `internal/rtfmd` in akmesh,
und das schreibt Markdown. Ein Umweg über Markdown würde genau das wegwerfen, was
ein Browser braucht: Tabellen, Link-Ziele, Schriftgrößen.

Der Leser ist ein Filter wie `internal/mdhtml`: RTF rein, HTML raus, danach ist
es eine gewöhnliche Seite mit h/H, l/L, Tab, Enter und `:savePdf`.

## Was rtfmd heute kann (im Code gelesen, 2026-11-24)

`~/akmesh/internal/rtfmd/rtfmd.go`, 540 Zeilen, keine Abhängigkeit außer
`htmlmd` für das Escaping:

- Tokenizer über Gruppen, Control Words mit Parameter, `\'hh` in cp1252,
  `\uN` mit `\ucN`-Rückfallzeichen, `\tab`, `\line`, `\par`, `\pard`.
- Auszeichnung: `\b`, `\i`, `\plain`; `\ul` fällt weg (Markdown kann keine
  Unterstreichung).
- Absatzart: `\sN` mit der Namenstabelle aus `stylesheet` ergibt die
  Überschriftenstufe; `\pn`, `\pntext`, `\pnlvlblt` und `\pnlvlbody` ergeben
  Aufzählung oder Nummerierung.
- Der Absatz wird als `[]seg` gesammelt (Text, fett, kursiv), beim Absatzende
  entschieden und mit Markdown-Zeichen gerendert (`render`, `ending`).
- Übersprungen: `fonttbl`, `colortbl`, `stylesheet` (separat gelesen), `info`,
  `pict`, Kopf- und Fußzeilen, Fußnoten, `field`/`fldinst`, `object`, Tabellen-
  und Listen-Zielexterne.

Was dabei verloren geht und für einen Browser zählt:

1. **Tabellen** - `\trowd`, `\cellx`, `\cell`, `\row` sind unbekannt; Zellen
   laufen mit Tabulatoren ineinander.
2. **Link-Ziele** - `\field{\*\fldinst{HYPERLINK "..."}}` wird als Ziel
   übersprungen, auch der sichtbare Text verschwindet mit ihm.
3. **Listenebenen** - `\li`/`\pnindent` werden nicht gelesen; jede Liste ist flach.
4. **Schriftgröße, Ausrichtung, Farbe** - `\fs`, `\qc`/`\ql`/`\qr`, `colortbl`
   werden nicht verwendet. Für die Engine ist CSS billig, also ein billiger
   Gewinn.
5. **Bilder** - `\pict` wird übersprungen.

## Bauform: zwei Stufen statt eines Schreibers

`rtfmd` mischt Lesen und Schreiben: der Walker schreibt Markdown-Zeichen direkt
in einen Puffer. Für HTML wäre das ein zweiter solcher Schreiber, und beim
dritten Ziel (Text für die Zwischenablage?) ein dritter. Deshalb:

    internal/rtfhtml/
        token.go    Tokenizer (Kopie aus rtfmd, unverändert)
        parse.go    RTF -> []Block (Absätze, Listen, Tabellen, Läufe)
        html.go     []Block -> HTML
        *_test.go   Fixtures als RTF-Strings im Test, wie in rtfmd

    type Run struct {
        Text      string
        Bold      bool
        Italic    bool
        Underline bool
        Size      int    // half points, 0 = unknown
        Link      string // href, leer wenn keiner
    }

    type Block struct {
        Kind  Kind   // Paragraph, Heading, ListItem, Table
        Level int    // Heading-Stufe 1..6, Listenebene
        Runs  []Run  // Paragraph, Heading, ListItem
        Items [][]Block // ListItem: Inhalt, Table: Zellen
        Rows  [][][]Block // Table
    }

Vorteil: Der Parser ist ohne HTML prüfbar (Test auf Blöcke), der HTML-Schreiber
ohne RTF (Test auf Blöcke), und ein späteres Markdown-Ziel wäre ein dritter
Schreiber über derselben Struktur statt ein zweiter Parser.

## Stufen

### Stufe 1: Gerüst, Absätze und Auszeichnung (klein)

Tokenizer und Absatzsammlung aus `rtfmd` übernehmen, `ending`/`render`
durch `parse` + `html` ersetzen.

- Absatz -> `<p>`, fett -> `<strong>`, kursiv -> `<em>`, beides verschachtelt.
- `\line` -> `<br>`, `\tab` -> Tab-Zeichen (oder vier Leerzeichen? entschieden
  wird es im Test an einer Tabelle ohne `\trowd`).
- `\par` -> Absatzende, `\pard` -> Formatrücksetzung.
- Escaping mit `html.EscapeString`, nicht mit den Markdown-Regeln aus
  `htmlmd` - Umlaute und `&` sind der einzige Fall.
- Überschriften aus `\sN` wie bisher (`headingLevel`), Stufe auf 1..6 begrenzt.

Abnahme: RTF mit drei Absätzen, fett, kursiv und einer Überschrift ergibt genau
die erwarteten Tags; ein Absatz mit `\plain` mitten im Satz behält seinen Text
und verliert nur die Auszeichnung (Negativfall, sonst prüft der Test nichts).

### Stufe 2: Listen mit Ebene

`\li` (Einzug in Twips) und `\pnindent` lesen, `\pnlvlblt` gegen `\pnlvlbody`
wie bisher. Ebene aus dem Einzug: 0 bis 720 Twips = Ebene 1, dann je 720 eine
Ebene, gedeckelt auf 6.

Abnahme: zwei Ebenen ergeben `<ul><li>...<ul><li>...`, und eine Aufzählung nach
einer Nummerierung beginnt mit `<ol start="1">` neu. Beide Fälle in einem RTF,
weil die Reihenfolge der Fehler sonst nicht auffällt.

### Stufe 3: Tabellen (der größte Gewinn)

RTF-Tabellen sind zeilenweise: vor jeder Zeile steht `\trowd`, je Zelle ein
`\cellxN` mit der rechten Kante in Twips, die Zellen enden mit `\cell`, die
Zeile mit `\row`.

- Beim `\cell` den Inhalt der Zelle als eigene Blockliste parsen (derselbe
  Parser, rekursiv), beim `\row` die Zeile schließen.
- Erste Zeile mit `\trhdr` oder erkennbar anders formatiert -> `<thead>`? RTF
  kennt keine Kopfzeile; Vorgabe: erste Zeile wird `<thead>`, wenn
  `\trhdr` gesetzt ist, sonst bleibt alles `<tbody>`. Nicht raten.
- Spaltenbreiten aus `\cellx` als `<colgroup>` mit Prozentwerten - die Engine
  kann das, und ein Screenreader liest die Spaltenzahl dann nicht als Text.

Abnahme: eine 2x2-Tabelle mit Kopfzeile ergibt `<table>` mit zwei `<tr>` und je
zwei `<td>`; ein Absatz innerhalb einer Zelle bleibt ein Absatz, keine
Zeilenumbrüche. Ohne `\trowd` im Fixture entsteht KEINE Tabelle (Mutation).

### Stufe 4: Hyperlinks

`\field{\*\fldinst{HYPERLINK "https://..."}}{\fldrslt{\ul Text}}`: das Ziel aus
`fldinst`, den Text aus `fldrslt`. Der Skip-Mechanismus muss dafür einen
Sonderfall bekommen: `fldinst` wird nicht mehr blind übersprungen, sondern in
einem eigenen Puffer gesammelt, `fldrslt` liefert den sichtbaren Text.

- Nur `HYPERLINK` auswerten; andere Felder (Datum, Seite, Verweise) behalten
  ihren `fldrslt`-Text ohne Ziel.
- Relative Ziele gegen den Dateipfad auflösen, wie es `mdhtml` und
  `browser.Load` schon tun (`attachMarkdownLinks` ist das Vorbild).

Abnahme: ein Feld ergibt `<a href="https://example.com/">Text</a>`, ein
Datum-Feld ergibt Text ohne `<a>`, und ein Feld ohne `fldrslt` verschwindet
nicht spurlos (Text aus `fldinst` wenigstens als Text).

### Stufe 5: Schriftgröße und Ausrichtung

`\fsN` (halbe Punkte) als `style="font-size:Npt"`, `\qc`/`\qr`/`\qj` als
`text-align`. Kein Überschriften-Raten aus der Größe: die Stufe kommt aus dem
Stil, wie bisher.

Abnahme: ein Absatz mit `\fs28` trägt `font-size:14pt`; ein Absatz ohne `\fs`
trägt kein style-Attribut (keine erfundene Größe).

### Stufe 6: Bilder (zuletzt, und nur wenn es sich lohnt)

`\pict` mit `\pngblip` oder `\jpegblip` und Hex-Daten: die Bytes dekodieren,
neben dem Dokument ablegen (wie `epubmd.HTMLInto` es mit `images/` macht) und
als `<img src="images/bild-1.png" alt="">` einsetzen. Ein Bild ohne
Alternativtext wird NICHT angekündigt (dieselbe Regel wie bei den Bildern in
der Textansicht, siehe Skill suntoad-development).

`\wmetafile` (WMF) wird nicht dekodiert; das Bild wird übersprungen und im
Status gemeldet, nicht still.

### Stufe 7: Anschluss an den Browser

`browser.Load` erkennt `.rtf` an der Endung und am Bytesanfang (`{\rtf`), ruft
`rtfhtml.HTML` und schickt das Ergebnis durch denselben Weg wie eine
Markdown-Datei. Danach gilt: h/H, l/L, Tab, Enter und `:savePdf` wirken ohne
Zusatzcode.

Abnahme: `st --plain datei.rtf` gibt die Absätze, die Überschrift und den Link;
mit leerem PATH (kein pandoc) - das ist der Unterschied zu vannevar.

## Prüfen

- Fixtures als RTF-Strings im Test (wie `rtfmd_test.go`: `{\rtf1\ansi\ansicpg1252\deff0 ...}`).
- Ein echtes RTF gegenprüfen: `soffice --headless --convert-to rtf` aus
  `testdata/probe.html`, dann die Ausgabe lesen. LibreOffice schreibt andere
  Control Words als die Fixtures, und genau daran scheitern Leser.
- Jeder Negativfall gehört dazu: ohne Feld kein `<a>`, ohne `\trowd` keine
  Tabelle, ohne `\fs` kein style.
- Kein Test auf "irgendwie HTML": erwartete Tags wörtlich, sonst ist ein
  fehlender Absatz nicht von einem gelungenen zu unterscheiden.

## Grenzen (ehrlich, vor dem Bauen)

- Nur Codepages, die `cp1252` abdeckt plus `\uN`. Ein RTF in kyrillischer
  Codepage (`\ansicpg1251`) kommt falsch heraus; heute kann rtfmd das auch
  nicht. Wird als Meldung behandelt, nicht als stiller Fehler.
- Verschachtelte Tabellen und Zellen mit mehreren Absätzen sind in RTF erlaubt;
  Stufe 3 deckt eine Ebene ab, tiefer wird nicht versprochen.
- Felder mit geschachtelten Gruppen (`\field` in `\field`) sind selten und
  werden nicht versprochen.
- Schriftarten (`fonttbl`) werden nicht ausgewertet: die Seite bekommt die
  Standardschrift der Engine. Für die Lesbarkeit reicht das, für
  Layouttreue nicht - und Layouttreue ist nicht das Ziel.

## Aufwand

Stufe 1 und 2 sind zusammen ein halber Tag (der Tokenizer liegt vor), Stufe 3
ein halber Tag, Stufe 4 ein halber, Stufe 5 eine Stunde, Stufe 6 ein halber
Tag für PNG/JPEG plus die Ablage, Stufe 7 eine Stunde. Reihenfolge wie oben;
nach Stufe 3 ist der Leser für echte Dokumente brauchbar, Stufe 4 macht ihn für
einen Browser erst nützlich.

## Rückfluss nach akmesh

`rtfmd` bleibt, wo es ist: akmesh braucht Markdown für `any2md` und `rg --pre`.
Die Kopie in suntoad ist der Weg, den dieses Projekt schon zweimal gegangen ist
(Kopieren, anpassen, Herkunft in die Commit-Nachricht). Damit die Verbesserungen
nicht in suntoad versanden:

**Besitz und Richtung.** Der Parser (`token.go`, `parse.go` - also die
Blockstruktur aus Absätzen, Listen, Tabellen, Feldern) gehört künftig akmesh,
der HTML-Renderer gehört suntoad. Nach dem Rückfluss kopiert suntoad den Parser
neu aus `akmesh/internal/rtfmd`, statt ihn weiterzuentwickeln; akmesh bekommt
den HTML-Renderer nicht.

**Träger.** `acmesh-crc9` in akmesh (angelegt am 2026-11-24), verweist auf
dieses Dokument und auf `suntoad-2g7.10` und führt den Stand mit: was in
suntoad gebaut ist und in akmesh noch fehlt.

**Was zurückfließt, in der Reihenfolge der Stufen:**

1. Das Zweistufen-Modell selbst (`[]Block` mit Läufen) - der eigentliche
   Umbau. akmeshs `rtfmd.Convert` wird dann `parse` + vorhandener
   Markdown-Renderer; das Markdown-Verhalten muss dabei gleich bleiben
   (Vergleich der Ausgabe vorher/nachher an den bestehenden Fixtures).
2. Tabellen (Stufe 3) - `\trowd`/`\cellx`/`\cell`/`\row`.
3. Link-Ziele (Stufe 4) - `\field` mit `HYPERLINK`. Für Markdown heißt das
   `[Text](url)`, für die Suche in `rg --pre` heißt es, dass Linktext nicht
   mehr verschwindet.
4. Listenebenen (Stufe 2), `\fs`/Ausrichtung (Stufe 5), `\pict` (Stufe 6),
   soweit sie für Markdown sinnvoll sind - Bilder in `any2md` sind eine eigene
   Entscheidung, kein Automatismus.

**Auslöser, damit es nicht "irgendwann" heißt:**

- Nach Stufe 3 in suntoad wird das akmesh-Ticket bearbeitet (Tabellen sind der
  größte Gewinn auch für `any2md`).
- Jeder Fehler, der im kopierten Parser auffällt und akmesh genauso trifft, wird
  sofort im akmesh-Ticket vermerkt, nicht erst am Ende (dieselbe Regel wie bei
  Nebenbefunden im suntoad-Workflow).
- `suntoad-2g7.10` wird erst geschlossen, wenn der Rückfluss entweder erledigt
  ist oder das akmesh-Ticket den verbliebenen Rest mit Namen nennt. Der
  Close-Grund nennt dann beide Kennungen.

**Prüfweg in akmesh.** `go build ./... && go test ./internal/rtfmd` mit den
bestehenden Fixtures als Regressionsschutz, dazu ein Lauf über `any2md` auf
einer echten RTF-Datei; Markdown-Ausgabe vor dem Umbau festhalten und danach
zeilenweise vergleichen (das ist der Beleg, dass der Umbau nichts verschlechtert).

**Divergenz-Schutz.** Der Paketkommentar der suntoad-Kopie nennt Herkunft,
Commit und die Akmesh-Kennung des Rückflusses. Wer dort den Parser ändert, liest
den Satz, bevor er es tut.

## Verhältnis zu akmesh

Ursprung und Kopierregel stehen oben; kurz: `rtfmd` bleibt die Heimat von
Markdown, `rtfhtml` die Heimat von HTML, der Parser ist gemeinsam und lebt nach
dem Rückfluss in akmesh.

## Was gebaut ist (2026-11-25)

`internal/rtfhtml` mit `parse.go` (Tokenizer aus rtfmd, Parser zu Blöcken),
`html.go` (Blöcke zu HTML) und `api`-Funktionen `Parse`, `HTML`, `Render`.
Stufen 1 bis 5 und 7 stehen, Stufe 6 (Bilder) nicht.

Belegt durch neun Tests mit RTF-Strings und durch zwei echte Gegenläufe mit
LibreOffice:

- `soffice --headless --convert-to rtf` aus einer docx: `st --plain` gibt
  `# Ein Probedokument`, `## Was drinsteht` und die Absätze mit Umlauten,
  bei leerem PATH.
- `probe.html` über LibreOffice nach RTF: Tabelle mit drei Zeilen erkannt,
  Link als `a href` vorhanden. Überschriften erscheinen dort NICHT als
  Überschrift, weil LibreOffice beim HTML-Import keine Stilnamen schreibt
  (`\s1` fehlt in der Datei) - der Leser rät nicht aus der Schriftgröße, wie
  im Plan festgelegt.

Was der echte Lauf an Fehlern zeigte und was daraus wurde:

- Die `\*`-Destination eines echten Dokuments trug Metadaten
  ("AppVersion 12.0000") in die Überschrift. Jetzt gilt: nach `\*` wird alles
  übersprungen, was der Leser nicht kennt
  (`TestStarDestinationStaysOffThePage`).
- Die Schriftgröße wurde als `<span>` um die ganze Überschrift gelegt, und damit
  verlor die Zeile ihre Stufe. In Überschriften steht jetzt kein span.
- Dabei kam ein Fehler des Browsers heraus, nicht des Lesers:
  `<h1><strong>Text</strong></h1>` verliert in `--plain` das `#`. Eigenes Ticket
  `suntoad-2uh`.

Offen: Stufe 6 (Bilder aus `\pict`), und der Rückfluss des Parsers nach akmesh
(`acmesh-crc9`). Der Parser hier ist die Weiterentwicklung; akmesh bekommt ihn
zurück, statt dass beide auseinanderlaufen.

