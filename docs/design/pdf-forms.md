# Ausfüllbare PDF-Formulare

Stand 2026-11-19. Ein eigenes Vorhaben neben Tagged PDF und Browser, von
Martin an diesem Tag als Epic angelegt. Es verspricht nichts, was nicht
gemessen ist.

Tickets: Epic suntoad-kpo, Aufgaben suntoad-kpo.1 (Messung), .2 (Feld-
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
   Entscheidung. Das ist suntoad-kpo.3.
2. Umfang: nur Textfeld und Knopf, oder auch Auswahl, Checkbox, Radio,
   Datei-Upload?
3. Vorbelegung übernehmen: value und checked aus der HTML-Seite als /V?
4. Ausfüllbar lassen oder nur flach und druckbar? "Ausfüllbar" heißt
   AcroForm, "flach" heißt Bild.

## Reihenfolge

1. Messung (suntoad-kpo.1): was der Paint-Strom an Feldinformationen hergibt.
2. Feldbeschreibung in textlayer (suntoad-kpo.2), hängt an .1. **Erledigt
   2026-11-21**: `textlayer.Field`/`Fields` mit Art, Name, Label, Wert,
   Optionen, Zustand und Rechteck; der Browser nutzt dieselbe Sammlung. Der
   Live-Lauf für die Rechtecke sitzt auf einer eigenen Kopie der Seite, der
   Layout-Pfad des PDF bleibt unangetastet: ein Layout mit abgeschalteten
   Skripten verlor ein Bild, eines mit Skripten zeichnete es doppelt
   (docs/messungen.md). Grenze daraus: weicht die Geometrie der Skript-Fassung
   von der gedruckten ab, kann ein Widget-Rechteck daneben sitzen - das ist beim
   Writer zu lösen.
3. Entscheidung über den Writer (suntoad-kpo.3), parallel möglich.
4. Writer (suntoad-kpo.4), hängt an .2 und .3. **Stufe 1 erledigt 2026-11-21**:
   /AcroForm, Feld und Widget in einem Objekt, /TU, Form-Tag mit /OBJR,
   /StructParent und ParentTree, /NeedAppearances. Kästchen bringen ihre beiden
   Darstellungen mit. Submit- und Dateifelder werden nicht geschrieben. Offen
   und in suntoad-cfa: eigene Darstellungen für Textfelder und eingebettete
   Schriften im /DR (veraPDF 7.21.4.1-1, 7.21.7-1).

## Grenzen, die jetzt schon klar sind

- Ein PDF-Formular ist nicht dasselbe wie ein HTML-Formular: Absenden,
  Prüfungen, JavaScript laufen im Leser nicht. Was hier entsteht, ist ein
  Dokument zum Ausfüllen, kein Ersatz für eine Webanwendung.
- Ausfüllen und Speichern kann nur ein Leser prüfen, also ein Handlauf mit
  einem echten Programm. Ein Test kann nur die Objekte prüfen.
- Die Engine zeichnet die Felder weiter als Grafik. Das bleibt richtig und
  nötig: ohne AcroForm-Unterstützung im Leser ist die Grafik das, was man
  sieht.

## Entscheidung und Patch, 2026-11-21

Entschieden (Martin, "go ahead"): eigener Writer im Repo, kein Zwei-Pass über
reader. Grund in der Messung (docs/messungen.md): forms v0.6.0 kann lesen, füllen
und Darstellungen zeichnen, aber nicht in ein pdfkit-Dokument schreiben; ein
Zwei-Pass würde die ganze Datei neu serialisieren und den Strukturbaum samt
PDF/UA-Stand gefährden. Auch pdfkit v0.24.0 kennt kein AcroForm.

Was pdfkit dafür fehlte, steht jetzt im Patch
`docs/design/patches/pdfkit-0.26.0-raw-objects.patch` (384 Zeilen, vier Dateien; seit dem 2026-11-25 gegen pdfkit v0.26.0 geschnitten, Inhalt unveraendert gegenueber dem Patch fuer v0.21.0):

- Rohobjekte (`pdfkit.NewRawDict`, `NewRawArray`, `NewRawStream`, `Set`,
  `Append`, `SetDict`) mit den Werttypen `RawName` und `RawText`.
- `doc.SetCatalogEntry(name, obj)` schreibt ein selbstgebautes Wörterbuch als
  indirektes Objekt in den Katalog.
- `page.AddRawAnnotation(obj)` hängt eine eigene Annotation an /Annots und
  füllt /P (die Seite) selbst, weil nur der Schreiber die Objektnummer kennt.
- `doc.AddRawObject(obj) RawRef` für Objekte, die referenziert werden müssen -
  ein Stream ist nie dort gültig, wo er steht. Die Referenz wird beim Schreiben
  aufgelöst (rebuild), damit keine "0 0 R" im Ergebnis landet.
- Rolle `StructForm` ("Form") in der Rollenliste.

Anwenden: `scripts/apply-pdfkit-patch.sh` (idempotent, `--check` prüft nur). Der
Patch liegt auf der festen Version v0.21.0 und muss bei einem Update neu
aufgesetzt werden - dieselbe Last wie beim goldmark-pdf-Patch in akmesh.

Ein Fehler beim Bauen, der Zeit kostete: der Code lag zuerst in einer neuen Datei
`raw.go`, und Go sah sie nicht - der Modul-Cache hat eine zwischengespeicherte
Verzeichnisliste, neue Dateien bleiben unsichtbar (`go list` zeigte 18 Dateien,
raw.go war auf der Platte; mit frischem GOCACHE war sie da). Deshalb steckt der
Code jetzt in `objects.go`, einer Datei, die es schon gibt: eine Änderung an einer
vorhandenen Datei wird sofort gesehen, eine neue nicht.

Bewiesen: ein Programm außerhalb des Repos baut mit dem gepatchten pdfkit ein
Formular, und go-pdfkit/forms liest es zurück - `Feld "Name" Art=text
Wert="Anna"`. Im Repo prüft `internal/pdfdoc/raw_test.go` Katalog-Eintrag,
Widget, /P und die aufgelöste /AP-Referenz; die Mutation "Referenz nicht
auflösen" macht den Test rot.

Nachtrag 2026-11-25: pdfkit v0.26.0 bringt ein eigenes `form.go` - damit ist
ein Form-XObject gemeint (eine eingebettete Seite, wie `DrawForm`), kein
AcroForm. Fuer ausfuellbare Felder bleibt unser Patch also noetig; der
Nachzug auf v0.26.0 hat daran nichts geaendert. Die zwei Fehler, die v0.26.0
mitbringt (Fuzzing der Parser mit zwei gefundenen Abweichungen, Obergrenze fuer
den PNG-Speicher), beruehren uns nicht.

