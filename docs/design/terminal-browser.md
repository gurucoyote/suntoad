# Terminal-Browser

Ziel, erklärt von Martin am 2026-11-19. Dieses Dokument hält das Ziel und die
offenen Fragen fest. Es verspricht nichts, was nicht gemessen ist.

Tickets: Epic joshua-ihr, Aufgaben joshua-ihr.1 (Textschicht), .2 (Abruf),
.3 (TUI, blockiert von .1), .4 (Formulare, blockiert von .2), .5 (Abnahme an
Google, blockiert von .3 und .4).

## Das Ziel

Ein terminal-basierter, voll nutzbarer Browser auf der eigenen Engine, mit
w3m-artiger Bedienung, praxistauglich für echte Webseiten, Google-Suche
eingeschlossen. Zu bedienen von einem blinden Nutzer mit Screenreader.

Daraus folgen drei Dinge, die nicht verhandelbar sind:

- Text ist die Hauptsache, nicht das Bild. Kein Bitmap-Rendering im
  Terminal, sondern Zeichen, die der Screenreader vorlesen kann.
- Die Bedienung folgt w3m oder lynx: Tasten, ein Cursor, eine
  Statuszeile. Kein Mausdenken.
- Echte Seiten müssen gehen: Formulare, Cookies, Weiterleitungen, Suchseite.
  Eine Beispielseite zu lesen reicht nicht.

## Was die Engine heute hergibt (Stand 2026-11-19, im Fremd-Repo gelesen)

- LayoutHTML / LayoutDocument: HTML zu Layout, mit CSS und Schriftmessung.
- PageLayout.Paint: ein Bitmap der Seite. Für uns nicht der Weg.
- PageLayout.PaintVector: zeichnet in einen paint.Canvas; das ist der Weg,
  den html2pdf nimmt, und der Weg, den eine Textausgabe nehmen kann.
- PageLayout.Links(): die Link-Rechtecke mit Ziel.
- paginate: Seitenschnitte nach css-break-3.
- Scripts laufen über goja (goja steht in go.mod der Engine).

Zum Abruf, gemessen 2026-11-19: Engine.Fetch holt über Engine.Client, einen
*http.Client, den die Engine selbst mitbringt - Cookie-Jar, Weiterleitungen,
Chrome-TLS-Fingerabdruck (browserhttp). Ein Eingriff in die Engine ist dafür
nicht nötig: fetch.Session in diesem Repo hüllt sie, teilt den Jar zwischen
GET und POST, und POST gibt es nur dort, weil Engine.Fetch nur GET kennt.

Was fehlt und zuerst gebaut werden muss: ein öffentlicher Weg vom Layout zu
Text mit Struktur. Im Layout liegen die Glyphenläufe (paint.GlyphRun), aber
PageLayout gibt keine Zeilen, keine Blöcke, keine Überschriftsebenen und
keine Absatzgrenzen heraus — und den layout.Box, in dem sie stehen, gibt es
auch nicht heraus (gemessen 2026-11-19). Der Weg, der ohne Eingriff in das
Fremd-Repo belegt ist: ein eigener Canvas, der den Paint-Strom mitschreibt
(Mark je Knoten, Glyphs je Lauf). Er steht als Paket textlayer und liefert
auf der Probe 12 Zeilen und 12 Blöcke in Lesereihenfolge, mit Rollen,
Überschriftsebenen, Link und Seitenschnitten. Ein Browser braucht genau
das: Zeilen zum Vorlesen, Blöcke zum Springen, Links zum Folgen,
Überschriften als Sprungziele.

## Der Aufbau, den ich vorschlage

1. Textschicht: aus dem fertigen Layout Zeilen, Blöcke, Links, Überschriften
   und Formularfelder gewinnen, als eigenes Paket in diesem Repo, nicht in
   der Engine. Wenn die Engine eine solche API später selbst anbietet, ist
   unser Paket die Stelle, an der getauscht wird.
2. Dokument: HTTP-Abruf mit Cookies, Weiterleitungen, POST aus Formularen.
   Ohne das gibt es keine Suche.
3. Bedienung: Tasten wie w3m, Statuszeile, Cursor, Verlauf zurück und
   vorwärts, Lesezeichen, Textsuche in der Seite.
4. Ausgabe: Text im Terminal, Zeile für Zeile, mit einem Markierungszeichen
   für den Cursor und einer Statuszeile. Kein Vollbild-Zeichnen mit
   Farbkulissen; ein Screenreader liest das, was geschrieben wird.

## Offene Fragen (keine davon ist entschieden)

- Bildschirmaufbau: eine TUI mit eigenem Zeichnen (wie ein Editor) oder
  zeilenweise Ausgabe mit Nachladen (wie w3m im dumb terminal)? Für NVDA
  ist das der wichtigste Unterschied, und er ist ungemessen.
- Breite: feste Spaltenbreite oder Terminalbreite? Umbrechen von Tabellen
  ist eine eigene Entscheidung.
- Formulare: nur Textfelder und Knöpfe, oder auch Mehrfachauswahl und
  Datei-Upload?
- JavaScript: die Engine kann es; soll der Browser es zulassen? Für Google
  ist die Antwort vermutlich ja, für Tempo und Vorhersagbarkeit nein.
- Login: Cookies leben in der Sitzung im Speicher, das ist gebaut. Ob sie auf
  die Platte kommen und wohin, ist offen; ein Vorbild liegt in /root/akmesh
  (internal/net schreibt eine Cookie-Datei im Netscape-Format).
- Was ist die Abnahme? Ein Vorschlag: eine Google-Suche abschicken, die
  Ergebnisliste lesen, den ersten Treffer öffnen, zurück, zweiter Treffer.
  Erst wenn das geht, ist "praxistauglich" belegt.
- Wird der Browser ein eigenes Kommando (joshua) oder eine Bibliothek mit
  Beispiel-Kommando?

## Grenzen, die jetzt schon klar sind

- Terminalausgabe ist Text ohne Layouttreue: Spalten, Tabellen und
  Grafikseiten werden zu einer Reihenfolge von Zeilen. Das ist gewollt, aber
  es heißt, dass "voll nutzbar" sich an Textseiten misst, nicht an
  Grafikseiten.
- Doppelbreite Zeichen (CJK, Emoji) und Kombinationszeichen brechen jede
  Spaltenrechnung, die sie nicht kennt. Muss gemessen werden, bevor es
  jemand bemerkt.
- Die Engine ist fremd und jung. Jede Fähigkeit, die fehlt, ist ein Umweg
  oder ein Patch, der beim nächsten Klon verloren geht.

## Reihenfolge, falls gebaut wird

1. Textschicht mit Tests auf einem Festdokument (die Probe aus testdata,
   erweitert um Überschriften und ein Formular).
2. Abruf und Weiterleitung, Cookies.
3. Anzeige mit Tasten, erst eine Seite, dann Verlauf.
4. Formulare.
5. Abnahme an Google: Suche, Liste, Treffer, zurück.
