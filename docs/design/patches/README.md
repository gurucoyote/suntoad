# patches: was an Fremdcode geändert wird

Hier liegen nur Änderungen, kein fremder Quellcode. Die vollständige Quelle
holt `go mod download`; gepatcht wird der Modulcache, nicht das Repository.
Dieselbe Regel wie in akmesh (`docs/design/patches/README.md` dort).

## pdfkit-0.26.0-raw-objects.patch

Grundlage: `github.com/go-pdfkit/pdfkit v0.26.0`, Lizenz BSD-3-Clause.

Was der Patch tut: er öffnet das Objektmodell für AcroForm. Neu sind
`pdfkit.NewRawDict`, `pdfkit.RawRef`, `pdfkit.RawObject` und
`doc.AddRawObject`; ohne sie lassen sich Formularfelder nicht in den
Stammbaum schreiben (`docs/design/pdf-forms.md`). Die Lizenz bleibt die des
Moduls, BSD-3-Clause.

Anwenden: nicht von Hand.

    scripts/apply-pdfkit-patch.sh          # einmal nach frischem Modulcache
    scripts/apply-pdfkit-patch.sh --check  # nur berichten

Das Skript prüft vorher den Marker `func NewRawDict` in `objects.go`: ist er
da, ist der Schritt erledigt; fehlt er, wird der Patch angewendet; lässt er
sich nicht anwenden, bricht der Build ab statt ungepatcht zu übersetzen.
Reihenfolge: erst `go mod download`, dann patchen - ein leerer Cache ist ein
Fehler, kein Schönheitsfehler.

Im Modulcache ist der Patch flüchtig (`go clean -modcache` nimmt ihn mit);
danach läuft das Skript erneut. Deshalb ruft `scripts/build.sh` es auf und die
CI ebenfalls.

## Pflicht

Wer den Patch ändert, ändert drei Dinge zusammen: die Patchdatei, den Marker
im Skript und den Absatz in `NOTICE`, der die Modifikation benennt
(Apache-Pflicht gilt für pdfkit nicht, die Benennung ist Hausregel).
