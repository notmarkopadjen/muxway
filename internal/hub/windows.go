package hub

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/notmarkopadjen/muxway/internal/tmux"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

// A window in one request: its layout and every pane the principal may
// read, with content. Resizing goes through the agent like input.

// resizeLimit bounds a resize from its first listing to its answer: the
// agent's ten seconds and a little for the listings before them.
const resizeLimit = 12 * time.Second

// handleResize changes the size of a pane's window on the host, or gives
// it back to tmux. It is a write.
func (h *Hub) handleResize(w http.ResponseWriter, r *http.Request, t Principal) {
	path := strings.TrimSuffix(r.PathValue("path"), "/resize")
	var in struct {
		Cols   int    `json:"cols"`
		Rows   int    `json:"rows"`
		Fit    string `json:"fit"`
		Scope  string `json:"scope"`
		Layout string `json:"layout"`
		Zoom   bool   `json:"zoom"`
		// Move says a sized layout means to move panes, not only to size
		// them. An arrangement alone always means it.
		Move bool `json:"move"`
		// Client is the fitter's own label for the other clients' headers.
		Client string `json:"client"`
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
	release := in.Fit == "auto" && in.Cols == 0 && in.Rows == 0
	arrangeOnly := in.Layout != "" && in.Fit == "" && in.Cols == 0 && in.Rows == 0
	if !release && !arrangeOnly && (in.Fit != "" || !wire.ValidSize(in.Cols, in.Rows)) {
		fail(w, http.StatusBadRequest, "bad_parameter")
		return
	}
	if in.Scope != "" && in.Scope != "pane" && in.Scope != "window" || release && in.Scope != "" {
		fail(w, http.StatusBadRequest, "bad_parameter")
		return
	}
	if in.Move && (in.Layout == "" || in.Scope != "window") {
		fail(w, http.StatusBadRequest, "bad_parameter")
		return
	}
	if in.Zoom && (in.Scope != "window" || arrangeOnly) {
		fail(w, http.StatusBadRequest, "bad_parameter")
		return
	}
	if in.Client != "" && !wire.ValidClient(in.Client) {
		fail(w, http.StatusBadRequest, "bad_parameter")
		return
	}
	// The label names the fitter to the other clients: the body's, else
	// the client's kind from its header; nothing on a release or an
	// arrangement, which hold nothing.
	client := in.Client
	if client == "" {
		if c := clientType(r); c != "unknown" {
			client = c
		}
	}
	if release || arrangeOnly {
		client = ""
	}
	if in.Layout != "" {
		if in.Scope != "window" || len(in.Layout) > wire.MaxLayoutBytes {
			fail(w, http.StatusBadRequest, "bad_parameter")
			return
		}
		if _, err := tmux.LayoutPanes(in.Layout); err != nil {
			fail(w, http.StatusBadRequest, "bad_parameter")
			return
		}
	}
	// One deadline for the whole resize: the listings before it and the
	// agent's answer together, so a request is always answered, never
	// left open past the time a client is told to wait (#476).
	ctx, cancel := context.WithTimeout(r.Context(), resizeLimit)
	defer cancel()
	host := r.PathValue("host")
	a, p, status := h.locate(ctx, t, host, path)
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
	// A layout moves panes only where the request means it to: an
	// arrangement alone, or a fit that says move. That needs a write grant
	// on every pane of the window, and the agent is told when the
	// principal has it; the agent, which has the live window, moves
	// nothing without that word. A fit that does not say move is passed
	// on as it is: its proportions are taken where the shape is the
	// window's and its size alone where it is not. A host whose agent
	// does not know that rule moves panes by the shape, as every host
	// did, so there the shape decides here too.
	arrange := false
	legacy := in.Layout != "" && !a.movesWhenAsked(ctx)
	if in.Layout != "" && (arrangeOnly || in.Move || legacy) {
		panes, _, err := h.readable(ctx, t, host)
		if err != nil {
			fail(w, http.StatusServiceUnavailable, "host_offline")
			return
		}
		ids, _ := tmux.LayoutPanes(in.Layout)
		n, all := 0, true
		for _, q := range panes {
			if q.WindowID == p.WindowID {
				n++
				all = all && t.canWrite(host, q) && q.Mode == tmux.ModeWrite
			}
		}
		all = all && n == len(ids)
		var refused bool
		arrange, refused = mayArrange(legacy, !tmux.SameShape(in.Layout, p.WindowLayout), all)
		if refused {
			fail(w, http.StatusForbidden, "read_only")
			return
		}
	}
	resp, err := a.request(ctx, wire.Request{Op: wire.OpResize, Actor: t.ID, ActorName: t.Name, Client: client, Pane: p.PaneID, Cols: in.Cols, Rows: in.Rows, Fit: in.Fit, Scope: in.Scope, Layout: in.Layout, Arrange: arrange, Zoom: in.Zoom})
	attrs := []any{"token", t.ID, "method", t.Method, "host", host, "pane", p.PaneID, "cols", in.Cols, "rows", in.Rows, "fit", in.Fit, "scope", in.Scope, "layout", in.Layout != "", "move", in.Move, "arrange", arrange, "zoom", in.Zoom, "client", client}
	// Unanswered or not, the agent may have moved the window.
	a.forget()
	if err != nil {
		// The hub's word that it gave up on the agent, so a resize the
		// agent's own log has and this one has not is found here.
		h.log.Info("audit resize", append(attrs, "result", "unanswered")...)
		fail(w, http.StatusServiceUnavailable, "host_offline")
		return
	}
	if resp.Error != "" {
		h.log.Info("audit resize", append(attrs, "result", resp.Error)...)
		status, code := statusFor(resp.Error)
		fail(w, status, code)
		return
	}
	if resp.Held {
		attrs = append(attrs, "held", true)
	}
	if resp.LayoutDropped {
		attrs = append(attrs, "layout_dropped", true)
	}
	h.log.Info("audit resize", append(attrs, "result", "ok")...)
	// The pane as tmux has it now.
	panes, _, err := h.readable(ctx, t, host)
	if err == nil {
		for _, q := range panes {
			if q.PaneID == p.PaneID {
				p = q
			}
		}
	}
	out := map[string]any{"pane": view(host, t, p)}
	// The host's own word that it could not give the size asked: the
	// client says held on this, not on a size that differs from its ask.
	if resp.Held {
		out["held"] = true
	}
	// A fit whose layout the host did not take: the window had another
	// shape, and a fit never moves panes.
	if resp.LayoutDropped {
		out["layout_dropped"] = true
	}
	// After a layout the window's panes may have new indexes, so new
	// addresses: the answer lists them all.
	if in.Layout != "" && !resp.LayoutDropped && err == nil {
		var list []any
		for _, q := range panes {
			if q.WindowID == p.WindowID {
				list = append(list, view(host, t, q))
			}
		}
		out["panes"] = list
	}
	reply(w, out)
}

// mayArrange decides, for a resize whose layout may move panes, what the
// agent is told and whether the request is refused. differs: the layout
// has another shape than the window as listed; all: the principal may
// write to every pane of the window. A move without all is refused. An
// agent that knows a fit never moves panes is told what the principal
// may, since the window as listed may be a moment old and the agent
// compares with the one it has; an older agent (legacy) moves whenever
// it is told it may, so it is told only where the shape differs.
func mayArrange(legacy, differs, all bool) (arrange, refused bool) {
	if differs && !all {
		return false, true
	}
	return differs || (!legacy && all), false
}

type paneContent struct {
	Pane    PaneView `json:"pane"`
	Content string   `json:"content"`
	Trimmed int      `json:"trimmed"`
}

// handleWindow reads every readable pane of one window.
func (h *Hub) handleWindow(w http.ResponseWriter, r *http.Request, t Principal) {
	lines, ok := intParam(r, "lines", 100, 1, wire.MaxLines)
	ansi := r.URL.Query().Get("ansi") == "1"
	host, session, window := r.PathValue("host"), r.PathValue("session"), r.PathValue("window")
	if !ok {
		fail(w, http.StatusBadRequest, "bad_parameter")
		return
	}
	if !hostName.MatchString(host) || !t.canSeeHost(host) || !nameSeg.MatchString(session) || !nameSeg.MatchString(window) {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	panes, a, err := h.readable(r.Context(), t, host)
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "host_offline")
		return
	}
	var mine []tmux.Pane
	for _, p := range panes {
		if p.SessionName != session {
			continue
		}
		if indexSeg.MatchString(window) {
			if n, _ := strconv.Atoi(window); p.WindowIndex != n {
				continue
			}
		} else if p.WindowName != window {
			continue
		}
		mine = append(mine, p)
	}
	if len(mine) == 0 {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	out := make([]paneContent, len(mine))
	var wg sync.WaitGroup
	var failed error
	var mu sync.Mutex
	for i, p := range mine {
		wg.Add(1)
		go func(i int, p tmux.Pane) {
			defer wg.Done()
			resp, err := a.read(r.Context(), wire.Request{Op: wire.OpRead, Actor: t.ID, Pane: p.PaneID, Lines: lines, ANSI: ansi, Wrapped: true})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed = errOffline
				return
			}
			if resp.Error != "" {
				failed = errors.New(resp.Error)
				return
			}
			out[i] = paneContent{Pane: view(host, t, p), Content: resp.Content, Trimmed: resp.Trimmed}
		}(i, p)
	}
	wg.Wait()
	if failed != nil {
		a.forget()
		if errors.Is(failed, errOffline) {
			fail(w, http.StatusServiceUnavailable, "host_offline")
			return
		}
		status, code := statusFor(failed.Error())
		fail(w, status, code)
		return
	}
	first := mine[0]
	body, _ := json.Marshal(map[string]any{
		"host": host, "session": session,
		"window": map[string]any{"index": first.WindowIndex, "name": first.WindowName, "layout": first.WindowLayout, "active": first.WindowActive},
		"panes":  out,
	})
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(body)
}
