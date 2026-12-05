//go:build e2e

package e2e

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"unicode/utf8"
)

// The last answer of a pane: the turn-ended hook hands the agent what
// the AI CLI said, an agent started with --last-answers keeps it for
// the pane in memory, and a reader of the pane asks for it. Without the
// flag nothing is kept and the reader gets the screen's last lines.

type lastView struct {
	Text    string `json:"text"`
	Source  string `json:"source"`
	At      int64  `json:"at"`
	Cut     bool   `json:"cut"`
	Interim bool   `json:"interim"`
}

// lastEnv is basic with the agent's flags given.
func lastEnv(t *testing.T, agentArgs ...string) (*env, *tmuxServer, *agentProc, string) {
	e := newEnv(t)
	ts := newTmux(t)
	a := e.pairAgent(host, ts, agentArgs...)
	e.expose(ts, "work:0.0", "--write")
	return e, ts, a, strings.TrimSpace(paneIDOf(ts, "work:0.0"))
}

// stopPayload is what a turn-ended hook is handed, with the answer.
func stopPayload(answer string, more map[string]any) string {
	v := map[string]any{"hook_event_name": "Stop", "last_assistant_message": answer}
	for k, x := range more {
		v[k] = x
	}
	raw, _ := json.Marshal(v)
	return string(raw)
}

func (e *env) stopFrom(harness string, a *agentProc, pane, payload string) {
	e.t.Helper()
	cmd := exec.Command(bin, "notify", "--from", harness, "--dir", a.dir, "--pane", pane)
	cmd.Stdin = strings.NewReader(payload)
	if out, err := cmd.CombinedOutput(); err != nil {
		e.t.Fatalf("notify: %v %s", err, out)
	}
}

func (e *env) last(tok, address string) lastView {
	e.t.Helper()
	r := e.get(tok, "/v1/panes/"+address+"/last")
	expect(e.t, r, http.StatusOK, "last of "+address)
	var v lastView
	if err := json.Unmarshal([]byte(r.body), &v); err != nil {
		e.t.Fatalf("last: %v: %s", err, r.body)
	}
	return v
}

// 265
func TestSec265_LastNeedsATokenAndTheReadGrant(t *testing.T) {
	e, ts, a, pane := lastEnv(t, "--last-answers")
	ts.split("work:0.0")
	ts.split("work:0.0")
	e.expose(ts, "work:0.1")
	// work:0.2 stays hidden.
	other := strings.TrimSpace(paneIDOf(ts, "work:0.1"))
	hidden := strings.TrimSpace(paneIDOf(ts, "work:0.2"))
	const mine, theirs, secret = "LASTPROBE253 answer of the first pane", "LASTPROBE253 answer of the second pane", "LASTPROBE253 answer of the hidden pane"
	remember(mine, theirs, secret)
	e.hook(a, pane, stopPayload(mine, nil))
	e.hook(a, other, stopPayload(theirs, nil))
	// A hidden pane's hook is refused by the agent; nothing is kept for it.
	cmd := exec.Command(bin, "notify", "--from", "claude-code", "--dir", a.dir, "--pane", hidden)
	cmd.Stdin = strings.NewReader(stopPayload(secret, nil))
	cmd.Run()

	for _, tok := range []string{"", "mxt_notatoken0000000000000000000000000000"} {
		r := e.get(tok, "/v1/panes/"+shell0+"/last")
		expect(t, r, http.StatusUnauthorized, "last without a good token")
		if strings.Contains(r.body, "LASTPROBE253") {
			t.Fatalf("an answer without a token: %s", r.body)
		}
	}
	narrow := e.token("narrow", []string{shell0}, nil)
	elsewhere := e.token("elsewhere", []string{"bob-desktop/*"}, nil)
	unknown := e.get(narrow, "/v1/panes/"+host+"/work/9.9/last")
	expect(t, unknown, http.StatusNotFound, "last of a pane that is not there")
	for what, r := range map[string]resp{
		"a pane the token may not read":       e.get(narrow, "/v1/panes/"+host+"/work/0.1/last"),
		"a host the token may not read":       e.get(elsewhere, "/v1/panes/"+shell0+"/last"),
		"a pane that is not exposed":          e.get(narrow, "/v1/panes/"+host+"/work/0.2/last"),
		"a hidden pane, for a reader of all":  e.get(e.token("all", []string{"*"}, nil), "/v1/panes/"+host+"/work/0.2/last"),
		"a pane the token may not read, text": e.getText(narrow, "/v1/panes/"+host+"/work/0.1/last"),
	} {
		expect(t, r, http.StatusNotFound, what)
		if r.body != unknown.body || strings.Contains(r.body, "LASTPROBE253") {
			t.Fatalf("%s: %s, want what an unknown pane says: %s", what, r.body, unknown.body)
		}
	}
	// Each pane's answer is its own.
	if v := e.last(narrow, shell0); v.Source != "hook" || v.Text != mine {
		t.Fatalf("the first pane: %+v", v)
	}
	if v := e.last(e.token("both", []string{host + "/*"}, nil), host+"/work/0.1"); v.Source != "hook" || v.Text != theirs {
		t.Fatalf("the second pane: %+v", v)
	}
}

// 266
func TestSec266_WithoutTheFlagNoAnswerIsKeptOrServed(t *testing.T) {
	e, _, a, pane := lastEnv(t)
	tok := e.token("reader", []string{host + "/*"}, nil)
	const answer = "LASTPROBE254 the build fails in the linker step"
	remember(answer)
	e.hook(a, pane, stopPayload(answer, nil))
	waitFor(t, "done", func() bool { return e.attention(tok, shell0) == "done" })

	v := e.last(tok, shell0)
	if v.Source != "screen" || v.At != 0 || v.Cut || v.Interim || strings.Contains(v.Text, "LASTPROBE254") {
		t.Fatalf("an agent without --last-answers: %+v", v)
	}
	for _, path := range []string{"/v1/hosts", "/v1/panes", "/v1/inbox", "/v1/events", "/v1/panes/" + shell0, "/v1/panes/" + shell0 + "/last"} {
		for _, r := range []resp{e.get(tok, path), e.getText(tok, path)} {
			if strings.Contains(r.body, "LASTPROBE254") {
				t.Fatalf("%s holds the answer: %s", path, r.body)
			}
		}
	}
	var hosts struct {
		Hosts []struct {
			Name string `json:"name"`
			Last bool   `json:"last"`
		} `json:"hosts"`
	}
	json.Unmarshal([]byte(e.get(tok, "/v1/hosts").body), &hosts)
	if len(hosts.Hosts) != 1 || hosts.Hosts[0].Last {
		t.Fatalf("hosts: %+v", hosts)
	}
	if r := e.getText(tok, "/v1/hosts"); strings.Contains(r.body, "last") {
		t.Fatalf("text hosts names last: %s", r.body)
	}
}

// 267
func TestSec267_AnAnswerIsServedAsTextBoundedAndCleaned(t *testing.T) {
	e, _, a, pane := lastEnv(t, "--last-answers")
	tok := e.token("reader", []string{host + "/*"}, nil)

	e.hook(a, pane, stopPayload("LASTPROBE255 red\x1b[31m bell\x07 nul\x00 csi\u009b line\r\nnext\ttab ‮", nil))
	v := e.last(tok, shell0)
	if v.Source != "hook" || v.Text != "LASTPROBE255 red[31m bell nul csi line\nnext\ttab ‮" {
		t.Fatalf("cleaned: %q", v.Text)
	}
	for _, charset := range []string{"", "?charset=latin1", "?charset=ascii"} {
		r := e.getText(tok, "/v1/panes/"+shell0+"/last"+charset)
		expect(t, r, http.StatusOK, "text mode "+charset)
		if !strings.HasPrefix(r.header.Get("Content-Type"), "text/plain") {
			t.Fatalf("content type: %s", r.header.Get("Content-Type"))
		}
		for _, b := range []byte(r.body) {
			if (b < 0x20 && b != '\n' && b != '\t') || b == 0x7f {
				t.Fatalf("text mode %s holds control byte %#x: %q", charset, b, r.body)
			}
		}
		if !strings.HasPrefix(r.body, "hook\t") || !strings.Contains(r.body, "\t0\t0\n\nLASTPROBE255 red[31m") {
			t.Fatalf("text mode %s: %q", charset, r.body)
		}
	}

	// A long answer keeps its end, whole runes only.
	long := strings.Repeat("é long answer ", 40000) + "LASTPROBE255 the conclusion."
	e.hook(a, pane, stopPayload(long, nil))
	v = e.last(tok, shell0)
	if !v.Cut || len(v.Text) > 16<<10 || len(v.Text) < 15<<10 || !utf8.ValidString(v.Text) || !strings.HasSuffix(v.Text, "LASTPROBE255 the conclusion.") {
		t.Fatalf("long: cut %v, %d bytes, valid %v, ends %q", v.Cut, len(v.Text), utf8.ValidString(v.Text), v.Text[max(0, len(v.Text)-40):])
	}

	// An answer that is nothing but control characters replaces nothing.
	e.hook(a, pane, stopPayload("\x1b\x00\n", nil))
	if w := e.last(tok, shell0); w.Text != v.Text {
		t.Fatalf("an empty answer replaced the kept one: %q", w.Text[:min(40, len(w.Text))])
	}
}

// 268
func TestSec268_AnAnswerGoesWithItsPanesExposure(t *testing.T) {
	e, ts, a, pane := lastEnv(t, "--last-answers")
	tok := e.token("reader", []string{host + "/*"}, nil)
	const answer = "LASTPROBE256 kept while exposed"
	remember(answer)
	e.hook(a, pane, stopPayload(answer, nil))
	if v := e.last(tok, shell0); v.Text != answer {
		t.Fatalf("kept: %+v", v)
	}
	e.mustCLI("unexpose", "--tmux-name", ts.name, "-t", "work:0.0")
	waitFor(t, "the pane gone for the reader", func() bool {
		r := e.get(tok, "/v1/panes/"+shell0+"/last")
		if strings.Contains(r.body, "LASTPROBE256") && r.status != http.StatusOK {
			t.Fatalf("a refusal with the answer: %s", r.body)
		}
		return r.status == http.StatusNotFound
	})
	e.expose(ts, "work:0.0", "--write")
	waitFor(t, "the pane back", func() bool { return e.get(tok, "/v1/panes/"+shell0+"/last").status == http.StatusOK })
	if v := e.last(tok, shell0); v.Source != "screen" || strings.Contains(v.Text, "LASTPROBE256") {
		t.Fatalf("exposed again: %+v", v)
	}
}

// 269
func TestSec269_LastRefusesBadParametersAndABurst(t *testing.T) {
	e, _, a, pane := lastEnv(t, "--last-answers")
	tok := e.token("reader", []string{host + "/*"}, nil)
	e.hook(a, pane, stopPayload("LASTPROBE257 short", nil))
	for _, q := range []string{"?charset=klingon", "?charset=ascii&charset=latin1"} {
		expect(t, e.getText(tok, "/v1/panes/"+shell0+"/last"+q), http.StatusBadRequest, q)
	}
	for _, addr := range []string{host + "/work/0.0/last", host + "/work/x.y", host + "/..%2f..%2fetc/0.0", host + "/work/0." + strings.Repeat("9", 4000)} {
		if r := e.get(tok, "/v1/panes/"+addr+"/last"); r.status != http.StatusNotFound && r.status != http.StatusBadRequest {
			t.Fatalf("%.60s: %d %s", addr, r.status, r.body)
		}
	}
	// Writing is not offered.
	if r := e.post(tok, "/v1/panes/"+shell0+"/last", `{"text":"LASTPROBE257 planted"}`); r.status < 400 {
		t.Fatalf("a post to last: %d %s", r.status, r.body)
	}
	if v := e.last(tok, shell0); v.Text != "LASTPROBE257 short" {
		t.Fatalf("after the refusals: %+v", v)
	}
	limited := false
	for i := 0; i < 60 && !limited; i++ {
		r := e.get(tok, "/v1/panes/"+shell0+"/last")
		limited = r.status == http.StatusTooManyRequests
		if limited && strings.Contains(r.body, "LASTPROBE257") {
			t.Fatalf("a refusal with the answer: %s", r.body)
		}
	}
	if !limited {
		t.Fatal("sixty asks in a row were all answered")
	}
	// The limit is the principal's own.
	if v := e.last(e.token("another", []string{host + "/*"}, nil), shell0); v.Text != "LASTPROBE257 short" {
		t.Fatalf("another principal: %+v", v)
	}
}

// 270
func TestFlow270_TheLastAnswerIsTheHooksAndTheNextReplacesIt(t *testing.T) {
	e, _, a, pane := lastEnv(t, "--last-answers")
	tok := e.token("reader", []string{host + "/*"}, nil)
	full := e.token("full", []string{host + "/*"}, []string{host + "/*"})
	const first = "LASTPROBE258 The build fails in the linker step.\n\nI pinned the library and the tests pass."
	remember("LASTPROBE258 The build fails")

	// Before any turn ended: the screen.
	if v := e.last(tok, shell0); v.Source != "screen" {
		t.Fatalf("before a turn: %+v", v)
	}
	e.hook(a, pane, stopPayload(first, map[string]any{"background_tasks": []any{}, "session_crons": []any{}}))
	waitFor(t, "done", func() bool { return e.attention(tok, shell0) == "done" })
	v := e.last(tok, shell0)
	if v.Source != "hook" || v.Text != first || v.At == 0 || v.Cut || v.Interim {
		t.Fatalf("first: %+v", v)
	}
	if r := e.get(tok, "/v1/panes/"+shell0+"/last"); r.header.Get("Muxway-Pane") != pane || !strings.HasPrefix(r.header.Get("Content-Type"), "application/json") {
		t.Fatalf("headers: %v", r.header)
	}
	// The event and the listing still carry nothing of it.
	for _, path := range []string{"/v1/events", "/v1/panes", "/v1/inbox", "/v1/hosts"} {
		if r := e.get(tok, path); strings.Contains(r.body, "LASTPROBE258") {
			t.Fatalf("%s holds the answer: %s", path, r.body)
		}
	}
	if r := e.get(tok, "/v1/hosts"); !strings.Contains(r.body, `"last":true`) {
		t.Fatalf("hosts: %s", r.body)
	}
	if r := e.getText(tok, "/v1/hosts"); !strings.Contains(r.body, "|last") {
		t.Fatalf("text hosts: %s", r.body)
	}

	// A new prompt leaves it; a turn that ends with work running is interim.
	e.hook(a, pane, `{"hook_event_name":"UserPromptSubmit","prompt":"go on"}`)
	if v := e.last(tok, shell0); v.Text != first || v.Interim {
		t.Fatalf("while the next turn runs: %+v", v)
	}
	e.hook(a, pane, stopPayload("LASTPROBE258 started the tests in the background", map[string]any{
		"background_tasks": []any{map[string]any{"id": "b1", "type": "shell", "status": "running"}}}))
	if v := e.last(tok, shell0); v.Text != "LASTPROBE258 started the tests in the background" || !v.Interim {
		t.Fatalf("with background work: %+v", v)
	}
	e.hook(a, pane, stopPayload("LASTPROBE258 all green", map[string]any{"background_tasks": []any{}}))
	if v := e.last(tok, shell0); v.Text != "LASTPROBE258 all green" || v.Interim {
		t.Fatalf("the turn that followed: %+v", v)
	}
	// A turn that goes on to read its mail is interim too.
	if r := e.mail(full, shell0, "LASTPROBE258 mail for the pane", nil); r.status >= 300 {
		t.Fatalf("mail: %d %s", r.status, r.body)
	}
	if out := e.hookOut(a, pane, stopPayload("LASTPROBE258 before the mail", nil)); !strings.Contains(out, `"decision":"block"`) {
		t.Fatalf("the stop hook with mail: %q", out)
	}
	if v := e.last(tok, shell0); v.Text != "LASTPROBE258 before the mail" || !v.Interim {
		t.Fatalf("going on to the mail: %+v", v)
	}
	// A turn that ends with no answer in its payload keeps what was said.
	e.hook(a, pane, `{"hook_event_name":"Stop"}`)
	if v := e.last(tok, shell0); v.Text != "LASTPROBE258 before the mail" {
		t.Fatalf("a turn without an answer: %+v", v)
	}
}

// 271
func TestFlow271_CodexGivesItsAnswerOtherPanesTheirScreen(t *testing.T) {
	e, ts, a, pane := lastEnv(t, "--last-answers")
	tok := e.token("reader", []string{host + "/*"}, nil)
	ts.split("work:0.0")
	e.expose(ts, "work:0.1", "--write")
	other := strings.TrimSpace(paneIDOf(ts, "work:0.1"))

	e.stopFrom("codex", a, pane, stopPayload("LASTPROBE259 codex is done", nil))
	if v := e.last(tok, shell0); v.Source != "hook" || v.Text != "LASTPROBE259 codex is done" {
		t.Fatalf("codex: %+v", v)
	}
	// A CLI whose hook hands no answer over, and a plain shell: the screen.
	e.stopFrom("gemini", a, other, `{"hook_event_name":"AfterAgent","last_assistant_message":"LASTPROBE259 not taken","prompt_response":"LASTPROBE259 not taken"}`)
	ts.must("send-keys", "-t", "work:0.1", "-l", "clear; printf 'one\\n\\n\\ntwo  \\nSCREEN259 three\\n'")
	ts.must("send-keys", "-t", "work:0.1", "Enter")
	waitFor(t, "the screen's last lines", func() bool {
		v := e.last(tok, host+"/work/0.1")
		return v.Source == "screen" && strings.Contains(v.Text, "one\ntwo\nSCREEN259 three")
	})
	if v := e.last(tok, host+"/work/0.1"); strings.Contains(v.Text, "not taken") || v.Cut || v.Interim || v.At != 0 {
		t.Fatalf("the screen: %+v", v)
	}
	if r := e.getText(tok, "/v1/panes/"+host+"/work/0.1/last"); !strings.HasPrefix(r.body, "screen\t\t0\t0\n\n") {
		t.Fatalf("text mode of a screen: %q", r.body)
	}

	// An agent that restarts has forgotten; the next turn is kept again.
	stop(a.cmd)
	e.waitOnline(host, false)
	e.runAgent(a, ts)
	e.waitOnline(host, true)
	if v := e.last(tok, shell0); v.Source != "screen" || strings.Contains(v.Text, "LASTPROBE259") {
		t.Fatalf("after a restart: %+v", v)
	}
	e.hook(a, pane, stopPayload("LASTPROBE259 after the restart", nil))
	if v := e.last(tok, shell0); v.Source != "hook" || v.Text != "LASTPROBE259 after the restart" {
		t.Fatalf("the next turn: %+v", v)
	}
}

// 272
func TestFlow272_LastFromTheCommandLineAndMCP(t *testing.T) {
	e, _, a, pane := lastEnv(t, "--last-answers")
	tok := e.token("reader", []string{host + "/*"}, nil)
	const answer = "LASTPROBE260 The build failed twice.\nThe third run passed. Ship it?"
	e.hook(a, pane, stopPayload(answer, nil))
	environ := e.clientEnv(tok)

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"last", shell0}, answer + "\n"},
		{[]string{"last", shell0, "--sentence"}, "Ship it?\n"},
		{[]string{"last", shell0, "--lines", "1"}, "The third run passed. Ship it?\n"},
	} {
		out, errOut, code := e.runClient(environ, c.args...)
		if code != 0 || out != c.want || !strings.Contains(errOut, "the AI CLI's answer") {
			t.Fatalf("client %v: %d %q %q", c.args, code, out, errOut)
		}
	}
	out, _, code := e.runClient(environ, "last", shell0, "--json")
	var v lastView
	if code != 0 || json.Unmarshal([]byte(out), &v) != nil || v.Text != answer || v.Source != "hook" {
		t.Fatalf("client last --json: %d %q", code, out)
	}
	if _, errOut, code := e.runClient(environ, "last", host+"/work/9.9"); code != 1 || !strings.Contains(errOut, "not_found") {
		t.Fatalf("client last of an unknown pane: %d %q", code, errOut)
	}
	if _, _, code := e.runClient(environ, "last", shell0, "--sentence", "--lines", "2"); code == 0 {
		t.Fatal("client last with both cuts was taken")
	}

	cmd := exec.Command(bin, "mcp")
	cmd.Env = environ
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	cmd.Stderr = e.logFile("mcp")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	rd := bufio.NewReader(stdout)
	call := func(line string) (string, bool) {
		t.Helper()
		io.WriteString(stdin, line+"\n")
		raw, err := rd.ReadString('\n')
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		var v struct {
			Result struct {
				Content []struct{ Text string } `json:"content"`
				IsError bool                    `json:"isError"`
				Tools   []struct{ Name string } `json:"tools"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			t.Fatalf("not JSON: %q", raw)
		}
		if len(v.Result.Tools) > 0 {
			var names []string
			for _, tool := range v.Result.Tools {
				names = append(names, tool.Name)
			}
			return strings.Join(names, " "), false
		}
		if len(v.Result.Content) == 0 {
			return "", v.Result.IsError
		}
		return v.Result.Content[0].Text, v.Result.IsError
	}
	call(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`)
	if names, _ := call(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`); len(strings.Fields(names)) != 13 || !strings.Contains(" "+names+" ", " last ") {
		t.Fatalf("tools: %s", names)
	}
	if got, isErr := call(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"last","arguments":{"address":"` + shell0 + `"}}}`); isErr || got != "the AI CLI's answer\n\n"+answer {
		t.Fatalf("last: %v %q", isErr, got)
	}
	if got, isErr := call(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"last","arguments":{"address":"` + shell0 + `","part":"sentence"}}}`); isErr || got != "the AI CLI's answer\n\nShip it?" {
		t.Fatalf("last sentence: %v %q", isErr, got)
	}
	if got, isErr := call(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"last","arguments":{"address":"` + host + `/work/9.9"}}}`); !isErr || !strings.Contains(got, "not_found") {
		t.Fatalf("last of an unknown pane: %v %q", isErr, got)
	}
	if got, isErr := call(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"last","arguments":{"address":"` + shell0 + `","part":"everything"}}}`); !isErr {
		t.Fatalf("an unknown part: %q", got)
	}
}
