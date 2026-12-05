# Terminal-Browser

Ziel, erklärt von Martin am 2026-11-19. Dieses Dokument hält das Ziel und die
offenen Fragen fest. Es verspricht nichts, was nicht gemessen ist.

Tickets: Epic suntoad-ihr, Aufgaben suntoad-ihr.1 (Textschicht), .2 (Abruf),
.3 (TUI, blockiert von .1), .4 (Formulare, blockiert von .2), .5 (Abnahme an
Google, blockiert von .3 und .4).

## Das Ziel

Ein terminal-basierter, voll nutzbarer Browser auf der eigenen Engine, mit
w3m-artiger Bedienung, praxistauglich für echte Webseiten, Google-Suche
eingeschlossen. Zu bedienen von einem blinden Nutzer mit Screenreader.

Daraus folgen drei Dinge, die nicht verhandelbar sind:

- Text ist die Hauptsache, nicht das Bild. Kein Bitmap-Rendering im
  Terminal, sondern Zeichen, die der Screenreader vorlesen kann.
- Die Bedienung folgt w3m oder lynx: Tasten, ein Cursor, eine
  Statuszeile. Kein Mausdenken.
- Echte Seiten müssen gehen: Formulare, Cookies, Weiterleitungen, Suchseite.
  Eine Beispielseite zu lesen reicht nicht.

## Was die Engine heute hergibt (Stand 2026-11-19, im Fremd-Repo gelesen)

- LayoutHTML / LayoutDocument: HTML zu Layout, mit CSS und Schriftmessung.
- PageLayout.Paint: ein Bitmap der Seite. Für uns nicht der Weg.
- PageLayout.PaintVector: zeichnet in einen paint.Canvas; das ist der Weg,
  den html2pdf nimmt, und der Weg, den eine Textausgabe nehmen kann.
- PageLayout.Links(): die Link-Rechtecke mit Ziel.
- paginate: Seitenschnitte nach css-break-3.
- Scripts laufen über goja (goja steht in go.mod der Engine).

Zum Abruf, gemessen 2026-11-19: Engine.Fetch holt über Engine.Client, einen
*http.Client, den die Engine selbst mitbringt - Cookie-Jar, Weiterleitungen,
Chrome-TLS-Fingerabdruck (browserhttp). Ein Eingriff in die Engine ist dafür
nicht nötig: fetch.Session in diesem Repo hüllt sie, teilt den Jar zwischen
GET und POST, und POST gibt es nur dort, weil Engine.Fetch nur GET kennt.

Was fehlt und zuerst gebaut werden muss: ein öffentlicher Weg vom Layout zu
Text mit Struktur. Im Layout liegen die Glyphenläufe (paint.GlyphRun), aber
PageLayout gibt keine Zeilen, keine Blöcke, keine Überschriftsebenen und
keine Absatzgrenzen heraus — und den layout.Box, in dem sie stehen, gibt es
auch nicht heraus (gemessen 2026-11-19). Der Weg, der ohne Eingriff in das
Fremd-Repo belegt ist: ein eigener Canvas, der den Paint-Strom mitschreibt
(Mark je Knoten, Glyphs je Lauf). Er steht als Paket textlayer und liefert
auf der Probe 12 Zeilen und 12 Blöcke in Lesereihenfolge, mit Rollen,
Überschriftsebenen, Link und Seitenschnitten. Ein Browser braucht genau
das: Zeilen zum Vorlesen, Blöcke zum Springen, Links zum Folgen,
Überschriften als Sprungziele.

## Der Aufbau, den ich vorschlage

1. Textschicht: aus dem fertigen Layout Zeilen, Blöcke, Links, Überschriften
   und Formularfelder gewinnen, als eigenes Paket in diesem Repo, nicht in
   der Engine. Wenn die Engine eine solche API später selbst anbietet, ist
   unser Paket die Stelle, an der getauscht wird.
2. Dokument: HTTP-Abruf mit Cookies, Weiterleitungen, POST aus Formularen.
   Ohne das gibt es keine Suche.
3. Bedienung: Tasten wie w3m, Statuszeile, Cursor, Verlauf zurück und
   vorwärts, Lesezeichen, Textsuche in der Seite.
4. Ausgabe: Text im Terminal, Zeile für Zeile, mit einem Markierungszeichen
   für den Cursor und einer Statuszeile. Kein Vollbild-Zeichnen mit
   Farbkulissen; ein Screenreader liest das, was geschrieben wird.

## Die Anzeige (gebaut 2026-11-19)

Die offene Frage nach dem Bildschirmaufbau ist von Martin entschieden: der
Code von vannevar ist die Anzeigeschicht und darf kopiert werden. Also eine
TUI mit tcell, nicht zeilenweise Ausgabe.

Übernommen aus /root/vannevar nach internal/viewer (viewer.go, document.go,
tcell.go) und internal/ui/width, mit angepassten Importpfaden: Zeilenpuffer,
Cursor, Scrollen, Statuszeile, Suche (RE2, wörtlich, fuzzy), Auswahl. Die
Bedienelemente liegen in cmd/st, weil sie hier anders heißen.

Was der Browser kann (Stand 2026-11-19):

    j k / Pfeile   Zeile
    Leertaste b    Seite
    g G            Anfang, Ende
    Tab Shift-Tab  nächster, voriger Link
    Enter          Link folgen
    B F            zurück, vor
    / n N          Suche, nächster, voriger Treffer
    q              Ende

Dazu --plain für die Ausgabe ohne Bildschirm, was auch die Tests benutzen.

Der Text kommt aus textlayer, nicht aus einem Tag-Stripper: Überschriften
tragen so viele # wie ihre Ebene, Blöcke sind durch Leerzeilen getrennt, und
ein Link sitzt auf der Zeile, auf der er gemalt wurde, mit seiner Spalte.
Damit braucht der Browser kein Raten aus dem Text, wie vannevar es für URLs
tut (ExtractURL).

Grenzen: die Spaltenbreite ist geschätzt (8 Gerätepixel je Spalte); ein Link
über zwei Zeilen erscheint zweimal; ein Link ohne Text (Bild) fehlt; der
Verlauf lebt nur im Speicher. Formulare stehen im eigenen Abschnitt unten.

## Formulare (gebaut 2026-11-19)

Ein Feld ist keine Zeile aus dem Paint-Strom: der malt Formularelemente als
Artifact und trägt für sie keinen Mark (gemessen: 43 Marks auf einer Seite
mit acht Feldern, keiner davon auf einem Feld). Die Felder kommen deshalb
aus LiveDocument.Elements(), dem Hit-Test-Index der Engine, der Knoten mit
Rechteck nennt; das DOM liefert Beschriftung, Wert und Formular.

Jedes Feld erscheint als eigene Zeile direkt unter seiner Beschriftung:

    Suchbegriff
    [Suchbegriff: Terminalemulator]
    [Suchen]

Enter auf einer Feldzeile öffnet den Editor mit dem bisherigen Wert; Escape
lässt ihn stehen. Danach wird abgeschickt - das ist der Sinn eines
Suchfelds. Enter auf einem Knopf schickt ohne Editor ab, und S schickt das
Formular mit den Werten ab, die gerade dastehen (für eine Checkbox, die man
gerade umgeschaltet hat).

Abgeschickt wird über fetch: GET wird zur Adresse mit Abfrage, POST zum
Formularkörper. Mitgeschickt wird alles, was das Formular mitschicken würde,
hidden inputs also auch; ein nicht angekreuztes Kästchen nicht.

Ein Feld ohne Formular - eine App, die nur auf Enter im Feld hört - wird
anders bedient: die Seite wird aus ihrem HTML neu aufgebaut, ein Skript-
Durchlauf hängt die App ein, der Wert geht über die Seitensitzung hinein,
und die Seite bekommt input, change, keydown und keyup mit Enter. Danach
wird der Text mit abgeschalteten Skripten aus demselben Baum genommen. Das
kostet einen Durchlauf pro Tastendruck und ist der einzige Weg zu Seiten wie
TodoMVC mit Vue (gemessen 2026-11-19).

Nicht gebaut: Mehrfachauswahl, Datei-Upload, Radio-Gruppen als Auswahl,
mehrzeilige Textarea (sie erscheint einzeilig), Formulare ohne Knopf.

JavaScript läuft dabei: LayoutDocument führt Kaskade, Skript-Settle und
Layout aus, ein Skript darf seinen Text also umschreiben (gemessen,
TestScriptsRunInTheLayout). Was der Browser NICHT tut, ist eine lebende
Sitzung offen halten, um in Felder zu tippen - das ist der Weg von
LiveDocument.Type, und der braucht die JS-Sitzung. Die offene Frage aus
diesem Dokument ist damit nur noch: soll Skript im Browser bleiben, wenn es
Tempo kostet? Heute läuft es, und ein Schalter dagegen fehlt.

## Suchmaschinen (gemessen 2026-11-19)

Google ist mit diesem Browser nicht benutzbar: die Suche antwortet mit einer
Zeile, die Startseite mit einer Einwilligungswand, deren Knöpfe wir finden
und abschicken können - die Treffer selbst kommen aber nur per Skript.
Bing antwortet leer. DuckDuckGo in der Variante lite (GET-Formular auf der
Startseite) liefert eine lesbare Liste; dort ist die Abnahme gelaufen:
suchen, Treffer lesen, Artikel öffnen, zurück, vor, im Text suchen.

Vorgabe für Tests ist DuckDuckGo lite (Martins Entscheidung, 2026-11-19);
Google bleibt draußen, solange es Treffer nur per Skript liefert.

Der Verlauf hält die Seiten selbst, nicht ihre Adressen, höchstens fünfzig
davon. Zurück ist damit sofort da und funktioniert auch für Antworten auf
ein POST, die es unter ihrer Adresse gar nicht gäbe.

Was fehlt und beim Lesen auffällt: Wikipedia beginnt mit seinem Kopf
(Spendenaufruf, Anmelden, Menü). Ein Sprung zum Inhalt - erste Überschrift
oder Hauptbereich - würde blindes Lesen deutlich abkürzen.

## Lese-Tasten (suntoad-chm, gebaut 2026-11-19)

Die Bedienung folgt einer NVDA-Leseansicht: h/H Überschrift vor und zurück,
1 bis 6 die nächste Überschrift dieser Stufe, mit Shift (! " § $ % &) die
vorherige, l/L Liste, e/E Eingabefeld, Tab/Shift-Tab Link, Enter öffnen oder
bearbeiten, S abschicken, Pfeile und j/k zeilenweise, Leertaste und b
seitenweise, gg und G, ? und / rückwärts und vorwärts suchen, n und N
weiter. Am Dokumentrand sagt die Statuszeile, dass nichts mehr kommt, statt
still stehenzubleiben.

Vor dem ersten Bild steht der Schirm schon: eine Seite, die Sekunden braucht, wird
nicht als leerer Bildschirm verbracht. Die Statuszeile sagt jede Phase - "loading
<address>", "fetched 56 KB in 0.2 s", "laying out the page, this can take a few
seconds", "ready in 10.0 s: 594 lines" (suntoad-3yu). --plain gibt dieselben Zeilen
auf stderr aus.

Zwei Tasten gehören zum Lesen von Gescanntem (suntoad-ehc, suntoad-rnj): `r`
liest die nächsten Seiten eines gescannten PDFs nach — beim Öffnen werden nur
zwei Seiten gelesen, damit ein 300-Seiten-Scan nicht sieben Minuten stumm
bleibt —, und `o` liest das Bild, das auf der aktuellen Zeile steht, mit OCR und
zeigt den Text als eigene Seite, `B` führt zurück. Beides auf Anfrage, nie im
Voraus: OCR kostet ein bis zwei Sekunden je Seite.

Die Sprunglogik liegt in `nav/`, einem eigenen Paket mit Standardbibliothek
allein: der Aufrufer beschreibt seine Zeilen einmal (Überschrift mit Stufe,
Listenanfang, Links, Feld), `nav.Build` macht daraus den Index, `nav.Seek`
beantwortet "nächste Überschrift der Stufe 2 unterhalb". Das ist Absicht:
vannevar braucht dieselben Tasten (Martins Hinweis, 2026-11-19), dort fehlen
h/H, l/L und e/E noch, und ein Paket ohne Abhängigkeit auf Browser oder
Engine lässt sich einfach hinübernehmen. Der Adapter ist kurz: `navLines` in
internal/browser beschreibt die Zeilen, mehr nicht.

Eine Grenze, die bleibt und bewusst bleibt (2026-12-01, Martin): fremde
Schriften ohne Glyphen. Die Engine kennt nur ihre eigenen Familien und den
Rueckfall DejaVu Sans, CJK ist in `paint/fonts.go` ausdruecklich ausgenommen;
Glyphen ohne Abbildung werden uebersprungen und als Breite null gemessen, also
hoert unsere Textschicht die Zeichen nie. Messung und Belege stehen in
`docs/messungen.md` ("Upstream-Befund"), das Ticket suntoad-h9u ist als bekannte
Luecke geschlossen. Wer es spaeter angeht, hat zwei Wege: Text fuer glyphenlose
Bloecke aus dem Dokumentenbaum nehmen (liest, aber Breiten bleiben null) oder
eine CJK-Schrift nachladen (rund 16 MB, gegen die Nicht-Buendeln-Regel).

Zwei Grenzen, die bleiben: eine Liste beginnt, wo "li" nach etwas anderem als
"li" kommt - die Textschicht kennt keinen ul-Block, also ist eine Liste ohne
Einträge unsichtbar. Und der Sprung geht zeilenweise: zwei Links in einer
Zeile sind ein Ziel, ein Link über zwei Zeilen ist trotzdem eines.

## Offene Fragen (Stand 2026-12-01 nachgesehen)

Der Abschnitt stammt vom 2026-11-19. Was inzwischen entschieden oder gebaut ist,
steht bei der Frage; offen ist nur, was wirklich noch offen ist.

- **Bildschirmaufbau**: entschieden (2026-11-19, Martin): TUI mit tcell, Code von
  vannevar. Der Abschnitt "Die Anzeige" haelt fest, was daraus wurde.
- **Breite**: entschieden - die Terminalbreite (`--cols`, Vorgabe 80). Ein
  Breitenwechsel ist ein Relayout, kein Neuladen. Tabellen, die breiter sind als
  das Fenster, werden seit 2026-11-28 senkrecht gesetzt (ein Feld je Zeile mit
  Spaltennamen); das Umbruchproblem ist damit entschieden, nicht offen.
- **Formulare**: Textfelder, Passwort, Auswahlfeld, Kasten, Radio und Knoepfe
  sind gebaut, im Engine-Weg wie im CDP-Weg. Seit 2026-12-01 auch die zwei
  seltenen Faelle (suntoad-p39): eine Mehrfachauswahl zeigt alle gewaehlten
  Werte und sendet sie als mehrere Parameter, und ein Dateifeld schickt die Datei
  als multipart mit. Der Engine-Weg ist bis zum Server belegt (Test mit echtem
  HTTP-Server); der CDP-Weg nimmt die Datei ueber `DOM.setFileInputFiles`
  (funktioniert mit Obscura), der Durchlauf bis zu einem Server ist dort nicht
  gemessen.
- **JavaScript**: entschieden durch zwei Wege, nicht durch einen Schalter: die
  eigene Engine fuehrt kein JavaScript aus (schnell, vorhersagbar, reicht fuer
  Textseiten), der CDP-Weg liest das lebende DOM eines echten Browsers (auf
  Anfrage, `--cdp`). Fuer Google half keins von beiden (Abnahme 2026-11-19:
  Treffer nur per Skript, DuckDuckGo lite traegt).
- **Login und Cookies**: gebaut. Cookies liegen im Profil (`cookies.json`),
  localStorage je Origin in `storage.json`, der Verlauf in `history.json`;
  `SUNTOAD_STATE_HOME` und `--profile` waehlen den Ort.
- **Abnahme**: gelaufen (suntoad-ihr.5, 2026-11-19). Google faellt aus, DuckDuckGo
  lite traegt: Feld, Knopf, Trefferliste, Artikel, zurueck auf dieselbe Zeile.
  Die Abnahme heisst also DuckDuckGo lite und nicht Google. Ein Sprung zum
  Inhalt ist nicht gebaut und war fuer diese Abnahme nicht noetig; das Ticket
  nennt ihn als eine moegliche naechste Arbeit, entschieden ist er nicht.
- **Kommando oder Bibliothek**: entschieden - ein Kommando (`st`) mit
  Unterbefehlen (`st any2*`), kein Bibliothekspaket mit Beispiel. Die Pakete
  darunter sind trotzdem getrennt genug, dass ein anderes Kommando sie nutzen
  koennte.

Was danach noch offen ist, steht ausserhalb dieses Dokuments: die doppelbreiten
Zeichen (siehe Grenzen unten, ungemessen) und eine dritte Renderer-Fassung
(Chrome), siehe docs/design/renderer.md.

## Grenzen, die jetzt schon klar sind

- Terminalausgabe ist Text ohne Layouttreue: Spalten, Tabellen und
  Grafikseiten werden zu einer Reihenfolge von Zeilen. Das ist gewollt, aber
  es heißt, dass "voll nutzbar" sich an Textseiten misst, nicht an
  Grafikseiten.
- Doppelbreite Zeichen (CJK, Emoji) und Kombinationszeichen brechen jede
  Spaltenrechnung, die sie nicht kennt. Muss gemessen werden, bevor es
  jemand bemerkt.
- Die Engine ist fremd und jung. Jede Fähigkeit, die fehlt, ist ein Umweg
  oder ein Patch, der beim nächsten Klon verloren geht.

## Reihenfolge, falls gebaut wird

1. Textschicht mit Tests auf einem Festdokument (die Probe aus testdata,
   erweitert um Überschriften und ein Formular).
2. Abruf und Weiterleitung, Cookies.
3. Anzeige mit Tasten, erst eine Seite, dann Verlauf.
4. Formulare.
5. Abnahme an Google: Suche, Liste, Treffer, zurück.

## Ansichten: read, md, html (2026-11-25, suntoad-ra7)

`:display [read|md|html]` wechselt die Ansicht, `:display` allein geht die Reihe
durch. Martins Entscheidung:

- **read** ist die Vorgabe und die w3m-Entsprechung: die Seite als Text. Eine
  Ueberschrift wird durch den Satz abgesetzt und traegt ihre Stufe in
  `Line.Heading` - **kein "#" vor den Worten**. Ein Link ist sein eigener Text;
  sein Ziel steht in der Statuszeile, sobald der Cursor auf ihm steht (so war es
  schon, das war die Sorge "text + url"). Listen behalten ihren Marker.
- **md** zeigt die Seite als Markdown: "# Ueberschrift", "- Punkt",
  "[Text](ziel)". Links behalten ihr Ziel, Enter oeffnet sie.
- **html** zeigt den Quelltext, an der Terminalbreite umbrochen, damit niemand
  seitlich scrollen muss.

Die Sprungtasten sind von der Ansicht unabhaengig und dienen in jeder der
Navigation: `h/H`, `1`-`6`, `l/L`, Tab arbeiten auf dem Sprungindex **der
jeweiligen Ansicht**. Jede Ansicht markiert ihre eigenen Ueberschriften, Listen,
Links und Felder (in html also `<h2`, `<li`, `<a href`, `<input`), und `nav.Build`
baut daraus den Index. Der Cursor bleibt beim Wechsel auf seiner Zeile, soweit die
neue Ansicht sie hat.

### Die Suche folgt dem, was auf dem Schirm steht

`/` und `?` laufen ueber die Zeilen der Ansicht. Daraus folgt von selbst:

- in **html** findet `/div` das `<div`, in **read** und **md** nicht;
- in **md** findet `/Verweis` den Text, in **html** das `href` nur ueber den
  Tag-Kontext;
- was nicht auf dem Schirm steht, ist nicht auffindbar - eine Regel, die der
  Leser vorhersagen kann.

Das ist die Antwort auf Martins Frage: nicht "was steht im Dokument", sondern
"was sehe ich". Ein Modus, der im Hintergrund mehr findet als er zeigt, wuerde
einen blinden Leser an eine Stelle setzen, an der er nichts hoert.

