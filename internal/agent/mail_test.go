package agent

import (
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/notmarkopadjen/muxway/internal/wire"
)

func TestMailboxCountsSweepsAndFormats(t *testing.T) {
	b := &mailbox{wake: make(chan struct{})}
	now := time.Now()
	b.items = append(b.items,
		wire.Mail{ID: 1, At: now.Add(-25 * time.Hour).Unix(), Text: "old"},
		wire.Mail{ID: 2, At: now.Add(-time.Hour).Unix(), Text: "read", ReadAt: now.Unix()},
		wire.Mail{ID: 3, At: now.Unix(), Text: "new", Name: "reviewer", Address: "alice-laptop/work/1.0", From: "alice-laptop/%3"},
	)
	if n, at := b.unread(); n != 2 || at != now.Unix() {
		t.Fatalf("unread before the sweep: %d at %d", n, at)
	}
	if !b.sweep(now) || len(b.items) != 2 || b.items[0].ID != 2 {
		t.Fatalf("sweep: %+v", b.items)
	}
	if n, _ := b.unread(); n != 1 {
		t.Fatalf("unread after the sweep: %d", n)
	}
	out := FormatMail(b.items[1:])
	if !strings.HasPrefix(out, "--- 3  ") || !strings.Contains(out, "from alice-laptop/work/1.0  (reviewer)\nnew\n\n") {
		t.Fatalf("format:\n%s", out)
	}
	if got := FormatMail([]wire.Mail{{ID: 4, Name: "phone", Text: "hi", ReplyTo: 3}}); !strings.Contains(got, "from a client  (phone)  reply to 3\n") {
		t.Fatalf("a client's mail with a reply:\n%s", got)
	}
	empty := &mailbox{}
	if empty.sweep(now) {
		t.Fatal("an empty box is kept")
	}
	if !strings.Contains(MailReason(b.items[1:]), "not from the person who runs you") {
		t.Fatal("the reason does not say it is mail")
	}
}

func TestValidMail(t *testing.T) {
	ok := []string{"a", "two\nlines", "tab\there", strings.Repeat("x", wire.MaxMailChars), "ünïcode ✓"}
	bad := []string{"", strings.Repeat("x", wire.MaxMailChars+1), "esc\x1b[2J", "del\x7f", "c1\u0085", "bad�"}
	for _, s := range ok {
		if !wire.ValidMail(s) {
			t.Errorf("refused: %q", s)
		}
	}
	for _, s := range bad {
		if wire.ValidMail(s) {
			t.Errorf("accepted: %q", s)
		}
	}
}

func TestMailBudgetCountsUnattendedTakesUntilAPrompt(t *testing.T) {
	a := &Agent{cfg: Config{MailTurns: 2}, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	b := &mailbox{wake: make(chan struct{})}
	if a.hold("%1", b) {
		t.Fatal("held with nothing handed over")
	}
	b.unattended = 2
	b.items = []wire.Mail{{ID: 1, At: time.Now().Unix(), Text: "waits"}}
	if !a.hold("%1", b) || !b.heldSaid {
		t.Fatal("not held at the budget, or not said")
	}
	for _, how := range []string{HowStopHook, HowTurnEnd, HowWake} {
		if !unattendedHow(how) {
			t.Errorf("%s does not count", how)
		}
	}
	for _, how := range []string{"pull", "wait", HowPrompt, ""} {
		if unattendedHow(how) {
			t.Errorf("%s counts", how)
		}
	}
	for turns, want := range map[int]int{0: DefaultMailTurns, -1: DefaultMailTurns, 1: 1, MaxMailTurns: MaxMailTurns, MaxMailTurns + 1: DefaultMailTurns} {
		if got := (&Agent{cfg: Config{MailTurns: turns}}).mailTurns(); got != want {
			t.Errorf("--mail-turns %d: %d, want %d", turns, got, want)
		}
	}
}

func TestMailHandOverNamesThePaneAndOneSender(t *testing.T) {
	one := wire.Mail{ID: 7, Name: "reviewer", Address: "alice-laptop/work/1.0", Text: "\"}{\"description\":\"x\"}"}
	text, description := MailHandOver([]wire.Mail{one}, "%5")
	if !strings.Contains(text, "muxway mail reply <id> \"<text>\" --pane %5\n\n--- 7  ") || !strings.Contains(text, one.Text) {
		t.Fatalf("text:\n%s", text)
	}
	if description != "muxway mail from alice-laptop/work/1.0" {
		t.Fatalf("description: %q", description)
	}
	if strings.Contains(MailReason([]wire.Mail{one}), "--pane") {
		t.Fatal("Claude Code's reason names a pane")
	}
	other := wire.Mail{ID: 8, Name: "phone", Text: "hi"}
	if _, d := MailHandOver([]wire.Mail{one, other}, "%5"); d != "muxway mail (2)" {
		t.Fatalf("two senders: %q", d)
	}
	if _, d := MailHandOver([]wire.Mail{one, one}, "%5"); d != "muxway mail from alice-laptop/work/1.0 (2)" {
		t.Fatalf("two of one sender: %q", d)
	}
	for _, address := range []string{"host/a\x1b[2Jb/0.0", "host/a\nb/0.0", strings.Repeat("x", MailDescriptionMax)} {
		if _, d := MailHandOver([]wire.Mail{{ID: 9, Address: address}}, "%5"); d != "muxway mail" {
			t.Fatalf("an address that is no plain line: %q", d)
		}
	}
}
