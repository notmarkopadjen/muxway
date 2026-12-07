package agent

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/notmarkopadjen/muxway/internal/secure"
	"github.com/notmarkopadjen/muxway/internal/tmux"
)

// An agent serves its tmux server to every hub it is paired with. The
// first pairing is the directory's own agent.json and agent.key, the
// hub named default; each further one is a directory hubs/<name>/ with
// the same two files and a key of its own, so that no hub holds a key
// another hub knows and removing a hub ends its key.

// DefaultHub names the hub the agent's directory itself is paired with.
const DefaultHub = "default"

const hubsDirName = "hubs"

var hubName = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

// ValidHubName says whether name may name a further hub.
func ValidHubName(name string) bool {
	return name != DefaultHub && hubName.MatchString(name)
}

// HubDir is where a hub's pairing lives under the agent's directory.
func HubDir(dir, name string) string {
	if name == DefaultHub {
		return dir
	}
	return filepath.Join(dir, hubsDirName, name)
}

// Hub is one pairing as it is on disk: where the hub is, its pinned
// key, this host's alias there, and the agent's key for it.
type Hub struct {
	Name   string
	Config Config
	Key    ed25519.PrivateKey
}

// LoadHubs reads the further hubs of an agent's directory, by name. A
// directory under hubs/ that is not a pairing is an error, not skipped:
// what the agent serves is never a guess.
func LoadHubs(dir string) ([]Hub, error) {
	root := filepath.Join(dir, hubsDirName)
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var hubs []Hub
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || !ValidHubName(name) {
			return nil, fmt.Errorf("%s: not a hub's directory; a name is a-z, 0-9 and -, up to 32", filepath.Join(root, name))
		}
		sub := filepath.Join(root, name)
		files, err := os.ReadDir(sub)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if n := f.Name(); f.IsDir() || (n != "agent.json" && n != "agent.key") {
				return nil, fmt.Errorf("%s: not part of a pairing", filepath.Join(sub, n))
			}
		}
		if _, err := os.Stat(keyPath(sub)); err != nil {
			return nil, fmt.Errorf("hub %s: its key is missing: %w", name, err)
		}
		cfg, key, err := LoadConfig(sub)
		if err != nil {
			return nil, fmt.Errorf("hub %s: %w", name, err)
		}
		hubs = append(hubs, Hub{Name: name, Config: cfg, Key: key})
	}
	sort.Slice(hubs, func(i, j int) bool { return hubs[i].Name < hubs[j].Name })
	return hubs, nil
}

// Unpair removes a further hub's pairing. The agent running takes no
// notice until it starts again.
func Unpair(dir, name string) error {
	if !ValidHubName(name) {
		return fmt.Errorf("%q does not name a further hub", name)
	}
	sub := HubDir(dir, name)
	if _, err := os.Stat(configPath(sub)); err != nil {
		return fmt.Errorf("no hub named %s", name)
	}
	return os.RemoveAll(sub)
}

// link is the agent's side of one hub: the pairing and, while it
// holds, the session.
type link struct {
	name   string
	url    string
	host   string
	caFile string
	key    ed25519.PrivateKey
	hubPub ed25519.PublicKey
	sess   *secure.Session // under the agent's lock; nil while away
}

func newLink(name string, cfg Config, key ed25519.PrivateKey) (*link, error) {
	hubPub, err := secure.DecodePublic(cfg.HubKey)
	if err != nil {
		return nil, err
	}
	if _, err := checkURL(cfg.HubURL); err != nil {
		return nil, err
	}
	return &link{name: name, url: cfg.HubURL, host: cfg.Host, caFile: cfg.CAFile, key: key, hubPub: hubPub}, nil
}

// AddHub gives the agent a further hub to serve. Before Run.
func (a *Agent) AddHub(h Hub) error {
	if !ValidHubName(h.Name) {
		return fmt.Errorf("%q does not name a further hub", h.Name)
	}
	for _, l := range a.links {
		if l.name == h.Name {
			return fmt.Errorf("hub %s given twice", h.Name)
		}
	}
	l, err := newLink(h.Name, h.Config, h.Key)
	if err != nil {
		return fmt.Errorf("hub %s: %w", h.Name, err)
	}
	a.links = append(a.links, l)
	return nil
}

// linkNamed finds a hub's link; nil for a hub the agent no longer serves.
func (a *Agent) linkNamed(name string) *link {
	if name == "" {
		name = DefaultHub
	}
	for _, l := range a.links {
		if l.name == name {
			return l
		}
	}
	return nil
}

// linkOr is linkNamed for a log line: a hub no longer served logs as
// one that has only its name.
func (a *Agent) linkOr(name string) *link {
	if l := a.linkNamed(name); l != nil {
		return l
	}
	return &link{name: hubOf(name)}
}

// several says whether more than one hub is served.
func (a *Agent) several() bool { return len(a.links) > 1 }

// connected lists the sessions that hold now, with their hubs' names.
func (a *Agent) connected() (names []string, sessions []*secure.Session) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, l := range a.links {
		if l.sess != nil {
			names = append(names, l.name)
			sessions = append(sessions, l.sess)
		}
	}
	return names, sessions
}

// toAll writes a message to every hub that is there, as made for each,
// each on its own so that a slow line holds up no other, and says how
// many it went to.
func (a *Agent) toAll(ctx context.Context, msg func(hub string) []byte, what, pane string) int {
	names, sessions := a.connected()
	var wg sync.WaitGroup
	for i, s := range sessions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.Write(ctx, msg(names[i])); err != nil {
				a.log.Warn(what+" not sent", "pane", pane, "hub", names[i], "err", err)
			}
		}()
	}
	wg.Wait()
	return len(sessions)
}

// HostFor is this host's alias on the hub at hubURL, for a process that
// names the pane it runs in to a client of that hub: the alias differs
// from hub to hub. The first hub's where none matches; "" for a
// directory that is not paired. Only the pairings' agent.json are read.
func HostFor(dir, hubURL string) string {
	read := func(d string) (c Config, ok bool) {
		raw, err := os.ReadFile(configPath(d))
		return c, err == nil && json.Unmarshal(raw, &c) == nil && c.Host != ""
	}
	first, ok := read(dir)
	if !ok {
		return ""
	}
	same := func(a, b string) bool { return strings.TrimRight(a, "/") == strings.TrimRight(b, "/") }
	if hubURL == "" || same(first.HubURL, hubURL) {
		return first.Host
	}
	entries, _ := os.ReadDir(filepath.Join(dir, hubsDirName))
	for _, e := range entries {
		if !ValidHubName(e.Name()) {
			continue
		}
		if c, ok := read(HubDir(dir, e.Name())); ok && same(c.HubURL, hubURL) {
			return c.Host
		}
	}
	return first.Host
}

// seenBy is a pane as one hub is told of it, where the host serves more
// than one: the unread count is of the mail that came through that hub,
// and a window sized by another hub's client says when, not by whom. No
// hub learns another's tokens or clients from a pane.
func (a *Agent) seenBy(hub string, p tmux.Pane) tmux.Pane {
	if !a.several() {
		return p
	}
	p.Mail = a.mailSeenBy(hub, p)
	if h := p.SizedBy; h != nil && hubOf(h.Hub) != hubOf(hub) {
		p.SizedBy = &tmux.SizedBy{At: h.At}
	}
	return p
}

func (a *Agent) seenByPtr(hub string, p *tmux.Pane) *tmux.Pane {
	if p == nil {
		return nil
	}
	q := a.seenBy(hub, *p)
	return &q
}
