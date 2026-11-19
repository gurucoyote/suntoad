# Ausfüllbare PDF-Formulare

Stand 2026-11-19. Ein eigenes Vorhaben neben Tagged PDF und Browser, von
Martin an diesem Tag als Epic angelegt. Es verspricht nichts, was nicht
gemessen ist.

Tickets: Epic joshua-kpo, Aufgaben joshua-kpo.1 (Messung), .2 (Feld-
beschreibung), .3 (Entscheidung), .4 (Writer).

## Das Ziel

Aus einem HTML-Formular wird ein PDF, in dem ein Leser wirklich tippen kann:
Textfelder, Checkboxen, Auswahl. Getaggt, damit ein Screenreader Feldart,
Beschriftung und Wert liest, nicht nur die gedruckten Zeichen.

Das ist nicht dasselbe wie ein Formular, das nur gedruckt aussieht. Der
Unterschied ist /AcroForm.

## Heute

- Die Engine zeichnet Formularelemente als Grafik: Rahmen, Platzhalter, Text.
  In cmd/html2pdf landet davon nichts als Feld.
- Das erzeugte PDF hat kein /AcroForm, kein /Widget, kein /FT, kein /AP.
  Ein Leser kann also nicht ausfüllen.

## Befund in den Bibliotheken (am Quelltext gelesen, 2026-11-19)

- pdfkit schreibt bewusst keine Formulare. Im README steht: "Forms are not
  written here — go-pdfkit/forms reads, fills and flattens an AcroForm".
  form.go ist ein XObject-Formular, also ein wiederverwendbares Zeichenstück,
  kein Formularfeld.
- go-pdfkit/forms liest, füllt und flacht AcroForms ab. Ob es sie auch
  erzeugt, ist ungelesen und ungemessen; das Paket ist auf diesem Rechner
  nicht installiert.
- Die Engine gibt Feldidentität vermutlich über den Knoten her: ein Mark
  trägt beim Zeichnen den DOM-Knoten, und ein input-Knoten hat type, name,
  value, checked als Attribute. Das ist die Arbeitshypothese von .1 und
  noch nicht gemessen.

## Was ein ausfüllbares Feld im PDF braucht

Ein Feld ist kein gezeichnetes Rechteck, sondern ein Objekt mit Regeln:

- /AcroForm im Katalog mit /Fields: die Liste aller Felder.
- Je Feld ein /Widget als Annotation auf der Seite: Rechteck, Erscheinungs-
  bild, und die Feldangaben /FT (Tx Text, Btn Knopf, Ch Auswahl), /T (Name),
  /V (Wert), /Ff (Flags, etwa mehrzeilig oder Pflicht), /DA (Schrift).
- /AP, ein Appearance-Stream, also das Bild des Feldes im Ruhezustand.
  Ohne ihn zeigt der Leser nichts, es sei denn das Dokument erlaubt
  /NeedAppearances und der Leser baut die Darstellung selbst.
- Im Strukturbaum ein Form-Element mit OBJR auf das Widget, sonst findet ein
  Screenreader das Feld nicht als Feld.

Der letzte Punkt ist derselbe Weg, den die Link-Annotation schon gegangen
ist: Annotation plus OBJR am Element.

## Offene Fragen (keine entschieden)

1. Eigener Writer in diesem Repo, oder go-pdfkit/forms als zusätzliche
   Abhängigkeit? AGENTS.md sagt: weitere Abhängigkeiten nur mit Martins
   Entscheidung. Das ist joshua-kpo.3.
2. Umfang: nur Textfeld und Knopf, oder auch Auswahl, Checkbox, Radio,
   Datei-Upload?
3. Vorbelegung übernehmen: value und checked aus der HTML-Seite als /V?
4. Ausfüllbar lassen oder nur flach und druckbar? "Ausfüllbar" heißt
   AcroForm, "flach" heißt Bild.

## Reihenfolge

1. Messung (joshua-kpo.1): was der Paint-Strom an Feldinformationen hergibt.
2. Feldbeschreibung in textlayer (joshua-kpo.2), hängt an .1.
3. Entscheidung über den Writer (joshua-kpo.3), parallel möglich.
4. Writer (joshua-kpo.4), hängt an .2 und .3.

## Grenzen, die jetzt schon klar sind

- Ein PDF-Formular ist nicht dasselbe wie ein HTML-Formular: Absenden,
  Prüfungen, JavaScript laufen im Leser nicht. Was hier entsteht, ist ein
  Dokument zum Ausfüllen, kein Ersatz für eine Webanwendung.
- Ausfüllen und Speichern kann nur ein Leser prüfen, also ein Handlauf mit
  einem echten Programm. Ein Test kann nur die Objekte prüfen.
- Die Engine zeichnet die Felder weiter als Grafik. Das bleibt richtig und
  nötig: ohne AcroForm-Unterstützung im Leser ist die Grafik das, was man
  sieht.
