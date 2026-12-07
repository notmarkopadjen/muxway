package agent

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/notmarkopadjen/muxway/internal/tmux"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

func TestDetectHarness(t *testing.T) {
	cases := []struct {
		command, title, want string
	}{
		{"claude", "claude", "claude"},
		{"node", "✳ fixing the build", "claude"},
		{"codex", "codex", "codex"},
		{"gemini", "", "gemini"},
		{"node", "Gemini - ~/work", "gemini"},
		{"agy", "notes", "agy"},
		{"node", "Antigravity CLI", "agy"},
		{"node", "copilot", "copilot"},
		{"opencode", "x", "opencode"},
		{"aider", "", "aider"},
		{"cursor-agent", "", "cursor-agent"},
		{"bash", "gemini notes", ""},
		{"vim", "✳ a", ""},
		{"node", "server.js", ""},
	}
	for _, c := range cases {
		got := ""
		if h := detectHarness(c.command, c.title); h != nil {
			got = h.name
		}
		if got != c.want {
			t.Errorf("%q %q: got %q, want %q", c.command, c.title, got, c.want)
		}
	}
}

// Synthetic screens, as these CLIs draw them.
const (
	claudePermission = `● Bash(make test)
  ⎿  Running…

╭─────────────────────────────────────────────╮
│ Do you want to proceed?                      │
│ ❯ 1. Yes                                     │
│   2. Yes, and don't ask again for make       │
│   3. No, and tell Claude what to do          │
╰─────────────────────────────────────────────╯
  Esc to cancel`
	claudeQuestion = `● Which database should the service use?

  ❯ 1. PostgreSQL
    2. SQLite
    3. Type something else

  Enter to select · ↑↓ to move`
	claudeIdle = `● Done. The tests pass.

╭──────────────────────────────────────────────╮
│ ❯                                            │
╰──────────────────────────────────────────────╯
  ? for shortcuts`
	claudeWorking = `● Running the tests…
  ⎿  ok  internal/hub  0.3s
  ⎿  ok  internal/agent  0.1s
✶ Thinking… (12s · ↑ 1.2k tokens)`
	// A turn still running, drawn as these CLIs draw it: the input prompt
	// is on the screen the whole time, and under it the way out of the
	// turn, which reads like any other hint. The prompt alone would say
	// the harness is done; the way out says it is not.
	claudeWorkingPrompt = `● Running the tests…
  ⎿  ok  internal/hub  0.3s
✶ Brewing… (2m 32s · ↓ 10.4k tokens)

╭──────────────────────────────────────────────╮
│ ❯                                            │
╰──────────────────────────────────────────────╯
  esc to interrupt`
	// The same turn, drawn as the harness draws it when it keeps a footer
	// of its own: the way out of the turn is in a status line *below* the
	// input prompt, so the prompt is not the last row and the hint is not
	// one of the hint lines the classifier reads through.
	claudeWorkingFooter = `● Running the suite
  ⎿  $ make test

✳ Whirring… (6m 33s · ↓ 20.3k tokens · thinking with high effort)
  ⎿  Tip: a tip the harness prints under its spinner

                                                        — a pane name —
›

  ▶ ▶ auto mode on (shift+tab to cycle) · PR #7 · esc to interrupt · ← 5 agents`
	codexPermission = `codex wants to run: rm -rf build/
Allow command?
  › 1. Yes
    2. Yes, and don't ask again this session
    3. No`
	codexIdle = `codex: done, the build passes.

› `
	aiderPermission  = `Add src/main.py to the chat? (Y)es/(N)o/(D)on't ask again [Yes]: `
	geminiPermission = `Allow execution of: 'npm test'?
 ● 1. Yes, allow once
   2. Yes, allow always
   3. No`
	plainShell = `alice@laptop:~/work$ make test
ok
alice@laptop:~/work$ `
	// Antigravity CLI at rest: a bare > between rules, the hints under it.
	agyIdle = `      ▄▀▀▄        Antigravity CLI 1.4.12
     ▀▀▀▀▀▀       alice@example.com (Google AI Pro)
 ┃ Verbosity now defaults to medium
 ┃ esc to dismiss
────────────────────────────────────────────
>
────────────────────────────────────────────
? for shortcuts                                      Gemini · medium`
	agyPermission = `Allow run_command: make test?
 ● 1. Yes, once
   2. Yes, always
   3. No
────────────────────────────────────────────
? for shortcuts                                      Gemini · medium`
)

func TestClassify(t *testing.T) {
	cases := []struct {
		harness, screen string
		waiting         string
		atPrompt        bool
		busy            bool
	}{
		{"claude", claudePermission, "permission", false, false},
		{"claude", claudeQuestion, "question", false, false},
		{"claude", claudeIdle, "", true, false},
		{"claude", claudeWorking, "", false, false},
		{"claude", claudeWorkingPrompt, "", false, true},
		{"claude", claudeWorkingFooter, "", false, true},
		{"codex", codexPermission, "permission", false, false},
		{"codex", codexIdle, "", true, false},
		{"aider", aiderPermission, "", false, false},
		{"gemini", geminiPermission, "permission", false, false},
		{"claude", plainShell, "", false, false},
		{"agy", agyIdle, "", true, false},
		{"agy", agyPermission, "permission", false, false},
		{"opencode", opencode2Permission, "permission", false, false},
		{"opencode", opencode2Question, "question", false, false},
		{"opencode", opencode2Working, "", false, true},
		{"opencode", opencode2Done, "", true, false},
		{"opencode", opencode2Told, "", true, false},
		{"opencode", opencode1Idle, "", true, false},
		{"opencode", opencode1Permission, "permission", false, false},
		{"claude", "", "", false, false},
	}
	for _, c := range cases {
		h := detectHarness(c.harness, "")
		s := classify(h, strings.Split(c.screen, "\n"))
		if s.waiting != c.waiting || s.atPrompt != c.atPrompt || s.busy != c.busy {
			t.Errorf("%s:\n%s\ngot %+v, want waiting %q atPrompt %v busy %v", c.harness, c.screen, s, c.waiting, c.atPrompt, c.busy)
		}
	}
}

func TestWatchPane(t *testing.T) {
	a := &Agent{log: slog.New(slog.DiscardHandler), attention: map[string]tmux.Attention{}, watched: map[string]*watched{}, hooked: map[string]bool{}, asks: map[string]*pendingAsk{}}
	h := detectHarness("claude", "")
	p := tmux.Pane{PaneID: "%1", Command: "claude", Mode: tmux.ModeWrite}
	now := time.Unix(1_700_000_000, 0)
	step := func(screen string, after time.Duration, wantKind string) {
		t.Helper()
		now = now.Add(after)
		kind, text := a.watchPane(p, h, screen, now)
		if kind != wantKind {
			t.Fatalf("after %s with:\n%s\ngot %q %q, want %q", after, screen, kind, text, wantKind)
		}
		if kind != "" && kind != wire.KindWorking && text == "" {
			t.Fatalf("%s without its phrase", kind)
		}
		for _, row := range strings.Split(screen, "\n") {
			if row != "" && strings.Contains(text, strings.TrimSpace(row)) {
				t.Fatalf("a row of the screen travelled: %q", text)
			}
		}
	}
	// The first look at a quiet prompt says nothing.
	step(claudeIdle, 0, "")
	step(claudeIdle, 2*time.Second, "")
	// The screen moves: working, said once.
	step(claudeWorking, 2*time.Second, wire.KindWorking)
	step(claudeWorking+"\n  ⎿  more", 2*time.Second, "")
	// A permission prompt: waiting, said once.
	step(claudePermission, 2*time.Second, wire.KindPermission)
	step(claudePermission, 2*time.Second, "")
	// Answered on the host: the screen moves again.
	step(claudeWorking, 2*time.Second, wire.KindWorking)
	// Still at the prompt, but not for long enough.
	step(claudeIdle, 2*time.Second, "")
	step(claudeIdle, 4*time.Second, "")
	// Eight seconds still at the prompt: done, once.
	step(claudeIdle, 4*time.Second, wire.KindDone)
	step(claudeIdle, 10*time.Second, "")
	// Still for long but not at a prompt (a long tool run with quiet output): nothing.
	step(claudeWorking, 2*time.Second, wire.KindWorking)
	step(claudeWorking, 20*time.Second, "")
	// A question seen on the very first look is reported.
	q := tmux.Pane{PaneID: "%2", Command: "claude", Mode: tmux.ModeWrite}
	if kind, _ := a.watchPane(q, h, claudeQuestion, now); kind != wire.KindQuestion {
		t.Fatalf("first look at a question: %q", kind)
	}
}

// A pane whose hooks have spoken keeps working and done to them; the
// watcher still raises a prompt the hooks said nothing about, and takes
// it back when the screen moves on.
func TestWatchPaneHooked(t *testing.T) {
	a := &Agent{log: slog.New(slog.DiscardHandler), attention: map[string]tmux.Attention{}, watched: map[string]*watched{}, hooked: map[string]bool{"%1": true}, asks: map[string]*pendingAsk{}}
	h := detectHarness("agy", "")
	p := tmux.Pane{PaneID: "%1", Command: "agy", Mode: tmux.ModeWrite}
	now := time.Unix(1_700_000_000, 0)
	step := func(screen string, after time.Duration, want string) {
		t.Helper()
		now = now.Add(after)
		if kind, _ := a.watchPane(p, h, screen, now); kind != want {
			t.Fatalf("hooked, after %s:\n%s\ngot %q, want %q", after, screen, kind, want)
		}
	}
	// The screen moving says nothing: the hooks report working.
	step(agyIdle, 0, "")
	step(agyIdle+"\nmore", 2*time.Second, "")
	step(agyIdle+"\nmore\nand more", 2*time.Second, "")
	// Still for long at the prompt: no done either.
	step(agyIdle, 10*time.Second, "")
	// A prompt the hooks did not report: raised, once.
	step(agyPermission, 2*time.Second, wire.KindPermission)
	step(agyPermission, 2*time.Second, "")
	// Answered on the host: the watcher clears what it raised, once.
	step(agyIdle, 2*time.Second, wire.KindWorking)
	step(agyIdle+"\nx", 2*time.Second, "")
	// A prompt the hooks did report (attention already there) is left alone.
	a.attention["%1"] = tmux.Attention{Kind: wire.KindPermission, At: now.Unix(), Text: "from the hook"}
	step(agyPermission, 2*time.Second, "")
	// The hooks spoke again (a working notification): the watcher's own
	// marks are reset, so a prompt it had raised is not cleared by it.
	delete(a.attention, "%1")
	a.watched["%1"].state, a.watched["%1"].ownPrompt, a.watched["%1"].busySince = "", false, time.Time{}
	step(agyIdle, 2*time.Second, "")
}

// No harness has a hook for a turn that starts again without the owner:
// a wake, a background task that finished, a message from elsewhere. The
// watcher takes back what the hooks left behind once the screen has
// plainly been running a turn, and only then.
func TestWatchPaneHookedRunsAgain(t *testing.T) {
	h := detectHarness("claude", "")
	p := tmux.Pane{PaneID: "%1", Command: "claude", Mode: tmux.ModeWrite}
	now := time.Unix(1_700_000_000, 0)
	// A fresh agent whose pane is hooked and carries what a hook left.
	start := func(att tmux.Attention) *Agent {
		a := &Agent{log: slog.New(slog.DiscardHandler), attention: map[string]tmux.Attention{"%1": att},
			watched: map[string]*watched{}, hooked: map[string]bool{"%1": true}, asks: map[string]*pendingAsk{}}
		return a
	}
	// run plays a screen that moves, tick by tick, and says what came out.
	run := func(a *Agent, screen string, ticks int) []string {
		var got []string
		for i := 0; i < ticks; i++ {
			now = now.Add(watchEvery)
			kind, text := a.watchPane(p, h, fmt.Sprintf("%s\n  ⎿  %ds", screen, i), now)
			if kind != "" {
				got = append(got, kind)
			}
			if kind != "" && kind != wire.KindWorking && text == "" {
				t.Fatalf("%s without its phrase", kind)
			}
			// What the watcher's loop does with a report, so the ticks
			// after one see the pane as the hub will.
			if kind == wire.KindWorking {
				delete(a.attention, "%1")
			}
		}
		return got
	}
	done := tmux.Attention{Kind: wire.KindDone, At: now.Unix()}
	// A turn running again after done: working, once, after the hold.
	a := start(done)
	if got := run(a, claudeWorkingFooter, 3); got != nil {
		t.Fatalf("too early: %v", got)
	}
	a = start(done)
	if got := run(a, claudeWorkingFooter, 8); len(got) != 1 || got[0] != wire.KindWorking {
		t.Fatalf("a turn that runs again: %v", got)
	}
	if _, ok := a.attention["%1"]; ok {
		t.Fatal("the attention outlived the report")
	}
	// A permission the hooks raised, answered on the host, the turn going
	// on: taken back the same way.
	a = start(tmux.Attention{Kind: wire.KindPermission, At: now.Unix(), Text: "from the hook"})
	if got := run(a, claudeWorkingFooter, 8); len(got) != 1 || got[0] != wire.KindWorking {
		t.Fatalf("a permission answered on the host: %v", got)
	}
	// A screen that keeps the hint but never moves says nothing: a turn
	// that is really running redraws.
	a = start(done)
	for i := 0; i < 10; i++ {
		now = now.Add(watchEvery)
		if kind, _ := a.watchPane(p, h, claudeWorkingFooter, now); kind != "" {
			t.Fatalf("a frozen screen reported %q", kind)
		}
	}
	// A prompt on the screen wins: nothing the owner can see is cleared.
	a = start(done)
	if got := run(a, claudePermission, 8); len(got) != 1 || got[0] != wire.KindPermission {
		t.Fatalf("a prompt on the screen: %v", got)
	}
	// A question with fixed answers is never taken away from the process
	// that is blocked on it, however busy the screen looks.
	a = start(tmux.Attention{Kind: wire.KindQuestion, At: now.Unix(), Text: "which?", Choices: []string{"a", "b"}})
	a.asks["%1"] = &pendingAsk{choices: []string{"a", "b"}, ch: make(chan askResult, 1)}
	if got := run(a, claudeWorkingFooter, 10); got != nil {
		t.Fatalf("a pending ask was cleared: %v", got)
	}
	// Nothing left behind, nothing to take back.
	a = start(tmux.Attention{})
	delete(a.attention, "%1")
	if got := run(a, claudeWorkingFooter, 10); got != nil {
		t.Fatalf("a pane with no attention: %v", got)
	}
}

// A turn's end is kept until the harness works again, on the agent's own
// clock; working starts the next turn and takes it away.
func TestTurnEnds(t *testing.T) {
	a := &Agent{ended: map[string]int64{}}
	before := time.Now().Unix()
	for _, kind := range []string{wire.KindDone, wire.KindIdle, wire.KindQuestion, wire.KindPermission} {
		at := a.turn("%1", kind)
		if at < before || a.ended["%1"] != at {
			t.Fatalf("%s: no end of a turn kept: %d", kind, at)
		}
	}
	if at := a.turn("%1", wire.KindWorking); at != 0 {
		t.Fatalf("working: %d", at)
	}
	if _, ok := a.ended["%1"]; ok {
		t.Fatal("working left the end of the turn behind")
	}
}

// OpenCode 2's screens, drawn after its layout (2.4.5) with made-up text:
// a box with no prompt glyph, the footer under it.
const opencode2Permission = `     + 1 thought
  ┃
  ┃  ⠏ make test
  ┃

     Press ctrl+b to move running work to the background

  ┃
  ┃  △ Permission required
  ┃
  ┃  $ make test
  ┃
  ┃
  ┃   Allow once   Always allow   Reject             ctrl+f fullscreen  ⇆ select  enter confirm
  ┃
`

const opencode2Question = `  ┃  Questions
  ┃
  ┃  Which one should it be?
  ┃
  ┃  1. Red
  ┃     The first of the two
  ┃  2. Blue
  ┃     The second of the two
  ┃  3. Type your own answer
  ┃
  ┃  ↑↓ select  enter submit  esc dismiss
  ┃
`

const opencode2Working = `  ┃
  ┃  Count from one to sixty.
  ┃
  ┃
  ┃
  ┃
  ┃  Build · Some Model OpenCode
  ╹▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀
   ■⬝⬝⬝⬝⬝⬝⬝ esc interrupt                    shift+tab agents  ctrl+p commands
`

const opencode2Done = `     fifty-nine
     sixty
     Build · Some Model · 4.5s · 113.9 tok/s
  ┃
  ┃
  ┃
  ┃  Build · Some Model OpenCode
  ╹▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀
  ~/project:main                              4.1K (2%)  ctrl+p commands
`

// An answer that speaks of a permission is not a prompt for one.
const opencode2Told = `     Permission required
     Allow once is what the first answer is called.
     Build · Some Model · 1.2s · 90.0 tok/s
  ┃
  ┃
  ┃
  ┃  Build · Some Model OpenCode
  ╹▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀
  ~/project:main                              4.1K (2%)  ctrl+p commands
`

// The glyph-led prompt and numbered choices the watcher read for OpenCode
// before: still read. Not captured from a 1.x screen.
const opencode1Idle = `  done.

> 
`

const opencode1Permission = `  Permission required: run make test
  1. Allow once
  2. Always allow
  3. Reject
`
