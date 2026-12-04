//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Starters: a split may name the AI CLI the new pane begins with. It is
// a word of a fixed list and never a command: the agent types its own
// command for it into the new pane, and only for a CLI it found on the
// host.

// startEnv is whereEnv with stand-ins for two of the CLIs on the PATH of
// the agent and of the panes: each says its name and where it runs, and
// stays. The others are not installed.
func startEnv(t *testing.T) (e *env, ts *tmuxServer, root, home string) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "bin")
	os.MkdirAll(bin, 0o700)
	for _, name := range []string{"claude", "codex"} {
		script := "#!/bin/sh\necho \"stand-in $(basename \"$0\") at $PWD\"\nexec sleep 600\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// A file of a starter's name that cannot run is not an installed CLI.
	os.WriteFile(filepath.Join(bin, "gemini"), []byte("#!/bin/sh\n"), 0o600)
	// The PATH is the stand-ins and the system's own directories, so a
	// CLI installed on the machine the suite runs on is not found.
	t.Setenv("PATH", strings.Join([]string{bin, "/usr/bin", "/bin"}, string(os.PathListSeparator)))
	e, ts, root, home, _ = whereEnv(t)
	// A new pane's shell is the suite's bare one with the stand-ins on
	// its PATH: a login shell would set a PATH of its own.
	ts.must("set-option", "-g", "default-command", strings.Replace(shell(), "PATH=", "PATH="+bin+":", 1))
	return e, ts, root, home
}

// 244
func TestSec244_AStarterIsAWordOfTheListAndNeverACommand(t *testing.T) {
	e, ts, _, _ := startEnv(t)
	marker := filepath.Join(e.dir, "ran")
	for i, c := range []struct {
		body string
		code string
	}{
		{`{"direction":"v","start":"touch ` + marker + `"}`, "bad_input"},         // a command
		{`{"direction":"v","start":"claude; touch ` + marker + `"}`, "bad_input"}, // a word and more
		{`{"direction":"v","start":"claude --resume"}`, "bad_input"},              // a word with a flag
		{`{"direction":"v","start":"Claude"}`, "bad_input"},                       // not the word as listed
		{`{"direction":"v","start":"sh"}`, "bad_input"},                           // installed, but no starter
		{`{"direction":"v","start":"gemini"}`, "bad_input"},                       // a starter the host has not got
		{`{"direction":"v","start":"opencode"}`, "bad_input"},
		{`{"direction":"v","start":"` + strings.Repeat("c", 5000) + `"}`, "bad_input"},
		{`{"direction":"v","start":["claude"]}`, "bad_json"},
		{`{"direction":"v","start":true}`, "bad_json"},
		{`{"start":"claude"}`, "bad_input"}, // no direction
	} {
		tok := e.token(fmt.Sprintf("s%d", i), []string{"*"}, []string{"*"})
		r := e.split(tok, "work", "0", c.body)
		if r.status != http.StatusBadRequest || !strings.Contains(r.body, c.code) {
			t.Fatalf("%.80s: %d %s", c.body, r.status, r.body)
		}
	}
	if n := ts.paneCount("work:0"); n != 1 {
		t.Fatalf("panes in window 0: %d", n)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a command sent as a starter ran")
	}
	if out := ts.capture("work:0.0"); strings.Contains(out, "touch") || strings.Contains(out, "stand-in") {
		t.Fatalf("something was typed into the source pane:\n%s", out)
	}
}

// 245
func TestSec245_AStarterNeedsTheWriteGrantLikeTheSplitItself(t *testing.T) {
	e, ts, _, _ := startEnv(t)
	body := `{"direction":"v","start":"claude"}`
	reader := e.token("reader", []string{host + "/*"}, nil)
	expect(t, e.split(reader, "work", "0", body), http.StatusForbidden, "read-only split with a starter")
	if n := ts.paneCount("work:0"); n != 1 {
		t.Fatalf("panes in window 0: %d", n)
	}
	// A grant on one pane does not reach the sibling: the pane is closed
	// again, and the CLI with it.
	one := e.token("one", []string{host + "/work/0.0"}, []string{host + "/work/0.0"})
	expect(t, e.split(one, "work", "0", body), http.StatusForbidden, "sibling outside the grant")
	waitFor(t, "the undo", func() bool { return ts.paneCount("work:0") == 1 })
	if out := ts.capture("work:0.0"); strings.Contains(out, "stand-in") {
		t.Fatalf("the CLI was started in the source pane:\n%s", out)
	}
	// Both audits name the starter.
	logs, _ := os.ReadFile(filepath.Join(e.logs, "hub.log"))
	if !strings.Contains(string(logs), "start=claude") || !strings.Contains(string(logs), "undone=true") {
		t.Fatalf("hub audit:\n%s", logs)
	}
	agentLog, _ := os.ReadFile(filepath.Join(e.logs, "agent-"+host+".log"))
	if !strings.Contains(string(agentLog), "start=claude") {
		t.Fatalf("agent audit:\n%s", agentLog)
	}
}

// 246
func TestCreate246_TheHostNamesItsStartersAndASplitBeginsWithOne(t *testing.T) {
	e, ts, root, home := startEnv(t)
	tok := e.token("all", []string{"*"}, []string{"*"})
	r := e.get(tok, "/v1/hosts")
	expect(t, r, http.StatusOK, "hosts")
	// Installed, in the order of the fixed list; the file that cannot run
	// and the ones that are not there are left out.
	if !strings.Contains(r.body, `"start":true`) || !strings.Contains(r.body, `"starters":["claude","codex"]`) {
		t.Fatalf("the host's starters: %s", r.body)
	}
	if text := e.getText(tok, "/v1/hosts"); !strings.Contains(text.body, "start=claude,codex") {
		t.Fatalf("the text flags: %s", text.body)
	}
	// With a directory, with home, and with neither.
	docs := filepath.Join(root, "docs")
	for i, c := range []struct {
		body, name, at string
	}{
		{`{"direction":"v","start":"claude","dir":"` + root + `"}`, "claude", root},
		{`{"direction":"v","start":"codex","home":true}`, "codex", home},
		{`{"direction":"v","start":"claude"}`, "claude", docs},
	} {
		m := made(t, mustSplit(t, e, fmt.Sprintf("start%d", i), c.body))
		want := "stand-in " + c.name + " at " + c.at
		waitFor(t, want, func() bool {
			return strings.Contains(strings.ReplaceAll(ts.capture(m.Pane.PaneID), "\n", ""), want)
		})
	}
	// An empty word is no starter: a bare pane, as before.
	m := made(t, mustSplit(t, e, "bare", `{"direction":"v","start":""}`))
	waitFor(t, "the bare pane's shell", func() bool { return ts.pathOf(m.Pane.PaneID) == docs })
	if out := ts.capture(m.Pane.PaneID); strings.Contains(out, "stand-in") {
		t.Fatalf("a CLI started in the bare pane:\n%s", out)
	}
}
