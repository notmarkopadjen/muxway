package hub

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A desk and a colour map per person: each owner's are their own, the
// hub's stay those of the tokens minted for no one, and the desks share
// one revision count so a client's order never runs backwards.
func TestDesksAndColoursPerOwner(t *testing.T) {
	dir := t.TempDir()
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	alice, err := st.createUser("alice@example.com", "", []string{"*"}, []string{"*"}, false, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	bob, err := st.createUser("bob@example.com", "", []string{"*"}, []string{"*"}, false, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	hubDesk, _ := st.setDesk("", Desk{View: "panes", Panes: []string{"alice-laptop/work/0.0"}})
	aDesk, _ := st.setDesk(alice.ID, Desk{View: "panes", Panes: []string{"alice-laptop/work/0.1"}})
	if hubDesk.Rev != 1 || aDesk.Rev != 2 {
		t.Fatalf("revisions: hub %d, alice %d", hubDesk.Rev, aDesk.Rev)
	}
	// Bob has written nothing: no desk, never the hub's nor Alice's.
	if d, ok := st.desk(bob.ID); ok || len(d.Panes) != 0 {
		t.Fatalf("bob's desk before he wrote one: %+v %v", d, ok)
	}
	if d, _ := st.desk(alice.ID); d.Panes[0] != "alice-laptop/work/0.1" {
		t.Fatalf("alice's desk: %+v", d)
	}
	if d, _ := st.desk(""); d.Panes[0] != "alice-laptop/work/0.0" {
		t.Fatalf("the hub's desk: %+v", d)
	}
	// Colours: Bob's map starts empty at revision 0 whatever the others hold.
	if _, ok, _ := st.setColours("", Colours{Colours: map[string]string{"/srv/a": "mint"}}); !ok {
		t.Fatal("the hub's map not taken")
	}
	if _, ok, _ := st.setColours(alice.ID, Colours{Colours: map[string]string{"/home/alice": "pink"}}); !ok {
		t.Fatal("alice's map not taken")
	}
	if c := st.colours(bob.ID); c.Rev != 0 || len(c.Colours) != 0 {
		t.Fatalf("bob's map: %+v", c)
	}
	if c := st.colours(alice.ID); c.Rev != 1 || c.Colours["/home/alice"] != "pink" || c.Colours["/srv/a"] != "" {
		t.Fatalf("alice's map: %+v", c)
	}
	// A token for a user the hub does not know is refused; one for Alice
	// carries her id.
	if _, _, err := st.createToken("phone", []string{"*"}, nil, false, "00000000", time.Hour); err != errNoUser {
		t.Fatalf("a token for no such user: %v", err)
	}
	_, phone, err := st.createToken("phone", []string{"*"}, []string{"*"}, false, alice.ID, time.Hour)
	if err != nil || phone.principal().Owner != alice.ID {
		t.Fatalf("alice's phone: %+v %v", phone, err)
	}
	if alice.principal("oidc").Owner != alice.ID {
		t.Fatal("a user's principal owns no desk")
	}
	// It all survives a restart, the revision count with it.
	again, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d, _ := again.desk(alice.ID); d.Rev != 2 {
		t.Fatalf("alice's desk after a restart: %+v", d)
	}
	if d, _ := again.setDesk(bob.ID, Desk{View: "list"}); d.Rev != 3 {
		t.Fatalf("bob's first desk after a restart: rev %d", d.Rev)
	}
	// Alice removed: her desk and map go, her phone falls back to the hub's.
	if _, ok, err := again.removeUser("alice@example.com"); !ok || err != nil {
		t.Fatalf("remove: %v %v", ok, err)
	}
	if _, ok := again.desk(alice.ID); ok {
		t.Fatal("a removed user's desk stayed")
	}
	if c := again.colours(alice.ID); c.Rev != 0 {
		t.Fatalf("a removed user's map stayed: %+v", c)
	}
	tok, ok := again.tokenByID(phone.ID)
	if !ok || tok.User != "" || tok.principal().Owner != "" {
		t.Fatalf("the phone after its user went: %+v %v", tok, ok)
	}
	if d, _ := again.desk(bob.ID); d.Rev != 3 {
		t.Fatalf("bob's desk after alice went: %+v", d)
	}
}

// A hub.json written before the desks per person has one desk and no
// count: the next desk written goes on from its revision.
func TestDeskRevCarriesOverFromTheOneDesk(t *testing.T) {
	dir := t.TempDir()
	old := `{"agents":{},"tokens":[],"access":{},"desk":{"view":"panes","panes":["alice-laptop/work/0.0"],"rev":41}}`
	if err := os.WriteFile(filepath.Join(dir, "hub.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := st.desk(""); !ok || d.Rev != 41 {
		t.Fatalf("the old desk: %+v %v", d, ok)
	}
	if d, _ := st.setDesk("1c6eb20e", Desk{View: "list"}); d.Rev != 42 {
		t.Fatalf("the first desk of a person: rev %d", d.Rev)
	}
}
