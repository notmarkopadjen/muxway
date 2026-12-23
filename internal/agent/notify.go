package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/notmarkopadjen/muxway/internal/tmux"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

// Processes in a pane notify the agent through a Unix socket in its
// directory. Only the directory's owner can reach it, and only exposed
// panes get through to the hub. A question with choices (muxway ask)
// holds its connection until a client answers, the time runs out, or
// the owner types into the pane.

// NotifyRequest is one notification: which pane, what kind, a short text.
// With Ask, the choices a client may answer with, and how long to wait.
type NotifyRequest struct {
	Pane    string   `json:"pane"`
	Kind    string   `json:"kind"`
	Text    string   `json:"text,omitempty"`
	Choices []string `json:"choices,omitempty"`
	Ask     bool     `json:"ask,omitempty"`
	Timeout int      `json:"timeout,omitempty"` // seconds
	// Mail is a mailbox request: list (everything held), take (the unread,
	// then marked read), wait (take, once something is there), reply.
	// How says which way a take went, for the log; MailID and Text go
	// with a reply.
	Mail   string `json:"mail,omitempty"`
	How    string `json:"how,omitempty"`
	MailID uint64 `json:"mail_id,omitempty"`
	// Hub names the hub a reply's mail came through, for a number two
	// hubs both gave.
	Hub string `json:"hub,omitempty"`
	// Brief is a prompt hook's question: was the prompt with this sum
	// (BriefSum) sent to the pane with the wish for a brief answer?
	Brief string `json:"brief,omitempty"`
	// Answer, from a turn-ended hook, is what the AI CLI said last; Cut
	// says the hook kept only its end. Kept by an agent that keeps last
	// answers, dropped by any other.
	Answer string `json:"answer,omitempty"`
	Cut    bool   `json:"cut,omitempty"`
}

type notifyResponse struct {
	OK     bool        `json:"ok,omitempty"`
	Error  string      `json:"error,omitempty"`
	Answer string      `json:"answer,omitempty"`
	Mail   []wire.Mail `json:"mail,omitempty"`
	// Text, to a hook's question about a brief answer, is the hint.
	Text string `json:"text,omitempty"`
}

// How an ask ends without an answer, as the asking command sees it.
const (
	AskTimeout  = "timeout"  // nobody answered in time
	AskTyped    = "typed"    // the owner typed into the pane, or the program went on
	AskReplaced = "replaced" // a later ask on the same pane
	AskGone     = "gone"     // the pane went away
	MaxAskWait  = 24 * time.Hour
)

var paneID = regexp.MustCompile(`^%[0-9]{1,9}$`)

func notifyPath(dir string) string { return filepath.Join(dir, "notify.sock") }

func (a *Agent) listenNotify() (net.Listener, error) {
	path := notifyPath(a.cfg.Dir)
	os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	return ln, os.Chmod(path, 0o600)
}

func (a *Agent) serveNotify(ctx context.Context, ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go a.serveOne(ctx, c)
	}
}

func (a *Agent) serveOne(ctx context.Context, c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	// Room for an answer of MaxAnswer bytes, each escaped at JSON's worst.
	rd := bufio.NewReader(io.LimitReader(c, 8*MaxAnswer))
	var req NotifyRequest
	if err := json.NewDecoder(rd).Decode(&req); err != nil {
		json.NewEncoder(c).Encode(notifyResponse{Error: "bad_json"})
		return
	}
	if req.Mail != "" {
		a.serveMail(ctx, c, req)
		return
	}
	if req.Brief != "" {
		json.NewEncoder(c).Encode(a.serveBrief(req))
		return
	}
	if !req.Ask {
		resp := notifyResponse{OK: true}
		if code := a.Notify(ctx, req, sourceHook); code != "" {
			resp = notifyResponse{Error: code}
		}
		json.NewEncoder(c).Encode(resp)
		return
	}
	wait, code := a.ask(ctx, req)
	if code != "" {
		json.NewEncoder(c).Encode(notifyResponse{Error: code})
		return
	}
	// The asker may give up (Ctrl-C) before anyone answers: the socket
	// closing is the only word of it.
	c.SetDeadline(time.Time{})
	closed := make(chan struct{})
	go func() {
		io.Copy(io.Discard, rd)
		close(closed)
	}()
	var resp notifyResponse
	select {
	case r := <-wait:
		if r.err != "" {
			resp.Error = r.err
		} else {
			resp.OK, resp.Answer = true, r.answer
		}
	case <-closed:
		a.endAsk(ctx, req.Pane, AskGone, false)
		return
	case <-ctx.Done():
		return
	}
	c.SetDeadline(time.Now().Add(10 * time.Second))
	json.NewEncoder(c).Encode(resp)
}

// serveBrief answers a prompt hook: the hint, once, for a prompt that
// was sent to the pane with the wish for a brief answer. The log names
// the pane, never the prompt or its sum.
func (a *Agent) serveBrief(req NotifyRequest) notifyResponse {
	if !paneID.MatchString(req.Pane) || !briefSum.MatchString(req.Brief) {
		return notifyResponse{Error: wire.ErrBadInput}
	}
	if a.cfg.NoBrief || !a.brief.take(req.Pane, req.Brief, time.Now()) {
		return notifyResponse{OK: true}
	}
	a.log.Info("brief hint given", "pane", req.Pane)
	return notifyResponse{OK: true, Text: BriefHint}
}

// serveMail answers a process's mailbox request over its socket.
func (a *Agent) serveMail(ctx context.Context, c net.Conn, req NotifyRequest) {
	if !paneID.MatchString(req.Pane) {
		json.NewEncoder(c).Encode(notifyResponse{Error: wire.ErrBadInput})
		return
	}
	var mail []wire.Mail
	var code string
	switch req.Mail {
	case "list":
		mail, code = a.peekMail(ctx, req.Pane)
	case "take":
		how := req.How
		switch how {
		case "":
			how = "pull"
		case "pull", HowStopHook, HowTurnEnd, HowPrompt:
		default:
			// a waiting take is a wait; a word nobody knows is no way
			code = wire.ErrBadInput
		}
		if code == "" {
			mail, code = a.takeMail(ctx, req.Pane, how, false)
		}
	case "wait":
		if req.Timeout < 0 || time.Duration(req.Timeout)*time.Second > MaxAskWait {
			code = wire.ErrBadInput
			break
		}
		// The waiter may give up before anything comes.
		c.SetDeadline(time.Time{})
		wctx, cancel := context.WithCancel(ctx)
		go func() {
			io.Copy(io.Discard, c)
			cancel()
		}()
		mail, code = a.waitMail(wctx, req.Pane, req.How, time.Duration(req.Timeout)*time.Second)
		cancel()
		c.SetDeadline(time.Now().Add(10 * time.Second))
	case "reply":
		if req.Hub != "" && req.Hub != DefaultHub && !ValidHubName(req.Hub) {
			code = wire.ErrBadInput
			break
		}
		code = a.replyMail(ctx, req.Pane, req.MailID, req.Text, req.Hub)
	default:
		code = wire.ErrBadInput
	}
	if code != "" {
		json.NewEncoder(c).Encode(notifyResponse{Error: code})
		return
	}
	if mail == nil {
		mail = []wire.Mail{}
	}
	json.NewEncoder(c).Encode(notifyResponse{OK: true, Mail: mail})
}

// Where a notification comes from: a process over the socket (a hook or
// a script), or the agent's own watcher. Hooks win: a pane that spoke for
// itself is left alone by the watcher.
const (
	sourceHook    = "hook"
	sourceWatcher = "watcher"
)

// Notify records attention for an exposed pane and tells the hub. It
// returns an error code, or "" when the event was accepted.
func (a *Agent) Notify(ctx context.Context, req NotifyRequest, source string) string {
	req.Text = wire.CleanText(req.Text)
	if !paneID.MatchString(req.Pane) || !wire.KnownKind(req.Kind) || req.Choices != nil {
		a.log.Info("notify refused", "pane", req.Pane, "kind", req.Kind, "result", wire.ErrBadInput)
		return wire.ErrBadInput
	}
	p, code := a.find(ctx, req.Pane)
	if code != "" {
		a.log.Info("notify refused", "pane", req.Pane, "kind", req.Kind, "result", code)
		return code
	}
	a.mu.Lock()
	if source == sourceHook {
		a.keepAnswer(p.PaneID, req)
		a.hooked[p.PaneID] = true
		// The hooks spoke: whatever the watcher raised is theirs to settle
		// now, and a turn it sees running from here is a new one.
		if w := a.watched[p.PaneID]; w != nil {
			w.state, w.ownPrompt, w.busySince = "", false, time.Time{}
		}
	}
	// Claude Code's idle notice does not know about background work; while
	// that runs, the pane is not waiting for its owner.
	if req.Kind == wire.KindIdle && a.background[p.PaneID] {
		a.mu.Unlock()
		a.log.Info("notify dropped, background work running", "pane", p.PaneID, "kind", req.Kind)
		return ""
	}
	a.background[p.PaneID] = req.Kind == wire.KindWorking && req.Text != ""
	if req.Kind == wire.KindWorking {
		delete(a.attention, p.PaneID)
		p.Attention = nil
	} else {
		att := tmux.Attention{Kind: req.Kind, At: time.Now().Unix(), Text: req.Text}
		a.attention[p.PaneID] = att
		p.Attention = &att
	}
	p.DoneAt = a.turn(p.PaneID, req.Kind)
	pending := a.asks[p.PaneID]
	if req.Kind == wire.KindWorking {
		delete(a.asks, p.PaneID)
	}
	a.mu.Unlock()
	// The program went on: a question it left behind is over.
	if pending != nil && req.Kind == wire.KindWorking {
		pending.finish(askResult{err: AskTyped})
	}
	a.log.Info("notify", "pane", p.PaneID, "kind", req.Kind, "source", source, "result", "ok")
	a.send(ctx, p, req.Kind, req.Text)
	return ""
}

// turn keeps when a pane's harness last ended a turn, and says it: every
// kind but working ends one, working starts the next. The time is the
// agent's own clock. A key typed into the pane clears its attention and
// leaves this, since a notice looked at is not a turn answered. The
// caller holds the lock.
func (a *Agent) turn(paneID, kind string) int64 {
	if kind == wire.KindWorking {
		delete(a.ended, paneID)
		return 0
	}
	at := time.Now().Unix()
	a.ended[paneID] = at
	return at
}

// send tells the hub about a pane's event, when it is there to tell.
func (a *Agent) send(ctx context.Context, p tmux.Pane, kind, text string) {
	event := func(hub string) []byte {
		raw, _ := json.Marshal(wire.Notice{Event: &wire.Event{Pane: a.seenBy(hub, p), Kind: kind, Text: text}})
		return raw
	}
	if a.toAll(ctx, event, "event", p.PaneID) == 0 {
		a.log.Warn("hub away, attention kept for the next listing", "pane", p.PaneID)
	}
}

type askResult struct {
	answer string
	err    string
}

// An ask waits for one answer; finish delivers it once.
type pendingAsk struct {
	choices []string
	ch      chan askResult
	timer   *time.Timer
}

func (q *pendingAsk) finish(r askResult) {
	if q.timer != nil {
		q.timer.Stop()
	}
	select {
	case q.ch <- r:
	default:
	}
}

// ask records a question with choices on an exposed pane and returns the
// channel its answer arrives on, or an error code.
func (a *Agent) ask(ctx context.Context, req NotifyRequest) (<-chan askResult, string) {
	req.Text = wire.CleanText(req.Text)
	if !paneID.MatchString(req.Pane) || req.Kind != wire.KindQuestion || !wire.ValidChoices(req.Choices) ||
		req.Timeout < 0 || time.Duration(req.Timeout)*time.Second > MaxAskWait {
		a.log.Info("ask refused", "pane", req.Pane, "result", wire.ErrBadInput)
		return nil, wire.ErrBadInput
	}
	p, code := a.find(ctx, req.Pane)
	if code == "" && p.Mode != tmux.ModeWrite {
		// Nobody could answer: a read-only pane takes no input of any kind.
		code = wire.ErrReadOnly
	}
	if code != "" {
		a.log.Info("ask refused", "pane", req.Pane, "result", code)
		return nil, code
	}
	q := &pendingAsk{choices: slices.Clone(req.Choices), ch: make(chan askResult, 1)}
	if req.Timeout > 0 {
		q.timer = time.AfterFunc(time.Duration(req.Timeout)*time.Second, func() { a.endAsk(ctx, p.PaneID, AskTimeout, true) })
	}
	att := tmux.Attention{Kind: wire.KindQuestion, At: time.Now().Unix(), Text: req.Text, Choices: q.choices}
	a.mu.Lock()
	a.hooked[p.PaneID] = true
	old := a.asks[p.PaneID]
	a.asks[p.PaneID] = q
	a.attention[p.PaneID] = att
	delete(a.background, p.PaneID)
	a.mu.Unlock()
	if old != nil {
		old.finish(askResult{err: AskReplaced})
	}
	p.Attention = &att
	a.log.Info("ask", "pane", p.PaneID, "choices", len(q.choices), "result", "ok")
	a.send(ctx, p, wire.KindQuestion, req.Text)
	return q.ch, ""
}

// endAsk closes a pane's question without an answer. With clear, the
// attention goes too and the hub hears of it.
func (a *Agent) endAsk(ctx context.Context, paneID, why string, clear bool) {
	a.mu.Lock()
	q := a.asks[paneID]
	delete(a.asks, paneID)
	if clear && q != nil {
		delete(a.attention, paneID)
	}
	a.mu.Unlock()
	if q == nil {
		return
	}
	q.finish(askResult{err: why})
	a.log.Info("ask ended", "pane", paneID, "why", why)
	if clear {
		if p, code := a.find(ctx, paneID); code == "" {
			a.send(ctx, p, wire.KindWorking, "")
		}
	}
}

// answer resolves a pane's question with one of its choices, for the hub.
func (a *Agent) answer(ctx context.Context, req wire.Request) string {
	p, code := a.find(ctx, req.Pane)
	if code != "" {
		return code
	}
	if p.Mode != tmux.ModeWrite {
		return wire.ErrReadOnly
	}
	a.mu.Lock()
	q := a.asks[p.PaneID]
	if q == nil {
		a.mu.Unlock()
		return wire.ErrNoQuestion
	}
	if !slices.Contains(q.choices, req.Choice) {
		a.mu.Unlock()
		return wire.ErrBadInput
	}
	delete(a.asks, p.PaneID)
	delete(a.attention, p.PaneID)
	a.mu.Unlock()
	if p.Later {
		a.wake(ctx, p.PaneID)
	}
	q.finish(askResult{answer: req.Choice})
	return ""
}

// SendNotify delivers one notification to the agent running in dir.
func SendNotify(dir string, req NotifyRequest) error {
	_, err := Exchange(dir, req)
	return err
}

// Exchange sends one request to the agent and returns its answer; for an
// ask, that is after the question was answered or ended.
func Exchange(dir string, req NotifyRequest) (string, error) {
	resp, err := exchange(dir, req)
	return resp.Answer, err
}

// ExchangeMail is Exchange for a mailbox request: the mail it answers.
func ExchangeMail(dir string, req NotifyRequest) ([]wire.Mail, error) {
	resp, err := exchange(dir, req)
	return resp.Mail, err
}

// TakeBrief asks the agent, for a prompt hook, whether the prompt was
// sent with the wish for a brief answer; the hint when it was, "" when
// not. Only the prompt's sum leaves the process.
func TakeBrief(dir, pane, prompt string) (string, error) {
	resp, err := exchange(dir, NotifyRequest{Pane: pane, Brief: BriefSum(prompt)})
	return resp.Text, err
}

func exchange(dir string, req NotifyRequest) (notifyResponse, error) {
	var resp notifyResponse
	c, err := net.DialTimeout("unix", notifyPath(dir), 5*time.Second)
	if err != nil {
		return resp, errors.New("no agent running in " + dir)
	}
	defer c.Close()
	if req.Ask || req.Mail == "wait" {
		c.SetDeadline(time.Now().Add(time.Duration(req.Timeout)*time.Second + MaxAskWait))
	} else if req.Mail == "reply" {
		c.SetDeadline(time.Now().Add(replyWait + 10*time.Second))
	} else {
		c.SetDeadline(time.Now().Add(10 * time.Second))
	}
	if err := json.NewEncoder(c).Encode(req); err != nil {
		return resp, err
	}
	if err := json.NewDecoder(c).Decode(&resp); err != nil {
		return resp, errors.New("the agent went away")
	}
	if resp.Error != "" {
		return resp, errors.New(resp.Error)
	}
	return resp, nil
}
