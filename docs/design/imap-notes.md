# IMAP-Apple-Notes aus st

Stand: 2026-12-16. Entwurf und Plan; nichts davon ist gebaut.

Epic: `suntoad-dqh`. Pakete: `suntoad-dqh.1` (Format), `suntoad-dqh.2`
(himalaya-IMAP-Naht), `suntoad-dqh.3` (Konfliktschutz), `suntoad-dqh.4`
(st-Bedienung), `suntoad-dqh.5` (iPhone-Abnahme).

## Ziel

st soll einen Apple-Notes-Ordner auf einem IMAP-Konto lesen und pflegen:
Notizen anzeigen, neue anlegen, bestehende bearbeiten und löschen. Dieselben
Notizen müssen im Apple-Notes-Client auf dem iPhone lesbar und schreibbar
sein.

Der Weg bleibt derselbe wie bei der Mail-Ansicht: himalaya ist der Motor,
st die Bedienung. In suntoad kommen keine Zugangsdaten, Kontonamen oder
Hostnamen. Es gibt keinen lokalen Notiz-Cache und kein Hintergrund-Polling;
fremde Änderungen, etwa vom iPhone, erscheinen nach `:reload`.

## Ausgangslage

Am 2026-12-16 an einem konfigurierten IMAP-Konto gemessen:

- Der Ordner `Notes` existiert, hat keine Unterordner und war leer.
- himalaya v3.0.0 meldet für das Konto IMAP und SMTP in Ordnung.
- Der Server nennt unter anderem `IMAP4rev1`, `UIDPLUS`, `MOVE`,
  `SPECIAL-USE`, `NAMESPACE` und `APPENDLIMIT=140000000`.
- Der Ordner `Notes` trägt kein besonderes Special-Use-Attribut. st wählt ihn
  deshalb ausdrücklich über einen Befehl aus und nicht über ein Rollenmerkmal.

## Format

Eine Apple-IMAP-Notiz ist eine gewöhnliche MIME-Nachricht im Notizordner. Die
erkennenden Header sind:

    X-Uniform-Type-Identifier: com.apple.mail-note
    X-Universally-Unique-Identifier: <UUID>
    X-Mail-Created-Date: <Datum der Erstfassung>
    Subject: <Titel>
    From: <Absender>
    Date: <Zeitpunkt dieser Fassung>
    Message-ID: <neue Kennung je Fassung>
    MIME-Version: 1.0
    Content-Type: text/html; charset=utf-8
    Content-Transfer-Encoding: quoted-printable

Der Titel steht im `Subject`, der Inhalt im HTML-Körper. Native Notizen können
den Titel zusätzlich als erste Körperzeile tragen; st behandelt den Körper
so, wie er auf dem Server liegt, und kopiert den Titel bei einer neuen Notiz
nicht künstlich hinein. Die Abnahme prüft, ob Apple Notes auf dem iPhone das
so darstellt.

Die `X-Universally-Unique-Identifier`-UUID ist die Identität einer Notiz über
alle Fassungen hinweg. Beim Bearbeiten bleibt sie gleich; `Message-ID` und
`Date` sind je Fassung neu. `X-Mail-Created-Date` bleibt die Erstfassung.

Apple-IMAP-Notizen können auf dem iPhone nur einen Teil der iCloud-Notizen:
einfaches HTML und Bilder, aber keine Tags, intelligenten Ordner, gesperrten
Notizen und keine iCloud-Wiederherstellung. Bilder und Anhänge sind in st
lesbar, aber in dieser Ausbaustufe nicht bearbeitbar.

Das Format ist undokumentiert. Die Referenzclients `ios-imap-notes` und
`appletextnotes` wurden nur auf ihr Verhalten hin gelesen; der erste ist
GPL-3.0, sein Code wird nicht übernommen. Die Go-Umsetzung entsteht neu.

## Weg über himalaya

Kein eigener IMAP-Client und kein neues Go-Modul. himalaya kennt die Konten,
TLS, Anmeldung und die Passwortbefehle; ein eigener Client müsste all das
nachbauen und Zugangsdaten in die Nähe von suntoad holen. `go-imap/v2` bleibt
ein Rückfall, falls der rohe himalaya-Weg auf dem Zielserver nicht trägt; das
wäre eine eigene Entscheidung mit Lizenzprüfung.

`internal/mail` bekommt eine optionale Schnittstelle für IMAP-Rohoperationen,
implementiert vom himalaya-Adapter:

- `RawMessage` liefert UID, UIDVALIDITY, Rohbytes und Flags über
  `imap fetch --body --flags --json` und `imap status`.
- `MailboxStatus` liefert UIDVALIDITY und Nachrichtenzahl über
  `imap status <mailbox> --json`.
- `AppendRaw` hängt Rohbytes mit `\Seen` an und liefert UID und UIDVALIDITY
  aus der APPENDUID-Antwort über `imap append`.
- `ExpungeUID` entfernt genau eine UID. Dafür geht ein roher Batch über
  `imap raw`: `SELECT <mailbox>`, `UID STORE <uid> +FLAGS (\Deleted)`,
  `UID EXPUNGE <uid>`. Ein mailbox-weites `EXPUNGE` kommt nicht vor.
- `SearchHeader` sucht nach einem Header-Wert, mindestens für die UUID und
  als Rückfall für die Message-ID. Dazu kommt `UID SEARCH HEADER`.
- `Capabilities` liefert die Fähigkeiten des Servers. Ohne `UIDPLUS` und
  APPENDUID bleibt das Bearbeiten schreibgeschützt.

`imap raw` liefert JSON-Ereignisse zeilenweise. Der Adapter sammelt die
Completion-Antworten und die Suchtreffer, prüft jeden Status und macht aus
jeder Abweichung einen `mail.Error` mit stabilem Code.

## Schreibprotokoll

Beim Öffnen einer Notiz hält st fest: Konto, Mailbox, UID, UIDVALIDITY, UUID,
SHA-256 der Rohfassung, `X-Mail-Created-Date`, `From` und Titel. Diese Werte
leben nur im Speicher.

Neue Notiz:

1. Neue UUID, neue Message-ID, aktuelles Datum, `X-Mail-Created-Date` jetzt.
2. Nachricht bauen und mit `\Seen` anhängen.
3. UID und UIDVALIDITY aus der Antwort übernehmen; fehlt die UID, ist das ein
   Fehler und es wird nicht geraten.

Bestehende Notiz ersetzen:

1. UIDVALIDITY der Mailbox mit der beim Öffnen vergleichen.
2. Alte UID samt Rohfassung holen und den SHA-256 vergleichen.
3. Auf eine andere UID mit derselben Notiz-UUID prüfen. Eine Dublette ist ein
   Konflikt, kein Grund zum Weiterschreiben.
4. Neue Fassung mit derselben UUID, demselben `X-Mail-Created-Date` und
   denselben unbekannten Headern bauen, aber neuer Message-ID und neuem Datum.
5. Neue Fassung mit `\Seen` anhängen und die neue UID merken.
6. Alte UID erneut holen und den SHA-256 erneut vergleichen. Hat sich die
   Fassung inzwischen geändert, die neue UID zurücknehmen und einen Konflikt
   melden.
7. Erst dann die alte UID gezielt mit `UID EXPUNGE` entfernen.

Fehlerfälle:

- Scheitert das Anhängen, bleibt die alte Fassung unangetastet.
- Scheitert das Entfernen der alten UID, bleibt die neue Fassung erhalten. Die
  Meldung nennt ausdrücklich, dass die alte Fassung noch liegt; es gibt kein
  stilles Erfolgswort. Vor dem nächsten Bearbeiten muss neu geladen werden.
- UIDVALIDITY-Wechsel, geänderte Rohfassung, fehlende UUID oder Dublette
  führen zu einem Konflikt. Der Bearbeiten-Puffer bleibt offen, damit die
  Eingabe nicht verloren geht.

Löschen läuft wie das Ersetzen ohne Schritt 4 bis 7: erst prüfen, dann die
alte UID gezielt entfernen. `dd` bleibt die Zwei-Tasten-Regel; gelöschte
Notizen sind danach fort.

## Bearbeitbarer Inhalt

Lesen kann st jede Notiz über den vorhandenen Mail-Renderer: HTML vor Text,
Skripte aus, kein fremder Abruf. Für das Bearbeiten gilt eine bewusste enge
Grenze:

- Bearbeitbar sind einfache, einzelne `text/html`-Teile mit einer kleinen
  HTML-Teilmenge: Absätze und Zeilenumbrüche, `b`/`strong`, `i`/`em`, `u`,
  Listen, Blockzitate und Links mit `href`.
- Der Körper wird für den Editor über `internal/htmlmd` zu Markdown und beim
  Speichern über `goldmark` wieder zu HTML. Der ursprüngliche HTML-Wrapper
  samt `head` und unbekannten Headern bleibt erhalten; nur der Körperinhalt
  wird ersetzt.
- `multipart/related`, Bilder, `<object>`, Tabellen, Stilattribute, Skripte,
  unbekannte Tags, fehlende UUID oder fehlende MIME-Klarheit machen die
  Notiz schreibgeschützt. Der Grund steht in der Statuszeile; der Editor
  öffnet sich nicht.
- Es wird nichts still entfernt: lieber schreibgeschützt als eine Notiz beim
  Speichern zu verkürzen.

## Bedienung in st

Keine neuen Direkttasten; die Mail-Tasten behalten ihre Bedeutung.

- `:notes [konto [ordner]]` öffnet den Notizordner, standardmäßig `Notes`.
  Ohne Konto gilt der aktuelle Account, sonst die Kontoauswahl. Der Befehl
  legt keinen Ordner an; fehlt er, nennt die Statuszeile das.
- In der Notizliste: `Enter` liest, `:new` legt eine neue Notiz an, `dd`
  löscht die Notiz nach dem Notizprotokoll, `:reload` und `:back` wie bei
  Mail. Nach dem Speichern bleibt der Cursor bei derselben Notiz; es gibt
  keinen Sprung auf Seite 1.
- In einer geöffneten Notiz: `:note-edit` öffnet den Bearbeiten-Puffer.
  `:edit` bleibt der bisherige Reload-Alias und wird nicht umgebogen.
  `:reply`, `:forward` und `:move` sind für Notizen gesperrt.
- Der Bearbeiten-Puffer hat eine `Title:`-Zeile, eine Leerzeile und den
  Markdown-/Textkörper, wie der Mail-Compose-Puffer. `:w` schreibt die Notiz
  auf den Server; beim Ersetzen fragt st vorher mit `y`. `:w <pfad>` bleibt
  für Dateien unverändert.
- Die Notizansicht zeigt Titel, Datum und Körper, aber keine Mail-Felder wie
  An, Cc oder Anhänge. Die Statuszeile nennt `note` und gegebenenfalls den
  Schreibschutzgrund.
- Append und Expunge laufen nicht im Hintergrund. Ein Fehler bleibt in der
  Statuszeile und im Puffer sichtbar.

## Grenzen und Risiken

- Das Apple-Format ist undokumentiert. Die Abnahme mit dem echten iPhone ist
  Teil der Arbeit, nicht eine Formsache.
- himalaya öffnet pro Aufruf eine Verbindung. Die Konfliktprüfung vor und
  nach dem Append verkleinert das Zeitfenster, macht das Ersetzen aber nicht
  serverseitig atomar; auch die Referenzclients sperren nur lokal.
- Ohne `UIDPLUS` gibt es kein gezieltes UID-EXPUNGE. Dann bleibt der
  Notizordner in st schreibgeschützt, statt auf mailbox-weites Expunge
  auszuweichen.
- Reiche Notizen mit Bildern, Tabellen oder Stilen sind in st nur lesbar.
  Dafür gibt es keinen stillen Verlust; eine spätere Ausbaustufe kann Bilder
  erhalten, muss das aber eigens beweisen.
- Kein Offline-Betrieb, kein Verlauf, keine Wiederherstellung gelöschter
  Notizen.

## Arbeitspakete

- `suntoad-dqh.1` - `internal/mailnotes`: Format parsen und bauen, Fassung
  hashen, bearbeitbaren HTML-Anteil erkennen und umsetzen.
- `suntoad-dqh.2` - `internal/mail`: IMAP-Rohoperationen über himalaya,
  insbesondere exakter UID-EXPUNGE und UID-Auflösung.
- `suntoad-dqh.3` - `internal/mailnotes`: Anlegen, Ersetzen und Löschen mit
  Konfliktprüfung und Rücknahme.
- `suntoad-dqh.4` - `cmd/st`: `:notes`, `:note-edit`, Notiz-Puffer, `:w`,
  `dd`, Statusmeldungen, Hilfe und Tests.
- `suntoad-dqh.5` - Abnahme mit Apple Notes auf dem iPhone und Messprotokoll
  in `docs/messungen.md`, ohne Kontodaten.

Die Abnahme klärt zwei Annahmen, die vorher nicht als bewiesen gelten: ob
Apple Notes den Titel nur aus dem `Subject` nimmt und ob der rohe
UID-EXPUNGE-Batch über himalaya auf dem Zielserver zuverlässig genau eine UID
trifft. Fällt eine davon anders aus, wird dieses Dokument korrigiert, bevor
der Code sie stillschweigend festschreibt.
