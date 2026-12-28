//go:build e2e

package e2e

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/notmarkopadjen/muxway/internal/auth/authtest"
)

// The hub as a remote MCP server (docs/features/remote-mcp.md): the
// reading tools at /mcp for an assistant that got its token through the
// hub's authorisation pages. The assistant here is a script; its redirect
// address is on a host nothing answers at, since only the browser would go
// there.

const (
	mcpRedirect = "https://client.example.com/callback"
	pane1       = host + "/work/0.1"
)

// assistant is the scripted MCP client: what it registered as and the
// verifier of the authorisation it has under way.
type assistant struct {
	e        *env
	id       string
	verifier string
}

// mcpEnv is a hub with /mcp on, a host with two exposed panes, and a user
// who may read both and write one.
func mcpEnv(t *testing.T, hubArgs ...string) (*env, *authtest.IdP, string) {
	t.Helper()
	e, idp := oidcEnv(t, append([]string{"--mcp", "--mcp-redirect-hosts", "client.example.com"}, hubArgs...)...)
	ts := newTmux(t)
	e.pairAgent(host, ts)
	ts.split("work:0.0")
	e.expose(ts, "work:0.0", "--write")
	e.expose(ts, "work:0.1")
	e.mustCLI("hub", "user", "create", "--dir", e.hubDir, "--email", idp.Account.Email,
		"--read", shell0, "--read", pane1, "--write", shell0)
	status, cookie := e.oidcSignIn(idp, nil)
	if status != http.StatusOK || cookie == "" {
		t.Fatalf("sign-in: %d", status)
	}
	return e, idp, cookie
}

func (e *env) register(body string) resp {
	return e.do("POST", "", "/oauth/register", "", body, "Content-Type", "application/json")
}

func (e *env) newAssistant(name string) *assistant {
	e.t.Helper()
	r := e.register(fmt.Sprintf(`{"client_name":%q,"redirect_uris":[%q],"grant_types":["authorization_code"],"token_endpoint_auth_method":"none"}`, name, mcpRedirect))
	expect(e.t, r, http.StatusCreated, "register")
	var out struct {
		ID string `json:"client_id"`
	}
	json.Unmarshal([]byte(r.body), &out)
	if out.ID == "" {
		e.t.Fatalf("register: no client id in %s", r.body)
	}
	return &assistant{e: e, id: out.ID}
}

func challengeOf(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// authorizeQuery is the request a browser carries to /oauth/authorize;
// change replaces or, with an empty value, removes a parameter.
func (a *assistant) authorizeQuery(change ...string) string {
	a.verifier = strings.Repeat("v", 20) + authtestRandom()
	remember(a.verifier)
	q := url.Values{"response_type": {"code"}, "client_id": {a.id}, "redirect_uri": {mcpRedirect}, "state": {"st-1"},
		"code_challenge": {challengeOf(a.verifier)}, "code_challenge_method": {"S256"}, "resource": {a.e.url() + "/mcp"}}
	for i := 0; i+1 < len(change); i += 2 {
		if change[i+1] == "" {
			q.Del(change[i])
		} else {
			q.Set(change[i], change[i+1])
		}
	}
	return "/oauth/authorize?" + q.Encode()
}

var randomCount int

func authtestRandom() string {
	randomCount++
	sum := sha256.Sum256([]byte(fmt.Sprintf("verifier-%d-%d", os.Getpid(), randomCount)))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// begin asks for an authorisation and returns the id of the consent the
// hub sends the browser to.
func (a *assistant) begin() string {
	a.e.t.Helper()
	r := a.e.noFollow("GET", a.authorizeQuery(), nil)
	loc := r.header.Get("Location")
	if r.status != http.StatusFound || !strings.HasPrefix(loc, "/connect/") {
		a.e.t.Fatalf("authorize: %d %s, to %q", r.status, r.body, loc)
	}
	return strings.TrimPrefix(loc, "/connect/")
}

func (e *env) consent(cookie, id string, allow bool, read ...string) resp {
	raw, _ := json.Marshal(map[string]any{"id": id, "allow": allow, "read": read})
	return e.withSession(cookie, "POST", "/oauth/consent", string(raw), true)
}

// codeFrom reads the code out of where the consent sends the browser.
func codeFrom(t *testing.T, r resp) string {
	t.Helper()
	expect(t, r, http.StatusOK, "consent")
	var out struct {
		Redirect string `json:"redirect"`
	}
	json.Unmarshal([]byte(r.body), &out)
	u, err := url.Parse(out.Redirect)
	if err != nil || !strings.HasPrefix(out.Redirect, mcpRedirect+"?") || u.Query().Get("state") != "st-1" || u.Query().Get("code") == "" {
		t.Fatalf("consent sends the browser to %q", out.Redirect)
	}
	remember(u.Query().Get("code"))
	return u.Query().Get("code")
}

func (a *assistant) exchange(code string, change ...string) resp {
	f := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {a.verifier}, "client_id": {a.id},
		"redirect_uri": {mcpRedirect}, "resource": {a.e.url() + "/mcp"}}
	for i := 0; i+1 < len(change); i += 2 {
		f.Set(change[i], change[i+1])
	}
	return a.e.do("POST", "", "/oauth/token", "", f.Encode(), "Content-Type", "application/x-www-form-urlencoded")
}

// consentWriting is a consent that also picks panes to type into.
func (e *env) consentWriting(cookie, id string, read, write []string) resp {
	raw, _ := json.Marshal(map[string]any{"id": id, "allow": true, "read": read, "write": write})
	return e.withSession(cookie, "POST", "/oauth/consent", string(raw), true)
}

// connect runs the whole flow and returns the token the assistant holds.
func (a *assistant) connect(cookie string, read ...string) string {
	a.e.t.Helper()
	return a.token(a.e.consent(cookie, a.begin(), true, read...))
}

// connectWriting is connect with panes to type into picked as well.
func (a *assistant) connectWriting(cookie string, read, write []string) string {
	a.e.t.Helper()
	return a.token(a.e.consentWriting(cookie, a.begin(), read, write))
}

// token trades an allowed consent for the token: a year's, to the day.
func (a *assistant) token(consent resp) string {
	a.e.t.Helper()
	code := codeFrom(a.e.t, consent)
	r := a.exchange(code)
	expect(a.e.t, r, http.StatusOK, "token")
	var out struct {
		Token   string `json:"access_token"`
		Type    string `json:"token_type"`
		Expires int    `json:"expires_in"`
	}
	json.Unmarshal([]byte(r.body), &out)
	if !strings.HasPrefix(out.Token, "mxt_") || out.Type != "Bearer" || out.Expires < 364*24*3600 || out.Expires > 365*24*3600 {
		a.e.t.Fatalf("token answer: type %q, %d s", out.Type, out.Expires)
	}
	remember(out.Token)
	return out.Token
}

type rpcAnswer struct {
	Result struct {
		Tools []struct {
			Name        string         `json:"name"`
			Title       string         `json:"title"`
			Annotations map[string]any `json:"annotations"`
		} `json:"tools"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		IsError         bool   `json:"isError"`
		ProtocolVersion string `json:"protocolVersion"`
	} `json:"result"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (a rpcAnswer) text() string {
	if len(a.Result.Content) == 0 {
		return ""
	}
	return a.Result.Content[0].Text
}

func (e *env) mcp(tok, body string, headers ...string) resp {
	return e.do("POST", tok, "/mcp", "application/json, text/event-stream", body, append([]string{"Content-Type", "application/json"}, headers...)...)
}

func (e *env) tool(tok, name, args string) rpcAnswer {
	e.t.Helper()
	if args == "" {
		args = "{}"
	}
	r := e.mcp(tok, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args), "MCP-Protocol-Version", "2025-06-18")
	expect(e.t, r, http.StatusOK, "tools/call "+name)
	var a rpcAnswer
	if err := json.Unmarshal([]byte(r.body), &a); err != nil {
		e.t.Fatalf("%s: %v in %s", name, err, r.body)
	}
	return a
}

func unauthorized(t *testing.T, e *env, r resp, what string) {
	t.Helper()
	expect(t, r, http.StatusUnauthorized, what)
	want := `Bearer resource_metadata="` + e.url() + `/.well-known/oauth-protected-resource/mcp"`
	if r.header.Get("WWW-Authenticate") != want || strings.TrimSpace(r.body) != `{"error":"unauthorized"}` {
		t.Fatalf("%s: header %q, body %s", what, r.header.Get("WWW-Authenticate"), r.body)
	}
}

const initialize = `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"example-assistant","version":"1"}}}`

// 14: without --mcp none of it is there, and --mcp says what it needs.
func TestMCP_OffByDefault(t *testing.T) {
	e, _ := oidcEnv(t)
	for _, p := range [][2]string{{"POST", "/mcp"}, {"GET", "/mcp"}, {"GET", "/.well-known/oauth-protected-resource"},
		{"GET", "/.well-known/oauth-protected-resource/mcp"}, {"GET", "/.well-known/oauth-authorization-server"},
		{"POST", "/oauth/register"}, {"GET", "/oauth/authorize"}, {"GET", "/oauth/pending"}, {"POST", "/oauth/consent"},
		{"POST", "/oauth/token"}, {"GET", "/connect/x"}} {
		r := e.do(p[0], "", p[1], "", "")
		if p[1] == "/connect/x" {
			// The page is the web client's, which is there either way; with
			// no /oauth/pending behind it, it has nothing to show.
			continue
		}
		expect(t, r, http.StatusNotFound, p[0]+" "+p[1]+" without --mcp")
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--mcp", "--public-url", "https://hub.example.com"}, "sign-in provider"},
		{[]string{"--mcp"}, "--public-url"},
	} {
		dir := filepath.Join(e.dir, "nohub")
		out, err := e.cli(append([]string{"hub", "serve", "--dir", dir, "--listen", "127.0.0.1:0"}, c.args...)...)
		if err == nil || !strings.Contains(out+err.Error(), c.want) {
			t.Fatalf("hub serve %v: %v, %q; want a refusal naming %q", c.args, err, out, c.want)
		}
	}
}

// 1, 2, 3, 4, 12, 15, 16, 17: the door itself.
func TestMCP_TheDoor(t *testing.T) {
	e, _, cookie := mcpEnv(t)
	a := e.newAssistant("example-assistant")

	// Discovery, as a client with no token walks it.
	unauthorized(t, e, e.mcp("", initialize), "no token")
	meta := e.get("", "/.well-known/oauth-protected-resource/mcp")
	expect(t, meta, http.StatusOK, "resource metadata")
	if !strings.Contains(meta.body, `"resource":"`+e.url()+`/mcp"`) || !strings.Contains(meta.body, `"authorization_servers":["`+e.url()+`"]`) {
		t.Fatalf("resource metadata: %s", meta.body)
	}
	if e.get("", "/.well-known/oauth-protected-resource").body != meta.body {
		t.Fatal("the two resource metadata paths differ")
	}
	as := e.get("", "/.well-known/oauth-authorization-server")
	for _, want := range []string{`"issuer":"` + e.url() + `"`, `"code_challenge_methods_supported":["S256"]`,
		`"token_endpoint_auth_methods_supported":["none"]`, `"grant_types_supported":["authorization_code"]`,
		`"registration_endpoint":"` + e.url() + `/oauth/register"`} {
		if !strings.Contains(as.body, want) {
			t.Fatalf("server metadata lacks %s: %s", want, as.body)
		}
	}

	tok := a.connect(cookie, shell0)

	// 2: each kind of token opens its own door and no other.
	plain := e.token("phone", []string{host + "/*"}, nil)
	unauthorized(t, e, e.mcp(plain, initialize), "an ordinary token at /mcp")
	expect(t, e.get(tok, "/v1/panes"), http.StatusUnauthorized, "an mcp token at /v1/panes")
	expect(t, e.get(tok, "/v1/me"), http.StatusUnauthorized, "an mcp token at /v1/me")
	expect(t, e.post("", "/v1/auth/token", fmt.Sprintf(`{"token":%q}`, tok)), http.StatusUnauthorized, "an mcp token pasted to sign in")
	expect(t, e.do("GET", "", "/v1/panes", "", "", "X-Muxway-Token", tok), http.StatusUnauthorized, "an mcp token in the other header")
	unauthorized(t, e, e.do("POST", "", "/mcp", "", initialize, "X-Muxway-Token", plain), "a token in the other header at /mcp")
	// 1: a wrong one.
	unauthorized(t, e, e.mcp("mxt_wrong", initialize), "a wrong token")

	// 15: the session an assistant opens.
	r := e.mcp(tok, initialize)
	expect(t, r, http.StatusOK, "initialize")
	if !strings.Contains(r.body, `"protocolVersion":"2025-06-18"`) || !strings.Contains(r.body, "to read only") || r.header.Get("Content-Type") != "application/json" {
		t.Fatalf("initialize: %s", r.body)
	}
	expect(t, e.mcp(tok, `{"jsonrpc":"2.0","method":"notifications/initialized"}`), http.StatusAccepted, "a notification")
	expect(t, e.mcp(tok, `{"jsonrpc":"2.0","id":2,"method":"ping"}`), http.StatusOK, "ping")
	var list rpcAnswer
	json.Unmarshal([]byte(e.mcp(tok, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`).body), &list)
	names := []string{}
	for _, tl := range list.Result.Tools {
		names = append(names, tl.Name)
		if tl.Title == "" || tl.Annotations["readOnlyHint"] != true {
			t.Fatalf("tool %s: title %q, annotations %v", tl.Name, tl.Title, tl.Annotations)
		}
	}
	if strings.Join(names, ",") != "list_panes,inbox,read_pane,wait,talk,mailbox,last" {
		t.Fatalf("tools offered: %v", names)
	}
	for _, c := range []struct{ name, args, want string }{
		{"list_panes", "", shell0},
		{"inbox", "", "nothing waits"},
		{"read_pane", fmt.Sprintf(`{"address":%q,"lines":5}`, shell0), ""},
		{"last", fmt.Sprintf(`{"address":%q}`, shell0), "from the screen"},
		{"talk", "", "no pane talked"},
		{"mailbox", fmt.Sprintf(`{"address":%q}`, shell0), "no mail"},
		// 16: nothing waits, and the call comes back.
		{"wait", `{"timeout_seconds":2}`, "nothing waited"},
	} {
		got := e.tool(tok, c.name, c.args)
		if got.Error != nil || got.Result.IsError || !strings.Contains(got.text(), c.want) {
			t.Fatalf("%s: %+v", c.name, got)
		}
	}
	// The listing is the one the token's patterns give: one pane of the two,
	// and read, though the person may write it.
	listing := e.tool(tok, "list_panes", "").text()
	if strings.Contains(listing, pane1) || strings.Contains(listing, "\twrite\t") {
		t.Fatalf("the listing shows more than was picked: %q", listing)
	}

	// 4: a pane the person may read and did not pick.
	if got := e.tool(tok, "read_pane", fmt.Sprintf(`{"address":%q}`, pane1)); !got.Result.IsError || !strings.Contains(got.text(), "not_found") {
		t.Fatalf("a pane outside the picked patterns: %+v", got)
	}

	// 3: nothing here writes.
	before := e.get(plain, "/v1/panes/"+shell0).body
	for _, c := range [][2]string{
		{"send_text", fmt.Sprintf(`{"address":%q,"text":"echo owned","enter":true}`, shell0)},
		{"send_key", fmt.Sprintf(`{"address":%q,"key":"Enter"}`, shell0)},
		{"answer", fmt.Sprintf(`{"address":%q,"choice":"yes"}`, shell0)},
		{"later", fmt.Sprintf(`{"address":%q}`, shell0)},
		{"mail", fmt.Sprintf(`{"address":%q,"text":"hello"}`, shell0)},
		{"my_mail", `{}`},
	} {
		got := e.tool(tok, c[0], c[1])
		if got.Error == nil || got.Error.Code != -32602 || !strings.Contains(got.Error.Message, "unknown tool") {
			t.Fatalf("%s is not refused as unknown: %+v", c[0], got)
		}
	}
	if after := e.get(plain, "/v1/panes/"+shell0).body; after != before || strings.Contains(after, "owned") {
		t.Fatalf("the pane changed:\n%s", after)
	}

	// 12: what is not one small JSON-RPC message.
	expect(t, e.mcp(tok, `[{"jsonrpc":"2.0","id":1,"method":"ping"}]`), http.StatusBadRequest, "a batch")
	expect(t, e.mcp(tok, `{"jsonrpc":"2.0","id":1,"method":"ping","pad":"`+strings.Repeat("x", 65<<10)+`"}`), http.StatusRequestEntityTooLarge, "65 KiB")
	if r := e.mcp(tok, `{not json`); r.status != http.StatusOK || !strings.Contains(r.body, `"code":-32700`) {
		t.Fatalf("broken JSON: %d %s", r.status, r.body)
	}
	if r := e.mcp(tok, `{"jsonrpc":"2.0","id":1,"method":"resources/list"}`); !strings.Contains(r.body, `"code":-32601`) {
		t.Fatalf("an unknown method: %s", r.body)
	}
	expect(t, e.mcp(tok, initialize, "MCP-Protocol-Version", "1999-01-01"), http.StatusBadRequest, "a protocol version the hub does not speak")
	expect(t, e.do("GET", tok, "/mcp", "text/event-stream", ""), http.StatusMethodNotAllowed, "GET: no stream")
	expect(t, e.mcp(tok, initialize, "Origin", "https://evil.example.com"), http.StatusForbidden, "a page elsewhere")
	expect(t, e.mcp(tok, `{"jsonrpc":"2.0","id":9,"method":"ping"}`), http.StatusOK, "the hub goes on")

	// 17: the token is one of the hub's, named for the client, and revoked as any.
	admin := e.adminToken()
	var o struct {
		Tokens []struct {
			ID, Name, Kind, User string
			Write                []string
			Admin                bool
		} `json:"tokens"`
		Clients []struct {
			Client, Principal string
		} `json:"clients"`
	}
	json.Unmarshal([]byte(e.get(admin, "/v1/admin/overview").body), &o)
	id := ""
	for _, tk := range o.Tokens {
		if tk.Kind == "mcp" {
			if tk.Name != "mcp: example-assistant" || len(tk.Write) != 0 || tk.Admin || tk.User == "" {
				t.Fatalf("the token in the overview: %+v", tk)
			}
			id = tk.ID
		}
	}
	seen := false
	for _, c := range o.Clients {
		seen = seen || c.Client == "mcp"
	}
	if id == "" || !seen {
		t.Fatalf("overview: token id %q, client type mcp seen %v", id, seen)
	}
	expect(t, e.do("DELETE", admin, "/v1/admin/tokens/"+id, "", ""), http.StatusNoContent, "revoke")
	unauthorized(t, e, e.mcp(tok, initialize), "a revoked token")

	// 13: nothing the hub answered above carried a secret; the logs are
	// searched at the end of the run (TestSec15).
	if strings.Contains(e.get(admin, "/v1/admin/overview").body, tok) {
		t.Fatal("the overview carries the token")
	}
}

// 5, 6, 9: the steps between asking and holding a token.
func TestMCP_Authorisation(t *testing.T) {
	e, _, cookie := mcpEnv(t)
	a := e.newAssistant("example-assistant")
	other := e.newAssistant("another")
	expect(t, e.register(`{"client_name":"`+strings.Repeat("x", 5<<10)+`","redirect_uris":["`+mcpRedirect+`"]}`), http.StatusRequestEntityTooLarge, "a 5 KiB registration")

	// 9: who may answer a consent.
	id := a.begin()
	body := fmt.Sprintf(`{"id":%q,"allow":true,"read":[%q]}`, id, shell0)
	expect(t, e.post("", "/oauth/consent", body), http.StatusUnauthorized, "consent without a session")
	expect(t, e.withSession(cookie, "POST", "/oauth/consent", body, false), http.StatusUnauthorized, "consent without the client header")
	expect(t, e.do("POST", "", "/oauth/consent", "", body, "Cookie", sessionCookie+"="+cookie, "Origin", "https://evil.example.com",
		"Content-Type", "text/plain"), http.StatusUnauthorized, "consent from a form elsewhere")
	tokSession := e.signInWithToken(e.token("pasted", []string{host + "/*"}, nil))
	expect(t, e.withSession(tokSession, "POST", "/oauth/consent", body, true), http.StatusForbidden, "consent from a pasted token's session")
	expect(t, e.withSession(tokSession, "GET", "/oauth/pending?id="+id, "", true), http.StatusForbidden, "the request shown to a pasted token's session")

	// What the page is told: who asks, and the person's own patterns.
	p := e.withSession(cookie, "GET", "/oauth/pending?id="+id, "", true)
	expect(t, p, http.StatusOK, "pending")
	for _, want := range []string{`"client_name":"example-assistant"`, `"redirect_host":"client.example.com"`, `"read":["` + shell0 + `","` + pane1 + `"]`, `"days":365`,
		// 1 of the writing plan: this hub does not let the door write, and the page is told so and offered nothing.
		`"write":[]`, `"may_write":false`} {
		if !strings.Contains(p.body, want) {
			t.Fatalf("pending lacks %s: %s", want, p.body)
		}
	}
	expect(t, e.withSession(cookie, "GET", "/oauth/pending?id=nothing", "", true), http.StatusNotFound, "an unknown request")

	// 5: more than the person has, or nothing at all.
	expect(t, e.consent(cookie, id, true, host+"/*"), http.StatusForbidden, "a wider pattern")
	expect(t, e.consent(cookie, a.begin(), true), http.StatusForbidden, "no pattern")
	bad := fmt.Sprintf(`{"id":%q,"allow":true,"read":[%q],"write":[%q]}`, a.begin(), shell0, shell0)
	expect(t, e.withSession(cookie, "POST", "/oauth/consent", bad, true), http.StatusForbidden, "a write pattern on a hub without --mcp-write")

	// Denied: the browser goes back with the refusal and no code.
	d := e.consent(cookie, a.begin(), false)
	if !strings.Contains(d.body, "error=access_denied") || !strings.Contains(d.body, "state=st-1") || strings.Contains(d.body, "code=") {
		t.Fatalf("deny: %s", d.body)
	}
	// One answer a request.
	once := a.begin()
	codeFrom(t, e.consent(cookie, once, true, shell0))
	expect(t, e.consent(cookie, once, true, shell0), http.StatusNotFound, "a second answer to one request")

	// 6: a code is for one client, one redirect, one verifier, one use.
	refused := func(what string, r resp) {
		t.Helper()
		if r.status != http.StatusBadRequest || !strings.Contains(r.body, `"invalid_grant"`) || strings.Contains(r.body, "mxt_") {
			t.Fatalf("%s: %d %s", what, r.status, r.body)
		}
	}
	refused("a wrong verifier", a.exchange(codeFrom(t, e.consent(cookie, a.begin(), true, shell0)), "code_verifier", strings.Repeat("w", 43)))
	refused("another client", a.exchange(codeFrom(t, e.consent(cookie, a.begin(), true, shell0)), "client_id", other.id))
	refused("another redirect", a.exchange(codeFrom(t, e.consent(cookie, a.begin(), true, shell0)), "redirect_uri", "https://client.example.com/other"))
	// A code that failed once is spent.
	spent := codeFrom(t, e.consent(cookie, a.begin(), true, shell0))
	refused("a wrong verifier", a.exchange(spent, "code_verifier", strings.Repeat("w", 43)))
	refused("the same code again, rightly", a.exchange(spent))
	expect(t, a.exchange("x", "grant_type", "refresh_token"), http.StatusBadRequest, "another grant")
	expect(t, a.exchange("x", "resource", "https://other.example.com/mcp"), http.StatusBadRequest, "a token for another resource")

	// The replay: the second use is refused and takes the first's token back.
	code := codeFrom(t, e.consent(cookie, a.begin(), true, shell0))
	first := a.exchange(code)
	expect(t, first, http.StatusOK, "the code's first use")
	var out struct {
		Token string `json:"access_token"`
	}
	json.Unmarshal([]byte(first.body), &out)
	remember(out.Token)
	expect(t, e.mcp(out.Token, initialize), http.StatusOK, "the token before the replay")
	refused("the code's second use", a.exchange(code))
	unauthorized(t, e, e.mcp(out.Token, initialize), "the token after its code was replayed")
}

// 7, 8: what is refused before any page is shown, and who may register, and how much.
func TestMCP_Registration(t *testing.T) {
	e, _ := oidcEnv(t, "--mcp", "--mcp-redirect-hosts", "client.example.com")
	a := e.newAssistant("example-assistant")

	// 7: what is refused before any page is shown.
	for _, c := range []struct {
		what   string
		change []string
		want   string
	}{
		{"plain PKCE", []string{"code_challenge_method", "plain"}, "invalid_request"},
		{"no challenge", []string{"code_challenge", ""}, "invalid_request"},
		{"another resource", []string{"resource", "https://other.example.com/mcp"}, "invalid_target"},
		{"no resource", []string{"resource", ""}, "invalid_target"},
		{"the implicit flow", []string{"response_type", "token"}, "unsupported_response_type"},
		{"an unknown client", []string{"client_id", "mxc_nobody"}, "invalid_client"},
		{"a redirect that was not registered", []string{"redirect_uri", "https://client.example.com/other"}, "invalid_redirect_uri"},
	} {
		r := e.noFollow("GET", a.authorizeQuery(c.change...), nil)
		if r.status != http.StatusBadRequest || !strings.Contains(r.body, c.want) || r.header.Get("Location") != "" {
			t.Fatalf("%s: %d %s, Location %q", c.what, r.status, r.body, r.header.Get("Location"))
		}
	}

	reg := func(uri string) resp { return e.register(fmt.Sprintf(`{"client_name":"x","redirect_uris":[%q]}`, uri)) }
	for _, c := range [][2]string{
		{"plain http", "http://client.example.com/callback"},
		{"a host off the list", "https://evil.example.com/callback"},
		{"a fragment", "https://client.example.com/callback#x"},
		{"a user part", "https://user@client.example.com/callback"},
	} {
		r := reg(c[1])
		if r.status != http.StatusBadRequest || !strings.Contains(r.body, "invalid_redirect_uri") {
			t.Fatalf("%s: %d %s", c[0], r.status, r.body)
		}
	}
	// The sixth from one address within the hour, though a good one.
	expect(t, reg(mcpRedirect), http.StatusTooManyRequests, "the sixth registration")
	raw, _ := os.ReadFile(filepath.Join(e.hubDir, "hub.json"))
	if strings.Count(string(raw), `"mxc_`) != 1 {
		t.Fatalf("a refused registration was kept:\n%s", raw)
	}
}

// 11: wrong tokens and wrong codes lock the address out, as a failed sign-in does.
func TestMCP_Lockout(t *testing.T) {
	e, _, cookie := mcpEnv(t)
	a := e.newAssistant("example-assistant")
	tok := a.connect(cookie, shell0)
	for i := 0; i < 5; i++ {
		unauthorized(t, e, e.mcp("mxt_wrong", initialize), "a wrong token")
	}
	for i := 0; i < 5; i++ {
		if r := a.exchange("no-such-code"); r.status != http.StatusBadRequest {
			t.Fatalf("a wrong code: %d %s", r.status, r.body)
		}
	}
	expect(t, e.mcp(tok, initialize), http.StatusTooManyRequests, "the good token from a locked-out address")
	expect(t, a.exchange("no-such-code"), http.StatusTooManyRequests, "the token step from a locked-out address")
	expect(t, e.noFollow("GET", a.authorizeQuery(), nil), http.StatusTooManyRequests, "authorize from a locked-out address")
}

// 18: the token lives no longer than the consent behind it.
func TestMCP_TheConsentEnds(t *testing.T) {
	e, idp, cookie := mcpEnv(t)
	a := e.newAssistant("example-assistant")
	tok := a.connect(cookie, shell0, pane1)
	expect(t, e.mcp(tok, initialize), http.StatusOK, "before")

	// The person loses one of the patterns the token carries.
	e.mustCLI("hub", "user", "remove", "--dir", e.hubDir, idp.Account.Email)
	unauthorized(t, e, e.mcp(tok, initialize), "after the user was removed")
	list := e.mustCLI("hub", "token", "list", "--dir", e.hubDir)
	if strings.Contains(list, "mcp: example-assistant") {
		t.Fatalf("the token outlived its user:\n%s", list)
	}

	// The same person again, with less: a token of before stays dead, and a
	// new consent cannot reach past what they now hold.
	e.mustCLI("hub", "user", "create", "--dir", e.hubDir, "--email", idp.Account.Email, "--read", shell0)
	unauthorized(t, e, e.mcp(tok, initialize), "after the user came back")
	_, cookie = e.oidcSignIn(idp, nil)
	expect(t, e.consent(cookie, a.begin(), true, shell0, pane1), http.StatusForbidden, "a pattern the person no longer holds")
	narrow := a.connect(cookie, shell0)
	expect(t, e.mcp(narrow, initialize), http.StatusOK, "a token within what they hold")
}

// The door that also writes (docs/plans/2026-12-28-an-assistant-writes-through-mcp.md;
// the numbers below are that plan's): with --mcp-write a person may pick
// panes an assistant types into, and a token that carries such a pick is
// offered the writing tools.
func TestMCP_Writing(t *testing.T) {
	e, idp := oidcEnv(t, "--mcp", "--mcp-write", "--mcp-redirect-hosts", "client.example.com")
	ts := newTmux(t)
	ag := e.pairAgent(host, ts, "--inbox", "default")
	ts.split("work:0.0")
	ts.split("work:0.0")
	e.expose(ts, "work:0.0", "--write")
	e.expose(ts, "work:0.1")
	e.expose(ts, "work:0.2", "--write")
	// A second host, which takes no files.
	ts2 := newTmux(t)
	e.pairAgent("bob-desktop", ts2)
	e.expose(ts2, "work:0.0", "--write")
	pane2, bare := host+"/work/0.2", "bob-desktop/work/0.0"
	all := []string{shell0, pane1, pane2, bare}
	args := []string{"hub", "user", "create", "--dir", e.hubDir, "--email", idp.Account.Email}
	for _, p := range all {
		args = append(args, "--read", p, "--write", p)
	}
	e.mustCLI(args...)
	status, cookie := e.oidcSignIn(idp, nil)
	if status != http.StatusOK || cookie == "" {
		t.Fatalf("sign-in: %d", status)
	}
	a := e.newAssistant("example-assistant")
	inbox := filepath.Join(ag.dir, "inbox")

	// The page is offered the person's write patterns here.
	id := a.begin()
	p := e.withSession(cookie, "GET", "/oauth/pending?id="+id, "", true)
	if !strings.Contains(p.body, `"may_write":true`) || !strings.Contains(p.body, `"write":["`+shell0+`","`+pane1+`"`) {
		t.Fatalf("pending: %s", p.body)
	}
	// 2: a pane to type into is one of the person's own, word for word.
	expect(t, e.consentWriting(cookie, id, []string{shell0}, []string{host + "/*"}), http.StatusForbidden, "a wider write pattern")
	expect(t, e.consentWriting(cookie, id, []string{shell0}, []string{"*"}), http.StatusForbidden, "every pane to type into")
	expect(t, e.consentWriting(cookie, id, nil, []string{shell0}), http.StatusForbidden, "to type and not to read")

	writers := []struct{ name, args string }{
		{"send_text", fmt.Sprintf(`{"address":%q,"text":"echo owned","enter":true}`, shell0)},
		{"send_key", fmt.Sprintf(`{"address":%q,"key":"Enter"}`, shell0)},
		{"answer", fmt.Sprintf(`{"address":%q,"choice":"yes"}`, shell0)},
		{"later", fmt.Sprintf(`{"address":%q}`, shell0)},
		{"mail", fmt.Sprintf(`{"address":%q,"text":"hello"}`, shell0)},
		{"send_file", fmt.Sprintf(`{"address":%q,"text":"owned"}`, shell0)},
	}
	toolNames := func(tok string) (names []string, list rpcAnswer) {
		json.Unmarshal([]byte(e.mcp(tok, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`).body), &list)
		for _, tl := range list.Result.Tools {
			names = append(names, tl.Name)
		}
		return names, list
	}

	// 3: with nothing ticked to type into, the token is the reading one,
	// on this hub too.
	ro := a.connect(cookie, shell0)
	if names, _ := toolNames(ro); len(names) != 7 {
		t.Fatalf("a reading token is offered %v", names)
	}
	for _, c := range writers {
		got := e.tool(ro, c.name, c.args)
		if got.Error == nil || !strings.Contains(got.Error.Message, "unknown tool") {
			t.Fatalf("%s for a reading token: %+v", c.name, got)
		}
	}
	if strings.Contains(ts.capture("work:0.0"), "owned") || len(inboxFiles(t, inbox)) != 0 {
		t.Fatal("a reading token wrote")
	}
	expect(t, e.mcp(ro, `{"jsonrpc":"2.0","id":1,"method":"ping","pad":"`+strings.Repeat("x", 65<<10)+`"}`), http.StatusRequestEntityTooLarge, "65 KiB from a reading token")

	// 12: the token that may type into three of the four it reads.
	tok := a.connectWriting(cookie, all, []string{shell0, pane1, bare})
	if r := e.mcp(tok, initialize); !strings.Contains(r.body, "type only what the person asked for") || strings.Contains(r.body, "to read only") {
		t.Fatalf("initialize: %s", r.body)
	}
	names, list := toolNames(tok)
	if strings.Join(names, ",") != "list_panes,inbox,read_pane,send_text,send_key,send_file,answer,later,wait,talk,mail,mailbox,last" {
		t.Fatalf("tools offered: %v", names)
	}
	for _, tl := range list.Result.Tools {
		writes := false
		for _, c := range writers {
			writes = writes || c.name == tl.Name
		}
		if tl.Title == "" || tl.Annotations["readOnlyHint"] != !writes || tl.Annotations["destructiveHint"] != writes {
			t.Fatalf("tool %s: title %q, annotations %v", tl.Name, tl.Title, tl.Annotations)
		}
	}
	said := func(what string, got rpcAnswer, want string) {
		t.Helper()
		if got.Error != nil || got.Result.IsError || !strings.Contains(got.text(), want) {
			t.Fatalf("%s: %+v", what, got)
		}
	}
	refused := func(what string, got rpcAnswer, want string) {
		t.Helper()
		if got.Error != nil || !got.Result.IsError || !strings.Contains(got.text(), want) {
			t.Fatalf("%s is not refused with %q: %+v", what, want, got)
		}
	}
	if listing := e.tool(tok, "list_panes", "").text(); !strings.Contains(listing, shell0+"\twrite\t") || !strings.Contains(listing, pane2+"\tread\t") {
		t.Fatalf("the listing: %q", listing)
	}
	said("send_text", e.tool(tok, "send_text", fmt.Sprintf(`{"address":%q,"text":"echo mcp$((40+2))typed","enter":true}`, shell0)), "sent")
	waitFor(t, "the typed command's output", func() bool { return strings.Contains(ts.capture("work:0.0"), "mcp42typed") })
	said("send_key", e.tool(tok, "send_key", fmt.Sprintf(`{"address":%q,"key":"Enter","count":2}`, shell0)), "sent")
	said("later", e.tool(tok, "later", fmt.Sprintf(`{"address":%q}`, shell0)), "parked")
	said("later off", e.tool(tok, "later", fmt.Sprintf(`{"address":%q,"off":true}`, shell0)), "awake")
	said("mail", e.tool(tok, "mail", fmt.Sprintf(`{"address":%q,"text":"mailcanary4"}`, shell0)), "mailed, id")
	said("mailbox", e.tool(tok, "mailbox", fmt.Sprintf(`{"address":%q}`, shell0)), "mailcanary4")
	q := e.ask(ag, paneIDOf(ts, "work:0.0"), "60s", "deploy to staging?", "yes", "no")
	waitFor(t, "the question", func() bool { return strings.Contains(e.tool(tok, "inbox", "").text(), "choices: yes | no") })
	said("answer", e.tool(tok, "answer", fmt.Sprintf(`{"address":%q,"choice":"yes"}`, shell0)), "answered")
	if code, out := q.wait(t, 10*time.Second); code != 0 || out != "yes" {
		t.Fatalf("the asker got: exit %d %q", code, out)
	}
	const notes = "# Notes\n\nfilecanary9: run the tests, then say what failed.\n"
	sent := e.tool(tok, "send_file", fmt.Sprintf(`{"address":%q,"ext":"md","text":%q}`, shell0, notes))
	said("send_file", sent, inbox+"/")
	if name := filepath.Base(strings.TrimSpace(sent.text())); !inboxName.MatchString(name) || !strings.HasSuffix(name, ".md") {
		t.Fatalf("the file's name: %q", sent.text())
	}
	if data, _ := os.ReadFile(strings.TrimSpace(sent.text())); string(data) != notes {
		t.Fatalf("the file holds %q", data)
	}
	// 8: one file every two seconds, as for any client.
	refused("a second file at once", e.tool(tok, "send_file", fmt.Sprintf(`{"address":%q,"text":"again"}`, shell0)), "rate_limited")

	// 4: a pane it reads, on a host that lets it be typed into, and that
	// was not ticked.
	refused("send_text where it may only read", e.tool(tok, "send_text", fmt.Sprintf(`{"address":%q,"text":"echo owned"}`, pane2)), "read_only")
	refused("send_file where it may only read", e.tool(tok, "send_file", fmt.Sprintf(`{"address":%q,"text":"owned"}`, pane2)), "read_only")
	refused("mail where it may only read", e.tool(tok, "mail", fmt.Sprintf(`{"address":%q,"text":"owned"}`, pane2)), "")
	// 5: a pane that was ticked and that its host shows for reading only.
	refused("send_text on a pane its host does not let anyone type into", e.tool(tok, "send_text", fmt.Sprintf(`{"address":%q,"text":"echo owned"}`, pane1)), "read_only")
	refused("send_key there", e.tool(tok, "send_key", fmt.Sprintf(`{"address":%q,"key":"Enter"}`, pane1)), "read_only")
	// The token's bucket is the one every client has, forty requests at
	// once, and a tool call takes two: the call and the request it makes.
	time.Sleep(2 * time.Second)
	// 7: text and keys are what any client may send.
	refused("a key off the list", e.tool(tok, "send_key", fmt.Sprintf(`{"address":%q,"key":"Nope"}`, shell0)), "")
	refused("an escape sequence as a key", e.tool(tok, "send_key", fmt.Sprintf(`{"address":%q,"key":"\u001b[A"}`, shell0)), "")
	refused("51 presses", e.tool(tok, "send_key", fmt.Sprintf(`{"address":%q,"key":"Enter","count":51}`, shell0)), "")
	refused("4097 bytes of text", e.tool(tok, "send_text", fmt.Sprintf(`{"address":%q,"text":%q}`, shell0, strings.Repeat("x", 4097))), "")
	// 8: the file's extension is one word, its text has an end, and the
	// host must take files.
	for _, ext := range []string{"../x", "sh;rm", "MD", "ninechars", "a b", "."} {
		refused("ext "+ext, e.tool(tok, "send_file", fmt.Sprintf(`{"address":%q,"ext":%q,"text":"owned"}`, shell0, ext)), "ext:")
	}
	time.Sleep(2 * time.Second)
	refused("257 KiB of text", e.tool(tok, "send_file", fmt.Sprintf(`{"address":%q,"text":%q}`, shell0, strings.Repeat("x", 257<<10))), "256 KiB")
	refused("a text with a control character", e.tool(tok, "send_file", fmt.Sprintf(`{"address":%q,"text":"a\u0007b"}`, shell0)), "")
	refused("a file for a host with no inbox", e.tool(tok, "send_file", fmt.Sprintf(`{"address":%q,"text":"owned"}`, bare)), "not_found")
	expect(t, e.mcp(tok, `{"jsonrpc":"2.0","id":1,"method":"ping","pad":"`+strings.Repeat("x", 300<<10)+`"}`), http.StatusOK, "300 KiB from a token that writes")
	expect(t, e.mcp(tok, `{"jsonrpc":"2.0","id":1,"method":"ping","pad":"`+strings.Repeat("x", 385<<10)+`"}`), http.StatusRequestEntityTooLarge, "385 KiB")
	if n := len(inboxFiles(t, inbox)); n != 1 {
		t.Fatalf("the inbox holds %d files, want the one", n)
	}
	for _, target := range []string{"work:0.0", "work:0.1", "work:0.2"} {
		if strings.Contains(ts.capture(target), "owned") {
			t.Fatalf("%s was typed into:\n%s", target, ts.capture(target))
		}
	}
	if strings.Contains(ts2.capture("work:0.0"), "owned") {
		t.Fatal("the other host's pane was typed into")
	}
	// my_mail is no tool of this door, whatever the token.
	if got := e.tool(tok, "my_mail", `{}`); got.Error == nil || !strings.Contains(got.Error.Message, "unknown tool") {
		t.Fatalf("my_mail: %+v", got)
	}

	// 9: the token writes through /mcp and through no other door.
	expect(t, e.post(tok, "/v1/panes/"+shell0+"/input", `{"text":"echo owned"}`), http.StatusUnauthorized, "a writing mcp token at /v1")

	// The overview shows what it may type into; the host's audit names it.
	var o struct {
		Tokens []struct {
			ID, Name, Kind string
			Write          []string
			Admin          bool
		} `json:"tokens"`
	}
	json.Unmarshal([]byte(e.get(e.adminToken(), "/v1/admin/overview").body), &o)
	writer := ""
	for _, tk := range o.Tokens {
		if tk.Kind == "mcp" && len(tk.Write) == 3 && !tk.Admin && tk.Name == "mcp: example-assistant" {
			writer = tk.ID
		}
	}
	if writer == "" {
		t.Fatalf("the writing token is not in the overview: %+v", o.Tokens)
	}
	hubLog, _ := os.ReadFile(filepath.Join(e.logs, "hub.log"))
	agentLog := e.agentLog(host)
	for _, want := range []string{"audit input", "audit file", "ext=md", "token=" + writer} {
		if !strings.Contains(string(hubLog), want) {
			t.Fatalf("the hub's log lacks %q", want)
		}
	}
	if !strings.Contains(agentLog, writer) {
		t.Fatalf("the host's audit does not name the token:\n%s", agentLog)
	}
	// 10: what was typed, mailed and put in the file is in no log.
	for _, secret := range []string{"40+2", "mailcanary4", "filecanary9", "deploy to staging"} {
		if strings.Contains(string(hubLog), secret) || strings.Contains(agentLog, secret) {
			t.Fatalf("a log carries %q", secret)
		}
	}
}

// 11: --mcp-write widens --mcp and is nothing without it.
func TestMCP_WritingNeedsTheDoor(t *testing.T) {
	e, _ := oidcEnv(t)
	out, err := e.cli("hub", "serve", "--dir", filepath.Join(e.dir, "nohub"), "--listen", "127.0.0.1:0", "--mcp-write")
	if err == nil || !strings.Contains(out+err.Error(), "--mcp-write needs --mcp") {
		t.Fatalf("hub serve --mcp-write: %v, %q", err, out)
	}
}
