package agent

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"time"
)

// BriefHint is what a prompt sent with the wish for a brief answer adds
// to the AI CLI's context, through its prompt hook. The words are the
// host's: no client text ever reaches them.
const BriefHint = "The reader of this answer is on a small screen. For this prompt, " +
	"answer in two or three sentences where that is enough; take the room a full answer needs when one is asked for."

const (
	briefDraftMax   = 64 << 10  // bytes of a prompt being typed, per pane
	briefPendingMax = 8         // submitted prompts waiting for their hook, per pane
	briefPendingFor = time.Hour // a prompt may wait in the CLI's queue behind a long turn
)

// briefHarnesses are the AI CLIs whose prompt hook hands the hint on,
// by the name the watcher knows each under.
var briefHarnesses = map[string]bool{
	"claude": true, "codex": true, "gemini": true, "copilot": true, "agy": true, "opencode": true,
}

var briefSum = regexp.MustCompile(`^[0-9a-f]{64}$`)

// BriefSum is how a prompt is told again when its hook fires: the
// SHA-256 of the prompt without the white space at either end (the CLI
// drops what trails), in hex. The hook computes it in its own process,
// so the prompt goes nowhere.
func BriefSum(prompt string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(prompt)))
	return hex.EncodeToString(sum[:])
}

// HookPrompt is the prompt a harness's hook payload carries when a
// prompt is submitted; ok is false for any other event, for a payload
// that is not that harness's and for an empty prompt.
//
//	claude-code, codex, copilot  UserPromptSubmit {prompt}
//	gemini                       BeforeAgent {prompt}
//	agy                          PreInvocation {lastUserInput}; the payload
//	                             of an older CLI does not name its event
//	opencode                     {prompt}, which muxway's plugin writes
func HookPrompt(harness string, raw []byte) (prompt string, ok bool) {
	var in struct {
		Event    string `json:"hook_event_name"`
		AgyEvent string `json:"hookEventName"`
		Prompt   string `json:"prompt"`
		Last     string `json:"lastUserInput"`
	}
	if json.Unmarshal(raw, &in) != nil {
		return "", false
	}
	switch harness {
	case "claude-code", "codex", "copilot":
		ok = in.Event == "UserPromptSubmit"
	case "gemini":
		ok = in.Event == "BeforeAgent"
	case "agy":
		in.Prompt = in.Last
		ok = in.AgyEvent == "" || in.AgyEvent == "PreInvocation"
	case "opencode":
		ok = true
	}
	if !ok || strings.TrimSpace(in.Prompt) == "" {
		return "", false
	}
	return in.Prompt, true
}

// BriefOutput is the hint in the shape a harness's prompt hook hands
// its model added context in. Claude Code and Codex take plain text;
// the others read JSON alone. Every word of it is the host's.
func BriefOutput(harness, hint string) string {
	var v any
	switch harness {
	case "gemini":
		v = map[string]any{"hookSpecificOutput": map[string]string{"hookEventName": "BeforeAgent", "additionalContext": hint}}
	case "copilot":
		// Its releases read the field at the top; the form it shares
		// with Claude Code nests it. Both say the same.
		v = map[string]any{
			"additionalContext":  hint,
			"hookSpecificOutput": map[string]string{"hookEventName": "UserPromptSubmit", "additionalContext": hint},
		}
	case "agy":
		// Dropped after the turn, as the hint is for this prompt.
		v = map[string]any{"injectSteps": []map[string]string{{"ephemeralMessage": hint}}}
	default:
		return hint + "\n"
	}
	raw, _ := json.Marshal(v)
	return string(raw) + "\n"
}

// briefs remembers, per pane, the prompt a client is typing with the
// wish for a brief answer and the prompts it submitted that way, until
// the CLI's hook asks for each. In memory only: the draft is the text
// itself, the submitted ones are hashes.
type briefs struct {
	mu    sync.Mutex
	panes map[string]*briefPane
}

type briefPane struct {
	draft   string
	spoiled bool // the draft outgrew its room: nothing is filed at Enter
	pending []briefEntry
}

type briefEntry struct {
	sum   string
	until time.Time
}

func (b *briefs) pane(id string) *briefPane {
	if b.panes == nil {
		b.panes = map[string]*briefPane{}
	}
	p := b.panes[id]
	if p == nil {
		p = &briefPane{}
		b.panes[id] = p
	}
	return p
}

// sweep drops what ran out, and the panes that hold nothing.
func (b *briefs) sweep(now time.Time) {
	for id, p := range b.panes {
		keep := p.pending[:0]
		for _, e := range p.pending {
			if now.Before(e.until) {
				keep = append(keep, e)
			}
		}
		p.pending = keep
		if p.draft == "" && !p.spoiled && len(p.pending) == 0 {
			delete(b.panes, id)
		}
	}
}

// typed takes a text that went into the pane with the wish.
func (b *briefs) typed(id, text string, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.pane(id)
	if p.spoiled || len(p.draft)+len(text) > briefDraftMax {
		p.draft, p.spoiled = "", true
	} else {
		p.draft += text
	}
	b.sweep(now)
}

// other is any input that is not a text with the wish and not Enter:
// the prompt in the box is no longer the draft.
func (b *briefs) other(id string, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if p := b.panes[id]; p != nil {
		p.draft, p.spoiled = "", false
	}
	b.sweep(now)
}

// entered files the draft as submitted; the oldest gives way to a ninth.
func (b *briefs) entered(id string, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if p := b.panes[id]; p != nil {
		if draft := strings.TrimSpace(p.draft); draft != "" && !p.spoiled {
			p.pending = append(p.pending, briefEntry{BriefSum(draft), now.Add(briefPendingFor)})
			if over := len(p.pending) - briefPendingMax; over > 0 {
				p.pending = append(p.pending[:0], p.pending[over:]...)
			}
		}
		p.draft, p.spoiled = "", false
	}
	b.sweep(now)
}

// take says whether the pane has a submitted prompt with this sum, and
// forgets it: a hint is given once.
func (b *briefs) take(id, sum string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sweep(now)
	p := b.panes[id]
	if p == nil {
		return false
	}
	for i, e := range p.pending {
		if subtle.ConstantTimeCompare([]byte(e.sum), []byte(sum)) == 1 {
			p.pending = append(p.pending[:i], p.pending[i+1:]...)
			return true
		}
	}
	return false
}
