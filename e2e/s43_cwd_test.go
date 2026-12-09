//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// A pane's directory is listed to its writers wherever it lies (#481):
// the preview roots decide what a client may read, not whether a writer
// is told where their own shell stands. Preview, the directory listing
// and a split that names a directory still resolve under the roots.

// outsideEnv is whereEnv with the writable pane's shell moved outside
// every root.
func outsideEnv(t *testing.T) (e *env, ts *tmuxServer, outside string) {
	t.Helper()
	e, ts, _, _, outside = whereEnv(t)
	ts.must("send-keys", "-t", "work:0.0", "cd "+outside, "Enter")
	waitFor(t, "the shell outside the root", func() bool { return ts.pathOf("work:0.0") == outside })
	return e, ts, outside
}

// 295
func TestSec295_ADirectoryOutsideTheRootsIsListedToItsWritersOnly(t *testing.T) {
	e, _, outside := outsideEnv(t)
	writer := e.token("writer", []string{host + "/*"}, []string{host + "/*"})
	reader := e.token("reader", []string{host + "/*"}, nil)
	// The writer hears it, in the listing and in the pane's own read.
	waitFor(t, "the directory listed", func() bool { return cwdListed(t, e, writer, e.paneIDAt(writer, shell0)) == outside })
	if one := e.get(writer, "/v1/panes/"+shell0).body; !strings.Contains(one, `"cwd":"`+outside+`"`) {
		t.Fatalf("the pane read: %s", one)
	}
	// So the pane has a colour, and a pin on the directory holds.
	textRow := func(tok string) string {
		for _, row := range strings.Split(e.getText(tok, "/v1/panes").body, "\n") {
			if strings.HasPrefix(row, shell0+"\t") {
				return row
			}
		}
		t.Fatalf("no text row for %s", shell0)
		return ""
	}
	if row := textRow(writer); !strings.Contains(row, "\t"+outside+"\t") {
		t.Fatalf("the writer's text row: %q", row)
	}
	expect(t, e.putColours(writer, fmt.Sprintf(`{"colours":{%q:"mint"},"rev":0}`, outside)), http.StatusOK, "a pin")
	if row := textRow(writer); !strings.HasSuffix(row, "\tmint") {
		t.Fatalf("the pinned colour: %q", row)
	}
	// A reader hears nothing of it: not in the listing, the pane, the
	// text rows or a colour. (The screen shows the `cd` typed into it:
	// that is the pane's content, which a reader may read; the fields
	// are what count.)
	if body := e.get(reader, "/v1/panes").body; strings.Contains(body, `"cwd"`) || strings.Contains(body, outside) {
		t.Fatalf("a reader hears the directory in the listing: %s", body)
	}
	var read struct {
		Pane map[string]any `json:"pane"`
	}
	json.Unmarshal([]byte(e.get(reader, "/v1/panes/"+shell0).body), &read)
	if _, has := read.Pane["cwd"]; has || read.Pane == nil {
		t.Fatalf("a reader's pane read: %v", read.Pane)
	}
	if row := textRow(reader); strings.Contains(row, outside) || strings.HasSuffix(row, "\tmint") {
		t.Fatalf("the reader's text row: %q", row)
	}
	// Nor does a share's observer.
	_, sh := e.share(writer, shell0, `{}`)
	_, cookie := e.open(sh.ID, sh.Password)
	r := e.observe(cookie, "GET", "/v1/share/"+sh.ID+"/pane")
	expect(t, r, http.StatusOK, "the shared pane")
	read.Pane = nil
	json.Unmarshal([]byte(r.body), &read)
	if _, has := read.Pane["cwd"]; has || read.Pane == nil {
		t.Fatalf("a share carries the directory: %s", r.body)
	}
}

// 296
func TestSec296_ADirectoryOutsideTheRootsIsStillNeitherReadNorNamed(t *testing.T) {
	e, ts, outside := outsideEnv(t)
	writer := e.token("writer", []string{host + "/*"}, []string{host + "/*"})
	waitFor(t, "the directory listed", func() bool { return cwdListed(t, e, writer, e.paneIDAt(writer, shell0)) == outside })
	// Being told the directory opens nothing in it: a preview of a file
	// there, by name or by path, and the listing of it are refused.
	for _, path := range []string{"o.txt", filepath.Join(outside, "o.txt")} {
		expect(t, e.preview(writer, shell0, path), http.StatusNotFound, "a preview outside the roots: "+path)
	}
	expect(t, e.listing(writer, shell0, ""), http.StatusNotFound, "the listing of the pane's own directory")
	expect(t, e.listing(writer, shell0, outside), http.StatusNotFound, "the listing named")
	// A split that names the directory is bad_input and makes nothing,
	// though the listing named it.
	body, _ := json.Marshal(map[string]any{"direction": "v", "dir": outside})
	r := e.split(e.token("named", []string{"*"}, []string{"*"}), "work", "0", string(body))
	if r.status != http.StatusBadRequest || !strings.Contains(r.body, "bad_input") || strings.Contains(r.body, outside) {
		t.Fatalf("a split naming the directory: %d %s", r.status, r.body)
	}
	if n := ts.paneCount("work:0"); n != 1 {
		t.Fatalf("panes in window 0: %d", n)
	}
	// One that names none starts where its source stands, as always.
	m := made(t, mustSplit(t, e, "here", `{"direction":"v"}`))
	waitFor(t, "the new pane beside its source", func() bool { return ts.pathOf(m.Pane.PaneID) == outside })
}
