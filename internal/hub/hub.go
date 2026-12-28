// Package hub is where clients and agents meet. It authenticates both,
// enforces each client token's grants, and routes requests to agents.
package hub

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/notmarkopadjen/muxway/internal/auth"
	"github.com/notmarkopadjen/muxway/internal/secure"
	"github.com/notmarkopadjen/muxway/internal/tmux"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

// Config for `muxway hub serve`.
type Config struct {
	Dir        string // state directory, 0700
	Listen     string // address to listen on
	PublicURL  string // how agents reach the hub, written into pairing codes
	TLSCert    string // serve TLS with these, or listen on loopback only
	TLSKey     string
	TrustProxy bool // take the client address from X-Forwarded-For when the peer is loopback
	SessionTTL time.Duration
	Providers  []auth.Provider // ways to sign in besides pasting a token
	NoWeb      bool            // do not serve the web client
	STT        STT             // the transcriber spoken clips go to, if any
	Peers      []string        // origins of the owner's other hubs, whose pages may use a session here
	// MCP serves the reading tools to a remote assistant at /mcp, with
	// the authorisation pages it needs (mcp.go, oauth.go). Off, every
	// path of it is not found. MCPRedirectHosts are the hosts an
	// assistant's redirect address may be on.
	MCP              bool
	MCPRedirectHosts []string
	// MCPWrite lets a person who connects an assistant also pick panes it
	// may type into, and /mcp offer the writing tools to a token that
	// carries such a pick. Off, every token of /mcp only reads.
	MCPWrite bool
}

// Hub is a running hub.
type Hub struct {
	cfg    Config
	key    ed25519.PrivateKey
	store  *Store
	log    *slog.Logger
	limits *limiter
	events *eventLog
	mails  *mailIDs
	talk   *talkLog
	// The talk file is stale: written by flushTalk.
	talkDirty atomic.Bool
	sessions  *sessions
	shares    *shareState
	logs      *logRingBuf
	refused   refusals
	bearers   bearerClients
	oauth     *oauthState
	// api is the hub's own handler, for the calls /mcp makes in process.
	api http.Handler

	mu     sync.Mutex
	agents map[string]*agentConn
	gone   map[string]time.Time // when a host's agent dropped, until one attaches
	arrive chan struct{}        // closed and replaced when an agent attaches
	codes  map[string]*pairCode
}

// grace is how long a request waits for the agent of a host that just
// dropped, since an agent that lost its connection comes straight back.
const grace = 3 * time.Second

type pairCode struct {
	host     string
	secret   string
	expires  time.Time
	attempts int
}

// New opens the hub's state directory, creating its key on first use.
func New(cfg Config, log *slog.Logger) (*Hub, error) {
	if err := os.MkdirAll(cfg.Dir, 0o700); err != nil {
		return nil, err
	}
	if info, err := os.Stat(cfg.Dir); err != nil || info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s must be private to its owner (chmod 700)", cfg.Dir)
	}
	key, err := secure.LoadOrCreateKey(filepath.Join(cfg.Dir, "hub.key"))
	if err != nil {
		return nil, err
	}
	store, err := openStore(cfg.Dir)
	if err != nil {
		return nil, err
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 12 * time.Hour
	}
	logs := newLogRing()
	log = slog.New(&ringHandler{next: log.Handler(), ring: logs})
	h := &Hub{cfg: cfg, key: key, store: store, log: log, limits: newLimiter(), events: newEventLog(), talk: newTalkLog(), mails: newMailIDs(),
		sessions: newSessions(cfg.SessionTTL), shares: newShareState(), oauth: newOAuthState(), logs: logs, agents: map[string]*agentConn{}, gone: map[string]time.Time{}, arrive: make(chan struct{}), codes: map[string]*pairCode{}}
	h.talk.changed = h.noteTalk
	h.mails.changed = h.noteTalk
	h.loadTalk()
	return h, nil
}

// PublicKey is the key agents pin.
func (h *Hub) PublicKey() ed25519.PublicKey { return h.key.Public().(ed25519.PublicKey) }

// CheckListen refuses plain HTTP anywhere but loopback.
func CheckListen(cfg Config) error {
	if cfg.TLSCert != "" || cfg.TLSKey != "" {
		if cfg.TLSCert == "" || cfg.TLSKey == "" {
			return errors.New("give both a TLS certificate and its key")
		}
		return nil
	}
	host, _, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return errors.New("without TLS the hub listens on a loopback address only, behind a TLS-terminating proxy")
	}
	return nil
}

// Serve runs the hub until ctx ends.
func (h *Hub) Serve(ctx context.Context) error {
	if err := CheckListen(h.cfg); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", h.cfg.Listen)
	if err != nil {
		return err
	}
	admin, err := h.listenAdmin()
	if err != nil {
		ln.Close()
		return err
	}
	srv := &http.Server{
		Handler:           h.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(h.log.Handler(), slog.LevelWarn),
	}
	go h.serveAdmin(ctx, admin)
	go h.sweepShares(ctx)
	go h.flushTalk(ctx)
	go func() {
		<-ctx.Done()
		admin.Close()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()
	h.log.Info("hub listening", "addr", ln.Addr().String(), "tls", h.cfg.TLSCert != "",
		"key", secure.EncodePublic(h.PublicKey()))
	if h.cfg.TLSCert != "" {
		err = srv.ServeTLS(ln, h.cfg.TLSCert, h.cfg.TLSKey)
	} else {
		err = srv.Serve(ln)
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// --- agents ---------------------------------------------------------------

type agentConn struct {
	host    string
	addr    string
	since   time.Time
	sess    *secure.Session
	cancel  context.CancelFunc
	mu      sync.Mutex
	nextID  uint64
	pending map[uint64]chan wire.Response
	list    []tmux.Pane
	listAt  time.Time
	gen     uint64   // forgets so far: a listing asked before one is never kept
	starts  bool     // the agent starts sessions for clients
	closes  bool     // the agent closes panes for clients
	keys    int      // the key names the agent takes, 0 before the grammar
	inbox   bool     // the agent takes files for its panes
	preview bool     // the agent serves files under its roots
	repeat  bool     // the agent takes a count with a key
	ask     bool     // the agent takes answers to questions
	later   bool     // the agent parks panes for later
	mailbox bool     // the agent holds mail for its panes
	dir     bool     // the agent lists directories under its roots
	cwd     bool     // a split may name the directory the new pane starts in
	home    bool     // a split may start the new pane in the agent's home
	move    bool     // panes move only for a resize that means to
	begin   bool     // a split may name an AI CLI to begin the new pane with
	begins  []string // the ones the agent found installed
	rename  bool     // the agent names panes for writers
	brief   bool     // the agent takes the wish for a brief answer
	lasts   bool     // the agent keeps what each pane's AI CLI said last
	evts    bucket
	warned  time.Time
	// Reads of one pane in flight, shared by the clients asking for the
	// same content at the same moment.
	reading map[string]*sharedRead
}

type sharedRead struct {
	done chan struct{}
	resp wire.Response
	err  error
}

// read asks the agent for a pane's content once for every client that
// asks for the same pane, lines and form while the answer is on its way.
// The content is the pane's alone; what is built around it is per
// principal, by the caller.
func (a *agentConn) read(ctx context.Context, req wire.Request) (wire.Response, error) {
	key := fmt.Sprintf("%s|%d|%t|%t", req.Pane, req.Lines, req.ANSI, req.Wrapped)
	a.mu.Lock()
	if a.reading == nil {
		a.reading = map[string]*sharedRead{}
	}
	if r := a.reading[key]; r != nil {
		a.mu.Unlock()
		select {
		case <-r.done:
			return r.resp, r.err
		case <-ctx.Done():
			return wire.Response{}, errOffline
		}
	}
	r := &sharedRead{done: make(chan struct{})}
	a.reading[key] = r
	a.mu.Unlock()
	// The first asker's own context would end the read for the others.
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	r.resp, r.err = a.request(rctx, req)
	cancel()
	a.mu.Lock()
	delete(a.reading, key)
	a.mu.Unlock()
	close(r.done)
	return r.resp, r.err
}

var errOffline = errors.New("host offline")

func (h *Hub) agent(host string) *agentConn {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.agents[host]
}

// await is agent with patience: a host whose agent dropped within the
// grace is waited for, until one attaches, the grace runs out or ctx
// ends. A host that was never there, or has been gone longer, answers
// at once.
func (h *Hub) await(ctx context.Context, host string) *agentConn {
	for {
		h.mu.Lock()
		a := h.agents[host]
		left := grace - time.Since(h.gone[host])
		arrive := h.arrive
		h.mu.Unlock()
		if a != nil || left <= 0 || ctx.Err() != nil {
			return a
		}
		t := time.NewTimer(left)
		select {
		case <-arrive:
		case <-t.C:
		case <-ctx.Done():
		}
		t.Stop()
	}
}

func (a *agentConn) request(ctx context.Context, req wire.Request) (wire.Response, error) {
	a.mu.Lock()
	a.nextID++
	req.ID = a.nextID
	ch := make(chan wire.Response, 1)
	a.pending[req.ID] = ch
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.pending, req.ID)
		a.mu.Unlock()
	}()
	raw, _ := json.Marshal(req)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := a.sess.Write(ctx, raw); err != nil {
		// The session sends no more after a failed write: let the agent
		// reconnect rather than sit online and unreachable.
		a.cancel()
		return wire.Response{}, errOffline
	}
	select {
	case r, ok := <-ch:
		if !ok {
			return wire.Response{}, errOffline
		}
		return r, nil
	case <-ctx.Done():
		return wire.Response{}, errOffline
	}
}

// panes returns the agent's exposed panes, cached for a second.
func (a *agentConn) panes(ctx context.Context) ([]tmux.Pane, error) {
	list, gen, ok := a.cached()
	if ok {
		return list, nil
	}
	r, err := a.request(ctx, wire.Request{Op: wire.OpList})
	if err != nil {
		return nil, err
	}
	if r.Error != "" {
		return nil, errors.New(r.Error)
	}
	a.keep(gen, r)
	return r.Panes, nil
}

// cached is the listing of the last second, or the generation a fresh
// one is asked under.
func (a *agentConn) cached() ([]tmux.Pane, uint64, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Since(a.listAt) < time.Second {
		return a.list, a.gen, true
	}
	return nil, a.gen, false
}

// keep stores a listing asked under gen, unless the cache was forgotten
// since: a split or a new session happened while the agent was asked,
// and the answer may be from before it. Under that address a client
// would read the pane that stood there before. The agent's flags are
// kept either way; they do not change with a pane.
func (a *agentConn) keep(gen uint64, r wire.Response) {
	sanePanes(r.Panes)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.starts, a.closes, a.inbox, a.preview, a.repeat, a.keys, a.ask, a.mailbox, a.dir, a.cwd, a.home, a.begin, a.begins, a.later, a.rename, a.move, a.brief, a.lasts = r.Sessions, r.Close, r.Inbox, r.Preview, r.Repeat, r.Keys, r.Ask, r.Mailbox, r.Dir, r.Cwd, r.Home, r.Start, saneStarters(r.Starters), r.Later, r.Rename, r.Move, r.Brief, r.LastAnswers
	if a.gen != gen {
		return
	}
	a.list, a.listAt = r.Panes, time.Now()
}

// maxClockSkew is how far ahead of the hub's clock a host's may run, in
// seconds, before a time it sent is not believed.
const maxClockSkew = 300

// sanePanes keeps a listing within itself: a cursor an agent reports
// outside its pane is dropped, so a client never gets a cell the pane
// has not.
func sanePanes(panes []tmux.Pane) {
	for i := range panes {
		p := &panes[i]
		if p.CursorX < 1 || p.CursorX > p.Width || p.CursorY < 1 || p.CursorY > p.Height {
			p.CursorX, p.CursorY = 0, 0
		}
		// A directory is an absolute, clean path or nothing.
		if p.Cwd != "" && (!strings.HasPrefix(p.Cwd, "/") || !wire.ValidPath(p.Cwd)) {
			p.Cwd = ""
		}
		// A turn's end is a time that has been, or nothing.
		if p.DoneAt < 0 || p.DoneAt > time.Now().Unix()+maxClockSkew {
			p.DoneAt = 0
		}
		// Choices come only with a question, and only a valid list.
		if p.Attention != nil && p.Attention.Choices != nil &&
			(p.Attention.Kind != wire.KindQuestion || !wire.ValidChoices(p.Attention.Choices)) {
			p.Attention.Choices = nil
		}
	}
}

// takesFiles says, from the agent's listing, whether it has an inbox.
func (a *agentConn) takesFiles(ctx context.Context) bool {
	if _, err := a.panes(ctx); err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.inbox
}

// asks says, from the agent's listing, whether the agent answers questions.
func (a *agentConn) asks(ctx context.Context) bool {
	if _, err := a.panes(ctx); err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ask
}

// parks says, from the agent's listing, whether the agent parks panes for later.
func (a *agentConn) parks(ctx context.Context) bool {
	if _, err := a.panes(ctx); err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.later
}

// previews says, from the agent's listing, whether the agent has preview roots.
func (a *agentConn) previews(ctx context.Context) bool {
	if _, err := a.panes(ctx); err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.preview
}

// keepsAnswers says, from the agent's listing, whether the agent keeps
// what each pane's AI CLI said last.
func (a *agentConn) keepsAnswers(ctx context.Context) bool {
	if _, err := a.panes(ctx); err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lasts
}

// briefs says, from the agent's listing, whether the agent takes the wish
// for a brief answer.
func (a *agentConn) briefs(ctx context.Context) bool {
	if _, err := a.panes(ctx); err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.brief
}

// renames says, from the agent's listing, whether the agent names panes.
func (a *agentConn) renames(ctx context.Context) bool {
	if _, err := a.panes(ctx); err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.rename
}

func (a *agentConn) listsDirs(ctx context.Context) bool {
	if _, err := a.panes(ctx); err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.dir
}

// takesCwd says, from the agent's listing, whether a split may name the
// directory the new pane starts in.
func (a *agentConn) takesCwd(ctx context.Context) bool {
	if _, err := a.panes(ctx); err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cwd
}

// starters says, from the agent's listing, whether a split may name an
// AI CLI to begin the new pane with, and which ones the agent found.
func (a *agentConn) starters(ctx context.Context) (bool, []string) {
	if _, err := a.panes(ctx); err != nil {
		return false, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.begin, a.begins
}

// saneStarters keeps of an agent's list only the words of the fixed
// one, each once, in its order: nothing else is ever shown to a client.
func saneStarters(in []string) []string {
	out := []string{}
	for _, name := range wire.Starters {
		for _, s := range in {
			if s == name {
				out = append(out, name)
				break
			}
		}
	}
	return out
}

// takesHome says, from the agent's listing, whether a split may start
// the new pane in the agent's own home directory.
func (a *agentConn) takesHome(ctx context.Context) bool {
	if _, err := a.panes(ctx); err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.home
}

// movesWhenAsked says, from the agent's listing, whether the agent moves
// panes only for a resize that means to: an older one moves them
// whenever a layout has another shape than the window.
func (a *agentConn) movesWhenAsked(ctx context.Context) bool {
	if _, err := a.panes(ctx); err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.move
}

// closesPanes says, from the agent's listing, whether clients may close panes there.
func (a *agentConn) closesPanes(ctx context.Context) bool {
	if _, err := a.panes(ctx); err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.closes
}

// keyGrammar is the key names the agent takes, from its last listing.
// repeats says, from the agent's listing, whether a key may carry a count.
func (a *agentConn) repeats(ctx context.Context) bool {
	if _, err := a.panes(ctx); err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.repeat
}

func (a *agentConn) keyGrammar() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.keys
}

// startsSessions asks the agent, through its listing, whether clients may
// start sessions on it.
func (a *agentConn) startsSessions(ctx context.Context) bool {
	if _, err := a.panes(ctx); err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.starts
}

func (a *agentConn) forget() {
	a.mu.Lock()
	a.listAt = time.Time{}
	a.gen++
	a.mu.Unlock()
}

func (h *Hub) readLoop(ctx context.Context, a *agentConn) error {
	for {
		raw, err := a.sess.Read(ctx)
		if err != nil {
			return err
		}
		var n wire.Notice
		if err := json.Unmarshal(raw, &n); err != nil {
			return errors.New("malformed message")
		}
		if n.Event != nil && n.ID == 0 {
			h.acceptEvent(a, *n.Event)
			continue
		}
		// A reply needs the origin's agent, which may be this one: not
		// on this loop.
		if n.Reply != nil && n.ID == 0 {
			go h.acceptReply(a, *n.Reply)
			continue
		}
		a.mu.Lock()
		ch := a.pending[n.ID]
		a.mu.Unlock()
		if ch != nil {
			ch <- n.Response
		}
	}
}

// acceptEvent validates an agent's event, binds it to the connection's
// host and keeps it for clients. Nothing in it is trusted as sent.
func (h *Hub) acceptEvent(a *agentConn, ev wire.Event) {
	p := ev.Pane
	valid := wire.KnownKind(ev.Kind) && wire.ValidEventText(ev.Text) && paneID.MatchString(p.PaneID) &&
		p.Exposed() && p.WindowIndex >= 0 && p.PaneIndex >= 0 &&
		cleanName(p.SessionName) && cleanName(p.WindowName) && cleanName(p.Title) && cleanName(p.Command) &&
		(p.Alias == "" || hostName.MatchString(p.Alias)) &&
		(p.Attention == nil || p.Attention.Choices == nil || (ev.Kind == wire.KindQuestion && wire.ValidChoices(p.Attention.Choices)))
	if !valid {
		h.log.Warn("event refused", "host", a.host, "pane", p.PaneID, "kind", ev.Kind)
		return
	}
	a.mu.Lock()
	ok := a.evts.take(eventRate, eventBurst)
	warn := !ok && time.Since(a.warned) > time.Minute
	if warn {
		a.warned = time.Now()
	}
	a.listAt = time.Time{}
	a.gen++
	a.mu.Unlock()
	if !ok {
		if warn {
			h.log.Warn("events dropped, agent over the rate limit", "host", a.host)
		}
		return
	}
	e := h.events.add(a.host, ev)
	h.log.Info("event", "seq", e.Seq, "host", a.host, "pane", p.PaneID, "kind", ev.Kind)
}

func cleanName(s string) bool { return wire.CleanText(s) == s && len(s) <= 256 }

func (h *Hub) attach(a *agentConn) {
	h.mu.Lock()
	old := h.agents[a.host]
	h.agents[a.host] = a
	delete(h.gone, a.host)
	close(h.arrive)
	h.arrive = make(chan struct{})
	h.mu.Unlock()
	if old != nil {
		old.cancel()
	}
}

func (h *Hub) detach(a *agentConn) {
	h.mu.Lock()
	if h.agents[a.host] == a {
		delete(h.agents, a.host)
		h.gone[a.host] = time.Now()
	}
	h.mu.Unlock()
	a.mu.Lock()
	for id, ch := range a.pending {
		close(ch)
		delete(a.pending, id)
	}
	a.mu.Unlock()
}
