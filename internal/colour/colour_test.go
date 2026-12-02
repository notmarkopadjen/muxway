package colour

import (
	"strings"
	"testing"

	"github.com/notmarkopadjen/muxway/internal/wire"
)

// The worked examples of docs/ui-guideline.md §1.5. A client in another
// language is checked against these same seven.
func TestWorkedExamples(t *testing.T) {
	for _, c := range []struct {
		path  string
		hash  uint32
		index int
		name  string
	}{
		{"/home/alice/src/muxway", 0x97146dcd, 5, "cyan"},
		{"/home/alice/src/muxway/web", 0xb9a82070, 8, "violet"},
		{"/home/alice/src/app", 0x6d61a597, 3, "green"},
		{"/home/alice", 0x9b3a5b7a, 6, "azure"},
		{"/", 0x2a0c975e, 2, "lime"},
		{"/srv/www", 0x3128c48f, 11, "tan"},
		{"/home/bob/notes", 0x6312890b, 7, "blue"},
	} {
		if got := Hash(c.path); got != c.hash {
			t.Errorf("Hash(%q) = %#x, want %#x", c.path, got, c.hash)
		}
		if got := Index(c.path); got != c.index {
			t.Errorf("Index(%q) = %d, want %d", c.path, got, c.index)
		}
		if got := Of(c.path); got != c.name {
			t.Errorf("Of(%q) = %q, want %q", c.path, got, c.name)
		}
	}
}

func TestNormalise(t *testing.T) {
	if Of("/home/alice/src/app/") != Of("/home/alice/src/app") {
		t.Error("a trailing slash changed the colour")
	}
	if Normalise("/") != "/" {
		t.Error("the root lost its slash")
	}
	if Normalise("/a//") != "/a/" {
		t.Error("more than one trailing slash was taken")
	}
	// The hash is over bytes, so a path outside ASCII hashes as its UTF-8.
	if Hash("/home/alice/données") != Hash(string([]byte("/home/alice/données"))) {
		t.Error("the hash is not over the path's bytes")
	}
	if Of("") != "" {
		t.Error("a pane without a directory took a colour")
	}
}

// Every entry of the table is reachable, and the formula spreads paths
// over all twelve: a table a client cannot see all of is a table that
// teaches nothing.
func TestTableIsCovered(t *testing.T) {
	seen := map[int]bool{}
	for i := 0; i < 2000; i++ {
		seen[Index("/home/alice/src/p"+string(rune('a'+i%26))+string(rune('a'+i/26%26))+string(rune('a'+i/676%26)))] = true
	}
	if len(seen) != len(Names) {
		t.Errorf("%d entries of %d reached", len(seen), len(Names))
	}
}

func TestValidName(t *testing.T) {
	for _, n := range append(append([]string{}, Names...), None) {
		if !ValidName(n) {
			t.Errorf("ValidName(%q) = false", n)
		}
	}
	for _, n := range []string{"", "GOLD", "red", "#ffc247", "none ", "gold\n", "nonenone"} {
		if ValidName(n) {
			t.Errorf("ValidName(%q) = true", n)
		}
	}
}

func TestValidPath(t *testing.T) {
	for _, p := range []string{"/", "/home/alice", "/home/alice/src/app", "/home/alice/données"} {
		if !ValidPath(p) {
			t.Errorf("ValidPath(%q) = false", p)
		}
	}
	long := "/" + strings.Repeat("a", wire.MaxPathBytes)
	for _, p := range []string{"", "home/alice", "../etc", "/home/../etc", "/home/./x", "/home//x", "/home/alice/", "/home/\x00alice", "/home/\nalice", long} {
		if ValidPath(p) {
			t.Errorf("ValidPath(%q) = true (%d bytes)", p, len(p))
		}
	}
	if !ValidPath("/" + strings.Repeat("a", wire.MaxPathBytes-1)) {
		t.Error("a path of exactly the cap was refused")
	}
}
