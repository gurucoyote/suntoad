# suntoad

Ein terminal-basierter Browser auf einer in Go geschriebenen Web-Engine,
die als fremdes Modul dazukommt (github.com/go-webengine/engine). Ziel ist
ein Browser, den ein Screenreader-Nutzer wirklich
bedienen kann: Text zuerst, Tasten wie bei w3m oder lynx, und genug Können
für echte Seiten, nicht nur für eine Beispielseite.

Bis zum 22.11.2026 hieß das Projekt joshua; der Name ist der einer Figur aus
Martins Welt Bazaarat. Alte Commit-Texte tragen ihn noch, der Code nicht mehr.

## Stand

Das Projekt ist am 2026-11-19 aus dem Startpad gezogen. Seither ist mehr
dazugekommen als der erste Artefakt:

- `cmd/html2pdf` schreibt ein getaggtes PDF aus HTML, auch mehrseitig; die
  Schnitte fallen zwischen Zeilen, nie innerhalb einer.
- `textlayer` liest aus dem Paint-Strom eines fertigen Layouts die Zeilen in
  Lesereihenfolge, die Blöcke mit Rolle und Überschriftsebene, die Links mit
  Ziel und die Kandidaten für Seitenumbrüche.
- `cmd/st` ist der Browser: Seite holen, auf die Terminalbreite auslegen, Text
  zeigen, Links folgen, Verlauf zurück, Formulare ausfüllen, Dokumente sichern.
  Vier Ansichten, mehrere Puffer, ein Shell-Puffer, ein kleiner Editor.
- `cmd/stocr` macht aus einem Scan ein PDF mit unsichtbarer Textschicht; der
  Browser liest Bilder und Scans mit denselben Modellen.
- `st any2html`, `any2pdf` und `any2md` lesen PDF, EPUB, DOCX, RTF, Markdown
  und HTML und schreiben eines der drei Ziele.
- Ein zweiter Renderer über das DevTools-Protokoll (Obscura oder Chrome) liest
  Seiten mit JavaScript.
- Gespeicherte Agent-Gespräche lassen sich im Browser lesen.

Zahlen und Messungen stehen in `docs/messungen.md`, die Pläne in `docs/design/`.
Wo es weitergeht: `HANDOFF.md` und die Tickets im Repo (bd, Prefix `suntoad`).

## Der Browser

    go run ./cmd/st https://de.wikipedia.org/wiki/Terminalemulator
    go run ./cmd/st --profile arbeit https://beispiel.de/   # eigenes Profil
    go run ./cmd/st testdata/probe.html                     # lokale Datei
    go run ./cmd/st --plain testdata/probe.html             # nur Text, kein Vollbild

Die Mail-Ansicht startet direkt (himalaya v3 im PATH vorausgesetzt):

    st mail                      Konten; Enter öffnet das INBOX des Kontos
    st mail <konto>              dieses Konto, INBOX
    st mail <konto> <postfach>   dieses Postfach

Markdown-Dateien liest der Browser wie eine Webseite: `st README.md`.
Überschriften, Listen und Links funktionieren mit denselben Tasten, auch ein
Verweis auf eine andere `.md`-Datei lässt sich mit Enter öffnen. Das
YAML-Frontmatter fällt weg, `lang: de` wandert ins Dokument, und die
Sprungmarken behalten Umlaute (`#erste-überschrift`).

Ein paar Schalter, die ein Leser braucht:

    --plain              Text statt Vollbild
    --read               nur der Artikel (Kurzform für --display article)
    --display <name>     read, md, html, article
    --cols <n>           Breite in Spalten (0 = Terminalbreite)
    --profile <name>     eigenes Profil (Vorgabe: default)
    --ua <agent>         User-Agent, den die Seite zu sehen bekommt
    --timeout <dauer>    Zeit für Holen und Auslegen (Vorgabe 1m)
    --cdp                die Seite mit dem Headless-Browser lesen
    --pdf <datei>        ein getaggtes PDF der Seite schreiben und beenden
    --ai <name>          ein gespeichertes Agent-Gespräch öffnen
    --fetch-ocr-models   die OCR-Modelle holen und prüfen, dann beenden

### Tasten

    j k, Pfeile          Zeile abwärts, aufwärts
    Leertaste, b         Seite abwärts, Seite aufwärts
    gg, G                Anfang, Ende
    h, H                 nächste, vorherige Überschrift
    1 bis 6              nächste Überschrift dieser Stufe
    ! bis &              vorherige Überschrift dieser Stufe (Shift+1..6)
    l, L                 nächste, vorherige Liste
    e, E                 nächstes, vorheriges Eingabefeld
    Tab, Shift+Tab       nächster, vorheriger Link
    Enter                Link folgen oder Feld bearbeiten (und abschicken;
                         bei Feldern ohne Formular gibt die Taste der Seite
                         das Enter, das sie erwartet)
    Shift+Enter          Link in einem neuen Puffer öffnen
    S                    Formular mit den dastehenden Werten abschicken
    B, F                 zurück, vor
    v                    Zeichenauswahl beginnen, y kopiert sie, Esc beendet sie
    V                    Zeilenauswahl beginnen, y kopiert sie, Esc beendet sie
    s                    aktive Auswahl löschen und Insert beginnen (editierbare Puffer)
    /, ?                 vorwärts, rückwärts suchen
    n, N                 nächster Treffer, voriger Treffer
    R                    den Quelltext der Datei zeigen
    i                    den Text bearbeiten
    o, O                 in editierbaren Puffern eine Zeile darunter/darüber öffnen und Insert
                         (in Gesprächen o: Kommentar darunter)
    T                    den Text im Bild dieser Zeile lesen (auch :readImage)
    r                    die nächsten Seiten eines Scans lesen
    q                    beendet

### Befehle nach dem Doppelpunkt

    :open <adresse>    oder einfach :<adresse> - eine Seite laden
    :open              ohne Adresse: der Dateibrowser; Enter öffnet, Esc schließt
    :fzopen <wort>     Dateien unter dem Verzeichnis unscharf suchen und öffnen
    :reload            die Seite neu laden (auch r, :e)
    :prev [n], :next [n]   n Seiten zurück oder vor (Vorgabe 1)
    :removeHistory     den Verlauf ganz löschen (auch rh)
    :saveHtml <datei>  den Quelltext sichern (auch :sh)
    :savePdf <datei>   ein getaggtes PDF sichern (auch :sp)
    :saveDocx <datei>  ein Word-Dokument sichern, mit Bildern und Schriften
    :saveEpub <datei>  ein EPUB-Buch sichern, mit Bildern, Schriften und Inhalt
    :saveImage <datei> das Bild unter dem Cursor sichern (auch :si)
    :display [name]    die Ansicht wechseln: read, md, html, article
    :linklist          alle Links mit Nummern; Enter springt zu einem
    :fields            alle Eingabefelder mit Nummern; Enter springt zu einem
    :fv [wort]         Filteransicht: nur passende Zeilen, drei Zeilen Umgebung
    :fvr [muster]      dasselbe mit einem regulären Ausdruck, :fvf unscharf
    :fc <n>            wie viele Zeilen Umgebung die Filteransicht zeigt
    :fzs [wort]        unscharfe Suche im Dokument
    :s <zeile>         zu einer Zeilennummer springen; ohne Zahl die Position
    :raw               den Quelltext zeigen (auch R)
    :status            die letzten Meldungen als Liste (auch :sl)
    :pandoc [full]     ob pandoc da ist und welche Formate es liest
    :mail [konto]      Mail: Konten oder die Postfächer eines Kontos
    :mbox [konto] <postfach>  die Envelopes eines Postfachs
    :send              die Mail-Vorlage im Puffer senden (fragt vorher)
    :cdp [on|off]      die Seite mit dem Headless-Browser lesen oder zurück
    :help              die Liste der Befehle (auch h)
    :history           die besuchten Seiten als Liste (dd löscht eine Zeile)
    :quit              beenden (auch q)

Ohne Dateinamen nehmen saveHtml, savePdf, saveDocx und saveEpub den Titel der
Seite, saveImage den Namen aus der Bildadresse.

### Puffer

Ein Puffer ist eine Seite, und es können mehrere offen sein.

    :ls                die Puffer als Liste (auch :buffers)
    :b <nr|name>       zu einem Puffer wechseln; :bn und :bp blättern weiter
    :onew <adresse>    eine Seite in einem neuen Puffer laden
    :share [off]       diesen Puffer für andere Sitzungen freigeben

### Shell-Puffer und Editor

`:sh <befehl>` legt einen Puffer an, in dem ein Befehl läuft; seine Ausgabe ist
die Seite. Darin führt `:!<befehl>` aus, `:jobs` zeigt Angehaltenes und `:fg`
holt es zurück.

Im Editor schreibt `:w <datei>` den Text, `:w >>datei` hängt an, `:w !befehl`
schickt den Puffer an einen Befehl (er läuft wirklich), `:new` öffnet einen
leeren Textpuffer (in der Mail-Ansicht schreibt `:new` eine neue Mail), und `:pa` hängt einen Registerinhalt an eine Datei.
Mit aktiver `v`- oder `V`-Auswahl löscht `s` die Auswahl und beginnt den
Insertmodus wie in vim; `dd` (auch `3dd`) löscht Zeilen sofort, ohne Rückfrage.
In jedem editierbaren Puffer (Text, Markdown, Notiz- und Mail-Compose) gilt das
auch im Normalmodus: `v` oder `V` öffnen die Quellansicht mit Auswahl, `s`
löscht sie. `o` und `O` öffnen global eine Zeile darunter oder darüber und
gehen in Insert (in Gesprächen bleibt `o` der Kommentar darunter). `h`/`H` und
`l`/`L` bleiben überall Überschrift- und Listen-Navigation, wo die Ansicht sie
hat; links und rechts bewegen im Editor die Pfeiltasten. Auf nicht editierbaren
Seiten bleibt `v` kein Verlauf mehr: der Verlauf ist `:history`.

### Mail

Die Mail-Ansicht spricht himalaya als Motor an (`himalaya --json`, Binary aus
`ST_HIMALAYA` oder PATH; Version 3); suntoad selbst spricht kein IMAP/SMTP.
Konten, Passwörter und Token stehen in `~/.config/himalaya/`, nicht im Repo.
Die Konten werden über `himalaya account list --json` gelesen, jedes beim
Öffnen der Kontoliste mit `himalaya account check` geprüft. Voraussetzung ist
also ein mit himalaya v3 eingerichtetes Konto (Config-Datei nach der
himalaya-Dokumentation, Passwörter per `password.command` oder externem
Speicher, nicht im Repo); `st mail` zeigt danach die Konten und Enter öffnet
das INBOX. Gmail braucht in seinem Himalaya-Konto eigene Ordner-Aliase
(`mailbox.alias.trash = "TRASH"`, dazu `inbox`/`sent`/`drafts` auf `INBOX`,
`SENT`, `DRAFT`), weil der globale Alias `Papierkorb` dort nicht existiert und
`dd` sonst an `mailbox-not-found` scheitert.

    :mail [konto]              Kontoliste oder Postfächer eines Kontos
    :folders [konto]           Postfachliste des Kontos in Ansicht oder genannten
    :mbox <postfach>           Envelopes (50 je Seite; im Mail-Puffer)
    :new                       neue Mail schreiben; auf der Kontoliste erst Konto wählen
    :reply / :forward          offene Nachricht antworten/weiterleiten
    :seen / :mark              gelesen bzw. markiert umschalten
    :save <pfad>               Anhang unter dem Cursor speichern (nie überschreiben)
    :move <postfach>           Nachricht verschieben (fragt y)
    :search <text>             Envelope-Suche über die ganze Mailbox (leer beendet)
    / und ?                    Buffersuche; auf der Envelope-Liste filtert sie
                               die geladene Seite (leer hebt den Filter auf)
    :page next | :page prev    nächste/vorherige Seite: geladene Seiten bleiben
                               in der Liste, am Ende wird nachgeladen; j/Down
                               am Listenende lädt die nächste Seite automatisch
    :reload                    neu laden
    :account                   nächstes Konto
    :back                      von der Nachricht zur Liste; sonst Verlauf zurück
    :close                     Mail-Puffer schließen
    dd                         löschen: erster d fragt, zweiter d löscht die Zeile

Die Liste sammelt Seiten: einmal geladene Seiten bleiben mit allen Zeilen in
der Envelope-Liste, `:page next` hängt die nächste Seite an (oder springt zu
einer schon geladenen), `:page prev` springt zurück, ohne etwas zu entladen.
Am Listenende lädt j/Down (auch Space/PgDn) die nächste Seite über den
nextPage-Token nach und setzt den Cursor auf deren erste Zeile. `:reload`
setzt die Liste wieder auf die erste Seite zurück. Löschen und Verschieben
nehmen die Zeile lokal aus der geladenen Liste; die übrigen geladenen Seiten
bleiben, der Cursor steht auf der nächsten Mail nach der entfernten (war sie
die letzte geladene Zeile, wird bei vorhandenem Token die nächste Seite
nachgeladen). Nach einer Nachricht führt q oder :back zurück in die geladene
Liste am selben Cursor; die Seite wird nicht neu geholt.

Die Kontoliste prüft beim Öffnen jedes Konto über himalaya `account check`
(parallel); nicht erreichbare oder nicht anmeldbare Konten stehen mit
`(inactive: backend grund)` markiert am Ende der Liste, die Statuszeile nennt
die Anzahl. Ein Sternchen für ein Standardkonto gibt es nicht mehr; der
Default-Alias bleibt nur als Rückfall für `:mbox` ohne Mail-Ansicht. `:new` in
einem Konto schreibt aus diesem Konto; auf der Kontoliste (ohne offenes Konto)
erscheint eine Kontenauswahl, Enter wählt das Konto für die neue Mail.

Enter liest die Nachricht unter dem Cursor: Kopfblock, Text; HTML-Mail wird
über die Engine wie eine HTML-Seite gelayoutet (HTML vor Text, Skripte aus,
kein fremder Abruf), Text ist der Rückfall; mehrfache Leerzeilen werden auf
eine zusammengezogen; Anhangszeilen. Enter auf einer Anhangszeile lädt den
Anhang in den Cache im suntoad-Profil (`mail-attachments`) und öffnet ihn wie
eine lokale Datei: PDFs und Textdateien liest derselbe Dokumentleser wie bei
`st datei.pdf`; b, q, Esc und :back führen zur Nachricht zurück, `:save <pfad>`
speichert eine eigene Kopie.
b, B und q gehen in der Mail-Ansicht eine Stufe hoch: Nachricht zur Liste,
Liste oder Ordner zur Kontenliste, Kontenliste schließt den Mail-Puffer. b ist
dort die normale Rück-Taste (außerhalb der Mail-Ansicht bleibt b Seite
aufwärts); Esc und :back führen von der Nachricht zur Liste zurück. Eine
Envelope-Zeile beginnt mit Nummer, Absender und Betreff, dann folgen Datum und
Marken ([unread], [attachment]). Enter auf einem Link oder einer URL in der
Nachricht öffnet die Seite im Browser (HTML-Links und http/https-URLs in Textmails; b, q, Esc und
:back führen zur Nachricht zurück). `/` und `?` sind die normale Buffersuche:
in der Envelope-Liste filtern sie die geladene Seite (Groß-/Kleinschreibung
egal, `\` und `|` als Regex), ein leerer Ausdruck hebt den Filter auf; in der
Nachricht springen sie wie gewohnt zum Treffer. `:search <text>` bleibt die
Suche über die ganze Mailbox in himalaya. j/k und Leertaste bleiben die
normalen Lesetasten; Mail-Aktionen und die Tasten, die sonst etwas anderes in
st bedeuten (R, F, !, /, r, B, a, u, s, m, d), sind als Doppelpunkt-Befehle
gelegt, damit keine Gewohnheit umgebogen wird; b, B und q heißen in der
Mail-Ansicht eine Stufe zurück (Nachricht, Liste, Konten, Puffer schließen). Schreiben: `:new` öffnet die
Vorlage im Editor (From, To, Cc, Subject, Leerzeile, Text; `:reply` mit `Re:`
und Zitat, `:forward` mit `Fwd:` und Original-Kopfblock); `:send` baut die
RFC-5322-Nachricht und schickt sie nach `y`. Tab auf einer To-, Cc- oder
Bcc-Zeile vervollständigt Empfänger aus den Adressen, die in geladenen
Envelopes, geöffneten Nachrichten und gesendeten Mails vorkamen; mehrere
Treffer zeigt die Statuszeile, wiederholtes Tab schaltet weiter, auf anderen
Zeilen bleibt Tab ein Tabulator. Die Liste steht pro Konto in
`mail-addresses.json` im suntoad-Profil (nur Name, Adresse, Zähler, Datum; kein
Adressbuch, keine Kontakte). Plan, Messungen und Grenzen:
docs/design/mail-ansicht.md.

### Notizen

Notizen werden als Apple-IMAP-Notizen im Ordner `Notes` über dieselbe
himalaya-Naht gelesen und geschrieben (kein eigener IMAP-Client, kein
CloudKit, kein lokaler Notiz-Cache und kein Polling). Voraussetzung ist ein
mit himalaya v3 erreichbares IMAP-Konto, dessen Ordner `Notes` existiert, etwa
ein Apple-Mail-Konto mit aktivierten Notizen; Konto und Ordner lassen sich
mit `:notes [konto [ordner]]` auch ausdrücklich nennen. Zum Schreiben muss der
Server `UIDPLUS` können; sonst bleibt die Notizansicht schreibgeschützt und die
Statuszeile nennt den Grund. Tabellen werden als lesbarer Text übertragen;
Mail-Anhänge werden nicht in die Notiz übernommen.

    :notes [konto [ordner]]    Notizliste öffnen (Standardordner Notes)
    :saveNote [konto [ordner]] aktuelle Seite, V-Auswahl, offene Mail oder Notiz
                               als Notiz anlegen; :w speichert
    :note-edit                 offene Notiz bearbeiten; :w ersetzt sie
    :new                       in der Notizliste eine neue Notiz schreiben
    dd                         Notiz löschen (erster d fragt, zweiter d löscht)

`:notes` öffnet die Liste; Enter liest die Notiz, `:new` legt in der Liste eine
neue an. `:note-edit` öffnet den Titel-/Text-Puffer einer Notiz, `:w` schreibt
eine neue Fassung mit derselben Apple-UUID und ersetzt die alte Nachricht
gezielt (APPEND mit neuer UID, danach UID-EXPUNGE der alten UID); die
Statuszeile nennt Konto, Ordner und Titel. Ein Konflikt (geänderte
UIDVALIDITY, geänderter Serverstand oder Dublette) lässt den Puffer offen und
schreibt nichts. `dd` löscht in Liste und Notiz genau die gewählte UID, nicht
den ganzen Ordner.

`:saveNote` nimmt in dieser Reihenfolge: eine aktive Auswahl (`v` oder `V`,
Absätze, Titel vom Puffer), eine geöffnete Mail-Nachricht (Betreff wird Titel,
From, To, Cc, Datum und Anhangszahl stehen als Kopfdaten vorn, der HTML-Body
bleibt HTML, Anhänge werden nicht übernommen), eine offene Notiz (deren
HTML-Body) oder die aktuelle Seite über `FromDocument`. Aus HTML werden nur
einfache Notiz-Tags übernommen (Absätze, Zeilenumbrüche, `h1` bis `h3`, fett,
kursiv, unterstrichen, Listen, Zitat, Links); unbekannte Tags und Skripte
fallen weg, der Text bleibt. Tabellen werden zu Text (Kopfzeile als
`Spalte: Wert`, unregelmäßige Tabellen als `a | b`), Bilder zu Alternativtext
plus Adresse, relative Links werden aufgelöst; die Obergrenze liegt bei 1 MiB
HTML.

Ohne Konto gilt das Konto der offenen Notizansicht; sonst fragt st über die
Kontoauswahl. Das Mail-Konto einer offenen Nachricht wird ausdrücklich nicht
übernommen, damit eine Mail aus einem anderen Postfach die Notiz nicht in
dieses Konto leitet. `:w` speichert sofort (keine zusätzliche y-Frage), `q`
fragt bei ungespeicherten Änderungen mit y nach. In einer Notiz zeigt die
Statuszeile `note` und bei Bedarf den Schreibschutzgrund; `:reply`,
`:forward` und `:move` sind dort gesperrt, `:edit` bleibt der Reload-Alias.

## Ansichten

Dieselbe Seite in vier Fassungen; `:display <name>` schaltet um, ohne neu zu
laden, und `:display` allein schaltet der Reihe nach weiter:

    read       der Text mit Überschriften, Listen, Links und Feldern (Vorgabe)
    md         Markdown: Überschriften mit #, Listen mit -, Links als [Text](Ziel),
               Tabellen als GFM-Tabellen, Fußnoten als Markdown-Fußnoten
    html       das HTML der Seite, wie es ankommt
    article    nur der Artikel, ohne Menü, Cookie-Banner und Fußzeile

    st --plain --display md https://de.wikipedia.org/wiki/Feuilleton

Ohne Bildschirm druckt `--plain --display <name>` dieselben Ansichten als Text,
`--plain --read` ist die Kurzform für `--display article`.

Die Auswahl für die Artikelansicht kommt aus dem Seiteninhalt (ein Port von
Mozillas Readability), und eine Notbremse gehört dazu. Bleibt weniger als
vierzig Prozent der Wörter der Seite übrig, gilt die Auswahl als Fehlgriff und
die ganze Seite bleibt stehen; der Bildschirm sagt dann, dass die Extraktion zu
wenig behalten hat ("extraction kept too little of the page"). Eine Seite, die
fast nur aus Navigation besteht, hat so immer die Navigation als Artikel, denn
Menge ist keine Richtigkeit. `:display read` bringt die ganze Seite zurück,
weil die Ansicht nur die Anzeige betrifft und das HTML der Seite unberührt
bleibt.

Formeln werden in den Textansichten zu LaTeX (`$\sqrt{\frac{1}{2}}$` statt
`σ2=9+1+8`), weil eine Formel als Zeichenkette keine Formel mehr ist. Eine
Tabelle, die breiter ist als das Fenster, wird senkrecht gesetzt, ein Feld je
Zeile mit dem Spaltennamen davor.

## Formulare

Textfelder, Passwortfelder, Kästchen, Auswahlknöpfe, Auswahllisten und Knöpfe
werden gelesen und ausgefüllt; Enter auf einem Feld fragt den Wert ab und sendet
das Formular. Eine Auswahlliste fragt den Text der Wahl, eine Mehrfachauswahl
fragt Zahlen mit Komma (`1,3`) und zeigt danach alle gewählten Werte in der
Zeile. Ein Dateifeld fragt einen Pfad auf diesem Rechner und schickt die Datei
als multipart mit.

## Scans lesen

Ein Scan, also ein Bild oder ein PDF ohne Textschicht, wird gelesen wie eine
Seite. Die OCR-Modelle holt einmalig

    st --fetch-ocr-models

Sie liegen im Profil und werden beim Holen geprüft, zusammen rund 31 MB; die
Schriftsammlung für Dokumente (17,8 MB) kommt beim ersten Dokument mit Schrift
dazu. Danach
liest der Browser ein Bild als Eingabe, und `T` (oder `:readImage`) liest den
Text im Bild unter dem Cursor; bei einem Scan mit mehreren Seiten liest `r` die
nächsten. Gelesene Seiten bleiben im Cache, ein zweiter Besuch kostet nichts
(`--ocr-cache=false` schaltet das ab).

Aus einem Scan ein durchsuchbares PDF machen:

    stocr scan.png scan.pdf
    stocr --dpi 300 --pages 1-5 scan.pdf teil.pdf
    stocr --visible scan.png pruefen.pdf     # Text sichtbar, zur Kontrolle

Die Textschicht liegt unsichtbar über dem Bild, mit eingebetteter Schrift und
ToUnicode; `pdftotext` findet sie. Ohne Modelle bricht das Programm mit einer
klaren Meldung ab, statt ein leeres PDF zu schreiben.

## Dokumente schreiben und umwandeln

Im Browser sichern `:savePdf`, `:saveDocx`, `:saveEpub` und `:saveHtml` die
Seite. Dieselben Wege gibt es als Befehl für Dateien auf der Platte:

    st any2html [-o datei] dokument      PDF, EPUB, DOCX, RTF, Markdown, HTML -> HTML
    st any2pdf  [-o datei] [--ua] [--bare] [--tag=false] [--lang xx] dokument
    st any2md   [-o datei] dokument      dieselben Eingaben -> Markdown

Das Eingabeformat wird an den Bytes erkannt, der Name ist nur ein Hinweis: eine
Datei `buch.epub`, die in Wahrheit ein PDF ist, wird als PDF gelesen. Für
Formate, die suntoad selbst nicht liest (ODT, DOC, LaTeX, Org, CSV), springt
pandoc ein, wenn es installiert ist; `st --pandoc` sagt, was gefunden wurde,
`--no-pandoc` schaltet es ab.

Das getaggte PDF direkt aus HTML:

    html2pdf --file testdata/probe.html --out probe.pdf
    html2pdf --file testdata/probe.html --out leer.pdf --tag=false

Die Sprache für /Lang kommt aus dem `lang`-Attribut, sonst aus einem `<meta>`,
sonst aus `Content-Language` der Antwort, sonst aus `--lang <tag>` (das auch als
Accept-Language mitgeht). Ist keine bekannt, wird PDF/UA nicht behauptet, und
die CLI sagt warum. Eine Seite aus dem Netz baut `--url <adresse>`; dann holt die
Engine Skripte und Bilder selbst über http, was von einer Datei aus nicht geht
(siehe `docs/messungen.md`, suntoad-0u7). `--tag=false` ist die Gegenprobe:
dasselbe Dokument ohne Strukturbaum.

Formulare: eine Seite mit Eingabefeldern ergibt ein ausfüllbares PDF. Die Felder
stehen als /AcroForm im Dokument, mit Namen, Label und Wert, und jedes Feld
zeichnet sich selbst (`/AP`): den Wert als Text in einer eingebetteten Schrift,
ein Kästchen mit Häkchen in beiden Zuständen. Damit besteht die Formularseite
PDF/UA-1 (`scripts/verify-ua.sh`). Die CLI meldet `controls=` (Felder auf der
Seite) und `fields=` (davon im PDF geschrieben; Submit-Knöpfe zählen nicht mit).

## Der zweite Renderer: Obscura über CDP

suntoad hat zwei Wege zu einer Seite. Vorgabe ist die eigene Engine: sie holt
die Seite, setzt sie selbst und braucht keinen Browser. Auf Anfrage liest ein
echter Browser die Seite (`--cdp` auf der Kommandozeile, `:cdp` im Bildschirm);
das braucht Obscura (oder Chrome) auf einem CDP-Endpunkt und wird nicht von
selbst gestartet, wenn dort schon etwas läuft:

    st --cdp https://todomvc.com/examples/react/     # Seite mit JavaScript
    st --cdp --pdf seite.pdf <adresse>               # dasselbe als getaggtes PDF

Der CDP-Weg liest das lebende DOM, nachdem die Skripte gelaufen sind; deshalb
ist er der einzige, der eine React-Seite vollständig zeigt. Zugleich ist er die
Gegenkontrolle für die Dokumentausgabe: `--pdf` baut in beiden Wegen dasselbe
PDF (Vergleich in `docs/messungen.md`).

Geschwindigkeit, gemessen 2026-12-01 (100 Spalten, Obscura schon gestartet):

    example.com         Engine 0,3 s     CDP 1,2 s
    Wikipedia           Engine 3,1 s     CDP 3,6 s
    earthsky.org        Engine 19,6 s    CDP 6,7 s

Leichte Seiten liest die Engine schneller. Volle Seiten gewinnt der Browser,
weil er schon gerendert hat und nur noch das DOM gelesen wird.

## Gespeicherte Gespräche

Der Browser zeigt Unterhaltungen aus Agent-Werkzeugen an, die ihre Sitzungen
speichern (hermes, claude, lait):

    st --ai hermes              # was da ist
    st --ai claude:<id>         # eine bestimmte Sitzung

Im Bildschirm zeigt `:sessions` die Liste, `:live hermes` beginnt ein neues
Gespräch in einem eigenen Puffer, und `:continue` hängt sich an das Gespräch im
aktuellen Puffer. `:` ist dabei immer die Befehlszeile, auch im Gespräch. Eine
Nachricht schreibst du als Kommentar in die Antwort (i oder o auf dem Block) oder
mit `:msg <text>`; `:focus` blendet alles außer dem Gespräch aus.

## Profile

Cookies, Verlauf und Seitenspeicher liegen im Profil, dort wo das System
Anwendungsdaten erwartet:

    Linux .... $XDG_STATE_HOME/suntoad/<name>/, sonst ~/.local/state/suntoad/<name>/
    macOS .... ~/Library/Application Support/suntoad/<name>/
    Windows .. %LOCALAPPDATA%\suntoad\<name>\

`SUNTOAD_STATE_HOME` überschreibt den Ort auf jedem System. Im Profil liegen
drei Dateien: `cookies.json`, `history.json` und `storage.json` mit dem
localStorage je Origin. Cookies gehen über den Jar der Sitzung; den Speicher der
Seiten liest der Browser nach dem Laden aus und schreibt ihn beim nächsten
Aufruf als Skript an den Anfang der Seite, weil die Engine ihn nur innerhalb
eines Dokuments hält.

## Voraussetzungen

- Go 1.27.4. Steht die installierte Toolchain darunter, lädt `GOTOOLCHAIN=auto`
  sie beim ersten Bau nach.
- Für die Prüfungen eines PDF: pdfinfo, pdftotext und pdffonts aus poppler,
  qpdf, und veraPDF per podman (`scripts/verify-ua.sh`).
- Für Scans: die OCR-Modelle aus `st --fetch-ocr-models`.
- Für Fremdformate: pandoc, wenn es sie lesen soll. Ohne pandoc bleiben ODT,
  DOC, LaTeX, Org und CSV außen vor; alles andere liest suntoad selbst.
- Gebaut und geprüft ist Linux/amd64; der Windows-Build läuft ebenfalls durch
  (GOOS=windows). macOS ist im Code bedacht, aber nicht geprüft.

## Bauen und prüfen

    git clone https://github.com/gurucoyote/suntoad
    cd suntoad
    go mod download
    scripts/apply-pdfkit-patch.sh
    export GOTOOLCHAIN=auto
    go build ./...
    go test ./...
    go vet ./...

`scripts/build.sh` macht dasselbe für die drei Binaries in das Wurzelverzeichnis
und ruft den Patch selbst auf; `scripts/install.sh` legt sie in den PATH.

Der Patch ist nötig, weil die Formularfelder Zugang zum Objektmodell von pdfkit
brauchen (`pdfkit.NewRawDict`, suntoad-54q, `docs/design/pdf-forms.md`). Er liegt
in `docs/design/patches/` und wird auf den Modul-Cache angewendet, nicht auf eine
Kopie im Repo; die NOTICE nennt die Änderung. Fehlt er, sagt der Übersetzer
`undefined: pdfkit.NewRawDict`.

Textschicht prüfen (Zeilen, Blöcke, Überschriften, Links, Seitenschnitte):

    go test ./textlayer/ -v

## Prüfen, dass das PDF wirklich getaggt ist

Ob die Behauptung PDF/UA stimmt, prüft veraPDF, ohne Java, als Container:

    podman pull ghcr.io/verapdf/cli:latest
    scripts/verify-ua.sh          # baut Probe und Figur, prüft beide mit ua1

Probe, Figur und testdata/headings.html bestehen. Auf echten Seiten fällt der
Anspruch an der Überschriftenfolge (Regel 7.4.2-1), solange man sie nicht
umbenennt; dafür gibt es `--normalize-headings`. Sprachangaben wie `lang="de_DE"`
sind ebenfalls kein gültiges Language-Tag (Regel 7.2-29); `--normalize-lang`
schreibt sie als `de-DE`. Beides zusammen lässt eine echte Wikipedia-Seite
durch die Prüfung kommen:

    html2pdf --file seite.html --out seite.pdf --ua --normalize-lang --normalize-headings

Ohne `--normalize-headings` bleibt das PDF bei der Gliederung der Seite, so wie
sie geschrieben ist. PDF/UA ist eine Option und nicht der Standard.

Ohne veraPDF, mit den Werkzeugen von poppler und qpdf:

    pdfinfo probe.pdf                         # Title, "Tagged: yes"
    pdftotext probe.pdf -                     # Text vorhanden
    pdffonts probe.pdf                        # eingebettet, uni=yes
    qpdf --qdf --object-streams=disable probe.pdf out.pdf
    grep -ao "/S /[A-Za-z0-9]*" out.pdf | sort | uniq -c
    grep -a "/Lang\|/Title\|/DisplayDocTitle" out.pdf
    grep -a "/Subtype /Link\|/OBJR\|/Contents" out.pdf   # Link klickbar

## Grenzen

- Der Ein-Wort-Umbruch: die Engine ignoriert `unicode-range` in `@font-face`.
  Dokumentiert, nicht behoben (`docs/design/engine-linewrap.md`).
- Die Leseansicht der Engine verliert japanischen Text (suntoad-h9u); der
  CDP-Weg zeigt ihn.
- PDF/UA ist nur so weit belegt, wie veraPDF zustimmt. Formularfelder fehlen in
  der Textschicht.
- Ein Absatz über eine Seitengrenze steht als zwei P-Elemente im Baum.
- Die Artikelansicht urteilt über Menge, nicht über Richtigkeit.
- OCR braucht die Modelle, und die Güte an echten Scans ist nur historisch
  gemessen; die Testbilder dafür sind aus dem Repo entfernt.
- Der CDP-Weg braucht Obscura oder Chrome auf einem Endpunkt.
- Notizen: Das Apple-IMAP-Format, die Konfliktsperre und die Schreibbefehle
  sind mit Fixtures und einem Fake-Server getestet; die Anzeige und
  Bearbeitung in Apple Notes auf dem iPhone ist noch nicht abgenommen.

## Was das Projekt nicht ist

Kein Fork von go-webengine. Die Engine ist eine Abhängigkeit wie jede andere,
in `go.mod` auf eine Version gepinnt (v0.49.1); unsere Arbeit liegt in diesem
Repo, ein Fremd-Baum daneben ist nicht nötig.

## Lizenz

BSD-3-Clause, siehe LICENSE. Die Abhängigkeiten stehen unter eigenen Lizenzen
(Engine und PDF-Bibliothek BSD-3-Clause, goldmark MIT); NOTICE nennt die
Pflichten, AGENTS.md die Prüfung vor jeder neuen Abhängigkeit.
