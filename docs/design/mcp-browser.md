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

## Welcher Puffer, und wie bleibt das lesbar

- Ohne Angabe arbeitet der Agent im Puffer, der beim Oeffnen der Unterhaltung
  galt. Das ist "seine" Seite.
- Mit `puffer`-Angabe nach Name (der Name steht in der Kopfzeile) darf er auch
  woanders lesen. Schreiben (oeffne, klick) nur im Agenten-Puffer, solange
  Martin in einem anderen Puffer liest; wechselt Martin in den Agenten-Puffer,
  ist er der Chef und der Agent wartet.
- Jeder Aufruf erscheint als Werkzeugblock in der Unterhaltung, in der Sprache
  der Seite: "suntoad oeffne example.org +", aufklappbar mit Ergebnis. Martin
  hoert damit, was der Agent tut, ohne dass es den Seiteninhalt ueberschreibt.
- Der Puffer des Agenten bekommt in der Kopfzeile ein Zeichen, etwa ein
  vorangestelltes "A", damit klar ist, wo er arbeitet.

## Grenzen und Sicherheit

- Nur Loopback, nur mit Token, nur waehrend einer laufenden Unterhaltung.
- Keine Datei-, Terminal- oder Netzfaehigkeit ueber den Server; nur das, was
  die Werkzeugliste hergibt.
- `:focus` blendet die Werkzeugbloecke aus, die Aufrufe laufen weiter.
- Strg+C im Agenten beendet den Zug; ein laufender Werkzeugaufruf wird
  abgebrochen und der Puffer bleibt, wie er ist.
- Kein Klick ohne Antwort: Formular absenden bleibt ein eigenes Werkzeug, damit
  Martin es notfalls verbieten kann.

## Was zuerst bewiesen wird

Ein Test, der die ganze Kette ohne Modell prueft:

1. Ein httptest-Server mit dem MCP-Endpunkt, `initialize` und `tools/list`.
2. `tools/call seite_lesen` gegen eine im Test gebaute Seite; die Antwort muss
   Titel, Adresse und Zeilen enthalten.
3. Ein Playback-Agent, der beim naechsten `session/new` die Serverliste
   mitschickt - gegen den Hermes-Adapter, mit `SUNTOAD_ACP_LOG`, damit im
   Protokoll steht, dass der Server gebunden wurde.
4. Erst dann der erste echte Lauf mit Martin: Agent liest die Seite und sagt,
   was darauf steht.

## Etappen

1. MCP-Grundgeruest: HTTP-Server, Token, initialize, tools/list, ein Werkzeug
   `puffer_liste`. Anbindung an `session/new`. Beweis: Hermes bindet den Server,
   das Werkzeug ist sichtbar.
2. `seite_lesen` und `seite_links` mit der Warteschlange in der Anzeige.
   Beweis: Martin fragt "was steht auf der Seite" und bekommt den Text.
3. `oeffne`, `klick`, `zurueck` mit Agenten-Puffer und Anzeigezeilen.
   Beweis: der Agent oeffnet zwei Seiten und findet einen Link.
4. `formular` und `tabs`, danach Aufraeumen: Zeitlimits, Fehlertexte, Hilfe.

## Offene Fragen an Martin

- Soll der Agent in einem eigenen Puffer arbeiten, oder in dem, den Martin
  gerade offen hat?
- Darf er klicken und Formulare absenden, oder erst nur lesen und oeffnen?
- Soll der Server auch laufen, wenn die Unterhaltung in einem anderen Puffer
  liegt (`live` nur im Agenten-Puffer)?
