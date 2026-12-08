//go:build e2e

package e2e

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/notmarkopadjen/muxway/internal/auth/authtest"
)

// A desk and colours per person: a user, and the tokens minted for them
// with --user, share theirs; a token minted for no one shares the hub's.

const deskOne = `{"view":"panes","panes":["alice-laptop/work/0.0"],"focused":"alice-laptop/work/0.0"}`

// cursorOf is the next cursor of an events answer.
func cursorOf(body string) string {
	c := body[strings.LastIndex(body, `"next":`)+len(`"next":`):]
	return strings.TrimRight(c, "}\n ")
}

// desksOf is the panes a desk answer names, `[]` for none.
func desksOf(t *testing.T, r resp) string {
	t.Helper()
	expect(t, r, http.StatusOK, "the desk")
	i := strings.Index(r.body, `"panes":`)
	if i < 0 {
		return "[]"
	}
	return r.body[i+len(`"panes":`) : strings.Index(r.body[i:], "]")+i+1]
}

// 293
func TestSec293_ADeskAndColoursPerPersonNeverReachAnotherPerson(t *testing.T) {
	e, ts, _ := basic(t)
	ts.split("work:0.0")
	e.expose(ts, "work:0.1", "--write")
	e.mustCLI("hub", "user", "create", "--dir", e.hubDir, "--email", "alice@example.com", "--read", host, "--write", host)
	e.mustCLI("hub", "user", "create", "--dir", e.hubDir, "--email", "bob@example.com", "--read", host, "--write", host)
	tok := func(name, user string) string {
		out := e.mustCLI("hub", "token", "create", "--dir", e.hubDir, "--name", name, "--read", host, "--write", host, "--user", user)
		remember(out)
		return strings.TrimSpace(out)
	}
	alicePhone, aliceGlasses, bobPhone := tok("phone", "alice@example.com"), tok("glasses", "alice@example.com"), tok("phone", "bob@example.com")
	nobody := e.token("hub", []string{host}, []string{host})
	// A token for a person the hub does not know is refused.
	if _, err := e.cli("hub", "token", "create", "--dir", e.hubDir, "--name", "x", "--read", host, "--user", "carol@example.com"); err == nil || !strings.Contains(err.Error(), "no such user") {
		t.Fatalf("a token for no such user: %v", err)
	}
	// /v1/me says whose desk: a person's id, none for the hub's.
	aliceID := ""
	if r := e.get(alicePhone, "/v1/me"); !strings.Contains(r.body, `"desk_owner":"`) {
		t.Fatalf("alice's /v1/me: %s", r.body)
	} else {
		aliceID = r.body[strings.Index(r.body, `"desk_owner":"`)+len(`"desk_owner":"`):]
		aliceID = aliceID[:strings.IndexByte(aliceID, '"')]
	}
	if r := e.get(nobody, "/v1/me"); strings.Contains(r.body, "desk_owner") {
		t.Fatalf("a token of no one has an owner: %s", r.body)
	}
	// The hub's desk holds a pane before anyone else writes: a person
	// never gets it, not even as a start.
	expect(t, e.putDesk(nobody, deskOne), http.StatusOK, "the hub's desk")
	if got := desksOf(t, e.get(bobPhone, "/v1/desk")); got != "[]" {
		t.Fatalf("bob's first desk is the hub's: %s", got)
	}
	// Bob's cursor, and Alice's glasses', before Alice writes.
	bobCursor := cursorOf(e.get(bobPhone, "/v1/events?limit=1").body)
	glassesCursor := cursorOf(e.get(aliceGlasses, "/v1/events?limit=1").body)
	expect(t, e.putDesk(alicePhone, deskTwo), http.StatusOK, "alice's desk")
	// Alice's other device follows; Bob is told nothing and reads his own.
	if ev := e.get(aliceGlasses, "/v1/events?after="+glassesCursor+"&wait=2"); !strings.Contains(ev.body, `"kind":"desk"`) {
		t.Fatalf("alice's glasses missed her desk: %s", ev.body)
	}
	if got := desksOf(t, e.get(aliceGlasses, "/v1/desk")); !strings.Contains(got, "0.1") {
		t.Fatalf("alice's glasses read: %s", got)
	}
	if ev := e.get(bobPhone, "/v1/events?after="+bobCursor+"&wait=1"); strings.Contains(ev.body, `"kind":"desk"`) {
		t.Fatalf("bob was told of alice's desk: %s", ev.body)
	}
	if got := desksOf(t, e.get(bobPhone, "/v1/desk")); got != "[]" {
		t.Fatalf("bob reads alice's desk: %s", got)
	}
	if got := desksOf(t, e.get(nobody, "/v1/desk")); got != `["alice-laptop/work/0.0"]` {
		t.Fatalf("the hub's desk moved: %s", got)
	}
	// Bob writes his own: Alice's stays.
	expect(t, e.putDesk(bobPhone, `{"view":"panes","panes":["alice-laptop/work/0.1"]}`), http.StatusOK, "bob's desk")
	if got := desksOf(t, e.get(alicePhone, "/v1/desk")); got != `["alice-laptop/work/0.0","alice-laptop/work/0.1"]` {
		t.Fatalf("alice's desk after bob wrote his: %s", got)
	}
	// No request names another desk: a query, a header or a field.
	for _, r := range []resp{
		e.get(bobPhone, "/v1/desk?owner="+aliceID),
		e.do("GET", bobPhone, "/v1/desk", "", "", "X-Muxway-Owner", aliceID),
	} {
		if got := desksOf(t, r); got != `["alice-laptop/work/0.1"]` {
			t.Fatalf("bob reached another desk: %s", got)
		}
	}
	expect(t, e.putDesk(bobPhone, `{"view":"panes","panes":["alice-laptop/work/0.0"],"owner":"`+aliceID+`"}`), http.StatusBadRequest, "a desk naming its owner")
	if got := desksOf(t, e.get(alicePhone, "/v1/desk")); !strings.Contains(got, "0.0") || !strings.Contains(got, "0.1") {
		t.Fatalf("alice's desk after bob named her: %s", got)
	}
	// Colours: Alice pins, Bob's map is empty at revision 0 and he is told
	// nothing; his own first pin is taken at revision 0.
	bobCursor = cursorOf(e.get(bobPhone, "/v1/events?limit=1").body)
	expect(t, e.putColours(alicePhone, `{"colours":{"/home/alice/src/app":"mint"},"rev":0}`), http.StatusOK, "alice's pin")
	if r := e.get(bobPhone, "/v1/colours"); !strings.Contains(r.body, `"colours":{}`) || !strings.Contains(r.body, `"rev":0`) {
		t.Fatalf("bob's colours: %s", r.body)
	}
	if r := e.get(nobody, "/v1/colours"); strings.Contains(r.body, "/home/alice") {
		t.Fatalf("the hub's colours hold alice's pin: %s", r.body)
	}
	if ev := e.get(bobPhone, "/v1/events?after="+bobCursor+"&wait=1"); strings.Contains(ev.body, `"kind":"colours"`) {
		t.Fatalf("bob was told of alice's colours: %s", ev.body)
	}
	expect(t, e.putColours(bobPhone, `{"colours":{"/home/bob":"pink"},"rev":0}`), http.StatusOK, "bob's first pin")
	if r := e.get(aliceGlasses, "/v1/colours"); !strings.Contains(r.body, "/home/alice/src/app") || strings.Contains(r.body, "/home/bob") {
		t.Fatalf("alice's colours: %s", r.body)
	}
	// The audit names the owner by id, never a pane or a path.
	logs, _ := os.ReadFile(filepath.Join(e.logs, "hub.log"))
	for _, line := range strings.Split(string(logs), "\n") {
		if strings.Contains(line, "audit desk") || strings.Contains(line, "audit colours") {
			if strings.Contains(line, "work/0") || strings.Contains(line, "/home/") || strings.Contains(line, "@example.com") {
				t.Fatalf("an audit line names a pane, a path or an e-mail: %s", line)
			}
		}
	}
	if !strings.Contains(string(logs), "owner="+aliceID) {
		t.Fatalf("no audit line names alice's desk:\n%s", logs)
	}
}

// 294
func TestFlow294_APersonsDeskFollowsThemFromTheBrowserToTheirTokens(t *testing.T) {
	e, idp := oidcEnv(t)
	ts := newTmux(t)
	e.pairAgent(host, ts)
	e.expose(ts, "work:0.0", "--write")
	e.mustCLI("hub", "user", "create", "--dir", e.hubDir, "--email", "alice@example.com", "--read", host, "--write", host)
	e.mustCLI("hub", "user", "create", "--dir", e.hubDir, "--email", "bob@example.com", "--read", host, "--write", host)
	phone := strings.TrimSpace(e.mustCLI("hub", "token", "create", "--dir", e.hubDir, "--name", "phone", "--read", host, "--write", host, "--user", "alice@example.com"))
	remember(phone)
	if out := e.mustCLI("hub", "token", "list", "--dir", e.hubDir); !strings.Contains(out, "USER") {
		t.Fatalf("the token list has no owner column:\n%s", out)
	}
	// Alice signs in on the web and writes the desk; her phone reads it.
	idp.Account = authtest.Account{Email: "alice@example.com", Verified: idp.Account.Verified}
	status, alice := e.oidcSignIn(idp, nil)
	if status != http.StatusOK || alice == "" {
		t.Fatalf("alice's sign-in: %d", status)
	}
	expect(t, e.withSession(alice, "PUT", "/v1/desk", deskOne, true), http.StatusOK, "alice's desk from the web")
	if got := desksOf(t, e.get(phone, "/v1/desk")); got != `["alice-laptop/work/0.0"]` {
		t.Fatalf("alice's phone: %s", got)
	}
	// Bob signs in for the first time: an empty desk.
	idp.Account = authtest.Account{Email: "bob@example.com", Verified: idp.Account.Verified}
	status, bob := e.oidcSignIn(idp, nil)
	if status != http.StatusOK || bob == "" {
		t.Fatalf("bob's sign-in: %d", status)
	}
	if got := desksOf(t, e.withSession(bob, "GET", "/v1/desk", "", true)); got != "[]" {
		t.Fatalf("bob's first desk: %s", got)
	}
	// The hub restarts: each desk is as it was.
	e.stopHub()
	e.startHub()
	e.waitOnline(host, true)
	if got := desksOf(t, e.get(phone, "/v1/desk")); got != `["alice-laptop/work/0.0"]` {
		t.Fatalf("alice's desk after a restart: %s", got)
	}
	// Alice removed: her desk goes, her phone falls back to the hub's
	// desk, which is empty, and keeps working until revoked.
	e.mustCLI("hub", "user", "remove", "--dir", e.hubDir, "alice@example.com")
	if r := e.get(phone, "/v1/me"); r.status != http.StatusOK || strings.Contains(r.body, "desk_owner") {
		t.Fatalf("the phone after its user went: %d %s", r.status, r.body)
	}
	if got := desksOf(t, e.get(phone, "/v1/desk")); got != "[]" {
		t.Fatalf("the phone's desk after its user went: %s", got)
	}
	out := e.mustCLI("hub", "token", "list", "--dir", e.hubDir)
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Fields(line); len(f) == 7 && f[1] == "phone" && f[5] != "-" {
			t.Fatalf("the phone still names its removed user:\n%s", out)
		}
	}
}
