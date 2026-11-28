# Artikelansicht: nur der Text, ohne das Beiwerk

Stand 2026-11-27, gebaut. Martins Wunsch: "nun brauchen wir noch etwas
readability code aus dem lait projekt".

## Was es ist

Eine vierte Ansicht neben `read`, `md` und `html`:

    :display artikel        nur der Artikel, Menues und Fusszeilen fallen weg
    :display                schaltet weiter: read, md, html, artikel
    st -plain -read URL     dasselbe ohne Bildschirm

Die Ansicht ist eine Ansicht wie die anderen: sie hat eigene Zeilen, eigenen
Index, Suche und Sprungtasten arbeiten darin. `:display read` bringt die ganze
Seite zurueck, weil der Umbau nur die Anzeige betrifft und das HTML der Seite
unangetastet bleibt.

## Woher der Code kommt

Aus lait, `pkg/webfetch` (`buildHTMLResult`, Commit 79db922 "Readability auf
gerendertem Inhalt mit Notbremse"): `codeberg.org/readeck/go-readability/v2`
plus ein Sicherheitsnetz. Uebernommen ist der Ablauf, nicht der Code:

1. Readability laeuft auf dem HTML der Seite und liefert den Artikelknoten.
2. Ein Wortzaehler der ganzen Seite und einer des Ergebnisses ergeben den Anteil.
3. Bleibt weniger als 40 Prozent (lait: `readabilityMinShare = 0.4`), gilt die
   Auswahl als Fehlgriff und die ganze Seite bleibt.

Punkt 3 ist der Grund, warum das Netz eigenes Paket ist: eine misslungene
Auswahl darf eine Seite nicht auf drei Zeilen schrumpfen.

## Was das Netz nicht kann

Es misst Menge, nicht Richtigkeit. Eine Seite, die fast nur aus Navigation
besteht, hat in der Extraktion viel Text - dann ist die Navigation der
"Artikel". Gemessen an der heise.de-Startseite: das Netz greift und meldet
"extraction kept too little of the page", die Seite bleibt ganz. Eine
Nachrichtenseite mit einem langen Artikel dagegen wird sauber geschnitten.

## Messung (2026-11-27, 100 Spalten, Zeilen der Textausgabe)

    Seite                                voll    artikel
    de.wikipedia.org/wiki/Feuilleton      264       156
    vuejs.org                             168       116
    go.dev/doc/effective_go              2624      2355
    heise.de (Startseite)                1849   abgelehnt, Seite bleibt
    news.ycombinator.com                  189       186

Wikipedia verliert 41 Prozent Zeilen und beginnt mit dem Artikeltext
("aus Wikipedia, der freien Enzyklopaedie" und dann der erste Satz) statt mit
dem Menue. Hacker News aendert sich kaum - dort ist die Liste die Seite, und das
ist richtig so.

## Warum keine Defuddle-Portierung

In `/root/docs/defuddle-verstehen.md` steht die Messung vom 2026-11-10: Defuddle
(TypeScript, MIT) ist auf normalen Textseiten gleichauf mit unserer Readability-Strecke
und gewinnt bei Tabellen, Formeln und Fussnoten. Das Urteil dort war: nicht
ersetzen. Ein Go-Port von Defuddle existiert in keinem unserer Baeume; was lait
seitdem besser macht, ist das Drumherum (MathML zu LaTeX, Tabellen im
Markdown-Schreiber, Fussnoten), nicht der Extraktor.

Fuer suntoad ist davon ein Punkt offen und interessant: MathML zu LaTeX. Im
Lese-Bildschirm setzt die Engine Formeln selbst; im Markdown- und Artikelweg
zerfallen sie zu Zeichensalat. Das ist ein eigener Schritt, kein Teil dieser
Ansicht.

## Lizenz

`codeberg.org/readeck/go-readability/v2` v2.1.1 ist MIT (ein Fork von Radhi
Fadlillahs go-shiori/go-readability, der Portierung von Mozillas
Readability.js). Mit ihm kommen drei weitere MIT-Module: go-shiori/dom,
araddon/dateparse, gogs/chardet. Alle vier verlangen nur den Copyright-Hinweis,
der mit dem Modul reist; suntoad bleibt BSD-3.

## Formeln: MathML zu LaTeX (2026-11-27, nachgezogen)

Der offene Punkt aus der Defuddle-Notiz ist gebaut: `internal/mathml` ersetzt
jede `<math>`-Flaeche durch ihre LaTeX-Form, bevor gelesen wird.

- im Markdown-Weg vor der Umwandlung, weil der Schreiber kein MathML kennt
- im Artikel-Weg vor der Extraktion, weil eine Extraktion MathML als unbekanntes
  Markup wegwirft - danach ist die Formel fort
- im gelesenen Text steht sie als `$...$`; die doppelten Schraegstriche, die der
  Markdown-Schreiber vor jedes Kommando setzt, nimmt `unescapeMath` innerhalb
  der Formel wieder ab (sonst liest ein Screenreader "backslash backslash")

Beleg (Standardabweichung, Wikipedia, 100 Spalten): in der ganzen Ansicht stehen
0 LaTeX-Formeln (die Engine setzt MathML selbst als Zeichen), in der
Artikelansicht 101 Zeilen mit `\sqrt`, `\frac`, `\sigma`. Aus der Notiz ist
damit die Probe beantwortet, an der unsere alte Strecke scheiterte:

    $\sqrt{\frac{9+1+1+1+0+0+4+16}{8}}$     statt  σ2=9+1+1+1+0+0+4+168=328=4

Herkunft: lait `pkg/webfetch/mathml.go` und `rewriteMath` (Commit 79db922).
Zwei kleine Verbesserungen beim Port: `mroot` behaelt seinen Wurzelexponenten
(`\sqrt[3]{8}` statt `\sqrt{8}`), und Zahlen bleiben Zahlen (`\frac{9+1}{8}`
statt `\frac{\text{9+1}}{8}`).

## Fussnoten als Markdown-Fussnoten (2026-11-28, nachgezogen)

Punkt 3 der Defuddle-Notiz ist gebaut: `internal/footnotes` macht aus
`<sup><a href="#cite_note-1">[1]</a></sup>` ein `[^1]` im Text und aus dem
Notiz-Eintrag eine Zeile `[^1]: Text` am Ende.

- der Notiz-Eintrag verschwindet dabei aus der Seite, sonst staende der Text
  zweimal untereinander (einmal als Liste, einmal als Definition); entfernt wird
  nur ein Eintrag, der einen Rueckpfeil traegt - das ist das Merkmal einer
  Fussnotenliste
- der Markdown-Schreiber setzt vor die Klammern Schraegstriche (`\\[^1\\]`,
  weil `[` in Markdown einen Verweis beginnt); `unescapeFootnotes` nimmt sie
  wieder ab
- ein einfaches `<sup>3</sup>` ohne Verweis bleibt, wie es ist: ohne Ziel gibt es
  keine Notiz

Beleg (Feuilleton, Wikipedia, 100 Spalten, Markdown-Ansicht): fuenf Definitionen
am Ende, Marker `[^1]`, `[^2]` mitten im Text, keine Rueckpfeile.

Dazu neu: `st -plain -display read|md|html|artikel URL` - die Ansicht auch ohne
Bildschirm, damit man eine Ansicht messen kann, ohne sie zu bedienen.

## Tabellen im Markdown-Weg (2026-11-28, geprueft)

Punkt 2 der Defuddle-Notiz galt fuer KleinKais html-to-markdown ohne
Tabellen-Plugin. Unser Schreiber ist ein anderer (`internal/htmlmd` aus akmesh)
und gibt Tabellen richtig aus:

    Name | Wert
    --- | ---
    Alpha | 1
    Beta | 2

An der Wikipedia-Liste der Staaten Europas stehen bei 120 und bei 200 Spalten
je 275 Zeilen mit Zellen. Verloren geht also nichts.

Was auffaellt, ist etwas anderes: eine Tabellenzeile, die breiter ist als das
Fenster, wird umbrochen, und die Fortsetzungszeile beginnt mit " | ". Aus einer
Kopfzeile mit sieben Spalten werden so mehrere Zeilen, die wie eigene Zellen
aussehen:

     | Amtssprache
     | Regional- und Minderheitensprache
     | Hauptstadt

Das ist kein Fehler des Schreibers, sondern des Umbruchs danach. Eine Loesung
ist eine Entscheidung: eine breite Zeile ungebrochen lassen (dann schneidet der
Bildschirm sie ab, und ein Screenreader bekommt den Rest nicht) oder je Zeile
ein Feld pro Zeile setzen, also senkrecht statt nebeneinander. Die zweite Form
liest sich in einem schmalen Fenster besser und verliert den Zusammenhang der
Zeile. Ticket suntoad-9tq; die Entscheidung liegt bei Martin.

## Breite Tabellen: senkrecht, mit Feldnamen (2026-11-28, gebaut)

Entscheidung Martins: die senkrechte Form. Eine Tabelle, deren Zeile breiter ist
als das Fenster, wird zu Blocks umgesetzt - je Zeile ein Block, je Feld eine
Zeile mit dem Spaltennamen davor:

    40 Spalten, testdata/wide-table.html:

    Staat: Albanien
    Amtssprache: Albanisch
    Hauptstadt: Tirana
    Einwohner: 2.930.187

    Staat: Andorra
    ...

Was dabei gilt:

- eine Tabelle, die passt, bleibt eine Tabelle ("Staat | Amtssprache | ..."),
  weil das Raster die kuerzere Form ist, wenn Platz da ist
- die Umsetzung passiert im Markdown-Weg im DOM, nicht im Markdown-Text: eine
  Zelle kann einen Zeilenumbruch enthalten, dann hat der umgewandelte Text keine
  Zeile je Tabellenzeile mehr und ein Schnitt an "|" schnitte durch Zellen
- im CDP-Weg macht `setTablesUpright` dasselbe auf den fertigen Zeilen; dort
  heisst die Kopfzeile "TH" statt "TR", damit die Namen bekannt sind
- im Markdown-Weg wird nur eine regelmaessige Tabelle umgesetzt: eine Kopfzeile,
  keine verbundenen Zellen, gleich viele Zellen in jeder Zeile. Wikipedias
  Staatenliste hat rowspan und colspan - dort stehen die Werte sonst unter dem
  falschen Namen, und ein falscher Name ist schlimmer als keiner. Solche
  Tabellen bleiben Raster, ihre Fortsetzungszeilen bekommen vier Leerzeichen
  Einzug, damit sie nicht wie eigene Zeilen aussehen
