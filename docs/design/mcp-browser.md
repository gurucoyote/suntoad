# Den Browser an den Agenten geben (MCP über ACP)

Martin, 04.12.: "was, wenn wir den browser in st dem agenten an die hand geben
koennten? wuerde das via acp gehen? koennen wir dem agenten beliebige tools an
die hand geben, die wir auf st seite haben?"

Antwort: ja, ueber MCP-Server, die st dem Agenten beim Oeffnen der Unterhaltung
mitgibt. Dieses Dokument ist der Plan dafuer, in Etappen, mit dem, was vorher
bewiesen sein muss.

## Was schon geht und worauf es aufsetzt

- st hat den Browser selbst: `internal/browser` setzt eine Adresse zu Zeilen,
  haelt Links mit Ziel, Formularfelder und Formulare, kennt Zurueck und
  Vorwaerts je Puffer (`cmd/st/buffers.go`: page, hist, fwd).
- Ein Prompt an den Agenten ist heute genau ein Textblock
  (`internal/acp/acp.go`, `Prompt`).
- st sagt beim Start, dass es keine Datei- und Terminal-Faehigkeiten anbietet
  (`Initialize`: fs false, terminal false). Das bleibt so; der Browser kommt
  ueber MCP, nicht ueber virtuelle Dateien.
- Der Hermes-ACP-Adapter nimmt beim `session/new` eine Liste `mcpServers` an
  und bindet sie fuer die Dauer der Unterhaltung
  (`/root/.hermes/hermes-agent/acp_adapter/server.py`,
  `_register_session_mcp_servers`): stdio mit command/args/env, oder HTTP/SSE
  mit url/headers. Die Werkzeuge heissen dort `mcp-<name>`.
- `internal/acp/acp.go` schickt heute `"mcpServers": []any{}` - die Stelle, an
  der unser Server eingetragen wird.

## Bauform

st startet mit `-ai live:<harness>` zusaetzlich einen kleinen MCP-Server:

- HTTP auf 127.0.0.1, Port frei gewaehlt (0 = vom System), nur an Loopback
  gebunden.
- Pfad `/mcp`, JSON-RPC 2.0 mit dem MCP-Streamable-HTTP-Transport
  (initialize, tools/list, tools/call).
- Ein Zufallstoken im Pfad oder als Header, das nur der Agent kennt; ohne Token
  antwortet der Server 404. Kein Netz, kein Port nach aussen.
- Beim `session/new` gibt st ihn mit:
  `mcpServers: [{"name": "suntoad", "type": "http", "url": "http://127.0.0.1:<port>/mcp", "headers": [{"name": "Authorization", "value": "Bearer <token>"}]}]`.

Warum HTTP im st-Prozess und nicht stdio als eigenes Programm: die Werkzeuge
muessen an die Puffer heran, und die leben im st-Prozess. Ein Unterprozess
muesste erst einen Kanal zurueck in die Anzeige bauen - das ist mehr Arbeit als
der HTTP-Server selbst.

## Werkzeuge, in drei Stufen

Stufe 1 - nur lesen (der erste Beweis):

- `seite_lesen(puffer?)` - Titel, Adresse, Text der Seite als Klartext,
  zeilenweise; ohne Pufferangabe der Puffer, der beim Start sichtbar war.
- `seite_links(puffer?)` - die Links in der Reihenfolge der Seite, mit Nummer,
  Text und Ziel, damit der Agent "klick 3" sagen kann.
- `puffer_liste()` - Name, Adresse, Titel jedes Puffers.

Stufe 2 - handeln:

- `oeffne(adresse, puffer?)` - laedt eine Adresse im genannten Puffer.
- `klick(nummer, puffer?)` - folgt dem Link mit dieser Nummer.
- `zurueck(puffer?)`, `vor(puffer?)`.
- `formular(aktion, feld, wert)` - Felder setzen und absenden. Zuletzt, weil
  es die einzige Stufe ist, die Daten nach aussen schickt.

Stufe 3 - Sitzungen:

- `tabs()` und `tab(nummer)` - lesen und wechseln. Erst wenn Stufe 2 steht.

Jedes Werkzeug antwortet mit Text, nie mit Bildern. Jede Antwort nennt Adresse
und Zeilenzahl, damit der Agent weiss, worauf er sich bezieht.

## Der Weg einer Anfrage

1. Der Agent ruft ein Werkzeug auf; die Anfrage kommt als HTTP-Post in st an.
2. Der Server legt sie in eine Warteschlange (Kanal) und wartet mit einem
   Zeitlimit (10 s Vorgabe).
3. Die Anzeige-Schleife nimmt sie zwischen zwei Tasten an (derselbe Ort, an dem
   heute die ACP-Meldungen abgeholt werden), fuehrt sie aus und schickt das
   Ergebnis zurueck.
4. Kommt in der Zeit keine Antwort, sagt das Werkzeug "die Anzeige hat nicht
   geantwortet" - der Agent kann es erneut versuchen.

Damit bleibt die Anzeige die einzige Stelle, die den Browser bedient, und es
gibt keine zwei Schreiber auf denselben Puffern.

## Geteiltes Fenster statt eigenem Puffer

Martins Entscheidung (04.12.): der Agent soll in genau dem Puffer arbeiten, den
Martin offen hat. Es geht um interaktives Helfen - Martin tippt Benutzername und
Passwort, klickt selbst, und bittet dann um Hilfe auf der Folgeseite.

Deshalb gibt es keinen Agenten-Puffer, sondern eine Freigabe:

- `:teilen` gibt den aktuellen Puffer fuer den Agenten frei, `:teilen aus`
  nimmt die Freigabe zurueck. Vorgabe: nichts ist geteilt, der Agent kann ohne
  Freigabe gar nichts.
- Die Freigabe haengt am Puffer, nicht am Agenten. Zwei Puffer, zwei
  Entscheidungen; ein Wechsel des Puffers aendert die Freigabe des anderen
  nicht.
- Die Kopfzeile des geteilten Puffers traegt das Wort "geteilt", damit beim
  Vorlesen sofort klar ist, dass der Agent hier mitliest und mitklickt.
- Wie beim Screen-Sharing darf der Agent nur lesen und klicken, solange die
  Freigabe steht. Felder ausfuellen und absenden bleibt bei Martin; das ist der
  Punkt, an dem er die Kontrolle behalten will.

Der Ablauf, den Martin beschreibt:

1. Er gibt `:teilen` im Puffer der Anmeldeseite.
2. Er tippt Benutzername und Passwort und schickt das Formular selbst ab.
3. Auf der Folgeseite fragt er den Agenten: "lies die Seite und sag mir, was zu
   tun ist". Das Werkzeug `seite_lesen` holt den Text genau des geteilten
   Puffers, also der Seite, die Martin gerade hoert.

## Der Weg einer Anfrage

1. Der Agent ruft ein Werkzeug auf; die Anfrage kommt als HTTP-Post in st an.
2. Der Server prueft: Puffer geteilt? Sonst Antwort "nicht geteilt".
3. Er legt die Anfrage in eine Warteschlange und wartet mit Zeitlimit (10 s).
4. Die Anzeige-Schleife nimmt sie zwischen zwei Tasten an, fuehrt sie aus und
   schickt das Ergebnis zurueck.
5. Jeder Aufruf erscheint als Werkzeugblock in der Unterhaltung, aufklappbar mit
   Ergebnis: "suntoad seite_lesen +". So hoert Martin, was der Agent tut.

Damit bleibt die Anzeige die einzige Stelle, die den Browser bedient, und es
gibt keine zwei Schreiber auf denselben Puffern.

## Grenzen und Sicherheit

- Nur Loopback, nur mit Token, nur waehrend einer laufenden Unterhaltung.
- Keine Datei-, Terminal- oder Netzfaehigkeit ueber den Server; nur das, was
  die Werkzeugliste hergibt.
- Ohne Freigabe kein Werkzeug: der Server antwortet "nicht geteilt".
- `seite_lesen` gibt niemals Passwortfelder heraus: Felder vom Typ password
  stehen als "Passwort, gesetzt" in der Antwort, nie als Wert. Das Werkzeug
  sieht nur die Seite, nie den Verlauf und nie Cookies.
- `:focus` blendet die Werkzeugbloecke aus, die Aufrufe laufen weiter.
- Strg+C im Agenten beendet den Zug; ein laufender Werkzeugaufruf wird
  abgebrochen und der Puffer bleibt, wie er ist.
- Kein Formular-Werkzeug in der ersten Fassung. Klicken ja, absenden nein.

## Was roderik in seiner REPL schon hatte

Roderik war zuerst genau das, was suntoad heute ist: ein interaktiver Browser mit
einer Kommandozeile vor der Seite. Die REPL-Befehle stehen bis heute in
`/root/roderik/cmd/repl_registry.go`:

- Navigation im Dokument: `elem <selector>`, `body`, `head [stufe]`, `search
  <selector>`, `find <text>`, `first`, `last`, `next`, `prev`, `ns`, `ps`,
  `walk`, `child`, `parent` - ein Cursor, der durch den DOM-Baum laeuft.
- Handeln: `click`, `rclick`, `type <text>`.
- Ansehen: `box`, `text [laenge]`, `html [adresse]`, `describe`, `xpath`,
  `computedstyles`.
- Barrierefreiheit: `quax` (Barrierebaum als Text), `pick <knoten>`, `markdown`.
- Gespraech: `ai` / `chat <frage>` - die KI zur offenen Seite befragen.
- Sitzung: `reload`, `set`, `clear`, `open` / `go`, `exit`.

Was davon in st schon steckt:

- Adresse laden: `:open` (und `:<adresse>`). Gleichwertig.
- Neu laden: `r` / `:reload`. Gleichwertig.
- Cursor durch Sprungziele statt durch den DOM: `h`/`H` Ueberschriften, `1`-`6`
  Stufen, `l`/`L` Listen, `Tab`/`Shift-Tab` Links, `Enter` folgt dem Link,
  `Shift-Enter` oeffnet ihn im neuen Puffer. Das ist fuer einen Hoerer die
  bessere Form des `walk`: der DOM-Baum hat keine Vorlesequalitaet.
- Feld ansteuern und tippen: `Tab` bis zum Feld, `Enter` oeffnet es, tippen,
  `Enter` sendet das Formular ab. Entspricht `type` plus `click`.
- Seite ansehen: `:display read|md|html`, `:raw` fuer den Quelltext,
  `:saveHtml`, `:saveMarkdown` ueber `:display md`, dazu PDF/DOCX/EPUB.
  Entspricht `text`, `html`, `markdown`.
- Suchen und filtern: `/` und `?`, `:fv`, `:fvr`, `:fvf`, `:fzs` - mehr als
  `find` in der REPL.
- KI zur Seite: kommt mit diesem Plan (MCP-Werkzeuge), nicht vorher.

Was bewusst nicht uebernommen wird:

- `box`, `describe`, `computedstyles`, `xpath`: CSS-Messwerte fuer ein Auge.
  Fuer einen Screenreader-Nutzer sind sie Rauschen, und sie kosten Arbeit an
  der Engine.
- `rclick`: ein Kontextmenue gibt es in st nicht, und `Shift-Enter` deckt den
  sinnvollen Teil (neuer Puffer) ab.
- Der DOM-Baumlauf (`child`, `parent`, `ns`, `ps`, `walk`): die Seite ist in st
  schon die lineare Fassung, die ein Hoerer braucht.

Was fehlt und sich lohnt - fuer Martin und fuer den Agenten:

- Eine Linkliste mit Nummern (`:links`): alle Links der Seite untereinander,
  mit Nummer, Text und Ziel, Enter springt hin. w3m und lynx haben das, st
  nicht. Der Agent braucht dieselbe Nummerierung fuer `klick <nummer>`, also
  wird sie einmal gebaut und von beiden benutzt.
- Eine Feldliste (`:felder`): alle Eingabefelder mit Nummer, Beschriftung und
  aktuellem Wert (Passwortfelder ohne Wert).
- Beides sind Seiten wie `:ls` und `:help`, also nichts Neues im Bau, nur eine
  weitere Liste aus dem, was `nav.Index` und `browser.Page` schon wissen.

## Was zuerst bewiesen wird

Ein Test, der die ganze Kette ohne Modell prueft:

1. Ein httptest-Server mit dem MCP-Endpunkt, `initialize` und `tools/list`.
2. `tools/call puffer_liste` ohne Freigabe: Antwort "nicht geteilt"; mit
   Freigabe: der Name des geteilten Puffers.
3. `tools/call seite_lesen` gegen eine im Test gebaute Seite; die Antwort muss
   Titel, Adresse und Zeilen enthalten, und ein Passwortfeld darf nicht
   auftauchen.
4. Ein Playback-Agent, der beim naechsten `session/new` die Serverliste
   mitschickt - gegen den Hermes-Adapter, mit `SUNTOAD_ACP_LOG`, damit im
   Protokoll steht, dass der Server gebunden wurde.
5. Erst dann der erste echte Lauf mit Martin: geteilte Seite, Agent liest.

## Etappen

1. MCP-Grundgeruest: HTTP-Server, Token, initialize, tools/list, ein Werkzeug
   `puffer_liste`. Anbindung an `session/new`. Beweis: Hermes bindet den Server,
   das Werkzeug ist sichtbar.
2. Freigabe: `:teilen` / `:teilen aus`, "geteilt" in der Kopfzeile, und die
   Pruefung im Server. Beweis: ohne Freigabe "nicht geteilt", mit Freigabe die
   Pufferliste.
3. `seite_lesen` und `seite_links` mit der Warteschlange in der Anzeige, ohne
   Passwortwerte. Beweis: Martin fragt "was steht auf der Seite".
4. `klick` und `zurueck` im geteilten Puffer. Beweis: der Agent folgt einem
   Link, Martin hoert die neue Seite.
5. Aufraeumen: Zeitlimits, Fehlertexte, Hilfe, und die Frage, ob spaeter
   `oeffne` und `tabs` dazukommen.

## Entschieden und offen

Entschieden (Martin, 04.12.):

- Der Agent arbeitet im offenen, geteilten Puffer - kein eigener Puffer.
- Stufe eins: lesen und klicken. Felder ausfuellen und absenden macht Martin.
- Freigabe pro Puffer, wie eine Einladung zum geteilten Fenster.

Offen:

- Ob `oeffne` (eine Adresse im geteilten Puffer laden) dazugehoert oder ob der
  Agent nur dem folgt, was auf der Seite steht.
- Ob die Freigabe nach einem Pufferwechsel bestehen bleibt oder erlischt.
- Ob der Agent auch die Zwischenablage oder markierten Text bekommen soll.
