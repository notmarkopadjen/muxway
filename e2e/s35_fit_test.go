//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/notmarkopadjen/muxway/internal/tmux"
)

// A window is the size its panes' fits need, and no larger: three tiles
// of one window, each sending its own fit, used to ratchet the window
// outward a fit at a time (issue #368). The host also says when it could
// not give the size asked, instead of answering ok and leaving the
// client to read it from the size that came back.

// paneSizes is every pane of a window, by index, as "WxH".
func (ts *tmuxServer) paneSizes(target string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(ts.must("list-panes", "-t", target, "-F", "#{pane_index} #{pane_width}x#{pane_height}"), "\n") {
		if f := strings.Fields(line); len(f) == 2 {
			out[f[0]] = f[1]
		}
	}
	return out
}

// floors reports the first pane of the window under 20 columns or 5 rows.
func floors(sizes map[string]string) string {
	for i, s := range sizes {
		var w, h int
		fmt.Sscanf(s, "%dx%d", &w, &h)
		if w < 20 || h < 5 {
			return i + " is " + s
		}
	}
	return ""
}

// windowOf is the window's own size as two numbers.
func windowOf(ts *tmuxServer, target string) (int, int) {
	var w, h int
	fmt.Sscanf(ts.windowSize(target), "%dx%d", &w, &h)
	return w, h
}

// 234: a pane fit sizes the panes of its window, including one the token
// cannot write, and moves none of them: moving needs the grant on every
// pane of the window, and a fit never asks for it.
func TestSec234_APaneFitSizesAWindowWithAReadOnlyPaneAndMovesNothing(t *testing.T) {
	e, ts, _ := basic(t)
	ts.split("work:0.0")
	ts.split("work:0.0")
	e.expose(ts, "work:0.0", "--write")
	e.expose(ts, "work:0.2", "--write")
	e.expose(ts, "work:0.1") // read-only: no --write
	tok := e.token("writer", []string{host + "/*"}, []string{host + "/work/0.0", host + "/work/0.2"})
	before := ts.layout("work:0")
	ids, _ := tmux.LayoutPanes(before)
	expect(t, e.resize(tok, shell0, `{"cols":70,"rows":12}`), http.StatusOK, "pane fit beside a read-only pane")
	after := ts.layout("work:0")
	if !tmux.SameShape(before, after) {
		t.Fatalf("the shape changed: %s → %s", before, after)
	}
	now, _ := tmux.LayoutPanes(after)
	if strings.Join(ids, " ") != strings.Join(now, " ") {
		t.Fatalf("the panes moved: %v → %v", ids, now)
	}
	if bad := floors(ts.paneSizes("work:0")); bad != "" {
		t.Fatalf("a pane went under the floor: %s", bad)
	}
	if got := ts.paneSizes("work:0")["0"]; got != "70x12" {
		t.Fatalf("the fitted pane is %s", got)
	}
	// The pane the token cannot write is still read-only to it.
	expect(t, e.resize(tok, host+"/work/0.1", `{"cols":70,"rows":12}`), http.StatusForbidden, "fit of a read-only pane")
}

// 235: the issue's own window — five panes, three of them tiles, each
// sending its own fit. The window settles on what the asks need and
// stays there, however many rounds are sent.
func TestFlow235_ThreeFitsOfOneWindowSettleInsteadOfGrowing(t *testing.T) {
	e, ts, _ := basic(t)
	// A column of two on the left, two of them side by side at the
	// bottom, and a column of two on the right: the shape in the issue.
	ts.must("split-window", "-h", "-t", "work:0.0", "-P", "-F", "#{pane_id}", shell())
	ts.must("split-window", "-v", "-t", "work:0.1", "-P", "-F", "#{pane_id}", shell())
	ts.must("split-window", "-v", "-t", "work:0.0", "-P", "-F", "#{pane_id}", shell())
	ts.must("split-window", "-h", "-t", "work:0.1", "-P", "-F", "#{pane_id}", shell())
	for _, idx := range []string{"0", "1", "2", "3", "4"} {
		ts.title("work:0." + idx)
	}
	e.expose(ts, "work", "--write")
	tok := e.token("writer", []string{host + "/*"}, []string{host + "/*"})
	if n := len(ts.paneSizes("work:0")); n != 5 {
		t.Fatalf("the window has %d panes", n)
	}
	// The three tiles: the top left pane and the two on the right.
	tiles := []string{"0", "3", "4"}
	var settled string
	for round := 0; round < 2; round++ {
		for _, idx := range tiles {
			r := e.resize(tok, host+"/work/0."+idx, `{"cols":83,"rows":57}`)
			expect(t, r, http.StatusOK, "fit of pane "+idx)
			w, h := windowOf(ts, "work:0")
			// Three asks of 83 columns, two panes nobody asked for at the
			// floor: a window past this is a ratchet, not a fit.
			if w > 3*83+2*20+10 || h > 3*57+10 {
				t.Fatalf("round %d, pane %s: the window grew to %dx%d", round, idx, w, h)
			}
			if bad := floors(ts.paneSizes("work:0")); bad != "" {
				t.Fatalf("round %d, pane %s: %s", round, idx, bad)
			}
		}
		sizes := fmt.Sprintf("%s %v", ts.windowSize("work:0"), ts.paneSizes("work:0"))
		if round == 0 {
			settled = sizes
		} else if sizes != settled {
			t.Fatalf("the second round moved the window: %s, was %s", sizes, settled)
		}
	}
	// Every tile has the size it asked for: the window holds all three.
	for _, idx := range tiles {
		if got := ts.paneSizes("work:0")[idx]; got != "83x57" {
			t.Fatalf("pane %s is %s, not the 83x57 it asked for: %v", idx, got, ts.paneSizes("work:0"))
		}
	}
}

// 236: the host says when it could not give the size asked. A window of
// four panes side by side cannot be 40 columns wide — the floor under
// its panes needs more — so the answer carries held and the audit line
// says so; a size that is given carries neither.
func TestFlow236_AFitTheHostCannotGiveSaysHeld(t *testing.T) {
	e, ts, _ := basic(t)
	for i := 0; i < 3; i++ {
		ts.title(ts.must("split-window", "-h", "-t", "work:0.0", "-P", "-F", "#{pane_id}", shell()))
	}
	ts.must("select-layout", "-t", "work:0", "even-horizontal")
	e.expose(ts, "work", "--write")
	tok := e.token("writer", []string{host + "/*"}, []string{host + "/*"})
	held := func(r resp) bool {
		var v struct {
			Held bool `json:"held"`
		}
		json.Unmarshal([]byte(r.body), &v)
		return v.Held
	}
	r := e.resize(tok, shell0, `{"cols":40,"rows":30,"scope":"window"}`)
	expect(t, r, http.StatusOK, "a window narrower than its floors")
	if !held(r) {
		t.Fatalf("the host gave 40 columns to four panes: %s", r.body)
	}
	if w, _ := windowOf(ts, "work:0"); w < 4*20+3 {
		t.Fatalf("the window is %d columns wide, under the floors", w)
	}
	r = e.resize(tok, shell0, `{"cols":200,"rows":30,"scope":"window"}`)
	expect(t, r, http.StatusOK, "a window the panes fit in")
	if held(r) {
		t.Fatalf("a size that was given said held: %s", r.body)
	}
	if strings.Contains(r.body, `"held"`) {
		t.Fatalf("held is sent when there is nothing to say: %s", r.body)
	}
	// Both audit lines, the hub's and the agent's, carry it once and
	// never the content of anything.
	hub, _ := os.ReadFile(filepath.Join(e.logs, "hub.log"))
	agent, _ := os.ReadFile(filepath.Join(e.logs, "agent-"+host+".log"))
	for what, raw := range map[string]string{"hub": string(hub), "agent": string(agent)} {
		if strings.Count(raw, "held=true") != 1 {
			t.Fatalf("%s audit: held=true %d times\n%s", what, strings.Count(raw, "held=true"), raw)
		}
	}
}
