// Package wire defines the messages on the encrypted channel between hub
// and agent. The hub sends requests, the agent answers them; there is
// nothing else.
package wire

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/notmarkopadjen/muxway/internal/tmux"
)

// Ops the hub may request.
const (
	OpList       = "list"
	OpRead       = "read"
	OpInput      = "input"
	OpResize     = "resize"
	OpSplit      = "split"       // one more pane beside or below Pane
	OpNewSession = "new-session" // a session named Name, marked writable
	OpKillPane   = "kill-pane"   // the hub's undo of a split it may not grant
	OpClosePane  = "close-pane"  // a client closes a writable pane, where the owner allows it
	OpFile       = "file"        // a file for the pane's program, into the agent's inbox
	OpReadFile   = "read-file"   // one file of the inbox back, by name
	OpReadPath   = "read-path"   // a file under the owner's preview roots, by a path as printed
	OpGitStatus  = "git-status"  // the changes of the pane's repository, when it lies under a root
	OpGitDiff    = "git-diff"    // one changed file's diff against the last commit
	OpListDir    = "list-dir"    // the entries of a directory under the roots, the pane's own without a path
	OpAnswer     = "answer"      // a client picks one of the choices a question offered
	OpMail       = "mail"        // a message for the pane's process, into its mailbox, never typed
	OpMailList   = "mail-list"   // the mailbox of a pane, for a reader
	OpReplied    = "replied"     // the hub's word on a reply the agent sent; nothing is answered
	OpLater      = "later"       // the owner parks a pane, or wakes it
	OpAlias      = "alias"       // name a pane, or unname it, for a writer
	OpLast       = "last"        // what the pane's AI CLI said last, where the agent keeps it
)

// Request from hub to agent. Actor is the id of the client token the hub
// acts for, recorded in the agent's audit log.
type Request struct {
	ID    uint64 `json:"id"`
	Op    string `json:"op"`
	Actor string `json:"actor,omitempty"`
	// Hub is the agent's own note of the hub a request came through,
	// where it serves several; never on the wire.
	Hub   string `json:"-"`
	Pane  string `json:"pane,omitempty"`
	Lines int    `json:"lines,omitempty"`
	ANSI  bool   `json:"ansi,omitempty"`
	// Wrapped asks for the rows as the terminal wrapped them; without it a
	// line the terminal wrapped comes back joined, for a reader that rewraps.
	Wrapped bool    `json:"wrapped,omitempty"`
	Text    *string `json:"text,omitempty"`
	Key     string  `json:"key,omitempty"`
	// Read, with input, asks for the pane's screen once the keys landed,
	// as a read with the same Lines, ANSI and Wrapped would give it.
	Read bool `json:"read,omitempty"`
	// Count, with Key, sends it that many times: 1 to MaxKeyCount.
	Count int    `json:"count,omitempty"`
	Mouse *Mouse `json:"mouse,omitempty"`
	// Brief, with Text, says the answer to this prompt will be read on
	// a small screen: the agent has the AI CLI's prompt hook say so.
	Brief bool   `json:"brief,omitempty"`
	Cols  int    `json:"cols,omitempty"`
	Rows  int    `json:"rows,omitempty"`
	Fit   string `json:"fit,omitempty"` // "auto" gives the window back to tmux
	// ActorName and Client, with a resize that sizes, name the fitter for
	// the window's holder: the principal's name and the client's own label.
	ActorName string `json:"actor_name,omitempty"`
	Client    string `json:"client,omitempty"`
	Scope     string `json:"scope,omitempty"` // "" or "pane": size the pane; "window": size its window
	// Layout, with scope "window", is a tmux layout string whose
	// proportions the window takes at the new size.
	Layout string `json:"layout,omitempty"`
	// Arrange: the request means to move panes (an arrangement alone, or
	// a fit that says move) and the hub found the principal may write to
	// every pane of the window. Without it a layout sizes and never moves.
	Arrange bool `json:"arrange,omitempty"`
	// Zoom, with scope "window", shows the pane alone in its window.
	Zoom bool `json:"zoom,omitempty"`
	// Direction of a split: "h" puts the new pane beside Pane, "v" below.
	Direction string `json:"direction,omitempty"`
	// Name of the session to start, or of the inbox file to read.
	Name string `json:"name,omitempty"`
	// Type and Data of a file for the inbox; the agent names it, with
	// Ext, the word the client's name ended in, for a type it does not know.
	Type string `json:"type,omitempty"`
	Ext  string `json:"ext,omitempty"`
	Data []byte `json:"data,omitempty"`
	// Path of a file to preview, as a pane printed it; or of a change to
	// diff, as the status listed it; or, with a split, the directory the
	// new pane starts in, which the agent resolves under its roots.
	Path string `json:"path,omitempty"`
	// Home, with a split, starts the new pane in the home directory of
	// the user the agent runs as. The agent finds it; no path is named.
	// Never together with Path.
	Home bool `json:"home,omitempty"`
	// Start, with a split, names the AI CLI the new pane begins with:
	// one of Starters, a word and never a command. The agent types its
	// own command for it into the new pane's shell.
	Start string `json:"start,omitempty"`
	// Choice, with answer, is the answer picked among the question's choices.
	Choice string `json:"choice,omitempty"`
	// From names the pane an input, an answer or a mail came from,
	// host/pane id, for the audit log and the mail's header; Address is
	// that pane's address when the mail was sent, for the reader.
	From    string `json:"from,omitempty"`
	Address string `json:"address,omitempty"`
	// MailID is the id the hub gave a mail; with replied, Reply is the
	// agent's own id for the reply and Result the code, "" for delivered.
	MailID uint64 `json:"mail_id,omitempty"`
	Reply  uint64 `json:"reply,omitempty"`
	Result string `json:"result,omitempty"`
	// Later, with later, parks the pane or wakes it.
	Later *bool `json:"later,omitempty"`
	// Alias, with alias, is the pane's new name; empty takes the name away.
	Alias string `json:"alias,omitempty"`
}

// Mail is one message held for a pane's process: who sent it, from
// where, the text, and when the process read it.
type Mail struct {
	ID uint64 `json:"id"`
	At int64  `json:"at"`
	// Actor is the token's id, Name its name; a reply has "reply" for both.
	Actor string `json:"actor"`
	Name  string `json:"name"`
	// From is the origin pane as host/%id, Address its address then;
	// empty for a mail from a client that is not a pane.
	From    string `json:"from,omitempty"`
	Address string `json:"address,omitempty"`
	Text    string `json:"text"`
	ReadAt  int64  `json:"read_at,omitempty"`
	ReplyTo uint64 `json:"reply_to,omitempty"`
	// Replied: the pane's process answered this mail already.
	Replied bool `json:"replied,omitempty"`
	// Hub is the agent's own note of the hub a mail came through, kept
	// with the mail and shown to the pane's process; a hub is never
	// sent it.
	Hub string `json:"hub,omitempty"`
}

// Reply is the one other unsolicited message an agent sends: a pane's
// process answers a mail it got. ID is the agent's, so the hub's word
// (OpReplied) finds the waiting process.
type Reply struct {
	ID     uint64 `json:"id"`
	Pane   string `json:"pane"`
	MailID uint64 `json:"mail_id"`
	Text   string `json:"text"`
}

// Mouse is one click or wheel notch at a cell, 1-based.
type Mouse struct {
	Button string `json:"button"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	// Count turns the wheel that many notches in one go; absent, one.
	Count int `json:"count,omitempty"`
}

// MaxWheel bounds Count: a hand's worth of scrolling per request.
const MaxWheel = 50

// Buttons a client may send, with their xterm codes.
var Buttons = map[string]int{"left": 0, "middle": 1, "right": 2, "wheelup": 64, "wheeldown": 65}

// ValidMouse reports whether m is a known button at a cell of a w×h pane.
func ValidMouse(m *Mouse, w, h int) bool {
	if m == nil {
		return false
	}
	code, ok := Buttons[m.Button]
	if m.Count != 0 && (code < 64 || m.Count < 1 || m.Count > MaxWheel) {
		return false
	}
	return ok && m.X >= 1 && m.X <= w && m.Y >= 1 && m.Y <= h
}

// Response from agent to hub.
type Response struct {
	ID      uint64      `json:"id"`
	Error   string      `json:"error,omitempty"`
	Panes   []tmux.Pane `json:"panes,omitempty"`
	Content string      `json:"content,omitempty"`
	// Trimmed is how many blank rows at the bottom of the screen Content
	// leaves out.
	Trimmed int `json:"trimmed,omitempty"`
	// Read, with an input's answer, says Content is the screen the
	// request asked for; an agent without it answers none.
	Read bool `json:"read,omitempty"`
	// Pane is what a split or a new session made.
	Pane *tmux.Pane `json:"pane,omitempty"`
	// Sessions, with a list, says the agent starts sessions for clients.
	Sessions bool `json:"sessions,omitempty"`
	Close    bool `json:"close,omitempty"`
	// Keys, with a list, is the version of key names the agent takes:
	// 2 for modifiers on any key, the keypad and chords (tmux.KeyName).
	Keys int `json:"keys,omitempty"`
	// Repeat, with a list, says the agent takes a count with a key.
	Repeat bool `json:"repeat,omitempty"`
	// Inbox, with a list, says the agent takes files; Path is where one went.
	Inbox bool   `json:"inbox,omitempty"`
	Path  string `json:"path,omitempty"`
	// Type and Data of a file read back.
	Type string `json:"type,omitempty"`
	Data []byte `json:"data,omitempty"`
	// Preview, with a list, says the agent serves files under its roots.
	Preview bool `json:"preview,omitempty"`
	// Ask, with a list, says the agent takes answers to questions; Later
	// that it parks panes for later.
	Ask   bool `json:"ask,omitempty"`
	Later bool `json:"later,omitempty"`
	// Mailbox, with a list, says the agent holds mail for its panes;
	// Unread is a pane's count after a mail; Mail is a mailbox listed.
	Mailbox bool   `json:"mailbox,omitempty"`
	Unread  int    `json:"unread,omitempty"`
	Mail    []Mail `json:"mail,omitempty"`
	// Changes of the pane's repository; Diff of one of them, Binary when
	// git has no text for it, Cut when it was longer than MaxDiff.
	Changes *Changes `json:"changes,omitempty"`
	Diff    string   `json:"diff,omitempty"`
	Binary  bool     `json:"binary,omitempty"`
	Cut     bool     `json:"cut,omitempty"`
	// Dir, with a list, says the agent lists directories under its roots;
	// Listing is one of them. Cwd says a split may name the directory the
	// new pane starts in, under the same roots. Home says a split may
	// start the new pane in the agent's own home directory, roots or not.
	Dir     bool     `json:"dir,omitempty"`
	Cwd     bool     `json:"cwd,omitempty"`
	Home    bool     `json:"home,omitempty"`
	Listing *Listing `json:"listing,omitempty"`
	// Start, with a list, says a split may name an AI CLI to begin the
	// new pane with; Starters are the ones the agent found installed,
	// in the order of the fixed list, and may be none.
	Start    bool     `json:"start,omitempty"`
	Starters []string `json:"starters,omitempty"`
	// Rename, with a list, says the agent names panes for writers.
	Rename bool `json:"rename,omitempty"`
	// Brief, with a list, says the agent takes the wish for a brief
	// answer that an input's text may carry.
	Brief bool `json:"brief,omitempty"`
	// LastAnswers, with a list, says the agent keeps what each pane's AI
	// CLI said last; Last is one pane's, nil when the agent holds none.
	LastAnswers bool  `json:"last_answers,omitempty"`
	Last        *Last `json:"last,omitempty"`
	// Held, with a resize, says the host could not give the pane or the
	// window the size asked: another pane's fit shares the axis, or the
	// floor leaves no room. An agent that does not send it leaves the
	// client to read the size that came back, as clients did before.
	Held bool `json:"held,omitempty"`
	// Move, with a list, says the agent moves panes only for a resize
	// that carries Arrange: a sized layout without it, of another shape
	// than the window, has its layout dropped and its size taken.
	// LayoutDropped, with a resize, says that happened.
	Move          bool `json:"move,omitempty"`
	LayoutDropped bool `json:"layout_dropped,omitempty"`
}

// Last is the last answer of a pane's AI CLI: its text, when the turn
// ended, whether only its end was kept, and whether the turn ended
// with work still running or went on.
type Last struct {
	Text    string `json:"text"`
	At      int64  `json:"at"`
	Cut     bool   `json:"cut,omitempty"`
	Interim bool   `json:"interim,omitempty"`
}

// Listing is a directory under the roots as a client may see it: its
// resolved path and its entries by name and kind.
type Listing struct {
	Path string `json:"path"`
	// Truncated: more than MaxEntries were left out.
	Truncated bool    `json:"truncated,omitempty"`
	Entries   []Entry `json:"entries"`
}

// Entry is one name of a directory. Kind is dir, file or other; a
// symlink has the kind of what it points to, other when that lies
// outside the roots.
type Entry struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// Entries a listing holds at most, and the bytes a listed name may run
// to: a longer one, or one with a control character, is left out.
const (
	MaxEntries   = 2000
	MaxNameBytes = 255
)

// ValidName reports whether a directory entry's name may be listed:
// UTF-8, no control characters, at most MaxNameBytes.
func ValidName(s string) bool {
	return s != "" && len(s) <= MaxNameBytes && ValidPath(s)
}

// Changes is git's view of a repository: its root, its branch, how far
// it is from its upstream, and every changed path with its kind.
type Changes struct {
	Root   string `json:"root"`
	Branch string `json:"branch"`
	Ahead  int    `json:"ahead,omitempty"`
	Behind int    `json:"behind,omitempty"`
	// Truncated: more than MaxChanges were left out.
	Truncated bool     `json:"truncated,omitempty"`
	Entries   []Change `json:"entries"`
}

// Change is one path of a repository that differs from its last commit.
type Change struct {
	Path string `json:"path"`
	// From is the old path of a rename.
	From string `json:"from,omitempty"`
	// Kind is one of added, modified, deleted, renamed, untracked, conflict.
	Kind   string `json:"kind"`
	Staged bool   `json:"staged,omitempty"`
}

// KeyGrammar is the key names this build takes, as Response.Keys says.
const KeyGrammar = 2

// Errors an agent returns. They are codes, never details.
const (
	ErrNotExposed   = "not_exposed"
	ErrReadOnly     = "read_only"
	ErrBadInput     = "bad_input"
	ErrUnknownOp    = "unknown_op"
	ErrTmux         = "tmux_error"
	ErrRateLimit    = "rate_limited"
	ErrNotAllowed   = "not_allowed" // the agent does not start sessions
	ErrExists       = "exists"
	ErrTooMany      = "too_many"
	ErrInboxFull    = "inbox_full"
	ErrNoFile       = "no_file"        // no such file in the inbox
	ErrNoQuestion   = "no_question"    // an answer for a pane with no question pending
	ErrMailboxFull  = "mailbox_full"   // MaxMailbox mails held for the pane
	ErrNoMail       = "no_mail"        // a reply to a mail the pane does not hold, or the hub forgot
	ErrNoOrigin     = "no_origin"      // a reply to a mail that came from no pane
	ErrReplied      = "replied"        // a second reply to the same mail
	ErrReplyToReply = "reply_to_reply" // a reply to a reply: one message back, not a thread
	ErrAliasTaken   = "alias_taken"    // another pane of the host has the name
)

// ValidAlias reports whether s may name a pane: 1 to 32 of a-z, 0-9 and -,
// the same rule as a host's name, so an alias fits an address.
func ValidAlias(s string) bool {
	if len(s) < 1 || len(s) > 32 {
		return false
	}
	for _, c := range []byte(s) {
		if !('a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// Limits shared by hub and agent.
const (
	MaxLines         = 2000
	MaxTextBytes     = 4096
	MaxKeyCount      = 50 // a key sent this many times in one request
	MinCols, MaxCols = 20, 500
	MinRows, MaxRows = 5, 300
	MaxLayoutBytes   = 2048
	// MaxClientRunes bounds a fitter's client label.
	MaxClientRunes = 32
	MaxPathBytes   = 1024
	// Panes a window may be split into, and sessions an agent starts for
	// clients, over its lifetime's live ones.
	MaxPanesPerWindow = 8
	MaxClientSessions = 32
	// A file for the inbox, and the largest message that may carry one;
	// every other message stays under MaxMessage.
	MaxFile        = 8 << 20
	MaxFileMessage = 12 << 20
	MaxMessage     = 1 << 20
	// Changes a status lists, and the bytes a diff may run to.
	MaxChanges = 2000
	MaxDiff    = 1 << 20
	// A mail's length in characters, and how many a pane holds.
	MaxMailChars = 4000
	MaxMailbox   = 50
)

// ValidMail reports whether a text may be mailed to a pane: UTF-8 without
// control characters but newline and tab, 1 to MaxMailChars characters.
func ValidMail(s string) bool {
	n := 0
	for _, r := range s {
		n++
		if r == '\n' || r == '\t' {
			continue
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || r == 0xfffd {
			return false
		}
	}
	return n >= 1 && n <= MaxMailChars
}

// A session a client starts has a short name of its own.
var sessionName = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)

// ValidSessionName reports whether a client may name a session so.
func ValidSessionName(s string) bool { return sessionName.MatchString(s) }

// ValidDirection reports whether a split direction is one of the two.
func ValidDirection(s string) bool { return s == "h" || s == "v" }

// ValidSize reports whether a window may be resized to cols by rows.
// ValidClient is a fitter's label as the clients may show it: one to
// MaxClientRunes printable characters, no blank at either end.
func ValidClient(s string) bool {
	n := 0
	for _, r := range s {
		n++
		if n > MaxClientRunes || !unicode.IsPrint(r) {
			return false
		}
	}
	return n > 0 && s == strings.TrimSpace(s)
}

func ValidSize(cols, rows int) bool {
	return cols >= MinCols && cols <= MaxCols && rows >= MinRows && rows <= MaxRows
}

// ValidText reports whether text may be typed into a pane: UTF-8 without
// control characters (C0, DEL, C1), at most MaxTextBytes. The newline is
// the one exception: a text with one is pasted, not typed.
func ValidText(s string) bool {
	if len(s) == 0 || len(s) > MaxTextBytes {
		return false
	}
	for _, r := range s {
		if r == '\n' {
			continue
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || r == 0xfffd {
			return false
		}
	}
	return true
}

// Kinds of attention a pane can ask for, and the one that clears it.
const (
	KindQuestion   = "question"
	KindPermission = "permission"
	KindIdle       = "idle"
	KindDone       = "done"
	KindWorking    = "working"
)

// MaxEventText caps the text that travels with an event, in characters.
const MaxEventText = 200

// A question's fixed answers: how many at most, how long each, and what a
// choice may not contain (the text-mode separator).
const (
	MinChoices   = 2
	MaxChoices   = 8
	MaxChoiceLen = 40
)

// ValidChoice is one answer as a client may pick it: clean, 1 to
// MaxChoiceLen characters, without the separator.
func ValidChoice(s string) bool {
	n := len([]rune(s))
	return n >= 1 && n <= MaxChoiceLen && CleanText(s) == s && !strings.Contains(s, "|")
}

// ValidChoices is a question's list: MinChoices to MaxChoices distinct
// valid choices.
func ValidChoices(cs []string) bool {
	if len(cs) < MinChoices || len(cs) > MaxChoices {
		return false
	}
	seen := map[string]bool{}
	for _, c := range cs {
		if !ValidChoice(c) || seen[c] {
			return false
		}
		seen[c] = true
	}
	return true
}

// KnownKind reports whether a kind is one of the fixed list.
func KnownKind(k string) bool {
	switch k {
	case KindQuestion, KindPermission, KindIdle, KindDone, KindWorking:
		return true
	}
	return false
}

// Event is the one unsolicited message an agent sends: something happened
// in an exposed pane. It carries the pane as listed so the hub can check
// grants without a round trip. The host is the connection's, never a
// field here.
type Event struct {
	Pane tmux.Pane `json:"pane"`
	Kind string    `json:"kind"`
	Text string    `json:"text,omitempty"`
}

// Notice is a message from agent to hub: a response to a request, or an
// event when there is no id.
type Notice struct {
	Response
	Event *Event `json:"event,omitempty"`
	Reply *Reply `json:"reply,omitempty"`
}

// CleanText makes free text safe to travel and display: control characters
// become spaces, runs of blanks collapse, the result is trimmed and cut to
// MaxEventText characters.
func CleanText(s string) string {
	var b []rune
	space := true
	for _, r := range s {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || r == 0xfffd || r == ' ' {
			if !space {
				b = append(b, ' ')
				space = true
			}
			continue
		}
		b = append(b, r)
		space = false
	}
	if len(b) > 0 && b[len(b)-1] == ' ' {
		b = b[:len(b)-1]
	}
	if len(b) > MaxEventText {
		b = b[:MaxEventText]
	}
	return string(b)
}

// ValidEventText is what the hub accepts: already clean, within the cap.
func ValidEventText(s string) bool {
	return CleanText(s) == s && len([]rune(s)) <= MaxEventText
}
