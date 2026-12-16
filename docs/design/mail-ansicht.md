# Mail-Ansicht in st: himalaya als Motor

Stand: 2026-12-15, Abend. Gebaut, abgenommen und gemessen; das Dokument ist
Plan und Messprotokoll. Anlass ist Martins Auftrag vom selben Tag: eine
Ansicht in st, die sich wie mutt bedient; der eigentliche Mail-Client muss
nicht Teil von suntoad sein, st bildet die UI.

Tickets: Epic `suntoad-eb6` mit `suntoad-eb6.1` bis `.7`. Alles hier ist am
Gerät gemessen, die Befehle und Ergebnisse stehen dabei.

## Ziel und Form

st fragt himalaya als Unterprozess mit `--json`, liest die Antwort und malt
Zeilen in einen Puffer - wie es CDP-Seiten oder Shell-Puffer tut. himalaya
bleibt draußen: kein IMAP-, SASL- oder SMTP-Code in suntoad, keine Passwörter
im suntoad-Baum, und dieselbe Anbindung trägt unter Linux und Windows
(himalaya hat einen offiziellen x86_64-windows-Build).

Der Weg, der 2026-12-15 geprüft wurde:

- himalaya v2.1.0 liegt als statisches musl-Binary in `/usr/local/bin`, 15,9 MB.
- v3.0.0 (26.11.2026) lädt die bestehende `~/.config/himalaya/config.toml`
  unverändert: `account list` zeigt vier Konten, eines davon als default;
  `account check --json` meldet IMAP und SMTP je `ok`.
- `himalaya --version` in v3: `+gmail +imap +jmap +maildir +mbox +msgraph +pimdir +rustls-ring +sieve +smtp`.
- Startkosten: `account list` 0,00 s; Gmail `mailbox list --json` 0,4 bis 0,6 s;
  Gmail `envelope list -s 5 --json` 0,6 bis 1,6 s (inklusive Token-Abruf über
  das Hilfsskript); `envelope list -s 50 --json` am 15.12. dreimal gemessen:
  Gmail 2,29 bis 3,15 s, ein IMAP-Konto 0,33 bis 0,34 s; Gmail `message read`
  0,72 bis 0,86 s.

## Was v3 gegenüber v2 ändert (MIGRATION.md, gelesen)

- Unbekannte Konfigurationsschlüssel brechen den Ladevorgang ab; mehrere
  Konten mit `default = true` werden abgelehnt. Die vorhandene Config erfüllt
  beides (nur ein Konto ist default, Laden lief).
- Textausgabe ist jetzt eine Zeile je Eintrag ohne Rahmen, Farbe, Kopfzeile;
  für Frontends ist `--json` der Weg (camelCase-Schlüssel, `null` statt
  leerer Werte, stabile `code`-Felder im Fehlerobjekt).
- `message read --json` liefert Envelope plus eine Ansicht (`headers`, `text`,
  `html`, `parts`) auf jedem Backend; `message read --raw` liefert die Bytes
  als base64.
- Neu: `himalaya repl`, `himalaya mcp` (standardmäßig nur lesende Werkzeuge,
  `--allow-write`, `--allow-send`), `himalaya json-schema <DIR>` für alle
  Ausgaben, `account capability` (was das Backend je Fähigkeit kann).
- Entfallen: Assistent (`configure`), `m2dir`, Farb- und Tabellenoptionen,
  `-w/--max-width`, `HIMALAYA_CONFIG`.

## Gmail über gws: geht, mit einem Token-Helfer

Befund am Gerät (2026-12-15):

- `gws` ist Version 0.22.5 (googleworkspace/cli), konfiguriertes
  Gmail-Konto (Adresse nicht im Repo), eigenes GCP-Projekt, Scope u. a.
  `https://www.googleapis.com/auth/gmail.modify`, `gmail.googleapis.com` in
  den aktivierten APIs, Refresh-Token vorhanden.
- `gws auth export --unmasked` druckt ein `authorized_user`-JSON
  (`client_id`, `client_secret`, `refresh_token`), keinen Access-Token.
- Ein Helfer, der damit bei `https://oauth2.googleapis.com/token` einen
  Access-Token holt, bekommt einen gültigen Token (3599 s, Scope enthält
  `gmail.modify`); `getProfile` liefert die Konto-Adresse und Zählerstände
  (nicht im Repo hinterlegt).
- himalaya v3 mit `gmail.auth.token.command = <Helfer>`: `mailbox list --json`
  liefert 24 Labels, `envelope list -s 2 --json` liefert Envelopes,
  `account check --json` meldet `gmail` `ok`.
- Fähigkeiten des Gmail-Backends laut `account capability`: Liste, Suche (Wörter
  und Phrasen wie das Gmail-Suchfeld, kein Prefix), `flags.seen`, `flagged`,
  `important`, `message.read/move/trash`, `attachment.list` jeweils `full`;
  `flags.answered` und `flags.draft` `none`; Sortierung nur auf der geholten
  Seite; `hasAttachment` war in der Envelope-Liste `null`.
- Also: das Gmail-Backend ist für die Ansicht tauglich. Für den Versand mit
  `gmail.modify` deckt der Scope Senden ein. Nebenweg wäre IMAP/SMTP mit einem
  Google-App-Passwort, das aber im Google-Konto angelegt werden müsste.

## Der Schnitt

Neues Paket `internal/mail` mit einer kleinen Schnittstelle in unserer Sprache
und einem Adapter für himalaya; `cmd/st` kennt nur die Schnittstelle, wie bei
`pageSource`. `account list` von himalaya gibt keine E-Mail-Adresse aus, deshalb
trägt `Account` Name, Default und Backends; Flags sind IANA-Namen.

    type Account struct { Name string; Default bool; Backends, NotBuilt []string }
    type Mailbox struct { ID, Name, Role string; Total, Unread int }
    type Envelope struct { ID, MessageID string; InReplyTo, Flags []string
                           Subject string; From, To []Address; Date time.Time
                           Size int; HasAttachment bool }
    type Message struct { Envelope; Headers Headers; Text, HTML string; Parts []Part }

    type Source interface {
        Accounts(ctx) ([]Account, error)
        Mailboxes(ctx, account string) ([]Mailbox, error)
        Envelopes(ctx, account string, opts ListOptions) (Page, error)
        Read(ctx, account, mailbox, id string) (Message, error)
        SetFlag(ctx, account, mailbox string, ids []string, flag string, on bool) (FlagResult, error)
        Move(ctx, account, mailbox string, ids []string, to string) (int, error)
        Delete(ctx, account, mailbox string, ids []string) (DeleteResult, error)
        Send(ctx, account string, raw []byte) (Receipt, error)
        Attachments(ctx, account, mailbox, id string) ([]Part, error)
        Download(ctx, account, mailbox, id, partID string, w io.Writer) (int64, error)
    }

`ListOptions` trägt Mailbox, Query (leer: Liste, sonst `envelope search`),
Seite, Seitengröße, Page-Token und HasAttachment. `Download` schreibt die
Bytes eines Teils in einen `io.Writer` (der Adapter nutzt `--stdout`); die
Ablage entscheidet der Aufrufer.

Der himalaya-Adapter ruft `<himalaya> [-a account] <cmd> --json` (Binary aus
`PATH` oder `ST_HIMALAYA`, Config bleibt die von himalaya selbst) und parst die
v3-Formen. Fehler: Exit-Status und das `code`-Feld aus dem Fehlerobjekt (laut
`himalaya-error`-Schema), nicht der Text. Tests laufen gegen ein Fake-Binary mit
festen JSON-Fixtures; die Fixtures werden aus `himalaya json-schema` bzw. echten
Ausgaben von v3.0.0 geschnitten. Version pinnt der Adapter in der Doku auf
v3.0.0; ein Hauptversionssprung wird gegen das Schema geprüft.

## Umsetzung

- suntoad-eb6.1 (2026-12-15): himalaya v3.0.0 installiert, v2.1.0 unter
  `/usr/local/bin/himalaya-2.1.0` gesichert. Release-Tarball
  `himalaya.x86_64-linux.tgz` SHA-256
  `508514408465f03578b36d2c57e7ad5bbcfd023193931d7524a3a36664a2128b`,
  Binary SHA-256 `34c7652c17cea256874144ac203606509a800a720f6b59c7efe804f7be735804`.
  `account check --json`: drei Konten ok (imap und smtp); ein Konto
  scheitert (IMAP AUTHENTICATE PLAIN failed, SMTP 535), mit der alten
  v2.1.0 aber genauso - bestehendes Zugangsdatenproblem, kein Upgrade-Fehler.
- suntoad-eb6.2 (2026-12-15): Gmail-Konto `gmail` (Adresse nicht im Repo) über
  das Gmail-Backend angebunden; Token aus
  `~/.config/himalaya/gws-token.sh` (aus `gws auth export --unmasked` und dem
  Token-Endpunkt, Modus 700, keine Secrets in der Config). Geprüft:
  `account check -a gmail --json` ok (0,45 s), `mailbox list --json` 24 Labels,
  `envelope list -s 3 --json` liefert Envelopes.
- suntoad-eb6.3 (2026-12-15): Paket `internal/mail` gebaut (`mail.go` mit Typen,
  Schnittstelle und `Error` samt Code; `himalaya.go` mit dem Adapter für
  himalaya 3, `--json`, Fehlercode aus dem JSON-Fehlerobjekt, Receipt- und
  Item-Fehler auch bei Exit 3). Tests laufen gegen ein Fake-Binary (TestMain,
  Fixtures in `testdata`, example.org), ohne Netz. Gegenprobe am echten v3:
  Konten, 24 Gmail-Mailboxen, Envelopes, Lesen einer Nachricht (Längen und
  Teile), `go test ./internal/mail/` grün.
- suntoad-eb6.4 (2026-12-15): Mail-Puffer in `cmd/st/mail.go`: `:mail [account]`
  listet Konten oder Postfächer, `:mbox <name>` die Envelopes (50 je Seite),
  Enter steigt eine Ebene tiefer (Konto -> Postfach -> Nachricht, Letzteres
  folgt mit eb6.5), `r` lädt die Ebene neu, `a` geht zum nächsten Konto, `q`
  schließt den Mail-Puffer (letzter Puffer: Hinweis auf `:q`). Seiten sind
  `browser.BuiltPage` mit URL `mail:...`; die Zeilen-Zuordnung liegt in
  `mailView`, am Buffer, und wird bei jeder anderen Seite fallen gelassen.
  Tests mit Fake-`mail.Source` in `cmd/st/mail_test.go`; Gegenprobe im echten
  st per tmux (Konten -> Postfächer). `go test ./...`, `go vet ./...`,
  `scripts/build.sh` grün.
- suntoad-eb6.5 (2026-12-15): Nachricht lesen in `cmd/st/mail.go`. Enter auf
  einer Envelope öffnet die Nachricht: Betreff als Überschrift, Kopfblock
  (From, To, Cc, Date, Attachments), Anhangszeilen (Name, Typ, Größe dezimal
  mit Komma), dann Text; ohne Text wird HTML über `internal/htmlmd` als Text
  gezeigt, keine fremden Abrufe. `s` speichert den Anhang unter der Zeile am
  Cursor (bei genau einem Anhang auch ohne Cursor) nach Eingabe eines Pfades,
  mit `O_EXCL` gegen Überschreiben und ohne halbe Datei bei Fehlern. `u`
  setzt/entfernt seen, `!` flagged, Antwort und Zählung auf der Statuszeile,
  Seite neu gezeichnet; `q`, `B` und Esc gehen zur Envelope-Liste zurück und
  laden sie neu. `u`, `!`, `s` laufen in `dispatch` vor der Keymap, weil `!`
  sonst der Sprung zu Überschrift 1 ist. Tests mit Fake-Quelle für Lesen,
  reine HTML-Mail, Flags, Speichern (auch kein Überschreiben, kein Rest bei
  Downloadfehler), `message-not-found` und Rückkehr. Abnahme an einer echten
  Nachricht: `!` setzt flagged, `himalaya envelope list --json` zeigt es,
  zweites `!` entfernt es wieder. `go test ./...`, `go vet ./...`,
  `scripts/build.sh` grün.
- suntoad-eb6.6 (2026-12-15): Schreiben, Antworten, Weiterleiten in
  `cmd/st/mail_compose.go`. `n` neu, `R` antworten, `F` weiterleiten öffnen
  eine Vorlage (From, To, Cc, Subject, Leerzeile, Text; Antwort zitiert mit
  `> `, Betreff `Re:`, Weiterleitung mit Original-Kopfblock und `Fwd:`) im
  vorhandenen Editor-Puffer. `:send` liest die Kopfzeilen zurück (Adressen
  über `net/mail`, Subject RFC-2047), füllt ein leeres From über
  `Source.Sender` (der Adapter fragt `himalaya message compose --json`, weil
  `account list` keine Adresse trägt), baut mit `mail.BuildMessage`
  (`internal/mail/rfc5322.go`) die RFC-5322-Nachricht mit CRLF, Date,
  Message-ID und UTF-8-Text und fragt einmal; nur `y` schickt. Receipt (id,
  sent, saved, queued, errors) oder Fehlercode auf der Statuszeile, der
  Compose-Puffer schließt sich danach. `n`, `R`, `F` laufen wie `u`, `!`, `s`
  vor der Keymap. Tests: Vorlagen (Re:/Fwd:, Kopfzeilen, Zitat, HTML-Zitat),
  Kopfzeilen-Parser samt Fehlern, BuildMessage-Roundtrip, Senden mit
  Bestätigung, Receipt, `recipient-refused`, Compose-Tasten. Abnahme echt:
  Testmail an das eigene Konto gesendet und in himalaya gesehen, Antwort mit
  Zitat gesendet und als `Re:` mit `>`-Zitat in himalaya gelesen.
  `go test ./...`, `go vet ./...`, `scripts/build.sh` grün.
- suntoad-eb6.7 (2026-12-15): Abnahme an echten Konten. IMAP/SMTP-Konto
  (default): Liste, Nachricht lesen, `!` flagged setzen und entfernen (mit
  `himalaya envelope list --json` gegengeprüft), Testmail an das eigene Konto
  gesendet (Statuszeile `sent=true`, Mail im INBOX von himalaya gesehen),
  Antwort mit `R` als `Re:` mit `>`-Zitat gesendet und in himalaya gelesen.
  Gmail-Konto: 50 Envelopes gelistet, Nachricht gelesen (Kopfblock), `!`
  flagged gesetzt und entfernt, beides mit `himalaya envelope list -a gmail
  --json` für dieselbe ID bestätigt; der Gmail-Adapter liefert `saved=false`
  beim Senden (keine save-copy-Konfiguration). Keine Geheimnisse, Tokens oder
  echten Adressen im Baum oder in Fixtures (Grep leer; Fixtures nur
  example.org); `go test ./...`, `go vet ./...`, `scripts/build.sh` grün.
- suntoad-4lp (2026-12-15): Seitenblättern in der Envelope-Liste. `:mbox`
  holt die erste Seite (50 Envelopes); die Statuszeile nennt `] next page`
  und `[ page before` mit der Seitenzahl, der Titel trägt `page N` ab Seite 2.
  `]` folgt `nextPage` mit `PageToken`, legt den Token der alten Seite auf
  den Verlauf, `[` geht zurück; `r` lädt die Seite in der Ansicht neu, `B`
  und `q` aus der Nachricht kehren auf dieselbe Seite zurück, `:mbox` beginnt
  wieder auf Seite 1. Am echten Konto read-only mit `PageSize: 2` geprüft:
  `nextPage` gesetzt, Seite 2 liefert andere IDs; Test `TestMailPaging` mit
  Fake-Quelle.
- suntoad-0f8 (2026-12-15): Suchen, Verschieben, Löschen im Mail-Puffer. `/`
  auf der Envelope-Liste fragt eine himalaya-Abfrage ab (leer beendet die
  Suche, `:mbox` ebenso); das Ergebnis ist eine gewöhnliche Envelope-Liste mit
  `ListOptions.Query`, die `r`, `]`/`[` und `B` behalten, Titel `Mail: search
  "…" in …`, Status `N matches for …`. `m` fragt das Zielpostfach und zeigt
  `move "<Betreff>" to <Ziel>? y confirms`, `d` zeigt `delete "<Betreff>"? y
  confirms`; nur `y` handelt, jede andere Taste bricht ab. Nach Erfolg wird
  die Liste neu geladen (aus der Nachricht zurück zur Liste; eine leere letzte
  Seite geht eine Seite zurück), die Statuszeile nennt `moved N message(s) to
  …` oder `deleted N message(s) (moved-to-trash)`; Fehler des Motors stehen
  dort im Klartext. `m`/`d` wirken auf die Zeile unter dem Cursor oder auf die
  offene Nachricht. Read-only am echten Konto geprüft: die Suche liefert die
  erwarteten Treffer; Tests `TestMailSearch`, `TestMailMoveDelete`,
  Adaptertests für Move/Delete bestehen weiter.
- suntoad mail-start (2026-12-15): `st mail [konto [postfach]]` startet direkt
  in der Mail-Ansicht, ohne Webseite: ohne Argument Standardkonto/INBOX, ein
  Argument Konto/INBOX, zwei Argumente Konto/Postfach (`mailStart` über
  `mboxCommand`; `--plain`/`--pdf` abgelehnt, mehr als zwei Argumente Usage).
  `reflow` legt eine Mail-Seite nach Größenänderung neu aus (Konten,
  Postfächer, Envelopes, Nachricht), statt wie bei anderen gebauten Seiten auf
  die Profil-Historie zu fallen. Test `TestMailStart` inklusive `reflow`;
  echte tmux-Probe `./st mail` zeigt `Mail: INBOX (...)` und die Envelopes.
- Nachtrag 2026-12-15: Die Taste `n` für eine neue Mail ist entfernt (n bleibt
  das normale n, der nächste Suchtreffer). `:new` in der Mail-Ansicht öffnet
  die Vorlage für eine neue Mail; außerhalb der Mail-Ansicht bleibt `:new` der
  leere Textpuffer (`cmd/st/commands.go`). Test `TestNewCommandOnEnvelopeList`
  prüft beides.
- Nachtrag 2026-12-15 (Befehlsliste): Alle direkten Mail-Aktionen sind jetzt
  Doppelpunkt-Befehle; nur dd (löschen, erster d fragt, zweiter d innerhalb
  von zwei Sekunden löscht) und Enter/Esc bleiben Tasten, j/k/Leertaste/b
  sind die normalen Lesetasten. Befehle: `:new`, `:reply`, `:forward`, `:seen`,
  `:mark`, `:save <pfad>`, `:move <postfach>`, `:search <text>`, `:page
  next|prev`, `:account`, `:reload`, `:back`, `:close`, `:send`. Die alten
  Mail-Belegungen von u, !, s, R, F, ]/[ , /, m, a, r, B und q sind entfernt;
  diese Tasten haben wieder ihre normale st-Bedeutung (oder sind frei).
  Tests: `TestMailFlagsToggle` über :seen/:mark, `TestMailPaging` über :page,
  `TestMailSearch` über :search/:reload, `TestReplyKeyOpensCompose` prüft, dass
  R nichts mehr öffnet und :reply es tut, `TestMailMoveDelete` über dd und
  :move; Hilfe, README und HANDOFF nachgezogen.
- Nachtrag 2026-12-16 (/ und ? als Bufferfilter): `searchPrompt` schickt
  `/`, `?`, `\` und `|` auf der Envelope-Liste an `mailFilterPrompt`: derselbe
  Prompt mit Suchhistorie, aber der Ausdruck filtert die geladene Seite
  (`allRows`/`allTargets`) nach Teilstring (case-insensitiv) oder Regex; der
  Rest bleibt in der Liste, leere Eingabe hebt den Filter auf. Titel und
  Status nennen Filter und Trefferzahl ("N of M envelopes (filter ...)");
  `:reload`, `:page` und Zurück von einer Nachricht behalten den Filter,
  `:search`/`:mbox` setzen ihn zurück. Der Filter fragt nie den Motor. Test
  `TestMailFilter` (keine Engine-Aufrufe, Enter auf gefilterter Zeile,
  Regex-Fehler, keine Treffer, leeren, Regex über beide Zeilen, `:search`
  löscht Filter).
- Nachtrag 2026-12-16 (Navigation und Zeilen): `st mail` ohne Argument zeigt
  jetzt die Kontenliste; Enter auf einem Konto öffnet direkt dessen INBOX
  (nicht mehr die Postfachliste). `:folders [konto]` öffnet die Postfachliste
  des Kontos in Ansicht, des Kontos unter dem Cursor auf der Kontenliste oder
  des genannten Kontos. In einer Nachricht führt q wie Esc und `:back` zurück
  zur Envelope-Liste; in der Liste bleibt q ohne Wirkung. Eine Envelope-Zeile
  ist jetzt Nummer auf der Seite, Absender, Betreff, dann Datum und Marken.
  Tests: `TestMailStart`, `TestMailAccountsAndDrillDown` (Enter→INBOX,
  `:folders`→Postfächer), `TestMailBackFromMessage` über q,
  `TestMailEnvelopeRow` (Reihenfolge).
- Nachtrag 2026-12-16 (HTML-Ansicht und Leerzeilen): HTML-Mails werden jetzt
  von derselben Engine wie Webseiten gelayoutet (`browser.LoadHTML` über eine
  eigene Session in `cmd/st/mailhtml.go`: `DisableJS` an, Transport lehnt
  jeden Abruf ab), und HTML hat Vorrang vor text/plain; fehlt der Layout-Erfolg,
  fällt der Text oder `internal/htmlmd` ein. Mehrfache Leer- oder
  Leerzeichenzeilen werden über `collapseBlankLines` auf eine zusammengezogen,
  leere Ränder am Body fallen weg; nur der Body wird gefaltet, damit die
  Anhangszeilen-Indizes für `:save` stimmen. Tests `TestMailHtmlRenderedView`
  (HTML vor Text, Heading/Liste/Link, kein Markup/Markdown, Skripttext weg,
  keine Leerzeilenläufe), `TestMailBlankLinesCollapsed`,
  `TestMailHtmlOnlyUsesHTMLMD`.
- Nachtrag 2026-12-16 (q-Leiter): q in der Mail-Ansicht geht eine Stufe hoch:
  Nachricht→Envelope-Liste (`mailBackToEnvelopes`), Envelope-Liste oder
  Postfachliste→Kontenliste (`mailAccounts`), Kontenliste→Mail-Puffer
  schließen (`mailClose`, bei letztem Puffer die Meldung „last buffer - :q
  quits st“). Außerhalb der Mail-Ansicht bleibt q ohne Wirkung. Statuszeilen
  nennen q (Envelope: „q accounts“, Ordner: „q accounts“, Konten: „q closes“);
  `r reloads` in Such-/Filterstatus durch `:reload` ersetzt. Test
  `TestMailQHierarchy` (Nachricht→Liste→Konten→Puffer zu; Ordner→Konten).
- Nachtrag 2026-12-16 (Gmail dd): `message delete` nimmt den Papierkorb aus
  `mailbox.alias.trash`; der globale Alias `Papierkorb` der IMAP-Konten
  existiert als Gmail-Label nicht, deshalb scheiterte `dd` an
  `mailbox-not-found: Gmail has no label 'Papierkorb'`. Im Konto `[accounts.gmail]`
  stehen jetzt account-lokale Aliase (`inbox=INBOX`, `sent=SENT`, `drafts=DRAFT`,
  `trash=TRASH`); das überschreibt den globalen Alias nur für Gmail. Belegt mit
  einem nicht existierenden ID-Aufruf (`999999999`): vorher `mailbox-not-found`,
  danach `action=moved-to-trash` mit `message-not-found` nur für die ID;
  `account check -a gmail` bleibt ok. Kein Code geändert, keine echte Mail
  gelöscht.
- Nachtrag 2026-12-16 (Links in Mails): Enter auf einer Nachricht prüft jetzt
  zuerst `currentLink()`: ein Link aus dem HTML-Layout oder eine per
  `plainLinks` gefundene http/https-URL in Textmails geht durch `a.open` wie
  auf jeder Seite (Link-Zeilen werden mit `Links` an die BuiltPage gereicht);
  erst danach greifen die Zeilen-Zuordnungen für Anhänge/Konten/Postfächer.
  Tests `TestMailEnterOpensHTMLLink` und `TestMailEnterOpensPlainURL` mit
  einem Test-Renderer, der kein Netz berührt.
- Nachtrag 2026-12-16 (Empfänger-Vervollständigung): `cmd/st/mail_addr.go`
  sammelt Adressen (Name, Adresse, Zähler, letzte Sichtung) aus geladenen
  Envelopes (`mailEnvelopesAt`), geöffneten Nachrichten (`mailRead`), dem
  Absender beim Compose-Start und erfolgreich gesendeten To/Cc/Bcc
  (`mailSendNow`). Die Liste liegt pro Konto in `mail-addresses.json` im
  suntoad-Profil (0600, atomar geschrieben, max. 1000 je Konto); ohne Profil
  (Tests) nur im Speicher. Tab im Compose-Editor (`insertKey`) ruft auf
  To/Cc/Bcc `tryCompleteRecipient`: Präfixsuche über Name oder Adresse,
  Sortierung nach Zähler, Datum, Adresse; Einfügen als `Name <adresse>`,
  wiederholtes Tab schaltet die Treffer, Statuszeile nennt `i/n`; kein Treffer
  meldet und lässt den Text stehen; andere Zeilen behalten Tab. Tests
  `TestAddressBookRememberSortPersist`, `TestMailRemembersAddresses`,
  `TestComposeRecipientCompletion`.
- Nachtrag 2026-12-16 (b zurück, Anhang lesen): `mailBackStep`/`mailUp` in
  `cmd/st/keys.go` sind der gemeinsame Aufstieg für b, B und q (Nachricht ->
  Liste -> Konten -> Puffer schließen); b bleibt außerhalb der Mail-Ansicht
  Seite aufwärts. Enter auf einer Anhangszeile (`mailEnter`, `row.part`)
  ruft `mailReadAttachment`: lädt die Bytes über `Source.Download` in
  `<profil>/mail-attachments/` (0600, Name bereinigt, Endung aus Dateiname
  oder MIME) und öffnet die Datei über `a.open`, also mit denselben
  Dokumentlesern wie `st datei.pdf`; `:save` schreibt weiterhin eine eigene
  Kopie mit O_EXCL. Alle umgebrochenen Zeilen einer Anhangszeile zeigen auf
  denselben Part. Tests `TestMailBWalksUp`, `TestMailOpenAttachment` (mit
  Test-Renderer und Download-Fake).
- Nachtrag 2026-12-16 (Rückkehr aus PDF/Link): `setPage` löst die Mail-Ansicht
  nicht mehr vom Puffer, wenn eine andere Seite (Anhang, Link) in den Vordergrund
  kommt; `mailHere` antwortet weiter nur auf der Mail-Seite selbst.
  `mailHistoryTop` erkennt die Mail-Seite direkt im Verlauf;
  `mailBackStep` nutzt sie für b/q/B und `escape` nimmt sie vor der
  Built-Prüfung für Esc. So führen b, q, B, Esc und :back aus dem PDF oder
  einer Linkseite zurück zur Nachricht, und die Mail-Tasten sind danach
  wieder aktiv. Tests in `TestMailOpenAttachment` und
  `TestMailEnterOpensHTMLLink`.
- Nachtrag 2026-12-16 (Kontenprüfung, Auswahl, kein Standardstern):
  `mail.Source.Check` und `Himalaya.Check` lesen `account check --json` (auch
  bei Exit 3); `accountStates` prüft alle Konten parallel.
  `mailAccounts` markiert Fehlschläge mit `(inactive: backend code)` und
  sortiert inaktive stabil ans Ende; Titel/Status zählen sie. Das
  Default-Sternchen ist entfernt; `startCompose` nimmt ohne Konto keinen
  Default mehr, sondern verlangt die Auswahl. `:new` auf der Kontoliste setzt
  `pickAccount` und öffnet die Liste als Auswahl (`Mail: new mail - choose
  account`), Enter startet Compose mit dem Zeilenkonto. Tests
  `TestAccountCheck`, `TestMailAccountsInactiveMarkedAndLast`,
  `TestNewWithoutAccountChooses`.
- Nachtrag 2026-12-16 (kumulative Seiten, Nachladen beim Navigieren):
  `mailView` hält `pageTokens`/`pageStarts`; `mailLoadPage` appends an
  `allRows/allTargets` an. `:page next` springt zu geladenen Seiten oder lädt
  an; `:page prev` bewegt nur Cursor/Seite, ohne Engine-Aufruf. `moveDown` und
  `pageDown` rufen `mailLoadAtBottom` am Listenende: nächste Seite laden, Cursor
  auf deren erste Zeile (`loaded page N`). `mailBackToEnvelopes` zeichnet die
  geladene Liste ohne Fetch neu und stellt den Cursor über `listRow` wieder
  her; `:seen`/`:mark` aktualisieren die geladene Zeile lokal. `:reload` lädt
  frisch ab Seite 1; Löschen/Verschieben entfernen die Zeile lokal aus
  `allRows/allTargets` (Seiten bleiben, `pageSizes` schrumpft, Cursor auf die
  nächste Mail; bei leerem Listenende wird die nächste Seite geladen). Tests
  `TestMailPaging`, `TestMailLoadNextOnDown`, `TestMailDeleteOnLoadedPage`,
  `TestMailBackFromMessage`.

## Aufgaben

Stand 2026-12-15: Aufgaben 1 bis 7 sind umgesetzt und abgenommen.

1. (suntoad-eb6.1) himalaya auf v3.0.0 heben: Release `himalaya.x86_64-linux.tgz`
   laden, Binary nach `/usr/local/bin/himalaya`, die v2.1.0 vorher als
   `/usr/local/bin/himalaya-2.1.0` sichern, SHA-256 notieren. Abnahme:
   `himalaya --version` meldet v3.0.0, `account list` zeigt vier Konten,
   `account check --json` ist für alle vier Konten ok (nur Verbindungstest,
   kein Abruf), `st`-Tests unberührt.
2. (suntoad-eb6.2) Gmail-Konto über gws anbinden: Token-Helfer unter
   `~/.config/himalaya/` (nutzt `gws auth export --unmasked` und den
   Token-Endpunkt; keine Secrets in der Config), Konto `gmail` mit
   `gmail.user-id` und `gmail.auth.token.command` in die himalaya-Config.
   Abnahme: `account check`, `mailbox list --json`, `envelope list -s 5 --json`
   und `message read --json` einer Nachricht laufen; Helfer ist dokumentiert
   (Abhängigkeit: gws, python3 oder curl).
3. (suntoad-eb6.3) `internal/mail`: Typen, Schnittstelle, himalaya-Adapter,
   Fehler-Codes, Fake-Binary plus Fixtures. Abnahme: `go test ./internal/mail/...`
   deckt Liste, Suche, Lesen, Flags, Verschieben, Löschen, Senden, Anhänge ab.
4. (suntoad-eb6.4) Mail-Puffer in st: neuer Buffer-Typ `mail`, `:mail`
   öffnet Account-Liste, `:mail <account>` die Mailbox-Liste, `:mbox <name>`
   die Envelope-Liste (eine Zeile je Nachricht: Flagzeichen, Datum, Von,
   Betreff; Umbruch auf Spaltenbreite), Cursor, `Enter` öffnet, `r` refresht,
   `a` wechselt Account, `q` schließt. Kein Hintergrund-Polling. Abnahme:
   Tests mit Fake-Binary, dann ein Lauf gegen die INBOX eines IMAP-Kontos.
5. (suntoad-eb6.5) Lesen: Kopfblock (Von, An, Cc, Datum, Betreff, Anhänge),
   Text bevorzugt; HTML über `internal/htmlmd` als Text, keine fremden Abrufe;
   Anhänge als Zeilen mit `s` speichern; `u`/`!` setzen Flags. Abnahme:
   Nachricht lesen, Flag setzen und prüfen, dass himalaya es zurückmeldet.
6. (suntoad-eb6.6) Schreiben: `n` neu, `R` antworten, `F` weiterleiten - Vorlage
   im vorhandenen Editor-Puffer (Kopfzeilen plus zitierter Text), `:send`
   schickt nach Bestätigung und zeigt das Receipt (`id`, `sent`, `queued`,
   `errors`). Abnahme: Testnachricht an das eigene Konto, Antwort auf eine
   Nachricht.
7. (suntoad-eb6.7) Abnahme und Doku: Durchgang an einem IMAP/SMTP-Konto und am gmail
   (Gmail-API), `accounts`-Wechsel, keine Geheimnisse im Baum, README/HANDOFF
   aktualisiert, Messungen in dieses Dokument.

## Grenzen (v1)

- Keine Thread-Bäume: Envelope-Liste flach, neueste zuerst. Gmail liefert
  `threadId` nur über die protokollspezifische API, nicht in der einheitlichen
  Envelope-Form. Entschieden mit Martin am 2026-12-15: keine Threads, die
  Liste bleibt flach (suntoad-5yj geschlossen).
- Kein Offline-Store, kein Hintergrund-Polling/IDLE (Screenreader soll nicht
  endlos Vorgelesenes bekommen), kein Synthese-Editor mit Anhängen über UI
  (Anhänge zunächst per Ablagepfad/Kommando).
- Kein eigenes IMAP/SMTP in suntoad. Der Code in kleinkai
  (`internal/transport/email.go`, go-imap/v2 und go-message, MIT) bleibt
  Vorlage, falls himalaya später ersetzt werden muss; er hängt dort an
  `bus.Message` und ist nicht importierbar.
- Gmail-Einschränkungen des Backends: `answered`/`draft` keine Flags,
  Sortierung nur auf der geholten Seite, Suche ohne Prefix, `hasAttachment`
  im Listing `null`.
- Kein Signatur-Anhang beim Senden: `message send` bekommt die rohe
  Nachricht, die Signatur aus der himalaya-Konfiguration wird nicht ergänzt.
- Bewusst entfallen in v1: Anhang-Upload über die UI, Thread-Bäume,
  Offline-Store, Hintergrund-Polling/IDLE, eigener IMAP/SMTP-Client in
  suntoad (kleinkai-Code bleibt Vorlage, hängt dort an `bus.Message`).
