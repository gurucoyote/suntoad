# suntoad

Ein terminal-basierter Browser auf einer eigenen, in Go geschriebenen
Web-Engine. Ziel ist ein Browser, den ein Screenreader-Nutzer wirklich
bedienen kann: Text zuerst, Tasten wie bei w3m oder lynx, und genug Können
für echte Seiten, nicht nur für eine Beispielseite.

Bis zum 22.11.2026 hieß das Projekt joshua; der Name kam aus WarGames (1983):
der Rechner heißt WOPR, Joshua ist der Name, den Falken ihm gab. Alte
Commit-Texte tragen ihn noch, der Code nicht mehr.

## Stand

Das Projekt ist am 2026-11-19 aus dem Startpad gezogen. Fertig ist das erste
nutzbare Artefakt: `cmd/html2pdf` schreibt ein getaggtes PDF aus HTML, seit
dem 2026-11-19 auch mehrseitig; die Schnitte fallen zwischen Zeilen, nie
innerhalb einer. Die Textschicht `textlayer` steht ebenfalls: sie liest aus
dem Paint-Strom eines fertigen Layouts die Zeilen in Lesereihenfolge, die
Blöcke mit Rolle und Überschriftsebene, die Links mit Ziel und die Kandidaten
für Seitenumbrüche. Der Browser ist seit dem 2026-11-19 benutzbar: `cmd/st`
holt eine Seite, legt sie auf die Terminalbreite aus und zeigt den Text, mit
Links zum Folgen und Verlauf zurück.

- Erster Artefakt, gemessen: siehe `docs/messungen.md`.
- Vier Ansichten (`read`, `md`, `html`, `article`) und ein zweiter Renderer
  (Obscura über CDP, auf Anfrage): siehe unten.
- Dokumente bauen alle Wege über eine Naht (`internal/doc`, `internal/docout`):
  `docs/design/ui-schichten.md`.
- Plan und Stufen für das getaggte PDF: `docs/design/tagged-pdf.md`.
- Ziel, Aufbau und Grenzen des Browsers: `docs/design/terminal-browser.md`.
- Wo es weitergeht: `HANDOFF.md`, Tickets im Repo (bd, Prefix `suntoad`).

## Der Browser

    go run ./cmd/st https://de.wikipedia.org/wiki/Terminalemulator
    go run ./cmd/st --profile arbeit https://beispiel.de/   # eigenes Profil

Markdown-Dateien liest der Browser wie eine Webseite: `st README.md`.
Überschriften, Listen und Links funktionieren mit denselben Tasten, auch ein
Verweis auf eine andere `.md`-Datei lässt sich mit Enter öffnen. Das
YAML-Frontmatter fällt weg, `lang: de` wandert ins Dokument, und die
Sprungmarken behalten Umlaute (`#erste-überschrift`).

Befehle nach einem Doppelpunkt:

    :open <adresse>    oder einfach :<adresse> - eine Seite laden
    :reload            die Seite neu laden (auch r)
    :prev [n], :next [n]   n Seiten zurück oder vor (Vorgabe 1)
    :removeHistory     den Verlauf ganz löschen (auch rh)
    :saveHtml <datei>  den Quelltext sichern
    :savePdf <datei>   ein getaggtes PDF sichern
    :saveDocx <datei>  ein Word-Dokument sichern, mit Bildern und Schriften
    :saveEpub <datei>  ein EPUB-Buch sichern, mit Bildern, Schriften und Inhalt
    :display [name]    die Ansicht wechseln: read, md, html, article
    :help              die Liste der Befehle
    :quit              beenden

Ohne Dateinamen nehmen saveHtml, savePdf, saveDocx und saveEpub den Titel der Seite.

## Formulare

Textfelder, Passwortfelder, Kästchen, Auswahlknöpfe, Auswahllisten und Knöpfe
werden gelesen und ausgefüllt; Enter auf einem Feld fragt den Wert ab und sendet
das Formular. Eine Auswahlliste fragt den Text der Wahl, eine Mehrfachauswahl
fragt Zahlen mit Komma (`1,3`) und zeigt danach alle gewählten Werte in der
Zeile. Ein Dateifeld fragt einen Pfad auf diesem Rechner und schickt die Datei
als multipart mit.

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

Was in der Artikelansicht gilt: die Auswahl kommt aus dem Seiteninhalt (ein
Port von Mozillas Readability), und eine Notbremse gehört dazu. Bleibt weniger
als vierzig Prozent der Wörter der Seite übrig, gilt die Auswahl als Fehlgriff
und die ganze Seite bleibt stehen - der Bildschirm sagt dann, dass die
Extraktion zu wenig behalten hat ("extraction kept too little of the page"). Eine Seite, die fast nur aus
Navigation besteht, hat so immer die Navigation als "Artikel"; Menge ist keine
Richtigkeit. `:display read` bringt die ganze Seite zurück, weil die Ansicht nur
die Anzeige betrifft und das HTML der Seite unberührt bleibt.

Formeln werden in den Textansichten zu LaTeX (`$\sqrt{\frac{1}{2}}$` statt
`σ2=9+1+8`), weil eine Formel als Zeichenkette keine Formel mehr ist; eine
Tabelle, die breiter ist als das Fenster, wird senkrecht gesetzt, ein Feld je
Zeile mit dem Spaltennamen davor.

## Der zweite Renderer: Obscura über CDP

`suntoad` hat zwei Wege zu einer Seite. Vorgabe ist die eigene Engine: sie holt
die Seite, setzt sie selbst und braucht keinen Browser. Auf Anfrage liest ein
echter Browser die Seite (`--cdp` auf der Kommandozeile, `:cdp` im Bildschirm);
das braucht Obscura (oder Chrome) auf einem CDP-Endpunkt und wird nicht von
selbst gestartet, wenn etwas anderes auf dem Endpunkt läuft:

    st --cdp https://todomvc.com/examples/react/     # Seite mit JavaScript
    st --cdp --pdf seite.pdf <adresse>                # dasselbe als getaggtes PDF

Der CDP-Weg liest das lebende DOM, nachdem die Skripte gelaufen sind; deshalb
ist er der einzige, der eine React-Seite vollständig zeigt. Er ist zugleich die
Gegenkontrolle für die Dokumentausgabe: `--pdf` baut in beiden Wegen dasselbe
PDF (Vergleich in `docs/messungen.md`).

Geschwindigkeit, gemessen 2026-12-01 (100 Spalten, Obscura schon gestartet):

    example.com         Engine 0,3 s     CDP 1,2 s
    Wikipedia           Engine 3,1 s     CDP 3,6 s
    earthsky.org        Engine 19,6 s    CDP 6,7 s

Leichte Seiten: die Engine. Volle Seiten: der Browser, weil er schon gerendert
hat und nur noch das DOM gelesen wird.

Das Profil liegt dort, wo das System Anwendungsdaten erwartet:

    Linux .... $XDG_STATE_HOME/suntoad/<name>/, sonst ~/.local/state/suntoad/<name>/
    macOS .... ~/Library/Application Support/suntoad/<name>/
    Windows .. %LOCALAPPDATA%\suntoad\<name>\

`SUNTOAD_STATE_HOME` überschreibt den Ort auf jedem System. Im Profil liegen
drei Dateien: `cookies.json`, `history.json` und `storage.json` mit dem
localStorage je Origin. Cookies
gehen über den Jar der Sitzung; den Speicher der Seiten liest der Browser nach
dem Laden aus und schreibt ihn beim nächsten Aufruf als Skript an den Anfang
der Seite, weil die Engine ihn nur innerhalb eines Dokuments hält.
    go run ./cmd/st testdata/probe.html
    go run ./cmd/st --plain testdata/probe.html   # nur Text, kein Vollbild

Tasten, wie in einer NVDA-Leseansicht:

    j k, Pfeile          Zeile abwärts, aufwärts
    Leertaste, b         Seite abwärts, aufwärts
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
    S                    Formular mit den dastehenden Werten abschicken
    B, F                 zurück, vor
    /, ?                 vorwärts, rückwärts suchen
    n, N                 nächster Treffer, voriger Treffer
    q                    beendet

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

`GOTOOLCHAIN=auto` ist nötig, weil die gepinnte Engine Go 1.27.4 verlangt;
die installierte Toolchain wird beim ersten Bau nachgeladen.

Getaggtes PDF aus einer Datei:

    go run ./cmd/html2pdf --file testdata/probe.html --out /tmp/probe.pdf
    go run ./cmd/html2pdf --file testdata/probe.html --out /tmp/leer.pdf --tag=false

Die Sprache für /Lang kommt aus dem `lang`-Attribut, sonst aus einem `<meta>`,
sonst aus `Content-Language` der Antwort, sonst aus `--lang <tag>` (das auch als
Accept-Language mitgeht). Ist keine bekannt, wird PDF/UA nicht behauptet, und
die CLI sagt warum.

Eine Seite aus dem Netz baut `--url <adresse>`; dann holt die Engine Skripte und
Bilder selbst über http, was von einer Datei aus nicht geht (siehe
`docs/messungen.md`, suntoad-0u7).

`--tag=false` ist die Gegenprobe: dasselbe Dokument ohne Strukturbaum.

Formulare: eine Seite mit Eingabefeldern ergibt ein ausfüllbares PDF - die
Felder stehen als /AcroForm im Dokument, mit Namen, Label und Wert, und jedes
Feld zeichnet sich selbst (`/AP`): der Wert als Text in einer eingebetteten
Schrift, ein Kästchen mit Häkchen in beiden Zuständen. Damit besteht die
Formularseite PDF/UA-1 (`scripts/verify-ua.sh`). Die CLI
meldet `controls=` (Felder auf der Seite) und `fields=` (davon im PDF
geschrieben; Submit-Knöpfe zählen nicht mit).

Bauen: `go build ./...` setzt voraus, dass der pdfkit-Patch sitzt (suntoad-54q,
docs/design/pdf-forms.md). Nach einem frischen Modul-Cache einmal laufen lassen:

    go mod download
    scripts/apply-pdfkit-patch.sh

Der Patch liegt in `docs/design/patches/` und wird auf den Modul-Cache
angewendet, nicht auf eine Kopie im Repo (dieselbe Regel wie in akmesh).

Ohne ihn fehlt `pdfkit.NewRawDict`, und der Build sagt das beim Übersetzen.

Der Browser selbst: `st [--ua AGENT] URL` - der User-Agent ist der einzige
Schalter, den die Seite zu sehen bekommt. Im Betrieb sichert `:saveImage DATEI`
(auch `:si`) das Bild unter dem Cursor; ohne Dateinamen nimmt es den Namen aus
der Bildadresse, ein Verzeichnis als Ziel legt es dort ab.

`--ua` behauptet PDF/UA-1 (XMP-Strom mit pdfuaid:part 1) und wird ohne `--tag`
verweigert. Ob die Behauptung stimmt, sagt nicht das Programm, sondern veraPDF -
ohne Java, als Container:

    podman pull ghcr.io/verapdf/cli:latest
    scripts/verify-ua.sh          # baut Probe und Figur, prüft beide mit ua1

Probe, Figur und testdata/headings.html bestehen. Auf echten Seiten fällt der
Anspruch an der Überschriftenfolge (Regel 7.4.2-1), solange man sie nicht
umbenennt - dafür gibt es `--normalize-headings`:

    html2pdf --file seite.html --out seite.pdf --ua --normalize-headings

Ohne `--normalize-headings` bleibt das PDF bei der Gliederung der Seite, so wie sie
geschrieben ist. Sprachangaben wie `lang="de_DE"` sind ebenfalls kein gültiges
Language-Tag (Regel 7.2-29); `--normalize-lang` schreibt sie als `de-DE`.
Beides zusammen lässt eine echte Wikipedia-Seite durch die Prüfung kommen:

    html2pdf --file seite.html --out seite.pdf --ua --normalize-lang --normalize-headings

PDF/UA ist eine Option und nicht der Standard.

Textschicht prüfen (Zeilen, Blöcke, Überschriften, Links, Seitenschnitte):

    go test ./textlayer/ -v

## Prüfen, dass das PDF wirklich getaggt ist

    pdfinfo /tmp/probe.pdf                         # Title, "Tagged: yes"
    pdftotext /tmp/probe.pdf -                      # Text vorhanden
    pdffonts /tmp/probe.pdf                         # eingebettet, uni=yes
    qpdf --qdf --object-streams=disable /tmp/probe.pdf /tmp/out.pdf
    grep -ao "/S /[A-Za-z0-9]*" /tmp/out.pdf | sort | uniq -c
    grep -a "/Lang\|/Title\|/DisplayDocTitle" /tmp/out.pdf
    grep -a "/Subtype /Link\|/OBJR\|/Contents" /tmp/out.pdf   # Link klickbar

## Was das Projekt nicht ist

Kein Fork von go-webengine. Die Engine ist eine Abhängigkeit wie jede andere,
in `go.mod` auf eine Version gepinnt (v0.49.1); unsere Arbeit liegt in diesem
Repo, ein Fremd-Baum daneben ist nicht nötig.

## Lizenz

BSD-3-Clause, siehe LICENSE. Die Abhängigkeiten stehen unter eigenen Lizenzen
(Engine und PDF-Bibliothek BSD-3-Clause, goldmark MIT); vor jeder neuen
Abhängigkeit wird die Lizenz geprüft, siehe AGENTS.md.
