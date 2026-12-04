//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/notmarkopadjen/muxway/internal/secure"
	"github.com/notmarkopadjen/muxway/internal/tmux"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

// A fit never moves panes (#419). A sized layout says how the panes
// share the window; it moves them only when the request says move. A
// fit measured before the window was arranged, arriving after, gives its
// size alone.

func sized(layout string, move bool) string {
	b := `{"cols":150,"rows":44,"scope":"window","layout":"` + layout + `"`
	if move {
		b += `,"move":true`
	}
	return b + "}"
}

func paneOrder(ts *tmuxServer) string {
	var ids []string
	for _, p := range places(ts) {
		ids = append(ids, p.id)
	}
	return strings.Join(ids, " ")
}

// 246
func TestSec246_AMoveNeedsWriteOnEveryPane(t *testing.T) {
	e, ts := arrangeEnv(t, true)
	a, b, c := paneIDOf(ts, "work:0.0"), paneIDOf(ts, "work:0.1"), paneIDOf(ts, "work:0.2")
	one := e.token("one-pane", []string{"*"}, []string{shell0})
	reader := e.token("reader", []string{host + "/*"}, nil)
	before, order, size := ts.layout("work:0"), paneOrder(ts), ts.windowSize("work:0")
	body := sized(movedLayout(a, b, c), true)
	expect(t, e.resize(one, shell0, body), http.StatusForbidden, "a move with write on one pane")
	expect(t, e.resize(reader, shell0, body), http.StatusForbidden, "a move from a reader")
	if ts.layout("work:0") != before || paneOrder(ts) != order || ts.windowSize("work:0") != size {
		t.Fatalf("a refused move changed the window: %s %s", ts.layout("work:0"), ts.windowSize("work:0"))
	}
}

// 247
func TestSec247_AFitOfAnotherShapeMovesNothing(t *testing.T) {
	e, ts := arrangeEnv(t, true)
	a, b, c := paneIDOf(ts, "work:0.0"), paneIDOf(ts, "work:0.1"), paneIDOf(ts, "work:0.2")
	one := e.token("one-pane", []string{"*"}, []string{shell0})
	reader := e.token("reader", []string{host + "/*"}, nil)
	before, order := ts.layout("work:0"), paneOrder(ts)
	body := sized(movedLayout(a, b, c), false)
	expect(t, e.resize(reader, shell0, body), http.StatusForbidden, "a fit from a reader")
	r := e.resize(one, shell0, body)
	expect(t, r, http.StatusOK, "a fit of another shape, write on one pane")
	if !strings.Contains(r.body, `"layout_dropped":true`) || strings.Contains(r.body, `"panes"`) {
		t.Fatalf("answer does not say the layout was dropped, or lists panes: %s", r.body)
	}
	if got := ts.windowSize("work:0"); got != "150x44" {
		t.Fatalf("the size was not taken: %s", got)
	}
	if !tmux.SameShape(ts.layout("work:0"), before) || paneOrder(ts) != order {
		t.Fatalf("a fit moved panes: %s (%s), was %s (%s)", ts.layout("work:0"), paneOrder(ts), before, order)
	}
	// No address changed: each pane is listed where it was.
	for i, id := range []string{a, b, c} {
		idx := ts.must("display-message", "-p", "-t", id, "#{pane_index}")
		if idx != string(rune('0'+i)) {
			t.Fatalf("%s is now pane %s, was %d", id, idx, i)
		}
	}
}

// 248
func TestSec248_MoveGoesWithAWindowLayoutOnly(t *testing.T) {
	e, ts := arrangeEnv(t, true)
	full := e.token("browser", []string{"*"}, []string{"*"})
	before := ts.layout("work:0")
	for what, body := range map[string]string{
		"move without a layout":  `{"cols":150,"rows":44,"scope":"window","move":true}`,
		"move with a pane fit":   `{"cols":150,"rows":44,"move":true}`,
		"move with a release":    `{"fit":"auto","move":true}`,
		"move that is no bool":   `{"cols":150,"rows":44,"scope":"window","layout":"` + before + `","move":"yes"}`,
		"move with a pane scope": `{"cols":150,"rows":44,"scope":"pane","layout":"` + before + `","move":true}`,
	} {
		expect(t, e.resize(full, shell0, body), http.StatusBadRequest, what)
	}
	if ts.layout("work:0") != before {
		t.Fatalf("a refused request changed the window: %s", ts.layout("work:0"))
	}
}

// 249
func TestSec249_TheAgentMovesNothingWithoutTheHubsWord(t *testing.T) {
	e := newEnv(t)
	ts := newTmux(t)
	ts.split("work:0.0")
	e.pairAgent(host, ts)
	e.expose(ts, "work:0.0", "--write")
	e.expose(ts, "work:0.1", "--write")
	hubKey, err := secure.LoadOrCreateKey(filepath.Join(e.hubDir, "hub.key"))
	if err != nil {
		t.Fatal(err)
	}
	agentKey := agentPublicKey(t, e, host)
	e.stopHub()
	a, b := paneIDOf(ts, "work:0.0"), paneIDOf(ts, "work:0.1")
	before, order := ts.layout("work:0"), paneOrder(ts)
	n := func(id string) string { return strings.TrimPrefix(id, "%") }
	// The two panes the other way: side by side where they are stacked,
	// or stacked where they are side by side, the second first.
	open, shut := "{", "}"
	if strings.Contains(before, "{") {
		open, shut = "[", "]"
	}
	other := "0000,1000x1000,0,0" + open + "500x500,0,0," + n(b) + ",500x500,0,0," + n(a) + shut
	if tmux.SameShape(other, before) {
		t.Fatalf("the test's layout has the window's shape: %s", before)
	}
	var got []wire.Response
	done := fakeHub(t, e, hubKey, agentKey, func(ctx context.Context, s *secure.Session) {
		for i, req := range []wire.Request{
			{Op: wire.OpResize, Pane: a, Scope: "window", Layout: other},
			{Op: wire.OpResize, Pane: a, Cols: 120, Rows: 40, Scope: "window", Layout: other},
		} {
			req.ID = uint64(i + 1)
			raw, _ := json.Marshal(req)
			s.Write(ctx, raw)
			reply, err := s.Read(ctx)
			if err != nil {
				t.Errorf("no answer: %v", err)
				return
			}
			var r wire.Response
			json.Unmarshal(reply, &r)
			got = append(got, r)
		}
	})
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("agent never connected to the fake hub")
	}
	if len(got) != 2 {
		t.Fatalf("answers: %v", got)
	}
	if got[0].Error != wire.ErrReadOnly {
		t.Fatalf("an arrangement the hub did not allow: %q, want %q", got[0].Error, wire.ErrReadOnly)
	}
	if got[1].Error != "" || !got[1].LayoutDropped {
		t.Fatalf("a fit of another shape: error %q dropped %v, want none and true", got[1].Error, got[1].LayoutDropped)
	}
	if !tmux.SameShape(ts.layout("work:0"), before) || paneOrder(ts) != order {
		t.Fatalf("panes moved without the hub's word: %s, was %s", ts.layout("work:0"), before)
	}
	if size := ts.windowSize("work:0"); size != "120x40" {
		t.Fatalf("the fit's size was not taken: %s", size)
	}
}

// 250
func TestSec250_TheAuditSaysMoveAndDroppedAndNoLayout(t *testing.T) {
	e, ts := arrangeEnv(t, true)
	a, b, c := paneIDOf(ts, "work:0.0"), paneIDOf(ts, "work:0.1"), paneIDOf(ts, "work:0.2")
	full := e.token("browser", []string{"*"}, []string{"*"})
	moved := movedLayout(a, b, c)
	expect(t, e.resize(full, shell0, sized(moved, false)), http.StatusOK, "a fit of another shape")
	expect(t, e.resize(full, shell0, sized(moved, true)), http.StatusOK, "a move")
	for _, f := range []string{"hub.log", "agent-" + host + ".log"} {
		raw, _ := os.ReadFile(filepath.Join(e.logs, f))
		log := string(raw)
		if !strings.Contains(log, "layout_dropped=true") || !strings.Contains(log, "arrange=true") {
			t.Fatalf("%s lacks layout_dropped or arrange:\n%s", f, log)
		}
		if strings.Contains(log, "1000x1000") || strings.Contains(log, moved) {
			t.Fatalf("%s holds a layout string", f)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(e.logs, "hub.log"))
	if !strings.Contains(string(raw), "move=true") || !strings.Contains(string(raw), "move=false") {
		t.Fatalf("hub.log does not say which resize asked to move:\n%s", raw)
	}
}

// 251: the race of #419, in the order that turned the window back.
func TestFlow251_AStaleFitDoesNotTurnTheWindowBack(t *testing.T) {
	e, ts := arrangeEnv(t, true)
	a, b, c := paneIDOf(ts, "work:0.0"), paneIDOf(ts, "work:0.1"), paneIDOf(ts, "work:0.2")
	full := e.token("browser", []string{"*"}, []string{"*"})
	// What the page had when it measured its fit.
	stale := ts.layout("work:0")
	expect(t, e.resize(full, shell0, `{"scope":"window","layout":"`+movedLayout(a, b, c)+`"}`), http.StatusOK, "the arrangement")
	arranged, order := ts.layout("work:0"), paneOrder(ts)
	if tmux.SameShape(arranged, stale) {
		t.Fatalf("the arrangement moved nothing: %s", arranged)
	}
	// The pane the fit names has a new address since; the page sends to
	// the one it knows, which is still a pane of this window.
	r := e.resize(full, shell0, sized(stale, false))
	expect(t, r, http.StatusOK, "the stale fit")
	if !strings.Contains(r.body, `"layout_dropped":true`) {
		t.Fatalf("answer does not say the layout was dropped: %s", r.body)
	}
	if !tmux.SameShape(ts.layout("work:0"), arranged) || paneOrder(ts) != order {
		t.Fatalf("the stale fit turned the window back: %s, was %s", ts.layout("work:0"), arranged)
	}
	if size := ts.windowSize("work:0"); size != "150x44" {
		t.Fatalf("the fit's size was not taken: %s", size)
	}
}

// 252
func TestFlow252_AFitThatSaysMoveMovesPanes(t *testing.T) {
	e, ts := arrangeEnv(t, true)
	a, b, c := paneIDOf(ts, "work:0.0"), paneIDOf(ts, "work:0.1"), paneIDOf(ts, "work:0.2")
	full := e.token("browser", []string{"*"}, []string{"*"})
	before := ts.layout("work:0")
	r := e.resize(full, shell0, sized(movedLayout(a, b, c), true))
	expect(t, r, http.StatusOK, "a fit that says move")
	if strings.Contains(r.body, "layout_dropped") {
		t.Fatalf("a move was answered as dropped: %s", r.body)
	}
	if tmux.SameShape(ts.layout("work:0"), before) || !tmux.SameShape(ts.layout("work:0"), movedLayout(a, b, c)) {
		t.Fatalf("panes not where the layout put them: %s", ts.layout("work:0"))
	}
	if size := ts.windowSize("work:0"); size != "150x44" {
		t.Fatalf("the size was not taken: %s", size)
	}
	var out struct {
		Panes []struct {
			Address string `json:"address"`
			PaneID  string `json:"pane_id"`
		} `json:"panes"`
	}
	if err := json.Unmarshal([]byte(r.body), &out); err != nil || len(out.Panes) != 3 {
		t.Fatalf("answer: %v %s", err, r.body)
	}
	for _, p := range out.Panes {
		idx := ts.must("display-message", "-p", "-t", p.PaneID, "#{pane_index}")
		if p.Address != host+"/work/0."+idx {
			t.Fatalf("%s listed as %s, tmux has index %s", p.PaneID, p.Address, idx)
		}
	}
}

// 253
func TestFlow253_AFitOfTheWindowsShapeTakesItsProportions(t *testing.T) {
	e, ts := arrangeEnv(t, true)
	a, b, c := paneIDOf(ts, "work:0.0"), paneIDOf(ts, "work:0.1"), paneIDOf(ts, "work:0.2")
	full := e.token("browser", []string{"*"}, []string{"*"})
	expect(t, e.resize(full, shell0, `{"scope":"window","layout":"`+movedLayout(a, b, c)+`"}`), http.StatusOK, "the arrangement")
	order := paneOrder(ts)
	// The same shape, the left column a quarter of the width.
	n := func(id string) string { return strings.TrimPrefix(id, "%") }
	quarter := "0000,1000x1000,0,0{250x1000,0,0[250x500,0,0," + n(b) + ",250x499,0,501," + n(c) + "],749x1000,251,0," + n(a) + "}"
	r := e.resize(full, shell0, sized(quarter, false))
	expect(t, r, http.StatusOK, "a fit of the window's shape")
	if strings.Contains(r.body, "layout_dropped") {
		t.Fatalf("a fit of the window's own shape was dropped: %s", r.body)
	}
	if paneOrder(ts) != order {
		t.Fatalf("a fit moved panes: %s, was %s", paneOrder(ts), order)
	}
	w, err := strconv.Atoi(ts.must("display-message", "-p", "-t", b, "#{pane_width}"))
	if err != nil || w < 30 || w > 45 {
		t.Fatalf("the left column is %d wide of 150 (%v), want about a quarter", w, err)
	}
}

// 254: the host says a fit never moves panes there. What the hub does
// for a host that does not say it is the hub's unit test (TestMayArrange).
func TestFlow254_TheHostSaysAFitNeverMovesPanes(t *testing.T) {
	e, _ := arrangeEnv(t, true)
	full := e.token("browser", []string{"*"}, []string{"*"})
	r := e.get(full, "/v1/hosts")
	expect(t, r, http.StatusOK, "hosts")
	if !strings.Contains(r.body, `"move":true`) {
		t.Fatalf("the host does not list move: %s", r.body)
	}
}
