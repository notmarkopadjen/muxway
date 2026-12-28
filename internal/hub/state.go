package hub

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/notmarkopadjen/muxway/internal/secure"
)

// AgentRecord is a paired agent.
type AgentRecord struct {
	Key    string    `json:"key"`
	Paired time.Time `json:"paired"`
}

// Token is a client credential. Only the hash of its secret is kept.
type Token struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Hash  string   `json:"hash"`
	Read  []string `json:"read"`
	Write []string `json:"write,omitempty"`
	Admin bool     `json:"admin,omitempty"`
	// User is the id of the person the token was minted for: it shares
	// that person's desk and colours. Empty for a token of no one, which
	// shares the hub's.
	User string `json:"user,omitempty"`
	// Kind is "mcp" for a token an assistant got through the hub's
	// authorisation pages: it opens /mcp and nothing else, and every
	// other token is refused there. Client is the registered client it
	// was issued to.
	Kind    string    `json:"kind,omitempty"`
	Client  string    `json:"client,omitempty"`
	Created time.Time `json:"created"`
	Expires time.Time `json:"expires"`
}

const kindMCP = "mcp"

// User is a person who signs in through an identity provider. Grants are
// the same shape as a token's; the e-mail is what the provider vouches for.
type User struct {
	ID      string    `json:"id"`
	Email   string    `json:"email"`
	Name    string    `json:"name,omitempty"`
	Read    []string  `json:"read"`
	Write   []string  `json:"write,omitempty"`
	Admin   bool      `json:"admin,omitempty"`
	Created time.Time `json:"created"`
	Expires time.Time `json:"expires"`
}

type stateFile struct {
	Agents map[string]AgentRecord `json:"agents"`
	Tokens []Token                `json:"tokens"`
	Users  []User                 `json:"users,omitempty"`
	Shares []Share                `json:"shares,omitempty"`
	// OAuthClients are the assistants registered to ask for a token of
	// /mcp (oauth.go).
	OAuthClients []OAuthClient `json:"oauth_clients,omitempty"`
	Access       Access        `json:"access"`
	// Desk and Colours are the hub's own: those of the tokens minted
	// for no one. A person's are under their user id in Desks and
	// ColoursBy.
	Desk      *Desk               `json:"desk,omitempty"`
	Colours   *Colours            `json:"colours,omitempty"`
	Desks     map[string]*Desk    `json:"desks,omitempty"`
	ColoursBy map[string]*Colours `json:"colours_by,omitempty"`
	// DeskRev counts the desk writes of every owner: a client orders
	// desks by rev, so it never runs backwards.
	DeskRev uint64 `json:"desk_rev,omitempty"`
}

// Store is the hub's state on disk: one JSON file, replaced atomically.
type Store struct {
	path  string
	mu    sync.RWMutex
	s     stateFile
	lists accessLists
}

func openStore(dir string) (*Store, error) {
	st := &Store{path: filepath.Join(dir, "hub.json"), s: stateFile{Agents: map[string]AgentRecord{}}}
	raw, err := os.ReadFile(st.path)
	if errors.Is(err, os.ErrNotExist) {
		return st, st.save()
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &st.s); err != nil {
		return nil, err
	}
	if st.s.Agents == nil {
		st.s.Agents = map[string]AgentRecord{}
	}
	// A hub.json of before the desks per person has the one desk's rev.
	if st.s.Desk != nil {
		st.s.DeskRev = max(st.s.DeskRev, st.s.Desk.Rev)
	}
	for _, d := range st.s.Desks {
		st.s.DeskRev = max(st.s.DeskRev, d.Rev)
	}
	if st.s.Access, st.lists, err = parseAccess(st.s.Access); err != nil {
		return nil, errors.New("hub.json access: " + err.Error())
	}
	return st, nil
}

func (st *Store) save() error {
	raw, _ := json.MarshalIndent(st.s, "", "  ")
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, st.path)
}

// desk is the owner's view, if one of their clients wrote one. The owner
// is a user id, or empty for the hub's own desk (see Principal.Owner).
// A person with no desk of their own has none: never the hub's.
func (st *Store) desk(owner string) (Desk, bool) {
	st.mu.RLock()
	defer st.mu.RUnlock()
	d := st.s.Desk
	if owner != "" {
		d = st.s.Desks[owner]
	}
	if d == nil {
		return Desk{}, false
	}
	return *d, true
}

// setDesk stores the owner's desk as the hub's next revision and answers
// it.
func (st *Store) setDesk(owner string, d Desk) (Desk, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.s.DeskRev++
	d.Rev = st.s.DeskRev
	if owner == "" {
		st.s.Desk = &d
	} else {
		if st.s.Desks == nil {
			st.s.Desks = map[string]*Desk{}
		}
		st.s.Desks[owner] = &d
	}
	return d, st.save()
}

// heldColours is the owner's map as stored, nil before the first write.
// The caller holds the lock.
func (st *Store) heldColours(owner string) *Colours {
	if owner == "" {
		return st.s.Colours
	}
	return st.s.ColoursBy[owner]
}

// colours is the owner's map of colours pinned on directories, empty
// until one is written. As with the desk, a person with no map of their
// own has an empty one, never the hub's.
func (st *Store) colours(owner string) Colours {
	st.mu.RLock()
	defer st.mu.RUnlock()
	held := st.heldColours(owner)
	if held == nil {
		return Colours{Colours: map[string]string{}}
	}
	c := *held
	c.Colours = maps.Clone(c.Colours)
	return c
}

// setColours stores the owner's map as its next revision, when the
// revision the client read at is still the hub's: a pick made on a map
// two writes old would throw the other device's entries away. It answers
// the map as it stands, and whether the write was taken.
func (st *Store) setColours(owner string, c Colours) (Colours, bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	held := st.heldColours(owner)
	var rev uint64
	if held != nil {
		rev = held.Rev
	}
	if c.Rev != rev {
		cur := Colours{Colours: map[string]string{}}
		if held != nil {
			cur = *held
			cur.Colours = maps.Clone(cur.Colours)
		}
		return cur, false, nil
	}
	if c.Colours == nil {
		c.Colours = map[string]string{}
	}
	c.Rev = rev + 1
	if owner == "" {
		st.s.Colours = &c
	} else {
		if st.s.ColoursBy == nil {
			st.s.ColoursBy = map[string]*Colours{}
		}
		st.s.ColoursBy[owner] = &c
	}
	return c, true, st.save()
}

func (st *Store) agentKey(host string) (ed25519.PublicKey, bool) {
	st.mu.RLock()
	defer st.mu.RUnlock()
	rec, ok := st.s.Agents[host]
	if !ok {
		return nil, false
	}
	pub, err := secure.DecodePublic(rec.Key)
	return pub, err == nil
}

func (st *Store) addAgent(host string, pub ed25519.PublicKey) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.s.Agents[host] = AgentRecord{Key: secure.EncodePublic(pub), Paired: time.Now().UTC()}
	return st.save()
}

func (st *Store) removeAgent(host string) (bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if _, ok := st.s.Agents[host]; !ok {
		return false, nil
	}
	delete(st.s.Agents, host)
	return true, st.save()
}

func (st *Store) agents() []string {
	st.mu.RLock()
	defer st.mu.RUnlock()
	var out []string
	for h := range st.s.Agents {
		out = append(out, h)
	}
	sort.Strings(out)
	return out
}

func hashToken(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// createToken returns the secret, shown once, and the stored record.
func (st *Store) createToken(name string, read, write []string, admin bool, user string, ttl time.Duration) (string, Token, error) {
	secret := "mxt_" + secure.Random(32)
	h := hashToken(secret)
	now := time.Now().UTC()
	t := Token{ID: h[:8], Name: name, Hash: h, Read: read, Write: write, Admin: admin, User: user, Created: now, Expires: now.Add(ttl)}
	st.mu.Lock()
	defer st.mu.Unlock()
	if user != "" && !st.hasUser(user) {
		return "", Token{}, errNoUser
	}
	st.s.Tokens = append(st.s.Tokens, t)
	return secret, t, st.save()
}

// lookupToken finds a valid, unexpired token by its secret. An expired one
// is returned too, with false, so the log can name it; an unknown one is the
// zero Token. A token of /mcp is unknown here: it opens no other door.
func (st *Store) lookupToken(secret string) (Token, bool) {
	t, ok := st.tokenBySecret(secret)
	if t.Kind == kindMCP {
		return Token{}, false
	}
	return t, ok
}

// lookupMCPToken is lookupToken for /mcp: a token of that kind, and no other.
func (st *Store) lookupMCPToken(secret string) (Token, bool) {
	t, ok := st.tokenBySecret(secret)
	if t.Kind != kindMCP {
		return Token{}, false
	}
	return t, ok
}

func (st *Store) tokenBySecret(secret string) (Token, bool) {
	h := hashToken(secret)
	st.mu.RLock()
	defer st.mu.RUnlock()
	for _, t := range st.s.Tokens {
		if subtle.ConstantTimeCompare([]byte(t.Hash), []byte(h)) == 1 {
			return t, time.Now().Before(t.Expires)
		}
	}
	return Token{}, false
}

// createMCPToken mints the token an assistant holds: the read patterns a
// user picked, the write patterns too where the hub let them pick any,
// never admin, named after the client it was issued to.
func (st *Store) createMCPToken(name string, read, write []string, user, client string, ttl time.Duration) (string, Token, error) {
	secret := "mxt_" + secure.Random(32)
	h := hashToken(secret)
	now := time.Now().UTC()
	t := Token{ID: h[:8], Name: name, Hash: h, Read: read, Write: write, User: user, Kind: kindMCP, Client: client, Created: now, Expires: now.Add(ttl)}
	st.mu.Lock()
	defer st.mu.Unlock()
	if !st.hasUser(user) {
		return "", Token{}, errNoUser
	}
	st.s.Tokens = append(st.s.Tokens, t)
	return secret, t, st.save()
}

func (st *Store) tokens() []Token {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return append([]Token{}, st.s.Tokens...)
}

func (st *Store) revokeToken(id string) (bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i, t := range st.s.Tokens {
		if t.ID == id {
			st.s.Tokens = append(st.s.Tokens[:i], st.s.Tokens[i+1:]...)
			return true, st.save()
		}
	}
	return false, nil
}

// tokenByID finds a live token by its id; never one of /mcp, which holds
// no session and makes no share.
func (st *Store) tokenByID(id string) (Token, bool) {
	st.mu.RLock()
	defer st.mu.RUnlock()
	for _, t := range st.s.Tokens {
		if t.ID == id && t.Kind != kindMCP {
			return t, time.Now().Before(t.Expires)
		}
	}
	return Token{}, false
}

// userID names a user in logs without spelling the address.
func userID(email string) string {
	sum := sha256.Sum256([]byte("muxway-user\x00" + normalEmail(email)))
	return hex.EncodeToString(sum[:])[:8]
}

func normalEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func validEmail(s string) bool {
	at := strings.IndexByte(s, '@')
	return len(s) >= 3 && len(s) <= 254 && at > 0 && at < len(s)-1 &&
		!strings.ContainsAny(s, " \t\r\n\"<>,;") && strings.Count(s, "@") == 1
}

func (st *Store) createUser(email, name string, read, write []string, admin bool, ttl time.Duration) (User, error) {
	email = normalEmail(email)
	if !validEmail(email) {
		return User{}, errors.New("that is not an e-mail address")
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, u := range st.s.Users {
		if u.Email == email {
			return User{}, errors.New("a user with that e-mail exists: remove it first")
		}
	}
	now := time.Now().UTC()
	u := User{ID: userID(email), Email: email, Name: name, Read: read, Write: write, Admin: admin, Created: now, Expires: now.Add(ttl)}
	st.s.Users = append(st.s.Users, u)
	return u, st.save()
}

// userByEmail finds a live user by the address an identity provider verified.
func (st *Store) userByEmail(email string) (User, bool) {
	email = normalEmail(email)
	st.mu.RLock()
	defer st.mu.RUnlock()
	for _, u := range st.s.Users {
		if u.Email == email {
			return u, time.Now().Before(u.Expires)
		}
	}
	return User{}, false
}

func (st *Store) userByID(id string) (User, bool) {
	st.mu.RLock()
	defer st.mu.RUnlock()
	for _, u := range st.s.Users {
		if u.ID == id {
			return u, time.Now().Before(u.Expires)
		}
	}
	return User{}, false
}

// hasUser says a user of that id exists, live or not. The caller holds
// the lock.
func (st *Store) hasUser(id string) bool {
	for _, u := range st.s.Users {
		if u.ID == id {
			return true
		}
	}
	return false
}

// userKey finds a user's id by the id or the e-mail.
func (st *Store) userKey(key string) (string, bool) {
	st.mu.RLock()
	defer st.mu.RUnlock()
	for _, u := range st.s.Users {
		if u.ID == key || u.Email == normalEmail(key) {
			return u.ID, true
		}
	}
	return "", false
}

func (st *Store) users() []User {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return append([]User{}, st.s.Users...)
}

// removeUser takes an id or an e-mail. The person's desk and colours go
// with them, and the tokens minted for them fall back to the hub's: they
// stay valid until revoked, as they were minted. The tokens of /mcp do
// not: they stood on that person's consent and end with it.
func (st *Store) removeUser(key string) (User, bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i, u := range st.s.Users {
		if u.ID == key || u.Email == normalEmail(key) {
			st.s.Users = append(st.s.Users[:i], st.s.Users[i+1:]...)
			delete(st.s.Desks, u.ID)
			delete(st.s.ColoursBy, u.ID)
			kept := st.s.Tokens[:0]
			for _, t := range st.s.Tokens {
				if t.User == u.ID {
					if t.Kind == kindMCP {
						continue
					}
					t.User = ""
				}
				kept = append(kept, t)
			}
			st.s.Tokens = kept
			return u, true, st.save()
		}
	}
	return User{}, false, nil
}
