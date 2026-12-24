package hub

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/notmarkopadjen/muxway/internal/secure"
	"github.com/notmarkopadjen/muxway/internal/text"
	"github.com/notmarkopadjen/muxway/internal/tmux"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

const maxBody = 16 << 10

func (h *Hub) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/pair", h.handlePair)
	mux.HandleFunc("GET /v1/agent", h.handleAgent)
	mux.HandleFunc("GET /v1/auth", h.handleAuthMethods)
	mux.HandleFunc("POST /v1/auth/token", h.handleAuthToken)
	mux.HandleFunc("POST /v1/auth/logout", h.handleLogout)
	mux.HandleFunc("GET /v1/me", h.withPrincipal(h.handleMe))
	for _, prov := range h.cfg.Providers {
		mux.HandleFunc("GET /v1/auth/"+prov.Name()+"/start", h.handleSignInStart(prov))
		mux.HandleFunc("GET /v1/auth/"+prov.Name()+"/callback", h.handleSignInFinish(prov))
	}
	mux.HandleFunc("GET /v1/hosts", h.withPrincipal(h.handleHosts))
	mux.HandleFunc("GET /v1/hosts/{host}/tree", h.withPrincipal(h.handleTree))
	mux.HandleFunc("GET /v1/panes", h.withPrincipal(h.handlePanes))
	mux.HandleFunc("GET /v1/events", h.withPrincipal(h.handleEvents))
	mux.HandleFunc("GET /v1/desk", h.withPrincipal(h.handleDesk))
	mux.HandleFunc("PUT /v1/desk", h.withPrincipal(h.handlePutDesk))
	mux.HandleFunc("GET /v1/colours", h.withPrincipal(h.handleColours))
	mux.HandleFunc("PUT /v1/colours", h.withPrincipal(h.handlePutColours))
	mux.HandleFunc("GET /v1/inbox", h.withPrincipal(h.handleInbox))
	mux.HandleFunc("GET /v1/talk", h.withPrincipal(h.handleTalk))
	mux.HandleFunc("GET /v1/transcribe", h.withPrincipal(h.handleTranscribeProbe))
	mux.HandleFunc("POST /v1/transcribe", h.withPrincipal(h.handleTranscribe))
	mux.HandleFunc("GET /v1/panes/{host}/{path...}", h.withPrincipal(h.handleRead))
	mux.HandleFunc("POST /v1/panes/{host}/{path...}", h.withPrincipal(h.handlePost))
	mux.HandleFunc("GET /v1/windows/{host}/{session}/{window}", h.withPrincipal(h.handleWindow))
	mux.HandleFunc("POST /v1/windows/{host}/{session}/{window}/panes", h.withPrincipal(h.handleSplit))
	mux.HandleFunc("POST /v1/hosts/{host}/sessions", h.withPrincipal(h.handleNewSession))
	mux.HandleFunc("GET /v1/shares", h.withPrincipal(h.handleShares))
	mux.HandleFunc("DELETE /v1/shares/{id}", h.withPrincipal(h.handleShareRevoke))
	mux.HandleFunc("PUT /v1/share/{id}/showing", h.withPrincipal(h.handleShowingPut))
	mux.HandleFunc("DELETE /v1/share/{id}/showing", h.withPrincipal(h.handleShowingDelete))
	mux.HandleFunc("PUT /v1/share/{id}/changes", h.withPrincipal(h.handleChangesPut))
	mux.HandleFunc("DELETE /v1/share/{id}/changes", h.withPrincipal(h.handleChangesDelete))
	mux.HandleFunc("GET /v1/share/{id}", h.handleShareProbe)
	mux.HandleFunc("POST /v1/share/{id}/open", h.handleShareOpen)
	mux.HandleFunc("GET /v1/share/{id}/pane", h.withObserver(h.handleSharePane))
	mux.HandleFunc("GET /v1/share/{id}/showing", h.withObserver(h.handleShowingGet))
	mux.HandleFunc("GET /v1/share/{id}/showing/file", h.withObserver(h.handleShowingFile))
	mux.HandleFunc("POST /v1/share/{id}/close", h.withObserver(h.handleShareClose))
	if h.cfg.NoWeb {
		mux.HandleFunc("/", h.handleRoot)
	} else {
		mux.Handle("/", h.webHandler())
	}
	h.adminRoutes(mux)
	h.mcpRoutes(mux)
	h.api = mux
	return securityHeaders(h.cfg.TLSCert != "", h.gate(h.cors(mux)))
}

// handleRoot stands in for the web client on a hub that does not serve
// it: with a sign-in provider configured, a browser is sent to sign in, and
// a signed-in one is told so. The cookie alone suffices here because the page only names
// the principal and a cross-site navigation does not carry it anyway.
func (h *Hub) handleRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" || r.Method != http.MethodGet || len(h.cfg.Providers) == 0 {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	if c, err := r.Cookie(sessionCookie); err == nil {
		if p, ok := h.sessionPrincipal(c.Value); ok {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'none'")
			fmt.Fprintf(w, "muxway: signed in as %s (%s, %s). The web client is disabled on this hub.\n", p.Name, p.ID, p.Method)
			return
		}
	}
	http.Redirect(w, r, "/v1/auth/"+h.cfg.Providers[0].Name()+"/start", http.StatusFound)
}

// securityHeaders go on every response. HSTS only when the hub ends TLS
// itself; behind a proxy the proxy speaks for the host name.
func securityHeaders(tls bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if tls {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

func fail(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	fmt.Fprintf(w, "{\"error\":%q}\n", code)
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func created(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(v)
}

func wantsText(r *http.Request) bool {
	accept := r.Header.Get("Accept")
	return strings.Contains(accept, "text/plain") && !strings.Contains(accept, "application/json")
}

// clientAddr is the peer address, or with TrustProxy the last address a
// loopback proxy appended to X-Forwarded-For.
func (h *Hub) clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if h.cfg.TrustProxy {
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
				parts := strings.Split(xff, ",")
				if last := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(last) != nil {
					return last
				}
			}
		}
	}
	return host
}

type principalHandler func(w http.ResponseWriter, r *http.Request, t Principal)

// presentedToken reads the token from Authorization: Bearer, or from
// X-Muxway-Token for clients whose stack rewrites Authorization (WAP 1.x
// gateways turn it into Basic). Both present and different is refused.
func presentedToken(r *http.Request) (string, bool) {
	bearer, hasBearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	alt := r.Header.Get("X-Muxway-Token")
	switch {
	case hasBearer && alt != "":
		return bearer, bearer != "" && subtle.ConstantTimeCompare([]byte(bearer), []byte(alt)) == 1
	case hasBearer:
		return bearer, bearer != ""
	case alt != "":
		return alt, true
	}
	return "", false
}

// refusal says, for the hub's own log and never for the answer, why a
// presented token was refused. An expired token is named, with the moment it
// ended. One the hub does not hold is given the id it would have had, the
// first characters of its hash: a revoked token's id is in the log line of
// its revocation, so the two can be matched. The secret is never logged.
func refusal(secret string, t Token) []any {
	if t.ID != "" {
		return []any{"reason", "expired", "token", t.ID, "name", t.Name,
			"expired", t.Expires.UTC().Format(time.RFC3339)}
	}
	return []any{"reason", "unknown", "token", hashToken(secret)[:8]}
}

// withPrincipal authenticates the request: a bearer token, or a session
// cookie together with the client header. Failures count toward the
// address's lockout; the answer never says why.
func (h *Hub) withPrincipal(next principalHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		addr := h.clientAddr(r)
		if h.limits.isLocked(addr) {
			fail(w, http.StatusTooManyRequests, "locked_out")
			return
		}
		var p Principal
		ok, tried := false, false
		var why []any
		if secret, has := presentedToken(r); has {
			tried = true
			// A call /mcp makes in process carries a token of its kind,
			// checked as /mcp checked it; from the network that kind is
			// unknown here.
			lookup := h.store.lookupToken
			if viaMCP(r) {
				lookup = h.mcpToken
			}
			if t, found := lookup(secret); found {
				p, ok = t.principal(), true
				h.bearers.touch(t.ID, clientType(r), addr)
			} else {
				why = refusal(secret, t)
			}
		} else if c, err := r.Cookie(sessionCookie); err == nil && r.Header.Get(clientHeader) != "" {
			p, ok = h.sessionPrincipal(c.Value)
			if ok {
				h.sessions.touch(c.Value, addr)
			} else {
				// A session the hub does not know is one it ended, or one from
				// before a restart: 256 random bits are not guessed, so it does
				// not count, and the cookie is cleared so the browser stops.
				h.clearSessionCookie(w)
				h.log.Info("stale session", "addr", addr, "path", r.URL.Path)
			}
		}
		if !ok {
			// Only a presented credential counts toward the lockout: a browser
			// asking who it is before signing in, or holding a cookie the hub
			// has forgotten, is not an attack.
			if tried {
				h.limits.fail(addr)
				h.log.Warn("authentication failed", append([]any{"addr", addr, "path", r.URL.Path, "client", clientType(r)}, why...)...)
			}
			fail(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if !h.limits.allow(p.ID) {
			fail(w, http.StatusTooManyRequests, "rate_limited")
			return
		}
		next(w, r, p)
	}
}

// --- client API -------------------------------------------------------------

// PaneView is a pane as a client sees it.
type PaneView struct {
	Host    string `json:"host"`
	Address string `json:"address"`
	tmux.Pane
	// Talk: the panes this one talked with lately, among those the
	// principal may read.
	Talk []TalkPartner `json:"talk,omitempty"`
	// Shared: live shares the principal made of this pane.
	Shared int `json:"shared,omitempty"`
}

func view(host string, t Principal, p tmux.Pane) PaneView {
	if p.Mode == tmux.ModeWrite && !t.canWrite(host, p) {
		p.Mode = tmux.ModeRead
	}
	// A pane's directory is a path of the host: for its writers only.
	if p.Mode != tmux.ModeWrite {
		p.Cwd = ""
	}
	// The holder of the window's size: its id stays here, as whether it is
	// this principal's; the name and the label go out.
	if p.SizedBy != nil {
		s := *p.SizedBy
		s.Mine = s.Actor == t.ID
		s.Actor = ""
		p.SizedBy = &s
	}
	return PaneView{Host: host, Address: host + "/" + p.Address(), Pane: p}
}

func (h *Hub) visibleHosts(t Principal) []string {
	var out []string
	for _, host := range h.store.agents() {
		if t.canSeeHost(host) {
			out = append(out, host)
		}
	}
	return out
}

func (h *Hub) handleHosts(w http.ResponseWriter, r *http.Request, t Principal) {
	out := h.hostViews(r, t)
	if wantsText(r) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		for _, v := range out {
			state := "offline"
			if v.Online {
				state = "online"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\n", v.Name, state, textFlags(v))
		}
		return
	}
	reply(w, map[string]any{"hosts": out})
}

type hostView struct {
	Name     string `json:"name"`
	Online   bool   `json:"online"`
	Sessions bool   `json:"sessions,omitempty"`
	Close    bool   `json:"close,omitempty"`
	Keys     int    `json:"keys,omitempty"`
	Preview  bool   `json:"preview,omitempty"`
	Repeat   bool   `json:"repeat,omitempty"`
	Ask      bool   `json:"ask,omitempty"`
	Mail     bool   `json:"mail,omitempty"`
	Dir      bool   `json:"dir,omitempty"`
	Cwd      bool   `json:"cwd,omitempty"`
	Home     bool   `json:"home,omitempty"`
	// Move says a fit never moves panes on this host: a sized layout
	// moves them only with "move".
	Move bool `json:"move,omitempty"`
	// Start says a split may name an AI CLI to begin the new pane with;
	// Starters are the ones installed on the host, and may be none.
	Start    bool     `json:"start,omitempty"`
	Starters []string `json:"starters,omitempty"`
	Later    bool     `json:"later,omitempty"`
	Rename   bool     `json:"rename,omitempty"`
	// Brief says an input's text may carry the wish for a brief answer.
	Brief bool `json:"brief,omitempty"`
	// Last says the host keeps what each pane's AI CLI said last, so
	// GET /v1/panes/{address}/last gives that and not the screen.
	Last bool `json:"last,omitempty"`
}

// hostViews lists the hosts the token may read with what each agent takes.
func (h *Hub) hostViews(r *http.Request, t Principal) []hostView {
	var out []hostView
	for _, host := range h.visibleHosts(t) {
		a := h.await(r.Context(), host)
		v := hostView{Name: host, Online: a != nil}
		if a != nil {
			v.Sessions, v.Close, v.Keys = a.startsSessions(r.Context()), a.closesPanes(r.Context()), a.keyGrammar()
			v.Preview = a.previews(r.Context())
			v.Repeat = a.repeats(r.Context())
			v.Ask = a.asks(r.Context())
			v.Mail = a.mails(r.Context())
			v.Dir = a.listsDirs(r.Context())
			v.Cwd = a.takesCwd(r.Context())
			v.Home = a.takesHome(r.Context())
			v.Move = a.movesWhenAsked(r.Context())
			v.Start, v.Starters = a.starters(r.Context())
			v.Later = a.parks(r.Context())
			v.Rename = a.renames(r.Context())
			v.Brief = a.briefs(r.Context())
			v.Last = a.keepsAnswers(r.Context())
		}
		out = append(out, v)
	}
	return out
}

// readable lists the panes of one host that the token may read.
func (h *Hub) readable(ctx context.Context, t Principal, host string) ([]tmux.Pane, *agentConn, error) {
	a := h.await(ctx, host)
	if a == nil {
		return nil, nil, errOffline
	}
	panes, err := a.panes(ctx)
	if err != nil {
		return nil, a, err
	}
	var out []tmux.Pane
	for _, p := range panes {
		if t.canRead(host, p) {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.SessionName != b.SessionName {
			return a.SessionName < b.SessionName
		}
		if a.WindowIndex != b.WindowIndex {
			return a.WindowIndex < b.WindowIndex
		}
		return a.PaneIndex < b.PaneIndex
	})
	return out, a, nil
}

func (h *Hub) handlePanes(w http.ResponseWriter, r *http.Request, t Principal) {
	charset, ok := charsetParam(r)
	if !ok {
		fail(w, http.StatusBadRequest, "bad_parameter")
		return
	}
	var out []PaneView
	for _, host := range h.visibleHosts(t) {
		panes, _, err := h.readable(r.Context(), t, host)
		if err != nil {
			continue
		}
		for _, p := range panes {
			out = append(out, view(host, t, p))
		}
	}
	h.withTalk(r.Context(), t, out)
	h.withShared(t, out)
	if wantsText(r) {
		// Command, title and cwd are what a program or the host chose; the rest is ASCII already,
		// the partners' addresses too, so | separates them without escaping. A path may hold
		// a tab or a line break: those become spaces so the row stays one row. The pane id
		// comes after them, so a client keys a pane on it and follows it when the host renumbers.
		// Then when the pane's harness last ended a turn, and the pane's colour by name: the
		// hub says it, from the path before folding and the owner's pins (see textColour).
		// A row without a directory, a reader's among them, has no colour, so a pin is told
		// to nobody the map itself would refuse.
		w.Header().Set("Content-Type", text.ContentType(charset))
		oneRow := strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")
		pins := h.store.colours(t.Owner).Colours
		var b strings.Builder
		for _, v := range out {
			kind := textKind(v.Pane)
			done := ""
			if v.DoneAt > 0 {
				done = strconv.FormatInt(v.DoneAt, 10)
			}
			mail := ""
			if v.Mail != nil && v.Mail.Unread > 0 {
				mail = strconv.Itoa(v.Mail.Unread)
			}
			partners := make([]string, 0, len(v.Talk))
			for _, p := range v.Talk {
				partners = append(partners, p.Address)
			}
			fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", v.Address, v.Mode, text.Fold(v.Command, charset), text.Fold(v.Title, charset), kind, mail, strings.Join(partners, "|"), v.Alias, text.Fold(oneRow.Replace(v.Cwd), charset), textPending(v.Pane), v.PaneID, done, textColour(v.Cwd, pins))
		}
		w.Write(text.Encode(b.String(), charset))
		return
	}
	reply(w, map[string]any{"panes": out})
}

// EventView is an event as a client sees it.
type EventView struct {
	Seq     uint64 `json:"seq"`
	At      int64  `json:"at"`
	Host    string `json:"host"`
	Address string `json:"address"`
	PaneID  string `json:"pane_id"`
	Alias   string `json:"alias,omitempty"`
	Kind    string `json:"kind"`
	Text    string `json:"text,omitempty"`
	// Choices of a question asked with fixed answers.
	Choices []string `json:"choices,omitempty"`
}

// handleEvents returns the events after the client's cursor for panes the
// token may read, waiting up to `wait` seconds for one to arrive.
func (h *Hub) handleEvents(w http.ResponseWriter, r *http.Request, t Principal) {
	limit, ok1 := intParam(r, "limit", 50, 1, 100)
	wait, ok2 := intParam(r, "wait", 0, 0, int(maxWait/time.Second))
	cursor, ok3 := uint64(0), true
	if s := r.URL.Query().Get("after"); s != "" {
		cursor, ok3 = parseCursor(s)
	} else {
		cursor = ^uint64(0)
	}
	if !ok1 || !ok2 || !ok3 {
		fail(w, http.StatusBadRequest, "bad_parameter")
		return
	}
	// A desk's event, and a colour map's, is its owner's: it names no
	// pane and no path, but another person's view is not theirs to follow.
	visible := func(e event) bool {
		if e.Kind == deskKind || e.Kind == coloursKind {
			return e.Owner == t.Owner
		}
		return t.canSeeHost(e.Host) && t.canRead(e.Host, e.Pane)
	}
	deadline := time.Now().Add(time.Duration(wait) * time.Second)
	events, next := h.events.after(cursor, limit, visible)
	for len(events) == 0 && time.Now().Before(deadline) && r.Context().Err() == nil {
		ctx, cancel := context.WithDeadline(r.Context(), deadline)
		h.events.wait(ctx, next)
		cancel()
		events, next = h.events.after(next, limit, visible)
	}
	var out []EventView
	for _, e := range events {
		if e.Kind == deskKind || e.Kind == coloursKind {
			out = append(out, EventView{Seq: e.Seq, At: e.At, Kind: e.Kind, Text: e.Text})
			continue
		}
		v := EventView{Seq: e.Seq, At: e.At, Host: e.Host, Address: e.Host + "/" + e.Pane.Address(),
			PaneID: e.Pane.PaneID, Alias: e.Pane.Alias, Kind: e.Kind, Text: e.Text}
		if e.Pane.Attention != nil && e.Kind == wire.KindQuestion {
			v.Choices = e.Pane.Attention.Choices
		}
		out = append(out, v)
	}
	if wantsText(r) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		for _, v := range out {
			fmt.Fprintf(w, "%d\t%d\t%s\t%s\t%s\n", v.Seq, v.At, v.Address, v.Kind, v.Text)
		}
		fmt.Fprintf(w, "next\t%d\n", next)
		return
	}
	if out == nil {
		out = []EventView{}
	}
	reply(w, map[string]any{"events": out, "next": next})
}

func parseCursor(s string) (uint64, bool) {
	if len(s) > 20 {
		return 0, false
	}
	n, err := strconv.ParseUint(s, 10, 64)
	return n, err == nil
}

func (h *Hub) handleTree(w http.ResponseWriter, r *http.Request, t Principal) {
	host := r.PathValue("host")
	if !hostName.MatchString(host) || !t.canSeeHost(host) {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	panes, _, err := h.readable(r.Context(), t, host)
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "host_offline")
		return
	}
	type windowView struct {
		Index  int        `json:"index"`
		Name   string     `json:"name"`
		Layout string     `json:"layout"`
		Active bool       `json:"active"`
		Panes  []PaneView `json:"panes"`
	}
	type sessionView struct {
		Name    string        `json:"name"`
		Windows []*windowView `json:"windows"`
	}
	var sessions []*sessionView
	for _, p := range panes {
		if len(sessions) == 0 || sessions[len(sessions)-1].Name != p.SessionName {
			sessions = append(sessions, &sessionView{Name: p.SessionName})
		}
		s := sessions[len(sessions)-1]
		if len(s.Windows) == 0 || s.Windows[len(s.Windows)-1].Index != p.WindowIndex {
			s.Windows = append(s.Windows, &windowView{Index: p.WindowIndex, Name: p.WindowName,
				Layout: p.WindowLayout, Active: p.WindowActive})
		}
		win := s.Windows[len(s.Windows)-1]
		win.Panes = append(win.Panes, view(host, t, p))
	}
	for _, s := range sessions {
		for _, win := range s.Windows {
			h.withTalk(r.Context(), t, win.Panes)
			h.withShared(t, win.Panes)
		}
	}
	reply(w, map[string]any{"host": host, "sessions": sessions})
}

var (
	paneID   = regexp.MustCompile(`^%[0-9]{1,9}$`)
	nameSeg  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	indexSeg = regexp.MustCompile(`^[0-9]{1,4}$`)
	aliasSeg = regexp.MustCompile(`^@[a-z0-9-]{1,32}$`)
)

// locate resolves a client's address to one of the token's readable panes.
// Anything the token may not see is reported exactly like a missing pane.
func (h *Hub) locate(ctx context.Context, t Principal, host, path string) (*agentConn, tmux.Pane, int) {
	if !hostName.MatchString(host) || !t.canSeeHost(host) {
		return nil, tmux.Pane{}, http.StatusNotFound
	}
	var match func(tmux.Pane) bool
	switch {
	case aliasSeg.MatchString(path):
		alias := path[1:]
		match = func(p tmux.Pane) bool { return p.Alias == alias }
	default:
		session, wp, ok := strings.Cut(path, "/")
		i := strings.LastIndex(wp, ".")
		if !ok || i < 0 {
			return nil, tmux.Pane{}, http.StatusNotFound
		}
		window, pane := wp[:i], wp[i+1:]
		if !nameSeg.MatchString(session) || !nameSeg.MatchString(window) || !indexSeg.MatchString(pane) {
			return nil, tmux.Pane{}, http.StatusNotFound
		}
		paneIdx, _ := strconv.Atoi(pane)
		match = func(p tmux.Pane) bool {
			if p.SessionName != session || p.PaneIndex != paneIdx {
				return false
			}
			if indexSeg.MatchString(window) {
				n, _ := strconv.Atoi(window)
				return p.WindowIndex == n
			}
			return p.WindowName == window
		}
	}
	panes, a, err := h.readable(ctx, t, host)
	if err != nil {
		return nil, tmux.Pane{}, http.StatusServiceUnavailable
	}
	for _, p := range panes {
		if match(p) {
			return a, p, 0
		}
	}
	return nil, tmux.Pane{}, http.StatusNotFound
}

func statusFor(code string) (int, string) {
	switch code {
	case wire.ErrNotExposed:
		return http.StatusNotFound, "not_found"
	case wire.ErrReadOnly:
		return http.StatusForbidden, "read_only"
	case wire.ErrBadInput:
		return http.StatusBadRequest, "bad_input"
	case wire.ErrRateLimit:
		return http.StatusTooManyRequests, "rate_limited"
	case wire.ErrNotAllowed:
		return http.StatusNotFound, "not_found"
	case wire.ErrExists:
		return http.StatusConflict, "exists"
	case wire.ErrTooMany:
		return http.StatusConflict, "too_many"
	case wire.ErrNoFile:
		return http.StatusNotFound, "not_found"
	case wire.ErrNoQuestion:
		return http.StatusConflict, "no_question"
	case wire.ErrMailboxFull:
		return http.StatusConflict, "mailbox_full"
	case wire.ErrAliasTaken:
		return http.StatusConflict, "alias_taken"
	}
	return http.StatusBadGateway, "host_error"
}

// handlePost routes the actions on a pane: /input, /resize, /close and /files.
func (h *Hub) handlePost(w http.ResponseWriter, r *http.Request, t Principal) {
	if strings.HasSuffix(r.PathValue("path"), "/resize") {
		h.handleResize(w, r, t)
		return
	}
	if strings.HasSuffix(r.PathValue("path"), "/close") {
		h.handleClose(w, r, t)
		return
	}
	if strings.HasSuffix(r.PathValue("path"), "/files") {
		h.handleFile(w, r, t)
		return
	}
	if strings.HasSuffix(r.PathValue("path"), "/answer") {
		h.handleAnswer(w, r, t)
		return
	}
	if strings.HasSuffix(r.PathValue("path"), "/mail") {
		h.handleMail(w, r, t)
		return
	}
	if strings.HasSuffix(r.PathValue("path"), "/later") {
		h.handleLater(w, r, t)
		return
	}
	if strings.HasSuffix(r.PathValue("path"), "/alias") {
		h.handleAlias(w, r, t)
		return
	}
	if strings.HasSuffix(r.PathValue("path"), "/shares") {
		h.handleShareCreate(w, r, t)
		return
	}
	h.handleInput(w, r, t)
}

func intParam(r *http.Request, name string, def, lo, hi int) (int, bool) {
	v := r.URL.Query()[name]
	if len(v) == 0 {
		return def, true
	}
	// A parameter given twice is a mistake or a trick; neither gets a guess.
	if len(v) > 1 {
		return 0, false
	}
	n, err := strconv.Atoi(v[0])
	return n, err == nil && n >= lo && n <= hi
}

// charsetParam reads the text-mode charset, UTF-8 when absent; a repeated
// or unknown value is refused.
func charsetParam(r *http.Request) (string, bool) {
	v := r.URL.Query()["charset"]
	if len(v) == 0 {
		return text.UTF8, true
	}
	if len(v) > 1 || !text.Charset(v[0]) {
		return "", false
	}
	return v[0], true
}

func (h *Hub) handleRead(w http.ResponseWriter, r *http.Request, t Principal) {
	if path, ok := strings.CutSuffix(r.PathValue("path"), "/files"); ok {
		h.handleFilesProbe(w, r, t, path)
		return
	}
	if path, ok := strings.CutSuffix(r.PathValue("path"), "/preview"); ok {
		h.handlePreview(w, r, t, path)
		return
	}
	if path, ok := strings.CutSuffix(r.PathValue("path"), "/dir"); ok {
		h.handleListing(w, r, t, path)
		return
	}
	if path, ok := strings.CutSuffix(r.PathValue("path"), "/git/diff"); ok {
		h.handleDiff(w, r, t, path)
		return
	}
	if path, ok := strings.CutSuffix(r.PathValue("path"), "/git"); ok {
		h.handleChanges(w, r, t, path)
		return
	}
	if path, ok := strings.CutSuffix(r.PathValue("path"), "/mail"); ok {
		h.handleMailbox(w, r, t, path)
		return
	}
	if path, ok := strings.CutSuffix(r.PathValue("path"), "/last"); ok {
		h.handleLast(w, r, t, path)
		return
	}
	if i := strings.LastIndex(r.PathValue("path"), "/files/"); i >= 0 {
		h.handleFileRead(w, r, t, r.PathValue("path")[:i], r.PathValue("path")[i+len("/files/"):])
		return
	}
	lines, ok1 := intParam(r, "lines", 100, 1, wire.MaxLines)
	_, ok2 := intParam(r, "width", 80, 8, 400)
	ansi := r.URL.Query().Get("ansi") == "1"
	_, ok3 := charsetParam(r)
	if !ok1 || !ok2 || !ok3 {
		fail(w, http.StatusBadRequest, "bad_parameter")
		return
	}
	a, p, status := h.locate(r.Context(), t, r.PathValue("host"), r.PathValue("path"))
	if status == http.StatusServiceUnavailable {
		fail(w, status, "host_offline")
		return
	}
	if status != 0 {
		fail(w, status, "not_found")
		return
	}
	resp, err := a.read(r.Context(), wire.Request{Op: wire.OpRead, Actor: t.ID, Pane: p.PaneID, Lines: lines, ANSI: ansi && !wantsText(r), Wrapped: !wantsText(r)})
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "host_offline")
		return
	}
	if resp.Error != "" {
		a.forget()
		status, code := statusFor(resp.Error)
		fail(w, status, code)
		return
	}
	h.writeScreen(w, r, t, r.PathValue("host"), p, resp)
}

// writeScreen answers a pane's screen as a read does: the body in the
// mode asked, the ETag, and the pane that answered.
func (h *Hub) writeScreen(w http.ResponseWriter, r *http.Request, t Principal, host string, p tmux.Pane, resp wire.Response) {
	var body []byte
	contentType := "application/json"
	if wantsText(r) {
		// Checked by the caller before it asked the agent.
		lines, _ := intParam(r, "lines", 100, 1, wire.MaxLines)
		width, _ := intParam(r, "width", 80, 8, 400)
		charset, _ := charsetParam(r)
		contentType = text.ContentType(charset)
		rows := text.Wrap(text.Fold(resp.Content, charset), width, lines)
		body = text.Encode(strings.Join(rows, "\n")+"\n", charset)
	} else {
		vs := []PaneView{view(host, t, p)}
		h.withTalk(r.Context(), t, vs)
		h.withShared(t, vs)
		body, _ = json.Marshal(map[string]any{"pane": vs[0], "content": resp.Content, "trimmed": resp.Trimmed})
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	w.Header().Set("ETag", etag)
	// Which pane answered: an address is a position, and the host renumbers panes when
	// one closes, so a client that knows its pane by id checks each read is its own. Set
	// before the ETag check, so a 304 says it too and a renumber shows on the next poll.
	if paneID.MatchString(p.PaneID) {
		w.Header().Set("Muxway-Pane", p.PaneID)
	}
	// An input's answer is never "not modified": the keys just landed.
	if r.Method == http.MethodGet && r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Write(body)
}

func (h *Hub) handleInput(w http.ResponseWriter, r *http.Request, t Principal) {
	path, ok := strings.CutSuffix(r.PathValue("path"), "/input")
	if !ok {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	var in struct {
		Text  *string     `json:"text"`
		Key   string      `json:"key"`
		Count *int        `json:"count"`
		Mouse *wire.Mouse `json:"mouse"`
		// From: the pane the sender runs in; a click is never from a pane.
		From *origin `json:"from"`
		// Client: the sender's own label, the same one it sends with a
		// resize. Input is a command, and a command takes the pane's
		// window back to the size this client is showing it at, so the
		// host has to know which client typed.
		Client string `json:"client,omitempty"`
		// Brief: the answer to this text will be read on a small
		// screen. A wish, and one boolean: the words of the hint are
		// the host's own.
		Brief *bool `json:"brief"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "too_large")
			return
		}
		fail(w, http.StatusBadRequest, "bad_json")
		return
	}
	if _, err := dec.Token(); err != io.EOF {
		fail(w, http.StatusBadRequest, "bad_json")
		return
	}
	// A count goes with a key only, 1 to 50; absent, the key goes once.
	count := 0
	if in.Count != nil {
		count = *in.Count
	}
	switch {
	case in.Text != nil && in.Key == "" && in.Mouse == nil && in.Count == nil:
		if !wire.ValidText(*in.Text) {
			fail(w, http.StatusBadRequest, "bad_input")
			return
		}
	case in.Text == nil && in.Key != "" && in.Mouse == nil && count >= 0 && count <= wire.MaxKeyCount:
		if _, known := tmux.KeyName(in.Key); !known || (in.Count != nil && count < 1) {
			fail(w, http.StatusBadRequest, "bad_input")
			return
		}
	case in.Text == nil && in.Key == "" && in.Mouse != nil && in.Count == nil:
		if _, known := wire.Buttons[in.Mouse.Button]; !known || in.Mouse.X < 1 || in.Mouse.Y < 1 {
			fail(w, http.StatusBadRequest, "bad_input")
			return
		}
	default:
		fail(w, http.StatusBadRequest, "bad_input")
		return
	}
	if in.From != nil && in.Mouse != nil {
		fail(w, http.StatusBadRequest, "bad_input")
		return
	}
	// A brief answer is wished for with a text, never with a key or a click.
	if in.Brief != nil && in.Text == nil {
		fail(w, http.StatusBadRequest, "bad_input")
		return
	}
	brief := in.Brief != nil && *in.Brief
	// With read=1 the answer carries the screen, as a read of the pane
	// with these parameters would give it; a bad one is refused before
	// anything is typed.
	read := r.URL.Query().Get("read") == "1"
	lines, ok := intParam(r, "lines", 100, 1, wire.MaxLines)
	ansi := r.URL.Query().Get("ansi") == "1"
	if read {
		// Text mode takes width and charset too, as a read does.
		_, ok2 := intParam(r, "width", 80, 8, 400)
		_, ok3 := charsetParam(r)
		if !ok || (wantsText(r) && (!ok2 || !ok3)) {
			fail(w, http.StatusBadRequest, "bad_parameter")
			return
		}
	}
	host := r.PathValue("host")
	a, p, status := h.locate(r.Context(), t, host, path)
	if status == http.StatusServiceUnavailable {
		fail(w, status, "host_offline")
		return
	}
	if status != 0 {
		fail(w, status, "not_found")
		return
	}
	if !t.canWrite(host, p) || p.Mode != tmux.ModeWrite {
		fail(w, http.StatusForbidden, "read_only")
		return
	}
	if in.Mouse != nil && !wire.ValidMouse(in.Mouse, p.Width, p.Height) {
		h.log.Info("audit input", "token", t.ID, "method", t.Method, "host", host, "pane", p.PaneID,
			"mouse", in.Mouse.Button, "x", in.Mouse.X, "y", in.Mouse.Y, "result", "bad_input")
		fail(w, http.StatusBadRequest, "bad_input")
		return
	}
	var from tmux.Pane
	if in.From != nil {
		var status int
		var code string
		if from, status, code = h.origin(r.Context(), t, in.From); status != 0 {
			h.log.Info("audit input", "token", t.ID, "method", t.Method, "host", host, "pane", p.PaneID,
				"from", in.From.Host+"/"+in.From.PaneID, "result", "bad_origin")
			fail(w, status, code)
			return
		}
	}
	if in.Client != "" && !wire.ValidClient(in.Client) {
		fail(w, http.StatusBadRequest, "bad_parameter")
		return
	}
	client := in.Client
	if client == "" {
		if c := clientType(r); c != "unknown" {
			client = c
		}
	}
	req := wire.Request{Op: wire.OpInput, Actor: t.ID, ActorName: t.Name, Client: client, Pane: p.PaneID, Text: in.Text, Key: in.Key, Count: count, Mouse: in.Mouse, Brief: brief}
	// The screen goes back only to a token that may read the pane: a
	// write grant alone gets 204, as without read.
	if read && t.canRead(host, p) {
		req.Read, req.Lines, req.ANSI, req.Wrapped = true, lines, ansi && !wantsText(r), !wantsText(r)
	}
	if in.From != nil {
		req.From = in.From.Host + "/" + from.PaneID
	}
	resp, err := a.request(r.Context(), req)
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "host_offline")
		return
	}
	attrs := []any{"token", t.ID, "method", t.Method, "host", host, "pane", p.PaneID}
	if req.From != "" {
		attrs = append(attrs, "from", req.From)
	}
	switch {
	case in.Text != nil:
		attrs = append(attrs, "text_bytes", len(*in.Text))
		if brief {
			attrs = append(attrs, "brief", true)
		}
	case in.Mouse != nil:
		attrs = append(attrs, "mouse", in.Mouse.Button)
	case count > 1:
		attrs = append(attrs, "key", in.Key, "count", count)
	default:
		attrs = append(attrs, "key", in.Key)
	}
	if resp.Error != "" {
		a.forget()
		h.log.Info("audit input", append(attrs, "result", resp.Error)...)
		status, code := statusFor(resp.Error)
		fail(w, status, code)
		return
	}
	h.log.Info("audit input", append(attrs, "result", "ok")...)
	a.forget()
	if in.From != nil {
		switch {
		case in.Text != nil:
			h.said(t, in.From, from, host, p, "text", *in.Text, len(*in.Text))
		default:
			key := in.Key
			if count > 1 {
				key = fmt.Sprintf("%s ×%d", in.Key, count)
			}
			h.said(t, in.From, from, host, p, "key", key, 0)
		}
	}
	if resp.Read {
		h.writeScreen(w, r, t, host, p, resp)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- agents and pairing -------------------------------------------------------

func (h *Hub) handleAgent(w http.ResponseWriter, r *http.Request) {
	addr := h.clientAddr(r)
	if h.limits.isLocked(addr) {
		fail(w, http.StatusTooManyRequests, "locked_out")
		return
	}
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	c.SetReadLimit(wire.MaxFileMessage)
	hctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	host, sess, err := secure.HubHandshake(hctx, wire.WS{C: c}, h.key, h.store.agentKey)
	cancel()
	if err != nil {
		h.limits.fail(addr)
		h.log.Warn("agent handshake failed", "addr", addr)
		c.Close(websocket.StatusPolicyViolation, "")
		return
	}
	ctx, stop := context.WithCancel(r.Context())
	defer stop()
	a := &agentConn{host: host, addr: addr, since: time.Now(), sess: sess, cancel: stop, pending: map[uint64]chan wire.Response{}}
	h.attach(a)
	h.log.Info("agent connected", "host", host, "addr", addr)
	err = h.readLoop(ctx, a)
	h.detach(a)
	h.log.Info("agent disconnected", "host", host, "err", err)
}

func (h *Hub) handlePair(w http.ResponseWriter, r *http.Request) {
	addr := h.clientAddr(r)
	if h.limits.isLocked(addr) {
		fail(w, http.StatusTooManyRequests, "locked_out")
		return
	}
	var in struct {
		CodeID   string `json:"code_id"`
		Host     string `json:"host"`
		AgentKey string `json:"agent_key"`
		Proof    string `json:"proof"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "bad_json")
		return
	}
	pub, err := secure.DecodePublic(in.AgentKey)
	h.mu.Lock()
	code := h.codes[in.CodeID]
	valid := code != nil && time.Now().Before(code.expires) && err == nil && code.host == in.Host &&
		secure.CheckPairProof(code.secret, in.Host, pub, in.Proof)
	if code != nil && !valid {
		code.attempts++
		if code.attempts >= pairAttempts || time.Now().After(code.expires) {
			delete(h.codes, in.CodeID)
		}
	}
	if valid {
		delete(h.codes, in.CodeID)
	}
	h.mu.Unlock()
	if !valid {
		h.limits.fail(addr)
		h.log.Warn("pairing refused", "addr", addr)
		fail(w, http.StatusUnauthorized, "invalid_code")
		return
	}
	if err := h.store.addAgent(in.Host, pub); err != nil {
		fail(w, http.StatusInternalServerError, "store_failed")
		return
	}
	h.log.Info("agent paired", "host", in.Host, "addr", addr)
	reply(w, map[string]string{"sig": secure.SignPaired(h.key, in.Host, pub)})
}
