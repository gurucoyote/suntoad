# AGENTS.md

Scope: entire suntoad repository.

## Project intent

suntoad is a terminal-based browser on a Go web engine, built to be usable by
a blind screenreader user. The goal is stated by Martin, 2026-11-19: a fully
usable browser with w3m-style operation, practical enough for real pages,
search engines included.

Two things belong to the project, in this order:

1. The tagged-PDF output path (html2pdf). This is the first usable artifact,
   not the goal: it proves the engine's layout can be turned into a document
   a screenreader reads.
2. The browser itself: the same engine, driven from the terminal.

Anything that only serves one of these two belongs elsewhere.

The project was called joshua until 2026-11-22; the name is that of a
character in Martin's fictional world Bazaarat. Old commit messages still
carry it.

## Where it comes from

It started as the prototype `getaggt-pdf-probe` in the Startpad `/root/docs`
and moved here on 2026-11-19, from Startpad commit 0f38c69. The Startpad
keeps a one-line trace to this repository. The prose that led there stays in
`/root/docs/getaggte-pdfs.md`; the plan lives here now.

## Project Layout

- `cmd/html2pdf/`: the first artifact, HTML in, tagged PDF out. `build` is
  the function the tests call; `run` is the CLI.
- `fetch/`: one browsing session - the engine's client with its cookie jar,
  redirects followed, GET and form POST, plus the chain fetch-layout-text.
- `nav/`: the jump index a reading view needs - headings with their level,
  list starts, links, fields - and nothing else. Standard library only, no
  knowledge of the engine or of this browser's page type, so vannevar can take
  it over unchanged (Martin, 2026-11-19: build it to be moved, not rewritten).
- `internal/docread/`: the one place that decides what a document is (bytes
  first, name second) and which reader reads it; browser and `st any2*` share it.
  `pandoc.go` is the optional bridge for formats nobody here reads (ODT, DOC,
  LaTeX, Org, CSV ...): found in PATH, asked for its input formats, used only for
  names our own readers do not claim. `st --pandoc` prints what it found,
  `--no-pandoc` switches it off.
- `internal/readable/`: the page cut down to its article (`:display artikel`,
  `st --plain --read`), with the safety net from lait: an extraction that keeps
  less than 40 percent of the page's words is refused (`docs/design/artikelansicht.md`).
- `internal/footnotes/`: footnote markers to Markdown footnotes (`[^1]` in the
  text, `[^1]: text` at the end), the note list entry is removed with them.
- `internal/mathml/`: MathML to LaTeX before a page is read, so a formula stays a
  formula in the Markdown and article views (ported from lait, `docs/design/artikelansicht.md`).
- `internal/htmlmd/`: HTML to Markdown, taken from akmesh 2026-11-25, the writer
  behind `st any2md`; `<u>` stays as inline HTML so underline survives a round
  trip.
- `internal/mailnotes/`: Apple IMAP note format without network - parse/build
  RFC 5322 with Apple headers, UUID, created date, HTML wrapper and unknown
  headers; SHA-256 version digest; safe HTML subset and Markdown round trip;
  conflict-safe create/replace/delete over `mail.RawMailbox`; document state
  from st to note HTML (tables to text, image alt/address, text fallback).
  Epic suntoad-dqh; packages `.1`, `.3`, `.6` built; st UI and iPhone check open.
- `internal/browser/`: an address into display lines - fetch or read, lay out
  at the terminal width, attach links and form fields to their lines, submit
  a form with fetch (GET and POST).
- `internal/viewer/`, `internal/ui/width/`: the screen, copied from
  /root/vannevar (Martin, 2026-11-19): line buffer, cursor, scrolling, status
  line, search. Import paths adapted, nothing else.
- `internal/ui/input/`, `internal/ui/prompt/`, `internal/ui/wordbreak/`: the
  input line, copied from /root/vannevar 2026-11-25 (suntoad-5ah.1): history,
  Tab completion, Ctrl-W, cursor movement. Epic `suntoad-5ah` brings the rest
  of vannevar's UI across; `docs/design/ui-aus-vannevar.md` holds the decision
  and what is deliberately not taken.
- `cmd/stocr/`: a scan (picture or PDF without text) in, a PDF with an
  invisible text layer out: `--dpi`, `--pages`, `--visible`.
- `internal/ocr/`: the OCR carried over from gohkr - `engine` (models via ingot),
  `blocks` (lines to blocks, rotated text), `imgx`, `cv`, plus `models` (fetch
  with checksums, `st --fetch-ocr-models`), `pdfpage` (count and raster pages in
  pure Go) and `textpdf` (the layer, pdfkit, embedded font with ToUnicode).
- `cmd/st/`: the browser itself, w3m-style keys; the binary is `st`; `--plain`
  prints the text instead, which is also what the tests read; `--pdf FILE`
  writes a tagged PDF of the page and exits, in both ways. The same binary
  converts documents: `st any2html`, `st any2pdf`, `st any2md`
  (docs/design/convert-commands.md).
- `textlayer/`: the text of a laid-out page as lines, blocks, headings,
  links and page cut candidates. It records the paint stream, because the
  engine gives no public way into the layout; the reason and its limits are
  in its package comment.
- `testdata/probe.html`: the probe document, one of every structure type the
  engine can tag (heading, paragraph, list, link, table).
- `docs/design/tagged-pdf.md`: the plan for the tagged PDF, in three stages,
  with the measured result of stage one.
- `docs/design/renderer.md`: the plan to make the renderer exchangeable - an
  interface in our words, the engine as one implementation, a CDP client
  (Obscura/Chrome) as the other. Nothing of it is built (epic `suntoad-6ao`).
- `docs/design/terminal-browser.md`: the goal of the browser and the open
  questions, deliberately without a promise.
- `docs/design/pandoc.md`: pandoc als optionale Quelle fuer Formate, die
  suntoad nicht selbst liest - Reihenfolge, Grenzen, Belege.
- `docs/design/ui-schichten.md`: the draft for stage 2 - the writers (pdfdoc,
  docx, epub) behind one seam, `doc.Document` and `docout`, plus what the seam
  really needs (settle, refs, relayout). Tickets, no code (suntoad-dsj).
- `docs/design/pdf-forms.md`: fillable PDF forms (AcroForm) from HTML forms,
  with what the two libraries do and do not offer. Epic suntoad-kpo.
- `docs/design/imap-notes.md`: the plan for Apple IMAP notes from st - putting
  any st document into a note (text plus simple HTML, tables flattened to
  text), conflict-safe append and exact UID expunge, editable HTML subset,
  commands. Epic suntoad-dqh; nothing built.
- `docs/messungen.md`: measured numbers with the command that produced them.
- `HANDOFF.md`: state for the next session.

## Abhängigkeiten

Drei Abhängigkeiten, alle bewusst:

- `github.com/go-webengine/engine` (BSD-3-Clause), the layout engine, pinned by
  version (v0.49.1 in `go.mod`; no `replace`, so a foreign checkout builds
  without a sibling directory). It is young, one contributor, 0.x versions: the
  plan is to keep our own code behind a narrow interface so the engine can be
  swapped. Never patch the engine in place; a change there belongs in
  `docs/design/patches/` and in the NOTICE.
- `github.com/go-pdfkit/pdfkit` (BSD-3-Clause), the PDF writer with the
  structure tree. Aus derselben Familie und mit derselben Lizenz:
  `go-pdfkit/reader` und `go-pdfkit/render` (der Rasterer fuer gescannte
  Seiten, `internal/ocr/pdfpage`). Eine Entscheidung, vier Module.
- `github.com/giraffesyo/ingot` (Apache-2.0, with a NOTICE file), the pure Go
  ONNX runtime behind OCR (`internal/ocr/engine`). Martin allowed it on
  2026-11-24 when ohkr/gohkr was taken over. Obligations: `NOTICE` travels with
  the code, the licence text goes with any binary we hand out, and a
  modification has to be marked (there is none; it comes from the module cache
  as published). It is v0.1.1, one author - the same fragility as the engine.
  The model weights are not part of this repository.

Further dependencies only by Martin's decision.

suntoad itself is BSD-3-Clause (see `LICENSE`). Taking a dependency in is a
licence decision, not only a technical one: every new module has to be looked
at before it lands in `go.mod`.

## Lizenzprüfung bei Abhängigkeiten

Bevor eine Abhängigkeit dazukommt, wird ihre Lizenz geprüft und im Ticket
genannt:

    go list -m all                       # was steckt drin
    go list -m -f '{{.Dir}}' <modul>     # wohin ist es entpackt
    ls <dir> | grep -i -E 'licen|copying'

Drei Fragen, in dieser Reihenfolge:

1. Darf ich es benutzen? Alles außer GPL, AGPL und "keine Lizenz" ist in der
   Regel unproblematisch für dieses Projekt; GPL/AGPL würde suntoad als
   Ganzes mitziehen, das ist eine eigene Entscheidung Martins. Ohne Lizenzdatei
   gilt: alle Rechte vorbehalten, also nicht benutzen.
2. Welche Pflichten entstehen? MIT und BSD verlangen den Copyright-Hinweis,
   Apache-2.0 zusätzlich eine NOTICE-Datei, das Kennzeichnen von Änderungen
   und die Weitergabe des Lizenztextes; bei Apache muss die NOTICE also
   mitgeliefert werden, sonst ist die Lizenz verletzt, nicht nur unsauber.
3. Passt es zum Rest? Die Lizenz des Fremdmoduls bleibt die des Fremdmoduls;
   suntoad darf BSD-3 bleiben, solange die Pflichten erfüllt sind. Ein
   Copyleft-Modul in einer Bibliothek, die wir weitergeben, ändert dagegen
   die Lizenz des Ganzen.

Der Befund (Modul, Lizenz, Pflichten) gehört in den Commit-Text oder ins
Ticket. Die Lizenztexte selbst stehen nicht im Quelltext, sondern in
THIRD_PARTY_NOTICES.md, erzeugt von `scripts/third-party-notices.py` aus dem
Modulcache (Text und Copyright je Modul, NOTICE-Dateien der Apache-Module
dazu). Mit dem ersten Release liegen sie damit bei jedem Archiv, und die CI
prüft mit `--check`, dass die Datei zum Baum passt. Ohne diese Datei kein
Binary weitergeben.

Code and solutions may be copied from `/root/akmesh` into this repository.
Martin said so explicitly on 2026-11-19; it is his own project, not a foreign
repository, so the usual "own code only" restraint does not apply there.
Copying still means reading it, adapting it to this repo's style, and saying
in the commit message where it came from.

## Build and test

    export GOTOOLCHAIN=auto
    go build ./...
    go test ./...
    go vet ./...

`GOTOOLCHAIN=auto` is required: the engine pins Go 1.27.4, the installed
toolchain is older and gets fetched on first use.

The module path is `github.com/gurucoyote/suntoad`; the engine comes from the
module proxy, not from a sibling directory.

The build also needs suntoad's pdfkit patch, which opens the object model for
AcroForm (docs/design/pdf-forms.md). After a fresh module cache:

    go mod download
    scripts/apply-pdfkit-patch.sh

It is idempotent and `--check` only reports; `scripts/build.sh` calls it, and so
does the CI (.github/workflows/build.yaml). The patch and the rule behind it are
described in `docs/design/patches/README.md` (same practice as akmesh: the patch
lives in the repository, the module cache is what gets patched, and NOTICE names
the modification). Without it the build fails with `undefined:
pdfkit.NewRawDict`.

A PDF is only "tagged" when a probe says so. The acceptance is in
`docs/messungen.md`; a test that passes because tagging is always on proves
nothing, which is why `TestUntaggedHasNoStructure` exists and is checked by
mutation.

## Lauffähiges Binary im Wurzelverzeichnis

Nach JEDEM Entwicklungsschritt, der den Code berührt, liegt im Wurzelverzeichnis
ein lauffähiges, zum Quelltext passendes Binary. Kein `go run`, kein Pfad unter
`/tmp`, kein Stand von gestern:

    scripts/build.sh          # baut st, html2pdf, stocr in das Wurzelverzeichnis

Die drei Dateien `st`, `html2pdf` und `stocr` stehen in `.gitignore`
(verankert, siehe dort) - sie gehören niemandem ins Repository, aber ein
Leser, der den Baum kopiert, soll das Programm starten können, ohne erst zu
bauen. Ein Binary, das älter ist als der letzte Commit, ist ein Fehler, kein
Schönheitsfehler: es zeigt Verhalten, das im Quelltext nicht mehr steht.

Auf Anruf ("installier das global") geht dasselbe in den PATH:

    scripts/install.sh            # nach /usr/local/bin
    scripts/install.sh ~/bin      # oder in ein eigenes Verzeichnis

Das Skript baut vorher neu, streift die Pfade ab (-trimpath) und sagt es, wenn
das Zielverzeichnis nicht im PATH steht. Nicht von Hand nach `/root/bin`
kopieren und dann glauben, `st` sei global: `/root/bin` steht in keiner
PATH-Zeile, und die Shell antwortet `st: not found`.

## Tickets

Tickets are kept with bd in `.beads/`, prefix `suntoad`, config has
`no-daemon: true`:

    bd create ... --no-daemon
    bd export -o .beads/issues.jsonl

`--sandbox` does not write the JSONL, so every call uses `--no-daemon` and
the JSONL is exported and staged before a commit. Git operations against the
remote are manual: push only when Martin asks, never by default.

## Sprache

- Code, identifiers, comments, error messages and everything on stdout and
  stderr: English.
- progress.txt and learnings.txt count as code documentation: English.
- Content stays German: README prose, design documents, notes, commit
  messages may be German.
- German text uses real umlauts (ä, ö, ü, ß), never ae, oe, ue, ss.

## Schriften in Dokumenten

Schriftprogramme werden nur eingebettet, wenn die Schrift es erlaubt: `fsType`
aus der OS/2-Tabelle (Bit 1 verbietet es), geprüft in `internal/webfonts`.
Die Bedingungen müssen mit dem Dokument reisen - docx legt sie als
`word/fonts/LICENSES.txt` dazu, epub als letzte Seite "Schriften und
Lizenzen". Der Text wird aus der Namenstabelle der Schrift gelesen (IDs 0, 13,
14), nicht von Hand geschrieben: sobald eine andere Familie geholt wird, steht
deren Lizenz automatisch dabei.

## Sicherheit

No secrets, tokens or personal data in the repository. Copied logs are
cleaned before they are stored. Large binaries (PDFs, builds, models) stay
out; the tests build their own PDFs into a temporary directory. Exception, and
the only one: the three build binaries in the root (`st`, `html2pdf`,
`stocr`) are expected to be there and are gitignored - "Lauffähiges Binary im
Wurzelverzeichnis" above says why.

## Session completion

This repository lives at github.com/gurucoyote/suntoad. Pushing is a manual
step: only when Martin asks for it, never as part of a session. Reading from the
remote is fine. A session ends when:

1. `go build ./...`, `go vet ./...`, `go test ./...` are green.
2. `bd export -o .beads/issues.jsonl --no-daemon` ran and `.beads/issues.jsonl`
   is staged and committed, so a reader without the SQLite file sees the tickets.
3. `HANDOFF.md` states the real state: what is done and verified, what is
   decided but not built, and the next step.
4. `scripts/build.sh` ran, so the binary in the root matches the tree.
5. The working tree is clean or the remaining files are named in the handoff.
