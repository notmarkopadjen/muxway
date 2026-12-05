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

// briefHarness is the one AI CLI whose prompt hook hands the hint on.
const briefHarness = "claude"

var briefSum = regexp.MustCompile(`^[0-9a-f]{64}$`)

// BriefSum is how a prompt is told again when its hook fires: the
// SHA-256 of the prompt without the white space at either end (the CLI
// drops what trails), in hex. The hook computes it in its own process,
// so the prompt goes nowhere.
func BriefSum(prompt string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(prompt)))
	return hex.EncodeToString(sum[:])
}

// ClaudePrompt is the prompt a Claude Code UserPromptSubmit payload carries.
func ClaudePrompt(raw []byte) string {
	var in struct {
		Prompt string `json:"prompt"`
	}
	json.Unmarshal(raw, &in)
	return in.Prompt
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
