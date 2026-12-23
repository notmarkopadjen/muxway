// Package agent runs next to tmux. It connects out to its hub, proves who
// it is, and answers the hub's three requests for the panes its owner
// exposed. It enforces exposure and modes itself, whatever the hub asks.
// Processes in a pane can hand it a notification, which it forwards to the
// hub as an event for the exposed panes only.
package agent

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/notmarkopadjen/muxway/internal/secure"
	"github.com/notmarkopadjen/muxway/internal/tmux"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

// Config is agent.json in the agent's directory.
type Config struct {
	HubURL string `json:"hub_url"`
	HubKey string `json:"hub_key"`
	Host   string `json:"host"`
	CAFile string `json:"ca_file,omitempty"`
	Dir    string `json:"-"`
	// AllowSessions lets clients start sessions; a flag, not a setting.
	AllowSessions bool `json:"-"`
	// AllowClose lets clients close writable panes, whatever runs in them.
	AllowClose bool `json:"-"`
	// Expose names the sessions marked whenever they exist: name -> mode.
	Expose map[string]string `json:"-"`
	// Inbox is where files clients send are written; empty, none are taken.
	Inbox         string `json:"-"`
	InboxMaxFiles int    `json:"-"`
	// Preview holds the directories under which a writer may read files;
	// PreviewHidden lets hidden files and directories under them be read too.
	Preview       []string `json:"-"`
	PreviewHidden bool     `json:"-"`
	// Watch reads the screens of panes that run a known AI harness and
	// reports their state when no hook does.
	Watch bool `json:"-"`
	// NoBrief refuses the wish for a brief answer: no hint is ever given.
	NoBrief bool `json:"-"`
	// LastAnswers keeps what each pane's AI CLI said last, as its
	// turn-ended hook hands it over, for a reader of the pane. Off, no
	// answer is kept and none leaves the host.
	LastAnswers bool `json:"-"`
	// MailWake lets a harness's plugin start a turn with a mail that
	// arrives while its session is idle. Off, a mail waits for the end
	// of a turn or the owner's next prompt.
	MailWake bool `json:"-"`
	// MailTurns is how often a pane's harness is handed mail at the end
	// of a turn, or woken with it, with no prompt of its owner between:
	// 1 to MaxMailTurns, else DefaultMailTurns.
	MailTurns int `json:"-"`
}

func configPath(dir string) string { return filepath.Join(dir, "agent.json") }
func keyPath(dir string) string    { return filepath.Join(dir, "agent.key") }

// LoadConfig reads the agent's directory.
func LoadConfig(dir string) (Config, ed25519.PrivateKey, error) {
	var c Config
	raw, err := os.ReadFile(configPath(dir))
	if err != nil {
		return c, nil, fmt.Errorf("not paired yet: %w", err)
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, nil, err
	}
	key, err := secure.LoadOrCreateKey(keyPath(dir))
	c.Dir = dir
	return c, key, err
}

// checkURL allows plain http only to loopback.
func checkURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, errors.New("bad hub url")
	}
	switch u.Scheme {
	case "https":
		return u, nil
	case "http":
		host := u.Hostname()
		if ip := net.ParseIP(host); (ip != nil && ip.IsLoopback()) || host == "localhost" {
			return u, nil
		}
		return nil, errors.New("plain http is only allowed to loopback")
	}
	return nil, errors.New("bad hub url scheme")
}

func httpClient(caFile string) (*http.Client, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	if caFile != "" {
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, err
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("no certificates in " + caFile)
		}
		tr.TLSClientConfig.RootCAs = pool
	}
	tr.Proxy = nil
	return &http.Client{Transport: tr, Timeout: 30 * time.Second}, nil
}

// Pair registers this agent with the hub named in the code and writes the
// agent's directory.
func Pair(ctx context.Context, dir, code, caFile string) (Config, error) {
	var c Config
	pc, err := secure.ParsePairCode(code)
	if err != nil {
		return c, err
	}
	if _, err := checkURL(pc.URL); err != nil {
		return c, err
	}
	hubPub, _ := secure.DecodePublic(pc.HubKey)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return c, err
	}
	key, err := secure.LoadOrCreateKey(keyPath(dir))
	if err != nil {
		return c, err
	}
	pub := key.Public().(ed25519.PublicKey)
	body, _ := json.Marshal(map[string]string{
		"code_id": pc.ID, "host": pc.Host, "agent_key": secure.EncodePublic(pub),
		"proof": secure.PairProof(pc.Secret, pc.Host, pub),
	})
	client, err := httpClient(caFile)
	if err != nil {
		return c, err
	}
	req, _ := http.NewRequestWithContext(ctx, "POST", pc.URL+"/v1/pair", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return c, err
	}
	defer resp.Body.Close()
	var out struct {
		Error string `json:"error"`
		Sig   string `json:"sig"`
	}
	json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 4096)).Decode(&out)
	if resp.StatusCode != http.StatusOK {
		return c, fmt.Errorf("hub refused the pairing: %s", out.Error)
	}
	if !secure.VerifyPaired(hubPub, pc.Host, pub, out.Sig) {
		return c, errors.New("the hub did not prove the key in the code; not paired")
	}
	c = Config{HubURL: pc.URL, HubKey: pc.HubKey, Host: pc.Host, CAFile: caFile}
	raw, _ := json.MarshalIndent(c, "", "  ")
	return c, os.WriteFile(configPath(dir), append(raw, '\n'), 0o600)
}

// Agent serves one tmux server to the hubs it is paired with.
type Agent struct {
	cfg Config
	// The hubs served, the directory's own first; fixed once Run starts.
	links []*link
	tmux  tmux.Server
	log   *slog.Logger

	mu        sync.Mutex
	seen      map[string]process // pane id -> its process when first seen exposed
	attention map[string]tmux.Attention
	ended     map[string]int64       // pane id -> when its harness last ended a turn; gone when it works again
	asks      map[string]*pendingAsk // pane id -> the question waiting for an answer
	hooked    map[string]bool        // panes that notified over the socket: the watcher leaves them alone
	watched   map[string]*watched    // pane id -> what the watcher last saw there
	// panes whose last turn ended with work still running in the background
	background map[string]bool
	resized    map[string]bucket               // window id -> the resizes it may still take
	layouts    map[string]string               // window id -> layout before its first resize, put back on release
	fits       map[string]map[string]tmux.Size // window id -> pane id -> size given at pane scope, kept by later fits
	fitters    map[string]map[string]bool      // window id -> the panes that fitted it; all gone, the window is given back
	holders    map[string]tmux.SizedBy         // window id -> the last fit that sized it, until a release
	// The lease: what each client asked a window to be, and whose ask the
	// window has now. A command from a client that is not the window's
	// takes the window to the size that client is showing it at, so the
	// view in the person's hands wins without asking.
	views        map[string][]viewport // window id -> the clients' viewports, oldest first
	owner        map[string]string     // window id -> the client key the window's size belongs to
	startersList []string              // the AI CLIs found installed, and when they were looked for
	startersAt   time.Time
	starterSeen  map[string]time.Time   // when each was last found
	made         map[string]madePane    // pane id -> when a split made it and for which hub, while that hub may still undo it
	sessions     map[string]bool        // session ids started for clients
	standing     map[string]bool        // sessions given their standing mark, by server, id and creation time
	extKeys      bool                   // tmux's extended-keys seen to, or given up on
	mail         map[string]*mailbox    // pane id -> mail held for its process
	wakeOffSaid  sync.Once              // the log said once that no mail starts a turn here
	replies      map[uint64]replyWaiter // reply id -> the hub's word, for the process waiting
	brief        briefs                 // prompts sent with the wish for a brief answer
	answers      map[string]lastAnswer  // pane id -> what its AI CLI said last, with LastAnswers
	nextReply    uint64

	// The lanes: reads hold a permit, writes to one pane queue, ops that
	// move windows run alone; a listing in flight is shared, the last
	// kept a moment for reads, and a pane's last capture is kept while
	// it stands still.
	reads    chan struct{}
	writes   map[string]chan struct{}
	shape    chan struct{} // the one place of the lane that moves windows
	listNow  *listing
	lastList *listing
	captures map[captureKey]*capture
}

// ensureExtendedKeys turns tmux's extended-keys on once the server
// answers, so Shift+Enter and the like reach the programs that ask for
// modified keys. A tmux without the option is told of once.
func (a *Agent) ensureExtendedKeys(ctx context.Context) {
	a.mu.Lock()
	done := a.extKeys
	a.mu.Unlock()
	if done {
		return
	}
	changed, err := a.tmux.EnableExtendedKeys(ctx)
	if err != nil && strings.Contains(err.Error(), "no server running") {
		return
	}
	a.mu.Lock()
	a.extKeys = true
	a.mu.Unlock()
	switch {
	case err != nil:
		a.log.Warn("tmux extended-keys not set; Shift+Enter and other modified keys will not reach the programs that ask for them", "err", err)
	case changed:
		a.log.Info("tmux extended-keys turned on: modified keys reach the programs that ask for them")
	}
}

// New prepares an agent; Run connects it.
func New(cfg Config, key ed25519.PrivateKey, t tmux.Server, log *slog.Logger) (*Agent, error) {
	first, err := newLink(DefaultHub, cfg, key)
	if err != nil {
		return nil, err
	}
	return &Agent{cfg: cfg, links: []*link{first}, tmux: t, log: log,
		seen: map[string]process{}, attention: map[string]tmux.Attention{}, ended: map[string]int64{}, views: map[string][]viewport{}, owner: map[string]string{}, background: map[string]bool{}, resized: map[string]bucket{}, layouts: map[string]string{}, fits: map[string]map[string]tmux.Size{}, fitters: map[string]map[string]bool{}, holders: map[string]tmux.SizedBy{},
		made: map[string]madePane{}, sessions: map[string]bool{}, standing: map[string]bool{}, asks: map[string]*pendingAsk{}, hooked: map[string]bool{}, watched: map[string]*watched{},
		mail: map[string]*mailbox{}, replies: map[uint64]replyWaiter{}, reads: make(chan struct{}, readPermits), shape: make(chan struct{}, 1), writes: map[string]chan struct{}{}, captures: map[captureKey]*capture{}}, nil
}

// heldFor is how long a connection must have lasted to count as one
// that worked, so that losing it is retried without a wait.
const heldFor = 5 * time.Second

// Run keeps a connection to the hub until ctx ends, and listens for
// notifications from processes in the panes meanwhile.
func (a *Agent) Run(ctx context.Context) error {
	if a.cfg.Inbox != "" {
		if err := a.openInbox(); err != nil {
			return err
		}
		go a.sweepInbox(ctx)
	}
	// Said once, so the owner sees what writers may read, with this process's rights.
	if len(a.cfg.Preview) > 0 {
		a.log.Info("preview roots, read as this user; git status and diff run for repositories under them", "roots", a.cfg.Preview, "hidden", a.cfg.PreviewHidden)
	}
	a.ensureExtendedKeys(ctx)
	a.loadMail(ctx)
	if a.cfg.Dir != "" {
		ln, err := a.listenNotify()
		if err != nil {
			return err
		}
		go a.serveNotify(ctx, ln)
		go func() { <-ctx.Done(); ln.Close() }()
	}
	if a.cfg.Watch {
		go a.watch(ctx)
	}
	if a.several() {
		for _, l := range a.links {
			a.log.Info("serving hub", "hub", l.name, "url", l.url, "host", l.host)
		}
	}
	// Each hub has its own loop, so one that is away delays no other.
	var wg sync.WaitGroup
	for _, l := range a.links {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a.keep(ctx, l)
		}()
	}
	wg.Wait()
	return nil
}

// keep holds a connection to one hub until ctx ends.
func (a *Agent) keep(ctx context.Context, l *link) {
	// A connection that held is retried at once: the hub restarted or the
	// line broke, and clients are waiting. One that failed quickly backs
	// off, doubling to a minute, with jitter.
	delay := time.Second
	for {
		start := time.Now()
		err := a.connect(ctx, l)
		if ctx.Err() != nil {
			return
		}
		held := time.Since(start) >= heldFor
		wait := delay + time.Duration(rand.Int64N(int64(delay)/2+1))
		if held {
			wait = 0
		}
		a.log.Warn("disconnected from hub", a.hubAttrs(l, "err", err, "retry_in", wait.Round(time.Millisecond))...)
		if wait > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}
		if held {
			delay = time.Second
		} else {
			delay = min(delay*2, time.Minute)
		}
	}
}

// hubAttrs adds the hub's name to a log line where more than one is
// served; with one, the line reads as it always did.
func (a *Agent) hubAttrs(l *link, attrs ...any) []any {
	if a.several() {
		return append(attrs, "hub", l.name)
	}
	return attrs
}

func (a *Agent) connect(ctx context.Context, l *link) error {
	u, _ := checkURL(l.url)
	if u.Scheme == "https" {
		u.Scheme = "wss"
	} else {
		u.Scheme = "ws"
	}
	u.Path = "/v1/agent"
	client, err := httpClient(l.caFile)
	if err != nil {
		return err
	}
	client.Timeout = 0
	dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(dctx, u.String(), &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		return err
	}
	defer c.CloseNow()
	c.SetReadLimit(wire.MaxFileMessage)
	sess, err := secure.AgentHandshake(dctx, wire.WS{C: c}, l.key, l.host, l.hubPub)
	if err != nil {
		return err
	}
	a.log.Info("connected to hub", a.hubAttrs(l, "host", l.host)...)
	a.mu.Lock()
	l.sess = sess
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		l.sess = nil
		a.mu.Unlock()
	}()
	// Each request runs in its own goroutine, in its lane, under the
	// hub's own deadline; answers go back as they come, the hub matches
	// them by id. The connection's end ends them all.
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	inFlight := make(chan struct{}, maxInFlight)
	for {
		raw, err := sess.Read(ctx)
		if err != nil {
			return err
		}
		var req wire.Request
		if err := json.Unmarshal(raw, &req); err != nil {
			return errors.New("malformed request from hub")
		}
		// Which hub a request came through is the agent's own knowledge,
		// never the hub's word.
		req.Hub = l.name
		// The hub's word on a reply is not a request: nothing is answered.
		if req.Op == wire.OpReplied {
			a.replied(l, req)
			continue
		}
		// Only a file may be larger than any other message.
		if len(raw) > wire.MaxMessage && req.Op != wire.OpFile {
			out, _ := json.Marshal(wire.Notice{Response: wire.Response{ID: req.ID, Error: wire.ErrBadInput}})
			if err := sess.Write(ctx, out); err != nil {
				return err
			}
			continue
		}
		select {
		case inFlight <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		t := a.claim(req)
		go func() {
			defer func() { <-inFlight }()
			rctx, done := context.WithTimeout(cctx, requestLimit)
			defer done()
			resp := a.serve(rctx, req, t)
			out, _ := json.Marshal(wire.Notice{Response: resp})
			if err := sess.Write(cctx, out); err != nil {
				cancel()
			}
		}()
	}
}

// Handle answers one request. It is the agent's whole surface.
func (a *Agent) Handle(ctx context.Context, req wire.Request) wire.Response {
	resp := wire.Response{ID: req.ID}
	switch req.Op {
	case wire.OpList:
		panes, _, err := a.listShared(ctx, 0)
		if err != nil {
			resp.Error = wire.ErrTmux
			return resp
		}
		for _, p := range panes {
			if p.Exposed() && a.sameProcess(p) {
				p.Cwd = a.cwdFor(p)
				resp.Panes = append(resp.Panes, a.seenBy(req.Hub, p))
			}
		}
		resp.Sessions = a.cfg.AllowSessions
		resp.Close = a.cfg.AllowClose
		resp.Keys = wire.KeyGrammar
		resp.Repeat = true
		resp.Inbox = a.cfg.Inbox != ""
		resp.Preview = len(a.cfg.Preview) > 0
		resp.Dir = resp.Preview
		resp.Cwd = resp.Preview
		// Home is offered where there is one to find.
		resp.Home = homeDir() != ""
		resp.Move = true
		resp.Start = true
		resp.Starters = a.starters()
		resp.Ask = true
		resp.Mailbox = true
		resp.Later = true
		resp.Rename = true
		resp.Brief = !a.cfg.NoBrief
		resp.LastAnswers = a.cfg.LastAnswers
	case wire.OpRead:
		lines := req.Lines
		if lines <= 0 {
			lines = 100
		}
		lines = min(lines, wire.MaxLines)
		content, trimmed, code := a.read(ctx, req.Pane, lines, req.ANSI, !req.Wrapped)
		if code != "" {
			resp.Error = code
			if code == wire.ErrNotExposed {
				a.audit(req, code)
			}
			return resp
		}
		resp.Content = content
		resp.Trimmed = trimmed
	case wire.OpInput:
		p, code := a.find(ctx, req.Pane)
		if code == "" && p.Mode != tmux.ModeWrite {
			code = wire.ErrReadOnly
		}
		if code == "" {
			switch {
			case req.Text != nil && req.Key == "" && req.Count == 0 && wire.ValidText(*req.Text):
				if err := a.tmux.SendText(ctx, p.PaneID, *req.Text); err != nil {
					code = wire.ErrTmux
				}
			case req.Text == nil && req.Key != "" && req.Mouse == nil && req.Count >= 0 && req.Count <= wire.MaxKeyCount:
				if _, ok := tmux.KeyName(req.Key); !ok {
					code = wire.ErrBadInput
				} else if err := a.tmux.SendKey(ctx, p.PaneID, req.Key, req.Count); err != nil {
					code = wire.ErrTmux
				}
			case req.Text == nil && req.Key == "" && req.Mouse != nil && req.Count == 0:
				if !wire.ValidMouse(req.Mouse, p.Width, p.Height) {
					code = wire.ErrBadInput
				} else if err := a.tmux.SendMouse(ctx, p.PaneID, wire.Buttons[req.Mouse.Button], req.Mouse.X, req.Mouse.Y, req.Mouse.Count); errors.Is(err, tmux.ErrNoMouse) {
					code = wire.ErrBadInput
				} else if err != nil {
					code = wire.ErrTmux
				}
			default:
				code = wire.ErrBadInput
			}
		}
		// The client touched last wins: input into a pane whose window
		// another client sized puts the window back to the size this
		// client is showing it at. Its own viewport, never a guess, so a
		// client that has declared none moves nothing however much it
		// types. The focus is a command too: the client sends its
		// viewport again, which is a resize and lands above.
		if code == "" {
			a.retake(ctx, p, req)
		}
		// Text and keys are the owner's turn at the prompt; a click only
		// focuses, scrolls or follows a link, so it leaves the attention,
		// the question and the parking as they were.
		if code == "" && req.Mouse == nil {
			a.clearAttention(ctx, p.PaneID, p.Later)
			a.endAsk(ctx, p.PaneID, AskTyped, false)
		}
		// A text with the wish for a brief answer is the prompt being
		// written; Enter submits it, and anything else typed, pressed or
		// clicked means the box no longer holds what was sent.
		brief := false
		if code == "" {
			switch {
			case req.Text != nil && req.Brief && a.takesBrief(p):
				brief = true
				a.brief.typed(p.PaneID, *req.Text, time.Now())
			case req.Key == "Enter":
				a.brief.entered(p.PaneID, time.Now())
			default:
				a.brief.other(p.PaneID, time.Now())
			}
		}
		// The screen once the program has echoed, so a client draws the
		// key's echo from this answer rather than from a read of its own.
		// A failed capture leaves the input's answer as it is.
		if code == "" && req.Read {
			if content, trimmed, ok := a.echo(ctx, req); ok {
				resp.Content, resp.Trimmed, resp.Read = content, trimmed, true
			}
		}
		resp.Error = code
		if brief {
			a.audit(req, code, "brief", true)
		} else {
			a.audit(req, code)
		}
	case wire.OpAnswer:
		resp.Error = a.answer(ctx, req)
		a.audit(req, resp.Error)
	case wire.OpMail:
		resp.Unread, resp.Error = a.storeMail(ctx, req)
		a.audit(req, resp.Error, "mail", req.MailID, "unread", resp.Unread)
	case wire.OpLater:
		resp.Error = a.setLater(ctx, req)
		a.audit(req, resp.Error, "later", req.Later != nil && *req.Later)
	case wire.OpMailList:
		resp.Mail, resp.Error = a.mailList(ctx, req)
	case wire.OpLast:
		resp.Last, resp.Error = a.last(ctx, req.Pane)
		if resp.Error == wire.ErrNotExposed {
			a.audit(req, resp.Error)
		}
	case wire.OpAlias:
		var old string
		old, resp.Error = a.setAlias(ctx, req)
		a.audit(req, resp.Error, "alias", req.Alias, "was", old)
	case wire.OpResize:
		resp.Error, resp.Held, resp.LayoutDropped = a.resize(ctx, req)
		var attrs []any
		if resp.Held {
			attrs = append(attrs, "held", true)
		}
		if resp.LayoutDropped {
			attrs = append(attrs, "layout_dropped", true)
		}
		a.audit(req, resp.Error, attrs...)
	case wire.OpSplit:
		resp.Pane, resp.Error = a.split(ctx, req)
		a.auditMade(req, resp)
		resp.Pane = a.seenByPtr(req.Hub, resp.Pane)
	case wire.OpNewSession:
		resp.Pane, resp.Error = a.newSession(ctx, req)
		a.auditMade(req, resp)
		resp.Pane = a.seenByPtr(req.Hub, resp.Pane)
	case wire.OpKillPane:
		resp.Error = a.killMade(ctx, req.Hub, req.Pane)
		a.audit(req, resp.Error)
	case wire.OpClosePane:
		resp.Error = a.closePane(ctx, req.Pane)
		a.audit(req, resp.Error)
	case wire.OpFile:
		resp.Path, resp.Error = a.file(ctx, req)
		a.audit(req, resp.Error, "type", req.Type, "ext", req.Ext, "bytes", len(req.Data), "path", resp.Path)
	case wire.OpReadFile:
		resp.Type, resp.Data, resp.Error = a.fileBack(ctx, req)
		a.audit(req, resp.Error, "name", req.Name, "bytes", len(resp.Data))
	case wire.OpReadPath:
		var file, found string
		file, found, resp.Type, resp.Data, resp.Error = a.preview(ctx, req)
		extra := []any{"path", req.Path, "file", file}
		if found != "" {
			resp.Path = file
			extra = append(extra, "found", found)
		}
		a.audit(req, resp.Error, append(extra, "bytes", len(resp.Data))...)
	case wire.OpListDir:
		var dir string
		dir, resp.Listing, resp.Error = a.listDir(ctx, req)
		n := 0
		if resp.Listing != nil {
			n = len(resp.Listing.Entries)
		}
		a.audit(req, resp.Error, "path", req.Path, "dir", dir, "entries", n)
	case wire.OpGitStatus:
		resp.Changes, resp.Error = a.changes(ctx, req)
		n, root := 0, ""
		if resp.Changes != nil {
			n, root = len(resp.Changes.Entries), resp.Changes.Root
		}
		a.audit(req, resp.Error, "root", root, "entries", n)
	case wire.OpGitDiff:
		var root string
		resp.Diff, resp.Binary, resp.Cut, resp.Error, root = a.diff(ctx, req)
		a.audit(req, resp.Error, "root", root, "path", req.Path, "bytes", len(resp.Diff))
	default:
		resp.Error = wire.ErrUnknownOp
		a.audit(req, wire.ErrUnknownOp)
	}
	return resp
}

// A window takes a few resizes at once, the fits a grid of up to eight
// tiles sends together, then one more a second.
const (
	resizeBurst  = 8
	resizeRefill = time.Second
)

// bucket is what a window may still take: tokens left at a time.
type bucket struct {
	left float64
	at   time.Time
}

// take spends one token if the bucket has it, refilled since at.
func (b *bucket) take(now time.Time) bool {
	if b.at.IsZero() {
		b.left = resizeBurst
	} else {
		b.left = min(resizeBurst, b.left+now.Sub(b.at).Seconds()/resizeRefill.Seconds())
	}
	b.at = now
	if b.left < 1 {
		return false
	}
	b.left--
	return true
}

// A viewport is what one client's view asks a window to be: the size it
// draws the window at, the layout of the panes it shows and whether the
// shown pane is alone. It is kept per client, so a command from that
// client can put the window back to the size it is being shown at there.
type viewport struct {
	key        string
	hub        string
	actor      string
	token      string
	client     string
	cols, rows int
	scope      string
	layout     string
	zoom       bool
	at         time.Time
}

// At most this many clients' viewports per window; the least recently
// used goes. A window of one shell does not grow a list of phones.
const maxViewports = 8

// viewportKey names a client: the hub it came through, the token it
// holds and the label it gave itself. All three are the host's own,
// never anything the client chose for this; two phones on one token
// are two clients, and so are two with one token id on two hubs.
func viewportKey(hub, actor, client string) string {
	if actor == "" {
		return ""
	}
	return hub + "\x00" + actor + "\x00" + client
}

// remember keeps a client's viewport for a window and makes it the
// window's owner. Called with the lock held.
func (a *Agent) remember(windowID string, v viewport) {
	if v.key == "" {
		return
	}
	rest := a.views[windowID][:0:0]
	for _, old := range a.views[windowID] {
		if old.key != v.key {
			rest = append(rest, old)
		}
	}
	rest = append(rest, v)
	if len(rest) > maxViewports {
		rest = rest[len(rest)-maxViewports:]
	}
	a.views[windowID] = rest
	a.owner[windowID] = v.key
}

// takeWindow is what a command from a client does to the window it lands in:
// nothing when the window is already that client's, and otherwise the
// client's own viewport, when it has one here, to put back. The client
// becomes the owner either way, so the next command of its own sends
// nothing. Called with the lock held.
func (a *Agent) takeWindow(windowID, key string) (viewport, bool) {
	if key == "" || a.owner[windowID] == key {
		return viewport{}, false
	}
	a.owner[windowID] = key
	for _, v := range a.views[windowID] {
		if v.key == key {
			return v, true
		}
	}
	return viewport{}, false
}

// retake gives a window back to the client whose command just landed in
// it, at the size that client last asked for. Nothing happens when the
// window is already that client's, when the client never declared a
// viewport, or when its grant no longer covers the pane: a viewport is
// applied only for a principal that may still write there, and one that
// may not is forgotten.
func (a *Agent) retake(ctx context.Context, p tmux.Pane, req wire.Request) {
	if p.Mode != tmux.ModeWrite {
		return
	}
	a.mu.Lock()
	v, ok := a.takeWindow(p.WindowID, viewportKey(req.Hub, req.Actor, req.Client))
	a.mu.Unlock()
	if !ok {
		return
	}
	// A resize moves a window, so it runs alone, as one of its own does;
	// one the lane does not let in before the command's deadline is not
	// made late.
	if !a.takeShape(ctx) {
		return
	}
	defer a.dropShape()
	put := func(layout string) string {
		code, _, _ := a.resize(ctx, wire.Request{
			Op: wire.OpResize, Hub: v.hub, Actor: v.actor, ActorName: v.token, Client: v.client, Pane: p.PaneID,
			Cols: v.cols, Rows: v.rows, Scope: v.scope, Layout: layout, Zoom: v.zoom,
		})
		return code
	}
	// A stored ask is a fit, and a fit never moves panes: the layout
	// goes with the size where the window still has its shape, and is
	// dropped where it does not (resize). The size alone is put again
	// only where the layout was refused outright: it names panes the
	// window no longer has.
	if v.layout == "" || put(v.layout) != "" {
		put("")
	}
}

// resize changes the size of the pane's window, or releases it. It is a
// write: the person at the host sees it. A burst per window, then one a
// second. It answers the error code, whether the size asked was held
// back, and whether a layout was dropped: a fit never moves panes, so a
// sized layout of another shape than the live window, without the hub's
// word that the request means to move them, gives its size alone.
func (a *Agent) resize(ctx context.Context, req wire.Request) (string, bool, bool) {
	p, code := a.find(ctx, req.Pane)
	if code != "" {
		return code, false, false
	}
	if p.Mode != tmux.ModeWrite {
		return wire.ErrReadOnly, false, false
	}
	release := req.Fit == "auto" && req.Cols == 0 && req.Rows == 0
	// Whether the layout moves panes, and whether it was dropped for it.
	moves, dropped := false, false
	// A layout without a size arranges the window at the size it has.
	arrangeOnly := req.Layout != "" && req.Fit == "" && req.Cols == 0 && req.Rows == 0
	if !release && !arrangeOnly && (req.Fit != "" || !wire.ValidSize(req.Cols, req.Rows)) {
		return wire.ErrBadInput, false, false
	}
	if req.Scope != "" && req.Scope != "pane" && req.Scope != "window" {
		return wire.ErrBadInput, false, false
	}
	if req.Zoom && req.Scope != "window" {
		return wire.ErrBadInput, false, false
	}
	// A layout names exactly the window's panes, or it is refused.
	if req.Layout != "" {
		if req.Scope != "window" || len(req.Layout) > wire.MaxLayoutBytes {
			return wire.ErrBadInput, false, false
		}
		ids, err := tmux.LayoutPanes(req.Layout)
		if err != nil {
			return wire.ErrBadInput, false, false
		}
		panes, err := a.list(ctx)
		if err != nil {
			return wire.ErrTmux, false, false
		}
		var mine []string
		for _, q := range panes {
			if q.WindowID == p.WindowID {
				mine = append(mine, q.PaneID)
			}
		}
		sort.Strings(mine)
		if !slices.Equal(ids, mine) {
			return wire.ErrBadInput, false, false
		}
		// Moving panes, not only sizing them, is for a request the hub
		// says may: an arrangement alone without that word is refused, and
		// a fit sizes the window and leaves the panes where they are. The
		// fit was measured against a window that has moved on since.
		live, err := a.tmux.WindowLayout(ctx, p.PaneID)
		if err != nil {
			return wire.ErrTmux, false, false
		}
		moves = !tmux.SameShape(req.Layout, live)
		if moves && !req.Arrange {
			if arrangeOnly {
				return wire.ErrReadOnly, false, false
			}
			req.Layout, dropped, moves = "", true, false
		}
	}
	// A burst per window, then one a second; a release is always taken,
	// so a client leaving right after a resize can still hand the window
	// back.
	a.mu.Lock()
	b := a.resized[p.WindowID]
	if !release && !b.take(time.Now()) {
		a.resized[p.WindowID] = b
		a.mu.Unlock()
		return wire.ErrRateLimit, false, false
	}
	a.resized[p.WindowID] = b
	saved, kept := a.layouts[p.WindowID]
	if release {
		delete(a.layouts, p.WindowID)
	}
	// A pane's fit is kept so the next fit of a sibling gives it its size
	// again; a window fit or a release starts over.
	others := map[string]tmux.Size{}
	if release {
		delete(a.fitters, p.WindowID)
		delete(a.holders, p.WindowID)
		delete(a.views, p.WindowID)
		delete(a.owner, p.WindowID)
	} else if !arrangeOnly {
		if a.fitters[p.WindowID] == nil {
			a.fitters[p.WindowID] = map[string]bool{}
		}
		a.fitters[p.WindowID][p.PaneID] = true
	}
	if release || req.Scope == "window" {
		delete(a.fits, p.WindowID)
	} else if !arrangeOnly {
		if a.fits[p.WindowID] == nil {
			a.fits[p.WindowID] = map[string]tmux.Size{}
		}
		for id, sz := range a.fits[p.WindowID] {
			if id != p.PaneID {
				others[id] = sz
			}
		}
		a.fits[p.WindowID][p.PaneID] = tmux.Size{Cols: req.Cols, Rows: req.Rows}
	}
	// An arrangement stays: a release later gives the size back, not the
	// old places.
	if moves && (kept || !arrangeOnly) {
		a.layouts[p.WindowID] = req.Layout
	}
	a.mu.Unlock()
	if arrangeOnly {
		if a.tmux.ArrangeWindow(ctx, p.PaneID, req.Layout) != nil {
			return wire.ErrTmux, false, false
		}
		return "", false, false
	}
	if release {
		if a.tmux.ReleaseWindow(ctx, p.PaneID, saved) != nil {
			return wire.ErrTmux, false, false
		}
		return "", false, false
	}
	// The layout before the first resize is what a release puts back.
	if !kept {
		if layout, err := a.tmux.WindowLayout(ctx, p.PaneID); err == nil {
			a.mu.Lock()
			if _, again := a.layouts[p.WindowID]; !again {
				a.layouts[p.WindowID] = layout
			}
			a.mu.Unlock()
		}
	}
	// Held: the host could not give the size asked — another pane's fit
	// shares the axis, or the floor under the window's panes leaves no
	// room. The client is told rather than left to read it from the size
	// that comes back.
	var held bool
	var err error
	if req.Scope == "window" {
		held, err = a.tmux.ResizeWindow(ctx, p.PaneID, req.Cols, req.Rows, req.Layout, req.Zoom)
	} else {
		held, err = a.tmux.ResizePane(ctx, p.PaneID, req.Cols, req.Rows, others)
	}
	if err != nil {
		return wire.ErrTmux, false, false
	}
	// The fit that sized the window holds it, for the other clients'
	// headers, until a release or the next fit, and the window is this
	// client's until another one's command takes it.
	now := time.Now()
	a.mu.Lock()
	a.holders[p.WindowID] = tmux.SizedBy{Actor: req.Actor, Token: req.ActorName, Client: req.Client, At: now.Unix(), Hub: req.Hub}
	a.remember(p.WindowID, viewport{
		key: viewportKey(req.Hub, req.Actor, req.Client), hub: req.Hub, actor: req.Actor, token: req.ActorName, client: req.Client,
		cols: req.Cols, rows: req.Rows, scope: req.Scope, layout: req.Layout, zoom: req.Zoom, at: now,
	})
	a.mu.Unlock()
	return "", held, dropped
}

// split puts one more pane beside or below a writable one, up to eight in
// the window. The new pane is answered as listed, exposed or not, so the
// hub can judge it. A request may name the directory it starts in: an
// absolute path, which has to resolve under one of the owner's preview
// roots, the same boundary that decides which directories a listing
// names at all. Or it may ask for home, a word and never a path: the
// home directory of the user this agent runs as, which needs no root
// because nothing of it is shown. Without either the new pane starts
// where the source stands.
func (a *Agent) split(ctx context.Context, req wire.Request) (*tmux.Pane, string) {
	if !wire.ValidDirection(req.Direction) {
		return nil, wire.ErrBadInput
	}
	p, code := a.find(ctx, req.Pane)
	if code != "" {
		return nil, code
	}
	if p.Mode != tmux.ModeWrite {
		return nil, wire.ErrReadOnly
	}
	dir, code := a.splitDir(p, req.Path, req.Home)
	if code != "" {
		return nil, code
	}
	if req.Start != "" && !a.canStart(req.Start) {
		return nil, wire.ErrBadInput
	}
	panes, err := a.list(ctx)
	if err != nil {
		return nil, wire.ErrTmux
	}
	n := 0
	for _, q := range panes {
		if q.WindowID == p.WindowID {
			n++
		}
	}
	if n >= wire.MaxPanesPerWindow {
		return nil, wire.ErrTooMany
	}
	id, err := a.tmux.Split(ctx, p.PaneID, req.Direction == "h", dir)
	if err != nil {
		return nil, wire.ErrTmux
	}
	a.mu.Lock()
	a.made[id] = madePane{at: time.Now(), hub: req.Hub}
	for k, m := range a.made {
		if time.Since(m.at) > undoWindow {
			delete(a.made, k)
		}
	}
	a.mu.Unlock()
	// The CLI is typed into the new pane's shell, as its owner would
	// type it: the word of the fixed list, then Enter. The shell reads it
	// when it is up. A pane that could not be typed into is still the
	// pane that was asked for.
	if req.Start != "" {
		if err := a.tmux.SendText(ctx, id, req.Start); err == nil {
			_ = a.tmux.SendKey(ctx, id, "Enter", 1)
		}
	}
	return a.listed(ctx, id)
}

// undoWindow is how long the hub has to kill a pane a split made.
const undoWindow = 30 * time.Second

// newSession starts a session for a client, when the owner allowed it.
func (a *Agent) newSession(ctx context.Context, req wire.Request) (*tmux.Pane, string) {
	if !a.cfg.AllowSessions {
		return nil, wire.ErrNotAllowed
	}
	if !wire.ValidSessionName(req.Name) {
		return nil, wire.ErrBadInput
	}
	if a.tmux.HasSession(ctx, req.Name) {
		return nil, wire.ErrExists
	}
	panes, err := a.list(ctx)
	if err != nil {
		return nil, wire.ErrTmux
	}
	// Sessions this agent started and that still live count against the cap.
	alive := map[string]bool{}
	for _, q := range panes {
		alive[q.SessionID] = true
	}
	a.mu.Lock()
	n := 0
	for id := range a.sessions {
		if !alive[id] {
			delete(a.sessions, id)
			continue
		}
		n++
	}
	a.mu.Unlock()
	if n >= wire.MaxClientSessions {
		return nil, wire.ErrTooMany
	}
	id, err := a.tmux.NewSession(ctx, req.Name)
	if err != nil {
		return nil, wire.ErrTmux
	}
	p, code := a.listed(ctx, id)
	if p != nil {
		a.mu.Lock()
		a.sessions[p.SessionID] = true
		a.made[id] = madePane{at: time.Now(), hub: req.Hub}
		a.mu.Unlock()
	}
	return p, code
}

// listed is a pane as tmux lists it right after it was made.
func (a *Agent) listed(ctx context.Context, id string) (*tmux.Pane, string) {
	panes, err := a.list(ctx)
	if err != nil {
		return nil, wire.ErrTmux
	}
	for _, q := range panes {
		if q.PaneID == id {
			a.sameProcess(q)
			return &q, ""
		}
	}
	return nil, wire.ErrTmux
}

// file writes a file for the program in a writable exposed pane, when
// the owner runs the agent with an inbox.
func (a *Agent) file(ctx context.Context, req wire.Request) (string, string) {
	if a.cfg.Inbox == "" {
		return "", wire.ErrNotAllowed
	}
	p, code := a.find(ctx, req.Pane)
	if code != "" {
		return "", code
	}
	if p.Mode != tmux.ModeWrite {
		return "", wire.ErrReadOnly
	}
	path, err := a.saveFile(req.Type, req.Ext, req.Data)
	switch {
	case errors.Is(err, errInboxFull):
		return "", wire.ErrInboxFull
	case errors.Is(err, errBadFile):
		return "", wire.ErrBadInput
	case err != nil:
		return "", wire.ErrTmux
	}
	return path, ""
}

// fileBack hands one inbox file back to a reader of the pane.
func (a *Agent) fileBack(ctx context.Context, req wire.Request) (string, []byte, string) {
	if a.cfg.Inbox == "" {
		return "", nil, wire.ErrNotAllowed
	}
	if _, code := a.find(ctx, req.Pane); code != "" {
		return "", nil, code
	}
	typ, data, err := a.readFile(req.Name)
	switch {
	case errors.Is(err, errBadFile):
		return "", nil, wire.ErrBadInput
	case err != nil:
		return "", nil, wire.ErrNoFile
	}
	return typ, data, ""
}

// closePane closes a writable exposed pane for a client, when the owner
// runs the agent with --allow-close.
func (a *Agent) closePane(ctx context.Context, id string) string {
	if !a.cfg.AllowClose {
		return wire.ErrNotAllowed
	}
	p, code := a.find(ctx, id)
	if code != "" {
		return code
	}
	if p.Mode != tmux.ModeWrite {
		return wire.ErrReadOnly
	}
	if a.tmux.KillPane(ctx, p.PaneID) != nil {
		return wire.ErrTmux
	}
	return ""
}

// madePane is a pane a client's split or new session made, and the hub
// that client came through.
type madePane struct {
	at  time.Time
	hub string
}

// killMade closes a pane a split or a new session made moments ago for
// a client of the same hub; any other pane is refused, so a kill
// reaches nothing a person was using.
func (a *Agent) killMade(ctx context.Context, hub, id string) string {
	a.mu.Lock()
	m, ok := a.made[id]
	// Another hub's wish neither closes the pane nor spends the undo.
	if ok && m.hub == hub {
		delete(a.made, id)
	}
	a.mu.Unlock()
	if !ok || m.hub != hub || time.Since(m.at) > undoWindow {
		return wire.ErrNotExposed
	}
	if a.tmux.KillPane(ctx, id) != nil {
		return wire.ErrTmux
	}
	return ""
}

// find returns an exposed pane by id, re-read from tmux for every request.
func (a *Agent) find(ctx context.Context, paneID string) (tmux.Pane, string) {
	panes, err := a.list(ctx)
	if err != nil {
		return tmux.Pane{}, wire.ErrTmux
	}
	for _, p := range panes {
		if p.PaneID == paneID && p.Exposed() && a.sameProcess(p) {
			return p, ""
		}
	}
	return tmux.Pane{}, wire.ErrNotExposed
}

// list reads tmux, attaches pending attention to the panes that still
// exist and forgets it for the panes that are gone.
func (a *Agent) list(ctx context.Context) ([]tmux.Pane, error) {
	panes, skipped, err := a.tmux.List(ctx)
	if err != nil {
		a.log.Warn("tmux list failed", "err", err)
		return nil, err
	}
	if skipped > 0 {
		a.log.Warn("tmux panes skipped", "count", skipped, "err", tmux.ErrUnparsed)
	}
	// The server may have come up after the agent did.
	a.ensureExtendedKeys(ctx)
	a.applyStanding(ctx, panes)
	a.mu.Lock()
	alive := map[string]bool{}
	server := map[string]int{}
	for i := range panes {
		alive[panes[i].PaneID] = true
		server[panes[i].PaneID] = panes[i].ServerPID
		if att, ok := a.attention[panes[i].PaneID]; ok {
			panes[i].Attention = &att
		}
		panes[i].DoneAt = a.ended[panes[i].PaneID]
		// An answer is kept for an exposed pane only.
		if !panes[i].Exposed() {
			delete(a.answers, panes[i].PaneID)
		}
	}
	for id := range a.answers {
		if !alive[id] {
			delete(a.answers, id)
		}
	}
	var gone []*pendingAsk
	for id := range a.attention {
		if !alive[id] {
			delete(a.attention, id)
		}
	}
	for id := range a.ended {
		if !alive[id] {
			delete(a.ended, id)
		}
	}
	// A pane id comes back after the server restarts, with a new process.
	for id := range a.seen {
		if !alive[id] {
			delete(a.seen, id)
		}
	}
	for id, q := range a.asks {
		if !alive[id] {
			delete(a.asks, id)
			gone = append(gone, q)
		}
	}
	for id := range a.hooked {
		if !alive[id] {
			delete(a.hooked, id)
			delete(a.watched, id)
		}
	}
	a.sweepCaptures(alive)
	// Mail goes with its pane, or after a day; what is left shows as a count.
	now := time.Now()
	for id, b := range a.mail {
		had := len(b.items)
		if left := b.sweep(now); !alive[id] || (!left && b.unattended == 0) {
			// Whoever waits on this box is woken, to wait on the pane's
			// next one: a mail to come would be put into that.
			delete(a.mail, id)
			close(b.wake)
			a.saveMail(id, 0)
		} else if len(b.items) != had {
			a.saveMail(id, server[id])
		}
	}
	for i := range panes {
		if b := a.mail[panes[i].PaneID]; b != nil {
			if n, at := b.unread(); n > 0 {
				panes[i].Mail = &tmux.MailState{Unread: n, At: at}
			}
		}
	}
	// The holder of a window's size is told on every pane of the window;
	// a window gone takes its holder with it.
	windows := map[string]bool{}
	for i := range panes {
		windows[panes[i].WindowID] = true
		if h, ok := a.holders[panes[i].WindowID]; ok {
			hh := h
			panes[i].SizedBy = &hh
		}
	}
	for w := range a.holders {
		if !windows[w] {
			delete(a.holders, w)
		}
	}
	// A window whose fitting panes are all gone (the shell exited) has no
	// pane left to release it through: it is given back here.
	type orphan struct{ pane, layout string }
	var orphans []orphan
	for w, set := range a.fitters {
		left := false
		for id := range set {
			if alive[id] {
				left = true
				break
			}
		}
		if left {
			continue
		}
		delete(a.fitters, w)
		delete(a.fits, w)
		delete(a.holders, w)
		saved := a.layouts[w]
		delete(a.layouts, w)
		for i := range panes {
			if panes[i].WindowID == w {
				orphans = append(orphans, orphan{panes[i].PaneID, saved})
				break
			}
		}
	}
	a.mu.Unlock()
	for _, q := range gone {
		q.finish(askResult{err: AskGone})
	}
	for _, o := range orphans {
		if err := a.tmux.ReleaseWindow(ctx, o.pane, o.layout); err != nil {
			a.log.Warn("window release after its pane left", "err", err)
		}
	}
	return panes, nil
}

// echoWait is how long the agent gives the program to echo a key before
// the capture that rides on the input's answer; what comes later is for
// the client's next read.
const echoWait = 30 * time.Millisecond

// echo captures the pane for an input that asked for its screen: after
// the pause, a fresh listing, since the one the input found the pane in
// was taken before the keys and would show a kept capture as still, then
// the read's own path, which keeps the capture for the reads to come.
func (a *Agent) echo(ctx context.Context, req wire.Request) (string, int, bool) {
	select {
	case <-time.After(echoWait):
	case <-ctx.Done():
		return "", 0, false
	}
	if _, _, err := a.listShared(ctx, 0); err != nil {
		return "", 0, false
	}
	// A permit, as any read takes: the bound on captures at once holds.
	select {
	case a.reads <- struct{}{}:
		defer func() { <-a.reads }()
	case <-ctx.Done():
		return "", 0, false
	}
	lines := req.Lines
	if lines <= 0 {
		lines = 100
	}
	lines = min(lines, wire.MaxLines)
	content, trimmed, code := a.read(ctx, req.Pane, lines, req.ANSI, !req.Wrapped)
	return content, trimmed, code == ""
}

// process is what ran in a pane when it was first seen: its pid, and the
// tmux server's, since a restarted server hands out the same pane ids.
type process struct{ pid, server int }

// sameProcess refuses a pane whose process changed under the same id.
func (a *Agent) sameProcess(p tmux.Pane) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := process{p.PID, p.ServerPID}
	was, ok := a.seen[p.PaneID]
	if !ok || was.server != now.server {
		a.seen[p.PaneID] = now
		return true
	}
	return was == now
}

// clearAttention is the owner coming back to the pane: what it waited
// for, and its parking, both go. The parking is the pane's own option.
func (a *Agent) clearAttention(ctx context.Context, paneID string, parked bool) {
	a.mu.Lock()
	delete(a.attention, paneID)
	a.mu.Unlock()
	if parked {
		a.wake(ctx, paneID)
	}
}

// wake takes the later mark off a pane; a pane gone meanwhile is no error.
func (a *Agent) wake(ctx context.Context, paneID string) {
	if err := a.tmux.SetPaneLater(ctx, paneID, 0); err != nil {
		a.log.Warn("wake failed", "pane", paneID, "err", err)
	}
}

// setLater parks an exposed, writable pane for the hub, or wakes it.
func (a *Agent) setLater(ctx context.Context, req wire.Request) string {
	if req.Later == nil {
		return wire.ErrBadInput
	}
	p, code := a.find(ctx, req.Pane)
	if code != "" {
		return code
	}
	if p.Mode != tmux.ModeWrite {
		return wire.ErrReadOnly
	}
	// The mark is the pane's own, so it outlives the agent and dies with
	// the pane; a pane parked twice keeps its first time.
	var err error
	switch {
	case *req.Later && !p.Later:
		err = a.tmux.SetPaneLater(ctx, p.PaneID, time.Now().Unix())
	case !*req.Later && p.Later:
		err = a.tmux.SetPaneLater(ctx, p.PaneID, 0)
	}
	if err != nil {
		return wire.ErrTmux
	}
	return ""
}

// audit records requests that touch a pane's input or are refused. The
// text itself is never recorded, only its length.
func (a *Agent) audit(req wire.Request, code string, extra ...any) {
	attrs := []any{"op", req.Op, "actor", req.Actor, "pane", req.Pane}
	attrs = append(attrs, extra...)
	if req.Key != "" {
		attrs = append(attrs, "key", req.Key)
		if req.Count > 1 {
			attrs = append(attrs, "count", req.Count)
		}
	}
	if req.Text != nil {
		attrs = append(attrs, "text_bytes", len(*req.Text))
	}
	if req.Mouse != nil {
		attrs = append(attrs, "mouse", req.Mouse.Button)
	}
	if req.Direction != "" {
		attrs = append(attrs, "direction", req.Direction)
	}
	// The directory a split was asked for: a path of this host, as the
	// preview's own audit records one, never anything from a pane.
	if req.Op == wire.OpSplit && req.Path != "" {
		attrs = append(attrs, "dir", req.Path)
	}
	if req.Op == wire.OpSplit && req.Home {
		attrs = append(attrs, "home", true)
	}
	if req.Op == wire.OpSplit && req.Start != "" {
		attrs = append(attrs, "start", req.Start)
	}
	if req.Name != "" {
		attrs = append(attrs, "name", req.Name)
	}
	if req.Choice != "" {
		attrs = append(attrs, "choice_bytes", len(req.Choice))
	}
	if req.From != "" {
		attrs = append(attrs, "from", req.From)
	}
	if req.Op == wire.OpResize {
		if req.Fit != "" {
			attrs = append(attrs, "fit", req.Fit)
		} else {
			attrs = append(attrs, "cols", req.Cols, "rows", req.Rows)
			if req.Scope == "window" {
				attrs = append(attrs, "scope", "window")
			}
			if req.Layout != "" {
				attrs = append(attrs, "layout", true)
			}
			if req.Arrange {
				attrs = append(attrs, "arrange", true)
			}
			if req.Zoom {
				attrs = append(attrs, "zoom", true)
			}
		}
	}
	if code == "" {
		attrs = append(attrs, "result", "ok")
	} else {
		attrs = append(attrs, "result", code)
	}
	// The fitter's label, last, so the line reads as it did before it.
	if req.Op == wire.OpResize && req.Client != "" {
		attrs = append(attrs, "client", req.Client)
	}
	// The hub the request came through, where there is more than one.
	if a.several() && req.Hub != "" {
		attrs = append(attrs, "hub", req.Hub)
	}
	a.log.Info("audit", attrs...)
}

// auditMade is audit with the pane a creation made.
// takesBrief says whether a text into this pane may carry the wish for
// a brief answer: the host takes it and the pane runs a CLI whose
// hook hands the hint on.
func (a *Agent) takesBrief(p tmux.Pane) bool {
	if a.cfg.NoBrief {
		return false
	}
	h := detectHarness(p.Command, p.Title)
	return h != nil && briefHarnesses[h.name]
}

func (a *Agent) auditMade(req wire.Request, resp wire.Response) {
	if resp.Pane != nil {
		a.audit(req, resp.Error, "made", resp.Pane.PaneID)
		return
	}
	a.audit(req, resp.Error)
}
