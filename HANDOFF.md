# Handoff

Stand 2026-12-07, 12:15. Wer hier weitermacht, braucht diesen Text, das Repo
/root/suntoad und AGENTS.md (Konventionen, Gate, Tickets).

Die Chronik von 2026-11-19 bis 2026-12-05 steht unverändert in
`docs/handoff-archiv.md`; dort findet sich zu jeder Station Datum und Beleg.
Dieser Text sagt, wo das Projekt jetzt steht und was als Nächstes zu tun ist.

## IMAP-Apple-Notes: Formatpaket und IMAP-Naht gebaut (2026-12-16)

`internal/mailnotes` (Paket `suntoad-dqh.1`) steht und ist getestet: eine
Apple-Notiz wird als RFC 5322 mit `X-Uniform-Type-Identifier`, UUID,
`X-Mail-Created-Date`, Subject, From, HTML-Wrapper und unbekannten Headern
geparst und gebaut. Eine neue Fassung bekommt eine neue Message-ID und ein
neues Datum, behält UUID und Created-Date, schreibt quoted-printable UTF-8 mit
CRLF und hält den SHA-256 der Rohbytes fest. Bearbeitbar ist nur ein einfacher
`text/html`-Teil mit enger Tag-Liste (Absätze, `h1` bis `h3`, Betonung, Listen,
Blockzitate, Links); Markdown läuft über `internal/htmlmd` und goldmark.
Tabellen, Bilder, Objekte, Styles, unbekanntes HTML, Multipart und fehlende
UUID liefern einen klaren Schreibschutzgrund. `internal/htmlmd` gibt `<u>` jetzt
als Roh-Tag aus, damit Unterstreichung erhalten bleibt.

`internal/mail/raw.go` (Paket `suntoad-dqh.2`) steht und ist getestet: die
optionale Schnittstelle `RawMailbox` mit `MailboxStatus`, `RawMessage`,
`AppendRaw`, `ExpungeUID`, `SearchHeader` und `Capabilities`. Der
himalaya-Adapter nutzt `imap status`, `imap fetch --body --flags`,
`imap append` mit `\Seen` und rohe `imap raw`-Batches. `ExpungeUID` sendet
`SELECT`, `UID STORE <uid> +FLAGS (\Deleted)` und `UID EXPUNGE <uid>` als
einen Batch, nie ein mailbox-weites `EXPUNGE`. Fehlt APPENDUID, gibt es einen
Fehler statt einer geratenen UID; ohne UIDPLUS meldet `Capabilities` das.
Tests laufen gegen ein Fake-Binary mit Fixtures, ohne Netz. Ein Live-Schreibtest
auf dem Zielserver steht noch aus.

`internal/mailnotes/store.go` (Paket `suntoad-dqh.3`) steht und ist getestet:
`Open` hält Konto, Mailbox, UID, UIDVALIDITY, SHA-256 der Rohfassung und die
geparste Notiz fest; `Create`, `Replace` und `Delete` prüfen vor dem Schreiben
UIDVALIDITY, Rohfassung, UUID und Dubletten. Nach dem Append prüft `Replace`
die alte Fassung erneut, nimmt die neue UID bei einem Konflikt zurück und
meldet `ErrConflict`; scheitert das Expunge, bleibt die neue Fassung und
`ErrOldStillPresent` nennt die alte UID als noch vorhanden. Fake-Store-Tests
decken Reihenfolge, Append-Fehler, Konflikte vor/nach dem Append, Dublette,
UIDVALIDITY-Wechsel und Expunge-Fehler ab; kein Test löscht eine andere UID.

`internal/mailnotes/document.go` (Paket `suntoad-dqh.6`) steht und ist
getestet: `FromDocument` wandelt einen `doc.Document`-Stand samt sichtbarem
Text in Notiztitel und einfaches HTML um. Überschriften bis `h3`, Absätze,
Betonung, Unterstreichung, Listen, Blockzitate und aufgelöste Links bleiben;
Tabellen werden zu Zeilen mit Spaltennamen oder klarem Trenner, Bilder zu
Alternativtext und Adresse, Skripte, Stile und Formularelemente fallen weg.
Bei fehlendem oder kaputtem HTML und bei Textverlust greift der Textrückfall;
leerer Titel und Übergröße (`MaxNoteHTMLBytes`) werden abgelehnt. Tests nutzen
nur example.org-Fixtures, ohne Netz.

`cmd/st/notes.go` (Paket `suntoad-dqh.4`) steht und ist getestet: eigene
Notizansicht (`noteView`, `noteCompose`) in cmd/st. `:notes [konto [ordner]]`
öffnet die Liste (Standard `Notes`), ohne Konto der offenen Notizansicht die
Kontoauswahl (nie das Mail-Konto der Nachricht);
`:saveNote [konto [ordner]]` nimmt eine aktive `V`-Auswahl (Absätze, Titel
vom Puffer), sonst eine geöffnete Mail (Betreff, From/To/Cc/Datum und Body),
sonst eine offene Notiz, sonst die Seite über `FromDocument` und öffnet
einen Titel/Markdown-Puffer; `:w` speichert sofort und nennt Konto, Ordner,
Titel und Tabellen-/Bildhinweis. `:new` legt in der Liste eine Notiz an,
`:note-edit` öffnet `Editability` oder nennt den Schreibschutzgrund, `:edit`
bleibt Reload-Alias, `dd` löscht genau die gewählte UID über `mailnotes.Open`
und `Delete`. Nach Speichern bleibt die Zeile beim selben Eintrag und trägt die
neue UID; Konflikte lassen den Puffer offen. Der Mail-Renderer (`mailBodyLines`)
wird geteilt, Notizen zeigen Titel, Datum und Körper ohne Mail-Felder. Test mit
Fake-Store deckt Dokument/Überschrift/Tabelle, Liste, Lesen, `:new`,
`:note-edit`/`:w`, Konflikt, Schreibschutz, genaues `dd`, Zurück und
Kontoauswahl ab. Hilfe und README nennen die Befehle. Der Notizpuffer öffnet mit dem Cursor
am Ende der `Title:`-Zeile; Pfeile, Home, End und PgUp/PgDn bewegen auch im
Insertmodus (allgemein im Editor, `suntoad-e8g`), und `q` schließt den
Notizpuffer im Normalmodus (bei Änderungen mit `y`-Rückfrage). Der
Quellansichtstitel von Puffern ohne Datei ist der Puffertitel statt `Quelle: .`.
Im Editor löscht `s` mit aktiver `v`/`V`-Auswahl die Auswahl und geht in
Insert; `dd` löscht Zeilen sofort; ein Mail-Konto wird nicht als Notizkonto
übernommen (`suntoad-5yb`). Dasselbe `v`/`V`/`s` gilt seit `suntoad-byc` global
im Normalmodus jedes Puffers: `v`/`V` wählen zeichen- bzw. zeilenweise (in
editierbaren Puffern in der Quellansicht mit Editiersitzung im
Edit-Normalmodus), `s` löscht die Auswahl dort und geht in Insert; auf
nicht editierbaren Seiten wählt `v`/`V` den angezeigten Text zum Kopieren mit
`y`. Der Verlauf liegt nicht mehr auf `v`, sondern auf `:history`, und `dd`
löscht auch dort sofort eine Zeile. `h`/`H` und `l`/`L` bleiben Überschrift-
und Listen-Navigation (nicht links/rechts im Editor; dort gelten die
Pfeiltasten). `o`/`O` öffnen global eine Zeile darunter/darüber und Insert
(in Gesprächen bleibt `o` Kommentar darunter); Bildtext liest `T` oder
`:readImage` (`suntoad-e3l`).

Offen ist noch `.5` (iPhone-Abnahme); sie wartet auf ein iPhone bei Martin. Der
Entwurf steht in `docs/design/imap-notes.md`.

## Wo das Projekt steht

- `st` ist ein benutzbarer Terminal-Browser (w3m-Tasten), mit `--plain` als
  Textausgabe. Funktionsumfang und Befehle: README.md.
- Zwei Lesewege, beide über eine Registratur der Weisen (`cmd/st/ways.go`):
  `engine` (eigene Engine, Vorgabe; die einzige Quelle getaggter PDFs) und
  `cdp` (kopfloser Browser über das DevTools-Protokoll, auf Anfrage mit
  `--cdp` bzw. `:cdp`). Der Shell-Puffer ist ein dritter Eintrag.
- Leser: Web, Markdown, Text, PDF, EPUB, DOCX, RTF; fremde Formate (ODT, DOC,
  LaTeX, Org, CSV ...) über pandoc, wenn es im PATH liegt. Schreiben:
  `:saveHtml`, `:savePdf`, `:saveDocx`, `:saveEpub`, dazu `st any2html`,
  `any2pdf`, `any2md`. Alles Dokumenthafte läuft über die Naht
  `internal/doc` + `internal/docout` (docs/design/ui-schichten.md).
- Ansichten: `read`, `md`, `html`, `article` (Readability-Port mit Notbremse);
  MathML wird zu LaTeX, Fußnoten zu Markdown-Fußnoten, breite Tabellen
  senkrecht. Adressen im Text werden lesbar gekürzt (internal/urltext).
- Agenten-Modus über ACP: `st --ai live:hermes|lait|claude`, auch über ssh
  (`harness@user@host`). Freigabedialog mit Scopes in `<profil>/permissions.json`,
  Sitzungswähler für Claude/hermes/lait, Fortsetzen, Inline-Kommentare (i/o,
  ein Strg+D, Strg+Enter oder Esc merkt und schickt den Kommentar sofort),
  Nachrichten sonst per `:msg <text>`; `:` ist auch im Gespräch die
  Befehlszeile. Bildzeilen mit Pfad und Größe (nie automatisch beschrieben),
  `:focus` blendet Denken und Werkzeuge aus. Doku: docs/acp-live.md.
- MCP: st gibt dem Agenten beim `session/new` einen eigenen Server mit den
  Werkzeugen `buffer_list`, `page_read`, `page_links`, `open`, `click`, `back`
  (internal/mcp, cmd/st/mcp.go). Nur Puffer mit `:share` antworten.
- Shell-Puffer: PTY mit Jobs, Strg-Z und `:fg`, Live-Ansicht, Rohzeichen für
  laufende Programme; unter Windows über ConPTY, dort ohne Jobkontrolle.
- Mail: mutt-artige Ansicht über himalaya als Unterprozess (`internal/mail` mit
  Source-Naht und himalaya-v3-Adapter; `cmd/st/mail.go`, `mail_compose.go`).
  `:mail`, `:mbox`, Enter lesen, u/! Flags, s Anhang, n/R/F und :send.
  Abgenommen an einem IMAP/SMTP-Konto und am Gmail-Konto (Epic suntoad-eb6
  mit .1 bis .7 zu). Doku: docs/design/mail-ansicht.md.
- Screenreader-Arbeit ist fester Teil der Anzeige: stille Statuszeile, Eingabe
  ohne Volltext-Echo, zeilenweises Streaming, kurze Faltzeilen, Fenstertitel
  mit Zustandsmarke. Regeln und Messrezept: references/screenreader-terminal.md
  im Skill suntoad-development.

## Mail-Ansicht (2026-12-15)

- himalaya v3.0.0 ist der Motor, kein IMAP/SASL/SMTP-Code in suntoad; das
  Gmail-Konto hängt über einen Token-Helfer außerhalb des Repos (Gmail-API).
- Gebaut und abgenommen: `internal/mail` (Typen, Source-Schnittstelle,
  himalaya-Adapter, Fake-Binary-Tests mit example.org-Fixtures, RFC-5322-Bau),
  Mail-Puffer in `cmd/st` (`:mail`, `:mbox`, Enter lesen, Kopfblock, Text/HTML,
  Anhang speichern via :save, :seen/:mark, :page next|prev, :account, :reload,
  :back, :close, dd löscht, suchen via :search, verschieben via :move mit
  y-Bestätigung, suntoad-0f8, direkter Start `st mail [konto [postfach]]`,
  Schreiben (`:new`, `:reply`, `:forward`, `:send`; alle Mail-Aktionen als
  : Befehle, keine Tastenüberlagerung außer dd und Enter; `/` und `?` filtern
  die geladene Envelope-Seite im Puffer, leer hebt auf; `:search` bleibt die
  himalaya-Suche über die Mailbox; `st mail` ohne Argument zeigt die Konten,
  Enter öffnet INBOX direkt, `:folders` die Ordnerliste; q in einer Nachricht
  geht zurück zur Liste; Envelope-Zeile: Nummer, Absender, Betreff, Datum;
  HTML-Mail über die Engine gelayoutet (Skripte aus, kein Netz), Text nur als
  Rückfall; mehrfache Leerzeilen auf eine gefaltet; q geht eine Stufe hoch
  (Nachricht→Liste→Konten→Puffer schließen))). Gmail-`dd` behoben: das
  Himalaya-Konto `[accounts.gmail]` hat eigene Ordner-Aliase (trash=TRASH,
  sent=SENT, drafts=DRAFT, inbox=INBOX), weil der globale Alias Papierkorb
  als Gmail-Label nicht existiert; belegt mit nicht existierender ID, keine
  echte Mail gelöscht. Enter auf Links/URLs in einer Mail öffnet die Seite
  (HTML-Links und http/https in Textmails). Empfänger-Vervollständigung in To/
  Cc/Bcc per Tab aus lokalem Adressgedächtnis (`mail-addresses.json` im Profil,
  gespeist aus Envelopes, Nachrichten, gesendeten Mails). In der Mail-Ansicht
  gehen b, B und q eine Ebene hoch; Enter auf einer Anhangszeile öffnet den
  Anhang (Cache im Profil, PDF über den Dokumentleser; b, q, B, Esc und :back
  führen wieder zur Nachricht). Kontoliste prüft Konten (inaktiv markiert und
  ans Ende sortiert, kein Default-Stern mehr); :new auf der Kontoliste fragt
  nach dem Konto. Envelope-Liste sammelt Seiten kumulativ; j/Down am Ende lädt
  nach, geladene Seiten bleiben, :reload startet ab Seite 1; Löschen und
  Verschieben entfernen die Zeile lokal und setzen den Cursor auf die nächste
  Mail. PDF-Leser (pdfmd): unvollständige Flate-Streams (fehlender zlib-Trailer,
  wie PDFsharp/MigraDoc ihn schreibt) liefern den entpackten Teil statt nil,
  indirekte /Widths-Arrays werden aufgelöst, Zelltexte behalten Wortabstände,
  und goldmark rendert die erkannten Markdown-Tabellen als HTML-Tabellen; eine
  Rechnungs-PDF mit Tabellen wird dadurch über den Textlayer statt über OCR
  gelesen und zeigt alle Spalten.
  Abnahme: Testmail an das
  eigene Konto und Antwort als `Re:` mit
  Zitat gesendet und mit himalaya geprüft; Gmail: Liste, Lesen, Flag-Toggle mit
  himalaya für dieselbe ID bestätigt. Keine Adressen, Tokens oder Passwörter im
  Baum.
- Keine offenen Mail-Tickets. Threads sind mit Martin entschieden (2026-12-15):
  nein, die Liste bleibt flach. Bewusst nicht in v1: Anhang-Upload über die
  UI, Offline-Store, Hintergrund-Polling, Signatur-Anhang beim Senden.

## Zuletzt fertig (5. bis 7.12.)

- 2026-12-05, 9689be0: alle langen Flags auf Doppelstrich (`--ai`, `--plain`);
  die Einstrich-Form bleibt angenommen. Ticket suntoad-vor zu.
- 2026-12-05, c500816: Inline-Kommentare fertig - Cursor an der versprochenen
  Stelle, Hilfeseite nennt i/o und Strg+Enter, Tastaturweg mit Test und
  Rotbeweis. suntoad-15k zu.
- 2026-12-07: Martins Dogfood-Befund zu den Inline-Kommentaren behoben. Zwei
  Fehler: (1) die Kommentarzeile schloss nach Speichern und Abbruch nicht
  (`ps.Reset()` fehlte), der Eingabeblock blieb stehen - Speichern und Verwerfen
  sahen gleich aus; (2) Strg+Enter im Lesemodus sendet nur als Enter+Strg, in
  WSL kommt es aber als Strg+J an, also blieb das Senden stumm. Jetzt: Zeile
  schließt immer, Esc speichert (vims Weg aus dem Einfügen), Strg+C verwirft
  mit Meldung, Strg+J sendet wie Strg+Enter. Belegt in cmd/st/keys_test.go und
  im tmux mit einem Fake-Agenten (Speichern per Strg+D und Esc, Senden per
  Strg+J, Verwerfen per Strg+C, je mit der Prompt-Spur als Beleg).
- 2026-12-07, 19:45: Zweiter Dogfood-Befund. Ein Kommentar brauchte zwei
  Strg+Enter (erst merken, dann senden); erwartet ist einer. Jetzt merkt und
  schickt eine Bestaetigung (Strg+D, Strg+Enter, Esc) in einem Zug, sobald ein
  Agent haengt (noteComment). Damit ein verlorener Kommentar nicht mehr
  verschwindet, raeumt sendComments die Notizen erst, wenn liveSend wirklich
  hinausging; sonst bleibt der Kommentar gemerkt und die Statuszeile sagt
  "(comment kept)". liveSend meldet dafuer Erfolg oder Grund. Belegt:
  comment_test.go (TestOneStoreSendsWithAnAgent), keys_test.go, tmux-Lauf:
  ein Strg+D nach dem Tippen schickte den Kommentar sofort.
- 2026-12-07, 19:55: Martins Entscheidung zur Eingabe im Gespraech. `:` ist
  ueberall in st die Befehlszeile, auch im Gespraech; das "!" davor faellt
  weg. Nachrichten gehen per Inline-Kommentar oder per `:msg <text>`.
  `:msg` behaelt Zeilenumbrueche (ask() faltet nur echte Befehlszeilen),
  ohne Agenten sagt es, dass `:live` einen startet und `:continue` anhaengt.
  storedAgentView und der Hinweis "Message? No agent is running here" sind
  entfallen. Belegt: commands_test.go (unbekannter Befehl statt Nachricht,
  :help im Gespraech, :msg sendet und meldet den Grund, isMessageLine) und
  ein tmux-Lauf mit dem Fake-Agenten: ":hallo du" wurde als unbekannter
  Befehl gemeldet, ":msg hallo du" ging hinaus, ein zweizeiliges ":msg"
  kam mit Zeilenumbruch an.
  Offen: README.md traegt meine Aenderung am Gespraechs-Absatz im
  Arbeitsbaum, daneben die Aenderung aus der zweiten Sitzung (Engine als
  fremdes Modul, joshua als Bazaarat-Figur); beide noch nicht committet,
  damit fremde Arbeit nicht in diesem Commit landet.
- 2026-12-07, 20:15: Fortsetzen einer Sitzung, die nicht in st entstand,
  scheiterte mit "acp: Internal error (-32603)". Ursache steht in hermes'
  eigenem Log: "an editor policy is only accepted from an ACP launch, not
  cli" - hermes nimmt die MCP-Werkzeugliste nur fuer Sitzungen an, die
  selbst ueber ACP begannen; eine CLI-Sitzung lehnt sie als invalid_params
  ab, waehrend die Antwort nur "Internal error" nennt. rpcError liest jetzt
  data.details (acp.InvalidParams), und resume wiederholt den Aufruf einmal
  ohne die Server: die Sitzung behaelt ihre eigenen Werkzeuge, sts fehlen,
  und drei kurze Zeilen sagen Ursache, Bedeutung und Ausweg. Belegt:
  internal/acp/resume_test.go
  (Fake-Agent am Draht: mit Servern invalid_params, ohne geht es durch),
  von Hand gegen hermes acp (source='cli': -32603 mit Servern, OK ohne) und
  von Martin in der echten Sitzung (die vom 5.12. liess sich fortsetzen).
  Folge fuer spaeter: einer bestehenden Sitzung lassen sich keine Werkzeuge
  nachreichen. Ein generischer Server (help/run wie roderiks agent_help und
  agent_run) bleibt deshalb beim Eintrag im `session/new` - stdio statt HTTP,
  ohne Port und Token, ohne Aenderung an fremder Konfiguration. Entwurf in
  `docs/design/mcp-laufzeit.md` (08.12.), nichts gebaut (suntoad-p9f).
- 2026-12-08, 11:30: Release-Vorbereitung. `THIRD_PARTY_NOTICES.md` wird von
  `scripts/third-party-notices.py` aus dem Modulcache erzeugt: 51 Module in
  st/html2pdf/stocr, 35 verschiedene Lizenztexte, dazu die NOTICE-Dateien der
  Apache-Module (ingot, wazero, go-big2, go-images, highway, yaml). Die CI
  prueft mit `--check`, dass die Datei zum Baum passt; der Release-Workflow
  (akmesh sibling-release) packt LICENSE, NOTICE, README und
  THIRD_PARTY_NOTICES.md ins Archiv, damit die Pflichten aus NOTICE erfuellt
  sind. Release v0.1.0 ist am 08.12. gesetzt und veroeffentlicht (erster Tag;
  der Tag ist die Version, st hat keine eigene): drei Archive fuer
  linux/amd64, linux/arm64 und windows/amd64 plus SHA256SUMS, mit LICENSE,
  NOTICE, README und THIRD_PARTY_NOTICES.md darin (im Tarball geprueft).
  Naechster Tag: v0.1.1 oder v0.2.0.
- 2026-12-06, cedb3d8: der CDP-Transport (ws.go, client.go) ist eine byte-gleiche
  Kopie mit kuhl; COPIES.txt hält sha256, `scripts/cdp-sync.sh check|pull|push`,
  `TestCopiesAreMarked` schlägt bei Drift an. Bewusst kein gemeinsames Modul,
  damit kuhl suntoads Abhängigkeiten nicht mitzieht. suntoad-8jb zu.
- 2026-12-07, 2f8f432: Frame-Länge im CDP-Websocket wird vor der Allokation
  begrenzt (Ablehnung bei n < 0 oder n > 64 MiB); Test für ein Byte über der
  Grenze, für eine Länge jenseits von int und für den Normalfall. suntoad-hbe zu.
- 2026-12-07: Doku-Nachzug - README und docs/design/artikelansicht.md nennen die
  Ansicht jetzt `article` (der Code nahm seit suntoad-bw9 kein `artikel` mehr);
  drei Testreste mit kaputten Namen und probe-schreiben.txt aus dem
  Wurzelverzeichnis entfernt; HANDOFF neu geschnitten.
- 2026-12-07: privater Bezug aus Ticket 2g7.7 und History entfernt (Weg B,
  Martins Entscheidung): der Pfad eines Dokuments aus einem anderen Projekt und
  dessen Titel standen in JSONL, docs/design/rtf2html.md, docs/messungen.md und
  internal/rtfhtml/rtfhtml_test.go. Jetzt neutral ("einem DOCX aus einem anderen
  Projekt", "Ein Probedokument"). Die History wurde mit
  `git filter-repo --replace-text --replace-message` umgeschrieben: alle 3758
  Objekte geprüft, 0 Treffer; ein durch die Ersetzung leer gewordener Commit
  fiel weg, alle Hashes sind neu, .git von 41 auf 24 MB. Sicherung:
  /root/suntoad-bundles/vor-history-rewrite-2026-12-07.bundle.

Martins Entscheidungen zur Veröffentlichung (2026-12-07): die Tickets in
`.beads/` bleiben versioniert, `gc@testbild.tv` und der Name Guru Coyote bleiben
in der History, die drei Karten in `testdata/cards/` sind entfernt.

## Karten entfernt (2026-12-07)

Die drei PNGs samt der beiden Referenzdateien (`.rusto.json`, `.want.json`)
sind weg, auch `scripts/abnahme-cards.py`. Statt eines fremden Kartenscans
zeichnet `internal/ocrtest` das Testbild im Test (`TextPNG`): weisses Blatt,
zwei Zeilen Text, vierfach vergroessert - genug fuer den Detektor, wie
gemessen ("Hallo Welt", "Zweite Zeile" kommen zurueck). Umgestellt sind
`internal/ocr/engine`, `internal/browser` (picture, ocr_read) und
`cmd/stocr`; die Texte der Karte sind auch aus `internal/ocr/blocks` und der
Doku verschwunden. Die alten Messzahlen in `docs/messungen.md` bleiben als
damalige Messung stehen, mit Hinweis.

Auch die History ist bereinigt: `git filter-repo --path testdata/cards
--invert-paths` entfernte die Bilddateien, `--replace-text` die Kartentexte
(wehrhafter Freund, bekraeftigen, vielfrass, das gespiegelte Wort). Belegt: 0
Bytes PNG und 0 Treffer der Texte in allen 3772 Objekten, Commit-Zahl 379,
`.git` 21,9 MB. Sicherung vorher:
/root/suntoad-bundles/vor-karten-geschichte-2026-12-07.bundle.

## Veröffentlichungsstand (2026-12-07)

Entschieden und gebaut, nach dem Vorbild von akmesh und kuhl:

- Modulpfad `github.com/gurucoyote/suntoad`, Owner gurucoyote wie dort. Alle
  Importe umgestellt (146 Dateien), Engine jetzt `v0.49.1` aus dem Proxy,
  `replace` auf `../3rd/engine` entfernt - ein fremder Klon braucht keinen
  Nachbarbaum.
- CI: `.github/workflows/build.yaml` wie akmeshs build.yaml - gofmt mit Diff,
  Patch-Schritt (`go mod download`, dann `scripts/apply-pdfkit-patch.sh`), vet,
  Tests mit pdftotext, dann eine Matrix linux/amd64, linux/arm64,
  windows/amd64 mit Artefakten.
- Push nur auf Zuruf. Steht so in AGENTS.md (vorher: "local-only, keine
  Remotes") und im Tickets-Abschnitt.
- pdfkit-Patch nach akmesh-Regel: `docs/design/patches/README.md` erklärt
  Grundlage, Wirkung und Marker; `scripts/build.sh` ruft das Skript selbst auf;
  die NOTICE nennt die Modifikation.
- NOTICE vollständig: acht Apache-2.0-Module mit ihren NOTICE-Zeilen (purego,
  encoding, tcell, jpeg2000, highway, pprof, gobig2, wazero), ingot, yaml.v3
  (MIT+Apache), klauspost/compress (BSD+Apache), rootcerts (MPL-2.0), die
  kuhl-Kopie im CDP-Transport und die vannevar-Kopien der UI.
- LICENSE trägt "All rights reserved." wie akmesh.
- Drei absolute /root-Pfade in Tests sind relativ geworden (cmd/st/open_test,
  cmd/st/buffers_test, textlayer_test); der akmesh-shell-Pfad bleibt mit Skip.

Noch offen: erster Push (auf Zuruf), ein Frisch-Clone-Beweis im Container ohne
lokalen Modulcache, und ob danach ein Release-Tag gesetzt wird.

Veröffentlicht am 2026-12-07: https://github.com/gurucoyote/suntoad (public,
Master gepusht). Der erste CI-Lauf (workflow_dispatch, 4 Jobs) war gruen:
gofmt/vet/test 2 min 40, die drei Binaries je rund eine Minute; die Aktionen
stehen auf checkout/setup-go/upload-artifact v7, weil v4 und v5 die
Node-20-Abschaltung als Warnung meldeten.

Frisch-Klon-Beweis (2026-12-07, 14:10): `git clone` des Repos nach /tmp/frisch,
dann mit leerem GOPATH, GOMODCACHE und GOCACHE:

    go mod download                  # holt Go 1.27.4 und alle Module neu
    scripts/apply-pdfkit-patch.sh    # "applied to .../pdfkit@v0.26.0"
    go build ./...                   # rc 0
    go vet ./...                     # rc 0
    go test ./...                    # rc 0, nur ocrtest hat keine Tests
    scripts/build.sh                 # "already applied", drei Binaries
    ./st --plain testdata/probe.html # 23 Zeilen, rc 0

`git status` im Klon bleibt leer: der Patch lebt im Modulcache, nicht im Repo.
Damit ist der frühere Blocker (Engine per `replace`, pdfkit-Patch) für einen
fremden Rechner erledigt. Dauer bis zum ersten fertigen Build: gut vier
Minuten, fast alles davon Toolchain- und Modul-Download.

## Offene Tickets

Stand 2026-12-07 (bd list):

- suntoad-28h (Epic, P2): Den Browser an den Agenten geben (MCP über ACP).
- suntoad-3md (P2): MCP-Grundgerüst und Anbindung an session/new. Gebaut; offen
  ist allein der echte Hermes-Beweis durch Martin (erscheint `mcp-suntoad` in
  der Werkzeugliste, und ruft der Agent ein Werkzeug auf?). Dieses Ticket
  blockiert das Schließen der drei folgenden.
- suntoad-45r, suntoad-w71, suntoad-7vo (P2): umgesetzt (page_read/page_links,
  open/click/back, `:share`/`:share off` mit Marker "shared"), aber noch nicht
  geschlossen - Schließen hängt an 3md und k3b.
- suntoad-k3b (P2): Aufräumen in MCP - Zeitlimits, Fehlertexte, Hilfe.
- suntoad-6x6 (P2): NVDA-Durchgang des ganzen Bildschirms; braucht Martin.
- suntoad-pdk (P3): dritte Renderer-Fassung mit echtem Chrome statt Obscura.

## Nächster Schritt

1. suntoad-3md: echter Hermes-Beweis. Ein Lauf `st --ai live:hermes`, `:share`
   auf einem Puffer, dann den Agenten nach der Werkzeugliste fragen und ein
   Werkzeug aufrufen lassen. Ergebnis in 3md schreiben.
2. Danach 45r/w71/7vo und k3b schließen, dann 28h.
3. suntoad-6x6: NVDA-Durchgang des ganzen Bildschirms mit Martin.
4. suntoad-pdk: Chrome als dritte Fassung, geprüft an den sechs Naht-Punkten
   (docs/design/renderer.md).
5. Mail-Folgepunkt nach Bedarf: suntoad-5yj (Threads); Abnahme mit Martin an
   seinen Konten steht noch aus.

## Was man nicht annehmen darf

Engine und PDF

- Der Ein-Wort-Umbruch ist ein Engine-Fehler (unicode-range in @font-face wird
  ignoriert). Dokumentiert, nicht gefixt (suntoad-cp4 zu, siehe
  docs/design/engine-linewrap.md); Abnahme mit `scripts/repro-fontfaces.py`
  (braucht Netz für zwei Schriftdateien).
- Die Engine-Leseansicht verliert japanischen Text (suntoad-h9u); der CDP-Weg
  zeigt ihn.
- Die Engine ist seit dem 2026-12-07 eine Abhängigkeit wie jede andere, in
  `go.mod` auf v0.51.0 gepinnt (kein `replace` mehr). Gepatcht wird sie nicht;
  der einzige gepatchte Fremdcode ist pdfkit (`docs/design/patches/`).
- "Getaggt" ist belegt, "PDF/UA-konform" nur mit fremdem Zeugen
  (`scripts/verify-ua.sh`, podman). Ohne bekannte Sprache wird PDF/UA nicht
  behauptet. Formularfelder fehlen in der Textschicht.
- Ein Absatz über eine Seitengrenze steht als zwei P-Elemente im Baum.

CDP-Weg

- Obscuras AX-Baum ist arm (keine Überschriftsrollen, keine Zeilenboxen); Text
  und Struktur kommen aus dem DOM, der Umbruch ist unserer. InlineTextBox gibt
  es nur in echtem Chrome.
- Settle ist eine Heuristik (900 ms Untergrenze, 2,5 s Obergrenze): was später
  kommt, fehlt in der Anzeige.
- Ein Ref hält über ein Relayout, nicht über Klick oder neues Dokument; ein
  alter Ref wird abgelehnt statt irgendwohin geklickt.
- Auf 127.0.0.1:9333 antwortet Martins Chrome; nicht anfassen. Obscura wird mit
  `--allow-private-network` und `--allow-file-access` gestartet - wer es fern
  bedienbar macht, nimmt beides zurück.
- Zwei Bildschirme, zwei Zustände: Puffer, Verlauf und Leseposition gelten je
  Puffer und je Weg, nicht über `:cdp` hinweg.

Agent und Freigaben

- Ob und wann ein Agent fragt, entscheidet der Agent. st antwortet richtig, wenn
  gefragt wird; Ablehnen ist kein Wall. Gemessen: hermes schrieb nach einer
  Ablehnung über das Terminal.
- ACP kennt nur allow_once und deny; "Sitzung" und "immer" sind unsere Scopes.
- Fortsetzen einer hermes-Sitzung: bei unbekannter id legt hermes eine neue an,
  st übernimmt die zurückgegebene Kennung. Zwei Prozesse auf einer Sitzung sind
  zwei Agenten - es gibt keine Sperre, nur Sichtbarkeit (Idle-Zeit, "offen").
- MCP: nur geteilte Puffer antworten, Passwortwerte stehen nie in einer Antwort,
  Formulare füllt und sendet Martin selbst.

Shell und Plattform

- Windows: ConPTY läuft, ein echtes Vollbildprogramm (vim, less) ist dort nicht
  live belegt; keine Jobkontrolle. `scripts/winrun.sh` startet ein .exe und gibt
  das Protokoll aus, das es auf die Platte schreibt.
- Jobkontrolle wird erfragt (`set -m`-Probe); ohne sie sendet Strg-Z nichts und
  :jobs/:fg erklären sich.
- `GOOS=darwin` bricht in internal/render/cdp/process_unix.go an Pdeathsig.

Anzeige

- Beim Betreten der siebten Eingabezeile liest NVDA den Text einmal vor - das ist
  die Grenze des festen Blocks (inputBlockRows = 6, cmd/st/main.go).
- Eine Zeile kann breiter als das Fenster sein (lange Wörter werden nicht
  geschnitten). Kinsoku fehlt.
- Regeln und Messrezept für die Anzeige zuerst lesen:
  references/screenreader-terminal.md im Skill suntoad-development.

## Prüfen und bauen

    export GOTOOLCHAIN=auto
    gofmt -l .
    go build ./... && go vet ./... && go test ./...
    GOOS=windows go build ./...
    scripts/build.sh            # st, html2pdf, stocr ins Wurzelverzeichnis
    scripts/apply-pdfkit-patch.sh --check   # nach frischem Modul-Cache
    scripts/verify-ua.sh        # PDF/UA mit veraPDF (podman)
    scripts/cdp-sync.sh check   # CDP-Transport gegen kuhl
    scripts/repro-fontfaces.py  # Engine-Ein-Wort-Fehler
    scripts/winrun.sh EXE       # Windows-Programme prüfen

Letzter Lauf 2026-12-07: gofmt leer, build und vet grün, `go test ./...` 46
Pakete ok, Windows-Build grün, Binaries nach `scripts/build.sh` vom selben Tag.
staticcheck und govulncheck sind auf diesem Rechner nicht installiert; ihre
früheren Läufe waren leer.

## Wo was steht

- `docs/messungen.md`: alle Messzahlen mit dem Befehl, der sie erzeugt hat.
- `docs/design/`: tagged-pdf, renderer, terminal-browser, artikelansicht,
  ui-schichten, pdf-forms, rtf2html, engine-linewrap, convert-commands,
  pandoc, mcp-browser, mcp-laufzeit, ui-aus-vannevar, ocr.
- `docs/acp-live.md`: ACP-Server und ihre Fähigkeiten.
- `docs/handoff-archiv.md`: die Chronik bis 2026-12-05.
- Tickets: bd in `.beads/`, Präfix `suntoad`, immer `--no-daemon`; vor dem
  Commit `bd export -o .beads/issues.jsonl --no-daemon`.
