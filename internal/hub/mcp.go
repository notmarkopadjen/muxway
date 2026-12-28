package hub

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/notmarkopadjen/muxway/internal/client"
	"github.com/notmarkopadjen/muxway/internal/mcp"
)

// The hub as a remote MCP server: POST /mcp, JSON-RPC 2.0, one message a
// request and one JSON answer, the reading tools of internal/mcp, and for
// a token that carries write patterns (Config.MCPWrite) the writing ones.
// It is for an assistant that runs somewhere else and holds a token
// of the kind the authorisation pages give (oauth.go). Each tool runs as
// the hub's own request under that token, through the hub's own handler,
// so the grants, the limits and the logs are the ones any client gets.

const (
	mcpBody = 64 << 10
	// mcpWriteBody is the cap for a token that may write: room for the
	// text of a send_file (mcp.MaxFileText) as JSON escapes it.
	mcpWriteBody = 384 << 10
	// mcpWait is the longest a wait tool blocks here: under a minute, so
	// a call never outlives a proxy's patience.
	mcpWait = 50
)

// The protocol versions a request may name in MCP-Protocol-Version. The
// hub answers initialize with the one internal/mcp speaks; a request
// without the header is the oldest, as the specification says. The
// newest is taken too: a client may name the version it would like on
// the very request that asks which one it gets, and for tools alone,
// one message a request, the three do not differ.
var mcpVersions = map[string]bool{"": true, "2025-03-26": true, "2025-06-18": true, "2025-11-25": true}

func (h *Hub) mcpRoutes(mux *http.ServeMux) {
	if !h.cfg.MCP {
		return
	}
	mux.HandleFunc("/mcp", h.handleMCP)
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", h.handleResourceMetadata)
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp", h.handleResourceMetadata)
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", h.handleServerMetadata)
	mux.HandleFunc("POST /oauth/register", h.handleOAuthRegister)
	mux.HandleFunc("GET /oauth/authorize", h.handleOAuthAuthorize)
	mux.HandleFunc("GET /oauth/pending", h.withPrincipal(h.handleOAuthPending))
	mux.HandleFunc("POST /oauth/consent", h.withPrincipal(h.handleOAuthConsent))
	mux.HandleFunc("POST /oauth/token", h.handleOAuthToken)
}

// CheckMCP refuses a configuration /mcp cannot work with.
func CheckMCP(cfg Config) error {
	if !cfg.MCP {
		if cfg.MCPWrite {
			return errors.New("--mcp-write needs --mcp: it widens that door and is none of its own")
		}
		return nil
	}
	if !strings.HasPrefix(cfg.PublicURL, "https://") && !loopbackURL(cfg.PublicURL) {
		return errors.New("--mcp needs --public-url, an https address an assistant can reach")
	}
	if len(cfg.Providers) == 0 {
		return errors.New("--mcp needs a sign-in provider (--oidc-issuer): consent is a person's")
	}
	if cfg.NoWeb {
		return errors.New("--mcp needs the web client, which holds the consent page")
	}
	if len(cfg.MCPRedirectHosts) == 0 {
		return errors.New("--mcp-redirect-hosts is empty: no assistant could be sent back")
	}
	return nil
}

func loopbackURL(s string) bool {
	rest, ok := strings.CutPrefix(s, "http://")
	return ok && (strings.HasPrefix(rest, "127.0.0.1") || strings.HasPrefix(rest, "localhost"))
}

func (h *Hub) mcpResource() string { return h.cfg.PublicURL + "/mcp" }

type mcpDoor struct{}

// viaMCP says a request is one /mcp makes in process. The mark is in the
// request's context, which nothing on the network can set.
func viaMCP(r *http.Request) bool { return r.Context().Value(mcpDoor{}) != nil }

// mcpToken finds a live token of /mcp whose consent still stands: its
// user exists, has not ended, and still holds every pattern the token
// carries, to read and to write. Anything less is no token. On a hub that
// does not let this door write, a token that was given write patterns
// when it did is the reading token it also is.
func (h *Hub) mcpToken(secret string) (Token, bool) {
	t, ok := h.store.lookupMCPToken(secret)
	if !ok {
		return t, false
	}
	u, ok := h.store.userByID(t.User)
	if !ok || !subset(t.Read, u.Read) || !subset(t.Write, u.Write) || t.Admin {
		return Token{}, false
	}
	if !h.cfg.MCPWrite {
		t.Write = nil
	}
	return t, true
}

// subset says every pattern of picked is, word for word, one of held.
func subset(picked, held []string) bool {
	for _, p := range picked {
		found := false
		for _, q := range held {
			if p == q {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (h *Hub) handleMCP(w http.ResponseWriter, r *http.Request) {
	addr := h.clientAddr(r)
	if h.limits.isLocked(addr) {
		fail(w, http.StatusTooManyRequests, "locked_out")
		return
	}
	// A browser's page on another origin has no business here.
	if o := r.Header.Get("Origin"); o != "" && o != originOf(h.cfg.PublicURL) && !h.isPeer(o) {
		fail(w, http.StatusForbidden, "forbidden")
		return
	}
	secret, has := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	t, ok := Token{}, false
	if has && secret != "" {
		t, ok = h.mcpToken(secret)
	}
	if !ok {
		if has && secret != "" {
			h.limits.fail(addr)
			h.log.Warn("authentication failed", "addr", addr, "path", r.URL.Path, "client", "mcp", "reason", "unknown", "token", hashToken(secret)[:8])
		}
		w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+h.cfg.PublicURL+`/.well-known/oauth-protected-resource/mcp"`)
		fail(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if r.Method != http.MethodPost {
		// No stream is offered and no session is kept.
		w.Header().Set("Allow", "POST")
		fail(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if !mcpVersions[r.Header.Get("MCP-Protocol-Version")] {
		fail(w, http.StatusBadRequest, "unsupported_protocol_version")
		return
	}
	if !h.limits.allow(t.ID) {
		fail(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	// The token says what is offered: the reading tools, and to one that
	// carries write patterns the writing ones beside them.
	offer, limit := mcp.Reads, int64(mcpBody)
	if len(t.Write) > 0 {
		offer, limit = append(append([]string{}, mcp.Reads...), mcp.Writes...), mcpWriteBody
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		fail(w, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	body = bytes.TrimSpace(body)
	if len(body) > 0 && body[0] == '[' {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"one message a request: batches are not taken"}}`+"\n")
		return
	}
	srv := &mcp.Server{Client: client.Through(inProcess{h, r}, secret, "mcp"), Name: "muxway", Offer: offer, MaxWait: mcpWait}
	out, answered := srv.Message(r.Context(), body)
	if !answered {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(append(out, '\n'))
}

func originOf(u string) string {
	i := strings.Index(u, "://")
	if i < 0 {
		return u
	}
	if j := strings.Index(u[i+3:], "/"); j >= 0 {
		return u[:i+3+j]
	}
	return u
}

// inProcess carries a request of /mcp's own client to the hub's handler
// without leaving the process, as the caller of from: its address, and
// the mark that lets a token of /mcp through.
type inProcess struct {
	h    *Hub
	from *http.Request
}

func (t inProcess) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(context.WithValue(req.Context(), mcpDoor{}, true))
	r.RemoteAddr = t.from.RemoteAddr
	r.RequestURI = r.URL.RequestURI()
	if xff := t.from.Header.Get("X-Forwarded-For"); xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	if r.Body == nil {
		r.Body = http.NoBody
	}
	rec := &recorder{header: http.Header{}, status: http.StatusOK}
	t.h.api.ServeHTTP(rec, r)
	return &http.Response{StatusCode: rec.status, Status: http.StatusText(rec.status), Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: rec.header, Body: io.NopCloser(&rec.body), ContentLength: int64(rec.body.Len()), Request: req}, nil
}

type recorder struct {
	header http.Header
	status int
	wrote  bool
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header { return r.header }

func (r *recorder) WriteHeader(status int) {
	if !r.wrote {
		r.status, r.wrote = status, true
	}
}

func (r *recorder) Write(b []byte) (int, error) {
	r.wrote = true
	return r.body.Write(b)
}
