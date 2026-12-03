//go:build e2e

package e2e

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A turn's end (#411): a pane's listing says when its harness last ended
// a turn, `done_at`, until the harness works again. A key typed into the
// pane clears the attention and leaves it.

// doneAt returns the turn's end of an address in the token's listing, 0
// for none, and whether the address is listed at all.
func (e *env) doneAt(tok, address string) (int64, bool) {
	e.t.Helper()
	var list struct {
		Panes []struct {
			Address string `json:"address"`
			DoneAt  int64  `json:"done_at"`
		} `json:"panes"`
	}
	r := e.get(tok, "/v1/panes")
	expect(e.t, r, http.StatusOK, "panes")
	json.Unmarshal([]byte(r.body), &list)
	for _, p := range list.Panes {
		if p.Address == address {
			return p.DoneAt, true
		}
	}
	return 0, false
}

// 237
func TestSec237_ATurnsEndFollowsTheReadGrantAndNoClientSetsIt(t *testing.T) {
	e, ts, a := basic(t)
	ts.split("work:0.0")
	e.expose(ts, "work:0.1")
	other := host + "/work/0.1"
	onePane := e.token("one-pane", []string{shell0}, nil)
	reader := e.token("reader", []string{host + "/*"}, nil)
	for _, target := range []string{"work:0.0", "work:0.1"} {
		if _, err := e.notify(a, "--pane", paneIDOf(ts, target), "--kind", "done"); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "both ended", func() bool {
		x, _ := e.doneAt(reader, shell0)
		y, _ := e.doneAt(reader, other)
		return x > 0 && y > 0
	})
	// A pane the token may not read is not listed, its turn with it.
	if _, listed := e.doneAt(onePane, other); listed {
		t.Fatal("a pane outside the grant is listed")
	}
	if strings.Count(e.get(onePane, "/v1/panes").body, `"done_at"`) != 1 {
		t.Fatal("the one-pane token sees another pane's turn")
	}
	// A reader gets the field and nothing it sends moves it: input is
	// refused, and no request carries a turn's end.
	before, _ := e.doneAt(reader, shell0)
	if r := e.input(reader, shell0, map[string]string{"key": "Down"}); r.status != http.StatusForbidden {
		t.Fatalf("a reader's key: %d", r.status)
	}
	for _, body := range []string{`{"done_at":1}`, `{"done_at":0}`} {
		for _, path := range []string{"", "/input", "/later", "/alias"} {
			e.post(reader, "/v1/panes/"+shell0+path, body)
		}
	}
	if after, _ := e.doneAt(reader, shell0); after != before {
		t.Fatalf("a reader moved the turn's end: %d to %d", before, after)
	}
	if e.attention(reader, shell0) != "done" {
		t.Fatal("a reader cleared the attention")
	}
	// Nor does a writer set it: the same bodies, with the write grant.
	writer := e.token("writer", []string{host + "/*"}, []string{host + "/*"})
	for _, path := range []string{"", "/later", "/alias"} {
		e.post(writer, "/v1/panes/"+shell0+path, `{"done_at":1}`)
	}
	if after, _ := e.doneAt(reader, shell0); after != before {
		t.Fatalf("a request set the turn's end: %d to %d", before, after)
	}
}

// 238
func TestSec238_ATurnsEndIsTheAgentsClockAndCarriesNoText(t *testing.T) {
	e, ts, a := basic(t)
	tok := e.token("reader", []string{host + "/*"}, nil)
	pane := paneIDOf(ts, "work:0.0")
	// The command takes no time, and an unknown kind ends no turn.
	for _, args := range [][]string{
		{"--pane", pane, "--kind", "done", "--at", "1"},
		{"--pane", pane, "--kind", "ended"},
	} {
		if out, err := e.notify(a, args...); err == nil {
			t.Fatalf("notify %v accepted: %s", args, out)
		}
	}
	if at, _ := e.doneAt(tok, shell0); at != 0 {
		t.Fatalf("a refused notification ended a turn: %d", at)
	}
	const secret = "TURNTEXT411 the prompt nobody else reads"
	before := time.Now().Unix()
	if _, err := e.notify(a, "--pane", pane, "--kind", "question", "--text", secret); err != nil {
		t.Fatal(err)
	}
	var at int64
	waitFor(t, "ended", func() bool { at, _ = e.doneAt(tok, shell0); return at > 0 })
	if at < before || at > time.Now().Unix() {
		t.Fatalf("the turn's end is not the agent's clock: %d, asked at %d", at, before)
	}
	// The field is a number: with the attention gone, the listing holds
	// nothing of what the notice said.
	writer := e.token("writer", []string{host + "/*"}, []string{host + "/*"})
	expect(t, e.input(writer, shell0, map[string]string{"key": "Down"}), http.StatusNoContent, "a key")
	waitFor(t, "attention gone", func() bool { return e.attention(tok, shell0) == "" })
	body := e.get(tok, "/v1/panes").body
	if !strings.Contains(body, `"done_at":`) || strings.Contains(body, "TURNTEXT411") {
		t.Fatalf("the listing after the key: %s", body)
	}
	for _, f := range []string{"hub.log", "agent-" + host + ".log"} {
		logs, _ := os.ReadFile(filepath.Join(e.logs, f))
		if strings.Contains(string(logs), "TURNTEXT411") {
			t.Fatalf("%s holds the notice's text", f)
		}
	}
}

// 239
func TestFlow239_ATurnsEndOutlivesTheAttentionAndGoesWhenTheHarnessWorks(t *testing.T) {
	e, ts, a := basic(t)
	e.expose(ts, "work", "--write")
	ts.split("work:0.0")
	other := host + "/work/0.1"
	tok := e.token("phone", []string{host + "/*"}, []string{host + "/*"})
	first, second := paneIDOf(ts, "work:0.0"), paneIDOf(ts, "work:0.1")
	ended := func(address string) int64 { at, _ := e.doneAt(tok, address); return at }
	if ended(shell0) != 0 {
		t.Fatal("a turn ended before any notification")
	}
	// Every kind that ends a turn leaves the mark.
	for _, kind := range []string{"done", "idle", "question", "permission"} {
		if _, err := e.notify(a, "--pane", first, "--kind", kind); err != nil {
			t.Fatal(err)
		}
		waitFor(t, kind, func() bool { return e.attention(tok, shell0) == kind && ended(shell0) > 0 })
		// A key is a notice looked at, not a turn answered.
		expect(t, e.input(tok, shell0, map[string]string{"key": "Down"}), http.StatusNoContent, "a key after "+kind)
		waitFor(t, "attention gone after "+kind, func() bool { return e.attention(tok, shell0) == "" })
		if ended(shell0) == 0 {
			t.Fatalf("a key took the turn's end away after %s", kind)
		}
		// The harness works again: the mark goes.
		if _, err := e.notify(a, "--pane", first, "--kind", "working"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "working after "+kind, func() bool { return ended(shell0) == 0 })
	}
	// One read of a pane carries it as the listing does.
	for _, p := range []string{first, second} {
		if _, err := e.notify(a, "--pane", p, "--kind", "done"); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "both ended", func() bool { return ended(shell0) > 0 && ended(other) > 0 })
	if r := e.get(tok, "/v1/panes/"+shell0); !strings.Contains(r.body, `"done_at":`) {
		t.Fatalf("a read does not carry the turn's end: %s", r.body)
	}
	// It is the agent's, so a hub restart keeps it; it goes with its pane.
	at := ended(shell0)
	e.stopHub()
	e.startHub()
	e.waitOnline(host, true)
	if ended(shell0) != at || ended(other) == 0 {
		t.Fatal("a turn's end lost over a hub restart")
	}
	ts.must("kill-pane", "-t", second)
	waitFor(t, "pane gone", func() bool { _, listed := e.doneAt(tok, other); return !listed })
	if ended(shell0) != at {
		t.Fatal("the surviving pane's turn moved")
	}
	// Working with nothing pending is no error and leaves nothing.
	if _, err := e.notify(a, "--pane", first, "--kind", "working"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "working", func() bool { return ended(shell0) == 0 })
	if _, err := e.notify(a, "--pane", first, "--kind", "working"); err != nil {
		t.Fatal(err)
	}
	if ended(shell0) != 0 {
		t.Fatal("working ended a turn")
	}
}
