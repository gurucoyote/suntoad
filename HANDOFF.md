# Handoff

Stand 2026-11-19, 12:45. Wer hier weitermacht, braucht diesen Text und das
Repo /root/joshua.

## Woher

Aus dem Startpad gezogen am 2026-11-19, aus dem Prototyp
getaggt-pdf-probe (Startpad-Commit 0f38c69). Die Notiz, die dorthin führte,
liegt weiter in /root/docs/getaggte-pdfs.md; der Plan lebt jetzt hier in
docs/design/tagged-pdf.md.

## Was steht

- cmd/html2pdf baut aus HTML ein getaggtes PDF, eine Seite, mit
  Strukturbaum. Drei Tests: Struktur vollständig, Negativfall leer (per
  Mutation geprüft), Text extrahierbar.
- Die Zahlen stehen in docs/messungen.md, jede mit ihrem Befehl.
- Das Ziel des Browsers und die offenen Fragen stehen in
  docs/design/terminal-browser.md. Es gibt noch keinen Browser-Code.

## Was man nicht annehmen darf

- Mehrseitigkeit ist NICHT gebaut. Es wird genau eine Seite angelegt; ein
  Absatz über einen Seitenumbruch ist ungeprüft.
- PDF/UA ist NICHT belegt. /Lang, /Title, /DisplayDocTitle und /RoleMap
  fehlen; veraPDF und Java sind auf dem Rechner nicht installiert. Belegt
  ist "getaggt", nicht "konform".
- Ein Bild mit Alt-Text ist NICHT geprüft; die Probe enthält keins.
- Die Engine ist ein Fremd-Repo unter /root/3rd/engine, per replace
  gepinnt. Änderungen dort sind nicht unser Code und gehen beim nächsten
  Klon verloren.

## Umgebung, die Zeit kostet

- GOTOOLCHAIN=auto ist Pflicht: die Engine verlangt Go 1.27.4, installiert
  ist 1.25.7.
- busybox grep kennt kein --include; für Suche search_files nutzen.

## Nächster Schritt

Die Reihenfolge steht in den Tickets (bd, Prefix joshua). Wenn keine
Entscheidung von Martin vorliegt, ist der billigste ehrliche Schritt
Mehrseitigkeit, weil paginate schon da ist und die Frage "geht ein Absatz
über zwei Seiten" den Rest von Stufe zwei trägt.
