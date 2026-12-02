// Package colour works out the colour a directory carries, from its path
// alone. A pane takes the colour of the directory it runs in, so several
// agent sessions tell themselves apart at a glance; nothing is stored for
// it, so two clients that never met agree. The formula and the table are
// the public contract: docs/ui-guideline.md §1.5 writes them down with
// worked examples, and every client implements the same twelve lines.
package colour

import (
	"strings"

	"github.com/notmarkopadjen/muxway/internal/wire"
)

// Names is the table, in the order the index runs. The band from red to
// red-orange is left out on purpose: the talk hue means two panes
// chained and the alert red means an error, and neither may be read as
// a directory.
var Names = []string{
	"gold", "lemon", "lime", "green", "mint",
	"cyan", "azure", "blue", "violet", "magenta",
	"pink", "tan",
}

// None pins "no colour" on a directory the formula would colour.
const None = "none"

// Normalise is the path as the formula hashes it: one trailing slash
// removed, unless the path is the root. Nothing else — no case folding,
// no `~` expansion, no symbolic link resolved.
func Normalise(path string) string {
	if len(path) > 1 && strings.HasSuffix(path, "/") {
		return path[:len(path)-1]
	}
	return path
}

// Hash is FNV-1a, 32 bit, over the normalised path's UTF-8 bytes.
func Hash(path string) uint32 {
	h := uint32(2166136261)
	for _, b := range []byte(Normalise(path)) {
		h ^= uint32(b)
		h *= 16777619
	}
	return h
}

// Index is the table entry a path falls on.
func Index(path string) int {
	return int(Hash(path) % uint32(len(Names)))
}

// Of is the name of a path's colour. An empty path has none: a pane
// without a directory keeps the ink it has.
func Of(path string) string {
	if path == "" {
		return ""
	}
	return Names[Index(path)]
}

// ValidName says whether a value a client sent is one of the table's
// names or `none`. Anything else is refused; nothing is guessed.
func ValidName(name string) bool {
	if name == None {
		return true
	}
	for _, n := range Names {
		if n == name {
			return true
		}
	}
	return false
}

// ValidPath says whether a key a client sent may be stored: an absolute
// path of at most wire.MaxPathBytes bytes, valid UTF-8, no control
// character, no empty segment and no `.` or `..` segment. A path is
// never resolved, opened or sent to a host, but it is kept, so it is
// kept in one shape only.
func ValidPath(path string) bool {
	if !strings.HasPrefix(path, "/") || !wire.ValidPath(path) {
		return false
	}
	if path == "/" {
		return true
	}
	if strings.HasSuffix(path, "/") {
		return false
	}
	for _, seg := range strings.Split(path[1:], "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}
