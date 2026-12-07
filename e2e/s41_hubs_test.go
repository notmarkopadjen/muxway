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
	"time"

	"github.com/notmarkopadjen/muxway/internal/secure"
)

// An agent serves several hubs: one tmux server, one notify socket and
// one state, a link per hub. The host is alice-laptop on its first hub
// and alice on the further one, named work.
// docs/plans/2026-12-07-an-agent-serves-several-hubs.md.

const (
	workHost   = "alice"
	workShell0 = workHost + "/work/0.0"
)

// pairWith pairs an agent's directory with this environment's hub: its
// first hub, or with --hub a further one.
func (e *env) pairWith(dir, host string, extra ...string) {
	e.t.Helper()
	code := e.mustCLI("hub", "pair-code", "--dir", e.hubDir, "--host", host)
	remember(code)
	if pc, err := secure.ParsePairCode(code); err == nil {
		remember(pc.Secret)
	}
	args := append([]string{"agent", "pair", "--dir", dir, "--ca", filepath.Join(e.dir, "ca.pem")}, extra...)
	e.mustCLI(append(args, code)...)
}

// pairedTwice is two hubs and one agent's directory paired with both,
// the agent not yet running.
func pairedTwice(t *testing.T, agentArgs ...string) (home, work *env, ts *tmuxServer, a *agentProc) {
	t.Helper()
	home = newEnv(t)
	work = newEnvAs(t, "localhost")
	ts = newTmux(t)
	dir := filepath.Join(home.dir, "agent-"+host)
	home.pairWith(dir, host)
	work.pairWith(dir, workHost, "--hub", "work")
	rememberFile(filepath.Join(dir, "agent.key"))
	rememberFile(filepath.Join(dir, "hubs", "work", "agent.key"))
	return home, work, ts, &agentProc{host: host, dir: dir, args: agentArgs}
}

// twoHubs is pairedTwice with the agent running, online on both, and
// the first pane exposed for writing.
func twoHubs(t *testing.T, agentArgs ...string) (home, work *env, ts *tmuxServer, a *agentProc) {
	t.Helper()
	home, work, ts, a = pairedTwice(t, agentArgs...)
	home.runAgent(a, ts)
	home.waitOnline(host, true)
	work.waitOnline(workHost, true)
	home.expose(ts, "work:0.0", "--write")
	return home, work, ts, a
}

func full(e *env) string { return e.token("full", []string{"*"}, []string{"*"}) }

func mailID(t *testing.T, r resp) uint64 {
	t.Helper()
	expect(t, r, http.StatusCreated, "mail")
	var v struct {
		Mail struct {
			ID uint64 `json:"id"`
		} `json:"mail"`
	}
	json.Unmarshal([]byte(r.body), &v)
	if v.Mail.ID == 0 {
		t.Fatalf("no mail id: %s", r.body)
	}
	return v.Mail.ID
}

// 276: a hub's reader is shown the mail that came through that hub and
// no word of the other's; the process in the pane reads all of it, each
// with its hub's name.
func TestSec276_AHubReadsOnlyTheMailThatCameThroughIt(t *testing.T) {
	home, work, ts, a := twoHubs(t)
	hTok, wTok := full(home), full(work)
	id := paneIDOf(ts, "work:0.0")
	mailID(t, home.mail(hTok, shell0, "homecanary276", nil))
	mailID(t, work.mail(wTok, workShell0, "workcanary276", nil))

	r := home.get(hTok, "/v1/panes/"+shell0+"/mail")
	expect(t, r, http.StatusOK, "home's mailbox")
	if !strings.Contains(r.body, "homecanary276") || strings.Contains(r.body, "workcanary276") || strings.Contains(r.body, `"hub"`) {
		t.Fatalf("home's reader: %s", r.body)
	}
	r = work.get(wTok, "/v1/panes/"+workShell0+"/mail")
	expect(t, r, http.StatusOK, "work's mailbox")
	if !strings.Contains(r.body, "workcanary276") || strings.Contains(r.body, "homecanary276") || strings.Contains(r.body, `"hub"`) {
		t.Fatalf("work's reader: %s", r.body)
	}
	// The count on a hub's listing is of that hub's mail.
	if h, w := home.unread(hTok, shell0), work.unread(wTok, workShell0); h != 1 || w != 1 {
		t.Fatalf("unread on the listings: home %d, work %d", h, w)
	}
	mailID(t, work.mail(wTok, workShell0, "workcanary276 again", nil))
	if h, w := home.unread(hTok, shell0), work.unread(wTok, workShell0); h != 1 || w != 2 {
		t.Fatalf("unread after work's second: home %d, work %d", h, w)
	}
	got, errs, code := home.readMail(a, id)
	if code != 0 || !strings.Contains(got, "  hub default\nhomecanary276\n") || !strings.Contains(got, "  hub work\nworkcanary276\n") {
		t.Fatalf("the process reads: %d %q %q", code, got, errs)
	}
	// Reading marked both read, and each hub still sees only its own.
	if box := work.mailbox(wTok, workShell0); len(box) != 2 || box[0].Text != "workcanary276" || box[0].ReadAt == 0 {
		t.Fatalf("work's reader after the read: %+v", box)
	}
}

// 277: each link pins its own hub's key. A further hub that cannot prove
// the key its pairing holds is never talked to, and the first hub's link
// is untouched by it.
func TestSec277_ALinkTalksOnlyToTheHubItsPairingPinned(t *testing.T) {
	home, work, ts, a := pairedTwice(t)
	var first, further map[string]any
	raw, _ := os.ReadFile(filepath.Join(a.dir, "agent.json"))
	json.Unmarshal(raw, &first)
	path := filepath.Join(a.dir, "hubs", "work", "agent.json")
	raw, _ = os.ReadFile(path)
	json.Unmarshal(raw, &further)
	if first["hub_key"] == further["hub_key"] || first["hub_key"] == nil {
		t.Fatalf("the two hubs' keys: %v %v", first["hub_key"], further["hub_key"])
	}
	// The pairing with work now holds home's key: work is an impostor to it.
	further["hub_key"] = first["hub_key"]
	raw, _ = json.Marshal(further)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	home.runAgent(a, ts)
	home.waitOnline(host, true)
	home.expose(ts, "work:0.0", "--write")
	waitFor(t, "the link to work refused", func() bool {
		return strings.Contains(home.agentLog(host), "did not prove the pinned key")
	})
	work.waitOnline(workHost, false)
	expect(t, home.get(full(home), "/v1/panes/"+shell0), http.StatusOK, "home, beside a refused link")
	if r := work.get(full(work), "/v1/panes/"+workShell0); r.status == http.StatusOK {
		t.Fatalf("work read a pane over a link that never stood: %s", r.body)
	}
}

// 278: a further hub's name is narrow, a first hub comes first, and what
// lies under hubs/ is a pairing or the agent does not start.
func TestSec278_AFurtherHubsNameAndDirectoryAreChecked(t *testing.T) {
	home, work, ts, a := pairedTwice(t)
	code := work.mustCLI("hub", "pair-code", "--dir", work.hubDir, "--host", "bob")
	remember(code)
	ca := filepath.Join(work.dir, "ca.pem")
	for _, bad := range []string{"default", "../x", "Work", "a_b", "a b", strings.Repeat("a", 33), "."} {
		if out, err := home.cli("agent", "pair", "--dir", a.dir, "--ca", ca, "--hub", bad, code); err == nil {
			t.Fatalf("paired a hub named %q: %s", bad, out)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(a.dir, "hubs"))
	if len(entries) != 1 || entries[0].Name() != "work" {
		t.Fatalf("a refused name left something under hubs/: %v", entries)
	}
	// A directory with no first hub takes no further one.
	empty := filepath.Join(home.dir, "agent-empty")
	if out, err := home.cli("agent", "pair", "--dir", empty, "--ca", ca, "--hub", "work", code); err == nil || !strings.Contains(err.Error(), "first hub") {
		t.Fatalf("a further hub with no first: %q %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(empty, "hubs")); err == nil {
		t.Fatal("the refused pairing wrote a directory")
	}
	run := func() error {
		_, err := home.cli("agent", "run", "--dir", a.dir, "--tmux-name", ts.name)
		return err
	}
	// A file that is no part of a pairing.
	stray := filepath.Join(a.dir, "hubs", "work", "notes.txt")
	os.WriteFile(stray, []byte("x"), 0o600)
	if err := run(); err == nil || !strings.Contains(err.Error(), "not part of a pairing") {
		t.Fatalf("the agent ran over a stray file: %v", err)
	}
	os.Remove(stray)
	// A directory whose name is no hub's.
	odd := filepath.Join(a.dir, "hubs", "Odd_Name")
	os.Mkdir(odd, 0o700)
	if err := run(); err == nil || !strings.Contains(err.Error(), "not a hub's directory") {
		t.Fatalf("the agent ran over an oddly named directory: %v", err)
	}
	os.Remove(odd)
	// A pairing without its key is not given a new one.
	key := filepath.Join(a.dir, "hubs", "work", "agent.key")
	held, _ := os.ReadFile(key)
	os.Remove(key)
	if err := run(); err == nil || !strings.Contains(err.Error(), "its key is missing") {
		t.Fatalf("the agent ran without a hub's key: %v", err)
	}
	if _, err := os.Stat(key); err == nil {
		t.Fatal("a missing key was made anew")
	}
	os.WriteFile(key, held, 0o600)
}

// 279: with more than one hub the host's audit log names the hub every
// request came through.
func TestSec279_TheAuditLogNamesTheHub(t *testing.T) {
	home, work, _, _ := twoHubs(t)
	expect(t, home.input(full(home), shell0, map[string]string{"text": "echo auditcanary279h"}), http.StatusNoContent, "input through home")
	expect(t, work.input(full(work), workShell0, map[string]string{"text": "echo auditcanary279w"}), http.StatusNoContent, "input through work")
	var viaHome, viaWork bool
	waitFor(t, "both audit lines", func() bool {
		for _, line := range strings.Split(home.agentLog(host), "\n") {
			if !strings.Contains(line, "msg=audit") || !strings.Contains(line, "op=input") {
				continue
			}
			viaHome = viaHome || strings.Contains(line, "hub=default")
			viaWork = viaWork || strings.Contains(line, "hub=work")
		}
		return viaHome && viaWork
	})
	log := home.agentLog(host)
	if strings.Contains(log, "auditcanary279") {
		t.Fatal("typed text in the agent's log")
	}
	if !strings.Contains(log, "msg=\"serving hub\" hub=default") || !strings.Contains(log, "msg=\"serving hub\" hub=work") {
		t.Fatalf("the agent did not say which hubs it serves:\n%s", log)
	}
}

// 280: one notify reaches every hub.
func TestFlow280_ANotificationReachesEveryHub(t *testing.T) {
	home, work, ts, a := twoHubs(t)
	hTok, wTok := full(home), full(work)
	id := paneIDOf(ts, "work:0.0")
	if out, err := home.notify(a, "--pane", id, "--kind", "idle", "--text", "bothcanary280"); err != nil {
		t.Fatalf("notify: %v %s", err, out)
	}
	heard := func(e *env, tok, address string) func() bool {
		return func() bool {
			for _, ev := range e.events(tok, "").Events {
				if ev.Kind == "idle" && ev.Address == address && ev.Text == "bothcanary280" {
					return true
				}
			}
			return false
		}
	}
	waitFor(t, "home hears", heard(home, hTok, shell0))
	waitFor(t, "work hears", heard(work, wTok, workShell0))
	if home.attention(hTok, shell0) != "idle" || work.attention(wTok, workShell0) != "idle" {
		t.Fatal("the attention is not on both hubs' listings")
	}
}

// 281: a question is one question. Both hubs show it, the first answer
// from either is the answer, and the other hub has nothing left to answer.
func TestFlow281_AQuestionIsAnsweredOnceByEitherHub(t *testing.T) {
	home, work, ts, a := twoHubs(t)
	hTok, wTok := full(home), full(work)
	p := home.ask(a, paneIDOf(ts, "work:0.0"), "60s", "ship it? askcanary281", "yes", "no")
	waitFor(t, "home shows the question", func() bool { return home.inbox(hTok).Count == 1 })
	waitFor(t, "work shows the question", func() bool { return work.inbox(wTok).Count == 1 })
	expect(t, work.answer(wTok, workShell0, "yes"), http.StatusNoContent, "work answers")
	if code, out := p.wait(t, 10*time.Second); code != 0 || out != "yes" {
		t.Fatalf("ask: exit %d %q", code, out)
	}
	waitFor(t, "home's inbox is empty", func() bool { return home.inbox(hTok).Count == 0 })
	waitFor(t, "work's inbox is empty", func() bool { return work.inbox(wTok).Count == 0 })
	expect(t, home.answer(hTok, shell0, "no"), http.StatusConflict, "a second answer, through the other hub")
}

// 282: a reply goes back through the hub its mail came through, and a
// hub that is away takes down nothing but its own.
func TestFlow282_AReplyGoesBackThroughItsOwnHubAndAHubAwayStopsOnlyItself(t *testing.T) {
	home, work, ts, a := twoHubs(t)
	hTok, wTok := full(home), full(work)
	ts.split("work:0.0")
	home.expose(ts, "work:0.1", "--write")
	id0, id1 := paneIDOf(ts, "work:0.0"), paneIDOf(ts, "work:0.1")
	viaHome := mailID(t, home.mail(hTok, shell0, "home asks", from(host, id1)))
	viaWork := mailID(t, work.mail(wTok, workShell0, "work asks", from(workHost, id1)))
	if got, _, code := home.readMail(a, id0); code != 0 || !strings.Contains(got, "home asks") || !strings.Contains(got, "work asks") {
		t.Fatalf("the process reads: %d %q", code, got)
	}
	// Two hubs number their mail on their own; started in the same second
	// they give the same numbers, and then the process names the hub.
	if viaHome == viaWork {
		if _, errs, code := home.readMail(a, id0, "reply", fmt.Sprint(viaHome), "to which?"); code == 0 || !strings.Contains(errs, "--hub") {
			t.Fatalf("a reply to a number two hubs gave: %d %q", code, errs)
		}
	}
	if _, errs, code := home.readMail(a, id0, "reply", fmt.Sprint(viaHome), "to nobody", "--hub", "nosuch"); code == 0 || !strings.Contains(errs, "no such mail") {
		t.Fatalf("a reply through a hub that brought no such mail: %d %q", code, errs)
	}
	if _, errs, code := home.readMail(a, id0, "reply", fmt.Sprint(viaHome), "to nobody", "--hub", "../x"); code == 0 {
		t.Fatalf("a reply through a hub with a bad name: %d %q", code, errs)
	}
	if out, errs, code := home.readMail(a, id0, "reply", fmt.Sprint(viaHome), "to home", "--hub", "default"); code != 0 {
		t.Fatalf("reply to home's mail: %d %q %q", code, out, errs)
	}
	if out, errs, code := home.readMail(a, id0, "reply", fmt.Sprint(viaWork), "to work", "--hub", "work"); code != 0 {
		t.Fatalf("reply to work's mail: %d %q %q", code, out, errs)
	}
	// Each reply is in its own hub's feed and in no other.
	hf, wf := home.feed(hTok), work.feed(wTok)
	if len(hf.Talk) != 2 || hf.Talk[1].ReplyTo != viaHome || hf.Talk[1].Text != "to home" || hf.Talk[1].From.Host != host {
		t.Fatalf("home's feed: %+v", hf.Talk)
	}
	if len(wf.Talk) != 2 || wf.Talk[1].ReplyTo != viaWork || wf.Talk[1].Text != "to work" || wf.Talk[1].From.Host != workHost {
		t.Fatalf("work's feed: %+v", wf.Talk)
	}
	// And the asking pane holds both, each through the hub it asked on.
	got, _, code := home.readMail(a, id1)
	if code != 0 || !strings.Contains(got, "  hub default\nto home\n") || !strings.Contains(got, "  hub work\nto work\n") {
		t.Fatalf("the asking pane reads: %d %q", code, got)
	}
	if _, errs, code := home.readMail(a, id0, "reply", fmt.Sprint(viaHome), "again", "--hub", "default"); code == 0 || !strings.Contains(errs, "answered already") {
		t.Fatalf("a second reply: %d %q", code, errs)
	}

	// Home goes away. Work's clients read, type and get replies as before;
	// a reply to home's mail says the hub is away.
	late := mailID(t, home.mail(hTok, shell0, "home asks again", from(host, id1)))
	home.stopHub()
	waitFor(t, "the agent lost home", func() bool { return strings.Contains(home.agentLog(host), "disconnected from hub") })
	expect(t, work.get(wTok, "/v1/panes/"+workShell0), http.StatusOK, "work reads with home away")
	expect(t, work.input(wTok, workShell0, map[string]string{"text": "echo stillhere282"}), http.StatusNoContent, "work types with home away")
	expect(t, work.input(wTok, workShell0, map[string]string{"key": "Enter"}), http.StatusNoContent, "enter")
	waitFor(t, "the echo", func() bool { return strings.Contains(ts.capture(id0), "stillhere282") })
	if _, errs, code := home.readMail(a, id0, "reply", fmt.Sprint(late), "too late", "--hub", "default"); code == 0 || !strings.Contains(errs, "host_offline") {
		t.Fatalf("a reply to a hub that is away: %d %q", code, errs)
	}
	again := mailID(t, work.mail(wTok, workShell0, "work asks again", from(workHost, id1)))
	if out, errs, code := home.readMail(a, id0, "reply", fmt.Sprint(again), "still here", "--hub", "work"); code != 0 {
		t.Fatalf("reply to work with home away: %d %q %q", code, out, errs)
	}
	// A notification with one hub away still reaches the other.
	if out, err := home.notify(a, "--pane", id0, "--kind", "done", "--text", "onecanary282"); err != nil {
		t.Fatalf("notify: %v %s", err, out)
	}
	waitFor(t, "work hears with home away", func() bool {
		for _, ev := range work.events(wTok, "").Events {
			if ev.Text == "onecanary282" {
				return true
			}
		}
		return false
	})
}

// 283: clients of two hubs are two clients to the window's lease: the
// last fit sizes it, and the one that types takes it back.
func TestFlow283_ClientsOfTwoHubsShareTheWindowsLease(t *testing.T) {
	home, work, ts, _ := twoHubs(t)
	hTok, wTok := full(home), full(work)
	expect(t, home.resize(hTok, shell0, `{"cols":80,"rows":24,"scope":"window","client":"Pixel 9"}`), http.StatusOK, "the phone's fit, through home")
	settle()
	expect(t, work.resize(wTok, workShell0, `{"cols":160,"rows":40,"scope":"window","client":"Pixel 9"}`), http.StatusOK, "another fit, through work")
	if got := ts.windowSize("work:0"); got != "160x40" {
		t.Fatalf("the last fit sizes the window: %s", got)
	}
	// Work's clients are told who holds the size; home's are told that
	// somebody does, and nothing of work's tokens or clients.
	if h := holderOf(t, work.get(wTok, "/v1/panes/"+workShell0).body); h == nil || h.Token != "full" || h.Client != "Pixel 9" || !h.Mine {
		t.Fatalf("the holder, to its own hub: %+v", h)
	}
	if h := holderOf(t, home.get(hTok, "/v1/panes/"+shell0).body); h == nil || h.Token != "" || h.Client != "" || h.Mine || h.At == 0 {
		t.Fatalf("the holder, to the other hub: %+v", h)
	}
	settle()
	expect(t, home.input(hTok, shell0, map[string]any{"key": "Escape", "client": "Pixel 9"}), http.StatusNoContent, "home's client types")
	if got := ts.windowSize("work:0"); got != "80x24" {
		t.Fatalf("input through home did not take the window back: %s", got)
	}
	// The window is home's client's now: its next key moves nothing.
	took := holderOf(t, home.get(hTok, "/v1/panes/"+shell0).body)
	if took == nil || !took.Mine || took.Client != "Pixel 9" {
		t.Fatalf("the holder after home took the window back: %+v", took)
	}
	settle()
	expect(t, home.input(hTok, shell0, map[string]any{"key": "Escape", "client": "Pixel 9"}), http.StatusNoContent, "home's client types again")
	if again := holderOf(t, home.get(hTok, "/v1/panes/"+shell0).body); again == nil || again.At != took.At {
		t.Fatalf("a key from the window's own client sized it again: %+v, was %+v", again, took)
	}
	settle()
	expect(t, work.input(wTok, workShell0, map[string]any{"key": "Escape", "client": "Pixel 9"}), http.StatusNoContent, "work's client types")
	if got := ts.windowSize("work:0"); got != "160x40" {
		t.Fatalf("input through work did not take the window back: %s", got)
	}
}

// 284: the hubs are listed, and a further one is removed: the agent
// started again serves the first alone, with the further hub's key gone.
func TestFlow284_HubsAreListedAndAFurtherOneIsRemoved(t *testing.T) {
	home, work, ts, a := twoHubs(t)
	out := home.mustCLI("agent", "hubs", "--dir", a.dir)
	lines := strings.Split(out, "\n")
	if len(lines) != 2 || strings.Join(strings.Fields(lines[0]), " ") != "default "+home.url()+" "+host ||
		strings.Join(strings.Fields(lines[1]), " ") != "work "+work.url()+" "+workHost {
		t.Fatalf("agent hubs:\n%s", out)
	}
	for _, name := range []string{"default", "nosuch", "../work", ""} {
		if out, err := home.cli("agent", "unpair", "--dir", a.dir, name); err == nil {
			t.Fatalf("unpaired %q: %s", name, out)
		}
	}
	home.mustCLI("agent", "unpair", "--dir", a.dir, "work")
	if _, err := os.Stat(filepath.Join(a.dir, "hubs", "work")); err == nil {
		t.Fatal("the removed hub's directory is still there")
	}
	if _, err := os.Stat(filepath.Join(a.dir, "agent.key")); err != nil {
		t.Fatalf("the first hub's key went with it: %v", err)
	}
	// The agent running serves it until it starts again.
	expect(t, work.get(full(work), "/v1/panes/"+workShell0), http.StatusOK, "work, until the agent restarts")
	stop(a.cmd)
	home.waitOnline(host, false)
	work.waitOnline(workHost, false)
	home.runAgent(a, ts)
	home.waitOnline(host, true)
	expect(t, home.get(full(home), "/v1/panes/"+shell0), http.StatusOK, "home after the restart")
	time.Sleep(2 * time.Second)
	work.waitOnline(workHost, false)
	if out := home.mustCLI("agent", "hubs", "--dir", a.dir); strings.Contains(out, "work") {
		t.Fatalf("agent hubs after the removal:\n%s", out)
	}
}

// 285: a pane's own name for its host is the host's alias on the hub the
// client talks to.
func TestFlow285_APaneNamesItsHostAsTheClientsHubKnowsIt(t *testing.T) {
	home, work, ts, a := twoHubs(t)
	hTok, wTok := full(home), full(work)
	ts.split("work:0.0")
	home.expose(ts, "work:0.1", "--write")
	id1 := paneIDOf(ts, "work:0.1")
	inPane := func(e *env, tok string) []string { return append(e.clientEnv(tok), "TMUX_PANE="+id1) }
	if out, errs, code := work.runClient(inPane(work, wTok), "send", workShell0, "echo origincanary285w", "--agent-dir", a.dir); code != 0 {
		t.Fatalf("send through work: %d %q %q", code, out, errs)
	}
	if out, errs, code := home.runClient(inPane(home, hTok), "send", shell0, "echo origincanary285h", "--agent-dir", a.dir); code != 0 {
		t.Fatalf("send through home: %d %q %q", code, out, errs)
	}
	if f := work.feed(wTok); len(f.Talk) != 1 || f.Talk[0].From == nil || f.Talk[0].From.Host != workHost || f.Talk[0].From.PaneID != id1 {
		t.Fatalf("work's feed: %+v", f.Talk)
	}
	if f := home.feed(hTok); len(f.Talk) != 1 || f.Talk[0].From == nil || f.Talk[0].From.Host != host || f.Talk[0].From.PaneID != id1 {
		t.Fatalf("home's feed: %+v", f.Talk)
	}
}
