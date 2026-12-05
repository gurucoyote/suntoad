# Getaggtes PDF aus der Engine (html2pdf)

Stand 2026-11-19. Der Plan, der im Startpad entstand, mit dem gemessenen
Ergebnis von Stufe eins. Herkunft: /root/docs/getaggte-pdfs.md.

Tickets: Epic suntoad-05f, Aufgaben suntoad-05f.1 (mehrseitig), .2 (Link-
Annotationen), .3 (PDF/UA-Metadaten), .4 (veraPDF), .5 (Figur mit Alt-Text).

## Worum es geht

Ein PDF kann Text enthalten, ohne dass ein Screenreader es als Dokument
begreift: dann hört NVDA eine Wand aus Wörtern, ohne Überschriften, Liste,
Tabelle, Spaltenbezug. Ein getaggtes PDF trägt zusätzlich einen logischen
Strukturbaum (ISO 32000-1, Abschnitt 14.7 und 14.8), also "H1: Kapitel",
"P: Absatz", "Table mit TR und TD", "Figure mit Alt-Text". Der Screenreader
liest dann Struktur statt nur Zeichen. PDF/UA-1 ist die Norm, an der sich das
messen lässt.

In der Engine liegt dieser Strukturbaum in pdfcanvas/tags.go fertig, und er
wird von keinem Ausgabeweg des Fremd-Repos benutzt. `cmd/html2pdf` in diesem
Repo ist der Ausgabeweg.

## Befund: was die Engine liefert

- vectorpage.go: LayoutHTML und LayoutDocument geben ein *PageLayout;
  PaintVector(c paint.Canvas) zeichnet es als Vektoren.
- pdfcanvas/pdfcanvas.go: eine paint.Canvas auf einer pdfkit-Seite,
  New(page, scale, fonts).
- pdfcanvas/tags.go: Tag(parent *pdfkit.StructElem). Rollen H1-H6, P, L mit
  LI/Lbl/LBody, Table mit TR/TH/TD, Link, Figure mit Alt, Formula, Sect.
  ARIA wird ausgewertet: aria-hidden, aria-label, alt, alttext, title,
  aria-level, lang.
- go-pdfkit/pdfkit structure.go: StructElem-Baum, Document.Structure().
- paginate: schneidet das Layout in Seiten, nach css-break-3, über Atome
  (Zeile, Tabellenzeile).

## Ergebnis Stufe eins: gemessen am 2026-11-19

Probe: testdata/probe.html, A4, eine Seite, über cmd/html2pdf.

- Der Zusammenbau passt ohne Umbau an Engine oder pdfkit: New,
  Tag(doc.Structure()), PaintVector, Write.
- Der Baum steht im PDF mit den Rollen, die das Dokument hergibt:
  Document 1, H1 1, H2 1, P 2, L 1 mit LI 2, Lbl 2, LBody 2, Link 1,
  Table 1 mit TR 3, TH 2, TD 4. Dazu /StructTreeRoot, /ParentTree,
  /StructParents und /MarkInfo /Marked true.
- Negativfall (--tag=false): weder Wurzel noch Rolle. Die Sperre ist per
  Mutation geprüft, der Test wird rot, wenn Tag immer an ist.
- Text bleibt Text: pdftotext gibt alle Wörter in Lesereihenfolge, pdffonts
  zeigt eine eingebettete CID-TrueType-Schrift, subset, uni=yes.
- Skalierung: 40 px body-Rand ergeben 30,000 Punkte, scale = 0,75 stimmt,
  die y-Achse ist gespiegelt.
- Laufzeit rund 50 bis 70 ms je Seite.

## Was fehlt

1. Mehrseitigkeit ist gebaut (2026-11-19): cmd/html2pdf fragt textlayer nach
   den Schnitten und malt je Seite ein sheet, das nur die Zeilen dieser Seite
   zeichnet. Gemessen an einem Dokument mit 30 Absätzen: 4 Seiten, je ein
   eigener /StructParents, 1800 Wörter ohne Dublette. Offen bleibt die Form
   des geteilten Absatzes: über eine Seitengrenze wird er zu zwei
   P-Elementen, weil pdfcanvas seine Elementtabelle je Seite führt. pdfkit
   selbst könnte einen P über zwei Seiten tragen (MCR mit eigenem /Pg,
   structure.go fillStruct), dieser Weg führt aber an pdfcanvas vorbei.
   Risiko 2 unten ist damit beantwortet, nicht beseitigt.
2. Link-Annotationen sind gebaut (2026-11-19): jedes Link-Rechteck aus
   PageLayout.Links wird eine /Link-Annotation mit /URI, /Contents (der
   Linktext) und /OBJR unter dem Link-Element; ein Link über einen
   Seitenumbruch bekommt je Seite ein Rechteck. Gemessen: /Rect, /URI,
   /Contents und /OBJR im PDF, Rollen unverändert, der Text bleibt einmal.
   Offen: Sprungziele im selben Dokument (GoTo); engine.Links liefert nur
   Adressen.
3. PDF/UA-Metadaten sind gesetzt (2026-11-19): /Lang aus dem lang-Attribut,
   /Title aus title (sonst der Dateiname) und /ViewerPreferences mit
   /DisplayDocTitle true. /RoleMap fehlt weiterhin und wird nicht gebraucht:
   die Rollen sind schon die standardisierten Namen. Nicht gesetzt: der
   XMP-Strom mit pdfuaid:part 1, weil das Konformität behauptet.
4. Ein unabhängiger Zeuge: erledigt 2026-11-21. veraPDF 1.31.233 läuft als
   Container aus ghcr.io/verapdf/cli unter podman (scripts/verify-ua.sh); auf dem
   Host braucht es weiter kein Java. Ohne PDF/UA-Anspruch nannte der erste Lauf
   genau eine fehlende Sache (7.1-8, der XMP-Strom). Mit Options.PDFUA (Option
   --ua) sagen Probe und Figur PASS über PDF/UA-1. Auf echten Seiten bleibt ein
   Befund: 7.4.2-1, die Überschriftenfolge folgt dem Quelltext und beginnt nicht
   zwingend bei H1 (Ticket suntoad-aqw). Deshalb ist PDF/UA eine Option, kein
   Standard.
5. Figuren mit Alt-Text: erledigt 2026-11-21. testdata/figure.html (eigene Probe,
   weil die Zeilenzahlen der Browser-Tests an probe.html hängen), Test prüft
   /S /Figure, /Alt mit dem alt-Text und den Negativfall ohne Tagging; veraPDF
   nimmt dieselbe Datei mit --ua an. Bilddaten selbst sind nicht Teil des
   Strukturbaums.
6. Kopf- und Fußzeile mit Seitenzahl, Lesezeichen aus Überschriften.

## Stufen

Stufe eins ist erledigt (oben). Stufe zwei, brauchbar:

- Mehrseitig mit den Schnitten aus textlayer, Struktur je Seite richtig
  aufgeteilt. Erledigt 2026-11-19, mit dem Vorbehalt oben (geteilter Absatz
  wird zu zwei P-Elementen).
- Link-Annotationen zusätzlich zu den Link-Tags. Erledigt 2026-11-19, mit
  /OBJR am Link-Element und /Contents als Alternativtext.
- PDF/UA-Metadaten setzen. Erledigt 2026-11-19 für /Lang, /Title und
  /DisplayDocTitle; /RoleMap entfällt, der XMP-Strom bleibt offen.
- veraPDF in die Testkette, mit --flavour ua1: erledigt 2026-11-21 als
  dokumentierter Handlauf (scripts/verify-ua.sh), nicht als Test - ein Test, der
  podman und ein 82-MB-Image voraussetzt, wäre auf jedem anderen Rechner rot.
- Negativtest bleibt.

Stufe drei, produktreif:

- Als Modus in einem allgemeinen HTML-zu-PDF-Weg, nicht als Sonderfall.
- Lesezeichen, Metadaten, MathML gegen ein echtes Beispiel.
- Prüfung gegen einen kleinen Korpus echter Seiten.
- Prüfung mit einem echten Screenreader (NVDA), nicht nur mit veraPDF.

## Teststrategie

- Eigenschaft statt Beispiel: für jede Überschrift im Dokument steht ein H1
  bis H6 im Baum, für jeden Absatz ein P, mit der Anzahl, die das Dokument
  hergibt.
- Sperre: ohne Tag kein Strukturbaum; per Mutation nachgewiesen.
- Fremdprüfer: veraPDF, sobald vorhanden.
- Text: pdftotext muss dieselbe Wortmenge liefern wie das Layout enthält.
  Ein getaggtes PDF mit fehlendem Text ist der schlechtere Fehler.

## Risiken

1. Reihenfolge. Der Baum folgt der Zeichenreihenfolge; bei Floats, absolut
   Positioniertem und mehreren Spalten kann sie von der Lesereihenfolge
   abweichen. Ungemessen.
2. pdfkit-Struktur über Seiten. Nicht geprüft. Wenn ein Absatz nicht über
   zwei Seiten getaggt werden kann, wird Stufe zwei teurer.
3. Ein-Personen-Projekt. Die Engine ist drei Monate alt, ein Contributor,
   0.x. Deshalb der Pin per replace und die Absicht, sie hinter einem
   eigenen Interface zu halten.
4. Alleinsein beim Prüfen: die eigenen Tests können dieselbe Fehlannahme
   tragen wie der Code; veraPDF und NVDA sind die Gegenprobe.
