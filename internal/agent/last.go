package agent

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/notmarkopadjen/muxway/internal/wire"
)

// The last answer of a pane: what its AI CLI said when its turn ended,
// handed over by the turn-ended hook and kept, one per pane and in
// memory only, by an agent started with --last-answers. A reader that
// may read the pane asks for it. An agent without the flag keeps none.

// MaxAnswer bounds an answer in bytes. A longer one keeps its end,
// which is where an answer concludes.
const MaxAnswer = 16 << 10

type lastAnswer struct {
	text         string
	at           int64
	cut, interim bool
}

// CleanAnswer makes a model's answer fit to keep and to serve as text:
// newlines and tabs stay, every other control character goes, a line's
// trailing blanks go, and what is longer than MaxAnswer is cut to its
// end at a rune boundary.
func CleanAnswer(s string) (text string, cut bool) {
	var b strings.Builder
	for _, r := range strings.ReplaceAll(s, "\r\n", "\n") {
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || r == utf8.RuneError:
		default:
			b.WriteRune(r)
		}
	}
	lines := strings.Split(b.String(), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	text = strings.Trim(strings.Join(lines, "\n"), "\n")
	if len(text) > MaxAnswer {
		text = text[len(text)-MaxAnswer:]
		for len(text) > 0 && !utf8.RuneStart(text[0]) {
			text = text[1:]
		}
		text = strings.TrimLeft(text, "\n")
		cut = true
	}
	return text, cut
}

// HookAnswer is the answer a harness's turn-ended payload carries,
// cleaned and cut; "" for a payload without one and for a harness
// whose hook hands none over.
func HookAnswer(harness string, raw []byte) (text string, cut bool) {
	if harness != "claude-code" && harness != "codex" {
		return "", false
	}
	var in struct {
		Event  string `json:"hook_event_name"`
		Answer string `json:"last_assistant_message"`
	}
	if json.Unmarshal(raw, &in) != nil || in.Event != "Stop" {
		return "", false
	}
	return CleanAnswer(in.Answer)
}

// keepAnswer keeps a turn's answer for its pane. The caller holds the
// lock and has found the pane exposed.
func (a *Agent) keepAnswer(paneID string, req NotifyRequest) {
	if !a.cfg.LastAnswers || req.Answer == "" {
		return
	}
	text, cut := CleanAnswer(req.Answer)
	if text == "" {
		return
	}
	if a.answers == nil {
		a.answers = map[string]lastAnswer{}
	}
	// A turn that ended with work still running, or that goes on, is
	// reported as working: what it said is not its last word.
	interim := req.Kind == wire.KindWorking
	a.answers[paneID] = lastAnswer{text: text, at: time.Now().Unix(), cut: cut || req.Cut, interim: interim}
	a.log.Info("last answer kept", "pane", paneID, "bytes", len(text), "interim", interim)
}

// last answers a reader with the pane's kept answer; nil when there is
// none, and the hub reads the screen instead.
func (a *Agent) last(ctx context.Context, paneID string) (*wire.Last, string) {
	panes, _, err := a.listShared(ctx, listShared)
	if err != nil {
		return nil, wire.ErrTmux
	}
	if _, ok := a.findIn(panes, paneID); !ok {
		return nil, wire.ErrNotExposed
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	k, ok := a.answers[paneID]
	if !ok || !a.cfg.LastAnswers {
		return nil, ""
	}
	return &wire.Last{Text: k.text, At: k.at, Cut: k.cut, Interim: k.interim}, ""
}
