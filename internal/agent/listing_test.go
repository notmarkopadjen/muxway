package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/notmarkopadjen/muxway/internal/tmux"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

// A root with the shapes a listing must handle: a directory, a file, a
// name with a space, one with a quote, secrets, hidden entries, links in
// and out, and names a client could never type.
func listingRoot(t *testing.T) (root, home, other string) {
	t.Helper()
	base := t.TempDir()
	root = filepath.Join(base, "work")
	home = filepath.Join(base, "home")
	other = filepath.Join(base, "elsewhere")
	for _, d := range []string{
		filepath.Join(root, "docs", "plans"), filepath.Join(root, "a b"), filepath.Join(root, ".git"),
		filepath.Join(root, ".github"), filepath.Join(root, ".ssh"), filepath.Join(home, "notes"), other,
	} {
		os.MkdirAll(d, 0o700)
	}
	write := func(p string) { os.WriteFile(p, []byte("x\n"), 0o600) }
	write(filepath.Join(root, "notes.md"))
	write(filepath.Join(root, "it's.txt"))
	write(filepath.Join(root, "key.pem"))
	write(filepath.Join(root, ".env"))
	write(filepath.Join(root, ".github", "ci.yml"))
	write(filepath.Join(root, "docs", "plans", "a.md"))
	write(filepath.Join(root, "bad\nname"))
	write(filepath.Join(root, strings.Repeat("n", 300)))
	write(filepath.Join(home, "notes", "todo.txt"))
	write(filepath.Join(other, "o.txt"))
	os.Symlink(filepath.Join(root, "docs"), filepath.Join(root, "link-in"))
	os.Symlink(other, filepath.Join(root, "link-out"))
	os.Symlink(filepath.Join(other, "o.txt"), filepath.Join(root, "file-out"))
	return root, home, other
}

func TestResolveDir(t *testing.T) {
	root, home, other := listingRoot(t)
	roots := []string{root}
	cwd := filepath.Join(root, "docs")
	for _, c := range []struct {
		path, want string
		hidden     bool
	}{
		{"", cwd, false},
		{".", cwd, false},
		{"plans", filepath.Join(cwd, "plans"), false},
		{"./plans/", filepath.Join(cwd, "plans"), false},
		{"..", root, false},
		{root, root, false},
		{"../link-in", cwd, false},
		{"../.github", filepath.Join(root, ".github"), true},
		{"~/notes", filepath.Join(home, "notes"), false},
	} {
		rs := roots
		if strings.HasPrefix(c.path, "~") {
			rs = []string{root, home}
		}
		got, err := resolveDir(rs, c.hidden, cwd, home, c.path)
		if err != nil || got != c.want {
			t.Errorf("%q: got %q, %v; want %q", c.path, got, err, c.want)
		}
	}
	for _, c := range []struct {
		path   string
		hidden bool
	}{
		{"../..", false}, {"/etc", false}, {other, false}, {"../.git", true}, {"../.ssh", true},
		{"../.github", false}, {"plans/a.md", false}, {"../link-out", false}, {"../file-out", false},
		{"nothere", false}, {"~/notes", false}, {"a\x00b", false}, {strings.Repeat("a/", 600), false},
	} {
		if got, err := resolveDir(roots, c.hidden, cwd, home, c.path); err == nil {
			t.Errorf("%q: resolved to %q", c.path, got)
		}
	}
	if _, err := resolveDir(roots, false, "", home, ""); err == nil {
		t.Error("no cwd resolved")
	}
}

func kinds(entries []wire.Entry) map[string]string {
	m := map[string]string{}
	for _, e := range entries {
		m[e.Name] = e.Kind
	}
	return m
}

func TestReadDir(t *testing.T) {
	root, _, _ := listingRoot(t)
	roots := []string{root}
	entries, truncated := readDir(roots, false, root)
	if truncated {
		t.Fatal("truncated")
	}
	want := map[string]string{
		"a b": "dir", "docs": "dir", "it's.txt": "file", "notes.md": "file",
		"link-in": "dir", "link-out": "other", "file-out": "other",
	}
	got := kinds(entries)
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for n, k := range want {
		if got[n] != k {
			t.Errorf("%s: %q, want %q", n, got[n], k)
		}
	}
	for i := 1; i < len(entries); i++ {
		if entries[i-1].Name >= entries[i].Name {
			t.Fatalf("not sorted: %v", entries)
		}
	}
	// Hidden entries need the flag; the secret ones never show.
	got = kinds(must(readDir(roots, true, root)))
	if got[".github"] != "dir" || got[".git"] != "" || got[".env"] != "" || got["key.pem"] != "" || got[".ssh"] != "" {
		t.Errorf("with hidden: %v", got)
	}
	// Past the cap the listing says so.
	many := filepath.Join(root, "many")
	os.MkdirAll(many, 0o700)
	for i := 0; i <= wire.MaxEntries; i++ {
		os.WriteFile(filepath.Join(many, fmt.Sprintf("f%04d", i)), nil, 0o600)
	}
	entries, truncated = readDir(roots, false, many)
	if len(entries) != wire.MaxEntries || !truncated {
		t.Fatalf("%d entries, truncated %v", len(entries), truncated)
	}
	if entries, _ := readDir(roots, false, filepath.Join(root, "nothere")); entries != nil {
		t.Fatal("a missing directory listed")
	}
}

func must(entries []wire.Entry, _ bool) []wire.Entry { return entries }

// A pane's directory is said wherever it lies: the roots govern what a
// client may read, not whether a writer hears where their shell stands
// (#481). Links are resolved; a directory that is gone, or not a path a
// client could send back, is not said.
func TestCwdFor(t *testing.T) {
	root, home, other := listingRoot(t)
	real := func(p string) string {
		r, err := filepath.EvalSymlinks(p)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	docs := real(filepath.Join(root, "docs"))
	gone := filepath.Join(root, "gone")
	os.MkdirAll(gone, 0o700)
	os.Remove(gone)
	odd := filepath.Join(root, "odd\x01dir")
	os.MkdirAll(odd, 0o700)
	cases := []struct {
		command, path, want string
	}{
		{"bash", docs, docs},
		{"zsh", root, real(root)},
		{"fish", filepath.Join(root, "link-in"), docs},
		{"vim", docs, docs},
		{"claude", docs, docs},
		{"claude", other, real(other)},
		{"bash", other, real(other)},
		{"bash", filepath.Join(root, "link-out"), real(other)},
		{"bash", filepath.Join(root, ".git"), real(filepath.Join(root, ".git"))},
		{"bash", home, real(home)},
		{"bash", "/", "/"},
		{"bash", gone, ""},
		{"bash", odd, ""},
		{"bash", "relative", ""},
		{"bash", "", ""},
	}
	// The roots change nothing: with one, with another, with none.
	for _, a := range []*Agent{
		{cfg: Config{Preview: []string{root}}},
		{cfg: Config{Preview: []string{home}}},
		{},
	} {
		for _, c := range cases {
			if got := a.cwdFor(tmux.Pane{Command: c.command, Path: c.path}); got != c.want {
				t.Errorf("roots %v, %s in %q: %q, want %q", a.cfg.Preview, c.command, c.path, got, c.want)
			}
		}
	}
}

// The directory a split may name: under a root, resolved; anything else
// refused with the one code, and no roots means no directory at all.
func TestSplitDir(t *testing.T) {
	root, _, other := listingRoot(t)
	a := &Agent{cfg: Config{Preview: []string{root}}}
	docs := filepath.Join(root, "docs")
	src := tmux.Pane{Command: "bash", Path: docs}
	for _, c := range []struct{ path, want, code string }{
		{"", "", ""},
		{root, root, ""},
		{docs, docs, ""},
		{filepath.Join(root, "link-in"), docs, ""},
		{other, "", wire.ErrBadInput},
		{filepath.Join(root, "link-out"), "", wire.ErrBadInput},
		{filepath.Join(root, ".git"), "", wire.ErrBadInput},
		{filepath.Join(root, "notes.md"), "", wire.ErrBadInput},
		{filepath.Join(root, "nothere"), "", wire.ErrBadInput},
		{"plans", "", wire.ErrBadInput},
		{docs + "/../..", "", wire.ErrBadInput},
		{docs + "/", "", wire.ErrBadInput},
		{"~", "", wire.ErrBadInput},
		{"docs\x00", "", wire.ErrBadInput},
		{"/" + strings.Repeat("d", wire.MaxPathBytes), "", wire.ErrBadInput},
	} {
		dir, code := a.splitDir(src, c.path, false)
		if dir != c.want || code != c.code {
			t.Errorf("%q: %q %q, want %q %q", c.path, dir, code, c.want, c.code)
		}
	}
	// A pane whose directory is unknown, and an agent with no roots: a
	// split may name nothing.
	if _, code := a.splitDir(tmux.Pane{Command: "bash"}, docs, false); code != wire.ErrBadInput {
		t.Errorf("without the source's own directory: %q", code)
	}
	none := &Agent{}
	if _, code := none.splitDir(src, docs, false); code != wire.ErrBadInput {
		t.Errorf("without roots: %q", code)
	}
	if dir, code := none.splitDir(src, "", false); dir != "" || code != "" {
		t.Errorf("without roots and without a directory: %q %q", dir, code)
	}
}

// Home is this user's own home directory, found here: it needs no root,
// it is never a path a client named, and with a path it is refused.
func TestSplitDirHome(t *testing.T) {
	root, _, other := listingRoot(t)
	t.Setenv("HOME", other)
	src := tmux.Pane{Command: "bash", Path: filepath.Join(root, "docs")}
	for name, a := range map[string]*Agent{
		"with roots":    {cfg: Config{Preview: []string{root}}},
		"without roots": {},
	} {
		if dir, code := a.splitDir(src, "", true); dir != other || code != "" {
			t.Errorf("%s: %q %q, want %q", name, dir, code, other)
		}
		if _, code := a.splitDir(src, root, true); code != wire.ErrBadInput {
			t.Errorf("%s, home and a path: %q", name, code)
		}
	}
	a := &Agent{}
	// An unset HOME is not among them: the user database answers then
	// (TestHomeDir).
	for _, home := range []string{"relative", filepath.Join(other, "nothere"), filepath.Join(root, "notes.md")} {
		t.Setenv("HOME", home)
		if dir, code := a.splitDir(src, "", true); dir != "" || code != wire.ErrBadInput {
			t.Errorf("home %q: %q %q", home, dir, code)
		}
	}
}
