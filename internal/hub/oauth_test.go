package hub

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// What the end-to-end suite cannot wait for or count up to: a code and a
// token running out, a person's patterns narrowed under a token, the cap
// on registered clients, the table of redirect addresses.

const testRedirect = "https://client.example.com/callback"

type oauthRig struct {
	t      *testing.T
	h      *Hub
	srv    http.Handler
	cookie string
	user   User
	client string
}

func newOAuthRig(t *testing.T) *oauthRig {
	t.Helper()
	dir := t.TempDir()
	os.Chmod(dir, 0o700)
	h, err := New(Config{Dir: dir, PublicURL: "https://hub.example.com", MCP: true, MCPRedirectHosts: []string{"client.example.com"}},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	u, err := h.store.createUser("alice@example.com", "", []string{"alice-laptop/work/0.0", "alice-laptop/work/0.1"}, nil, false, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	r := &oauthRig{t: t, h: h, srv: h.routes(), user: u}
	r.cookie = h.sessions.create("user", u.ID, "oidc", "test", "192.0.2.10").id
	out := r.do("POST", "/oauth/register", `{"client_name":"example-assistant","redirect_uris":["`+testRedirect+`"]}`, "Content-Type", "application/json")
	var reg struct {
		ID string `json:"client_id"`
	}
	json.Unmarshal(out.Body.Bytes(), &reg)
	r.client = reg.ID
	return r
}

func (r *oauthRig) do(method, path, body string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = "192.0.2.10:4000"
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	r.srv.ServeHTTP(w, req)
	return w
}

// code walks to a code for the patterns picked.
func (r *oauthRig) code(verifier string, read ...string) string {
	r.t.Helper()
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{"response_type": {"code"}, "client_id": {r.client}, "redirect_uri": {testRedirect},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}, "resource": {"https://hub.example.com/mcp"}}
	w := r.do("GET", "/oauth/authorize?"+q.Encode(), "")
	id := strings.TrimPrefix(w.Header().Get("Location"), "/connect/")
	if w.Code != http.StatusFound || id == "" {
		r.t.Fatalf("authorize: %d %s", w.Code, w.Body)
	}
	raw, _ := json.Marshal(map[string]any{"id": id, "allow": true, "read": read})
	w = r.do("POST", "/oauth/consent", string(raw), "Cookie", sessionCookie+"="+r.cookie, clientHeader, "test")
	var out struct {
		Redirect string `json:"redirect"`
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	u, _ := url.Parse(out.Redirect)
	if w.Code != http.StatusOK || u == nil || u.Query().Get("code") == "" {
		r.t.Fatalf("consent: %d %s", w.Code, w.Body)
	}
	return u.Query().Get("code")
}

func (r *oauthRig) exchange(code, verifier string) *httptest.ResponseRecorder {
	f := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier}, "client_id": {r.client}, "redirect_uri": {testRedirect}}
	return r.do("POST", "/oauth/token", f.Encode(), "Content-Type", "application/x-www-form-urlencoded")
}

func (r *oauthRig) token(read ...string) string {
	r.t.Helper()
	v := strings.Repeat("v", 43)
	w := r.exchange(r.code(v, read...), v)
	var out struct {
		Token string `json:"access_token"`
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != http.StatusOK || out.Token == "" {
		r.t.Fatalf("token: %d %s", w.Code, w.Body)
	}
	return out.Token
}

func (r *oauthRig) ping(token string) int {
	return r.do("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"ping"}`, "Authorization", "Bearer "+token).Code
}

func TestACodeRunsOut(t *testing.T) {
	defer func(d time.Duration) { codeTTL = d }(codeTTL)
	codeTTL = -time.Second
	r := newOAuthRig(t)
	v := strings.Repeat("v", 43)
	w := r.exchange(r.code(v, "alice-laptop/work/0.0"), v)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "invalid_grant") {
		t.Fatalf("a code past its time: %d %s", w.Code, w.Body)
	}
	if len(r.h.store.tokens()) != 0 {
		t.Fatal("a token was minted for a code past its time")
	}
}

func TestAPendingRequestRunsOut(t *testing.T) {
	r := newOAuthRig(t)
	r.h.oauth.pending["old"] = &pending{client: r.client, redirect: testRedirect, expires: time.Now().Add(-time.Second)}
	w := r.do("POST", "/oauth/consent", `{"id":"old","allow":true,"read":["alice-laptop/work/0.0"]}`, "Cookie", sessionCookie+"="+r.cookie, clientHeader, "test")
	if w.Code != http.StatusNotFound {
		t.Fatalf("a request past its time: %d %s", w.Code, w.Body)
	}
}

func TestAnMCPTokenEndsWithItsTimeAndItsConsent(t *testing.T) {
	r := newOAuthRig(t)
	tok := r.token("alice-laptop/work/0.0", "alice-laptop/work/0.1")
	if got := r.ping(tok); got != http.StatusOK {
		t.Fatalf("a fresh token: %d", got)
	}
	held := r.h.store.tokens()[0]
	if held.Kind != kindMCP || held.User != r.user.ID || len(held.Write) != 0 || held.Admin || held.Client != r.client ||
		held.Expires.Sub(held.Created) != mcpTokenTTL || held.Name != "mcp: example-assistant" {
		t.Fatalf("the token as kept: %+v", held)
	}

	// The person's patterns narrowed under the token.
	r.h.store.mu.Lock()
	r.h.store.s.Users[0].Read = []string{"alice-laptop/work/0.0"}
	r.h.store.mu.Unlock()
	if got := r.ping(tok); got != http.StatusUnauthorized {
		t.Fatalf("after the person lost a pattern: %d", got)
	}
	r.h.store.mu.Lock()
	r.h.store.s.Users[0].Read = []string{"alice-laptop/work/0.0", "alice-laptop/work/0.1"}
	r.h.store.mu.Unlock()
	if got := r.ping(tok); got != http.StatusOK {
		t.Fatalf("with the patterns back: %d", got)
	}

	// The person's own time ran out.
	r.h.store.mu.Lock()
	r.h.store.s.Users[0].Expires = time.Now().Add(-time.Minute)
	r.h.store.mu.Unlock()
	if got := r.ping(tok); got != http.StatusUnauthorized {
		t.Fatalf("after the person ended: %d", got)
	}
	r.h.store.mu.Lock()
	r.h.store.s.Users[0].Expires = time.Now().Add(time.Hour)
	// The token's own time ran out.
	r.h.store.s.Tokens[0].Expires = time.Now().Add(-time.Minute)
	r.h.store.mu.Unlock()
	w := r.do("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"ping"}`, "Authorization", "Bearer "+tok)
	if w.Code != http.StatusUnauthorized || !strings.Contains(w.Header().Get("WWW-Authenticate"), "resource_metadata=") {
		t.Fatalf("an ended token: %d %v", w.Code, w.Header())
	}
}

func TestRegisteredClientsAreCapped(t *testing.T) {
	r := newOAuthRig(t)
	now := time.Now().UTC()
	for i := 1; i < maxClients; i++ {
		if ok, err := r.h.store.addOAuthClient(OAuthClient{ID: "mxc_" + strings.Repeat("a", i), Created: now}); !ok || err != nil {
			t.Fatalf("client %d: %v %v", i, ok, err)
		}
	}
	if ok, _ := r.h.store.addOAuthClient(OAuthClient{ID: "mxc_over", Created: now}); ok {
		t.Fatal("the fifty-first client was kept")
	}
	// A day on, those that never finished an authorisation make room; one that did stays.
	r.h.store.touchOAuthClient(r.client, now)
	if ok, _ := r.h.store.addOAuthClient(OAuthClient{ID: "mxc_later", Created: now.Add(unusedClientTTL + time.Minute)}); !ok {
		t.Fatal("no room was made")
	}
	if _, ok := r.h.store.oauthClient(r.client); !ok || len(r.h.store.s.OAuthClients) != 2 {
		t.Fatalf("after the sweep: %d clients, the used one kept %v", len(r.h.store.s.OAuthClients), ok)
	}
}

func TestRedirectAddresses(t *testing.T) {
	h := &Hub{cfg: Config{MCPRedirectHosts: []string{"client.example.com"}}}
	for s, want := range map[string]bool{
		"https://client.example.com/callback":                    true,
		"https://CLIENT.example.com/api/cb?x=1":                  true,
		"http://client.example.com/callback":                     false,
		"https://client.example.com.evil.example/cb":             false,
		"https://evil.example/client.example.com":                false,
		"https://client.example.com@evil.example/cb":             false,
		"https://user@client.example.com/cb":                     false,
		"https://client.example.com/cb#frag":                     false,
		"https://client.example.com:8443/cb":                     false,
		"https://sub.client.example.com/cb":                      false,
		"javascript:alert(1)":                                    false,
		"https://client.example.com/" + strings.Repeat("a", 600): false,
		"": false,
	} {
		if got := h.redirectAllowed(s); got != want {
			t.Errorf("%q: allowed %v, want %v", s, got, want)
		}
	}
}

func TestClientNamesAreMadeFitToShow(t *testing.T) {
	for in, want := range map[string]string{
		"example-assistant":         "example-assistant",
		"  two\x1b[31m\nlines\t ":   "two [31m lines",
		"":                          "unnamed client",
		strings.Repeat("é", 100):    strings.Repeat("é", clientNameMax),
		"<script>alert(1)</script>": "<script>alert(1)</script>",
	} {
		if got := clientName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestCheckMCP(t *testing.T) {
	ok := Config{MCP: true, PublicURL: "https://hub.example.com", Providers: nil, MCPRedirectHosts: []string{"claude.ai"}}
	if err := CheckMCP(ok); err == nil || !strings.Contains(err.Error(), "provider") {
		t.Fatalf("no provider: %v", err)
	}
	if err := CheckMCP(Config{MCP: true, PublicURL: "http://hub.example.com"}); err == nil || !strings.Contains(err.Error(), "public-url") {
		t.Fatalf("plain http: %v", err)
	}
	if err := CheckMCP(Config{}); err != nil {
		t.Fatalf("off: %v", err)
	}
}
