package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/notmarkopadjen/muxway/internal/secure"
	"github.com/notmarkopadjen/muxway/internal/tmux"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

// Mail: messages held for the process in a pane, never typed into it.
// The hub puts them here for a writable exposed pane; the process reads
// them over the socket when it chooses, or its hooks hand them over at
// the end of a turn. A mailbox lives in memory, with the pane, for a day.
//
// A mail belongs to the hub it came through: its number is that hub's,
// a reply goes back through that hub, and a hub's reader is shown that
// hub's mail only. The process in the pane reads all of it.
const (
	mailLifetime = 24 * time.Hour
	replyWait    = 15 * time.Second
)

// ErrTwoHubs refuses a reply to a number two hubs both gave a mail in
// one mailbox, until the process names the hub.
const ErrTwoHubs = "two_hubs"

// replyWaiter is a process waiting for a hub's word on its reply.
type replyWaiter struct {
	ch  chan string
	hub string
}

type mailbox struct {
	items []wire.Mail
	wake  chan struct{} // closed and remade when a mail arrives
	// unattended counts the times a harness was handed mail at the end
	// of a turn or woken with it since the owner's last prompt in the
	// pane; heldSaid, that the log has said the budget is spent. In
	// memory only.
	unattended int
	heldSaid   bool
}

// A harness is handed mail by itself at three moments, and a take names
// its own: the end of a turn (HowTurnEnd, and HowStopHook for Claude
// Code), the owner's next prompt (HowPrompt), and, where the owner
// turned that on, a mail that arrives while the session is idle
// (HowWake). The first and the last go on with nobody there, so the
// agent counts them per pane and stops at its budget until a prompt.
const (
	HowStopHook = "stop-hook"
	HowTurnEnd  = "turn-end"
	HowPrompt   = "prompt"
	HowWake     = "wake"

	DefaultMailTurns = 8
	MaxMailTurns     = 100
)

// What a waiting harness is told instead of mail: the agent starts no
// turn with a mail, or the pane's budget is spent until its owner
// prompts.
const (
	ErrWakeOff = "wake_off"
	ErrHeld    = "held"
)

// unattendedHow says whether a take goes on with nobody there.
func unattendedHow(how string) bool {
	return how == HowStopHook || how == HowTurnEnd || how == HowWake
}

func (a *Agent) mailTurns() int {
	if a.cfg.MailTurns < 1 || a.cfg.MailTurns > MaxMailTurns {
		return DefaultMailTurns
	}
	return a.cfg.MailTurns
}

// hold says whether the pane's budget is spent, and logs that once, when
// mail waits behind it. With a.mu held.
func (a *Agent) hold(paneID string, b *mailbox) bool {
	if b.unattended < a.mailTurns() {
		return false
	}
	if n, _ := b.unread(); n > 0 && !b.heldSaid {
		b.heldSaid = true
		a.log.Info("mail held", "pane", paneID, "unread", n, "why", "budget")
	}
	return true
}

func (a *Agent) box(paneID string) *mailbox {
	b := a.mail[paneID]
	if b == nil {
		b = &mailbox{wake: make(chan struct{})}
		a.mail[paneID] = b
	}
	return b
}

// unread counts the mails the process has not read, and the newest's time.
func (b *mailbox) unread() (int, int64) { return b.unreadOf("") }

// unreadOf is unread for the mail that came through one hub; all of it
// for "".
func (b *mailbox) unreadOf(hub string) (int, int64) {
	n, at := 0, int64(0)
	for _, m := range b.items {
		if m.ReadAt == 0 && (hub == "" || m.Hub == hub) {
			n++
			at = max(at, m.At)
		}
	}
	return n, at
}

// sweep drops mails older than a day. It reports whether any is left.
func (b *mailbox) sweep(now time.Time) bool {
	keep := b.items[:0]
	for _, m := range b.items {
		if now.Unix()-m.At < int64(mailLifetime/time.Second) {
			keep = append(keep, m)
		}
	}
	b.items = keep
	return len(keep) > 0
}

// storeMail puts the hub's mail into the pane's mailbox and answers the
// unread count.
func (a *Agent) storeMail(ctx context.Context, req wire.Request) (int, string) {
	if req.Text == nil || !wire.ValidMail(*req.Text) || req.MailID == 0 || !wire.ValidEventText(req.Name) ||
		(req.From != "" && !wire.ValidEventText(req.From)) || !wire.ValidEventText(req.Address) {
		return 0, wire.ErrBadInput
	}
	p, code := a.find(ctx, req.Pane)
	if code != "" {
		return 0, code
	}
	if p.Mode != tmux.ModeWrite {
		return 0, wire.ErrReadOnly
	}
	a.mu.Lock()
	b := a.box(p.PaneID)
	b.sweep(time.Now())
	if len(b.items) >= wire.MaxMailbox {
		a.mu.Unlock()
		return 0, wire.ErrMailboxFull
	}
	b.items = append(b.items, wire.Mail{ID: req.MailID, At: time.Now().Unix(), Actor: req.Actor, Name: req.Name,
		From: req.From, Address: req.Address, Text: *req.Text, ReplyTo: req.Reply, Hub: hubOf(req.Hub)})
	close(b.wake)
	b.wake = make(chan struct{})
	// The count a hub is told is of its own mail, as its reader's list is.
	n, _ := b.unreadOf(hubOf(req.Hub))
	a.saveMail(p.PaneID, p.ServerPID)
	a.mu.Unlock()
	// A mail is the owner coming back: the pane is no longer parked.
	if p.Later {
		a.wake(ctx, p.PaneID)
	}
	return n, ""
}

// hubOf is the hub a request or a mail belongs to: the directory's own
// where none is named, as for a mail kept from before hubs had names.
func hubOf(name string) string {
	if name == "" {
		return DefaultHub
	}
	return name
}

// mailList answers a pane's mailbox for a hub's reader, read mail
// included: the mail that came through that hub, and no word of any
// other.
func (a *Agent) mailList(ctx context.Context, req wire.Request) ([]wire.Mail, string) {
	p, code := a.find(ctx, req.Pane)
	if code != "" {
		return nil, code
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	out := []wire.Mail{}
	if b := a.mail[p.PaneID]; b != nil {
		for _, m := range b.items {
			if m.Hub == hubOf(req.Hub) {
				m.Hub = ""
				out = append(out, m)
			}
		}
	}
	return out, ""
}

// takeMail hands the process in a pane its unread mail and marks it read;
// with all, everything held, marked the same. how says which way it went,
// for the log.
func (a *Agent) takeMail(ctx context.Context, paneID, how string, all bool) ([]wire.Mail, string) {
	p, code := a.find(ctx, paneID)
	if code != "" {
		return nil, code
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	b := a.mail[p.PaneID]
	if b == nil {
		return []wire.Mail{}, ""
	}
	switch {
	case how == HowPrompt:
		b.unattended, b.heldSaid = 0, false
	case unattendedHow(how) && a.hold(p.PaneID, b):
		if how == HowWake {
			return nil, ErrHeld
		}
		return []wire.Mail{}, ""
	}
	now := time.Now().Unix()
	out := []wire.Mail{}
	read := 0
	for i := range b.items {
		m := &b.items[i]
		if m.ReadAt == 0 {
			m.ReadAt = now
			read++
		} else if !all {
			continue
		}
		out = append(out, a.forProcess(*m))
	}
	if read > 0 {
		if unattendedHow(how) {
			b.unattended++
		}
		a.saveMail(p.PaneID, p.ServerPID)
		a.log.Info("mail read", "pane", p.PaneID, "count", read, "how", how)
	}
	return out, ""
}

// mailSeenBy is a pane's unread count as one hub is told it: of the mail
// that came through that hub, where the host serves more than one.
func (a *Agent) mailSeenBy(hub string, p tmux.Pane) *tmux.MailState {
	if !a.several() || p.Mail == nil {
		return p.Mail
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if b := a.mail[p.PaneID]; b != nil {
		if n, at := b.unreadOf(hubOf(hub)); n > 0 {
			return &tmux.MailState{Unread: n, At: at}
		}
	}
	return nil
}

// forProcess is a mail as the pane's process is given it: with its
// hub's name where the host serves more than one.
func (a *Agent) forProcess(m wire.Mail) wire.Mail {
	if !a.several() {
		m.Hub = ""
	}
	return m
}

// peekMail lists a pane's mail for its process, whatever hub brought
// it, without marking anything read.
func (a *Agent) peekMail(ctx context.Context, paneID string) ([]wire.Mail, string) {
	p, code := a.find(ctx, paneID)
	if code != "" {
		return nil, code
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	out := []wire.Mail{}
	if b := a.mail[p.PaneID]; b != nil {
		for _, m := range b.items {
			out = append(out, a.forProcess(m))
		}
	}
	return out, ""
}

// waitMail blocks until the pane holds unread mail, then takes it; nil
// and "" when the time runs out.
func (a *Agent) waitMail(ctx context.Context, paneID, how string, timeout time.Duration) ([]wire.Mail, string) {
	if how != HowWake {
		how = "wait"
	} else if !a.cfg.MailWake {
		a.wakeOffSaid.Do(func() { a.log.Info("mail held", "pane", paneID, "why", "wake-off") })
		return nil, ErrWakeOff
	}
	deadline := time.Now().Add(timeout)
	for {
		p, code := a.find(ctx, paneID)
		if code != "" {
			return nil, code
		}
		a.mu.Lock()
		b := a.box(p.PaneID)
		n, _ := b.unread()
		wake := b.wake
		held := how == HowWake && a.hold(p.PaneID, b)
		a.mu.Unlock()
		if held {
			return nil, ErrHeld
		}
		if n > 0 {
			return a.takeMail(ctx, paneID, how, false)
		}
		left := time.Until(deadline)
		if left <= 0 {
			return nil, ""
		}
		select {
		case <-wake:
		case <-time.After(left):
			return nil, ""
		case <-ctx.Done():
			return nil, ""
		}
	}
}

// replyMail sends a pane's answer to a mail it holds to the hub the mail
// came through and waits for that hub's word. The hub checks the mail
// was really sent to this pane; the agent only knows what it holds. hub
// names the mail's hub where two hubs gave the same number.
func (a *Agent) replyMail(ctx context.Context, paneID string, mailID uint64, text, hub string) string {
	if !wire.ValidMail(text) {
		return wire.ErrBadInput
	}
	p, code := a.find(ctx, paneID)
	if code != "" {
		return code
	}
	a.mu.Lock()
	b := a.mail[p.PaneID]
	var m *wire.Mail
	found := 0
	if b != nil {
		for i := range b.items {
			if b.items[i].ID == mailID && (hub == "" || b.items[i].Hub == hub) {
				m = &b.items[i]
				found++
			}
		}
	}
	switch {
	case found > 1:
		a.mu.Unlock()
		return ErrTwoHubs
	case m == nil:
		a.mu.Unlock()
		return wire.ErrNoMail
	case m.From == "":
		a.mu.Unlock()
		return wire.ErrNoOrigin
	case m.Replied:
		a.mu.Unlock()
		return wire.ErrReplied
	}
	// The mail's own hub, and no other: a hub the host no longer serves
	// is one that is away.
	from := m.Hub
	var sess *secure.Session
	if l := a.linkNamed(from); l != nil {
		sess = l.sess
	}
	a.nextReply++
	id := a.nextReply
	ch := make(chan string, 1)
	a.replies[id] = replyWaiter{ch: ch, hub: from}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.replies, id)
		a.mu.Unlock()
	}()
	if sess == nil {
		return "host_offline"
	}
	raw, _ := json.Marshal(wire.Notice{Reply: &wire.Reply{ID: id, Pane: p.PaneID, MailID: mailID, Text: text}})
	if err := sess.Write(ctx, raw); err != nil {
		return "host_offline"
	}
	var result string
	select {
	case result = <-ch:
	case <-time.After(replyWait):
		result = "host_offline"
	case <-ctx.Done():
		return "host_offline"
	}
	if result == "" {
		a.mu.Lock()
		if b := a.mail[p.PaneID]; b != nil {
			for i := range b.items {
				if b.items[i].ID == mailID && b.items[i].Hub == from {
					b.items[i].Replied = true
				}
			}
			a.saveMail(p.PaneID, p.ServerPID)
		}
		a.mu.Unlock()
	}
	a.log.Info("mail reply", a.hubAttrs(a.linkOr(from), "pane", p.PaneID, "mail", mailID, "bytes", len(text), "result", resultWord(result))...)
	return result
}

func resultWord(code string) string {
	if code == "" {
		return "ok"
	}
	return code
}

// replied takes a hub's word on a reply and wakes the process waiting,
// when the reply went out to that hub: another hub's word is nothing.
func (a *Agent) replied(l *link, req wire.Request) {
	a.mu.Lock()
	w, ok := a.replies[req.Reply]
	a.mu.Unlock()
	if !ok || w.hub != l.name {
		return
	}
	select {
	case w.ch <- req.Result:
	default:
	}
}

// FormatMail prints mail as a process reads it: a header line with the
// id, the time, where it came from and who sent it, then the text.
func FormatMail(mails []wire.Mail) string {
	var b strings.Builder
	for _, m := range mails {
		from := m.Address
		if from == "" {
			from = m.From
		}
		if from == "" {
			from = "a client"
		}
		fmt.Fprintf(&b, "--- %d  %s  from %s  (%s)", m.ID, time.Unix(m.At, 0).UTC().Format("2006-01-02 15:04:05"), from, m.Name)
		if m.ReplyTo != 0 {
			fmt.Fprintf(&b, "  reply to %d", m.ReplyTo)
		}
		if m.Hub != "" {
			fmt.Fprintf(&b, "  hub %s", m.Hub)
		}
		b.WriteString("\n")
		b.WriteString(m.Text)
		b.WriteString("\n\n")
	}
	return b.String()
}
