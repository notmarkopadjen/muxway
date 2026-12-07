package agent

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/notmarkopadjen/muxway/internal/secure"
	"github.com/notmarkopadjen/muxway/internal/tmux"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

func pairing(t *testing.T, dir, url, host string) {
	t.Helper()
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(Config{HubURL: url, HubKey: secure.EncodePublic(pub), Host: host})
	if err := os.WriteFile(configPath(dir), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := secure.LoadOrCreateKey(keyPath(dir)); err != nil {
		t.Fatal(err)
	}
}

func twoLinks(t *testing.T) *Agent {
	t.Helper()
	dir := t.TempDir()
	pairing(t, dir, "https://hub.example.com", "alice-laptop")
	pairing(t, HubDir(dir, "work"), "https://work.example.com", "alice")
	cfg, key, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(cfg, key, tmux.Server{}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	hubs, err := LoadHubs(dir)
	if err != nil || len(hubs) != 1 {
		t.Fatalf("hubs: %v %v", hubs, err)
	}
	if err := a.AddHub(hubs[0]); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestHubNames(t *testing.T) {
	for _, ok := range []string{"work", "w", "a-1", strings.Repeat("a", 32)} {
		if !ValidHubName(ok) {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{"", "default", "Work", "a_b", "a b", "../x", ".", "a/b", "a\x00", strings.Repeat("a", 33)} {
		if ValidHubName(bad) {
			t.Errorf("%q taken", bad)
		}
	}
}

func TestLoadHubsTakesPairingsAndNothingElse(t *testing.T) {
	dir := t.TempDir()
	pairing(t, dir, "https://hub.example.com", "alice-laptop")
	if hubs, err := LoadHubs(dir); err != nil || hubs != nil {
		t.Fatalf("a directory with one hub: %v %v", hubs, err)
	}
	pairing(t, HubDir(dir, "work"), "https://work.example.com", "alice")
	pairing(t, HubDir(dir, "lab"), "https://lab.example.com", "alice-lab")
	hubs, err := LoadHubs(dir)
	if err != nil || len(hubs) != 2 || hubs[0].Name != "lab" || hubs[1].Name != "work" || hubs[1].Config.Host != "alice" {
		t.Fatalf("two further hubs: %+v %v", hubs, err)
	}
	// Each hub has a key of its own.
	first, _ := secure.LoadOrCreateKey(keyPath(dir))
	if hubs[0].Key.Equal(hubs[1].Key) || hubs[0].Key.Equal(first) {
		t.Fatal("two hubs share the agent's key")
	}
	for name, spoil := range map[string]func(string) string{
		"a stray file in a pairing": func(root string) string {
			p := filepath.Join(root, "work", "notes.txt")
			os.WriteFile(p, []byte("x"), 0o600)
			return p
		},
		"a directory in a pairing": func(root string) string {
			p := filepath.Join(root, "work", "mail")
			os.Mkdir(p, 0o700)
			return p
		},
		"a file beside the pairings": func(root string) string {
			p := filepath.Join(root, "readme")
			os.WriteFile(p, []byte("x"), 0o600)
			return p
		},
		"a directory with a bad name": func(root string) string {
			p := filepath.Join(root, "Work")
			os.Mkdir(p, 0o700)
			return p
		},
		"a directory named default": func(root string) string {
			p := filepath.Join(root, "default")
			os.Mkdir(p, 0o700)
			return p
		},
	} {
		p := spoil(filepath.Join(dir, hubsDirName))
		if hubs, err := LoadHubs(dir); err == nil {
			t.Errorf("%s: loaded %+v", name, hubs)
		}
		os.RemoveAll(p)
	}
	// A pairing whose key is gone is not given a new one.
	key := keyPath(HubDir(dir, "work"))
	os.Remove(key)
	if _, err := LoadHubs(dir); err == nil {
		t.Error("a pairing without its key loaded")
	}
	if _, err := os.Stat(key); err == nil {
		t.Error("a missing key was made anew")
	}
}

func TestAddHubRefusesBadNamesAndRepeats(t *testing.T) {
	a := twoLinks(t)
	h := Hub{Name: "work", Config: Config{HubURL: a.links[1].url, HubKey: secure.EncodePublic(a.links[1].hubPub)}}
	if err := a.AddHub(h); err == nil {
		t.Error("a hub given twice")
	}
	for _, name := range []string{"default", "", "../x"} {
		h.Name = name
		if err := a.AddHub(h); err == nil {
			t.Errorf("a hub named %q", name)
		}
	}
	h.Name, h.Config.HubURL = "lab", "http://lab.example.com"
	if err := a.AddHub(h); err == nil {
		t.Error("a further hub over plain http")
	}
	if len(a.links) != 2 || a.links[0].name != DefaultHub || a.links[1].name != "work" {
		t.Fatalf("links: %+v", a.links)
	}
}

func TestUnpairRemovesOnlyAFurtherHub(t *testing.T) {
	dir := t.TempDir()
	pairing(t, dir, "https://hub.example.com", "alice-laptop")
	pairing(t, HubDir(dir, "work"), "https://work.example.com", "alice")
	for _, name := range []string{"default", "", "nosuch", "../work", ".."} {
		if err := Unpair(dir, name); err == nil {
			t.Errorf("unpaired %q", name)
		}
	}
	if err := Unpair(dir, "work"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(HubDir(dir, "work")); err == nil {
		t.Error("the hub's directory is still there")
	}
	if _, err := os.Stat(keyPath(dir)); err != nil {
		t.Errorf("the first hub's key: %v", err)
	}
}

func TestHostForIsTheAliasOnThatHub(t *testing.T) {
	dir := t.TempDir()
	if got := HostFor(dir, "https://hub.example.com"); got != "" {
		t.Errorf("an unpaired directory: %q", got)
	}
	pairing(t, dir, "https://hub.example.com", "alice-laptop")
	pairing(t, HubDir(dir, "work"), "https://work.example.com", "alice")
	for url, want := range map[string]string{
		"https://hub.example.com":   "alice-laptop",
		"https://work.example.com":  "alice",
		"https://work.example.com/": "alice",
		"https://else.example.com":  "alice-laptop",
		"":                          "alice-laptop",
	} {
		if got := HostFor(dir, url); got != want {
			t.Errorf("%q: %q, want %q", url, got, want)
		}
	}
}

// A hub's word on a reply is taken only from the hub the reply went to.
func TestRepliedIsTakenOnlyFromTheHubTheReplyWentTo(t *testing.T) {
	a := twoLinks(t)
	ch := make(chan string, 1)
	a.replies[7] = replyWaiter{ch: ch, hub: DefaultHub}
	a.replied(a.links[1], wire.Request{Op: wire.OpReplied, Reply: 7, Result: ""})
	select {
	case r := <-ch:
		t.Fatalf("another hub ended the wait with %q", r)
	default:
	}
	a.replied(a.links[0], wire.Request{Op: wire.OpReplied, Reply: 7, Result: wire.ErrReplied})
	select {
	case r := <-ch:
		if r != wire.ErrReplied {
			t.Fatalf("the word: %q", r)
		}
	default:
		t.Fatal("the reply's own hub was not heard")
	}
}

// A pane a client of one hub made is not another hub's to undo, and the
// refusal leaves the undo with the hub that has it.
func TestKillMadeIsForTheHubWhoseClientMadeThePane(t *testing.T) {
	a := twoLinks(t)
	a.made["%5"] = madePane{at: time.Now(), hub: DefaultHub}
	if code := a.killMade(context.Background(), "work", "%5"); code != wire.ErrNotExposed {
		t.Fatalf("another hub's undo: %q", code)
	}
	if _, ok := a.made["%5"]; !ok {
		t.Fatal("another hub's wish spent the undo")
	}
}

// Two hubs may give two clients the same token id and label: they are
// two clients to a window's lease all the same.
func TestViewportKeyTellsHubsApart(t *testing.T) {
	if viewportKey(DefaultHub, "t1", "Pixel 9") == viewportKey("work", "t1", "Pixel 9") {
		t.Fatal("one key for the clients of two hubs")
	}
	if viewportKey("work", "", "Pixel 9") != "" {
		t.Fatal("a key without an actor")
	}
}

// Mail kept from before hubs had names came through the first hub, and
// a hub's reader is given its own mail without the hub's name.
func TestHubOfAndTheProcessesView(t *testing.T) {
	if hubOf("") != DefaultHub || hubOf("work") != "work" {
		t.Fatal("hubOf")
	}
	a := twoLinks(t)
	if m := a.forProcess(wire.Mail{Hub: "work"}); m.Hub != "work" {
		t.Fatalf("with two hubs the process is told the hub: %+v", m)
	}
	a.links = a.links[:1]
	if m := a.forProcess(wire.Mail{Hub: DefaultHub}); m.Hub != "" {
		t.Fatalf("with one hub the mail reads as it did: %+v", m)
	}
}
