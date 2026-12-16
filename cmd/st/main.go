// Command st is the terminal browser: it fetches a page, lays it out at
// the terminal's width and shows it as text, w3m-style. Text is the whole
// point - there is no picture, only what a screen reader can read.
//
// What is there: read, scroll, search, follow a link, fill a form, go back,
// and the reading keys of a screen reader view (h/H, 1-6, l/L, e/E, ? and /).
// Left out on purpose, for now: bookmarks, tabs, pictures.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/internal/browser"
	"github.com/gurucoyote/suntoad/internal/docread"
	"github.com/gurucoyote/suntoad/internal/mcp"
	ocrmodels "github.com/gurucoyote/suntoad/internal/ocr/models"
	"github.com/gurucoyote/suntoad/internal/perm"
	"github.com/gurucoyote/suntoad/internal/sessions"
	"github.com/gurucoyote/suntoad/internal/ui/input"
	"github.com/gurucoyote/suntoad/internal/ui/prompt"
	"github.com/gurucoyote/suntoad/internal/viewer"
	"github.com/gurucoyote/suntoad/keymap"
	"github.com/gurucoyote/suntoad/nav"
	"github.com/gurucoyote/suntoad/profile"
)

// hasFlag reports whether a -name or --name switch stands in args, so a
// decision can be made before flag.Parse runs.
func hasFlag(args []string, name string) bool {
	for _, a := range args {
		if a == "-"+name || a == "--"+name || strings.HasPrefix(a, "-"+name+"=") || strings.HasPrefix(a, "--"+name+"=") {
			return true
		}
	}
	return false
}

// statusLine is where a slow reader may say what it is doing. One short line at
// a time on stderr: a screenreader reads it, so it must not be a wall of text.
func statusLine(msg string) {
	fmt.Fprintln(os.Stderr, "st: "+msg)
}

func main() {
	// The conversion commands come first: they take their own flags, so the
	// browser's flags must not see them.
	// pandoc is looked for before both paths, because any2html and any2pdf read
	// documents too (suntoad-3m8).
	if !hasFlag(os.Args[1:], "no-pandoc") {
		docread.SetPandoc(docread.FindPandoc())
	}
	if convertCommand(os.Args[1:]) {
		return
	}
	cols := flag.Int("cols", 0, "width in columns (0 = terminal width)")
	plain := flag.Bool("plain", false, "print the text instead of the full screen")
	timeout := flag.Duration("timeout", 60*time.Second, "time limit for fetch and layout")
	profName := flag.String("profile", "default", "profile: keeps cookies, history and page storage")
	ua := flag.String("ua", "", "User-Agent for every request (empty = the engine's default)")
	fetchModels := flag.Bool("fetch-ocr-models", false, "download the OCR models into the profile and check them, then exit")
	ocrCache := flag.Bool("ocr-cache", true, "keep the pages read of a scan, so a second visit costs nothing (--ocr-cache=false to switch off)")
	showPandoc := flag.Bool("pandoc", false, "list pandoc and the formats it can read, then exit")
	renderer := flag.String("renderer", "engine", "engine (our own browser, the default) or cdp (obscura/Chrome through the DevTools Protocol)")
	cdp := flag.Bool("cdp", false, "read through the headless browser for this run (same as --renderer=cdp)")
	cdpURL := flag.String("cdp-url", "", "CDP endpoint for --cdp (empty = start obscura)")
	displayName := flag.String("display", "", "which view to print with --plain: read, md, html, article (empty = read)")
	readOnly := flag.Bool("read", false, "show only the article, without menus, cookie bars and footers")
	pdfOut := flag.String("pdf", "", "write a tagged PDF of the page to this file and exit (both ways: engine and cdp)")
	noPandoc := flag.Bool("no-pandoc", false, "never use pandoc, even when it is installed")
	aiOpt := flag.String("ai", "", "open a stored agent conversation: --ai claude (list), --ai claude:<id>, --ai hermes, --ai lait")
	flag.Parse()
	aiFlag = *aiOpt

	// The model download is its own command: it can take minutes (31 MB), it
	// needs a folder inside the profile, and it is not part of opening a page.
	if *fetchModels {
		dir, err := ocrmodels.Dir()
		if err != nil {
			fmt.Fprintf(os.Stderr, "st: %v\n", err)
			os.Exit(1)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if err := ocrmodels.Fetch(ctx, dir, func(msg string) { fmt.Fprintln(os.Stderr, msg) }); err != nil {
			fmt.Fprintf(os.Stderr, "st: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "OCR models in %s\n", dir)
		return
	}

	if *noPandoc {
		// The early look above already skipped it; make sure.
		docread.SetPandoc(docread.Pandoc{})
	}
	if *showPandoc {
		fmt.Print(pandocReport(*noPandoc))
		return
	}

	// --ai starts on a session list instead of an address, so no target is
	// needed there; "st mail [ACCOUNT [MAILBOX]]" starts in the mail view.
	mailStart := ""
	isMail := flag.NArg() >= 1 && flag.Arg(0) == "mail" && aiFlag == ""
	if isMail {
		if *plain || *pdfOut != "" {
			fmt.Fprintln(os.Stderr, "st: mail needs the interactive view (not with --plain or --pdf)")
			os.Exit(2)
		}
		if flag.NArg() > 3 {
			fmt.Fprintln(os.Stderr, "usage: st mail [ACCOUNT [MAILBOX]]")
			os.Exit(2)
		}
	}
	if !isMail && flag.NArg() != 1 && !(aiFlag != "" && flag.NArg() == 0) {
		fmt.Fprintln(os.Stderr, "usage: st [--cdp] [--renderer engine|cdp] [--cols N] [--plain] [--read] [--display read|md|html|article] [--timeout 60s] [--profile NAME] [--ua AGENT] [--ocr-cache=false] [--no-pandoc] URL|FILE")
		fmt.Fprintln(os.Stderr, "       st [--cdp] --pdf FILE URL|FILE                    (tagged PDF of the page)")
		fmt.Fprintln(os.Stderr, "       st any2html|any2pdf|any2md [-o FILE] DOCUMENT   (convert a document)")
		fmt.Fprintln(os.Stderr, "       st --pandoc                                      (what pandoc can read)")
		fmt.Fprintln(os.Stderr, "       st mail [ACCOUNT [MAILBOX]]                      (mail view; default account, INBOX)")
		os.Exit(2)
	}
	// Read pages of a scan are kept by default; switching that off is a
	// decision the caller makes, not a default (suntoad-ehc).
	browser.NoOCRCache = !*ocrCache

	target := flag.Arg(0)
	if aiFlag != "" && target == "" {
		target = "ai:" + aiFlag
	}
	if isMail {
		target = "mail:"
		mailStart = strings.Join(flag.Args()[1:], " ")
	}

	// The root context lives as long as the browser: one deadline for the whole
	// session made every link fail after a minute ("context deadline exceeded",
	// measured 2026-11-25). Each operation gets its own limit instead, below.
	// SIGTERM as well as Ctrl-C: a killed st must still stop the browser it
	// started (suntoad-6ao.1).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	prof, err := profile.Open(*profName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "st: profile: %v\n", err)
		os.Exit(1)
	}
	sess := fetch.New()
	sess.SetUserAgent(*ua)
	sess.Client().Jar = prof.Jar()
	sess.SetStore(prof)
	defer func() {
		if err := prof.Save(); err != nil {
			fmt.Fprintf(os.Stderr, "st: profile not saved: %v\n", err)
		}
	}()
	w := *cols
	if w == 0 {
		w = 80
	}
	// Our own browser is the way, always. The headless browser is asked for, by
	// --cdp (or --renderer=cdp) and while browsing by :cdp - and :cdp brings the
	// reader back to our browser again.
	way, note := initialWay(*renderer, *cdp)
	if note != "" {
		statusLine(note)
	}
	// A document, not a screen: one run, the way this run uses (suntoad-6ao).
	if *pdfOut != "" {
		os.Exit(writePDF(ctx, sess, way, *cdpURL, target, w, *pdfOut, *timeout))
	}
	for {
		if *plain {
			// One run, no switching: --plain prints and ends.
			if way == "cdp" {
				session, err := openCDP(ctx, *cdpURL, target, w)
				if err != nil {
					// Ctrl-C or SIGTERM is not a failure to report: it is the
					// user ending the run (suntoad-6ao.1).
					if ctx.Err() != nil {
						os.Exit(130)
					}
					fmt.Fprintf(os.Stderr, "st: %v\n", err)
					os.Exit(1)
				}
				for _, l := range session.page.Lines() {
					fmt.Println(l.Text)
				}
				statusLine(session.note)
				prof.Visit(session.page.URL(), session.page.Title())
				session.Close()
				return
			}
			pctx, cancel := context.WithTimeout(ctx, *timeout)
			page, err := browser.LoadWith(pctx, sess, target, w, statusLine)
			cancel()
			if err != nil {
				fmt.Fprintf(os.Stderr, "st: %v\n", err)
				os.Exit(1)
			}
			if *displayName != "" {
				view, ok := browser.ParseDisplay(*displayName)
				if !ok {
					fmt.Fprintf(os.Stderr, "st: unknown view %q - read, md, html, article\n", *displayName)
					os.Exit(2)
				}
				if err := page.SetDisplay(view, sess, ctx, w); err != nil {
					fmt.Fprintf(os.Stderr, "st: %v\n", err)
					os.Exit(1)
				}
			}
			if *readOnly {
				// The article view, headless: the same extraction the screen uses.
				if err := page.SetDisplay(browser.DisplayArticle, sess, ctx, w); err != nil {
					fmt.Fprintf(os.Stderr, "st: %v\n", err)
					os.Exit(1)
				}
			}
			for _, l := range page.Lines {
				fmt.Println(l.Text)
			}
			prof.Visit(page.URL, page.Title)
			return
		}
		var sw *switchRequest
		var err error
		if way == "cdp" {
			sw, err = runCDPWay(ctx, *cdpURL, target, w)
		} else {
			sw, err = runEngineWay(ctx, sess, prof, target, mailStart, w, *timeout, way)
		}
		if err != nil {
			if ctx.Err() != nil {
				os.Exit(130)
			}
			fmt.Fprintf(os.Stderr, "st: %v\n", err)
			os.Exit(1)
		}
		if sw == nil {
			return
		}
		target, way = sw.url, sw.way
	}
}

// switchRequest is the one way out of a screen that is not "quit": the visitor
// asked for the other renderer with :cdp.
type switchRequest struct {
	way string // "cdp" or "engine"
	url string
}

func (s *switchRequest) Error() string { return "switch to " + s.way }

// runEngineWay is our own browser, screen and keys (suntoad-6ao.8).
func runEngineWay(ctx context.Context, sess *fetch.Session, prof *profile.Profile, target, mailStart string, w int, op time.Duration, way string) (*switchRequest, error) {
	err := run(ctx, sess, prof, target, mailStart, w, op, way)
	var sw *switchRequest
	if errors.As(err, &sw) {
		return sw, nil
	}
	return nil, err
}

// runCDPWay is the headless browser and its reading screen.
func runCDPWay(ctx context.Context, cdpURL, target string, w int) (*switchRequest, error) {
	session, err := openCDP(ctx, cdpURL, target, w)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	err = runCDPReader(ctx, session, w)
	var sw *switchRequest
	if errors.As(err, &sw) {
		return sw, nil
	}
	return nil, err
}

// initialWay says which way the run starts: our browser, unless the headless one
// was asked for. A word about anything else.
func initialWay(renderer string, cdpFlag bool) (way, note string) {
	if cdpFlag || renderer == "cdp" {
		return "cdp", ""
	}
	if renderer == "engine" || renderer == "auto" {
		// "auto" was a default once; it now means the default, which is ours.
		return "engine", ""
	}
	return "engine", fmt.Sprintf("unbekannter Renderer %q - lese mit dem eigenen Browser", renderer)
}

// entry is one place in the history: the page as it was shown, and how far
// down. The page itself is kept, not its address: going back must not fetch
// again. A search result only exists as the answer to a POST, so refetching
// it would request the form instead of the answer - and that request timed
// out in the measured run of 2026-11-19.
type entry struct {
	page *browser.Page
	row  int
}

// app is the running browser: one page, one screen, the history behind it.
// aiFlag is --ai, read before the terminal opens: it decides which page to
// start on.
var aiFlag string

type app struct {
	sess *fetch.Session
	prof *profile.Profile
	scr  tcell.Screen
	view *viewer.Viewer
	page *browser.Page
	// ps is the input line at the bottom (suntoad-5ah.1). It holds the open
	// prompt while one is asking; the histories and the completion function
	// live beside it, so Up reaches what was typed before.
	ps         prompt.State
	cmdHist    []string
	searchHist []string
	// events is the one channel the terminal is read into (see pump).
	events chan tcell.Event
	// addrBook is the recipient list from seen mails (cmd/st/mail_addr.go).
	addrBook *addressBook
	// opTimeout is the limit for one fetch-and-layout, not for the session.
	opTimeout time.Duration
	hist      []entry // pages behind the visitor
	fwd       []entry // pages the visitor came back from
	msg       string
	// fontNote says which font a save used, or why it fell back.
	fontNote string
	// keys and disp are the key table of the reading view and its pending
	// state: gg, dd and the first d of dd live in the dispatcher now, not in a
	// flag on the app (suntoad-5ah.2).
	keys *keymap.Keymap
	disp *keymap.Dispatcher
	// ai is the folded view of a stored agent conversation, nil on any other
	// page. The page is rebuilt on every fold, so it holds the blocks, not the
	// lines.
	ai *aiView
	// pick is the session list of one harness; nil on any other page.
	pick *picker
	// pickSel is the entry under the cursor when it has no readable text (a
	// database session): :fortsetzen can still continue it by its id.
	pickSel *sessions.Entry
	// title is the window title of the terminal, and startDir the directory it
	// shows (the one st was started in).
	// hideMeta keeps everything off the conversation page that is not the
	// conversation: thoughts, tool calls, their outputs.
	// (":focus"); the blocks stay in the session, only the page leaves them out.
	hideMeta bool
	title    *titleWriter
	startDir string
	// lastLayout is when the conversation page was laid out last; it spaces
	// out the redraws of a streaming answer. layoutPending says a deferred
	// layout is already on its way.
	lastLayout    time.Time
	layoutPending bool
	// keyFilter turns the terminal's Ctrl+Enter sequence into one key.
	keyFilter *ctrlEnterFilter
	// live is the running agent conversation; nil unless --ai live:<harness>.
	live *liveState
	// mcp is the MCP server the agent gets at session/new; nil until the
	// first live conversation starts it (suntoad-3md).
	mcp *mcp.Server
	// commentOrig and commentEdited hold the inline comments on agent blocks
	// (suntoad-15k): the original text and the version as edited.
	commentOrig   map[int]string
	commentEdited map[int]string
	commentBlock  int
	// perms remembers what the visitor allowed once and for good; permDlg is
	// the open question, if any (suntoad-drt).
	perms   *perm.Store
	permDlg *permDialog
	// curCtx is the deadline of the key being handled. The key table runs
	// commands as closures, so the context travels through the app instead of
	// a parameter.
	curCtx context.Context
	// quit is set by q, Q and Ctrl-C; the loop returns after the key.
	quit bool
	// quitArmedAt is when the first Q asked; a second Q within the window
	// leaves (suntoad-ai-quit).
	quitArmedAt time.Time
	// defaultWay is how a new buffer reads, set from -renderer/-cdp.
	defaultWay string
	// ways is the table of readers a buffer can ask for by name (suntoad-y29).
	ways map[string]renderer
	// shellLive says a program owns a shell line right now; the watcher asks
	// for a redraw while it is set (suntoad-z3s).
	shellLive atomic.Bool
	// shellHist is what was typed in shell buffers, most recent last.
	shellHist []string
	// switchWay is set by :cdp: the loop leaves with a switchRequest and the
	// other renderer takes the same address.
	switchWay string
	switchURL string
	// suspending is true while Ctrl-Z holds the terminal. The pump must not
	// read a Fini'd screen as a closed terminal in that time.
	suspending atomic.Bool
	// bufs holds the documents of this session, cur is the one on screen.
	bufs []*buffer
	cur  int
	// bufferListPage is the :ls page while it is on screen: Enter switches
	// buffers there instead of following a link.
	bufferListPage *browser.Page
	// listJump is the :links or :felder page while it is on screen: Enter
	// leads to the line the entry came from.
	listJump *listJump
	// dlg is the page a dialog put in front (:open, :fzopen) with the target
	// of every row.
	dlg *dialog
	// filter is the filter view (:fv) while it is in front; filterCtx is how
	// many lines around each hit it shows (default 3).
	filter    *filterState
	filterCtx int
	// src is the source view (R) while it is in front.
	src *srcView
	// edit is the editor while it owns the buffer in front, confirm the key a
	// question waits for (dd asks before it deletes a line).
	edit    *editSession
	confirm func(keymap.Key)
	// regs is the yank register (y, p).
	regs register
}

// run brings the screen up before the page is loaded. A page can take ten
// seconds - earthartsky.de/blog was measured at 9.6 s of layout against 0.18 s
// of fetching - and a blank terminal in that time says nothing: no sign whether
// it works, waits or hangs. So the screen is up first, and every phase the
// reader reports appears on the status line at once (suntoad-3yu).
func run(ctx context.Context, sess *fetch.Session, prof *profile.Profile, target, mailStart string, cols int, op time.Duration, startWay string) error {
	if err := checkTerminal(); err != nil {
		return err
	}
	scr, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	if err := scr.Init(); err != nil {
		return err
	}
	defer scr.Fini()
	// Ask for Ctrl+Enter before the first frame: a terminal that honors
	// modifyOtherKeys sends it as a sequence, and ctrlEnterFilter turns that
	// into one key.
	defer askModifyOtherKeys()()
	// The window title says what st is doing, for a reader who is in another
	// window. It goes to /dev/tty, not through tcell.
	titleOut := newTitleWriter()
	defer titleOut.Close()

	if w, _ := scr.Size(); w > 0 {
		cols = w
	}
	startDir, _ := os.Getwd()
	a := &app{sess: sess, prof: prof, scr: scr, view: &viewer.Viewer{}, events: make(chan tcell.Event), opTimeout: op, filterCtx: 3,
		commentBlock: -1,
		title:        titleOut, startDir: startDir}
	a.keyFilter = newCtrlEnterFilter(a.events)
	// Whatever ends the session - Q, Ctrl-C, an error - the agents go with it.
	defer a.shutdownAgents()
	// New buffers read the way this run was started (suntoad-y29).
	a.defaultWay = startWay
	a.registerWays()
	// Grants live with the profile: another profile may allow other things.
	a.perms = &perm.Store{Path: filepath.Join(prof.Dir(), "permissions.json")}
	a.keys = a.buildKeymap()
	a.disp = keymap.NewDispatcher(a.keys)
	// One reader for the whole session: a key pressed while a page loads has to
	// reach the wait, and two goroutines reading the terminal would race.
	go a.pump()
	a.placeholder(target)
	// --ai opens a stored conversation or the list of them (suntoad-ai-waehler).
	if aiFlag != "" {
		if h := liveHarness(aiFlag); h != "" {
			a.startLive(h, "", cols)
			return a.loop(ctx)
		}
		if i := strings.IndexByte(aiFlag, ':'); i >= 0 {
			a.msg = fmt.Sprintf("%s: einzelne Sitzungen aus der Datenbank brauchen noch ihren Leser", aiFlag[:i])
			if page := a.aiPageIfTranscript(aiFlag[i+1:], cols); page != nil {
				a.setPage(page)
				a.bufs = []*buffer{{page: page, name: bufferName(page)}}
				a.cur = 0
				a.msg = fmt.Sprintf("session: %d blocks", len(a.ai.sess.Blocks))
				return a.loop(ctx)
			}
			return nil
		}
		a.bufs = []*buffer{{page: browser.BuiltPage("Sessions", nil)}}
		a.cur = 0
		harness, dest := aiFlag, ""
		if i := strings.IndexByte(aiFlag, '@'); i > 0 {
			harness, dest = aiFlag[:i], aiFlag[i+1:]
		}
		a.aiPicker(harness, dest, cols, false)
		return a.loop(ctx)
	}
	// "st mail [ACCOUNT [MAILBOX]]" starts straight in the mail view, no web
	// page needed (suntoad mail start).
	if strings.HasPrefix(target, "mail:") {
		base := browser.BuiltPage("Mail", nil)
		a.setPage(base)
		a.bufs = []*buffer{{page: base, name: "mail"}}
		a.cur = 0
		if err := a.mailStart(ctx, mailStart); err != nil {
			return err
		}
		return a.loop(ctx)
	}
	// A stored agent conversation gets the folded view: the blocks are known
	// there, so a tool call can be closed to one line (suntoad-ai-faltung).
	if page := a.aiPageIfTranscript(target, cols); page != nil {
		a.setPage(page)
		a.bufs = []*buffer{{page: page, name: bufferName(page), mod: fileMod(page)}}
		a.cur = 0
		a.msg = fmt.Sprintf("session: %d blocks", len(a.ai.sess.Blocks))
		return a.loop(ctx)
	}
	loadCtx, cancelLoad := a.opContext(ctx)
	page, cancelled, err := a.load(loadCtx, target, cols)
	cancelLoad()
	if err != nil {
		return err
	}
	if cancelled {
		return nil
	}
	a.setPage(page)
	a.bufs = []*buffer{{page: page, name: bufferName(page), mod: fileMod(page)}}
	a.cur = 0
	return a.loop(ctx)
}

// pump is the only reader of the terminal. It ends when the screen does, and
// closing the channel is what tells the waiters: a closed channel answers nil
// instead of blocking, so no caller can hang on a dead terminal.
func (a *app) pump() {
	defer close(a.events)
	for {
		// While Ctrl-Z holds the terminal the screen is Fini'd and PollEvent
		// has nothing to give; that is not a closed terminal.
		if a.suspending.Load() {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		ev := a.scr.PollEvent()
		if ev == nil {
			if a.suspending.Load() {
				continue
			}
			return
		}
		// Ctrl+Enter arrives as a rune burst; the filter turns it back into
		// one key before anyone else sees the characters.
		for _, e := range a.keyFilter.feed(ev) {
			a.events <- e
		}
	}
}

// nextEvent waits for the next keystroke or resize; nil means the terminal is
// gone.
func (a *app) nextEvent() tcell.Event { return <-a.events }

// load fetches and lays out the page while the keys stay readable: q and Ctrl+C
// drop the wait instead of being answered after the layout. Nothing joins the
// layout afterwards - the engine's own layout has no stop switch, and a page
// nobody waits for costs nothing once the process ends.
func (a *app) load(ctx context.Context, target string, cols int) (page *browser.Page, cancelled bool, err error) {
	type result struct {
		page *browser.Page
		err  error
	}
	// The reporter runs in the loader's goroutine, so it hands the lines over
	// instead of drawing: the screen belongs to this goroutine alone.
	progress := make(chan string, 32)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan result, 1)
	go func() {
		p, err := a.loadWay(ctx, a.wayOf(), target, cols, func(msg string) { progress <- msg })
		done <- result{p, err}
	}()
	for {
		select {
		case r := <-done:
			return r.page, false, r.err
		case msg := <-progress:
			a.progress(msg)
		case ev := <-a.events:
			if ev == nil {
				cancel()
				return nil, true, nil
			}
			switch ev := ev.(type) {
			case *tcell.EventKey:
				switch {
				case ev.Key() == tcell.KeyCtrlC, ev.Rune() == 'q', ev.Rune() == 'Q':
					cancel()
					return nil, true, nil
				}
			case *eventLive:
				a.liveApply()
			case *eventMCP:
				text, err := a.serveMCP(ev.req.tool, ev.req.args, ctx)
				ev.req.reply <- mcpReply{text: text, err: err}
			case *eventShell:
				a.shellRefresh()
			case *tcell.EventResize:
				a.scr.Sync()
			}
		}
	}
}

// pageWidth is the terminal width for laying out a page, with a readable
// fallback when there is no screen (unit tests, conversions).
func (a *app) pageWidth() int {
	if a.scr == nil {
		return 80
	}
	if w, _ := a.scr.Size(); w > 0 {
		return w
	}
	return 80
}

// progress is the reporter the loader writes to: one line says what is
// happening, and the screen shows it at once.
func (a *app) progress(msg string) {
	a.msg = "st: " + msg
	if a.page == nil {
		// First page still loading: the message waits in msg for the first draw.
		return
	}
	a.draw()
}

// placeholder is the page in front of the load: one line, so the screen has
// something to draw while the page is being fetched and laid out.
func (a *app) placeholder(target string) {
	a.page = &browser.Page{URL: target, Lines: []browser.Line{{Text: "", Field: -1}}}
	a.view.Lines = [][]rune{[]rune("")}
	// The way out is said while it is still possible: the layout can take ten
	// seconds, and a visitor who wants to leave needs to know the key now.
	a.msg = "loading " + shorten(target, 44) + " - q bricht ab"
	a.draw()
}

// opContext gives one operation its own time limit: opening a page, reloading,
// sending a form. The root context is the session and carries no deadline.
func (a *app) opContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if a.opTimeout <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, a.opTimeout)
}

// loop handles keys until the visitor leaves.
func (a *app) loop(ctx context.Context) error {
	for {
		a.draw()
		ev := a.nextEvent()
		if ev == nil {
			return nil
		}
		switch ev := ev.(type) {
		case *eventLive:
			a.liveApply()
		case *eventMCP:
			text, err := a.serveMCP(ev.req.tool, ev.req.args, ctx)
			ev.req.reply <- mcpReply{text: text, err: err}
		case *eventShell:
			a.shellRefresh()
		case *tcell.EventResize:
			a.scr.Sync()
			newCols, _ := a.scr.Size()
			a.reflow(ctx, newCols)
		case *tcell.EventKey:
			// Esc answers an open permission question with no, before any
			// other binding can claim the key.
			if a.permDlg != nil && ev.Key() == tcell.KeyEscape {
				// -1 means "no choice": answerPerm sends the agent's own
				// refusal instead of guessing its position in the list.
				a.answerPerm(-1)
				continue
			}
			opCtx, cancel := a.opContext(ctx)
			a.curCtx = opCtx
			a.msg = ""
			a.dispatch(ev)
			cancel()
			if a.switchWay != "" {
				return &switchRequest{way: a.switchWay, url: a.switchURL}
			}
			if a.quit {
				return nil
			}
		}
	}
}

// askCDP is :cdp in our own browser: the headless one reads the same address, and
// the screen hands over. Asking for "cdp off" here says the browser already has
// the page.
func (a *app) askCDP(arg string) {
	switch strings.TrimSpace(arg) {
	case "", "on":
		// The buffer, not the whole run: another buffer keeps its own way.
		a.setWay("cdp")
	case "off":
		a.setWay("engine")
	default:
		a.msg = "cdp, cdp on or cdp off"
	}
}

// setPage shows p from the top.
func (a *app) setPage(p *browser.Page) {
	if a.prof != nil {
		a.prof.Visit(p.URL, p.Title)
	}
	a.page = p
	// The current buffer follows a navigation (a link, back, reload), and a
	// page other than the buffer list means Enter follows links again.
	a.bufferListPage = nil
	a.listJump = nil
	a.dlg = nil
	a.filter = nil
	a.src = nil
	// No editor, no edit table: a page that arrives while the editor is gone
	// must not leave the dispatcher typing into nothing.
	if a.edit == nil && a.disp != nil && a.disp.Mode() != keymap.ModeNormal {
		a.disp.SetMode(keymap.ModeNormal)
	}
	if len(a.bufs) > 0 && a.cur < len(a.bufs) {
		b := a.bufs[a.cur]
		// A mail view stays attached to its buffer while another page is in
		// front (a link or an attachment), so coming back restores the mail
		// keys; mailHere only answers when its own page is in front.
		b.page = p
		b.mod = fileMod(p)
		if p.URL != "" {
			// A page the browser made itself (:ls, :sl, the help) has no
			// address and must not rename the buffer.
			b.name = bufferName(p)
		}
	}
	a.view.Lines = p.Runes()
	if len(a.view.Lines) == 0 {
		a.view.Lines = [][]rune{[]rune("")}
	}
	a.view.CursorRow, a.view.CursorCol = 0, 0
	a.view.TopRow, a.view.LeftCol = 0, 0
}

func (a *app) reflow(ctx context.Context, cols int) {
	if a.srcActive() {
		a.rebuildSource(cols)
		return
	}
	if a.filterActive() {
		// The filter view is already lines of text: nothing to wrap.
		a.msg = fmt.Sprintf("%d Treffer, %d Zeilen Kontext", len(a.filter.rows), a.filter.ctx)
		return
	}
	if a.dlg != nil && a.page == a.dlg.page {
		// The dialog lists short names; a new width changes nothing in it.
		return
	}
	if mv := a.mailHere(); mv != nil {
		// A mail page is built by us; a resize rebuilds the level in front
		// instead of falling back to the profile history.
		row := a.view.CursorRow
		switch mv.level {
		case mailAccounts:
			a.mailAccounts(ctx, mv)
		case mailMailboxes:
			a.mailMailboxes(ctx, mv, mv.account)
		case mailEnvelopes:
			a.renderEnvelopes(mv)
		case mailMessage:
			if mv.msg != nil {
				a.renderMessage(ctx, mv)
			}
		}
		if row < len(a.view.Lines) {
			a.view.CursorRow = row
			a.view.EnsureBounds()
		}
		return
	}
	if nv := a.noteHere(); nv != nil {
		row := a.view.CursorRow
		switch nv.level {
		case noteAccounts:
			a.noteAccounts(ctx, nv)
		case noteList:
			a.renderNotes(nv)
		case noteMessage:
			if nv.opened != nil {
				a.renderNoteMessage(ctx, nv)
			}
		}
		if row < len(a.view.Lines) {
			a.view.CursorRow = row
			a.view.EnsureBounds()
		}
		return
	}
	if a.pick != nil && a.page != nil && a.page.Built {
		// The session list is rebuilt at the new width instead of being
		// replaced by the history page, and the cursor stays on its entry.
		keep := a.pick.pickAt(a.view.CursorRow)
		page := a.pick.build(a.pageWidth(), a.pick.cwd, a.pick.all)
		a.setPage(page)
		if keep >= 0 {
			for i, e := range a.pick.rows {
				if e == keep {
					a.view.CursorRow = i
					break
				}
			}
		}
		a.view.EnsureBounds()
		return
	}
	if a.ai != nil && a.page != nil && a.page.Built {
		// A conversation is laid out again from its blocks at the new width,
		// with the fold state kept.
		a.aiRebuild()
		return
	}
	if a.page.Built {
		// A page the browser made itself has no source to lay out again:
		// rebuild it from the profile, without touching the history stack.
		page, _ := a.historyPage()
		if page != nil {
			row := a.view.CursorRow
			a.setPage(page)
			if row < len(a.view.Lines) {
				a.view.CursorRow = row
			}
		}
		return
	}
	err := a.page.Relayout(ctx, a.sess, cols)
	if err != nil {
		a.msg = err.Error()
		return
	}
	row := a.view.CursorRow
	a.setPage(a.page)
	if row < len(a.view.Lines) {
		a.view.CursorRow = row
	}
}

// height is how many lines the content area shows, the status line aside.
func (a *app) height() int {
	_, h := a.scr.Size()
	if h < 2 {
		return 1
	}
	return h - 1
}

// statusText is what the last row says: a message when there is one, and the
// selection while one is being made. Nothing else - no position counter and no
// key help, because a row that changes on every key makes a screenreader jump
// (Martin, 04.12.).
func (a *app) statusText() string {
	status := a.msg
	if sel := a.view.SelectionStatus(); sel != "" {
		if status != "" {
			return sel + " | " + status
		}
		return sel
	}
	return status
}

// inputBlockRows is how many rows the input line keeps for itself while it is
// open - enough for a few wrapped lines, and stable so the block does not move
// while the text grows.
const inputBlockRows = 6

func (a *app) draw() {
	// The status row carries a message and nothing else. No position, no key
	// help: every change there makes a screenreader move, and a reader who
	// steps through a page would hear the same row after every key (Martin,
	// 04.12.). An unchanged row is not written again - tcell compares cells.
	status := a.statusText()
	if a.msg != "" {
		// Keep a history of what was said (:sl). appendMessage dedupes
		// nothing, so compare with the last entry: draw runs on every key.
		if msgs := a.view.Messages; len(msgs) == 0 || msgs[len(msgs)-1] != a.msg {
			a.view.SetStatus(a.msg)
		}
	}
	a.view.Status = status
	// The input line owns the bottom rows while it is open - one row, or more
	// as soon as it wraps. The page must not write them, or the prompt ends up
	// rewriting the whole input after every keystroke.
	a.view.ReservedRows = 0
	if a.ps.Active {
		w, h := a.scr.Size()
		// A block of fixed height at the bottom: the text grows downwards in
		// it. Growing upwards would move every row above at each wrap, and the
		// whole input would be written again - a screenreader reads it from
		// the first character (Martin, 04.12.).
		block := min(max(a.ps.Rows(w), inputBlockRows), max(h-2, 1))
		a.ps.Block = block
		a.view.ReservedRows = block
	}
	if err := a.view.RenderScreen(a.scr); err != nil {
		return
	}
	// The prompt owns the status row while it is open: it draws over it and
	// puts the cursor there, so a screenreader reads what is being typed.
	if a.ps.Active {
		w, h := a.scr.Size()
		a.ps.Render(a.scr, h-1, w)
	}
	a.updateTitle()
	a.scr.Show()
}

// dispatch hands one key press to the key table and reports what came back. A
// command that fails leaves its message on the status line; Esc cancels an open
// sequence (a first d or g) and clears the message.
func (a *app) dispatch(ev *tcell.EventKey) {
	// A program that owns a shell line gets the keys as they come.
	if a.shellRawKey(ev) {
		return
	}
	k := toKey(ev)
	// A key the reader presses himself ends the following: he is reading now,
	// not waiting for the answer. ':' opens the command line and keeps it.
	if a.live != nil && !a.ps.Active && !(k.Code == keymap.KeyRune && k.Rune == ':') {
		a.live.mu.Lock()
		a.live.follow = false
		a.live.mu.Unlock()
	}
	if a.confirm != nil {
		f := a.confirm
		a.confirm = nil
		f(k)
		return
	}
	if a.insertMode() && a.insertKey(k) {
		return
	}
	if a.mailKey(k) {
		return
	}
	if a.edit != nil && k.Code == keymap.KeyEsc {
		// The keymap keeps Esc out of the tables (it cancels sequences), so edit
		// mode takes it here: a selection goes first, then the editor.
		if a.view.SelectMode != viewer.SelNone {
			a.view.ClearSelection()
			a.msg = ""
			return
		}
		a.leaveEdit()
		return
	}
	res, err := a.disp.Feed(k)
	if err != nil {
		a.msg = err.Error()
		return
	}
	if res == keymap.ResultCancelled {
		a.msg = ""
		return
	}
	if res == keymap.ResultUnhandled && k.Code == keymap.KeyEsc {
		// Esc closes a dialog the browser made itself (the keymap leaves Esc
		// alone when no sequence was waiting).
		a.escape(a.curCtx)
	}
}

// toKey translates a tcell event into the terminal-free key of the keymap
// package. Shift+Tab counts as Tab with Shift; Ctrl+letter becomes the rune with
// Ctrl, which is how tcell reports it. Shift is dropped from a printable rune:
// the character already carries the case, and binding 'S' must not need a
// shift flag a terminal may or may not send.
func toKey(ev *tcell.EventKey) keymap.Key {
	mod := keymap.ModNone
	if ev.Modifiers()&tcell.ModShift != 0 {
		mod |= keymap.ModShift
	}
	if ev.Modifiers()&tcell.ModCtrl != 0 {
		mod |= keymap.ModCtrl
	}
	if ev.Modifiers()&tcell.ModAlt != 0 {
		mod |= keymap.ModAlt
	}

	switch ev.Key() {
	case tcell.KeyRune:
		return keymap.Key{Code: keymap.KeyRune, Rune: ev.Rune(), Mod: mod &^ keymap.ModShift}
	case tcell.KeyEscape:
		return keymap.KeyOf(keymap.KeyEsc)
	case tcell.KeyEnter:
		return keymap.Key{Code: keymap.KeyEnter, Mod: mod}
	case tcell.KeyTab:
		return keymap.Key{Code: keymap.KeyTab, Mod: mod}
	case tcell.KeyBacktab:
		return keymap.Key{Code: keymap.KeyTab, Mod: mod | keymap.ModShift}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		return keymap.KeyOf(keymap.KeyBackspace)
	case tcell.KeyDelete:
		return keymap.KeyOf(keymap.KeyDelete)
	case tcell.KeyUp:
		return keymap.KeyOf(keymap.KeyUp)
	case tcell.KeyDown:
		return keymap.KeyOf(keymap.KeyDown)
	case tcell.KeyLeft:
		return keymap.KeyOf(keymap.KeyLeft)
	case tcell.KeyRight:
		return keymap.KeyOf(keymap.KeyRight)
	case tcell.KeyHome:
		return keymap.KeyOf(keymap.KeyHome)
	case tcell.KeyEnd:
		return keymap.KeyOf(keymap.KeyEnd)
	case tcell.KeyPgUp:
		return keymap.KeyOf(keymap.KeyPgUp)
	case tcell.KeyPgDn:
		return keymap.KeyOf(keymap.KeyPgDn)
	default:
		if ev.Key() >= tcell.KeyCtrlA && ev.Key() <= tcell.KeyCtrlZ {
			return keymap.Key{
				Code: keymap.KeyRune,
				Rune: rune('a' + (ev.Key() - tcell.KeyCtrlA)),
				Mod:  mod | keymap.ModCtrl,
			}
		}
	}
	return keymap.KeyOf(keymap.KeyNone)
}

// commandPrompt opens the colon line and runs what was typed.
func (a *app) commandPrompt() {
	line, ok := a.ask(prompt.PromptCommand, ":", a.cmdHist)
	if !ok || strings.TrimSpace(line) == "" {
		return
	}
	a.cmdHist = append(a.cmdHist, line)
	done, err := a.command(a.curCtx, line)
	if err != nil {
		a.msg = err.Error()
	}
	if done {
		a.quit = true
	}
}

// searchPrompt asks for a term and searches the visible lines in dir's
// direction. dir < 0 uses '?' and searches backwards.
func (a *app) searchPrompt(dir int, mode searchMode) {
	if a.filterActive() {
		a.searchInFilter(dir, mode)
		return
	}
	if mv := a.mailHere(); mv != nil && mv.level == mailEnvelopes {
		a.mailFilterPrompt(dir, mode)
		return
	}
	kind, prefix := promptKindFor(dir, mode)
	term, ok := a.ask(kind, prefix, a.searchHist)
	if !ok || term == "" {
		return
	}
	a.searchHist = append(a.searchHist, term)
	a.searchTerm(term, dir, mode)
}

// searchTerm runs one search on the page in front, in the kind asked for.
func (a *app) searchTerm(term string, dir int, mode searchMode) {
	switch mode {
	case searchRegex:
		found, err := a.view.SearchRegex(term, dir)
		if err != nil {
			a.msg = "Regex: " + err.Error()
			return
		}
		if !found {
			a.msg = "not found: " + term
		}
	case searchFuzzy:
		if !a.view.SearchFuzzy(term, dir) {
			a.msg = "not found: " + term
		}
	default:
		if !a.view.Search(term, dir) {
			a.msg = "not found: " + term
		}
	}
}

// repeatSearch is n and N: the last search again, in the last kind. In the
// filter view it moves through the rows on screen, because the rows already are
// the hits of the source page.
func (a *app) repeatSearch(dir int) {
	if a.filterActive() {
		a.moveFilterHit(dir)
		return
	}
	if !a.view.RepeatSearch(dir) {
		if a.view.LastSearch != "" {
			a.msg = "not found: " + a.view.LastSearch
		}
	}
}

// moveFilterHit steps to the next or previous row in the filter view.
func (a *app) moveFilterHit(dir int) {
	row := a.view.CursorRow + dir
	for row >= 0 && row < len(a.filter.rows) {
		if a.filter.rows[row] >= 0 {
			a.view.CursorRow = row
			a.view.EnsureBounds()
			return
		}
		row += dir
	}
	if dir > 0 {
		a.msg = "no more match in the view - / searches in the source file"
	} else {
		a.msg = "no earlier match in the view"
	}
}

// readImageText is T: read the picture on the current line on request. A page
// can hide its pictures; pressing T puts the text of the picture under the
// cursor on a page of its own with B back. The command :readImage does the same.
func (a *app) readImageText() error {
	if a.view.CursorRow < 0 || a.view.CursorRow >= len(a.page.Lines) {
		a.msg = "no picture here"
		return nil
	}
	line := a.page.Lines[a.view.CursorRow]
	if line.Image == "" {
		a.msg = "no picture here"
		return nil
	}
	doc, err := browser.PictureText(a.curCtx, a.sess, line.Image, a.progress)
	if err != nil {
		return err
	}
	w, _ := a.scr.Size()
	page, err := browser.TextPage(a.curCtx, a.sess, doc, line.Image, "Bildtext", w)
	if err != nil {
		return err
	}
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.fwd = nil
	a.setPage(page)
	a.msg = "picture read: B comes back"
	return nil
}

// morePages reads the next pages of a scan; the page says so in its text until
// the visitor asks (suntoad-ehc).
func (a *app) morePages() error {
	if a.page.More == nil {
		a.msg = "nichts mehr zu lesen"
		return nil
	}
	n, err := a.page.More(a.curCtx, a.progress)
	if err != nil {
		return err
	}
	w, _ := a.scr.Size()
	a.reflow(a.curCtx, w)
	a.msg = fmt.Sprintf("%d Seite(n) nachgelesen", n)
	return nil
}

// jump moves the cursor to the next target of a kind, or says why it cannot.
func (a *app) jump(k nav.Kind, level, dir int) {
	from := a.view.CursorRow
	line, ok := a.page.Nav.Seek(from, k, level, dir)
	if !ok && dir > 0 && from <= 0 {
		// At the top the first target counts as next: h is also the jump
		// into the content.
		line, ok = a.page.Nav.First(k, level)
		if ok && line == from {
			line, ok = a.page.Nav.Seek(from, k, level, dir)
		}
	}
	if !ok {
		a.msg = noMore(k, level, dir)
		return
	}
	a.view.CursorRow = line
	a.view.EnsureBounds()
}

// noMore says what is not there, in the words the status bar uses.
func noMore(k nav.Kind, level, dir int) string {
	word, what := "weitere", k.String()
	if dir < 0 {
		word = "frühere"
	}
	switch k {
	case nav.Heading:
		if level > 0 {
			return fmt.Sprintf("keine %s Überschrift der Stufe %d", word, level)
		}
		return "keine " + word + " Überschrift"
	case nav.List:
		return "keine " + word + " Liste"
	case nav.Link:
		if dir < 0 {
			return "kein früherer Link"
		}
		return "kein weiterer Link"
	case nav.Field:
		if dir < 0 {
			return "kein früheres Feld"
		}
		return "kein weiteres Feld"
	}
	return "nichts gefunden: " + what
}

// headingJump turns a rune into the heading level it asks for and its
// direction: 1..6 go forward, and the shifted characters on a German keyboard
// (! " § $ % &) go backward. The mapping is by character, not by key code, so
// it is measured on the keyboard and not assumed.
func headingJump(r rune) (level, dir int, ok bool) {
	switch r {
	case '1', '2', '3', '4', '5', '6':
		return int(r - '0'), 1, true
	case '!', '"', '§', '$', '%', '&':
		return strings.IndexRune(`!"§$%&`, r) + 1, -1, true
	}
	return 0, 0, false
}

// currentLink is the link the cursor is on: the first one whose text does not
// start after the cursor.
func (a *app) currentLink() *browser.LinkRef {
	if a.view.CursorRow < 0 || a.view.CursorRow >= len(a.page.Lines) {
		return nil
	}
	line := a.page.Lines[a.view.CursorRow]
	for i := range line.Links {
		if line.Links[i].Col >= a.view.CursorCol {
			return &line.Links[i]
		}
	}
	if len(line.Links) > 0 {
		return &line.Links[0]
	}
	return nil
}

// nextLink moves the cursor to the next line that carries a link, and back to
// the top when there is none below.
func (a *app) nextLink(dir int) {
	n := len(a.page.Lines)
	if n == 0 {
		return
	}
	for step := 1; step <= n; step++ {
		var row int
		if dir > 0 {
			row = (a.view.CursorRow + step) % n
		} else {
			row = ((a.view.CursorRow-step)%n + n) % n
		}
		if line := a.page.Lines[row]; len(line.Links) > 0 {
			a.view.CursorRow = row
			a.view.CursorCol = line.Links[0].Col
			a.view.EnsureBounds()
			return
		}
	}
}

// follow opens the link under the cursor.
func (a *app) follow(ctx context.Context) error {
	if a.filterActive() {
		return a.filterEnter(ctx)
	}
	if a.dlg != nil && a.page == a.dlg.page {
		return a.dialogEnter(ctx)
	}
	if a.bufferListPage != nil && a.page == a.bufferListPage {
		a.switchTo(a.view.CursorRow)
		return nil
	}
	if mv := a.mailHere(); mv != nil {
		return a.mailEnter(ctx, mv)
	}
	if nv := a.noteHere(); nv != nil {
		return a.noteEnter(ctx, nv)
	}
	if a.listEnter() {
		return nil
	}
	l := a.currentLink()
	if l == nil {
		a.msg = "no link here"
		return nil
	}
	if err := a.open(ctx, l.Href); err != nil {
		a.msg = err.Error()
	}
	return nil
}

func (a *app) open(ctx context.Context, target string) error {
	if a.blockedByDirtyEdit() {
		return nil
	}
	page, err := a.loadWay(ctx, a.wayOf(), target, a.pageWidth(), a.progress)
	if err != nil {
		return err
	}
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.fwd = nil // a new way forward
	a.setPage(page)
	return nil
}

// escape is Esc when no key sequence was waiting: it closes a page the browser
// made itself (the history, :ls, :sl, :open, :fzopen, the help) and otherwise
// does nothing. A fetched page stays, Esc is not "back" there.
func (a *app) escape(ctx context.Context) {
	if a.view.SelectMode != viewer.SelNone {
		a.view.ClearSelection()
		a.msg = ""
		return
	}
	if mv := a.mailHere(); mv != nil && mv.level == mailMessage {
		if err := a.mailBackToEnvelopes(ctx, mv); err != nil {
			a.msg = err.Error()
		}
		return
	}
	if nv := a.noteHere(); nv != nil && nv.level == noteMessage {
		if err := a.noteBackToNotes(ctx, nv); err != nil {
			a.msg = err.Error()
		}
		return
	}
	if a.mailHere() == nil && a.noteHere() == nil && (a.mailHistoryTop() || a.noteHistoryTop()) && len(a.hist) > 0 {
		if err := a.back(ctx); err != nil {
			a.msg = err.Error()
		}
		return
	}
	if !a.page.Built || len(a.hist) == 0 {
		return
	}
	if err := a.back(ctx); err != nil {
		a.msg = err.Error()
	}
}

// back returns to the page before, at the line the visitor left it.
func (a *app) back(ctx context.Context) error {
	if len(a.hist) == 0 {
		a.msg = "no page before"
		return nil
	}
	e := a.hist[len(a.hist)-1]
	a.hist = a.hist[:len(a.hist)-1]
	a.fwd = append(a.fwd, entry{page: a.page, row: a.view.CursorRow})
	a.setPage(e.page)
	if e.row < len(a.view.Lines) {
		a.view.CursorRow = e.row
	}
	return nil
}

// forward returns to the page the visitor came back from, if any.
func (a *app) forward(ctx context.Context) error {
	if len(a.fwd) == 0 {
		a.msg = "no page after"
		return nil
	}
	e := a.fwd[len(a.fwd)-1]
	a.fwd = a.fwd[:len(a.fwd)-1]
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.setPage(e.page)
	if e.row < len(a.view.Lines) {
		a.view.CursorRow = e.row
	}
	return nil
}

// histLimit is how many pages the history keeps. The pages themselves are
// held, not their addresses, so the history has to end somewhere: fifty
// pages of text is more than a session uses and small enough not to grow.
const histLimit = 50

// pushHist adds a page behind the visitor, dropping the oldest beyond the
// limit.
func (a *app) pushHist(e entry) {
	a.hist = append(a.hist, e)
	if len(a.hist) > histLimit {
		a.hist = a.hist[1:]
	}
}

// ask opens the input line and returns what was typed. ok is false when the
// visitor cancelled (Escape or Ctrl-C) or the terminal went away; the caller
// then leaves everything as it was.
func (a *app) ask(kind prompt.Kind, prefix string, hist []string) (string, bool) {
	a.ps.Start(kind, prefix, hist)
	// Only the command line is the multi-line editor; Start resets the flag, so
	// this is the one place that turns it on (suntoad-u9k, suntoad-ai-multiline).
	a.ps.Multi = kind == prompt.PromptCommand
	if kind == prompt.PromptCommand {
		// A command line here is a message or several commands: Enter starts
		// a new line, Ctrl+D sends (suntoad-ai-multiline).
		a.ps.Multi = true
		a.ps.SetCompletion(commandCompletion)
	}
	defer a.ps.Reset()
	v, ok := a.runPrompt()
	if ok && kind == prompt.PromptCommand {
		// Commands are one line: a newline typed into the multi-line prompt
		// separates words, not commands. A message keeps its lines, because
		// it is prose and :msg carries it unchanged.
		if !isMessageLine(v) {
			v = strings.Join(strings.Fields(v), " ")
		}
	}
	return v, ok
}

// isMessageLine says the typed line is ":msg ..." (or ":message"), whose text
// keeps its line breaks.
func isMessageLine(line string) bool {
	name, _ := splitCommand(line)
	return name == "msg" || name == "message"
}

// askValue is the input line for a form field: it opens with the value the
// field holds now, cursor at its end, so the visitor edits instead of retyping.
func (a *app) askValue(prefix, value string) (string, bool) {
	a.ps.Start(prompt.PromptCommand, prefix, nil)
	a.ps.SetValue(value)
	defer a.ps.Reset()
	return a.runPrompt()
}

// runPrompt reads keys until the line is accepted or cancelled. The screen
// belongs to this goroutine; draw() renders the prompt over the status row.
func (a *app) runPrompt() (string, bool) {
	a.msg = ""
	for {
		a.draw()
		ev := a.nextEvent()
		if ev == nil {
			return "", false
		}
		key, ok := ev.(*tcell.EventKey)
		if !ok {
			if _, resize := ev.(*tcell.EventResize); resize {
				a.scr.Sync()
			}
			continue
		}
		// Ctrl-C cancels the line and must not reach the prompt: tcell reports
		// it as the rune 'c' with ModCtrl, and the prompt would type it.
		if key.Key() == tcell.KeyCtrlC {
			return "", false
		}
		// A comment edit sits on top of a block and Esc is how a vim reader
		// leaves an insert mode: it keeps what was typed instead of throwing
		// it away. Ctrl-C is the cancel that discards it (Martin, 07.12.).
		if key.Key() == tcell.KeyEscape && a.commentBlock >= 0 {
			return string(a.ps.Buf), true
		}
		// While a comment is being edited, Ctrl+Enter finishes the edit and
		// stores it; it does not send (suntoad-15k).
		if key.Key() == tcell.KeyEnter && key.Modifiers()&tcell.ModCtrl != 0 && a.commentBlock >= 0 {
			return string(a.ps.Buf), true
		}
		res := a.ps.HandleEvent(input.FromTcell(key))
		if res.Canceled {
			return "", false
		}
		if res.Accepted {
			return res.Value, true
		}
		if res.Bell {
			_ = a.scr.Beep()
		}
	}
}

// commandNames is what Tab offers after the colon. A new command belongs here
// as well as in command(), in helpPage() and in the saveName table.
var commandNames = []string{
	"bn", "bp", "buffers", "display", "e", "fc", "fv", "fvf", "fvr", "fzopen", "fzs", "help",
	"history", "mail", "mbox", "msg", "new", "next", "note-edit", "notes", "onew", "open", "pa", "pandoc", "prev", "raw", "w", "y",
	"quit", "reload", "removeHistory", "readImage", "saveDocx", "saveEpub", "saveHtml",
	"saveImage", "saveNote", "savePdf", "send", "status",
}

// commandCompletion hands the whole list over; the prompt filters by prefix and
// walks the candidates with Tab.
func commandCompletion(string) []string { return commandNames }

// fieldHere is the field on the line the cursor is on, if any.
func (a *app) fieldHere() *browser.Field {
	return a.page.FieldAt(a.view.CursorRow)
}

// activateField is Enter on a field line: a button sends or clicks, a
// checkbox or radio flips, a text field opens the editor and then sends -
// typing a search term and pressing Enter is the whole point of a form.
func (a *app) activateField(ctx context.Context, f *browser.Field) error {
	switch f.Type {
	case "checkbox", "radio":
		return a.clickField(ctx, f)
	case "submit", "button":
		if f.Form < 0 {
			// A button outside a form only has its page's own handler.
			return a.clickField(ctx, f)
		}
		return a.submit(ctx, f)
	}
	v, ok := a.askValue(f.Label+": ", f.Value)
	if !ok {
		return nil
	}
	a.page.SetField(f, v)
	return a.submit(ctx, f)
}

// chooseMultiple asks which options a multi select sends: the choices are shown
// numbered, and the answer is a list of numbers ("1,3"), because that is short
// enough to type and short enough to hear read back.
func (a *app) chooseMultiple(ctx context.Context, f *browser.Field) error {
	var b strings.Builder
	b.WriteString(f.Label + " (mehrere, Zahlen mit Komma): ")
	for i, o := range f.Options {
		b.WriteString(itoa(i+1) + " " + o + "; ")
	}
	answer, ok := a.askValue(b.String(), numbersOf(f.Chosen))
	if !ok {
		return nil
	}
	var idx []int
	for _, fld := range strings.Split(answer, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(fld))
		if err != nil || n < 1 || n > len(f.Options) {
			continue
		}
		idx = append(idx, n-1)
	}
	a.page.SetChoices(f, idx)
	return a.submit(ctx, f)
}

// chooseFile asks for the path of the file a file input sends. It is checked
// before it is taken: a path that is not there would fail on the wire, where the
// message would be about the server and not about the mistake.
func (a *app) chooseFile(ctx context.Context, f *browser.Field) error {
	path, ok := a.askValue(f.Label+" (Datei): ", f.Path)
	if !ok {
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		a.msg = path + ": " + err.Error()
		return nil
	}
	a.page.SetFile(f, path)
	return a.submit(ctx, f)
}

// numbersOf is the current choice as the reader typed it: "1,3", so the prompt
// starts from what is chosen instead of from nothing.
func numbersOf(idx []int) string {
	var parts []string
	for _, i := range idx {
		parts = append(parts, itoa(i+1))
	}
	return strings.Join(parts, ",")
}

func itoa(n int) string { return strconv.Itoa(n) }

// isHistoryPage reports whether the page in front is the history list (:history).
func (a *app) isHistoryPage() bool {
	return a.page != nil && a.page.Built && strings.HasPrefix(a.page.Title, "history - Profil ")
}

// dropVisit is dd in the history: it removes that visit from the profile at
// once, like dd removes a line in the editor, and leaves the cursor on the
// next line. On a page that is not the history it does nothing and says so.
func (a *app) dropVisit() error {
	if !a.isHistoryPage() {
		a.msg = "dd deletes only in the history (:history)"
		return nil
	}
	if a.prof == nil {
		a.msg = "without a profile there is no history"
		return nil
	}
	entries := a.prof.History()
	// The list is newest first, the profile is oldest first.
	idx := len(entries) - 1 - a.view.CursorRow
	if a.view.CursorRow < 0 || a.view.CursorRow >= len(entries) {
		a.msg = "no line to delete"
		return nil
	}
	url := entries[idx].URL
	if !a.prof.RemoveVisit(idx) {
		a.msg = "the entry was no longer there"
		return nil
	}
	if err := a.prof.Save(); err != nil {
		a.msg = "history not saved: " + err.Error()
	}
	row := a.view.CursorRow
	page, n := a.historyPage()
	if page == nil {
		return nil
	}
	a.setPage(page)
	if row >= n && n > 0 {
		row = n - 1
	}
	if row < len(a.view.Lines) && row >= 0 {
		a.view.CursorRow = row
	}
	a.msg = "gelöscht: " + url
	return nil
}

// showHistory opens the profile's history as a page of its own: newest
// first, one line per visit, each line a link. The same keys work there as
// everywhere - Enter opens, B comes back to the list.
func (a *app) showHistory() {
	page, n := a.historyPage()
	if page == nil {
		return
	}
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.fwd = nil
	a.setPage(page)
	word := "Seiten"
	if n == 1 {
		word = "Seite"
	}
	a.msg = fmt.Sprintf("history: %d %s, Enter öffnet, B kommt zurück", n, word)
}

// gotoLine is :s, the way to a line by number (1-based, as the status line
// counts). Without a number it only says where the cursor is.
func (a *app) gotoLine(rest string) {
	n := len(a.view.Lines)
	if rest == "" {
		a.msg = fmt.Sprintf("Zeile %d von %d", a.view.CursorRow+1, n)
		return
	}
	want, err := strconv.Atoi(strings.TrimSpace(rest))
	if err != nil || want < 1 {
		a.msg = "wohin? :s <zeile>"
		return
	}
	want = min(want, n)
	a.view.CursorRow = want - 1
	a.view.EnsureBounds()
	a.msg = fmt.Sprintf("Zeile %d von %d", a.view.CursorRow+1, n)
}

// showMessages puts the status messages on screen as a page (:sl), newest
// first. The viewer keeps the last 50; a page lets a screenreader walk them
// line by line instead of hearing the newest one scroll past.
func (a *app) showMessages() {
	msgs := a.view.Messages
	if len(msgs) == 0 {
		a.msg = "no messages yet"
		return
	}
	items := make([]browser.ListItem, 0, len(msgs))
	for _, m := range slices.Backward(msgs) {
		items = append(items, browser.ListItem{Text: m})
	}
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.fwd = nil
	a.setPage(browser.ListPage("Messages", items))
	a.msg = fmt.Sprintf("%d Meldung(en), B kommt zurück", len(items))
}

// historyPage builds the history page, newest first, one line per visit.
func (a *app) historyPage() (*browser.Page, int) {
	if a.prof == nil {
		a.msg = "without a profile there is no history"
		return nil, 0
	}
	entries := a.prof.History()
	if len(entries) == 0 {
		a.msg = "the history is still empty"
		return nil, 0
	}
	items := make([]browser.ListItem, 0, len(entries))
	for _, e := range slices.Backward(entries) {
		title := strings.TrimSpace(e.Title)
		if title == "" {
			title = "(no title)"
		}
		items = append(items, browser.ListItem{
			Text: e.Time.Format("02.01. 15:04") + "  " + title + "  " + e.URL,
			Href: e.URL,
		})
	}
	return browser.ListPage("history - Profil "+a.prof.Name(), items), len(items)
}

// clickField presses a control the way a user does: the engine dispatches
// mousedown, mouseup and click, a checkbox or radio is flipped here and the
// page gets its change event. A click that changes nothing says so instead of
// looking like a dead key.
func (a *app) clickField(ctx context.Context, f *browser.Field) error {
	page, changed, err := a.page.ClickField(ctx, a.sess, f)
	if err != nil {
		return err
	}
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.fwd = nil
	a.setPage(page)
	if !changed {
		a.msg = "the click changed nothing on the page"
	}
	return nil
}

// submit sends the field's form and shows the answer. A control without a
// form is driven by its page's script instead: the value goes in, the page
// gets its Enter, and the answer is the page as it stands afterwards.
func (a *app) submit(ctx context.Context, f *browser.Field) error {
	var page *browser.Page
	var err error
	if f.Form < 0 {
		page, err = a.page.PressField(ctx, a.sess, f, f.Value)
	} else {
		page, err = a.page.Submit(ctx, a.sess, f)
	}
	if err != nil {
		return err
	}
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.fwd = nil
	a.setPage(page)
	return nil
}

func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "~"
}
