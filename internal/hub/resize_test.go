package hub

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/notmarkopadjen/muxway/internal/secure"
	"github.com/notmarkopadjen/muxway/internal/tmux"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

// memPipe is one end of an in-memory connection.
type memPipe struct{ in, out chan []byte }

func (p memPipe) Read(ctx context.Context) ([]byte, error) {
	select {
	case m := <-p.in:
		return m, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (p memPipe) Write(ctx context.Context, m []byte) error {
	select {
	case p.out <- append([]byte{}, m...):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// sessionPair is a hub's and an agent's end of one encrypted session.
func sessionPair(t *testing.T) (hub, agent *secure.Session) {
	t.Helper()
	a, b := make(chan []byte, 64), make(chan []byte, 64)
	hp, ap := memPipe{in: a, out: b}, memPipe{in: b, out: a}
	hubPub, hubKey, _ := ed25519.GenerateKey(rand.Reader)
	agentPub, agentKey, _ := ed25519.GenerateKey(rand.Reader)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan *secure.Session, 1)
	go func() {
		_, s, err := secure.HubHandshake(ctx, hp, hubKey, func(h string) (ed25519.PublicKey, bool) {
			return agentPub, h == "alice-laptop"
		})
		if err != nil {
			t.Error(err)
		}
		done <- s
	}()
	as, err := secure.AgentHandshake(ctx, ap, agentKey, "alice-laptop", hubPub)
	if err != nil {
		t.Fatal(err)
	}
	return <-done, as
}

// lockedBuf is a log the handlers may write to at once.
type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// #476: two resizes of one host in flight at once, the agent answering
// both, the second first. Both are answered, each with its own answer,
// and the hub audits both.
func TestTwoResizesInFlightAreBothAnswered(t *testing.T) {
	hs, as := sessionPair(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var logs lockedBuf
	h := &Hub{log: slog.New(slog.NewTextHandler(&logs, nil)), agents: map[string]*agentConn{}}
	a := &agentConn{host: "alice-laptop", sess: hs, cancel: cancel, pending: map[uint64]chan wire.Response{}}
	h.agents[a.host] = a
	go h.readLoop(ctx, a)

	panes := []tmux.Pane{
		{SessionID: "$1", SessionName: "work", WindowID: "@1", PaneID: "%1", Width: 80, Height: 24, Mode: tmux.ModeWrite},
		{SessionID: "$1", SessionName: "work", WindowID: "@2", WindowIndex: 1, PaneID: "%2", Width: 80, Height: 24, Mode: tmux.ModeWrite},
	}
	// The agent: listings at once; resizes held until both are in, then
	// answered in the reverse order.
	go func() {
		var held []wire.Request
		for {
			raw, err := as.Read(ctx)
			if err != nil {
				return
			}
			var req wire.Request
			json.Unmarshal(raw, &req)
			var answers []wire.Response
			switch req.Op {
			case wire.OpList:
				answers = append(answers, wire.Response{ID: req.ID, Panes: panes, Move: true})
			case wire.OpResize:
				held = append(held, req)
				if len(held) == 2 {
					for i := len(held) - 1; i >= 0; i-- {
						answers = append(answers, wire.Response{ID: held[i].ID})
					}
					held = nil
				}
			default:
				answers = append(answers, wire.Response{ID: req.ID, Error: wire.ErrUnknownOp})
			}
			for _, r := range answers {
				out, _ := json.Marshal(wire.Notice{Response: r})
				if err := as.Write(ctx, out); err != nil {
					return
				}
			}
		}
	}()

	who := Principal{ID: "t1", Name: "alice", Method: "token", Read: []string{"alice-laptop"}, Write: []string{"alice-laptop"}}
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, path := range []string{"work/0.0/resize", "work/1.0/resize"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := httptest.NewRequest("POST", "/v1/panes/alice-laptop/"+path, strings.NewReader(`{"cols":100,"rows":30,"scope":"window"}`))
			r.SetPathValue("host", "alice-laptop")
			r.SetPathValue("path", path)
			w := httptest.NewRecorder()
			h.handleResize(w, r, who)
			codes[i] = w.Code
		}()
	}
	waited := make(chan struct{})
	go func() { wg.Wait(); close(waited) }()
	select {
	case <-waited:
	case <-time.After(5 * time.Second):
		t.Fatal("a resize was never answered")
	}
	for i, c := range codes {
		if c != http.StatusOK {
			t.Errorf("resize %d: %d", i, c)
		}
	}
	if n := strings.Count(logs.String(), `msg="audit resize"`); n != 2 {
		t.Errorf("%d audit lines, want 2:\n%s", n, logs.String())
	}
}

// #476: a resize the agent never answers is answered 503 within the
// resize's own deadline, and the hub says so in its audit.
func TestAnUnansweredResizeIsAnsweredAndAudited(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the agent's ten seconds")
	}
	hs, as := sessionPair(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var logs lockedBuf
	h := &Hub{log: slog.New(slog.NewTextHandler(&logs, nil)), agents: map[string]*agentConn{}}
	a := &agentConn{host: "alice-laptop", sess: hs, cancel: cancel, pending: map[uint64]chan wire.Response{}}
	h.agents[a.host] = a
	go h.readLoop(ctx, a)
	panes := []tmux.Pane{{SessionID: "$1", SessionName: "work", WindowID: "@1", PaneID: "%1", Width: 80, Height: 24, Mode: tmux.ModeWrite}}
	go func() {
		for {
			raw, err := as.Read(ctx)
			if err != nil {
				return
			}
			var req wire.Request
			json.Unmarshal(raw, &req)
			if req.Op != wire.OpList {
				continue // the resize is never answered
			}
			out, _ := json.Marshal(wire.Notice{Response: wire.Response{ID: req.ID, Panes: panes}})
			as.Write(ctx, out)
		}
	}()
	who := Principal{ID: "t1", Name: "alice", Method: "token", Read: []string{"alice-laptop"}, Write: []string{"alice-laptop"}}
	r := httptest.NewRequest("POST", "/v1/panes/alice-laptop/work/0.0/resize", strings.NewReader(`{"cols":100,"rows":30}`))
	r.SetPathValue("host", "alice-laptop")
	r.SetPathValue("path", "work/0.0/resize")
	w := httptest.NewRecorder()
	start := time.Now()
	h.handleResize(w, r, who)
	if took := time.Since(start); took > resizeLimit+time.Second {
		t.Errorf("answered after %v", took)
	}
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("status %d, want 503", w.Code)
	}
	if !strings.Contains(logs.String(), "result=unanswered") {
		t.Errorf("no unanswered audit:\n%s", logs.String())
	}
}
