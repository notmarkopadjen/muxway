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

// Where a new pane starts: a split may name the directory, and the agent
// takes it only under the roots its owner named with --preview — the same
// boundary that decides which directories a listing names at all.

// whereEnv starts an agent with one preview root, a writable pane whose
// shell stands in its docs directory, and a directory of the host left
// outside the root.
func whereEnv(t *testing.T) (e *env, ts *tmuxServer, root, home, outside string) {
	t.Helper()
	base := t.TempDir()
	root = filepath.Join(base, "work")
	home = filepath.Join(base, "home")
	outside = filepath.Join(base, "elsewhere")
	for _, d := range []string{filepath.Join(root, "docs", "plans"), filepath.Join(root, ".git"), home, outside} {
		os.MkdirAll(d, 0o700)
	}
	os.WriteFile(filepath.Join(root, "docs", "plans", "a.md"), []byte("# plan a\n"), 0o600)
	os.WriteFile(filepath.Join(outside, "o.txt"), []byte("outside\n"), 0o600)
	os.Symlink(outside, filepath.Join(root, "link-out"))
	t.Setenv("HOME", home)
	e = newEnv(t)
	ts = newTmux(t)
	e.pairAgent(host, ts, "--preview", root)
	e.expose(ts, "work:0.0", "--write")
	docs := filepath.Join(root, "docs")
	ts.must("send-keys", "-t", "work:0.0", "cd "+docs, "Enter")
	waitFor(t, "the shell in docs", func() bool { return ts.pathOf("work:0.0") == docs })
	return e, ts, root, home, outside
}

// pathOf is the directory tmux says a pane's shell is in.
func (ts *tmuxServer) pathOf(target string) string {
	return strings.TrimSpace(ts.must("display-message", "-p", "-t", target, "#{pane_current_path}"))
}

// 231
func TestSec231_ADirectoryOutsideTheRootsIsRefusedAndNothingIsMade(t *testing.T) {
	e, ts, root, home, outside := whereEnv(t)
	for i, dir := range []string{
		outside,                     // a directory of the host outside every root
		"/etc",                      // somewhere else entirely
		home,                        // the owner's home, which is not a root here
		filepath.Join(root, ".git"), // hidden, and never previewed
		filepath.Join(root, "docs", "plans", "a.md"), // a file, not a directory
		filepath.Join(root, "nowhere"),               // nothing there
		filepath.Join(root, "link-out"),              // a link out of the roots
		"docs",                                       // relative
		"~",                                          // the shell's home, which is the client's to expand
		"",                                           // present and empty
		root + "/",                                   // a trailing slash
		root + "/docs/../..",                         // a way out
		root + "/./docs",                             // a segment that says nothing
		"/" + strings.Repeat("d", 1100),              // longer than a path may be
		"/home/alice/\u0007bell",                     // a control character
	} {
		body, _ := json.Marshal(map[string]any{"direction": "v", "dir": dir})
		// A refusal costs the creation slot like a success, so each try
		// has a token of its own.
		tok := e.token(fmt.Sprintf("w%d", i), []string{"*"}, []string{"*"})
		r := e.split(tok, "work", "0", string(body))
		if r.status != http.StatusBadRequest {
			t.Fatalf("%q: %d %s", dir, r.status, r.body)
		}
		if !strings.Contains(r.body, "bad_input") || strings.Contains(r.body, dir) && dir != "" {
			t.Fatalf("%q: the refusal says more than its code: %s", dir, r.body)
		}
	}
	// Shapes the body itself may not have.
	for i, body := range []string{`{"direction":"v","dir":1}`, `{"direction":"v","dir":[]}`,
		`{"direction":"v","dir":"` + root + `","x":1}`, `{"dir":"` + root + `"}`} {
		tok := e.token(fmt.Sprintf("b%d", i), []string{"*"}, []string{"*"})
		if r := e.split(tok, "work", "0", body); r.status != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", body, r.status, r.body)
		}
	}
	if n := ts.paneCount("work:0"); n != 1 {
		t.Fatalf("panes in window 0: %d", n)
	}
}

// 232
func TestSec232_ADirectoryNeedsTheWriteGrantLikeTheSplitItself(t *testing.T) {
	e, ts, root, _, _ := whereEnv(t)
	docs := filepath.Join(root, "docs")
	body := `{"direction":"v","dir":"` + docs + `"}`
	// A reader of the window may make nothing, directory or no directory.
	reader := e.token("reader", []string{host + "/*"}, nil)
	expect(t, e.split(reader, "work", "0", body), http.StatusForbidden, "read-only split with a directory")
	// A grant on one pane does not reach the sibling a split makes: the
	// hub closes the pane again, wherever it was asked to start.
	one := e.token("one", []string{host + "/work/0.0"}, []string{host + "/work/0.0"})
	expect(t, e.split(one, "work", "0", body), http.StatusForbidden, "sibling outside the grant")
	waitFor(t, "the undo", func() bool { return ts.paneCount("work:0") == 1 })
	logs, _ := os.ReadFile(filepath.Join(e.logs, "hub.log"))
	if !strings.Contains(string(logs), "dir="+docs) || !strings.Contains(string(logs), "undone=true") {
		t.Fatalf("hub audit:\n%s", logs)
	}
	agentLog, _ := os.ReadFile(filepath.Join(e.logs, "agent-"+host+".log"))
	if !strings.Contains(string(agentLog), "dir="+docs) || !strings.Contains(string(agentLog), "op=kill-pane") {
		t.Fatalf("agent audit:\n%s", agentLog)
	}
}

// 233
func TestSec233_AnAgentWithNoRootsTakesNoDirectory(t *testing.T) {
	e, ts, _ := basic(t)
	tok := e.token("all", []string{"*"}, []string{"*"})
	r := e.get(tok, "/v1/hosts")
	expect(t, r, http.StatusOK, "hosts")
	if strings.Contains(r.body, `"cwd"`) {
		t.Fatalf("a host with no roots says it takes a directory: %s", r.body)
	}
	if text := e.getText(tok, "/v1/hosts"); strings.Contains(text.body, "cwd") {
		t.Fatalf("the text flags say cwd: %s", text.body)
	}
	expect(t, e.split(tok, "work", "0", `{"direction":"v","dir":"/tmp"}`), http.StatusBadRequest, "a directory where none is taken")
	if n := ts.paneCount("work:0"); n != 1 {
		t.Fatalf("panes in window 0: %d", n)
	}
	// Without a directory the split is what it always was.
	r = e.split(e.token("plain", []string{"*"}, []string{"*"}), "work", "0", `{"direction":"v"}`)
	expect(t, r, http.StatusCreated, "a split with no directory")
	if n := ts.paneCount("work:0"); n != 2 {
		t.Fatalf("panes in window 0: %d", n)
	}
}

// 234
func TestCreate234_APaneStartsInTheDirectoryTheSplitNamed(t *testing.T) {
	e, ts, root, _, _ := whereEnv(t)
	tok := e.token("all", []string{"*"}, []string{"*"})
	r := e.get(tok, "/v1/hosts")
	expect(t, r, http.StatusOK, "hosts")
	if !strings.Contains(r.body, `"cwd":true`) {
		t.Fatalf("a host with roots does not say it takes a directory: %s", r.body)
	}
	if text := e.getText(tok, "/v1/hosts"); !strings.Contains(text.body, "cwd") {
		t.Fatalf("the text flags lack cwd: %s", text.body)
	}
	// The source pane's shell stands in root/docs; the new pane is asked
	// for the root itself, which is not where it would have started.
	made1 := made(t, mustSplit(t, e, "one", `{"direction":"v","dir":"`+root+`"}`))
	waitFor(t, "the new pane's directory", func() bool { return ts.pathOf(made1.Pane.PaneID) == root })
	// And one deeper than the source's own.
	plans := filepath.Join(root, "docs", "plans")
	made2 := made(t, mustSplit(t, e, "two", `{"direction":"v","dir":"`+plans+`"}`))
	waitFor(t, "the deeper directory", func() bool { return ts.pathOf(made2.Pane.PaneID) == plans })
	// Without a directory, where the source pane stands, as ever.
	made3 := made(t, mustSplit(t, e, "three", `{"direction":"v"}`))
	docs := filepath.Join(root, "docs")
	waitFor(t, "the source's own directory", func() bool { return ts.pathOf(made3.Pane.PaneID) == docs })
	// Both audits name the directory asked for and the pane made.
	logs, _ := os.ReadFile(filepath.Join(e.logs, "hub.log"))
	agentLog, _ := os.ReadFile(filepath.Join(e.logs, "agent-"+host+".log"))
	for _, want := range []string{"audit split", "dir=" + plans, "made=" + made2.Pane.PaneID, "result=ok"} {
		if !strings.Contains(string(logs), want) {
			t.Fatalf("hub audit lacks %q:\n%s", want, logs)
		}
	}
	for _, want := range []string{"op=split", "dir=" + plans, "made=" + made2.Pane.PaneID} {
		if !strings.Contains(string(agentLog), want) {
			t.Fatalf("agent audit lacks %q:\n%s", want, agentLog)
		}
	}
}

// mustSplit splits work:0 with a token of its own, since a creation costs
// the principal's one per two seconds.
func mustSplit(t *testing.T, e *env, name, body string) resp {
	t.Helper()
	r := e.split(e.token(name, []string{"*"}, []string{"*"}), "work", "0", body)
	expect(t, r, http.StatusCreated, "split "+name)
	return r
}
