//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/notmarkopadjen/muxway/internal/colour"
)

// The text listing's last two columns (#444, #445): when the pane's
// harness last ended a turn, and the pane's colour by name. The keypad
// phone reads text, and its directory column is folded to its charset,
// so the hub says the colour: the owner's pin, else the formula over the
// path's own bytes.

// textColsEnv is a host with a preview root: pane 0.0 writable, in
// root/docs; pane 0.1 read-only for every token.
func textColsEnv(t *testing.T) (*env, *tmuxServer, *agentProc, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "work")
	docs := filepath.Join(root, "docs")
	if err := os.MkdirAll(docs, 0o700); err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)
	ts := newTmux(t)
	a := e.pairAgent(host, ts, "--preview", root)
	ts.split("work:0.0")
	e.expose(ts, "work:0.0", "--write")
	e.expose(ts, "work:0.1")
	cdInto(t, ts, "work:0.0", docs)
	return e, ts, a, docs
}

func cdInto(t *testing.T, ts *tmuxServer, target, dir string) {
	t.Helper()
	ts.must("send-keys", "-t", target, "cd '"+dir+"'", "Enter")
	waitFor(t, "the shell in "+filepath.Base(dir), func() bool {
		return strings.TrimSpace(ts.must("display-message", "-p", "-t", target, "#{pane_current_path}")) == dir
	})
}

// pin writes the colour map as one entry, or as none with an empty name.
func (e *env) pin(tok, path, name string) {
	e.t.Helper()
	r := e.get(tok, "/v1/colours")
	expect(e.t, r, http.StatusOK, "the map")
	var m struct {
		Rev uint64 `json:"rev"`
	}
	if err := json.Unmarshal([]byte(r.body), &m); err != nil {
		e.t.Fatalf("the map: %v: %s", err, r.body)
	}
	rev := strconv.FormatUint(m.Rev, 10)
	entries := ""
	if name != "" {
		entries = fmt.Sprintf("%q:%q", path, name)
	}
	expect(e.t, e.putColours(tok, `{"colours":{`+entries+`},"rev":`+rev+`}`), http.StatusOK, "the pin "+name)
}

// another is a colour of the table that is not the formula's for a path.
func another(path string) string {
	if colour.Of(path) == "mint" {
		return "tan"
	}
	return "mint"
}

// 273
func TestSec273_AReadersTextRowTellsNoColourAndNoPin(t *testing.T) {
	e, ts, a, docs := textColsEnv(t)
	full := e.token("full", []string{host + "/*"}, []string{host + "/*"})
	reader := e.token("reader", []string{host + "/*"}, nil)
	waitFor(t, "the writer's directory", func() bool { return e.textRow(full, shell0)[8] == docs })
	// Unpinned, pinned, pinned to none: a reader's rows are the same, and
	// carry no directory and no colour, of the pane it may not write
	// (0.0, for this token) and of the one nobody may (0.1).
	rows := func() string {
		return strings.Join(e.textRow(reader, shell0)[8:], "|") + "\n" + strings.Join(e.textRow(reader, host+"/work/0.1")[8:], "|")
	}
	before := rows()
	for _, name := range []string{another(docs), colour.None} {
		e.pin(full, docs, name)
		if got := e.textRow(full, shell0)[12]; got != name {
			t.Fatalf("the writer's colour after the pin %s: %q", name, got)
		}
		if got := rows(); got != before {
			t.Fatalf("a reader's rows moved with the pin %s:\n%s\n%s", name, before, got)
		}
	}
	for _, addr := range []string{shell0, host + "/work/0.1"} {
		if f := e.textRow(reader, addr); f[8] != "" || f[12] != "" {
			t.Fatalf("a reader's row of %s: %q", addr, f)
		}
	}
	// The writer's own read-only pane says none either.
	if f := e.textRow(full, host+"/work/0.1"); f[8] != "" || f[12] != "" {
		t.Fatalf("the read-only pane's row: %q", f)
	}
	// A turn's end is the read grant's, as in the JSON: the reader has it.
	if _, err := e.notify(a, "--pane", paneIDOf(ts, "work:0.0"), "--kind", "done"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the reader's done_at", func() bool { return e.textRow(reader, shell0)[11] != "" })
	// No token, a wrong one: no listing.
	for _, tok := range []string{"", "mx_wrong"} {
		if r := e.getText(tok, "/v1/panes"); r.status != http.StatusUnauthorized {
			t.Fatalf("the text listing with token %q: %d", tok, r.status)
		}
	}
}

// 274
func TestSec274_AShareCarriesNeitherColumn(t *testing.T) {
	e, _, _, docs := textColsEnv(t)
	full := e.token("full", []string{host + "/*"}, []string{host + "/*"})
	e.pin(full, docs, another(docs))
	_, sh := e.share(full, shell0, `{}`)
	_, cookie := e.open(sh.ID, sh.Password)
	// An observer is no principal: no listing in either mode, and what a
	// share serves names no directory, no colour and no pin.
	if r := e.observe(cookie, "GET", "/v1/panes"); r.status != http.StatusUnauthorized {
		t.Fatalf("an observer's listing: %d", r.status)
	}
	for _, path := range []string{"/pane", "/pane?lines=5"} {
		r := e.observe(cookie, "GET", "/v1/share/"+sh.ID+path)
		// The screen itself may show a path someone typed: that is the
		// pane's content, which a share is for. The fields are what count.
		for _, word := range []string{`"cwd"`, "colour", another(docs)} {
			if strings.Contains(r.body, word) {
				t.Fatalf("a share says %q: %s", word, r.body)
			}
		}
	}
}

// 275
func TestSec275_TheColourIsThePathsOwnWhateverTheCharset(t *testing.T) {
	e, ts, _, docs := textColsEnv(t)
	full := e.token("full", []string{host + "/*"}, []string{host + "/*"})
	dir := filepath.Join(filepath.Dir(docs), "bücher")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	cdInto(t, ts, "work:0.0", dir)
	waitFor(t, "the directory in the listing", func() bool { return e.textRow(full, shell0)[8] == dir })
	row := func(charset string) []string {
		r := e.getText(full, "/v1/panes?charset="+charset)
		expect(t, r, http.StatusOK, "panes "+charset)
		for _, line := range strings.Split(strings.TrimSuffix(r.body, "\n"), "\n") {
			if f := strings.Split(line, "\t"); f[0] == shell0 {
				if len(f) != 13 {
					t.Fatalf("%s: %d columns: %q", charset, len(f), line)
				}
				return f
			}
		}
		t.Fatalf("%s: no row", charset)
		return nil
	}
	// The folded column is no longer the path, and hashing it would give
	// another answer than the path's; the colour column is the path's.
	f := row("ascii")
	if f[8] == dir {
		t.Fatalf("the ascii column is not folded: %q", f[8])
	}
	if f[12] != colour.Of(dir) {
		t.Fatalf("the ascii row's colour: %q, the path's is %q", f[12], colour.Of(dir))
	}
	// A pin on the path as it is holds in every charset.
	e.pin(full, dir, another(dir))
	for _, charset := range []string{"ascii", "latin1", "utf-8"} {
		if got := row(charset)[12]; got != another(dir) {
			t.Fatalf("%s: the pinned colour: %q", charset, got)
		}
	}
}

// 276
func TestFlow276_TheTextRowSaysWhenATurnEnded(t *testing.T) {
	e, ts, a, _ := textColsEnv(t)
	full := e.token("full", []string{host + "/*"}, []string{host + "/*"})
	id := paneIDOf(ts, "work:0.0")
	if got := e.textRow(full, shell0)[11]; got != "" {
		t.Fatalf("done_at before any turn: %q", got)
	}
	if _, err := e.notify(a, "--pane", id, "--kind", "done"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the turn's end", func() bool { return e.textRow(full, shell0)[11] != "" })
	// The same number the JSON gives.
	want, _ := e.doneAt(full, shell0)
	if got := e.textRow(full, shell0)[11]; got != strconv.FormatInt(want, 10) || want == 0 {
		t.Fatalf("done_at: text %q, JSON %d", got, want)
	}
	// The harness works again: the column is empty.
	if _, err := e.notify(a, "--pane", id, "--kind", "working"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "working again", func() bool { return e.textRow(full, shell0)[11] == "" })
}

// 277
func TestFlow277_TheTextRowSaysTheDirectorysColour(t *testing.T) {
	e, ts, _, docs := textColsEnv(t)
	full := e.token("full", []string{host + "/*"}, []string{host + "/*"})
	waitFor(t, "the colour", func() bool { return e.textRow(full, shell0)[12] != "" })
	if got := e.textRow(full, shell0)[12]; got != colour.Of(docs) {
		t.Fatalf("the colour of %s: %q, the formula says %q", docs, got, colour.Of(docs))
	}
	// Outside the roots the row has its directory too (#481), and so
	// that directory's colour.
	cdInto(t, ts, "work:0.0", "/")
	waitFor(t, "the directory outside the roots, and its colour", func() bool {
		f := e.textRow(full, shell0)
		return f[8] == "/" && f[12] == colour.Of("/")
	})
}

// 278
func TestFlow278_APinNoneAndThePinGone(t *testing.T) {
	e, _, _, docs := textColsEnv(t)
	full := e.token("full", []string{host + "/*"}, []string{host + "/*"})
	waitFor(t, "the colour", func() bool { return e.textRow(full, shell0)[12] == colour.Of(docs) })
	for _, step := range []struct{ pin, want string }{
		{another(docs), another(docs)},
		{colour.None, colour.None},
		{"", colour.Of(docs)},
	} {
		e.pin(full, docs, step.pin)
		if got := e.textRow(full, shell0)[12]; got != step.want {
			t.Fatalf("after the pin %q: %q, want %q", step.pin, got, step.want)
		}
	}
}
