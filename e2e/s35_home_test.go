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
)

// Home: a split may start the new pane in the home directory of the user
// the agent runs as. It is a word and never a path — the agent finds the
// directory itself, it needs no preview root, and neither the request,
// its answer nor the hub's log names it. Once the pane stands there, the
// listing tells its writers where, as it tells them of any pane (#481).

// cwdListed is the directory the listing names for a pane to this token,
// or empty when it names none.
func cwdListed(t *testing.T, e *env, tok, paneID string) string {
	t.Helper()
	r := e.get(tok, "/v1/panes")
	expect(t, r, http.StatusOK, "panes")
	var v struct {
		Panes []struct {
			PaneID string `json:"pane_id"`
			Cwd    string `json:"cwd"`
		} `json:"panes"`
	}
	if err := json.Unmarshal([]byte(r.body), &v); err != nil {
		t.Fatalf("panes: %v: %s", err, r.body)
	}
	for _, p := range v.Panes {
		if p.PaneID == paneID {
			return p.Cwd
		}
	}
	t.Fatalf("pane %s is not listed: %s", paneID, r.body)
	return ""
}

// 240
func TestSec240_HomeIsAWordNeverWithAPathAndNothingElse(t *testing.T) {
	e, ts, root, home, _ := whereEnv(t)
	for i, c := range []struct {
		body string
		code string
	}{
		{`{"direction":"v","home":true,"dir":"` + root + `"}`, "bad_input"}, // both answers at once
		{`{"direction":"v","home":true,"dir":""}`, "bad_input"},             // and with an empty one
		{`{"direction":"v","home":"` + home + `"}`, "bad_json"},             // a path where the word goes
		{`{"direction":"v","home":"true"}`, "bad_json"},
		{`{"direction":"v","home":1}`, "bad_json"},
		{`{"direction":"v","home":{}}`, "bad_json"},
		{`{"home":true}`, "bad_input"}, // no direction
	} {
		// A refusal costs the creation slot like a success, so each try
		// has a token of its own.
		tok := e.token(fmt.Sprintf("h%d", i), []string{"*"}, []string{"*"})
		r := e.split(tok, "work", "0", c.body)
		if r.status != http.StatusBadRequest || !strings.Contains(r.body, c.code) {
			t.Fatalf("%s: %d %s", c.body, r.status, r.body)
		}
		if strings.Contains(r.body, home) || strings.Contains(r.body, root) {
			t.Fatalf("%s: the refusal names a path: %s", c.body, r.body)
		}
	}
	if n := ts.paneCount("work:0"); n != 1 {
		t.Fatalf("panes in window 0: %d", n)
	}
}

// 241
func TestSec241_HomeNeedsTheWriteGrantLikeTheSplitItself(t *testing.T) {
	e, ts, _, home, _ := whereEnv(t)
	body := `{"direction":"v","home":true}`
	// A reader of the window may make nothing, home or not.
	reader := e.token("reader", []string{host + "/*"}, nil)
	expect(t, e.split(reader, "work", "0", body), http.StatusForbidden, "read-only split with home")
	// A grant on one pane does not reach the sibling a split makes: the
	// hub closes the pane again, wherever it was asked to start.
	one := e.token("one", []string{host + "/work/0.0"}, []string{host + "/work/0.0"})
	r := e.split(one, "work", "0", body)
	expect(t, r, http.StatusForbidden, "sibling outside the grant")
	if strings.Contains(r.body, home) {
		t.Fatalf("the refusal names home: %s", r.body)
	}
	waitFor(t, "the undo", func() bool { return ts.paneCount("work:0") == 1 })
	// The hub's audit has the word and never the path; the agent's, on
	// the host, has the split and its undoing.
	logs, _ := os.ReadFile(filepath.Join(e.logs, "hub.log"))
	if !strings.Contains(string(logs), "home=true") || !strings.Contains(string(logs), "undone=true") {
		t.Fatalf("hub audit:\n%s", logs)
	}
	if strings.Contains(string(logs), home) {
		t.Fatalf("the hub's log names the home directory:\n%s", logs)
	}
	agentLog, _ := os.ReadFile(filepath.Join(e.logs, "agent-"+host+".log"))
	if !strings.Contains(string(agentLog), "home=true") || !strings.Contains(string(agentLog), "op=kill-pane") {
		t.Fatalf("agent audit:\n%s", agentLog)
	}
}

// 242
func TestSec242_HomeOutsideTheRootsIsTakenAndNamedOnlyToWriters(t *testing.T) {
	// One agent with a root that does not hold home, one with no root at
	// all: both take the word, neither answer nor log says where it led,
	// and the listing then says it to the pane's writers alone.
	for name, mk := range map[string]func(t *testing.T) (*env, *tmuxServer, string){
		"a root elsewhere": func(t *testing.T) (*env, *tmuxServer, string) {
			e, ts, _, home, _ := whereEnv(t)
			return e, ts, home
		},
		"no roots": func(t *testing.T) (*env, *tmuxServer, string) {
			home := filepath.Join(t.TempDir(), "home")
			os.MkdirAll(home, 0o700)
			t.Setenv("HOME", home)
			e, ts, _ := basic(t)
			return e, ts, home
		},
	} {
		t.Run(name, func(t *testing.T) {
			e, ts, home := mk(t)
			tok := e.token("all", []string{"*"}, []string{"*"})
			r := e.get(tok, "/v1/hosts")
			expect(t, r, http.StatusOK, "hosts")
			if !strings.Contains(r.body, `"home":true`) {
				t.Fatalf("the host does not say it takes home: %s", r.body)
			}
			if text := e.getText(tok, "/v1/hosts"); !strings.Contains(text.body, "home") {
				t.Fatalf("the text flags lack home: %s", text.body)
			}
			r = e.split(tok, "work", "0", `{"direction":"v","home":true}`)
			expect(t, r, http.StatusCreated, "a split with home")
			if strings.Contains(r.body, home) || strings.Contains(r.body, `"cwd"`) {
				t.Fatalf("the answer says where home is: %s", r.body)
			}
			m := made(t, r)
			waitFor(t, "the new pane in home", func() bool { return ts.pathOf(m.Pane.PaneID) == home })
			waitFor(t, "home listed to a writer", func() bool { return cwdListed(t, e, tok, m.Pane.PaneID) == home })
			reader := e.token("reader", []string{"*"}, nil)
			if all := e.get(reader, "/v1/panes"); strings.Contains(all.body, home) {
				t.Fatalf("the listing names home to a reader: %s", all.body)
			}
			logs, _ := os.ReadFile(filepath.Join(e.logs, "hub.log"))
			if !strings.Contains(string(logs), "home=true") || strings.Contains(string(logs), home) {
				t.Fatalf("hub audit:\n%s", logs)
			}
		})
	}
}

// 243
func TestCreate243_HomeUnderARootIsListedAndAPlainSplitStaysWhereItWas(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	docs := filepath.Join(home, "docs")
	os.MkdirAll(docs, 0o700)
	t.Setenv("HOME", home)
	e := newEnv(t)
	ts := newTmux(t)
	// The root is the directory above home, so home lies under it.
	e.pairAgent(host, ts, "--preview", base)
	e.expose(ts, "work:0.0", "--write")
	ts.must("send-keys", "-t", "work:0.0", "cd "+docs, "Enter")
	waitFor(t, "the shell in docs", func() bool { return ts.pathOf("work:0.0") == docs })
	tok := e.token("all", []string{"*"}, []string{"*"})
	m := made(t, mustSplit(t, e, "home", `{"direction":"v","home":true}`))
	waitFor(t, "the new pane in home", func() bool { return ts.pathOf(m.Pane.PaneID) == home })
	// Home under a root is a directory the owner shows: the listing
	// names it as it names any other.
	waitFor(t, "home listed", func() bool { return cwdListed(t, e, tok, m.Pane.PaneID) == home })
	// false is as if absent, and so is nothing: where the source stands.
	for i, body := range []string{`{"direction":"v","home":false}`, `{"direction":"v"}`} {
		p := made(t, mustSplit(t, e, fmt.Sprintf("plain%d", i), body))
		waitFor(t, "the source's own directory", func() bool { return ts.pathOf(p.Pane.PaneID) == docs })
	}
}
