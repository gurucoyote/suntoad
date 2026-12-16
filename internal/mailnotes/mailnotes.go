// Package mailnotes reads and writes Apple IMAP notes.
//
// An Apple note is a single-part RFC 5322 message in an IMAP mailbox: it
// carries X-Uniform-Type-Identifier: com.apple.mail-note, a stable UUID in
// X-Universally-Unique-Identifier, a Subject used as the title and one
// text/html body. Editing it means appending a new message version with the
// same UUID and created date, then expunging the old UID. This package owns
// the wire format only; it has no network, no IMAP and no account data.
package mailnotes

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gurucoyote/suntoad/internal/htmlmd"
	"github.com/yuin/goldmark"
	goldhtml "github.com/yuin/goldmark/renderer/html"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// UniformTypeIdentifier is the X-Uniform-Type-Identifier value of an Apple note.
const UniformTypeIdentifier = "com.apple.mail-note"

var (
	// ErrNotNote is returned when a message is not an Apple note at all.
	ErrNotNote = errors.New("not an Apple IMAP note")
	// ErrReadOnly is returned when a parsed note cannot be edited safely.
	ErrReadOnly = errors.New("note is read-only")
)

// Editability says whether a note can be opened in the editor, why not, and
// the Markdown shown to the user when it can.
type Editability struct {
	Editable bool
	Reason   string
	Markdown string
}

// Note is one parsed or freshly built Apple IMAP note.
type Note struct {
	UUID      string
	Title     string
	From      string
	Created   string
	HTML      string
	RawSHA256 string

	raw      []byte
	fields   []headerField
	readOnly string
}

type headerField struct {
	name string
	raw  string
}

// Digest returns the SHA-256 of raw bytes as lowercase hex. It is the version
// identity a caller prints or compares before expunging an old UID.
func Digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Raw returns a copy of the message bytes the note was parsed from.
func (n *Note) Raw() []byte {
	return append([]byte(nil), n.raw...)
}

// Parse reads an Apple IMAP note from raw RFC 5322 bytes. It returns ErrNotNote
// when the message does not carry the Apple note type identifier. Conditions
// that only prevent editing (missing UUID, multipart, unsupported HTML) are
// reported by Editability, not as parse errors, so a note stays readable.
func Parse(raw []byte) (*Note, error) {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("mailnotes: parse message: %w", err)
	}
	if got := strings.TrimSpace(msg.Header.Get("X-Uniform-Type-Identifier")); got != UniformTypeIdentifier {
		return nil, fmt.Errorf("%w: X-Uniform-Type-Identifier is %q", ErrNotNote, got)
	}
	title, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil {
		return nil, fmt.Errorf("mailnotes: decode Subject: %w", err)
	}
	bodyRaw, err := io.ReadAll(msg.Body)
	if err != nil {
		return nil, fmt.Errorf("mailnotes: read body: %w", err)
	}
	htmlBody, readOnly := decodeNoteBody(msg.Header, bodyRaw)
	fields := parseHeaderFields(raw)
	n := &Note{
		UUID:      strings.TrimSpace(msg.Header.Get("X-Universally-Unique-Identifier")),
		Title:     title,
		From:      strings.TrimSpace(msg.Header.Get("From")),
		Created:   strings.TrimSpace(msg.Header.Get("X-Mail-Created-Date")),
		HTML:      htmlBody,
		RawSHA256: Digest(raw),
		raw:       append([]byte(nil), raw...),
		fields:    fields,
		readOnly:  readOnly,
	}
	return n, nil
}

// New starts a fresh note with a new UUID and creation date. The caller's
// Build call supplies a fresh Date and Message-ID for the appended version.
func New(title, from, htmlBody string) (*Note, error) {
	if err := validateTitle(title); err != nil {
		return nil, err
	}
	if strings.ContainsAny(from, "\r\n") {
		return nil, errors.New("mailnotes: From must not contain a line break")
	}
	if strings.TrimSpace(htmlBody) == "" {
		return nil, errors.New("mailnotes: HTML body must not be empty")
	}
	uuid, err := newUUID()
	if err != nil {
		return nil, fmt.Errorf("mailnotes: generate UUID: %w", err)
	}
	return &Note{
		UUID:    uuid,
		Title:   title,
		From:    from,
		Created: time.Now().Format(time.RFC1123Z),
		HTML:    htmlBody,
	}, nil
}

// Build lays the note out as a raw message for APPEND: CRLF, RFC 2047 title,
// quoted-printable UTF-8 HTML, a fresh Date and Message-ID, the retained UUID
// and created date, and every unknown header from the parsed source.
func (n *Note) Build() ([]byte, error) {
	if err := validateTitle(n.Title); err != nil {
		return nil, err
	}
	if n.UUID == "" || !isUUID(n.UUID) {
		return nil, fmt.Errorf("mailnotes: invalid UUID %q", n.UUID)
	}
	if strings.ContainsAny(n.Created, "\r\n") || strings.TrimSpace(n.Created) == "" {
		return nil, errors.New("mailnotes: created date is missing or invalid")
	}
	if strings.ContainsAny(n.From, "\r\n") {
		return nil, errors.New("mailnotes: From must not contain a line break")
	}
	if strings.TrimSpace(n.HTML) == "" {
		return nil, errors.New("mailnotes: HTML body must not be empty")
	}
	var b strings.Builder
	if n.From != "" {
		fmt.Fprintf(&b, "From: %s\r\n", n.From)
	}
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", n.Title))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&b, "X-Mail-Created-Date: %s\r\n", n.Created)
	fmt.Fprintf(&b, "X-Uniform-Type-Identifier: %s\r\n", UniformTypeIdentifier)
	fmt.Fprintf(&b, "X-Universally-Unique-Identifier: %s\r\n", n.UUID)
	fmt.Fprintf(&b, "Message-ID: %s\r\n", newMessageID(n.From))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/html; charset=utf-8\r\n")
	b.WriteString("Content-Transfer-Encoding: quoted-printable\r\n")
	for _, f := range n.fields {
		if knownHeader(f.name) {
			continue
		}
		b.WriteString(f.raw)
		b.WriteString("\r\n")
	}
	b.WriteString("\r\n")
	body, err := encodeQuotedPrintable(n.HTML)
	if err != nil {
		return nil, err
	}
	b.WriteString(body)
	return []byte(b.String()), nil
}

// Editability reports whether the note may be edited and, if so, returns the
// body as Markdown. A non-empty Reason always explains a refusal, so callers
// never open an editor on a note they would shorten on the next save.
func (n *Note) Editability() Editability {
	if n.readOnly != "" {
		return Editability{Reason: n.readOnly}
	}
	if n.UUID == "" {
		return Editability{Reason: "missing UUID"}
	}
	if !isUUID(n.UUID) {
		return Editability{Reason: "invalid UUID"}
	}
	if strings.ContainsAny(n.Title, "\r\n") {
		return Editability{Reason: "title contains a line break"}
	}
	if strings.TrimSpace(n.Title) == "" {
		return Editability{Reason: "missing title"}
	}
	if strings.TrimSpace(n.Created) == "" {
		return Editability{Reason: "missing X-Mail-Created-Date"}
	}
	if strings.TrimSpace(n.HTML) == "" {
		return Editability{Reason: "missing HTML body"}
	}
	parts, reason := splitHTML(n.HTML)
	if reason != "" {
		return Editability{Reason: reason}
	}
	if reason := validateBodyFragment(parts.body); reason != "" {
		return Editability{Reason: reason}
	}
	return Editability{Editable: true, Markdown: htmlmd.Convert(parts.body)}
}

// HTMLFromMarkdown turns an editable Markdown body into the safe note HTML
// used by a new note. It uses the same goldmark renderer and safe-subset check
// as Edited, so a new note and an edited note accept the same body markup.
func HTMLFromMarkdown(markdown string) (string, error) {
	fragment, err := markdownToFragment(markdown)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(fragment) == "" {
		return "", errors.New("mailnotes: body must not be empty")
	}
	if reason := validateBodyFragment(fragment); reason != "" {
		return "", fmt.Errorf("mailnotes: Markdown produces unsupported HTML: %s", reason)
	}
	return noteHTMLWrapper(fragment), nil
}

// Edited returns a new raw message version: the title and Markdown body are
// replaced, the original wrapper and unknown headers are kept, UUID and
// created date stay, and Date/Message-ID are new. It refuses notes that are
// not editable and Markdown that would generate HTML outside the safe subset.
func (n *Note) Edited(title, markdown string) ([]byte, error) {
	if err := validateTitle(title); err != nil {
		return nil, err
	}
	edit := n.Editability()
	if !edit.Editable {
		return nil, fmt.Errorf("%w: %s", ErrReadOnly, edit.Reason)
	}
	parts, reason := splitHTML(n.HTML)
	if reason != "" {
		return nil, fmt.Errorf("%w: %s", ErrReadOnly, reason)
	}
	fragment, err := markdownToFragment(markdown)
	if err != nil {
		return nil, err
	}
	if reason := validateBodyFragment(fragment); reason != "" {
		return nil, fmt.Errorf("mailnotes: Markdown produces unsupported HTML: %s", reason)
	}
	next := *n
	next.Title = title
	next.HTML = parts.prefix + fragment + parts.suffix
	return next.Build()
}

func validateTitle(title string) error {
	if strings.TrimSpace(title) == "" {
		return errors.New("mailnotes: title must not be empty")
	}
	if strings.ContainsAny(title, "\r\n") {
		return errors.New("mailnotes: title must not contain a line break")
	}
	return nil
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isUUID(s string) bool { return uuidPattern.MatchString(s) }

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}

func newMessageID(from string) string {
	domain := "localhost"
	if addr, err := mail.ParseAddress(from); err == nil {
		if i := strings.LastIndexByte(addr.Address, '@'); i >= 0 && i+1 < len(addr.Address) {
			domain = addr.Address[i+1:]
		}
	}
	var rnd [8]byte
	_, _ = rand.Read(rnd[:])
	return fmt.Sprintf("<%d.%s@%s>", time.Now().UnixNano(), hex.EncodeToString(rnd[:]), domain)
}

func encodeQuotedPrintable(s string) (string, error) {
	var buf bytes.Buffer
	w := quotedprintable.NewWriter(&buf)
	if _, err := io.WriteString(w, s); err != nil {
		return "", fmt.Errorf("mailnotes: encode body: %w", err)
	}
	if err := w.Close(); err != nil {
		return "", fmt.Errorf("mailnotes: encode body: %w", err)
	}
	out := strings.ReplaceAll(buf.String(), "\r\n", "\n")
	out = strings.ReplaceAll(out, "\r", "\n")
	out = strings.ReplaceAll(out, "\n", "\r\n")
	return out, nil
}

func decodeNoteBody(header mail.Header, body []byte) (string, string) {
	ct := header.Get("Content-Type")
	if strings.TrimSpace(ct) == "" {
		return "", "missing Content-Type"
	}
	mediaType, params, err := mime.ParseMediaType(ct)
	if err != nil {
		return "", "invalid Content-Type"
	}
	if strings.HasPrefix(mediaType, "multipart/") {
		htmlBody, reason := decodeMultipartHTML(mediaType, params, body)
		if reason == "" {
			reason = "multipart message"
		}
		return htmlBody, reason
	}
	if mediaType != "text/html" {
		return "", fmt.Sprintf("content type %s is not text/html", mediaType)
	}
	if charset := strings.TrimSpace(params["charset"]); charset != "" && !strings.EqualFold(charset, "utf-8") {
		return "", fmt.Sprintf("unsupported charset %s", charset)
	}
	decoded, err := decodeTransfer(body, header.Get("Content-Transfer-Encoding"))
	if err != nil {
		return "", err.Error()
	}
	return string(decoded), ""
}

func decodeMultipartHTML(mediaType string, params map[string]string, body []byte) (string, string) {
	boundary := params["boundary"]
	if boundary == "" {
		return "", "multipart message without boundary"
	}
	r := multipart.NewReader(bytes.NewReader(body), boundary)
	var htmlBody string
	for {
		part, err := r.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", "malformed multipart message"
		}
		data, err := io.ReadAll(part)
		if err != nil {
			return "", "malformed multipart message"
		}
		partMedia, partParams, err := mime.ParseMediaType(part.Header.Get("Content-Type"))
		if err != nil || partMedia != "text/html" || htmlBody != "" {
			continue
		}
		if charset := strings.TrimSpace(partParams["charset"]); charset != "" && !strings.EqualFold(charset, "utf-8") {
			return "", fmt.Sprintf("multipart message: unsupported charset %s", charset)
		}
		decoded, err := decodeTransfer(data, part.Header.Get("Content-Transfer-Encoding"))
		if err != nil {
			return "", "multipart message: " + err.Error()
		}
		htmlBody = string(decoded)
	}
	if htmlBody == "" {
		return "", "multipart message without HTML part"
	}
	return htmlBody, "multipart message"
}

func decodeTransfer(body []byte, encoding string) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "", "7bit", "8bit", "binary":
		return body, nil
	case "quoted-printable":
		out, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(body)))
		if err != nil {
			return nil, errors.New("invalid quoted-printable body")
		}
		return out, nil
	case "base64":
		out, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, bytes.NewReader(body)))
		if err != nil {
			return nil, errors.New("invalid base64 body")
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported transfer encoding %q", strings.TrimSpace(encoding))
	}
}

func splitHeaderBody(raw []byte) []byte {
	lines := bytes.SplitAfter(raw, []byte("\n"))
	var header bytes.Buffer
	for _, line := range lines {
		trimmed := bytes.TrimRight(line, "\r\n")
		if len(trimmed) == 0 {
			break
		}
		header.Write(line)
	}
	return header.Bytes()
}

func parseHeaderFields(raw []byte) []headerField {
	block := string(splitHeaderBody(raw))
	block = strings.ReplaceAll(block, "\r\n", "\n")
	block = strings.ReplaceAll(block, "\r", "\n")
	lines := strings.Split(block, "\n")
	var fields []headerField
	for _, line := range lines {
		if line == "" {
			continue
		}
		if (line[0] == ' ' || line[0] == '\t') && len(fields) > 0 {
			fields[len(fields)-1].raw += "\r\n" + line
			continue
		}
		i := strings.IndexByte(line, ':')
		if i <= 0 {
			continue
		}
		fields = append(fields, headerField{
			name: strings.ToLower(strings.TrimSpace(line[:i])),
			raw:  line,
		})
	}
	return fields
}

func knownHeader(name string) bool {
	switch name {
	case "from", "subject", "date", "message-id", "mime-version",
		"content-type", "content-transfer-encoding",
		"x-uniform-type-identifier", "x-universally-unique-identifier",
		"x-mail-created-date":
		return true
	}
	return false
}

type htmlParts struct {
	prefix string
	body   string
	suffix string
}

// splitHTML finds the raw byte range of the body content without normalizing
// the wrapper. HTML generated by Apple's clients carries attributes such as
// body style="word-wrap: break-word;", so the wrapper is kept byte for byte.
func splitHTML(src string) (htmlParts, string) {
	z := xhtml.NewTokenizer(strings.NewReader(src))
	offset := 0
	bodyStart, bodyEnd := -1, -1
	sawBody, inHead, inTitle := false, false, false
	for {
		tt := z.Next()
		raw := z.Raw()
		start := offset
		offset += len(raw)
		if tt == xhtml.ErrorToken {
			if z.Err() == io.EOF {
				break
			}
			return htmlParts{}, "malformed HTML"
		}
		switch tt {
		case xhtml.TextToken:
			if inTitle {
				continue
			}
			if bodyStart < 0 || bodyEnd >= 0 {
				if strings.TrimSpace(string(raw)) != "" {
					return htmlParts{}, "text outside body"
				}
			}
		case xhtml.CommentToken:
			// Comments in the wrapper are preserved; comments inside the body
			// are rejected by validateBodyFragment.
		case xhtml.DoctypeToken:
			if bodyStart >= 0 {
				return htmlParts{}, "DOCTYPE inside body"
			}
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			nameBytes, _ := z.TagName()
			name := strings.ToLower(string(nameBytes))
			if bodyStart < 0 {
				switch name {
				case "html":
				case "head":
					inHead = true
				case "title":
					if !inHead {
						return htmlParts{}, "title outside head"
					}
					inTitle = tt != xhtml.SelfClosingTagToken
				case "meta":
					if !inHead {
						return htmlParts{}, "meta outside head"
					}
				case "body":
					if sawBody {
						return htmlParts{}, "multiple body elements"
					}
					if tt == xhtml.SelfClosingTagToken {
						return htmlParts{}, "empty body element"
					}
					sawBody = true
					bodyStart = offset
				case "style":
					return htmlParts{}, "style element"
				case "script":
					return htmlParts{}, "script element"
				case "link":
					return htmlParts{}, "style or link element"
				default:
					return htmlParts{}, fmt.Sprintf("unsupported tag <%s> outside body", name)
				}
			} else if bodyEnd < 0 {
				if name == "body" {
					return htmlParts{}, "nested body element"
				}
			} else {
				return htmlParts{}, fmt.Sprintf("unsupported tag <%s> after body", name)
			}
		case xhtml.EndTagToken:
			nameBytes, _ := z.TagName()
			name := strings.ToLower(string(nameBytes))
			switch name {
			case "head":
				inHead = false
			case "title":
				inTitle = false
			case "body":
				if bodyStart < 0 || bodyEnd >= 0 {
					return htmlParts{}, "unexpected body end tag"
				}
				bodyEnd = start
			case "html":
				if bodyEnd < 0 {
					return htmlParts{}, "html ended before body"
				}
			default:
				if bodyEnd >= 0 {
					return htmlParts{}, fmt.Sprintf("unexpected </%s> after body", name)
				}
				if bodyStart < 0 {
					return htmlParts{}, fmt.Sprintf("unexpected </%s> outside body", name)
				}
			}
		}
	}
	if bodyStart < 0 || bodyEnd < 0 || bodyEnd < bodyStart {
		return htmlParts{}, "missing body element"
	}
	return htmlParts{
		prefix: src[:bodyStart],
		body:   src[bodyStart:bodyEnd],
		suffix: src[bodyEnd:],
	}, ""
}

func validateBodyFragment(fragment string) string {
	ctx := &xhtml.Node{Type: xhtml.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := xhtml.ParseFragment(strings.NewReader(fragment), ctx)
	if err != nil {
		return "malformed HTML"
	}
	var reason string
	var walk func(*xhtml.Node) bool
	walk = func(n *xhtml.Node) bool {
		switch n.Type {
		case xhtml.TextNode:
		case xhtml.CommentNode:
			reason = "comment in body"
			return false
		case xhtml.ElementNode:
			if r := checkBodyElement(n); r != "" {
				reason = r
				return false
			}
		default:
			reason = "unexpected HTML node"
			return false
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if !walk(c) {
				return false
			}
		}
		return true
	}
	for _, n := range nodes {
		if !walk(n) {
			break
		}
	}
	return reason
}

func checkBodyElement(n *xhtml.Node) string {
	name := strings.ToLower(n.Data)
	switch name {
	case "table", "thead", "tbody", "tfoot", "tr", "td", "th", "caption":
		return "table"
	case "img":
		return "image"
	case "object":
		return "embedded object"
	case "style":
		return "style element"
	case "script":
		return "script element"
	case "iframe", "embed", "video", "audio", "svg", "canvas":
		return "embedded element <" + name + ">"
	}
	switch name {
	case "p", "div", "br", "h1", "h2", "h3",
		"b", "strong", "i", "em", "u", "ul", "ol", "li", "blockquote", "a":
	default:
		return "unsupported tag <" + name + ">"
	}
	for _, a := range n.Attr {
		key := strings.ToLower(a.Key)
		if name == "a" && key == "href" {
			if reason := checkLinkTarget(a.Val); reason != "" {
				return reason
			}
			continue
		}
		if key == "style" {
			return "style attribute on <" + name + ">"
		}
		return "unsupported attribute " + key + " on <" + name + ">"
	}
	return ""
}

func checkLinkTarget(href string) string {
	if strings.TrimSpace(href) == "" {
		return "empty link target"
	}
	if strings.ContainsAny(href, "\r\n") {
		return "link target contains a line break"
	}
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return "invalid link target"
	}
	switch strings.ToLower(u.Scheme) {
	case "", "http", "https", "mailto", "tel":
		return ""
	default:
		return "unsupported link scheme " + u.Scheme
	}
}

func markdownToFragment(markdown string) (string, error) {
	markdown = strings.ReplaceAll(markdown, "\r\n", "\n")
	markdown = strings.ReplaceAll(markdown, "\r", "\n")
	var buf bytes.Buffer
	md := goldmark.New(goldmark.WithRendererOptions(goldhtml.WithUnsafe()))
	if err := md.Convert([]byte(markdown), &buf); err != nil {
		return "", fmt.Errorf("mailnotes: convert Markdown: %w", err)
	}
	fragment := strings.TrimSpace(buf.String())
	if fragment == "" {
		return "", nil
	}
	return fragment, nil
}
