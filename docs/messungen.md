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

## Textschicht (textlayer), 2026-11-19

Frage: kommt man an Textzeilen und Seitenschnitte heran, ohne das Fremd-Repo
zu ändern? PageLayout exportiert nur Info, Links, Paint, Page, PaintVector;
paginate.Paginate braucht *layout.Box, und den gibt PageLayout nicht heraus.
Antwort: ja, über einen eigenen paint.Canvas, der Mark und Glyphs
mitschreibt (Paket textlayer).

    go test ./textlayer/ -v

Gemessen auf testdata/probe.html:

    12 Zeilen, 12 Blöcke, 1 Link
    Rollen in Lesereihenfolge: h1, p, p, h2, li, li, th, th, td, td, td, td
    Überschriftsebenen 1 und 2, Link https://example.com/ mit Text "Verweis"

Gemessen auf einem im Test erzeugten Dokument (30 Absätze zu je 40 Wörtern,
A4, Seitenhöhe 1000 px):

    91 Zeilen, 2 Umbrüche, also 3 Seiten

Sperre per Mutation geprüft: verwirft man alle Zeilen unterhalb y=200, werden
TestProbeTextIsCompleteAndInOrder und TestBlocksCarryRoleAndLevel rot.

Grenzen dieser Messung: die Zeilenhöhe ist geschätzt (ascent 0,80 und
descent 0,25 der Schriftgröße), nicht gemessen; Floats, mehrspaltiger Satz
und absolut positionierte Kästen sind ungemessen, ebenso die Trennung zweier
Zellen einer Tabellenzeile, die auf derselben Grundlinie stehen.

## Mehrseitiges PDF (cmd/html2pdf), 2026-11-19

Dokument: 30 Absätze zu je 60 eindeutigen Wörtern (a00w00 bis a29w59), A4,
16 px, dazu eine h1.

    go test ./cmd/html2pdf/ -v
    go run ./cmd/html2pdf -file <dieselbe Datei>.html -out /tmp/long.pdf
    qpdf --qdf --object-streams=disable /tmp/long.pdf /tmp/o.pdf
    grep -ao "/S /[A-Za-z0-9]*" /tmp/o.pdf | sort | uniq -c
    grep -ao "/StructParents [0-9]*" /tmp/o.pdf | sort | uniq -c
    pdftotext /tmp/long.pdf - | grep -o "a[0-9][0-9]w[0-9][0-9]" | wc -l

Gemessen:

    4 Seiten, 4 verschiedene /StructParents (0..3)
    Document 1, H1 1, P 43  (40 Absätze, davon 3 über eine Seitengrenze
    geteilt und deshalb je zwei P-Elemente)
    glyphs=11071, Laufzeit 99 ms für das ganze Dokument
    1800 Wörter in der Quelle, 1800 im PDF, 0 doppelt, 0 fehlend

Gegenprobe ohne Tag (-tag=false): dieselben 4 Seiten, keine Rollen, kein
Structure Root. Der Test TestPaginationDoesNotDependOnTagging hält das fest.

Sperre per Mutation geprüft: ersetzt man in sheet.Glyphs die Regel "Zeile
gehört hierher, wenn ihre Unterkante die Seitengrenze nicht überschreitet"
durch "nur die Grundlinie zählt", werden an jeder Seitengrenze Wörter
doppelt geschrieben (gemessen: 1809 statt 1800 Wörter im PDF), und
TestSheetKeepsOnlyItsPage wird rot.

Was mehrseitig NICHT gilt: ein Absatz über zwei Seiten wird zu zwei
P-Elementen, weil pdfcanvas seine Elementtabelle je Seite führt. pdfkit
selbst könnte einen P über zwei Seiten tragen (MCR mit eigenem /Pg), der Weg
dorthin führt aber an pdfcanvas vorbei. Ein farbiger html/body-Hintergrund
wird nicht auf jeder Seite wiederholt.

## PDF/UA-Metadaten im Katalog (cmd/html2pdf), 2026-11-19

    go run ./cmd/html2pdf -file testdata/probe.html -out /tmp/p.pdf
    pdfinfo /tmp/p.pdf
    qpdf --qdf --object-streams=disable /tmp/p.pdf /tmp/o.pdf
    grep -a "/Lang\|/Title\|/ViewerPreferences\|/DisplayDocTitle\|/RoleMap" /tmp/o.pdf

Gemessen:

    /Lang (de)
    /Title (Getaggte PDF Probe)
    /ViewerPreferences << /DisplayDocTitle true >>
    /RoleMap: nicht vorhanden
    pdfinfo: Title: Getaggte PDF Probe, Tagged: yes, Metadata Stream: no

/lang kommt aus dem lang-Attribut des html-Elements, der Titel aus /title;
fehlt der Titel, steht der Dateiname da, fehlt lang, wird kein /Lang
geschrieben (erfunden wäre es schlimmer als keins). Beides gilt auch ohne
Tag, Metadaten hängen nicht am Strukturbaum.

/RoleMap braucht es nicht: die Rollen sind bereits die standardisierten
Namen (H1, P, L, LI, Table, TR, TH, TD, Link, Figure), eine RoleMap würde
jede Rolle auf sich selbst abbilden. Die frühere Notiz "PDF/UA verlangt
RoleMap" war ungenau: verlangt wird sie nur für nicht standardisierte Rollen.

Was weiter fehlt, um PDF/UA zu behaupten: der XMP-Metadatenstrom mit
pdfuaid:part 1 (pdfkit kann ihn mit Options.PDFUA schreiben, dann behauptet
das Dokument aber Konformität, und geprüft hat das niemand) und ein fremder
Zeuge (suntoad-05f.4).

Sperre per Mutation geprüft: eine erfundene Sprache ("de" für jedes Dokument)
macht TestMissingMetadataIsNotInvented und TestTitleIsEscaped rot.

## Link-Annotationen (cmd/html2pdf), 2026-11-19

    go run ./cmd/html2pdf -file testdata/probe.html -out /tmp/p.pdf
    qpdf --qdf --object-streams=disable /tmp/p.pdf /tmp/o.pdf
    grep -a -A12 "/Subtype /Link" /tmp/o.pdf
    grep -ac "/OBJR" /tmp/o.pdf
    pdftotext /tmp/p.pdf - | grep -c Verweis

Gemessen am Link der Probe (Gerätepixel [277 126 339 145] × 0,75):

    /Rect [207.75 733.25 254.25 747.5]      (46,5 × 14,25 pt, y gespiegelt)
    /A <</S /URI /URI (https://example.com/)>>
    /Contents (Verweis)
    /StructParent 1
    /OBJR: 1                                 (Annotation hängt am Link-Element)

Ohne Tag: dieselbe Annotation, kein /OBJR (es gibt kein Element, an dem sie
hängen könnte) und kein /StructParent.

Die Rollen bleiben unverändert (Document 1, H1 1, P 2, H2 1, L 1, Link 1,
LI 2, Lbl 2, LBody 2, Table 1, TR 3, TH 2, TD 4): die Annotation fügt keine
Rolle hinzu. pdftotext findet "Verweis" genau einmal - die Annotation
verdoppelt den Text nicht.

Sperre per Mutation geprüft: ohne die getaggte Fassung (also ohne /OBJR und
/Contents) wird TestLinkIsClickable rot.

Grenze: dass ein Link, der über einen Seitenumbruch läuft, je Seite ein
Rechteck bekommt, ist im Unit-Test belegt (TestLinkAcrossAPageBreakGetsOne-
PerPage, zwei Annotationen mit den Rändern 10 742 und 10 832); am echten
Dokument ist dieser Fall nicht gemessen. Ein Link auf ein Sprungziel im
selben Dokument (GoTo) ist nicht gebaut; engine.Links liefert nur Adressen.

## Abruf und Textkette (fetch), 2026-11-19

    go test ./fetch/ -v
    go run ./cmd/_probe https://example.com https://de.wikipedia.org/wiki/Terminalemulator   # Wegwerf-Probe, danach gelöscht

Sechs Tests gegen einen lokalen httptest-Server: Weiterleitung mit Ziel-URL,
Cookie, das zwei Anfragen überlebt, eine zweite Sitzung ohne dieses Cookie,
Formular-POST mit 303 auf GET und bleibendem Cookie, ein 404 als Dokument,
und die ganze Kette Abruf, Layout, Text auf einer Seite mit Überschrift,
Absatz und Verweis.

Am echten Netz, mit dem Client der Engine:

    example.com          577 Bytes, Abruf 366 ms, Layout 212 ms,
                         7 Zeilen, 3 Blöcke, 1 Link
    de.wikipedia.org/... 100921 Bytes, Abruf 706 ms, Layout 1879 ms,
                         123 Zeilen, 77 Blöcke, 140 Links, 3 Seiten

Sperre per Mutation geprüft: ein Client ohne Cookie-Jar in New() macht
TestCookieSurvivesTwoRequests und TestFormPostSendsValuesAndItsCookieStays
rot.

Grenzen, gemessen oder offen: der POST-Rumpf gilt als UTF-8 (der GET-Weg
dekodiert fremde Zeichensätze über die Engine, der POST-Weg nicht); ob
LayoutDocument auf diesem Weg JavaScript ausführt, ist NICHT gemessen;
Cookies leben nur im Speicher, nicht auf der Platte.

## Anzeige (cmd/st), 2026-11-19

    go build -o /tmp/st ./cmd/st
    /tmp/st -plain -cols 80 testdata/probe.html
    /tmp/st -plain -cols 80 https://de.wikipedia.org/wiki/Terminalemulator | wc -l
    tmux new-session -d -s josh -x 80 -y 24 -c /root/suntoad
    tmux send-keys -t josh '/tmp/st testdata/probe.html' Enter
    tmux capture-pane -t josh -p

Gemessen: die Probe als 23 Zeilen bei 80 Spalten, mit "# Kapitel eins" für
eine Überschrift, Leerzeilen zwischen den Blöcken und einem Link auf der
Zeile "Der zweite Absatz traegt einen Verweis.". Der Wikipedia-Artikel
Terminalemulator als 221 Zeilen bei 80 Spalten.

In tmux geprüft, mit Tasten und Bildschirm-Auszug: Tab springt auf den Link
(Statuszeile "[Verweis] https://example.com/"), Enter laedt example.com
(9 Zeilen), B geht zurueck auf Zeile 5 der Probe, F wieder vor auf
example.com, / und ein Wort springt zur Trefferzeile, n meldet "kein
weiterer Treffer", q beendet.

Drei Tests im Paket internal/browser: Text und Lesereihenfolge der Probe, die
Zeile eines Links samt Spalte, und das Umbrechen nach einem neuen Layout
(Relayout). Sperre per Mutation geprüft: Links nicht an ihre Zeile gehaengt
macht TestLinkSitsOnItsOwnLine rot.

Grenzen: die Spaltenbreite ist geschaetzt (8 Geraetepixel je Spalte, nicht
gemessen); ein Link ueber zwei Zeilen wird zweimal angeboten, ein Link ohne
Text (Bild) gar nicht.

## Formularfelder (Wegwerf-Probe), 2026-11-19

    go run ./cmd/_probe     # eine Seite mit 8 Feldern, Paint-Marks und Live-Elements gezaehlt
    tmux new-session -d -s josh -x 80 -y 24 -c /root/suntoad
    tmux send-keys -t josh '/tmp/st http://127.0.0.1:8099/suche.html' Enter

Gemessen an testdata/form.html:

    43 Paint-Marks, davon KEINER auf input, select, textarea, button oder form
    (die Felder werden als Artifact gemalt; Mark tragen nur h1, p, label)

Textschicht derselben Seite: 8 Zeilen, 8 Blöcke, kein Feldwert - nur
Ueberschrift, Labels und ein Absatz.

LiveDocument.Elements(): 20 Elemente MIT Rechteck, darunter alle acht
Felder, mit ihren Attributen (id, name, type, value, checked, action,
method). Beispiel: input q, x=40 y=121 w=170 h=26, value="Terminalemulator".

LiveDocument.Type(ctx, node, " und mehr") aendert den Wert:
value="Terminalemulator und mehr". Mit DisableJS=true panikt derselbe Aufruf
(nil JS-Session im Focus) - deshalb nimmt der Browser diesen Weg nicht, er
schreibt den Wert in seine eigene Feldliste und schickt per fetch ab.

JavaScript laeuft im Browser-Pfad trotzdem: LayoutDocument fuehrt die Kette
Kaskade, Skript-Settle, Layout aus. Belegt durch TestScriptsRunInTheLayout -
eine Seite, deren Skript einen Absatz umschreibt, zeigt den neuen Text.
Nicht gebraucht wird das Live-Fenster nur fuer das Tippen in Felder.

Ende zu Ende, gegen einen lokalen Server, in tmux: Zeile
"[Suchbegriff: alt]" unter dem Label, Enter oeffnet den Editor mit "alt"
vorbefuellt, Text ersetzt, Enter schickt ab, die Statuszeile zeigt
".../ergebnis.html?q=Terminalemulator" und die Antwortseite "Trefferliste".

Tests im Paket internal/browser: die Felder mit Werten und Zeilen,
Absenden per GET (mit hidden input), Absenden per POST (ohne nicht
angekreuzte Checkbox). Sperre per Mutation geprueft: DOM-Werte weglassen
macht den GET-Test rot ("hidden input not sent").

Grenzen: Textarea erscheint einzeilig mit Leerzeichen; Mehrfachauswahl,
Datei-Upload und Radio-Gruppen sind nicht gebaut; ein Feld ohne Label zeigt
seinen Namen; das Absenden schickt immer nur den gedrueckten Knopf.

## Abnahme an Suchmaschinen, 2026-11-19

    /tmp/st -plain -cols 80 'https://www.google.com/search?q=terminalemulator'
    /tmp/st -plain -cols 80 'https://lite.duckduckgo.com/lite/'
    tmux new-session -d -s josh -x 100 -y 30 -c /root/suntoad

Google, gemessen ohne Schirm:

    /search?q=terminalemulator          1 Zeile, 0,96 s
                                        "Wenn du Probleme beim Zugriff ... klicke hier"
    / (Startseite)                      Einwilligungsseite, 55 Zeilen
    /search?q=...&gbv=1                 dieselbe Einwilligung
    nach Enter auf [Alle ablehnen]      wieder die eine JS-Zeile

Der Knopf "Alle ablehnen" ist ein echtes Formularelement und wird gefunden
und abgeschickt (die Einwilligung verschwindet), die Treffer kommen trotzdem
nicht: Google liefert sie nur per Skript. Bing gibt 0 Zeilen in 4,77 s.
DuckDuckGo (html und lite) liefert eine lesbare Trefferliste.

Abnahme an lite.duckduckgo.com, Tasten in tmux:

    Startseite .................. 3 Zeilen, Feld q, Knopf [Search]
    j, Enter, "terminalemulator", Enter
    Trefferliste ................ 123 Zeilen, Titel "terminalemulator at DuckDuckGo"
    4x Tab ...................... springt auf [Terminalemulation - ...] de.wikipedia
    Enter ....................... Artikel, 200 Zeilen
    B ........................... sofort zurueck, Cursor wieder auf Zeile 31
    F ........................... wieder im Artikel
    / Terminalemulation, n ...... Treffer auf Zeile 33, dann 36

Zwei Fehler fielen dabei auf und sind behoben:

- Jede gewoehnliche Zeile trug Feld 0, weil Line.Field den Nullwert 0 hatte;
  die Statuszeile nannte ein Feld, waehrend der Cursor auf einem Link stand.
  Test TestOnlyFieldLinesCarryAField, Mutation rot (16 Zeilen statt 8).
- Zurueck lud die Adresse neu statt die Seite zu behalten: bei einer
  POST-Suche kam "context deadline exceeded". Der Verlauf haelt jetzt die
  Seiten selbst, hoechstens 50.

Grenzen: Wikipedia beginnt mit seinem Kopf (Spendenaufruf, Anmelden), ein
Sprung zum Inhalt fehlt; Google bleibt ohne Skript-Treffer unbenutzbar.

## Lese-Tasten, 2026-11-19

    tmux new-session -d -s josh -x 90 -y 24 -c /root/suntoad
    tmux send-keys -t josh '/tmp/st testdata/probe.html' Enter
    tmux send-keys -t josh h        # usw., Statuszeile mit capture-pane lesen

probe.html (23 Zeilen, h1 auf 1, h2 auf 7, Liste ab 9, Link in Zeile 5):

    h ................. Zeile 7  (## Unterkapitel)
    h ................. "keine weitere Überschrift"
    H ................. Zeile 1
    2 ................. Zeile 7
    1 ................. "keine weitere Überschrift der Stufe 1"
    Shift+1 als '!' ... Zeile 1  (vorherige Stufe 1)
    l ................. Zeile 9  ("Erster Punkt", Listenanfang)
    L ................. "keine frühere Liste"
    e ................. "kein weiteres Feld"
    G, g, g ........... Zeile 23, dann "g: noch einmal g ...", dann Zeile 1

form.html (23 Zeilen, Felder ab 4):

    Start ............. Zeile 1
    e ................. Zeile 4  ([Suchbegriff: Terminalemulator])
    e ................. Zeile 8  ([Benutzer: martin]) - der Knopf zählt nicht
    E ................. Zeile 4
    ? Suche ........... Zeile 1, N ... "kein frueherer Treffer"

Die Zuordnung von Shift+1..6 ist zeichenweise gemessen: '!' bringt die
vorherige Stufe 1, also liefert tcell das Zeichen und wir bilden es ab.

Sperren per Mutation geprueft: `lastRole != "li"` zu `== "li"` macht den
Listenanfang falsch (Test meldet "Zweiter Punkt" als Anfang), und in nav ohne
die Bedingung `e.Line <= from` springt Seek auf die eigene Zeile (Test rot).

## JS-gerenderte Seite ohne React (Vue), 2026-11-19

    curl -s https://todomvc.com/examples/vue/dist/ | head      # 766 Bytes, leerer <section class="todoapp">
    /tmp/st -plain -cols 80 'https://todomvc.com/examples/vue/dist/'
    tmux send-keys -t josh 'e' Enter 'Brot kaufen' Enter       # Feld suchen, tippen

TodoMVC mit Vue (kein React, kein Server-Rendering):

    roh ........................ 766 Bytes, <section class="todoapp"></section> leer
    im Browser ................. 21 Zeilen bei 90 Spalten, u.a. "### Vue.js",
                                 "##### Example", "Source", "# todos"
    Feld ....................... e springt auf "[What needs to be done?: (leer)]",
                                 Beschriftung aus dem placeholder (das Feld hat
                                 weder label noch name noch id)
    Enter, tippen, Enter ....... Editor oeffnet und nimmt Text an, dann:
                                 field "What needs to be done?" belongs to no form
                                 - Vue haengt an keyup.enter, es gibt kein <form>;
                                 das Absenden per fetch kann das nicht ausloesen

vuejs.org (VitePress, Vue): 147 Zeilen, Inhalt da ("# TheProgressive",
"# JavaScriptFramework"), aber die Wortabstaende fehlen: "andversatileframework...
- der Text steht dort in einzelnen Spans ohne Luecke, und die Textschicht setzt
ein Leerzeichen nur, wenn zwischen zwei Laeufen Platz ist.

Zwei Fehler dabei gefunden und behoben:

- Zwei Durchlaeufe auf einem DOM: Skripte, die eine App einhaengen, haengen sie
zweimal ein (gemessen: zwei h3, zwei header, zwei footer im Elementindex).
  Jetzt laeuft der Live-Durchlauf zuerst, der Layout-Durchlauf mit
  DisableJS=true auf demselben Baum. Test TestScriptRunsOnce, Mutation rot
  ("the script ran 2 times").
- Felder ohne label, name und id verschwanden ganz. Jetzt: label, aria-label,
  placeholder, dann die Art des Feldes ("Textfeld", "Passwort", ...).
  Test TestUnnamedFieldStillHasAName.

## Wortabstaende bei einem span pro Wort, 2026-11-19

    /tmp/st -plain -cols 80 'https://vuejs.org/' | sed -n '5,13p'
    /tmp/st -plain -cols 80 'https://de.wikipedia.org/wiki/Terminalemulation' > /tmp/wiki.after

Vorher:  "# TheProgressive", "andversatileframeworkforbuildingwebuserinterfaces."
Nachher: "# The Progressive", "and versatile framework for building web user interfaces."

Gemessen an den Laeufen: zwischen "and" und "versatile" liegen 0,20 px, ein
Leerlauf wird gar nicht gemalt - die alte Regel (Abstand groesser als 0,1 mal
Schriftgroesse) konnte das nie erkennen. Der Leerlauf steckt in den Metriken,
nicht in einem eigenen Lauf. Das Tagline der Seite setzt letter-spacing -1,5px,
daher auch "The"/"Progressive" mit -0,5 px Abstand.

Neue Regel in textlayer: beruehren sich zwei Laeufe, sind sie zwei Woerter,
wenn der Knoten des vorigen Laufs in seinem eigenen Text Leerzeichen hat. Ein
span pro Wort in einem h1 mit Leerzeichen im Text bekommt damit sein
Leerzeichen; <span>Hallo</span><span>Welt</span> ohne Leerzeichen bleibt ein
Wort. Dazu Satzzeichen-Wachen: nach einer Klammer auf und vor einem Punkt kein
Leerzeichen, und ein Ueberlappen von mehr als einer halben Schriftgroesse
zaehlt nicht als Wortgrenze.

Gegenprobe Wikipedia: 222 Zeilen vorher und nachher, diff leer bis auf
Fussnoten ("[ 1] [ 2]" wird "[1][2]", weil der sup-Knoten keinen Leerraum im
Text hat - richtig so).

Ehrlich zur Sperre: ein Integrationstest konnte den Fall nicht nachstellen
(word-spacing/letter-spacing erzeugte in der Engine weiter einen echten
Abstand, der Test bestand auch mit abgeschalteter Regel). Geprueft ist die
Entscheidung durch TestWordGapGuardsPunctuation und
TestWordGapNeedsSpaceInThePreviousElement; der Beleg fuer die Wirkung ist die
Messung oben. Die Verdrahtung in Glyphs traegt keinen eigenen Test.

## Felder ohne Formular, 2026-11-19

    /tmp/st https://todomvc.com/examples/vue/dist/
    tmux send-keys -t josh 'e' Enter 'Brot kaufen' Enter

TodoMVC/Vue: das Feld haengt an keyup.enter, es gibt kein <form>. Vorher kam
"field ... belongs to no form". Jetzt stellt PressField die Seite aus ihrem
HTML neu her, laesst EINEN Skript-Durchlauf die App einhaengen, setzt den Wert
ueber die Seitzensitzung, gibt input, change, keydown und keyup mit "Enter",
und nimmt den Text danach mit abgeschalteten Skripten aus demselben Baum auf.

Ergebnis in tmux: 21 Zeilen vorher, 35 Zeilen nachher, mit "Brot kaufen",
"1" und "item left" - der Handler der Seite ist gelaufen. Kosten: ein
Skript-Durchlauf je Tastendruck.

Test: TestFieldWithoutFormIsDrivenByItsScript (Seite mit eigenem keyup-Handler
schreibt einen Absatz). Mutation geprueft: ohne das keyup-Ereignis meldet der
Test "the page's own handler did not run".

Grenzen: das Feld wird ueber id, name, placeholder, Klasse oder Tag gesucht -
ein Feld ohne eines davon trifft das erste seiner Art; Seiten, deren Handler
auf andere Tasten oder auf Maus hoeren, bleiben unbedient.

## Ereignisse in der Engine (goja), 2026-11-19

Frage: kann die Engine sinnvoll auf Ereignisse reagieren? Gemessen mit
TestEngineFiresEventHandlers, eine Seite mit drei Knöpfen, jeder über
LiveDocument.Click gedrückt:

    inline onclick="..." im HTML ....... feuert NICHT
    el.onclick = function () { ... } ... feuert
    addEventListener am Container ...... feuert, mit Bubbling (e.target richtig)

Code dazu: js/events.go (Listener, once, Bubbling, stopPropagation,
stopImmediatePropagation, target/currentTarget) und js/dom.go, das onload,
onerror, onclick und onsubmit als Eigenschaften verdrahtet. Inline-Attribute
werden nirgends ausgewertet - es gibt keinen Parser dafür, nur die
Eigenschaften.

Die Engine bringt eine eigene Eingabe-API mit: LiveDocument.Focus, Blur, Type
(Zeichen für Zeichen keydown, input, keyup, respektiert preventDefault),
Backspace, KeyDown für benannte Tasten und Click (mousedown, mouseup, click,
Fokus vorher, meldet preventDefault). Unser PressField schickt stattdessen ein
selbstgeschriebenes Eval-Skript.

Verbreitung der Inline-Attribute, gemessen über curl und grep auf
"[ \"]on[a-z]+=":

    heise.de ............... 0  (918 KB)
    tagesschau.de .......... 0  (1,7 MB)
    de.wikipedia.org ....... 0
    spiegel.de ............. 2  (2,1 MB)
    bahn.de ................ 0

Also: der fehlende Inline-Zweig ist auf großen Seiten kaum ein Verlust, die
Eigenschaften und die Delegation tragen.

Grenze aus dem Code: Listener am window erreicht der Dispatcher nicht, weil
window nicht in der Parent-Kette der Knoten liegt (dokumentiert in js/events.go);
Delegation am document funktioniert.

## Eingabe ueber die Engine-API, 2026-11-19

PressField auf Focus/Type/KeyDown umgestellt (pressfield.go). Gemessen mit
TestInputCostAndCheckbox (Seite mit Textfeld, Kasten, Knopf):

    Focus ......................... 22 ms
    Type, 10 Zeichen .............. 38 ms gesamt, 4 ms je Zeichen
    Backspace ..................... 2,3 ms   (Type haengt an, loescht nicht)
    Klick auf Knopf ............... Handler laeuft ("Knopfklick angekommen")
    Klick auf Kasten .............. Handler laeuft, aber checked bleibt false,
                                    checked-Attribut bleibt leer: der Klick
                                    schaltet NICHT um (keine Default-Aktion)

TodoMVC mit Vue nach dem Umbau erneut in tmux: 21 Zeilen vorher, 35 nachher,
"Milch holen" drin - der Weg ueber die Engine-API traegt dieselbe Seite.

Falle fuer den Renderer-Entwurf: ein zweites OpenDocument auf einem schon
geparsten Baum fuehrt die Skripte der Seite NICHT erneut aus, also gibt es dann
keine Listener. Deshalb baut PressField den Baum jedes Mal frisch aus dem HTML.

## Speicher der Seiten: localStorage, document.cookie, HTTP-Cookies, 2026-11-19

Frage Martins beim Profil-Ticket. In der Engine nachgesehen (nicht geraten):

    localStorage/sessionStorage ... js/window.go: newStorage("local"/"session"),
                                   getItem, setItem, removeItem, clear, key,
                                   length sind da; die Ablage ist eine Map im
                                   JS-Binder und stirbt mit dem Render. Kein
                                   exportierter Zugang von aussen, weder lesen
                                   noch vorbelegen.
    document.cookie ............. js/dom.go: ein String im Binder, per
                                   mergeCookie fortgeschrieben; NICHT mit dem
                                   HTTP-Jar verbunden, startet leer.
    HTTP-Cookies ................ fetch.Session haelt genau einen Jar im
                                   net/http-Client; er traegt ueber Anfragen
                                   hinweg (TestCookieSurvivesTwoRequests).

Folge fuer das Profil: Cookies und Verlauf lassen sich speichern, localStorage
nicht - jedenfalls nicht ohne Aenderung an der Engine. Ein Klick auf eine
Kastenzeile schaltet jetzt um und feuert click und change (suntoad-ihr.7).

## Profil: was auf der Platte landet, 2026-11-19

    XDG_STATE_HOME=/tmp/jprof /tmp/st -profile test 'https://lite.duckduckgo.com/lite/?q=terminalemulator'

Nach zwei Aufrufen (Wikipedia, DuckDuckGo lite):

    /tmp/jprof/suntoad/test/cookies.json ... 10 Cookies
    /tmp/jprof/suntoad/test/history.json ... 3 Eintraege mit Zeit, URL, Titel
    /tmp/jprof/suntoad/test/storage.json ... localStorage je Origin

Messungen, auf denen das ruht (fetch/storage_prelude_test.go):

- localStorage lebt nur INNERHALB eines Dokuments: ein zweites Dokument auf
  demselben Engine sieht nichts (getItem -> null), auch nicht bei gleichem
  Origin. Ein Vorab-Dokument zum Fuellen taugt also nicht.
- Ein Skript am Anfang des HTML wirkt: die Seitenskripte lesen danach
  "korb=3 artikel" aus localStorage und "sitzung=abc123" aus document.cookie.
- Der Rueckweg geht per Eval: JSON-Dump aller Schluessel, gemessen
  {"warenkorb":"3 artikel","sprache":"de"}.
- document.cookie ist ebenfalls an das Dokument gebunden (im naechsten
  Dokument leer) und haengt nicht am HTTP-Jar; HTTP-Cookies tragen dagegen
  ueber Anfragen und jetzt auch ueber Prozessgrenzen (profile/jar.go).

Ende-zu-Ende: TestProfileCarriesLocalStorageBetweenLoads - erster Aufruf
schreibt "3 artikel", zweiter Aufruf liest es, und ein dritter nach erneutem
Oeffnen des Profils ebenfalls.

## Verlauf im Browser, 2026-11-19

In einer tmux-Sitzung mit Profil (drei Eintraege, dann eine Wikipedia-Seite):

    v ............ Liste, neueste zuerst; Zeile "19.11. 18:46  Titel  URL"
    /duck ........ springt auf die passende Zeile (2/4) - Suche wirkt auf der
                   Liste wie auf jeder Seite, weil die Liste eine Seite ist
    d ............ "d noch einmal drücken löscht diese Zeile"
    d ............ "gelöscht: https://lite.duckduckgo.com/lite/?q=..." ,
                   Liste baut sich neu, Cursor bleibt auf der Zeile,
                   history.json faellt von 4 auf 3 Eintraege
    B ............ zurueck zur vorigen Seite

Die Bildschirmabfrage ueber tmux hinkt gelegentlich einen Frame nach: das erste
v sah wie "nichts passiert" aus, der zweite Abgriff zeigte die fertige Liste.

## Wo das Profil liegt, 2026-11-19

Gerechnet auf diesem Rechner (cmd/_dirprobe, danach entfernt):

    profile.Dir("default") -> /root/.local/state/suntoad/default
    profile.Dir("arbeit")  -> /root/.local/state/suntoad/arbeit

Die Ortswahl selbst ist als Funktion pruefbar, ohne die anderen Systeme zu
starten (profile/paths_test.go, TestStateHomeForSystem): Linux XDG_STATE_HOME
bzw. ~/.local/state, macOS ~/Library/Application Support, Windows
%LOCALAPPDATA% bzw. %USERPROFILE%\AppData\Local; SUNTOAD_STATE_HOME schlaegt
alles. Mutation geprueft: "Application Support" durch "Preferences" ersetzt,
Test rot.

## Befehlszeile mit Doppelpunkt, 2026-11-19

In tmux, Profil /tmp/jprof4, Start auf der Wikipedia-Seite:

    :o lite.duckduckgo.com/lite/?q=vt100 ... laedt (129 Zeilen), Adresse ohne
                                             Schema wird zu https ergaenzt
    :prev 1 ................................ Wikipedia (wie B)
    :next 1 ................................ wieder DuckDuckGo (wie F)
    :saveHtml /tmp/seite .................... "HTML gespeichert: /tmp/seite.html",
                                             27072 Bytes
    :savePdf /tmp/seite ..................... "PDF gespeichert: /tmp/seite.pdf
                                             (3572 Glyphen, 3 Links, 26ms)",
                                             89806 Bytes, /StructTreeRoot vorhanden
    :help ................................... Liste als eigene Seite
    :rh ..................................... "Verlauf gelöscht: 2 Einträge",
                                             history.json danach 0 Eintraege

Ein Fehlgriff dabei: :prev/:next ueber die Profil-Liste zu rechnen geht nicht -
jeder Sprung schreibt einen neuen Besuch, danach findet :next die eigene Seite
nicht wieder ("so weit reicht der Verlauf nicht"). Sie laufen jetzt ueber den
Stapel von B und F.

Der PDF-Bau ist dafuer von cmd/html2pdf nach internal/pdfdoc umgezogen (Build,
Stats und die vier Dateien links/meta/sheet und ihre Tests); cmd/html2pdf ist
nur noch die Befehlszeile drumherum, und vannevar kann das Paket mitnehmen.

## Markdown als Seite, 2026-11-19

In tmux, /tmp/mdprobe2 mit eins.md (Verweis auf zwei.md) und zwei.md:

    st README.md ................ 119 Zeilen, Titel "suntoad", Absaetze umbrochen
    h ............................... springt zur naechsten Ueberschrift (Zeile 10)
    :o docs/messungen.md ............ 544 Zeilen, Titel "Messungen"
    Tab ............................. "[Verweis auf Kapitel zwei] file:///tmp/mdprobe2/zwei.md"
    Enter ........................... laedt zwei.md, Titel "Kapitel zwei"
    :savePdf /tmp/mdprobe2/zwei ..... 34 Glyphen, 6 ms, /StructTreeRoot vorhanden

Zwei Messungen, die den Weg bestimmt haben:

- Die Engine behaelt nur http(s) in der Linktabelle (engine/linkmap.go:186,
  FIDELITY.md: "The link hit-map rejects javascript:, mailto:, tel: and
  data:"). Gemessen: in einer HTML-Probe mit fuenf Zielen ueberlebte nur
  https://example.com/y; file:///tmp/x.md, /tmp/x.md und ./zwei.md fielen weg.
  Deshalb sammelt mdhtml.Links die Ziele aus dem Markdown-Baum, und
  Page.attachMarkdownLinks haengt sie nach dem Layout an die Zeilen (Text
  suchen, Spalte in Runen, doppelte Ziele ueberspringen).
- goldmarks eigene Sprungmarken werfen alles ausser ASCII weg: aus
  "Erste Ueberschrift" wurde id="erste-berschrift". Eigene parser.IDs
  (mdhtml.ids) behalten Buchstaben jeder Schrift; der Test prueft
  `<h1 id="erste-überschrift">`. Die IDs muessen durch den Parse-Kontext
  (parser.NewContext(parser.WithIDs(...))), nicht durch WithParserOptions -
  WithIDs ist eine ContextOption, der Bau bricht sonst mit "does not implement
  parser.Option".

Mutation geprueft: Page.attachMarkdownLinks aus Relayout entfernt, dann meldet
TestMarkdownLinkToMarkdownOpens "no link on the start page".

## Listenzeichen in der Anzeige, 2026-11-19

Vorher: eine Liste war von einem Absatz nicht zu unterscheiden (gemessen an
testdata/probe.html: "Erster Punkt", "Zweiter Punkt", keine Zeichen).
Nachher, in internal/browser/build.go (listMarker), gemessen:

    <ul> ................ • Äpfel / • Birnen mit Verweis
    <ol start="5"> ...... 5. fünf / 6. sechs (die Zahl malt die Engine selbst,
                           sie wird nur nicht doppelt gesetzt)
    <ul> in <ul> ........ "  • tiefer" (zwei Leerzeichen je Ebene)
    <ol> in <ol> ........ "  1. eins-a"
    Absatz danach ....... kein Zeichen

Ein Link IN einem Listeneintrag behaelt seine Spalte, weil die Spalte am
fertigen Text gemessen wird ("• Birnen mit Verweis" -> Verweis ab Spalte 9);
TestListsCarryMarkers prueft genau das, Mutation (Markierung aus) macht ihn rot.

Echte Seite: Wikipedia, 80 Spalten, grep auf "•" fand 8 Zeilen, alle aus den
Navigationsmenues - die Artikel selbst enthalten dort keine Aufzaehlung. Eine
Eigenheit bleibt: ein Menue mit EINEM Eintrag bekommt auch einen Punkt, weil
die Engine kein ul-Element kennt, sondern nur li-Bloecke.

## docx-Ausgabe: HTML nach Word, 2026-11-19

Ein .docx wird im Paket internal/docx von Hand geschrieben (ZIP mit sechs
Teilen), Vorbild war akmesh/internal/docxgen. Der Hauptweg ist HTML:
`docx.FromHTML(w, quelltext, basisURL)`. Eine Markdown-Seite geht denselben Weg,
weil sie beim Laden schon HTML ist.

    Wikipedia (Terminalemulation) .. 11927 Bytes, in LibreOffice geoeffnet,
                                     danach 158 klickbare Links im HTML-Export
    README.md (Markdown) .......... aus dem Browser :saveDocx, in LibreOffice
                                     gelesen, Text und Listen stimmen
    Test-HTML ..................... Titel, Absatz, fett/kursiv/code, zwei
                                     Listen, Tabelle, Codeblock, Zitat, Bild

Zwei Fehler, die nur das echte Werkzeug zeigte:

- Ohne `xmlns:r` am w:document ist jedes `r:id` im w:hyperlink ein unbekanntes
  Attribut, und LibreOffice sagt nur "source file could not be loaded". Die
  XML-Pruefung im Test war gruen, weil die Datei wohlgeformt blieb. Seitdem
  prueft TestDocumentDeclaresRelationshipNamespace die Deklaration.
- Beim Falten der Leerzeichen fiel das Leerzeichen vor einem <code> weg und das
  dahinter gleich mit: aus "cmd <code>x</code> schreibt" wurde "cmdxschreibt".
  Ursache war fold(), das ein fuehrendes Leerzeichen verwirft. Jetzt werden
  Anfang und Ende vor dem Falten gelesen, und ein geschuldetes Leerzeichen wird
  vor dem Wechsel der Laufart geschrieben, damit es nicht im Code landet.
  TestSpacesAroundInlineCode haelt das fest.

Weitere Befunde:

- Zwei geordnete Listen brauchen zwei Nummern-Instanzen (`NumberedList`), sonst
  zaehlt Word die zweite Liste weiter: 3, 4 statt 1, 2.
- Ein Link auf "#abschnitt" wird reiner Text; ein Lesezeichen im Word-Dokument
  gibt es noch nicht.
- Schriften und Absaetze kommen aus der Seite, nicht aus dem Bildschirm: das
  Dokument zeigt den Quelltext, nicht den Stand nach Skripten.
- Rueckspiegelung nach akmesh (Commit 0b3f72a): dessen md2docx hat dieselbe
  Link-Behandlung bekommen, samt r:-Namensraum. Belegt: /tmp/link.md ueber
  akmesh md2docx, in LibreOffice geoeffnet, der Verweis ist im Export ein
  <a href="https://example.com/ziel">.

## Bilder in der Textansicht, 2026-11-19

An einer Bildstelle stand bisher nichts. Jetzt steht dort "[Bild: <alt>]",
gemessen:

    Seite mit PNG (40x20) und alt="Ein rotes Rechteck"
      # Mit Bild
      Vor dem Bild.
      [Bild: Ein rotes Rechteck]
      Nach dem Bild.
    Wikipedia (Terminalemulation), 78 Spalten: 1 Zeile "[Bild: Wikipedia]"
      (die uebrigen Bilder der Seite tragen keinen alt-Text und werden
      absichtlich nicht angekuendigt)

Wie es gebaut ist: layout.BuildIndex liefert Element und Rect, also steht die
Bildstelle gemessen da; die Zeile wird vor die erste Zeile gesetzt, deren
Grundlinie auf oder unter dem Bild liegt - die Reihenfolge kommt aus der Lage,
nicht aus der DOM-Folge.

Zweiter Fehler dabei gefunden und behoben: eine lokale Seite setzte kein
FileRoot, deshalb loeste "bild.png" neben der Datei nicht auf, das Bild lud nie
und hatte keine Box. fetch.Session.SetFileRoot gibt der Engine das Verzeichnis;
TestLocalPageLoadsItsOwnImage faengt den Rueckfall (Mutation: FileRoot nicht
setzen, Test rot).

Wichtig fuer die Testdateien: png.Encode schreibt in Stuecken, und base64 je
Stueck ergibt kein gueltiges base64 - erst in einen Puffer, dann einmal
kodieren. Sonst laedt das Bild im Test nie und der Test misst nichts.

## Bilder im docx, 2026-11-19

Ein Bild der Seite wird jetzt in das Word-Dokument eingebettet: eigener Teil
(word/media/bildN.png), Beziehung, Content-Type-Default und w:drawing mit Groesse
in EMU (9525 je CSS-Pixel), Breite auf die Textflaeche begrenzt, Seitenverhaeltnis
bleibt.

    Wikipedia (Terminalemulation) .. 2 Bilder im Paket, LibreOffice zeigt im
                                     HTML-Export 2 <img>
    Testseite mit data:-PNG ........ 1 Bild, Groesse 571500x285750 EMU (60x30 px)
    Bild nicht erreichbar .......... kein media-Teil, stattdessen "[<alt>]" im Text
    SVG ............................ nicht eingebettet (Word kennt es nicht im
                                     Drawing ohne Fallback), Text bleibt

Zwei Fehler, die das echte Werkzeug zeigte:

- Ein w:drawing in einem bereits offenen w:p ist ein verschachtelter Absatz; die
  Bilder verschwanden im LibreOffice-Export vollstaendig. Jetzt schreibt Drawing
  nur einen Run, den Absatz schreibt der Aufrufer. Test prueft auf "<w:p><w:p>".
- Ohne User-Agent antwortet Wikimedia mit 403, deshalb kam kein einziges Bild an.
  loadImage schickt den Agent der Sitzung mit.

## EPUB-Ausgabe, 2026-11-19

`:saveEpub` schreibt ein EPUB 3 aus derselben Quelle wie docx: Engine-Parser,
XHTML, Bilder als Dateien. Gemessen an Wikipedia (Terminalemulation):

    /tmp/wiki4.epub ... 71227 Bytes, 11 Dateien, 5 Bilder, 7 Eintraege im
                        Inhaltsverzeichnis, alle XML-Teile wohlgeformt
    mimetype .......... erster Eintrag, unkomprimiert, "application/epub+zip"
    Manifest .......... deckt jede Datei des Buchs ab, und jede genannte Datei
                        existiert (Test prueft beide Richtungen)
    Testseite ......... Ueberschriften, fett, Tabelle, Codeblock, img-Verweis

Zwei Fehler auf dem Weg, beide vom Pruefskript gefunden, nicht vom Auge:

- Der Walker stieg an der Dokumentwurzel aus (nur Text und Element behandelt),
  das Buch war leer bis auf Kopf und Rumpf. Jetzt werden Kinder anderer
  Knotenarten durchlaufen; vorher: 0 Bilder, nachher 5.
- Ueberschriften bekamen ihr id zweimal (einmal aus den Attributen, einmal vom
  Inhaltsverzeichnis), und Expat verweigert doppelte Attribute: "duplicate
  attribute". Jetzt schreibt die Ueberschrift ihr id nur an einer Stelle.

Pruefung ohne epubcheck (nicht installiert): mimetype an erster Stelle und
unkomprimiert, container.xml zeigt auf das OPF, jedes XML-Teil parst, Manifest
und Dateien deckungsgleich, nav mit properties="nav".

## Schriften in docx und epub, 2026-11-19

Eingebettet werden die Schriften, die auch das PDF nimmt: Lora (regular, fett,
kursiv) und Go Mono. Quelle sind die Pakete go-opentype/fonts/lora und /gomono,
also dieselben Programme, mit denen die Engine rechnet - PDF, docx und epub
zeigen damit dasselbe Bild.

Gemessen:

    Wikipedia (Terminalemulation)
      docx ... 317 KB, 4 Schriftteile, LibreOffice macht daraus ein PDF mit
               Lora-Regular, Lora-Italic, GoMono (dazu DejaVu fuer Glyphen,
               die Lora nicht hat)
      epub ... 359 KB, 4 Schriftdateien, 4 @font-face-Regeln, 5 Bilder
    kleine Testseite ... docx 300 KB, epub 298 KB

Wie es gebaut ist:

- epub: Schriftdateien unter OEBPS/fonts/, @font-face-Regeln in style.css,
  Manifest-Eintraege mit media-type font/ttf. Ohne die @font-face-Regel waeren
  die Dateien im Buch, aber unbenutzt.
- docx: word/fontTable.xml mit w:embedRegular/w:embedBold/w:embedItalic und
  w:fontKey, die Programme als word/fonts/fontN.odttf, Beziehungen in
  word/_rels/fontTable.xml.rels (dort loest das r:id auf), Default-Eintrag
  "odttf" plus Override fuer fontTable in [Content_Types].xml.
- Obfuskation nach ECMA-376: die 32 Hexziffern der GUID als 16 Bytes, umgedreht,
  die ersten 32 Bytes der Schrift zweimal damit XOR. Test prueft Hin- und
  Rueckweg und dass ein fremder Schluessel nicht zuruecksetzt.

Lizenz: Lora und Go Mono sind OFL-1.1, unveraendert benutzt, Einbetten erlaubt.
TestFontsMayBeEmbedded liest dafuer fsType aus der OS/2-Tabelle jeder Schrift und
schlaegt fehl, wenn das Verbot-Bit gesetzt waere.

## Schriften der Seite (Google Fonts), 2026-11-19

Die Familie, die die Seite verlangt, wird jetzt geholt und eingebettet; sonst
bleibt es bei Lora. Kein neues Paket, rund 150 Zeilen in internal/webfonts/google.go.

Gemessen (Seite mit font-family "Open Sans"):

    Erkennung ...... Detect liest "Open Sans" aus dem style-Block
    Abruf .......... 3 Schnitte (Regular, Bold, Italic), 371 KB, 480 ms
    docx ........... LibreOffice baut daraus ein PDF mit OpenSans-Regular,
                     OpenSans-Bold und GoMono - die Schrift kam also aus dem
                     Dokument, nicht von der Maschine
    epub ........... open-sans-regular/bold/italic.ttf, 3 @font-face-Regeln,
                     4 font/ttf im Manifest
    Meldung ........ "docx gespeichert: ..., gesetzt in Open Sans"
    Fremdschrift ... "Söhne Nichtda" gibt es nicht: "Schrift Söhne Nichtda nicht
                     geholt - Lora genommen", Dokument bleibt lesbar

Wie es gebaut ist: fonts.googleapis.com/css2 mit dem alten User-Agent
"Mozilla/5.0" liefert TTF statt woff2 (mit modernem UA kommt nur woff2, das Word
nicht nimmt). Die Antwort wird als @font-face gelesen, die TTF-Adressen geholt,
und jede Datei geprueft: Schriftkopf (TrueType/sfnt, keine Sammlung), dann fsType
aus der OS/2-Tabelle - Bit 1 verbietet Einbetten, dann faellt die Schrift weg.
Ein 404-Oder-HTML-Body wird nicht als Schrift genommen.

Zwei Fehler auf dem Weg: der Statuscode wurde zuerst nicht geprueft (Fehlerseite
als Stylesheet), und der Filter verlangte einen unicode-range - die TTF-Antwort
hat keinen, also fiel der einzige Schnitt weg und die Seite bekam still Lora.
Erst die Meldung im Browser machte das sichtbar; jetzt sagt sie bei jedem Erfolg
die Familie und bei jedem Fehlschlag den Grund.

Noch nicht gebaut: ein Cache fuer die geholten Schriften (jeder Speichervorgang
laedt neu, 480 ms) und das Ersetzen mehrerer Familien (heute zaehlt die erste
Angabe der Seite).

## Lizenz der eingebetteten Schriften, 2026-11-19

Zwei Stufen, beide geprueft:

1. Darf ich einbetten? fsType aus der OS/2-Tabelle, Bit 1 verbietet es. Gilt fuer
   mitgelieferte und fuer geholte Schriften (valid() in internal/webfonts).
2. Steht die Lizenz dabei? Sie wird aus der Namenstabelle der Schrift gelesen
   (ID 0 Copyright, 13 Lizenztext, 14 Lizenz-URL) und mit dem Dokument geliefert:
   docx als word/fonts/LICENSES.txt, epub als letzte Seite "Schriften und Lizenzen".

Gemessen an einer Seite mit "Open Sans":

    Open Sans - Copyright 2020 The Open Sans Project Authors - Lizenz: SIL Open
                Font License 1.1 <http://scripts.sil.org/OFL>
    Go Mono  - Copyright (c) 2016 Bigelow & Holmes - Lizenz: BSD 3-Clause
                (der volle Lizenztext steht darunter, weil die Schrift ihn traegt)

Nicht jede Schrift fuellt jedes Feld: Open Sans hat Copyright und URL, aber keinen
Lizenztext; Lora und Go Mono haben alle drei. Fehlt alles, steht "Lizenz:
unbekannt" - erfunden wird nichts.

## Kopf- und Fusszeile im PDF, 2026-11-19

Jede Seite traegt jetzt den Dokumenttitel oben und "Seite N von M" unten
rechts, beides echter Text (Glyph-Runs wie der Fliesstext, also auffindbar und
kopierbar, 9 px grau). Der Koerper bekommt den Platz dafuer abgezogen: oben
34 px, unten 26 px, damit keine Zeile unter der Kopfzeile durchlaeuft.

    Optionen ....... pdfdoc.Options{Tagged, Chrome{Header, Footer}}
    html2pdf ....... -bare schaltet beides ab; ohne Flag ist es an
    :savePdf ....... immer an
    gemessen ....... Markdown-Seite: 3 Seiten, jede mit "Seite N von 3",
                     Titel "Pagination-Probe" oben; pdftotext findet 3 Treffer

Zwei Fehler auf dem Weg: eine Glyph-Run ohne Color ist transparent und malt
nichts (die erste Messung zeigte keine Seite), und das Zeichnen muss nach
Canvas.Finish passieren, sonst haengt die Kopfzeile an der Struktur des
Dokuments statt daneben zu stehen.

Geprueft mit Mutation: Chrome.Enabled() fest auf false -> zwei Tests rot;
pad=0 (Koerper unter der Kopfzeile) -> "body starts at y=11.9, the title ends at
y=18.3: they overlap".

## docx, Figure und Bildzeile: drei Punkte nachgemessen, 2026-11-21

Anlass: die Tickets suntoad-ihr.19 und suntoad-ihr.16 waren am 19.11. geschrieben
worden, danach ist die docx-Ausgabe weitergelaufen. Nachgemessen statt angenommen.

Probe: eine Seite mit h1, Absatz mit Link auf https://example.org und einem 20x20
PNG mit alt="Ein rotes Rechteck" (data-URL, damit kein Netz im Spiel ist).

docx ueber den Weg, den der Browser selbst nimmt (`FromHTMLFonts`, so ruft
`:saveDocx` in cmd/st/commands.go:237):

    docx bytes: 301974
    Teile: [Content_Types].xml, _rels/.rels, word/_rels/document.xml.rels,
      word/document.xml, word/_rels/fontTable.xml.rels, word/fontTable.xml,
      word/styles.xml, word/numbering.xml, word/fonts/LICENSES.txt,
      word/fonts/font1..font4.odttf, word/media/bild1.png
    w:hyperlink true | w:drawing true | descr= true | media 1 | fontTable true | odttf 4

Damit sind alle drei offenen Punkte des Tickets belegt: Bilder liegen als
media-Teil mit eigener Beziehung bei (w:drawing, Alt als descr), Schriften als
odttf samt LIZENZEN, und ein Link ist w:hyperlink mit Ziel, nicht Text.

PDF (cmd/html2pdf auf derselben Seite):

    wrote /tmp/bildprobe.pdf in 13.7ms: glyphs=30 vectors=0 images=1 links=0 tagged=true
    bytes: 18597, /Figure vorhanden, /Alt (Ein rotes Rechteck), 5 StructElem

Das Bild ist also schon eine Figur mit Alt-Text im Strukturbaum - kein
Nachtrag noetig. Der Punkt stand im Ticket als offen, war aber erledigt.

Textansicht (`st -plain -cols 60 /tmp/bildprobe.html`):

    # Kapitel
    Vor dem Bild.
    [Bild: Ein rotes Rechteck]
    Nach dem Bild.

Die Bildzeile steht an der richtigen Stelle zwischen den beiden Absaetzen.

Grenze der Messung: eine Seite, ein Bild, ein Link, ein Schriftfamilienfehlschlag
(nil als Font-Liste, es fielen die gebuendelten Lora/Go-Mono-Schnitte ein). Kein
Netz, kein Word, kein veraPDF - die docx-Pruefung ist ein Blick in das Paket, nicht
ein Oeffnen in Word.

## veraPDF als Zeuge: PDF/UA-1, 2026-11-21

Bezugsweg: `ghcr.io/verapdf/cli:latest` unter podman (81,7 MB, veraPDF 1.31.233).
Das offizielle `docker.io/verapdf/verapdf` und `ghcr.io/verapdf/verapdf` gibt es
nicht mehr oeffentlich - "requested access to the resource is denied" bzw. 403;
der Container der veraPDF-Apps ist der Weg. Kein Java, kein Paket auf dem Host.

    podman pull ghcr.io/verapdf/cli:latest
    scripts/verify-ua.sh                      # baut Probe und Figur, prueft beide
    scripts/verify-ua.sh datei.pdf [...]      # prueft vorhandene PDFs

Erster Lauf ueber das Probe-PDF ohne PDF/UA-Anspruch:

    FAIL /data/probe_tag.pdf ua1
      FAIL 7.1-8
      The Catalog dictionary ... shall contain the Metadata key whose value is a
      metadata stream ... Type /Metadata and Subtype /XML

Genau eine Regel, und es fehlte genau die XMP-Metadatenkette - MarkInfo,
StructTreeRoot, /Lang, /Title, DisplayDocTitle und die Rolle selbst waren schon
in Ordnung (105 Regeln bestanden, 1004 Pruefungen bestanden).

Nach dem Bau von `Options.PDFUA` (schreibt die Metadatenkette aus pdfkit, mit
dc:title und pdfuaid:part 1; ohne `Tagged` verweigert):

    scripts/verify-ua.sh
    PASS /data/probe.pdf ua1
    PASS /data/figure.pdf ua1

Grenze, gemessen an einer echten Seite (Wikipedia-Artikel mit 10 Bildern,
/tmp/wikiimg.pdf, ohne PDF/UA-Anspruch gebaut):

    FAIL /data/wikiimg.pdf ua1
      FAIL 7.4.2-1   Ueberschriftenfolge: H1 muss zuerst kommen, keine Stufe
                     uebersprungen (hasCorrectNestingLevel)
      FAIL 7.1-8     (die Metadatenkette, oben behoben)

Die Ueberschriftenfolge kommt aus dem Quelltext: beginnt die Seite bei h2 oder
springt sie, folgt der Strukturbaum ihr. Das ist eine Entscheidung im
pdfcanvas-Tagschreiber (Engine, wird nicht gepatcht) - deshalb bleibt der
PDF/UA-Anspruch eine Option (-ua), kein Standard, und die Frage steht als
Ticket suntoad-aqw.

Nebenbei beim Container-Lauf gelernt: das Image laeuft als Benutzer, der /root
(drwx-----x) nicht durchqueren kann. Ein PDF unter dem Heimatverzeichnis war im
Container unsichtbar, veraPDF meldete "File /data/x.pdf doesn't exist" - obwohl
die Datei da war. `--user 0:0` im Skript behebt das.

## User-Agent als Flag und :saveImage, 2026-11-21

Zwei kleine Faecher, beide an einem lokalen Server gemessen (kein Netz, keine
fremde Seite).

User-Agent: `fetch.Session.SetUserAgent(ua)`, `UserAgent()` und das Flag `-ua` in
cmd/st. Drei Faelle, drei Tests in fetch/useragent_test.go:

- gesetzt: der Server liest genau den gesetzten Wert ("Probe-Agent/1.0"),
- nicht gesetzt: der Standard der Engine geht hinaus und ist nicht leer,
- leerer Wert (der Nullwert von flag.String): der Standard bleibt.

Zwei Stellen behalten ihren eigenen Wert, wie im Ticket notiert: der
Wiederholungsversuch nach einer Bot-Ablehnung sendet fallbackUserAgent, und
Skripte, die navigator.userAgent lesen, sehen den gesetzten Wert - gewollt.

Bild sichern: `:saveImage DATEI` (auch `:si`) auf einer Zeile "[Bild: ...]".
Drei Teile: die Bildzeile traegt die absolute Adresse (Line.Image, aufgeloest
gegen die Basis der Seite), die Bytes kommen ueber denselben Lader wie beim
PDF-/docx-Export (loadImage, also mit Cookies und User-Agent der Sitzung), und
der Dateiname kommt aus der Adresse, wenn keiner getippt wurde.

Gemessen gegen http://127.0.0.1:8899 (eigene Seite, 20x20-PNG, 87 Bytes):

    :saveImage /tmp/gesichert.png   -> "Bild gespeichert: /tmp/gesichert.png (87 Bytes)"
    cmp mit der ausgelieferten Datei -> identisch
    :si /tmp/bilddir/               -> "/tmp/bilddir/bild.png" (Name aus der Adresse)
    :si auf einer Textzeile          -> "hier ist kein Bild - erst auf eine Zeile
                                        \"[Bild: ...]\" stellen"

Ein Fehler kam erst in der Messung heraus: ein Verzeichnis als Ziel ergab
"/tmp/bilddir/.png", weil saveName den Zusatz an den Pfad klebt. Jetzt wird ein
Verzeichnis erkannt (os.Stat oder abschliessender Schraegstrich) und der
vorgeschlagene Name darin verwendet.

Grenze: die Bildadresse entsteht beim Bau der Zeilen; aendert die Seite ihr Bild
per Skript nach dem Layout, steht in der Zeile die Adresse des geladenen Bildes.
Ein Bild ohne alt-Text bekommt keine Zeile (bewusst) und ist damit auch nicht
ueber den Cursor zu sichern.

## Ueberschriftenfolge: Weg b als Option, 2026-11-21

Entscheidung von Martin: umnummerieren ja, aber als Option; ohne sie bleibt das
PDF bei der Gliederung der Seite. Regel: PDF/UA-1, 7.4.2-1 - "If any heading tags
are used, H1 shall be the first", keine Stufe darf fehlen.

Gemessen an testdata/headings.html (beginnt bei h2, springt dann auf h4):

    html2pdf -file testdata/headings.html -out /tmp/h2probe.pdf -ua
      -> FAIL, genau eine Regel: clause 7.4.2 testNumber 1
    html2pdf -file testdata/headings.html -out /tmp/h2fixed.pdf -ua --normalize-headings
      -> PASS

Dieselbe Datei, ein Schalter Unterschied. Ebenso in scripts/verify-ua.sh: die
Probe prueft jetzt drei Dokumente (probe, figure, headings), alle PASS.

Wo die Stufe herkommt: /root/3rd/engine/pdfcanvas/tags.go:270 setzt den
Strukturtyp aus dem Tag selbst - `typ = "H" + n.Tag[1:]`. Beginnt die Seite bei
h2, steht H2 als erste Ueberschrift im Baum. Die Engine wird dafuer nicht
angefasst; die Umnummerierung geschieht an der HTML-Quelle vor dem Layout
(internal/pdfdoc/headings.go).

Das Flag heisst seit dem 21.11.2026 `--normalize-headings` (vorher `-headings`); das flag-Paket von Go nimmt beide Schreibweisen, die Dokumentation nennt die lange.

Wie umnummeriert wird: eine Kette offener Stufen. Eine Ueberschrift, die nicht
tiefer steht als die vorige, beginnt eine neue Kette und wird h1; sonst ist sie
eine Stufe tiefer als die naechste kleinere, hoechstens h6. Aus h2,h4 wird
h1,h2; aus h1,h4,h2 wird h1,h2,h2; Schluss-Tags folgen ihrem oeffnenden Tag.
Unberuehrt bleiben Attribute, Gross-/Kleinschreibung, Text und alles in script,
style, textarea, title und Kommentaren - dafuer gibt es
TestHeadingsLeaveRawTextAndCommentsAlone.

Echte Seite (Wikipedia-Artikel, /tmp/wiki_rw.html) mit -ua --normalize-headings:

    7.4.2-1 ist weg.
    Neu und unerwartet: FAIL 7.2-29 - "Value de_DE of the Lang entry is not a
    Language-Tag", am /Lang eines Sect. Die Seite selbst traegt genau ein
    lang="de_DE" (Unterstrich); die Engine reicht es in den Strukturbaum weiter,
    und RFC 3066 kennt nur den Bindestrich. Ticket suntoad-ni8.

Grenze: die Datei gliedert nach dem Quelltext; eine Seite, die ihre Ueberschriften
per Skript setzt, wird vor dem Skriptlauf umnummeriert - dann greift nichts. Und
der Anspruch bleibt eine Option: ohne -normalize-headings ist das PDF ehrlich und faellt bei
echten Seiten durch 7.4.2-1.

## Sprachangaben normalisieren (--normalize-lang), 2026-11-21

Regel PDF/UA-1, 7.2-29: jeder /Lang muss ein Language-Tag nach RFC 3066 sein,
der Pruefausdruck ist `^[a-zA-Z]{1,8}(-[a-zA-Z0-9]{1,8})*$`. Ein Unterstrich
genuegt, und das ganze Dokument faellt durch.

Gemessen an testdata/lang.html (html lang="de_DE", ein Absatz lang="de_AT"):

    html2pdf -file testdata/lang.html -out /tmp/lang_bad.pdf -ua
      -> FAIL, genau eine Regel: clause 7.2 testNumber 29, zwei Meldungen:
         "Value de_DE of the Lang entry is not a Language-Tag"
         "Value de_AT of the Lang entry is not a Language-Tag"
    html2pdf -file testdata/lang.html -out /tmp/lang_ok.pdf -ua --normalize-lang
      -> PASS

Und an der echten Seite, mit beiden Optionen zusammen (Wikipedia-Artikel,
/tmp/wiki_rw.html, 975.991 Bytes Quelltext):

    html2pdf -file /tmp/wiki_rw.html -out /tmp/wiki_lang.pdf -ua --normalize-lang --normalize-headings
      -> PASS (vorher FAIL mit 7.4.2-1, dann FAIL mit 7.2-29)

Damit besteht die erste echte Seite die Pruefung. scripts/verify-ua.sh prueft
jetzt vier Dokumente: probe, figure, headings, lang - alle PASS.

Wie normalisiert wird (internal/pdfdoc/lang.go): nur Attributwerte von lang und
xml:lang, Unterstrich zu Bindestrich, Weissraum weg; ein Wert, der auch danach
kein Tag ist, bleibt wie er war (lieber ein abgelehntes Dokument als eine
falsche Sprache). Nicht angefasst: data-lang, language, und dieselbe Zeichenfolge
im Text oder in einem Skript - dafuer sorgt die Pruefung, ob die Stelle zwischen
< und > liegt (TestLangLeavesWhatItCannotRepair, Mutation ohne die Pruefung rot).
Option wie bei den Ueberschriften: ohne --normalize-lang bleibt das PDF bei den
Werten der Seite.

## PDF aus einer Adresse (suntoad-0u7), 2026-11-21

`pdfdoc.BuildURL` holt die Seite ueber `fetch.Session` und laesst das Layout
gegen die echte Adresse laufen - die Engine holt Skripte und Bilder selbst ueber
http. `cmd/html2pdf -url <adresse> -out x.pdf`. Der Layout-Durchlauf bekommt
einen frischen Engine mit dem Client der Sitzung (gleicher Cookie-Jar, gleicher
User-Agent); die Sitzung selbst hat ihren Zustand schon im Abruf verbraucht.

Gemessen an einem lokalen Server (Seite mit externem Skript und Bild):

- von der Adresse: Text mit den drei Eintraegen aus /app.js, 1 Bild, 46 Glyphen;
- dieselbe Seite als Datei: kein Eintrag, kein Bild - die Engine holt ueber
  file:// nichts. Genau die Luecke, die dieses Ticket schliesst.

Grenzen, ehrlich gemessen:

- todomvc.com/examples/vue/dist/ von der Adresse: 20 Woerter, 1 Steuerelement,
  1 Feld - die Vue-App haengt sich ein (das Eingabefeld erscheint), die Liste
  ist aber leer, weil eine frische todomvc-Instanz keine Eintraege hat. Die
  Abnahme im Ticket ("PDF mit den Eintraegen") laesst sich so nicht erfuellen;
  belegt ist der Mechanismus am lokalen Server.
- vuejs.org: von der Adresse 139 Woerter, 11 Bilder, 99 Links, 9,7 s; als Datei
  (derselbe HTML-Text, 83.785 Bytes) 293 Woerter, 7 Bilder, 74 Links, 4,8 s.
  Ursache ist die Basis, nicht der Abruf: mit file://-Basis laufen die
  relativen /assets/*.js nicht, die Seite bleibt server-gerendert; mit
  https-Basis hydratisiert die App und ersetzt den Inhalt - 176 Anfragen statt
  134, und was die App baut, ist bei uns duenner als der Serverstand. Kein
  Fehler dieses Tickets, aber eine offene Frage an die Engine-Treue.

## Sprache ableiten und ehrlich behaupten (suntoad-auo), 2026-11-22

Die Leiter, in dieser Reihenfolge:

1. `lang`-Attribut der Seite (wie bisher).
2. `meta http-equiv="content-language"` oder `meta name="language"` (erste
   Angabe einer Liste, "de-AT, en" gibt de-AT).
3. `Content-Language` aus der Antwort des Servers. Das Dokument der Engine
   traegt den Kopf nicht, deshalb schneidet ihn ein Transport-Wrapper in
   `fetch` mit (`Session.AnswerLanguage()`); vor jedem Abruf wird er geleert,
   damit keine Seite die Sprache der vorigen erbt.
4. Die Sprache der Sitzung (`Session.SetLanguage`, CLI `--lang`), die auch als
   `Accept-Language` mitgeht - gemessen: vorher schickten wir gar keinen.
5. Eine Heuristik auf dem Text ist NICHT gebaut (eigenes Ticket).

Ohne bekannte Sprache wird PDF/UA nicht behauptet: das PDF wird geschrieben,
`Stats.PDFUA` meldet false, und auf stderr steht
"no language known (page, meta, server, --lang): not claiming PDF/UA".
Die CLI meldet "claimed PDF/UA-1" seitdem aus dem Ergebnis, nicht aus dem
Wunsch - vorher log sie bei einer sprachlosen Seite.

Gemessen an lite.duckduckgo.com (kein lang, kein Content-Language im Kopf):

- ohne `--lang`: Warnung, kein `pdfuaid` im PDF, PDF trotzdem geschrieben
  (2739 Glyphen, 10 Bilder, 4 Felder);
- mit `--lang de`: `/Lang (de)` steht im PDF, `pdfuaid` auch, und von sechs
  Regeln bleibt **eine**: 7.2-42 (Tabellenzeilen mit ungleicher Spaltenzahl -
  die Suchmaschine legt ihre Treffer in eine Layout-Tabelle). Alle fuenf
  Sprachregeln (7.2-22/24/25/33/34) sind weg. Das ist die Zahl, um die es ging.

Tests und Mutationen:

- `fetch`: Kopf wird aufgenommen und beim naechsten Abruf vergessen; die
  Sitzungssprache geht als Accept-Language hinaus. Mutation (nicht vergessen) rot.
- `pdfdoc`: meta-Sprache, Vorrang des Attributs, keine Behauptung ohne Sprache,
  Behauptung mit Rueckfall, Seite schlaegt Rueckfall. Mutationen (meta weg,
  Behauptung trotzdem) rot.

## Felder zeichnen sich selbst (suntoad-cfa), 2026-11-22

Stufe 2 des Formularschreibers: statt `/NeedAppearances` bringt jedes Feld seine
Darstellung mit, gezeichnet mit einer eingebetteten Schrift.

- Schrift: Lora Regular aus `webfonts.Book()`, als vollstaendiges
  TrueType-Programm (`/FontFile2`, von uns mit zlib gepackt, 212.196 Bytes roh),
  mit `/FontDescriptor`, `/Widths` fuer WinAnsi 32..255 und einer eigenen
  `/ToUnicode`-Abbildung. Die Abbildung bleibt ungepackt, damit man sie lesen
  kann.
- Je Feld ein `/AP`-Strom: weisse Flaeche, grauer Rahmen, Wert als Text,
  umbrochen auf die Kastenbreite, mehrzeilig fuer Textareas, Maskierung fuer
  Passwoerter. Kaestchen und Radio bringen BEIDE Zustaende mit (`/Off` und
  `/Yes`), das Haekchen sind zwei Striche - kein ZapfDingbats mehr, das war die
  zweite nicht-eingebettete Schrift.
- `/NeedAppearances false`, `/DA (/F1 10.0 Tf 0 g)`.

Gemessen an `testdata/form.html`:

- `-ua`: **PASS** (veraPDF, ua1). Vorher waren es zwei Schriftregeln.
  `scripts/verify-ua.sh` prueft jetzt fuenf Dokumente (probe, figure, headings,
  lang, form), alle PASS.
- Datei 148.470 Bytes (vorher 100.317), also +48 KB fuer die Schrift.
- `forms.Read` liest unveraendert: q/text/"Terminalemulator", benutzer/text/
  "martin", passwort/leer, merken/checkbox/"Yes", sprache/combo/"Deutsch",
  notiz/text/zweizeilig.
- `qpdf --check`: keine Syntax- oder Stromfehler.
- Mutationen rot: `/NeedAppearances true`, Umbruch ohne Breitenpruefung, und
  ohne eigene ToUnicode-Abbildung. Die dritte brauchte eine Marke im CMap -
  pdfkit schreibt fuer den Fliesstext eigene ToUnicode-Stroeme, ein Test auf
  "/ToUnicode" allein war gruen, ohne etwas zu pruefen.

Falle beim Bauen: Go's `compress/flate` liefert rohes Deflate, `/FlateDecode`
will die zlib-Huelle (RFC 1950). Mit flate sagte veraPDF "Can't parse font
program", mit `compress/zlib` war es gut.

Noch offen, an einer echten Seite gemessen (lite.duckduckgo.com, 10 Felder):
FAIL ua1 mit 7.2-22/24/25/33/34 (Sprache nicht bestimmt - die Seite hat kein
`lang`) und 7.2-43 (Tabellenzeilen mit ungleicher Spaltenzahl). Beides ist
Seiteneigenschaft, nicht Formulararbeit; 7.2-25 trifft das `/TU` nur, weil das
Dokument keine Sprache nennt.

## AcroForm, Stufe 1 (suntoad-kpo.4), 2026-11-21

Ein HTML-Formular wird zu einem ausfuellbaren PDF: /AcroForm im Katalog mit
/Fields (Verweise, keine Kopien), /DA, /DR (Helvetica, ZapfDingbats) und
/NeedAppearances true; je Feld ein Objekt, das Feld UND Widget ist, mit /T, /FT,
/Ff, /V, /TU (das Label) und /Rect; ein Kaestchen bringt seine beiden
Darstellungen (/Off, /Yes) selbst mit, weil ein Kaestchen ohne Darstellung nicht
zu sehen ist. Submit-, Reset- und Dateifelder werden nicht geschrieben: ein
Ausdruck schickt kein Formular ab.

Gemessen an testdata/form.html:

    /tmp/h2pdf -file testdata/form.html -out /tmp/pd/form_acro.pdf
    # controls=8 fields=6 (die zwei Submit-Knoepfe sind Steuerelemente, keine Felder)

- `qpdf --check`: keine Syntax- oder Stromfehler.
- Text unveraendert: 28 Woerter mit und ohne Formularfelder.
- Rueckgelesen mit go-pdfkit/forms (Pruefwerkzeug ausserhalb des Repos):
  q/text/"Terminalemulator", benutzer/text/"martin", passwort/text/"",
  merken/checkbox/"Yes", sprache/combo/"Deutsch", notiz/text/"Zeile eins
  Zeile zwei".
- veraPDF, ua1: **zwei** Regeln offen, beide Schrift: 7.21.4.1-1 (Schriften
  muessen eingebettet sein) und 7.21.7-1 (ToUnicode fehlt), weil /DR die
  Standardschriften Helvetica und ZapfDingbats nennt. Ohne `-ua` kommt 7.1-8
  (Metadaten) dazu - das ist die bekannte Optionsregel. Struktur, Tagging und
  Feldbeschreibung bestehen: 7.18.1-3 (/TU oder /Alt) und 7.18.4-1 (Widget im
  Form-Tag) waren vorher rot und sind es nicht mehr.

Drei Dinge am pdfkit-Patch waren dafuer noetig (Patch jetzt 384 Zeilen):

- `TagRawAnnotation(elem, obj)`: haengt eine selbstgebaute Annotation als
  /OBJR-Kind an ein Strukturelement.
- /StructParent und ParentTree: veraPDF findet das Form-Element eines Widgets
  ueber den Parent-Tree-Schluessel, nicht durch Suchen im Baum. Die Schluessel
  der Rohannotationen kommen in dieselbe Liste wie die der Links; ohne das
  bleibt 7.18.4-1 rot, obwohl der Baum stimmt ("nested within null tag").
- `AddRawAnnotation` gibt jetzt einen Verweis zurueck: /Fields muss auf dieselben
  Objekte zeigen wie /Annots. Vorher standen die Feldwoerterbuecher inline in
  /Fields (doppelt geschrieben, 12 statt 6 /StructParent im PDF).

## Felder im Layout (suntoad-kpo.2), 2026-11-21

Die Textschicht kennt Formularfelder jetzt selbst: `textlayer.Field` (Art, Name,
Label, Wert, Optionen, Zustand, Rechteck) und `textlayer.Fields(root, els)`. Die
Rechtecke kommen aus dem Index des Live-Dokuments, weil der Paint-Strom auf einem
Feld keinen Mark trägt. Der Browser benutzt dieselbe Sammlung
(`internal/browser/forms.go` ist darauf umgestellt, seine Formular- und
Absendeteile bleiben dort) - eine Definition, zwei Abnehmer.

Der Live-Lauf, der die Rechtecke liefert, laeuft auf einer EIGENEN Kopie der
Seite: eigener `engine.New()`, eigener geparster Baum, nach `Elements()` sofort
`Close()`. Der Layout-Pfad des PDF bleibt unveraendert (`LayoutHTML`, Skripte an).
Zwei Varianten davor wurden gemessen und verworfen:

- Live-Lauf auf demselben Engine und Layout mit `DisableJS=true`: **Bild weg.**
  Auf vuejs.org kam das grosse Bild (300x1660, 99,6 KB) als leeres Rechteck
  300x150 mit 255 Byte heraus, weil jenes Bild erst durch Seitenskripte geladen
  wird. Text und Seiten unveraendert (293 Woerter, 4 Seiten), aber ein
  Inhaltsverlust - inakzeptabel.
- Live-Lauf und Layout beide mit Skripten: Bild wieder da, aber **zweimal
  gezeichnet** (8 Bilder statt 7, dieselbe Objekt-ID zweimal), weil die Seite
  ihre Knoten in einem zweiten Durchgang erneut einhaengt.
- `live.Interact(ctx, func(){})` vor dem Schliessen (Settle) aenderte daran
  nichts - das Bild blieb leer.

Gemessen mit zwei Binaries, vorher aus dem Stand vor der Arbeit, nachher aus dem
Arbeitsbaum:

    /tmp/h2p-before -file seite.html -out b.pdf
    /tmp/h2p-new    -file seite.html -out n.pdf

- Wikipedia Terminalemulator: 1041 / 1041 Woerter, Bytes gleich, 10 Bilder.
- DuckDuckGo lite: 43 / 43 Woerter, Bytes gleich, 11 Bilder.
- todomvc (Vue-SPA): 19 / 19 Woerter, Bytes gleich, 0 Bilder.
- vuejs.org: 293 / 293 Woerter, Bytes gleich (238.709), 7 Bilder, das grosse
  Bild mit 300x1660 dabei.

Also: **kein Inhaltsverlust und keine Byte-Aenderung an normalen Seiten**, die
Feldmessung kostet nur Zeit (form.html 21 ms statt 14 ms Vorlauf, ohne
Live-Lauf im Layout).

Feldliste auf testdata/form.html in Lesereihenfolge: q/Suchbegriff (text,
"Terminalemulator"), Suchen (submit), benutzer/Benutzer (text, "martin"),
passwort/Passwort (password), merken/Angemeldet bleiben (checkbox, an),
sprache/Sprache (select, "Deutsch"), notiz/Notiz (textarea, zwei Zeilen),
Anmelden (submit). Der hidden input fehlt, wie er soll.

Eine Seite, die ihre Felder per Skript baut, wird mitgemessen: eine lokale Probe,
die per createElement ein E-Mail-Feld und eine Checkbox anhaengt, ergibt
`fields=2`, das PDF bleibt dabei byte-gleich (17.409 Bytes vorher wie nachher).

Korrektur einer frueheren Notiz: die Behauptung, html2pdf fuehre Seitenskripte
nicht aus und schreibe Skript-Seiten fast leer, war falsch - sie stammte aus
einem Schluss ueber die Glyphzahl, nicht aus einem Textvergleich. Nachgemessen:
das PDF derselben Skript-Probe enthaelt "E-Mail" auch mit dem alten Stand. Was
wirklich fehlt, sind Seiten, deren Inhalt aus EXTERNEN Skripten kommt (todomvc:
19 Woerter, 0 Bilder in beiden Staenden), weil die Engine ihre Ziele nur ueber
http(s) holt und der PDF-Bau von einer Datei ausgeht.

## Drei pdfkit-Pakete und kein Formular im Schreiber, 2026-11-21

Grundlage der Entscheidung zu suntoad-kpo.3. Nicht das README gelesen, sondern
den Quelltext.

    pdfkit  (Schreiber)  v0.21.0 bei uns, v0.24.0 ist die neueste   -> kein AcroForm
    reader  (Lesen/Schreiben bestehender Dateien)  v0.9.0 bei uns
    forms   (Formulare)  v0.6.0, 22.10.2026, 1803 Zeilen ohne Tests

Gemessen:

- forms kann lesen, fuellen, Darstellungen zeichnen und Feldwoerterbuecher
  bauen (FieldType, Flags, Dict, Check), aber es gibt keine Funktion, die ein
  Feld in ein pdfkit-Dokument legt. Die Schreibhaelfte zielt auf den Writer von
  go-pdfkit/reader.
- pdfkit v0.24.0 kennt kein AcroForm. Die Treffer auf "Form" sind eine
  Widget-Bridge fuer eine UI-Bibliothek und Form XObjects zum Zeichnen.
- pdfkit v0.21.0 bietet keinen Haken: im Schreibpfad (document.go ab 333) wird
  der Katalog fest zusammengesetzt, ohne Erweiterungspunkt; builder, pdfDict,
  pdfValue und reserve/put/add sind nicht exportiert; die /Annots einer Seite
  entstehen nur aus Links und Notizen (document.go:300); die Rollenliste in
  structure.go kennt Annot und Formula, aber kein Form.
- forms verlangt reader v0.9.0, also genau die Version, die hier im Baum liegt -
  ein Zwei-Pass waere versionsvertraeglich, serialisiert aber die ganze Datei neu.

Folge: Weg A (eigener Writer) braucht einen kleinen pdfkit-Patch (suntoad-54q,
grob 150 bis 200 Zeilen: Rohobjekte, Katalog-Haken, Annotations-Haken, Rolle
Form). Weg B (forms als Abhaengigkeit) wuerde den Strukturbaum und den gerade
gruenen PDF/UA-Stand aufs Spiel setzen und bringt das fehlende Stueck gar nicht
mit.

## Prüfwerkzeuge auf diesem Rechner

- pdftotext, pdffonts, qpdf: vorhanden
- veraPDF 1.31.233: als Container `ghcr.io/verapdf/cli:latest` unter podman
  (81,7 MB), Aufruf ueber `scripts/verify-ua.sh`; auf dem Host gibt es weiter
  kein Java, und das ist auch nicht noetig (2026-11-21)
- pypdf: nicht vorhanden

## OCR in suntoad: Übernahme von gohkr (2026-11-24)

Befehl und Aufbau: `internal/ocr/{engine,cv,imgx,blocks}` sind Kopien aus
`~/ohkr/gohkr/internal`, Importpfade umgeschrieben; `github.com/giraffesyo/ingot
v0.1.1` ist die Engine. Modelle liegen nicht im Repo, die Tests lesen
`SUNTOAD_OCR_MODELS`.

    export GOTOOLCHAIN=auto
    SUNTOAD_OCR_MODELS=/root/.hermes/cache/scratch/ingot_test \
      go test ./internal/ocr/engine -v

Gemessen:

- TestLinesOnCardOne   PASS 0,89 s (PP-OCRv6 small, Karte 01)
- TestOwnPostProcessMatchesIngot  eigene Nachbearbeitung 9 Boxen, ingot 11
  Boxen, 9 davon getroffen (100 Prozent)
- Ohne SUNTOAD_OCR_MODELS: die Tests überspringen, statt an fehlenden
  Gewichten zu scheitern (Vorgabe für einen Rechner ohne Modelle)
- `go test ./internal/ocr/...` ohne Gewichte: 0,02 s je Paket, also nur die
  Rechentests (Konturen, Skalierung, Blöcke) - das ist der Grund, warum die
  Modellprobe oben separat steht

Vorher/nachher in gohkr gemessen (dortige docs/messungen.md, Gerät dasselbe):
2,2 s je Karte, PDF rein/PDF raus 1,9 s je Seite, 80 Seiten 94,9 ausgeglichen.
Die Zahl für suntoad entsteht erst mit dem Kommando (suntoad-2g7.5).

## OCR-Modelle holen (2026-11-24, suntoad-2g7.2)

Befehl und Ergebnis, auf diesem Rechner gemessen:

    SUNTOAD_STATE_HOME=/tmp/ocrmodels-test st -fetch-ocr-models

    det_small.onnx: 9880512 Bytes, checksum ok
    rec_small.onnx: 21159378 Bytes, checksum ok
    dict_small.txt: 74948 Bytes, checksum ok (aus inference.yml geschnitten)
    OCR models in /tmp/ocrmodels-test/suntoad/ocr

Zweiter Lauf: alle drei "already there", kein Download. Ohne Modelle:
`go test ./internal/ocr/engine` 0,006 s (Skip); mit Modellen im Profilordner:
TestLinesOnCardOne 1,82 s, TestOwnPostProcessMatchesIngot 1,92 s, beide grün.

Prüfsummen (SHA-256): det d73e0058..., rec 5435fd74..., Wörterbuch bfec9a9b...
(aus inference.yml ab078671...). Ein abweichender Download wird abgelehnt und
nicht geschrieben (TestWrongChecksumIsRefused).

Nebenbefund: das früher gebaute dict_small.txt war an einer Stelle falsch - ein
Eintrag war ein Leerzeichen statt des Zeichens U+3000, weil beim Erzeugen eine
Escapesequenz verloren ging. Das Wörterbuch wird deshalb jetzt aus der
Konfiguration geschnitten und gegen die Prüfsumme gehalten.

## Abnahme gegen gohkr (2026-11-25, suntoad-2g7.8)

Die Uebernahme soll bewiesen sein, nicht behauptet. (Hinweis 2026-12-07: die
Karten sind aus dem Repo entfernt, das Skript mit ihnen; die Zahlen bleiben als
damalige Messung stehen.) Befehl fuer die Karten:

    python3 scripts/abnahme-cards.py

Dahinter: `/tmp/gohkr` (der alte Go-Port, mit denselben Gewichten) und
`/tmp/stocr` auf `testdata/cards/card-01..03.png`; gezaehlt wird, wie viele der
gohkr-Zeilen in suntoads PDF-Text wieder auftauchen.

    card-01: gohkr 10 Zeilen, davon 10 in suntoads Text (100%)
    card-02: gohkr 14 Zeilen, davon 13 in suntoads Text (93%)
       fehlt: '冰'
    card-03: gohkr 10 Zeilen, davon 10 in suntoads Text (100%)
    zusammen: 33 von 34 Zeilen (97,1%)

Die Abweichung ist erklaert, nicht offen: die Erkennung ist gleich (Blockliste
und Zeilen sind auf allen drei Karten identisch), nur das Schreiben verliert das
Zeichen 冰 - die eingebettete Schrift Lora hat dafuer keinen Glyphen, und ein
Zeichen ohne Glyphe kann kein PDF-Textlayer tragen. Fuer lateinische Scans ist das
ohne Wirkung; ein Ticket fuer einen Rueckfall auf eine Schrift mit groesserer
Abdeckung ist notiert.

Die 80-Seiten-Messung aus gohkr (`FrontAll2511_80_klein.pdf`, 1.8 GB, kein
Textlayer) ist nicht wiederholbar: die Datei lag in einem temporaeren Ordner und
ist von der Platte. Statt eine Zahl zu erfinden, ein Ersatz mit gleicher Form:
`testdata/probe.html` bei 200 dpi gerastert, 80 Seiten daraus gebaut, dann

    SUNTOAD_OCR_MODELS=... stocr /tmp/80-seiten.pdf /tmp/80-seiten-text.pdf

    GESAMT 137,37 s, RSS 6.519.972 KB, 80 von 80 Seiten geschrieben
    je Seite 1,72 s bei 200 dpi

Trefferquote gegen den bekannten Seitentext (acht erwartete Zeichenketten je
Seite: "Kapitel eins", beide Absaetze, "Unterkapitel", beide Listenpunkte,
"Name", "Wert"): 640 von 640, also 100 Prozent auf allen 80 Seiten. Das ist
scharfer als gohkrs eigene Messung, weil die Vorlage hier bekannt ist und nicht
selbst wieder als Referenz dient; es ersetzt aber nicht die 80 Seiten echter
Scans - deren Datei fehlt.

Was im gohkr-Bericht steht, bleibt als Vergleich: 147 s mit dem Go-Rasterer
gegen 387 s mit poppler, 94,9 ausgeglichen bei jener Messung.

## Chrome gegen Engine beim Zeilenbau (2026-11-25, suntoad-cp4)

Frage Martins: was macht Chrome (der CDP-Weg) aus den Zeilen, die bei uns
zerfallen? Gemessen mit echtem Chrome ueber CDP, dieselbe Seite, dieselbe Breite
(794 px, das ist die A4-Seite aus dem Ticket):

    Emulation.setDeviceMetricsOverride width=794 height=1123 deviceScaleFactor=1
    https://vuejs.org/  ->  Absatz "An approachable, performant and versatile
                            framework for building web user interfaces."
    Chrome: Absatzbreite 960 px (bei 1280 px Fenster) bzw. 794 px Viewport,
            Zeilenkaesten ueber Range.getClientRects: 1 Zeile, 11 Woerter
    Body gesamt: 136 Zeilenkaesten

Suntoad, gleiche Seite, 100 Spalten (entspricht 794 px):

    vuejs.org: 111 Zeilen, 230 Woerter, 46 Ein-Wort-Zeilen (41 Prozent)

Chrome bricht denselben Absatz also in EINE Zeile, die Engine in vier, davon
drei mit einem einzigen Wort ("An", "approachable,", "performant" auf
y=362,5 / 389,5 / 416,5, je 27 px auseinander). Der Unterschied liegt damit im
Layout der Engine, nicht in unserem Zeilenbau: textlayer gibt weiter, was gemalt
wird, und ein einfacher Absatz - auch in einem Flex-Container - wird von der
Engine richtig gebrochen.

Die Textschicht ist bei Chrome entsprechend unauffaellig: ein Absatz, ein Satz,
keine Wort-fuer-Wort-Zeilen.

## OCR im Lesepfad gemessen (2026-11-25, suntoad-o80)

Eine Karte als textfreies PDF (Bild auf einer Seite, keine Beschriftung,
`st any2pdf -bare`), dann gelesen:

    st -plain -cols 60 scan.pdf
    st: the PDF has no text layer, reading its pages
    st: page 1 of 1: 5 block(s) read
    Hallo Welt Zweite Zeile Dritte Zeile
    ...

Eine Seite, 5 Bloecke, 1,8 s im Test (`TestScannedPDFIsReadWithoutAsking`), mit
vorhandenen Modellen. Eine Seite mit eigener Textschicht geht nicht durch die
Erkennung (`TestPageWithTextIsNotRead`, Statuszeilen: keine).

## st als Windows-Programm (2026-11-25, suntoad-0v4)

Bau:

    sh scripts/build-windows.sh /tmp/st.exe
    -rwxr-xr-x 47327232 st.exe    (PE32+ console, x86-64, ohne cgo, gestrippt)
    GOOS=windows GOARCH=amd64 go vet ./...   ohne Befund

Lauf, so wie akmesh es macht - die .exe direkt aus WSL ueber die Interop, vor
jedem Lauf als frische Kopie (`/tmp/win/st-under-test.exe`):

| was                                    | Ergebnis |
|----------------------------------------|----------|
| `-plain` auf `testdata/probe.html`     | Ueberschriften, Absaetze, Liste, exit 0 |
| `-plain https://example.com/`          | Seite geholt und gelesen (Netz ueber Windows) |
| `-plain` auf DOCX, Pfad mit Leerzeichen und Umlauten | "Ein Probedokument", Ueberschriften |
| `any2html`, `any2md`, `any2pdf` auf dieselbe DOCX | HTML mit h1/h2, Markdown, PDF 105.225 Bytes, getaggt, 40 ms |
| `any2md -o plan.md`                    | Datei neben dem Programm, 4.369 Bytes |
| gescanntes PDF (OCR)                   | Modelle geholt (Pruefsummen ok), 1 Seite, 5 Bloecke, 16,5 s mit Download |

Profilordner auf echter Windows-Seite:

    /mnt/c/Users/Spernau/AppData/Local/suntoad/ocr/
      det_small.onnx 9.880.512   rec_small.onnx 21.159.378   dict_small.txt 74.948

Damit ist `profile.stateHomeFor` fuer Windows nicht mehr nur mit goos-Parameter
geprueft, sondern mit einem laufenden Programm.

Offen geblieben: der interaktive Bildschirm. Ohne echtes Konsolenfenster (Start
durch die WSL-Pipe) schreibt st nichts und wartet - beides null Bytes auf stdout
und stderr nach 300 s. Das ist kein Windows-Fehler, sondern fehlende Pruefung;
geprueft werden muss es in einem echten Fenster (Windows Terminal), und das
Warten ohne Konsole ist ein eigenes Ticket (suntoad-0qg); die Pruefung im echten
Fenster steht in suntoad-jil.

## Sprachschaetzung gemessen (2026-11-25, suntoad-2l0)

Prototyp `internal/langid`: haeufige Woerter je Sprache plus ein paar
Sprachbuchstaben, reine Funktion, keine Abhaengigkeit, kein Modell. Gemessen mit
`go test ./internal/langid -v -run Measure`:

| Fall | gemeint | geschaetzt | Score | Abstand | Urteil |
|---|---|---|---|---|---|
| messungen.md | de | de | 0,272 | 0,247 | richtig, sicher |
| HANDOFF.md | de | de | 0,290 | 0,266 | richtig, sicher |
| AGENTS.md | de | **en** | 0,238 | 0,109 | falsch, NICHT sicher |
| README.md | de | de | 0,290 | 0,264 | richtig, sicher |
| englischer Fliesstext | en | en | 0,444 | 0,426 | richtig, sicher |
| "Zurueck zur Uebersicht" | de | de | 0,020 | 0,000 | richtig, nicht sicher |
| "Back to the overview" | en | en | 0,500 | 0,500 | richtig, sicher |
| "Retour a la vue d'ensemble" | fr | fr | 0,187 | 0,000 | richtig, nicht sicher |
| Navigation de/en | de/en | - | 0 | 0 | keine Aussage |
| "Absenden" / "Submit" | de/en | - | 0 | 0 | keine Aussage |
| Formularsatz de | de | de | 0,286 | 0,143 | richtig, nicht sicher |
| Formularsatz en | en | en | 0,429 | 0,429 | richtig, sicher |

Die zwei Zahlen: **9 richtig, 1 falsch, 4 ohne Aussage** von 14 Faellen, sechs
davon sicher - und **kein sicherer Fehlgriff**.

Warum die Schwelle bei Abstand 0,15 liegt: bei 0,10 wurde AGENTS.md sicher als
Englisch ausgegeben (0,109) - deutsche Prosa, englische Codebloecke. Mit 0,15
ist derselbe Fall "falsch, aber nicht sicher", und ein Dokument bekommt dann
keine Sprache statt einer falschen.

Grenze der Messung: vierzehn Faelle, davon vier Dateien aus diesem Repository
und feste Beispielsaetze - kein Netz, keine fremde Pruefmenge. Die Zahlen sagen
"kein sicherer Fehlgriff in dieser Menge", nicht "Trefferquote x auf freiem
Feld".

## Ersatzschrift: 17,8 MB nachladen, 3,4 KB im PDF (2026-11-25, suntoad-dkj)

    NotoSansSC.ttf: a character has no glyph in the embedded font, fetching the fallback face
    NotoSansSC.ttf: fetching 16.9 MB
    NotoSansSC.ttf: 17772300 bytes, checksum ok

Gemessen: Schriftdatei 17.772.300 Bytes (TrueType, google/fonts, SHA
a3041811...), daraus ein PDF mit vier Zeichen 3,4 KB - pdfkit schrumpft auf die
benutzten Zeichen. `pdftotext` auf den Textlayer von card-02 gibt jetzt
ausser "Ein flexibler Koerper", "Oktopus", "04" auch "冰" aus.

Gegenprobe: card-01 (nur lateinische Schrift) laedt nichts nach - im Modellordner
liegen danach weiterhin nur det, rec und das Woerterbuch.

## Ersatzschriften: neun Schriftarten geprueft (2026-11-25, suntoad-dkj)

Je eine Zeile in einem PDF mit Textlayer, zurueckgelesen mit pdftotext:

| Schrift | Zeile | pdftotext |
|---|---|---|
| Noto Sans SC | Ein Wort 冰 und mehr | ganz, lateinisch in Lora, 冰 in Noto |
| Noto Sans JP | の と は | のとは |
| Noto Sans KR | 한국어 | 한국어 |
| Noto Sans Arabic | مرحبا | مرحبا (nach dem Spiegeln) |
| Noto Sans Hebrew | שלום | שלום |
| Noto Sans Devanagari | नमस्ते | नमस्ते |
| Noto Sans Thai | สวัสดี | สวัสดี |
| Noto Sans Georgian | გამარჯობა | გამარჯობა |
| Noto Sans Armenian | բարեւ | բարեւ |

Groessen der Schriftdateien: SC 17,77 MB, JP 9,59 MB, KR 10,41 MB, Arabic 0,84,
Devanagari 0,64, Thai 0,22, Georgian 0,23, Armenian 0,22, Hebrew 0,11 MB. Jede
wird nur geholt, wenn ein Zeichen ihrer Schrift auftaucht.

Zwei Befunde aus dem Lauf: Arabisch und Hebraeisch kamen zuerst verkehrt heraus
(logisch gesetzt, gespiegelt gelesen) - jetzt visuell gesetzt; und Leerzeichen
zwischen japanischen Kana verschwinden bei pdftotext, die Zeichen selbst bleiben.

## OCR im Lesepfad: Cache und Bildlesen (2026-11-25, suntoad-ehc, suntoad-rnj)

Blatt `scan.pdf`, eine Seite, -plain, gleicher Profilordner:

    Lauf 1: st: this PDF is a scan without a text layer: reading it needs OCR, about 2 seconds for 1 page(s)
            st: page 1 of 1: 5 block(s) read, 0 page(s) to go
    Lauf 2: st: page 1 of 1: 5 block(s) from the cache

Kein zweiter Modellstart, keine Warnung beim zweiten Mal - der Cache-Treffer
braucht die Modelle nicht. Cache-Datei:
`ocr-cache/b31619dc3f6d03f3-p0001-300dpi.json` (Schluessel: 8 Byte des
Dokument-Hash, Seite, dpi).

Bildlesen (`PictureText`, testdata/cards/card-01.png): erster Lauf mit
Modellstart 25 s im Test, zweiter Lauf aus dem Cache ohne Modellstart; eine
Datei, die kein Bild ist, meldet sich in 0,00 s statt nach 17 s - die Decodierung
laeuft jetzt vor dem Laden der Modelle.

## Wo die Zeit beim Laden hingeht (2026-11-25, suntoad-3yu)

earthartsky.de/blog, 80 Spalten, -plain mit Phasenzeilen:

    st: loading https://earthartsky.de/blog/
    st: fetched 56 KB in 0.2 s
    st: laying out the page, this can take a few seconds
    st: ready in 10.0 s: 594 lines

Abruf 0,18 s (curl: 0,17 s, 57.452 Bytes, erstes Byte nach 0,10 s), Satz 9,8 s.
Die Wartezeit ist also der Satz der Engine, nicht das Netz - und deshalb ist die
Rueckmeldung wichtig: die Statuszeile steht nach 2 s auf dem Schirm, waehrend der
Satz laeuft (im tmux-Lauf geprueft).

## Die drei Ansichten an der Probe (2026-11-25, suntoad-ra7)

tmux, 70x16, `st testdata/probe.html`, gleiche Tasten in allen Ansichten:

    read:  Kapitel eins / Der erste Absatz ... / Unterkapitel / - Erster Punkt
    md:    # Kapitel eins / ... / [Verweis](https://example.com/) / - Erster Punkt
    html:  <!doctype html> / <html lang="de"> / <head> / <title>...

Suche `/Unterkapitel` in read: Treffer, Cursor auf Zeile 7 von 23. Markup ist nur
in html zu sehen und deshalb nur dort zu finden.


## Inlining und PGO: was Compiler-Flags an der Satzzeit ändern (2026-11-25)

Frage: bringt ein Inlining-Schalter für den ganzen Code kürzere Ladezeiten auf
großen Seiten? Gemessen auf einer erzeugten Seite (836 KB, 2500 Abschnitte mit
Überschrift, Absatz, Link und Liste, 22.499 Zeilen), lokal, ohne Netz:

    st -plain -cols 100 gross.html        # je Lauf "ready in X s" ablesen

Drei Programme, derselbe Rechner, abwechselnd, je 9 bis 11 Läufe:

    Standard (Inlining an)          Median 3,20 s   min 2,00 s   max 3,90 s
    -gcflags all=-l (Inlining aus)  Median 3,80 s   min 2,50 s   max 4,90 s
    -pgo=cpu.prof (PGO)             Median 4,30 s   min 3,50 s   max 4,90 s

Gegenprobe PGO gegen Standard im selben Lauf: Median 4,30 gegen 4,40 s, die
Streuung ist größer als der Unterschied. Das Profil kam aus
`go test ./internal/browser -cpuprofile /tmp/cpu.prof`.

Befund: Inlining ist in Go standardmäßig an, und es abzuschalten kostet rund
15 Prozent. Einen Schalter für MEHR Inlining gibt es nicht (-l=4 ist keine
Stufe, das alte Flag ist weg); der moderne Hebel ist PGO, und der bringt auf
dieser Last nichts Messbares. Die Zeit liegt im Satz der Engine, nicht in
fehlender Optimierung.

Einschränkung: die Last des Rechners schwankte während der Messung (load
average 5 bis 12), deshalb sind nur Unterschiede größer als die Streuung
brauchbar. Kein Flag wurde übernommen.

## Ein gescanntes Buch: cnc.pdf (2026-11-25)

    st -plain -cols 100 /root/aila/rpg/CoyoteAndCrow/cnc.pdf

vorher: "st: no pages found" (484 Seiten, 55 MB, 6055 Objekte in /ObjStm).
nachher: "ready in 3.4 s: 10365 lines", lesbarer Text. Die beiden Ursachen
stehen im Commit-Text zu 414f277.

## Zeilenumbruch: Engine gegen kopflosen Browser (2026-11-27)

Frage (Martin): wo brechen die beiden Wege anders um, und wo steht der
Ein-Wort-Fehler aus `suntoad-cp4`?

    ./st -plain -cols 100 -renderer=engine URL      # Engine
    ./st -plain -cols 100 -cdp URL                  # kopfloser Browser

Gezaehlt mit einem Skript ueber die Ausgabe: Zeilen, Woerter, Ein-Wort-Zeilen,
laengste Kette aufeinanderfolgender Ein-Wort-Zeilen (der eigentliche Schaden).

Seite                          Weg     Zeilen Woerter 1-Wort   %  Kette
https://vuejs.org/             engine     108     214     56  51     40
https://vuejs.org/             cdp        131     262     77  58     24
de.wikipedia.org Terminalem.   engine     119     911      7   5      1
de.wikipedia.org Terminalem.   cdp        212    1050     78  36     14
developer.mozilla.org Web/HTML engine     217    1210     21   9      3
developer.mozilla.org Web/HTML cdp        258    1475     63  24     17
https://example.com/           engine       7      48      0   0      0
https://example.com/           cdp         13     133      2  15      1
testdata/probe.html            engine      12      28      7  58      6
testdata/probe.html            cdp         12      26      7  58      6

Was die Zahlen nicht sagen: die Ein-Wort-Zeilen der beiden Wege sind nicht
dasselbe. Der kopflose Browser baut jede Verknuepfung als eigene Zeile, und eine
Navigationsleiste mit 14 Sprachen ergibt eben 14 Ein-Wort-Zeilen (an Wikipedia
nachgesehen: die laengste Kette dort ist die Sprachenliste). Die Engine bricht
dagegen echte Absaetze wortweise um. Deshalb das Beispiel, das den Unterschied
deutlich macht:

vuejs.org, der Absatz "Versatile": die Engine gibt 14 Zeilen mit je einem Wort

    Versatile / A / rich, / incrementally / adoptable / ecosystem / that /
    scales / between / a / library / and / a / full-featured / framework.

der kopflose Browser eine Zeile mit 13 Woertern. Dieselbe Seite, derselbe
Absatz, 100 Spalten. Chrome (AX-Baum, 25.11.) hatte den Absatz ebenfalls in einer
Zeile - der Fehler ist die Engine, nicht unser Zeilenbau (`suntoad-cp4`).

Kontrollierte Seite (`/tmp/umbruch.html`, ueber http, damit beide Wege sie lesen
koennen), drei Absaetze mit bekanntem Text:

- bei 100 und 60 Spalten brechen beide an Wortgrenzen, kein zerrissenes Wort
- Unterschied: die Engine setzt eine Leerzeile zwischen Absaetze, der kopflose
  Browser nicht - Absaetze kleben dort aneinander
- bei 40 Spalten und einem 70-Zeichen-Kompositum: die Engine laesst die Zeile
  ueber die Breite laufen (70 Zeichen in einer 40-Spalten-Seite), der kopflose
  Browser zerschneidet das Wort ("...kapit" / "aensmuetzen..."). Beide sind fuer
  einen Screenreader schlecht, aber verschieden: die eine Zeile ist zu lang, das
  andere Wort ist zerstoert.

Nebenfund, beim Messen aufgefallen und behoben: `st -plain -cdp testdata/
probe.html` gab null Zeilen, weil der kopflose Browser eine Adresse braucht und
einen Pfad bekam. `cdpAddress` macht daraus `file://<absoluter Pfad>`;
fehlende Dateien bleiben, wie sie sind.

Nachgezogen am selben Tag (Ticket `m0n` zu): der CDP-Weg setzt jetzt ebenfalls
eine Leerzeile zwischen Absaetze und Ueberschriften (nicht vor Verknuepfungen,
Knopfe oder Tabellenzellen, damit Navigation und Tabellen zusammenbleiben) und
zerschneidet keine Woerter mehr: ein Wort, das nicht in die Zeile passt, steht
allein und die Zeile laeuft ueber die Breite, so wie es die Engine auch macht.
Messung danach, dieselbe Seite:

- `/tmp/umbruch.html` bei 40 Spalten: beide Wege geben das 70-Zeichen-Kompositum
  ungeteilt und eine Leerzeile zwischen den Absaetzen; die Ausgaben sind bis auf
  die Zeilenbreite gleich
- Wikipedia/Feuilleton bei 100 Spalten: CDP 322 Inhaltszeilen und 34 Leerzeilen
  (vorher 0), Engine 185 und 79 - die Zahl der Leerzeilen ist nicht vergleichbar,
  weil der CDP-Weg mehr Elemente als eigene Zeile stellt (jede
  Verknuepfung, jede Tabellenzelle)
- die Sprachenliste bleibt ein Block ohne Leerzeilen (14 Zeilen), das ist so
  gewollt: eine Liste ist eine Liste, kein Haufen Absaetze

Einschraenkung der Messung: gezaehlt wird in der Textausgabe, ohne Wissen, aus
welchem Element eine Zeile stammt. Die Kette ist deshalb nur ein Hinweis; das
Absatzbeispiel ist der Beleg. Ein zweiter Lauf auf anderer Maschinenlast kann um
einige Prozentpunkte abweichen, die Groessenordnung nicht.

## Textverlust: CDP gegen Engine (2026-11-27)

    scripts/measure-text.py URL ...

Beide Wege lesen dieselbe Adresse bei 100 Spalten; gezaehlt werden Zeilen,
Woerter und Zeichen der Textausgabe.

Seite                              Weg    Zeilen Woerter  Zeichen  vs Engine
https://example.com/               engine       7      48      299
https://example.com/               cdp         13     133      911      +205%
de.wikipedia.org Terminalemulator  engine     119     911     6763
de.wikipedia.org Terminalemulator  cdp        212    1050     8237       +22%
https://vuejs.org/                 engine     108     214     1353
https://vuejs.org/                 cdp        131     262     1855       +37%
lite.duckduckgo.com/lite/          engine       3       4       31
lite.duckduckgo.com/lite/          cdp          1       2       10       -68%

Befund: der CDP-Weg verliert im Regelfall keinen Text, er liest mehr - jede
Verknuepfung, jede Beschriftung und jeder Knopf steht dort als eigene Zeile, und
vieles davon ist Text, den die Engine zusammenzieht. Der eine Verlust
(DuckDuckGo lite, eine fast leere Seite mit einem Eingabefeld) ist die
Ueberschrift "DuckDuckGo", die dort fehlt; das Feld selbst ist in beiden Wegen
da ("q: (leer)" gegen "Eingabe: q").

Einschraenkung: "mehr" heisst nicht "besser". Was der CDP-Weg zusaetzlich liest,
sind zum Teil Beschriftungen und Verborgene, die ein Leser nicht braucht; die
Zahl sagt nur, dass kein Text verschwindet.

## Engine-Pin v0.49.0 (2026-11-27)

Klon /root/3rd/engine von v0.48.0 (7084679) auf v0.49.0 (91c59ec) gezogen; vier
Commits, keiner zu Layout oder Zeilenumbruch. `go mod tidy` hebt drei bereits
benutzte Abhaengigkeiten nach (goja, regexp2, metal), kein neues Modul.

Nach dem Pin dieselbe Seite neu gemessen, wie in docs/design/engine-linewrap.md
als Abnahme festgelegt:

    ./st -plain -cols 100 https://vuejs.org/     -> 108 Zeilen, 56 einwortig

Zweimal hintereinander derselbe Wert, wie vor dem Pin. Die Engine-Grenze
(unicode-range nicht modelliert) besteht in v0.49.0 unveraendert; das ist keine
Ueberraschung, sondern der Beleg, dass der Pin nichts verschlechtert hat.

## Interaktiver Bildschirm in einem echten Windows-Fenster (2026-11-27)

Geprueft mit der gebauten st.exe, gestartet aus WSL heraus:

    cmd.exe /c start "" "\\\\wsl.localhost\\golang\\tmp\\st-jil-lauf.exe" https://example.com/

Der Prozess laeuft in einer Konsole (tasklist: Session Console, 131 MB), Martin
liest ihn mit NVDA vom eigenen Bildschirm. Urteil: "sah gut aus windows" - die
Seite erscheint, die Statuszeile steht, das Blaettern reagiert. Damit ist
`suntoad-jil` zu, und der stumme Fall ohne Konsole (`suntoad-0qg`) bleibt davon
getrennt: dort gibt es jetzt eine Meldung statt eines Fensters.

Grenze der Messung: der Start lief ueber den WSL-Pfad
(`\\\\wsl.localhost\\golang\\tmp`), cmd.exe meldet dabei einmal
"UNC-Pfade werden nicht unterstuetzt" und startet das Programm trotzdem. Fuer
einen Dauertest gehoert die Datei in ein Verzeichnis auf C:, nicht auf die
WSL-Freigabe.

## CDP gegen Engine: dasselbe PDF (2026-11-27)

    st        -pdf /tmp/gegen-engine.pdf https://de.wikipedia.org/wiki/Feuilleton
    st -cdp   -pdf /tmp/gegen-cdp.pdf    https://de.wikipedia.org/wiki/Feuilleton

Beide Wege, 100 Spalten, gleiche Seite:

    Groesse        674765 Bytes      675429 Bytes
    Seiten         6                 6
    Tagged         yes               yes
    Woerter im Text 1515             1515
    Zeichen         10638            10638
    Verweise        256              257
    gebaut in       1.3 s            3.9 s

Der Unterschied ist ein einziger Verweis: das lebende DOM kennt eine
Verknuepfung, die im gelieferten HTML nicht steht. Alles andere stimmt ueberein
- gleicher Bauplan (`internal/pdfdoc`), gleiche Seite, gleiches Ergebnis.

Gegenprobe an einer Seite, die ihre Inhalte erst im Browser baut
(todomvc.com/examples/react/dist/): beide Wege liefern dasselbe kurze Dokument
(543 Zeichen), weil ohne angelegte Eintraege nichts zu zeigen ist - der Weg
allein macht aus einer leeren Seite kein reiches PDF.

Grenze: gleiche Zeichenzahl heisst nicht gleiches Layout. Die Engines setzen
den Umbruch je nach Breite anders, und das PDF wird in beiden Faellen neu
gesetzt; verglichen wird hier der Inhalt und die Tag-Struktur, nicht das Bild.

## Artikelansicht: wie viel Zeilen das Beiwerk kostet (2026-11-27)

    st -plain        -cols 100 URL    die ganze Seite
    st -plain -read  -cols 100 URL    nur der Artikel

    Seite                                voll    artikel
    de.wikipedia.org/wiki/Feuilleton      264       156   (-41 %)
    vuejs.org                             168       116   (-31 %)
    go.dev/doc/effective_go              2624      2355   (-10 %)
    heise.de (Startseite)                1849   abgelehnt (Netz), Seite bleibt
    news.ycombinator.com                  189       186

Das Netz greift genau dort, wo es soll: auf der heise-Startseite findet die
Extraktion keinen Artikel, sie meldet "extraction kept too little of the page"
und die Seite bleibt ganz. Auf Dokumentationsseiten ist der Gewinn klein, weil
dort fast alles Artikel ist.

## MathML zu LaTeX: Formeln je Ansicht (2026-11-27)

Seite de.wikipedia.org/wiki/Standardabweichung, 100 Spalten, gezaehlt wurden
Zeilen mit `\sqrt`, `\frac` oder `\sigma`:

    Ansicht          Formeln
    read (Engine)         0     die Engine setzt MathML selbst als Zeichen
    artikel             101

Die Artikelansicht gibt die Formel als Text, den man lesen kann:

    $\sqrt{\frac{9+1+1+1+0+0+4+16}{8}}$
    ${\sigma}_{X}^{2} < {\sigma}_{Y}^{2}$
    $\mu - \sigma$

Vorher stand dort eine Zahlenkette ohne Bedeutung (siehe
docs/defuddle-verstehen.md in /root/docs: "σ2=9+1+1+1+0+0+4+168=328=4").

## Fussnoten in der Markdown-Ansicht (2026-11-28)

    st -plain -display md -cols 100 https://de.wikipedia.org/wiki/Feuilleton

    Definitionen am Ende      5
    Marker im Text            [^1], [^2]
    Rueckpfeile in der Ausgabe  0

Vorher standen die Nummern als "[1]" im Text und die Notizen als Liste am Ende,
ohne Verbindung zwischen beiden.

## Breite Tabellen senkrecht (2026-11-28)

    st -plain -display md -cols 40 testdata/wide-table.html
    st -plain -cdp        -cols 40 testdata/wide-table.html

Beide Wege setzen dieselbe Tabelle gleich um: vier Felder je Block, Blocks durch
eine Leerzeile getrennt, Feldnamen aus der Kopfzeile:

    Staat: Albanien / Amtssprache: Albanisch / Hauptstadt: Tirana / Einwohner: 2.930.187

Bei 100 Spalten bleibt dieselbe Tabelle ein Raster (Kopfzeile plus zwei Daten-
zeilen), weil 51 Zeichen hineinpassen. Die Wikipedia-Staatenliste (rowspan,
colspan) bleibt Raster: 275 Zeilen mit Zellen bei 100 und bei 200 Spalten, die
Fortsetzungen tragen jetzt vier Leerzeichen Einzug.

## Welcher Renderer ist schneller: Engine oder Obscura (2026-12-01)

Gemessen mit `st -plain` gegen `st -plain -cdp`, 100 Spalten, zwei Laeufe je Weg,
Obscura schon gestartet:

    Seite                              Engine        CDP
    example.com                        0,3 s         1,2 s
    de.wikipedia.org/wiki/Feuilleton   3,1 s         3,6 s
    earthsky.org (voller Blog)         19,6 s        6,7 s

Bei einer leichten Seite gewinnt die Engine klar (kein Browserstart, kein
Netzwerk fuer eine zweite Runde). Bei einer volleren Seite kippt es: earthsky.org
braucht in der Engine 18 bis 20 Sekunden, weil das Layout die ganze Seite setzt,
waehrend Obscura in 6,7 Sekunden fertig ist - der Browser hat die Seite schon
gerendert, gelesen wird nur noch das DOM.

Textmenge auf earthsky.org:

    Engine   274 Zeilen, 145 mit Text, 710 Woerter
    CDP      166 Zeilen, 154 mit Text, 763 Woerter

Der CDP-Weg liest etwas mehr Woerter und faengt mit dem Newsletter-Fenster an,
das dort als Erstes im DOM steht; die Engine beginnt mit der Kopfzeile, weil sie
das Overlay nicht zeigt.

Was die Zahlen nicht sagen: die Zeit bis zur ersten Zeile. Beide Wege geben erst
aus, wenn die ganze Seite gelesen ist.

## Doppelbreite Zeichen (2026-12-01, suntoad-7xu)

Gemessen mit einem Zaehlwerkzeug, das jede Ausgabezeile in Anzeigespalten misst
(`golang.org/x`-frei: `internal/ui/width.StringWidth`, also go-runewidth) und mit
`-cols` vergleicht. Fixture `testdata/mixed-width.html` (Japanisch, Chinesisch,
Emoji, kombinierendes Akzentzeichen), danach `ja.wikipedia.org/wiki/日本`.

Vorher - Zeilen, die breiter waren als das Fenster:

    Weg                    40 Spalten              80 Spalten
    Engine Leseansicht     0                       0
    Engine Artikelansicht  0                       0
    Engine Markdown        5 (bis 80)              0
    CDP                    4 (bis 128)             3 (bis 128)

Nachher:

    Engine Markdown        0 (breiteste 40)        0 (73)
    CDP                    3 (nur URLs)            13 (nur URLs)

Drei Fehler waren es, alle drei behoben:

1. `wrapRunes` (Markdown-Ansicht) und `splitText` (CDP) zaehlten Runen statt
   Spalten: ein japanisches Zeichen ist zwei Spalten breit, eine Zeile mit 40
   Runen war 80 Spalten breit. Jetzt entscheidet `width.RuneWidth`.
2. Der CDP-Weg brach innerhalb eines Wortes nie - richtig fuer ein deutsches
   Wort, falsch fuer Japanisch, das keine Leerzeichen hat: ein ganzer Absatz
   ging als eine Zeile hinaus. Jetzt darf ein Bruch innerhalb eines Wortes
   fallen, wenn in dem Fenster ein breites Zeichen steht.
3. Der CDP-Weg las Stylesheets als Seitentext: `textContent` eines `<div>` mit
   einem `<style>` darin ist das CSS. Auf ja.wikipedia.org waren das 1496 Zeilen
   der 5306 (185 davon breiter als das Fenster, bis 923 Spalten). Jetzt wird der
   Text ohne SCRIPT, STYLE, NOSCRIPT, TEMPLATE und SVG gesammelt; die Seite hat
   danach 3812 Zeilen (Engine: 3126).

Was bleibt:

- Eine sehr lange Adresse (URL, bis 207 Spalten auf ja.wikipedia.org) wird nicht
  zerschnitten: sie ist ein Wort, und ein zerschnittenes Wort ist kein Wort mehr.
  Im 40-Spalten-Fenster schneidet der Bildschirm sie ab. 67 Zeilen bei 40
  Spalten, 13 bei 80 - alle URLs.
- Japanische Zeilenumbrueche kennen keine Regel fuer verbotene Zeichen am
  Zeilenanfang (Kinsoku); ein "。" kann am Anfang einer Zeile stehen.
- Die Engine-Leseansicht setzt Bildbeschreibungen (`[Bild: ...]`) ungebrochen:
  bei 40 Spalten zwei Zeilen mit 41 und 42 Spalten.

## Adressen im Seitentext lesbar (2026-12-01, nach suntoad-7xu)

Anlass: die Einzelnachweise der japanischen Wikipedia zeigen die Adresse als
Linktext, prozentkodiert. 25 japanische Zeichen werden zu mehr als 200
ASCII-Zeichen, und ein Screenreader liest "%E6%97%A5" als Prozent, E, sechs,
neun, sieben.

Was jetzt gilt (`internal/urltext`):

- prozentkodierte UTF-8-Zeichen werden fuer die Anzeige zurueckuebersetzt:
  `https://kotobank.jp/word/%E6%97%A5%E7%B1%B3...` wird
  `https://kotobank.jp/word/日米安全保障条約`
- eine Adresse, die breiter ist als das Fenster, wird in der Mitte gekuerzt,
  Anfang (Host) und Ende bleiben: `https://www.shugiin.go.jp/internet/itdb_annai.nsf/ht…/r4annualreport_2-2-4.pdf`
- eine Adresse bekommt ihre eigene Zeile; der Text davor und danach steht auf
  eigenen Zeilen, damit man sie ueberspringen kann, ohne sie zu hoeren
- die Adresse, die geoeffnet wird, bleibt die echte: die Zeile behaelt ihren
  Verweis, gekuerzt wird nur, was im Text steht

Gemessen auf ja.wikipedia.org/wiki/日本 (Zeilen breiter als das Fenster):

    Weg                vorher              nachher
    CDP, 80 Spalten    13 (bis 207)        0
    CDP, 40 Spalten    67 (bis 207)        0
    Engine, 80 Spalten  0                   0 (Adressen stehen dort gar nicht im Text)
    Engine, 40 Spalten  2 (Bildtexte)       2 (Bildtexte, unveraendert)

Fixture: `testdata/reference.html`, beide Wege bei 40 und 80 Spalten.

Nebenbefund, nicht behoben (Engine): in der Leseansicht der Engine fehlt der
japanische Text eines Absatzes - "コトバンクより2026年11月16日閲覧。" kommt als
"20261116" an, nur die Ziffern bleiben. Der CDP-Weg zeigt den Satz vollstaendig.
Das ist ein Engine-Problem bei der Glyphenzuordnung, kein Umbruchproblem; nach
der Regel vom 2026-11-27 wird es dokumentiert und nicht gepatcht.

## Mehrfachauswahl und Datei-Upload (2026-12-01, suntoad-p39)

Nicht die Haeufigkeit wurde gemessen (dazu haette man viele Seiten zaehlen
muessen), sondern der Weg: kommt an, was der Besucher gewaehlt hat.

Engine-Weg, gegen einen echten HTTP-Server (`internal/browser/multi_test.go`):
Formular mit `select multiple` (drei Faecher, eines vorbelegt) und
`input type=file`. Gewaehlt: Mathe und Physik, Anhang `anhang.txt` mit Inhalt
"Inhalt". Der Server bekam `Content-Type: multipart/form-data`,
`fach=m` und `fach=p` als zwei Parameter, die Datei mit Namen und Inhalt, und
das leere Textfeld als leeren Wert.

CDP-Weg, gegen Obscura (`internal/render/cdp/live_multi_test.go`): die
Mehrfachauswahl nimmt zwei Optionen an, das Dateifeld nimmt einen Pfad an, und
die Zeilen zeigen beides. Was Obscura dabei nicht hergibt, gemessen:

- `select.multiple` fehlt (die Eigenschaft ist undefined), `hasAttribute('multiple')`
  ist wahr - also entscheidet das Attribut
- `select.selectedOptions` fehlt (TypeError) - die gewaehlten Optionen werden
  ueber die selected-Flags der Optionen gezaehlt
- `select.value = ...` setzt bei einer Mehrfachauswahl die Auswahl auf einen
  einzigen Wert zurueck - die Zuweisung ist deshalb entfernt, gesendet werden
  ohnehin die Flags
- `DOM.setFileInputFiles` funktioniert: die Datei nimmt der Browser an

Anzeige, beide Wege bei 80 Spalten, `testdata/multi.html`:

    Engine  [Mehrfachauswahl: Faecher: Mathe (1 von 3)]
            [Datei: Anhang: (keine gewaehlt)]
    CDP     Mehrfachauswahl: Faecher: Mathe (1 von 3)
            Datei: Anhang: (keine gewaehlt)

## Upstream-Befund: fehlende Glyphen sind Absicht der Engine (2026-12-01)

Bevor wir am Textverlust arbeiten (suntoad-h9u), wurde der Upstream geprueft.
Ergebnis: es ist kein Fehler, den man melden koennte, sondern eine dokumentierte
Grenze.

Was wir gemessen haben. Eine Seite mit fuenf Absaetzen, `-plain`:

    Latin-1 (Gruesse, Arger, Strasse)     vollstaendig
    Kyrillisch, Griechisch, Emoji         vollstaendig
    Japanisch                             der ganze Absatz fehlt, keine Zeile

Und bei gemischtem Text bleibt nur, was eine der beiden Schriften kennt:
`コトバンクより2026年11月16日閲覧。` wird zu `20261116`.

Wo es passiert, im Engine-Quelltext:

- `paint/fonts.go`, `Runs`: ein Zeichen, das weder die Familien-Schrift noch der
  Rueckfall (DejaVu Sans) kennt, bleibt bei der Familie; der Kommentar dort sagt
  es ausdruecklich: "CJK is beyond it: a character neither face covers stays
  with the family and draws as nothing, as before."
- `paint/vector.go:720-723` und `paint/paint.go:1091-1097`: Glyphe 0 (.notdef)
  wird uebersprungen, gezeichnet und gemessen als nichts. Gemessen als nichts
  heisst: das Layout reserviert auch keinen Platz, und unsere Textschicht hoert
  die Zeichen nie, weil sie den Malstrom liest.
- Der Rueckfall selbst ist PR #145 ("paint: fall back to DejaVu Sans for a
  character the family has no glyph for"); dort steht die Grenze ebenfalls:
  "a character neither covers - CJK - stays with the family".

Upstream heute (2026-12-01, Commit bb82470): der Kommentar in `paint/fonts.go`
lautet unveraendert. Die Issues-Suche nach CJK im Repository
`go-webengine/engine` ergibt 0 Issues; das einzige offene Schrift-Thema ist
#462, und das fragt nach einem Signal bei stillem Familien-Rueckfall, nicht nach
CJK-Abdeckung. Ein Einhaengepunkt fuer eigene Schriften existiert nur fuer die
mitgelieferten Namen (`paint.SetFontSource`) oder ueber `@font-face` einer Seite.

Was das fuer uns bedeutet. Zwei Wege, beide in unserer Schicht, weil die Engine
nicht gepatcht wird:

1. Text aus dem DOM statt aus dem Malstrom: fuer Bloecke, deren Zeichen keine
   Glyphen ergeben haben, den Text aus dem Dokumentenbaum nehmen. Damit liest
   man den Text, aber die Breiten bleiben falsch (das Layout rechnet 0), also
   stimmen Umbruch und Zeilenlaenge dort nicht.
2. Eine CJK-Schrift nachladen und als Familie setzen: die Engine nimmt Schriften
   ueber `@font-face` an. Das kostet eine grosse Datei (Noto Sans CJK rund
   16 MB) und widerspricht der Regel, Schriften nicht zu buendeln; ausserdem
   verliert gemischter Text dann die Latein-Schrift der Seite.

Beides ist nicht gebaut, nur geprueft und aufgeschrieben.

## Gedrehter Text in der Übernahme (2026-12-02)

Frage Martins: fehlen uns in suntoad die gedrehten Texte, die ingots CLI nicht
liest? Nein, gemessen an den Bazaarat-Karten und an ganzen gedrehten Seiten.

Modelle: neu geholt mit `internal/ocr/models.Fetch` nach
`/root/.hermes/cache/scratch/ingot_test` (Prüfsummen ok). Karten aus
`FrontAll2511_80_klein.pdf` mit `pdftoppm -r 200 -gray` (Seiten 2 bis 4),
gelesen mit `/tmp/stocr` (Bau aus `cmd/stocr`) und `pdftotext`:

    Seite 2: 5 Blöcke, 10 Zeilen, 3,07 s, RSS 619 MB
      seitliche Banderole: "Others · Phaerian Bloodline: Peacock"
      kopfüber: "· einsperren ·", "als Deine Lösung", "Mein Leiden ist einfacher"
    Seite 3: 5 Blöcke, 9 Zeilen, Banderole erkannt
    Seite 4: 6 Blöcke, 10 Zeilen
      kopfüber: "ertränkt den eigenen Bau", "Der übereifrige Bibe" (das letzte r
      fehlt; rustos JSON endet an derselben Stelle auf "Bibe")

Ganze Seite künstlich gedreht (Karte 02, ImageMagick, gleiche Modelle):

    Original    10 Zeilen
    90 Grad      7 Zeilen (Oktopus, Kartennummer und zwei Trenner fehlen)
    180 Grad    10 Zeilen, Text vollständig

Vergleich mit `testdata/cards/card-02.rusto.json`: rustos Liste führt die
kopfüber stehenden Zeilen als Buchstabensalat (". uaadsula .", "Sunso7 auiaa
sje"), suntoads Ausgabe hat sie gedreht und lesbar. Auf Karte 02 liefert
suntoad zusätzlich "· einsperren ·", "als Deine Lösung" und "Mein Leiden ist
einfacher", die bei rusto fehlen.

Wo die Grenze bleibt: `readBest` probiert 90 und 270 Grad nur für hochkante
Blöcke (h > 3w); ein seitlicher Text in einem breiten Block wird also nicht
gedreht. Auf den Karten trifft das nicht zu, die Banderole ist hochkant.
Restfehler derselben Karten: "6i6er", "inzig, nicht / artig" (Titel zerfällt),
"Řitze" mit falschem Hatschek.

## Engine-Pin v0.51.0 (2026-12-14)

Klon /root/3rd/engine von v0.49.0 auf v0.51.0 (cb07552) gezogen; die Engine
selbst von v0.49.1 auf v0.51.0, dazwischen 11 Releases (v0.49.2 bis v0.51.0).
Inhaltlich fuer uns: PDF-Canvas bettet grosse opake Rasterbilder als JPEG ein
(v0.49.5), 429-Wiederholung auch beim Seiten-GET (v0.49.2), Go 1.27.5 und
x/net v0.65.0 (v0.49.6), geschlossenes dialog versteckt (v0.49.8),
ServiceWorker (v0.51.0). `go mod tidy` hebt nur bereits benutzte Module nach
(Go 1.27.4 -> 1.27.5, regexp2 2.11.0 -> 2.13.3, x/net, x/crypto, x/sys,
x/term, x/text), kein neues Modul. Pruefkette gruen: `go build ./...`,
`go vet ./...`, `go test ./...`; `scripts/build.sh` gebaut.

Nach dem Pin dieselbe Seite neu gemessen, wie in docs/design/engine-linewrap.md
als Abnahme festgelegt:

    ./st -plain -cols 100 https://vuejs.org/     -> 108 Zeilen, 214 Woerter, 56 einwortig

Zweimal hintereinander derselbe Wert, wie vor dem Pin (engine-linewrap.md:
111 Zeilen, 230 Woerter, 46 Ein-Wort-Zeilen bei 100 Spalten, Stand 25.11.;
zuletzt gemessen 108/214/56). Die Engine-Grenze (unicode-range nicht
modelliert) besteht unveraendert.
