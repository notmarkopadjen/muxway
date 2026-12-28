package hub

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/notmarkopadjen/muxway/internal/secure"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

// The authorisation server for /mcp: the least of OAuth 2.1 that MCP asks
// of a remote server. An assistant registers itself (RFC 7591), sends its
// user's browser to /oauth/authorize, and trades the code it gets back
// for a token at /oauth/token. Clients are public: there is no client
// secret, and PKCE with S256 is required. The consent in the middle is a
// person's, signed in through the hub's identity provider, picking which
// of their own read patterns the assistant gets. What comes out is a
// token of the hub's own (state.go, kindMCP): read-only, for that person,
// for thirty days, good at /mcp alone.

// How long each step lives. Variables so a test can let one run out.
var (
	pendingTTL = 10 * time.Minute
	codeTTL    = 60 * time.Second
	// A year, for a token that reads and for one that writes: decided by
	// the owner on 2026-12-28, so as not to connect again every month.
	mcpTokenTTL = 365 * 24 * time.Hour
	// unusedClientTTL is how long a registration that never finished an
	// authorisation is kept.
	unusedClientTTL = 24 * time.Hour
)

const (
	oauthBody     = 4 << 10
	maxClients    = 50
	maxPending    = 200
	maxRedirects  = 5
	clientNameMax = 64
	registerRate  = 5.0 / 3600 // registrations per second an address: five an hour
	registerBurst = 5
	authorizeRate = 1.0 // authorisations begun per second an address
	authorizeBurs = 10
)

// OAuthClient is a registered assistant.
type OAuthClient struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Redirects []string  `json:"redirect_uris"`
	Created   time.Time `json:"created"`
	// Used is when it last got a token; zero for one that never did.
	Used time.Time `json:"used,omitempty"`
}

// pending is an authorisation asked for and not yet consented to.
type pending struct {
	client    string
	redirect  string
	challenge string
	state     string
	expires   time.Time
}

// grant is a code handed out: what it stands for, and after its use the
// token it gave, so a second use can take that token back.
type grant struct {
	client    string
	redirect  string
	challenge string
	user      string
	read      []string
	write     []string
	expires   time.Time
	token     string
}

type oauthState struct {
	mu      sync.Mutex
	pending map[string]*pending
	grants  map[string]*grant // by the code's hash
}

func newOAuthState() *oauthState {
	return &oauthState{pending: map[string]*pending{}, grants: map[string]*grant{}}
}

// sweep drops what ran out. A used code is kept for as long as a request
// lives, so its replay is still known as one.
func (o *oauthState) sweep(now time.Time) {
	for id, p := range o.pending {
		if now.After(p.expires) {
			delete(o.pending, id)
		}
	}
	for id, g := range o.grants {
		if now.After(g.expires.Add(pendingTTL)) {
			delete(o.grants, id)
		}
	}
}

func (st *Store) oauthClient(id string) (OAuthClient, bool) {
	st.mu.RLock()
	defer st.mu.RUnlock()
	for _, c := range st.s.OAuthClients {
		if subtle.ConstantTimeCompare([]byte(c.ID), []byte(id)) == 1 {
			return c, true
		}
	}
	return OAuthClient{}, false
}

// addOAuthClient keeps a registration, making room first among those that
// never finished an authorisation and are older than a day.
func (st *Store) addOAuthClient(c OAuthClient) (bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	kept := st.s.OAuthClients[:0]
	for _, old := range st.s.OAuthClients {
		if old.Used.IsZero() && c.Created.Sub(old.Created) > unusedClientTTL {
			continue
		}
		kept = append(kept, old)
	}
	st.s.OAuthClients = kept
	if len(st.s.OAuthClients) >= maxClients {
		return false, st.save()
	}
	st.s.OAuthClients = append(st.s.OAuthClients, c)
	return true, st.save()
}

func (st *Store) touchOAuthClient(id string, at time.Time) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i := range st.s.OAuthClients {
		if st.s.OAuthClients[i].ID == id {
			st.s.OAuthClients[i].Used = at
			st.save()
			return
		}
	}
}

func (h *Hub) handleResourceMetadata(w http.ResponseWriter, r *http.Request) {
	reply(w, map[string]any{
		"resource":                 h.mcpResource(),
		"authorization_servers":    []string{h.cfg.PublicURL},
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "muxway",
	})
}

func (h *Hub) handleServerMetadata(w http.ResponseWriter, r *http.Request) {
	reply(w, map[string]any{
		"issuer":                                h.cfg.PublicURL,
		"authorization_endpoint":                h.cfg.PublicURL + "/oauth/authorize",
		"token_endpoint":                        h.cfg.PublicURL + "/oauth/token",
		"registration_endpoint":                 h.cfg.PublicURL + "/oauth/register",
		"response_types_supported":              []string{"code"},
		"response_modes_supported":              []string{"query"},
		"grant_types_supported":                 []string{"authorization_code"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none"},
	})
}

// oauthFail answers as OAuth names its errors.
func oauthFail(w http.ResponseWriter, status int, code string) { fail(w, status, code) }

// redirectAllowed says a redirect address is one an assistant may be sent
// back to: https, a host on the owner's list, nothing a browser would
// read as another place.
func (h *Hub) redirectAllowed(s string) bool {
	if len(s) > 512 {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || strings.Contains(s, "#") || u.Opaque != "" || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, allowed := range h.cfg.MCPRedirectHosts {
		if host == allowed {
			return true
		}
	}
	return false
}

// clientName makes a name fit to be shown: no control characters, one
// line, cut to its length.
func clientName(s string) string {
	s = strings.Join(strings.Fields(wire.CleanText(s)), " ")
	if r := []rune(s); len(r) > clientNameMax {
		s = string(r[:clientNameMax])
	}
	if s == "" {
		s = "unnamed client"
	}
	return s
}

func (h *Hub) handleOAuthRegister(w http.ResponseWriter, r *http.Request) {
	addr := h.clientAddr(r)
	if h.limits.isLocked(addr) {
		fail(w, http.StatusTooManyRequests, "locked_out")
		return
	}
	if !h.limits.allowNamed("oauth-register:"+addr, registerRate, registerBurst) {
		fail(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	var in struct {
		Name      string   `json:"client_name"`
		Redirects []string `json:"redirect_uris"`
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, oauthBody))
	if err != nil {
		oauthFail(w, http.StatusRequestEntityTooLarge, "invalid_client_metadata")
		return
	}
	// A registration carries fields the hub has no use for (grant types,
	// scopes, a logo): they are read past, never kept.
	if json.Unmarshal(raw, &in) != nil {
		oauthFail(w, http.StatusBadRequest, "invalid_client_metadata")
		return
	}
	if len(in.Redirects) == 0 || len(in.Redirects) > maxRedirects {
		oauthFail(w, http.StatusBadRequest, "invalid_redirect_uri")
		return
	}
	for _, u := range in.Redirects {
		if !h.redirectAllowed(u) {
			oauthFail(w, http.StatusBadRequest, "invalid_redirect_uri")
			return
		}
	}
	now := time.Now().UTC()
	c := OAuthClient{ID: "mxc_" + secure.Random(16), Name: clientName(in.Name), Redirects: in.Redirects, Created: now}
	ok, err := h.store.addOAuthClient(c)
	if err != nil {
		fail(w, http.StatusInternalServerError, "internal")
		return
	}
	if !ok {
		h.log.Warn("registration refused, the hub holds its most clients", "addr", addr)
		fail(w, http.StatusTooManyRequests, "too_many_clients")
		return
	}
	h.log.Info("oauth client registered", "client", c.ID, "name", c.Name, "addr", addr)
	created(w, map[string]any{
		"client_id":                  c.ID,
		"client_id_issued_at":        now.Unix(),
		"client_name":                c.Name,
		"redirect_uris":              c.Redirects,
		"grant_types":                []string{"authorization_code"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}

var challengeShape = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

// handleOAuthAuthorize takes the assistant's request as its user's
// browser brings it. Anything wrong with it is said here, on the hub: a
// browser is sent on only to the hub's own consent page, and from there
// only to a redirect address that was registered.
func (h *Hub) handleOAuthAuthorize(w http.ResponseWriter, r *http.Request) {
	addr := h.clientAddr(r)
	if h.limits.isLocked(addr) {
		fail(w, http.StatusTooManyRequests, "locked_out")
		return
	}
	if !h.limits.allowNamed("oauth-authorize:"+addr, authorizeRate, authorizeBurs) {
		fail(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	q := r.URL.Query()
	c, ok := h.store.oauthClient(q.Get("client_id"))
	if !ok {
		oauthFail(w, http.StatusBadRequest, "invalid_client")
		return
	}
	redirect := q.Get("redirect_uri")
	known := false
	for _, u := range c.Redirects {
		known = known || u == redirect
	}
	if !known || !h.redirectAllowed(redirect) {
		oauthFail(w, http.StatusBadRequest, "invalid_redirect_uri")
		return
	}
	switch {
	case q.Get("response_type") != "code":
		oauthFail(w, http.StatusBadRequest, "unsupported_response_type")
		return
	case q.Get("code_challenge_method") != "S256" || !challengeShape.MatchString(q.Get("code_challenge")):
		oauthFail(w, http.StatusBadRequest, "invalid_request")
		return
	case q.Get("resource") != h.mcpResource():
		oauthFail(w, http.StatusBadRequest, "invalid_target")
		return
	case len(q.Get("state")) > 512:
		oauthFail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	now := time.Now()
	id := secure.Random(32)
	h.oauth.mu.Lock()
	h.oauth.sweep(now)
	full := len(h.oauth.pending) >= maxPending
	if !full {
		h.oauth.pending[id] = &pending{client: c.ID, redirect: redirect, challenge: q.Get("code_challenge"), state: q.Get("state"), expires: now.Add(pendingTTL)}
	}
	h.oauth.mu.Unlock()
	if full {
		fail(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	// The browser came from the assistant's site, so it holds back the
	// session cookie on this navigation. The consent page is the hub's
	// own: what it asks from there is same-site and carries it.
	http.Redirect(w, r, "/connect/"+id, http.StatusFound)
}

// consenter is the person a consent may come from: one who signed in
// through a provider. A token, pasted or presented, is not a person.
func (h *Hub) consenter(p Principal) (User, bool) {
	if p.Method == "token" || p.Owner == "" {
		return User{}, false
	}
	return h.store.userByID(p.Owner)
}

func (h *Hub) pendingFor(id string) (pending, bool) {
	h.oauth.mu.Lock()
	defer h.oauth.mu.Unlock()
	h.oauth.sweep(time.Now())
	p, ok := h.oauth.pending[id]
	if !ok {
		return pending{}, false
	}
	return *p, true
}

// handleOAuthPending tells the consent page who asks and what there is to
// give: the person's own read patterns.
func (h *Hub) handleOAuthPending(w http.ResponseWriter, r *http.Request, p Principal) {
	u, ok := h.consenter(p)
	if !ok {
		fail(w, http.StatusForbidden, "users_only")
		return
	}
	pend, ok := h.pendingFor(r.URL.Query().Get("id"))
	if !ok {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	c, ok := h.store.oauthClient(pend.client)
	if !ok {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	host := ""
	if ru, err := url.Parse(pend.redirect); err == nil {
		host = ru.Hostname()
	}
	// What may be typed into is offered only where the hub lets this door
	// write at all.
	var write []string
	if h.cfg.MCPWrite {
		write = u.Write
	}
	reply(w, map[string]any{
		"client_name":   c.Name,
		"redirect_host": host,
		"read":          nonNil(u.Read),
		"write":         nonNil(write),
		"may_write":     h.cfg.MCPWrite,
		"days":          int(mcpTokenTTL / (24 * time.Hour)),
		"expires":       pend.expires.Unix(),
	})
}

// handleOAuthConsent is the person's answer. Allowed, it makes a code and
// says where the browser goes with it; denied, where it goes without.
func (h *Hub) handleOAuthConsent(w http.ResponseWriter, r *http.Request, p Principal) {
	// The page's own call: a cookie and the header a page elsewhere cannot
	// add. A bearer token has no say here.
	if _, bearer := presentedToken(r); bearer {
		fail(w, http.StatusForbidden, "users_only")
		return
	}
	u, ok := h.consenter(p)
	if !ok {
		fail(w, http.StatusForbidden, "users_only")
		return
	}
	var in struct {
		ID    string   `json:"id"`
		Allow bool     `json:"allow"`
		Read  []string `json:"read"`
		Write []string `json:"write"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, oauthBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "bad_json")
		return
	}
	if in.Allow && (len(in.Read) == 0 || len(in.Read) > len(u.Read) || !subset(in.Read, u.Read)) {
		fail(w, http.StatusForbidden, "forbidden")
		return
	}
	// A pane to type into is one of the person's own, and only on a hub
	// that lets this door write.
	if in.Allow && len(in.Write) > 0 && (!h.cfg.MCPWrite || len(in.Write) > len(u.Write) || !subset(in.Write, u.Write)) {
		fail(w, http.StatusForbidden, "forbidden")
		return
	}
	// One answer a request: it is gone whatever the answer was.
	h.oauth.mu.Lock()
	h.oauth.sweep(time.Now())
	pend, ok := h.oauth.pending[in.ID]
	delete(h.oauth.pending, in.ID)
	h.oauth.mu.Unlock()
	if !ok {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	back, err := url.Parse(pend.redirect)
	if err != nil {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	q := back.Query()
	if pend.state != "" {
		q.Set("state", pend.state)
	}
	if !in.Allow {
		q.Set("error", "access_denied")
		back.RawQuery = q.Encode()
		h.log.Info("authorisation denied", "user", u.ID, "client", pend.client)
		reply(w, map[string]string{"redirect": back.String()})
		return
	}
	code := secure.Random(32)
	h.oauth.mu.Lock()
	h.oauth.grants[hashToken(code)] = &grant{client: pend.client, redirect: pend.redirect, challenge: pend.challenge,
		user: u.ID, read: append([]string{}, in.Read...), write: append([]string(nil), in.Write...), expires: time.Now().Add(codeTTL)}
	h.oauth.mu.Unlock()
	q.Set("code", code)
	back.RawQuery = q.Encode()
	h.log.Info("authorisation allowed", "user", u.ID, "client", pend.client, "patterns", len(in.Read), "write", len(in.Write))
	reply(w, map[string]string{"redirect": back.String()})
}

// handleOAuthToken trades a code for the token. Whatever is wrong, the
// answer is the same word, and the address is counted as one that failed
// to sign in.
func (h *Hub) handleOAuthToken(w http.ResponseWriter, r *http.Request) {
	addr := h.clientAddr(r)
	if h.limits.isLocked(addr) {
		fail(w, http.StatusTooManyRequests, "locked_out")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, oauthBody)
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") || r.ParseForm() != nil {
		oauthFail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	f := r.PostForm
	if f.Get("grant_type") != "authorization_code" {
		oauthFail(w, http.StatusBadRequest, "unsupported_grant_type")
		return
	}
	if res := f.Get("resource"); res != "" && res != h.mcpResource() {
		oauthFail(w, http.StatusBadRequest, "invalid_target")
		return
	}
	refuse := func(why string, more ...any) {
		h.limits.fail(addr)
		h.log.Warn("token refused", append([]any{"addr", addr, "reason", why}, more...)...)
		oauthFail(w, http.StatusBadRequest, "invalid_grant")
	}
	key := hashToken(f.Get("code"))
	now := time.Now()
	h.oauth.mu.Lock()
	h.oauth.sweep(now)
	g, ok := h.oauth.grants[key]
	var was grant
	replay := false
	if ok {
		was = *g
		replay = g.token != ""
		if !replay {
			// Spent now, whatever the checks below say: a code is tried once.
			g.token = "-"
		}
	}
	h.oauth.mu.Unlock()
	if !ok {
		refuse("unknown code")
		return
	}
	if replay {
		// The code was used before: whoever holds what it gave may not be
		// who it was meant for.
		if was.token != "-" {
			if err := h.dropToken(was.token, "code replay"); err == nil {
				h.log.Warn("token revoked, its code was used twice", "token", was.token, "client", was.client)
			}
		}
		refuse("code used twice", "client", was.client)
		return
	}
	sum := sha256.Sum256([]byte(f.Get("code_verifier")))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	switch {
	case now.After(was.expires):
		refuse("code ran out", "client", was.client)
		return
	case subtle.ConstantTimeCompare([]byte(f.Get("client_id")), []byte(was.client)) != 1:
		refuse("another client's code", "client", was.client)
		return
	case f.Get("redirect_uri") != was.redirect:
		refuse("another redirect address", "client", was.client)
		return
	case subtle.ConstantTimeCompare([]byte(challenge), []byte(was.challenge)) != 1:
		refuse("wrong verifier", "client", was.client)
		return
	}
	c, ok := h.store.oauthClient(was.client)
	u, uok := h.store.userByID(was.user)
	if !ok || !uok || !subset(was.read, u.Read) || !subset(was.write, u.Write) || (len(was.write) > 0 && !h.cfg.MCPWrite) {
		refuse("the consent no longer stands", "client", was.client)
		return
	}
	secret, t, err := h.store.createMCPToken("mcp: "+c.Name, was.read, was.write, u.ID, c.ID, mcpTokenTTL)
	if err != nil {
		fail(w, http.StatusInternalServerError, "internal")
		return
	}
	h.oauth.mu.Lock()
	if g, ok := h.oauth.grants[key]; ok {
		g.token = t.ID
	}
	h.oauth.mu.Unlock()
	h.store.touchOAuthClient(c.ID, now.UTC())
	h.log.Info("token created", "token", t.ID, "name", t.Name, "user", u.ID, "client", c.ID, "write", len(t.Write), "expires", t.Expires.Format(time.RFC3339), "by", "oauth")
	w.Header().Set("Pragma", "no-cache")
	reply(w, map[string]any{
		"access_token": secret,
		"token_type":   "Bearer",
		"expires_in":   int(time.Until(t.Expires).Seconds()),
	})
}
