# UI-Ausbau: vannevar-Funktionen nach st

Status: entschieden 2026-11-25 (Martin), Umsetzung läuft. Epic `suntoad-5ah`.
Gebaut: `.1` (Eingabezeile), `.2` (keymap-Dispatcher ohne Zählpräfixe).

## Die Entscheidung

Martins Worte am 2026-11-25, 20:28:

- alles aus vannevar nach suntoad, was suntoad nicht schon besser hat
- auch den Editor
- als Stufe danach schauen, ob die Leser/Schreiber-Schicht von der UI-Schicht
  entkoppelt werden kann; die Ersetzung der eigenen Engine durch eine
  CDP-Anbindung (Chrome/Obscura) ist genau dieser Fall

Die Richtung ist damit vannevar -> st. Der frühere Gedanke, `nav/` nach
vannevar zu tragen, ist damit erledigt: vannevar ist die Quelle, nicht das Ziel.

## Was nicht übernommen wird, und warum

| vannevar | Warum nicht |
| --- | --- |
| `loader` (pandoc, pdftotext) | suntoad liest PDF (Strukturbaum, sonst OCR), EPUB, DOCX, RTF und MD in reinem Go; Format an den Bytes entschieden (`internal/docread`). Externe Programme wären ein Rückschritt. |
| `viewer.ExtractURL`, `findFilePath` (Ziel aus der Zeile raten) | suntoad hat echte Links mit Spalte und Ziel aus der Textschicht. Raten war die Notlösung, die suntoad ersetzt hat. |
| Verlauf nach Adresse mit Neuladen | suntoad hält die Seiten selbst. Eine Antwort auf ein POST existiert unter ihrer Adresse nicht; Neuladen würde das Formular erneut abschicken. |
| `bufferKindStdin` als eigener Weg | offen: ob `st -` von stdin lesen soll, ist nicht entschieden und nicht geticktet. |

Alles andere kommt. Der Editor zuerst dann, wenn die Rohzeilen-Schicht steht
(`suntoad-5ah.7`): vannevars Editor bearbeitet `Document`-Rohzeilen, suntoad
hat heute nur HTML-Quelltext und ausgelegte Zeilen.

## Reihenfolge (Tickets)

1. `suntoad-5ah.1` Eingabezeile und Prompt (Verlauf, Vervollständigung, Ctrl-W)
2. `suntoad-5ah.2` keymap-Dispatcher (Sequenzen, Esc setzt zurück; Zählpräfixe offen, siehe unten)
3. `suntoad-5ah.3` shell-Kapselung, Ctrl-Z-Suspend, Statusmeldungsliste `:sl`
4. `suntoad-5ah.4` Puffer (mehrere Dokumente, `:ls`, `:b`, Shift-Enter)
5. `suntoad-5ah.5` Listenansichten: Öffnen-Dialog, `:fzopen`
6. `suntoad-5ah.6` Suche: Regex, Fuzzy, Suchverlauf, Filteransicht `:fv`
7. `suntoad-5ah.7` Rohzeilen-Dokument für lokale Dateien (Voraussetzung Editor)
8. `suntoad-5ah.8` Editor: Edit-Modus, Undo/Redo, `:w`, `:new`
9. `suntoad-5ah.9` Auswahl und Yank/Register
10. `suntoad-5ah.10` Abnahme: Funktionsliste unten gegen `st`
11. `suntoad-5ah.11` Entscheidung: vannevar stilllegen oder als Betrachter behalten
12. `suntoad-dsj` Stufe 2: Leser/Schreiber von der UI trennen (Entwurf, nach der Abnahme)

## Zwei Dinge, die suntoad besser macht und die bleiben

- Resize legt die Seite neu aus (`reflow` -> `Relayout`). vannevar rendert bei
  Resize nur neu und behält die beim Start gesetzte Umbruchbreite.
- Der Prompt bricht mit Ctrl-C ab. vannevar tippt dort ein `c` ein, weil
  `input.FromTcell` Ctrl-C als Rune mit ModCtrl liefert und der Prompt nur
  Ctrl-W kennt. Übernommen wird das Verhalten von suntoad.

## Sichtbare Zeile und gespeicherte Zeile (Martins Hinweis, 2026-11-25 20:35)

vannevar trennt im Betrachter zwei Dinge, die in suntoad heute halb zusammenfallen:

- die Zeile im Speicher: `viewer.Document.RawLines`, `[][]rune`. Das ist der
  Satz, aus dem `:w` die Datei schreibt, samt Link-Ziel im Text.
- die sichtbare Zeile: `FormatLines` trennt Link-Segmente ab und bricht an der
  Terminalbreite um. Das ist, was auf dem Schirm steht und was Suche und Cursor
  zählen.

suntoad hat den zweiten Teil sauber: `browser.Line` trägt `Text` (angezeigt) und
daneben `Links` mit `Col` und `Href` - das Ziel wird nicht gezeigt, bleibt aber
an der Zeile -, dazu `Heading`, `Field`, `ListStart`, `Image`. Was fehlt, ist
die Quellzeile: der HTML- oder Markdown-Satz, aus dem die Zeile entstand.

Folgen für den Ausbau:

- `.7` muss beide Ebenen liefern: Quellzeile (schreibbar) und Anzeigezeile
  (lesbar), mit einer Zuordnung Zeile -> Quellzeile, die Umbrüche übersteht.
- `.8` schreibt die Quellzeile, nie die Anzeigezeile. Sonst geht beim `:w` jedes
  Link-Ziel verloren, das nie auf dem Schirm stand.
- `.6` (Filteransicht) sucht in der Quellzeile und zeigt die Treffer in der
  Anzeige - dieselbe Zuordnung.
- `.9` kopiert die Anzeigezeile, also das, was der Leser hört, nicht die Quelle.

## Ziffern: Stufen, nicht Zähler (Martins Entscheidung, 2026-11-25 20:46)

In der Lesensicht bleiben 1 bis 6 die Überschriftstufen. Zähler wären dort
ohnehin fast nur für j, Tab und b zu gebrauchen, und dafür liest man nicht
ab: h, l, e, Tab und die Stufen springen nach Struktur, die Statuszeile nennt
ohnehin "7/23".

Zähler kommen deshalb nur dort, wo die Ziffern frei sind: im Bearbeiten-Modus
(`.8`). Dort sind Überschriftensprünge sinnlos, also schaltet der Wechsel dorthin
`SetCountDigits` ein (3dd, d2w), und der Wechsel zurück wieder aus. Nichts von
der Lesetasten-Belegung geht dabei verloren.

## Rohzeile und Anzeigezeile (gebaut in .7)

`browser.Source` haelt die Zeilen einer Text- oder Markdown-Datei so, wie die
Datei sie hat: `Lines` ohne Zeilenende, `Ends` mit dem Zeilenende jeder Zeile
(`\n`, `\r\n` oder nichts am Dateiende). `Source.Bytes()` gibt genau die Bytes
der Datei zurueck, ohne Normalisierung - auch bei gemischten Zeilenenden.
`Source.View(cols)` legt sie fuer den Schirm aus und liefert zu jeder
Anzeigezeile die Quellzeile; Umbrechen passiert nur dort. Tabs stehen auf dem
Schirm als vier Leerzeichen, in der Quelle bleiben sie Tabs.

Taste R (`:raw`) zeigt diese Ansicht, R oder B geht zurueck zur Leseansicht. Ein
Resize legt die Ansicht neu aus und haelt die Quellzeile unter dem Cursor. Die
Rohzeilen haengen an der Seite, also behaelt ein Pufferwechsel sie.

Bearbeitbar sind nur Text- und Markdown-Dateien (`browser.EditableName`); PDF,
DOCX und EPUB sagen "read only". `:w` schreibt erst der Editor (.8).

## Sucharten und Tasten (Entscheidung 2026-11-25, .6)

Die Tasten sind belegt, deshalb ausdruecklich: `/` und `?` suchen woertlich
wie bisher, Backslash und Pipe suchen als regulaerer Ausdruck vorwaerts und rueckwaerts,
die Fuzzy-Suche haengt am Befehl `:fzs <wort>` (hart aufeinanderfolgende Buchstaben
im Text, ohne Ruecksicht auf Gross/Klein). n und N wiederholen die letzte Suche in
ihrer Art.

Die Filteransicht `:fv [wort]` zeigt nur Trefferzeilen mit drei Zeilen Kontext
(Martins Vorgabe 2026-11-25 23:02). Der Kontext laesst sich waehrend der Ansicht
mit `+` und `-` aendern und mit `:fc <n>` setzen; er gilt fuer die naechste
Ansicht. `:fvr` und `:fvf` filtern nach Regex bzw. fuzzy. Eine Suche IN der
Filteransicht laeuft immer auf dem Quelldokument, nie auf dem Gefilterten -
sonst faende sie nur, was schon zu sehen ist.

## Was aus .3 nicht kam: die shell-Kapselung

vannevars `internal/ui/shell` (408 Zeilen) fuehrt den Ereignis-Loop und die
Tastenverteilung zusammen: Prompt-Handling, Edit-Modus, Esc, dann die Tabelle,
dann der eigene Rest-Switch. In suntoad liegt die Verteilung seit `.2` in
`cmd/st/keys.go` (keymap), der Prompt in `internal/ui/prompt`, und der Loop in
`cmd/st/main.go` ist rund 40 Zeilen.

Ein Uebernehmen der shell haette die Verteilung wieder aus der keymap
herausgezogen und suntoads Eigenheiten gekostet: `pump` als einziger Leser,
Abbruch von Holen und Satz mit q, Fortschrittszeile waehrend des Ladens,
Relayout bei Resize. Diese vier sind aelter und besser als vannevars Loop, der
waehrend des Ladens keine Taste liest.

Deshalb: Loop bleibt in cmd/st, kein shell-Paket. Gebaut wurden die zwei
fehlenden Bedienungen selbst (Ctrl-Z, `:sl`) plus `:s`.

## Funktionsliste für die Abnahme (suntoad-5ah.10)

Spalte "st" bleibt leer, bis das Abnahme-Ticket sie füllt. "Ort" ist die Datei
in /root/vannevar, aus der das Verhalten stammt.

Bewegung und Lesen

| Funktion | Ort | st | Ticket |
| --- | --- | --- | --- |
| h/j/k/l, Pfeile, Ctrl-N/Ctrl-P | keymap/, cmd/st/keys.go | gebaut | .2 |
| Zählpräfixe (3j, d2d) | keymap.SetCountDigits | nur im Edit-Modus, ab .8 | .8 |
| Leertaste/b, Bild auf/ab | shell/shell.go | vorhanden | - |
| 0/^/$ Zeilenanfang/-ende (nur im Editor) | editor.go | gebaut (0 und $) | .8 |
| gg/G | run/keys.go | vorhanden | - |
| f/t Zeichensprung | run/keys.go | offen | .2 |
| Auswahl V (Zeilen) / v (Zeichen, nur Editor), yank y, p | viewer, run.go | gebaut | .9 |
| Statuszeile mit Auswahl | viewer.SelectionStatus | gebaut | .9 |

Suche

| Funktion | Ort | st | Ticket |
| --- | --- | --- | --- |
| / wörtlich, n/N in der letzten Suchart | shell, run/search_handlers.go | vorhanden | - |
| Regex-Suche mit (?i) | viewer.SearchRegex | gebaut (Tasten Backslash und Pipe) | .6 |
| Fuzzy-Suche (fz/fZ) | viewer.SearchFuzzy | gebaut (:fzs) | .6 |
| Eingabezeile mit Verlauf, Tab-Vervollständigung, Ctrl-W, Cursor | prompt, input, wordbreak | gebaut | .1 |
| Suchverlauf im Prompt (Up/Down) | prompt, searchHistory | gebaut | .1 |
| Filteransicht :fv, Suche im Quelldokument | run/filtered_view.go | gebaut (3 Zeilen Kontext, +/-, :fc) | .6 |
| :s Zeilennummer, :sl Statusmeldungen | run/run.go, status_view.go | gebaut | .3 |

Dokumente

| Funktion | Ort | st | Ticket |
| --- | --- | --- | --- |
| mehrere Dokumente, :ls | run/buffers.go | gebaut | .4 |
| :b/:bn/:bp | run/buffer_switch.go | gebaut | .4 |
| Shift-Enter: Link in neuem Puffer | run.go openShiftNewBuffer | gebaut, Ersatz :onew | .4 |
| Cursorzeile je Puffer | buffers.go | gebaut | .4 |
| Datei auf Platte geändert -> melden | buffers.fileChanged | gebaut | .4 |
| Öffnen-Dialog (Dateibaum) | run/open_view.go | gebaut | .5 |
| Fuzzy-Öffnen über den Baum | run/fzopen.go | gebaut | .5 |
| Verlauf als Liste, Cursorzeile | run/showHistory | teilweise (v) | - |
| Esc verwirft Sequenzen, schliesst Dialoge | shell, handleEscape | gebaut | .2/.5 |
| Ctrl-Z suspendieren | run/suspendApp | gebaut | .3 |

Editor und Schreiben

| Funktion | Ort | st | Ticket |
| --- | --- | --- | --- |
| Rohzeilen als Dokument | viewer.Document | gebaut (browser.Source, Taste R) | .7 |
| Edit-Modus i/a/A/I, Esc | run/run_edit.go | gebaut | .8 |
| o/O/x/X, dd, dw/diw/daw | run/keys.go | gebaut (dd fragt vorher) | .8 |
| Undo u, Redo Ctrl-R | editor.go | gebaut | .8 |
| :w, :w >>, :w !cmd, :new | run.writeCommand | gebaut | .8 |
| Dirty-Merker, nur volles :w löscht ihn, Wechsel blockiert | buffers.go | gebaut | .8 |
| :edit/:e | run/run.go | offen | - |

## Der Editor (gebaut in .8)

`internal/editor` ist vannevars `run/editor.go`, uebernommen als eigenes Paket:
nur Zeilenbearbeitung, keine UI. `editor.New(lines)` nimmt die Rohzeilen,
`Lines()` gibt sie zurueck, der Cursor ist (Zeile, Spalte), Undo und Redo sind
Schnappschuesse mit Grenze.

In `cmd/st` haelt `a.edit` eine Sitzung: den Editor, den Textstand beim letzten
Lesen oder Schreiben, den Einfuege-Modus und die Zeilenenden (`eol`, `final`).
Tasten im Bild: `i` `a` `A` `I` oeffnen das Einfuegen, `o`/`O` legen eine Zeile
an und oeffnen es, `x`/`X`/`dd`/`dw`/`diw`/`daw` aendern, `u` und Ctrl-R nehmen
zurueck und wieder her, `:w` schreibt. Erst Esc beendet das Einfuegen; ein
zweites Esc auf einem geaenderten Puffer warnt, ein drittes verwirft die
Aenderungen. Wer waehrend ungeschriebener Aenderungen den Puffer wechselt oder
eine Seite laedt, wird gestoppt statt still zu verlieren.

Zaehlpraefixe sind NUR im Edit-Modus an (`keymap.SetCountDigits`); `3dd` und
`d2w` gehen so, ohne die Ueberschriftenstufen der Lesesicht zu belegen.

`:w` schreibt die Zeilen mit ihren eigenen Zeilenenden zurueck (byte-gleich,
siehe .7); `:w datei` schreibt eine Kopie und bindet den Puffer an die Datei,
`:w >>datei` haengt an, `:w !befehl` gibt den Puffer an eine Shell. Das letzte
ist bewusst und steht so in der Hilfe: es fuehrt einen Befehl aus.

Was .8 nicht bringt: Register und `y`/`p` (Ticket .9), eine visuelle Auswahl,
`f`/`t`, `:edit`. `dw`, `diw` und `daw` loeschen alle das Wort links vom Cursor,
mit dem Leerzeichen davor.

## Auswahl und Register (gebaut in .9)

`V` waehlt ganze Zeilen (in Lesesicht und Editor), `v` waehlt zeichenweise im
Editor; in der Lesesicht bleibt `v` der Verlauf, weil das seit .1 so belegt
ist - eine bewusste Abweichung von vim, im Entwurf und in `.9` festgehalten.
Die Statuszeile zeigt `VISUAL LINE 3-5` bzw. `VISUAL 3:1-4:9`, auch wenn eine
Meldung ansteht.

`y` legt die Auswahl in das unbenannte Register (und in `a` bis `z`, wenn ein
Buchstabe folgt); ohne Auswahl sagt es das. `p` setzt das Register an den
Cursor - im Editor, sonst sagt es, dass es nur dort einsetzt. `:y [a-z] datei`
schreibt die Auswahl in eine Datei, `:pa [a-z] datei` haengt ein Register an
eine Datei (`:p` ist in st die vorige Seite).

Dabei gefunden und behoben: vannevars `InsertNewline` verschmolz den rechten
Teil einer geteilten Zeile mit der naechsten und loeschte damit einen
Zeilenumbruch; jetzt wird eine echte Zeile eingefuegt. Der Cursor des Editors
wird beim Wechsel ins Einfuegen vom Bild uebernommen, damit `i` nach einer
Bewegung dort schreibt, wo der Cursor steht.

## Stufe 2 (nicht Teil des Epics)

Ticket `suntoad-dsj`, verwandt mit Epic `suntoad-6ao`.

Der Gedanke: die UI-Schicht (viewer, nav, shell, prompt, keymap, cmd/st) soll
nur noch Seiten kennen, die Zeilen, Sprungindex, Links, Felder und einen
Relayout-Rückruf liefern. Alles, was ein Dokument liest oder schreibt
(`internal/docread`, die Leser, `pdfdoc`, `docx`, `epub`, heute `browser` als
Engine-Fassung), liegt dahinter.

Der Beweisfall ist bereits benannt: `suntoad-6ao` will den Renderer
austauschbar machen, `6ao.5` schneidet die Naht, `6ao.6` baut den CDP-Client.
Passt ein CDP-Renderer hinter die Naht, ohne dass viewer/nav/shell angefasst
werden, ist die Trennung belegt. Umgekehrt sagt der CDP-Fall, was die Naht
tragen muss: Settle vor dem Lesen, Refs entwerten, wenn sich das DOM ändert.

Nichts davon ist gebaut, und es wird erst geschnitten, wenn die UI ruhig ist
(also nach der Abnahme des Epics).
