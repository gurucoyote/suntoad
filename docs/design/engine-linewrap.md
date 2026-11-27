# Engine: Absatz wird wortweise umbrochen (Bericht fuer upstream)

**Entscheidung vom 2026-11-25: wir fixen das vorerst nicht.** Der Fehler wird
benannt und dokumentiert, nicht im Browser umgangen - eine Notloesung koennte
eine Navigationsliste aus einwortigen Links zu einem Satz zusammenziehen. Die
Abnahme bleibt die Messung; wenn upstream liefert, wird der Pin nachgezogen und
dieselbe Seite erneut gezaehlt. Tickets: `suntoad-c2u` (Ursache und Bericht),
`suntoad-cp4` (Wirkung beim Leser).

Stand 2026-11-25. Der Fehler ist bei uns aufgefallen (suntoad-cp4) und wird
hier so beschrieben, dass er ohne unseren Code nachvollzogen und gemeldet
werden kann. Er ist nicht unser Zeilenbau: `textlayer` gibt weiter, was die
Engine malt.

## Was passiert

Auf https://vuejs.org/ steht in der Heldenflaeche der Absatz

    An approachable, performant and versatile framework for building web user interfaces.

in einem `<p class="description">`: `display:block`, `max-width:960px`,
`font-size:22px`, `line-height:33px`, `letter-spacing:0.2px`,
`text-align:center`, Schrift "inter var".

Die Engine legt die ersten drei Woerter auf je eine eigene Zeile und erst den
Rest in eine Zeile. Gemessen im Malstrom (Grundlinie y, x, Groesse):

    1 y=247.00 x=113.84 size=48.0 "The"           <h1 class="tagline">
    2 y=247.00 x=211.81 size=48.0 "Progressive"   <span class="accent">
    3 y=307.00 x= 35.39 size=48.0 "JavaScript"    <h1 class="tagline">
    4 y=307.00 x=304.77 size=48.0 "Framework"     <h1 class="tagline">
    5 y=362.50 x=307.94 size=18.0 "An"            <p class="description">
    6 y=389.50 x=254.26 size=18.0 "approachable," <p class="description">
    7 y=416.50 x=268.16 size=18.0 "performant"    <p class="description">
    8 y=443.50 x= 76.41 size=18.0 "and"           <p class="description">
    9 y=443.50 x=110.88 size=18.0 "versatile"     <p class="description">

Die Ueberschrift darueber bricht richtig (zwei Zeilen zu je zwei Woertern), der
Absatz nicht: 27 px Abstand heisst eine Zeile pro Wort, danach passen acht
Woerter in eine Zeile. Die x-Werte passen nicht zu den Zeilen (x=307.94, dann
254.26, dann 76.41), das Layout ist also nicht nur schmal, sondern inkonsistent.

## Was ein anderer Browser macht

Chrome, gleiche Seite, Viewport 794 px (A4-Breite), Zeilenkaesten ueber
`Range.getClientRects()`:

    Absatz: 1 Zeile, 11 Woerter, Breite 960 px bei 1280 px Fenster
    ganze Seite: 136 Zeilenkaesten

## Wie es auffaellt

In suntoad zaehlt `internal/browser/measure_test.go` Zeilen, Woerter und
Zeilen mit einem einzigen Wort:

    SUNTOAD_MEASURE_URL=https://vuejs.org/ go test ./internal/browser -run LineShape -v

Ergebnis bei 100 Spalten (entspricht 794 px):

    vuejs.org: 111 Zeilen, 230 Woerter, 46 Ein-Wort-Zeilen (41 Prozent)

Fuer einen Screenreader ist das der Unterschied zwischen Saetzen und einer
Wortliste.

## Die Ursache ist gefunden (2026-11-27, abends)

Nachtrag zur Beschreibung oben: am 2026-11-27 war es der Absatz in den
Merkmalskarten (`Versatile`, `A`, `rich,`, `incrementally`...), nicht der
Heldentext - derselbe Mechanismus, andere Stelle.

Das minimale Beispiel gibt es jetzt, und es hat nichts mit Flex, `max-width`
oder `text-align` zu tun: es sind die **Web-Schriften**.

Regel, an der echten Seite und an kleinen Seiten gemessen:

- die Engine nimmt die **erste `@font-face`-Regel einer Familie** und
  ignoriert `unicode-range`
- enthaelt diese Datei die Zeichen des Textes nicht, bricht sie den Absatz
  wortweise um - mit der fehlenden Glyphe gerechnet

Messungen (Zeilen des Absatzes, Ein-Wort-Zeilen davon):

    eine Regel, Datei mit lateinischen Glyphen (latin)      2 Zeilen, 0
    eine Regel, Datei ohne sie (cyrillic)                   5 Zeilen, 4
    latin zuerst, cyrillic danach                           2 Zeilen, 0
    cyrillic zuerst, latin danach                           5 Zeilen, 4
    dieselbe Regel zweimal                                  2 Zeilen, 0

Die Reihenfolge entscheidet, nicht die Abdeckung: genau das macht vuejs.org
kaputt, deren CSS mit `cyrillic-ext` beginnt und `unicode-range` erst danach
nennt.

Abhaengig von der Schriftgroesse: unter 20 px tritt es nicht auf, ab 20 px
immer, und mit jeder Stufe mehr Woerter allein (gemessen bei 20, 22, 24, 28 und
32 px; bei 32 px stehen fuenf Woerter einzeln).

Die echte Seite lokal nachgestellt (`/tmp/vue_fonts.html`: HTML von vuejs.org,
das CSS und alle 14 woff2-Dateien als `data:`-URLs eingebettet) bricht genauso
wie die Seite im Netz: 100 Spalten 108 Zeilen mit 56 Ein-Wort-Zeilen, 80
Spalten 82 Zeilen mit 28. Ohne die Schriften (CSS eingebettet, Dateien fehlen)
bricht dieselbe Seite richtig - das war der Grund, warum der Fehler lange nur
im Netz zu sehen war.

Was das fuer den Bericht heisst: die drei Saetze oben sind das minimale
Beispiel, ein Absatz und eine `@font-face`-Regel genuegen. Die Schriftdatei
selbst gehoert nicht ins Repository; sie steht unter

    https://vuejs.org/assets/inter-roman-cyrillic.CD0kT8R4.woff2

und jede andere Datei ohne die gebrauchten Glyphen tut es auch.

Nachzuvollziehen mit einem Befehl aus dem Wurzelverzeichnis:

    scripts/repro-fontfaces.py

Es holt zwei Schriftdateien und das CSS von vuejs.org in ein temporaeres
Verzeichnis, baut vier kleine Seiten (eine Regel mit Glyphen, eine ohne, beide
Reihenfolgen) und zeigt die Zeilen. Erwartung nach einem Engine-Fix: in allen
vier Faellen zwei Zeilen, kein Wort allein.

Die Engine kennt die Ursache selbst: `FIDELITY.md` im Engine-Klon sagt bei
`LoadFontFaces`, dass `unicode-range` nicht modelliert ist und die erste
erfolgreiche Regel fuer die ganze Familie gewinnt. Unser Bericht ergaenzt, was
das beim Lesen kostet.

## Was ausgeschlossen ist

- Unser Zeilenbau: einfacher Absatz und derselbe Absatz in einem
  Flex-Container werden richtig gebrochen (bei 60 Spalten zwei Zeilen, die
  zweite kurz; bei 100 Spalten eine Zeile).
- `max-width` mit `margin:0 auto`, `text-align:center`, `letter-spacing:0.2px`,
  `line-height:33px` und `font-size:22px` einzeln und zusammen nachgebaut:
  bricht jeweils richtig (2 Zeilen, die zweite mit einem Wort, weil sie zu Ende
  ist).
- Karten in `flex` und `grid`, `flex:1` je Karte: bricht richtig.

## Umgebung

- Engine gepinnt auf `7084679cba8d46da10ea6ae91a006f91cad8ad09`
  ("perf(paint): share static font instances across renders (#443) (#444)").
- Upstream `main` steht am 2026-11-25 auf `91c59ece...`, vier Commits weiter
  (goja-Sprung fuer engine#418, zwei Doku-Commits, Mutationstests fuer wgslmsl).
  Nichts davon beruehrt Layout oder Zeilenumbruch.
- Offene Issues upstream am 2026-11-25: zwei (#322 Checkbox im PDF-Pfad, #53
  Dependency Dashboard). Dieser Fehler ist nicht dabei.

## Was wir von upstream brauchen

Eine Entscheidung, ob das ein bekannter Fall ist (Breite aus min-content in
einem Vorfahren, oder eine Messung mit der Ersatzschrift), oder ein neuer
Fehler. Sobald er dort behoben ist, ziehen wir den Pin nach und messen dieselbe
Seite erneut; der Anteil der Ein-Wort-Zeilen ist die Abnahme.
