//go:build e2e

package e2e

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The colour map: the colours the owner pinned on directories, kept by
// the hub where the desk is. A pane's colour is otherwise worked out
// from its path alone and needs no hub at all.

func (e *env) putColours(tok, body string) resp { return e.do("PUT", tok, "/v1/colours", "", body) }

func TestSec208_ColoursNeedAGrantAndTakeOnlyPathsAndNames(t *testing.T) {
	e, _, _ := basic(t)
	full := e.token("full", []string{host + "/*"}, []string{host + "/*"})
	reader := e.token("reader", []string{host + "/*"}, nil)
	// Nothing yet: an empty map, for a principal that may write panes.
	r := e.get(full, "/v1/colours")
	expect(t, r, http.StatusOK, "the empty map")
	if !strings.Contains(r.body, `"colours":{}`) || !strings.Contains(r.body, `"rev":0`) {
		t.Fatalf("the empty map: %s", r.body)
	}
	// No token, a wrong one, and an observer's cookie: nothing at all.
	for name, tok := range map[string]string{"no token": "", "a wrong token": "nope"} {
		if r := e.get(tok, "/v1/colours"); r.status != http.StatusUnauthorized {
			t.Fatalf("%s read the map: %d", name, r.status)
		}
		if r := e.putColours(tok, `{"colours":{"/home/alice":"mint"},"rev":0}`); r.status != http.StatusUnauthorized {
			t.Fatalf("%s wrote the map: %d", name, r.status)
		}
	}
	expect(t, e.putColours(reader, `{"colours":{"/home/alice":"mint"},"rev":0}`), http.StatusForbidden, "a read-only token pins a colour")
	// The map holds the person's own directories, which a read-only
	// principal is told nothing of: it is refused the read as well.
	expect(t, e.get(reader, "/v1/colours"), http.StatusForbidden, "a read-only token reads the map")
	for name, body := range map[string]string{
		"a relative path":          `{"colours":{"home/alice":"mint"},"rev":0}`,
		"a path with ..":           `{"colours":{"/home/../etc":"mint"},"rev":0}`,
		"a path with a tab":        `{"colours":{"/home/\talice":"mint"},"rev":0}`,
		"a path that is empty":     `{"colours":{"":"mint"},"rev":0}`,
		"a colour unknown":         `{"colours":{"/home/alice":"crimson"},"rev":0}`,
		"a colour of hex":          `{"colours":{"/home/alice":"#ffc247"},"rev":0}`,
		"a colour empty":           `{"colours":{"/home/alice":""},"rev":0}`,
		"a value that is a number": `{"colours":{"/home/alice":3},"rev":0}`,
		"an unknown field":         `{"colours":{},"rev":0,"theme":"amber"}`,
		"the hub's own by":         `{"colours":{},"rev":0,"by":"someone"}`,
		"not json":                 `nope`,
	} {
		if r := e.putColours(full, body); r.status != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", name, r.status, r.body)
		}
	}
	// Two hundred entries are taken; two hundred and one are not.
	var b strings.Builder
	b.WriteString(`{"colours":{`)
	for i := 0; i < 200; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`"/home/alice/d` + strconv.Itoa(i) + `":"mint"`)
	}
	b.WriteString(`},"rev":0}`)
	expect(t, e.putColours(full, b.String()), http.StatusOK, "two hundred entries")
	b.Reset()
	b.WriteString(`{"colours":{`)
	for i := 0; i <= 200; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`"/home/alice/e` + strconv.Itoa(i) + `":"mint"`)
	}
	b.WriteString(`},"rev":1}`)
	expect(t, e.putColours(full, b.String()), http.StatusBadRequest, "two hundred and one entries")
	// A path longer than the wire's own cap, and a body over 64 KiB.
	long := `{"colours":{"/home/alice/` + strings.Repeat("a", 1024) + `":"mint"},"rev":1}`
	expect(t, e.putColours(full, long), http.StatusBadRequest, "a path of more than a kilobyte")
	huge := `{"colours":{"/home/alice/` + strings.Repeat("a", 70000) + `":"mint"},"rev":1}`
	expect(t, e.putColours(full, huge), http.StatusRequestEntityTooLarge, "a body over 64 KiB")
	// A write that read an older map is refused, and nothing of it lands.
	expect(t, e.putColours(full, `{"colours":{"/home/alice/stale":"cyan"},"rev":0}`), http.StatusConflict, "a stale revision")
	if r := e.get(full, "/v1/colours"); strings.Contains(r.body, "stale") || !strings.Contains(r.body, `"rev":1`) {
		t.Fatalf("a refused write landed: %s", r.body)
	}
	// An observer of a share is no principal here.
	_, sh := e.share(full, shell0, `{}`)
	_, cookie := e.open(sh.ID, sh.Password)
	if r := e.observe(cookie, "GET", "/v1/colours"); r.status != http.StatusUnauthorized {
		t.Fatalf("an observer read the map: %d %s", r.status, r.body)
	}
	// Six writes in a second: the sixth is not taken.
	var statuses []int
	for i := 0; i < 6; i++ {
		statuses = append(statuses, e.putColours(full, `{"colours":{"/home/alice/src/app":"mint"},"rev":`+strconv.Itoa(i+1)+`}`).status)
	}
	if statuses[5] != http.StatusTooManyRequests {
		t.Fatalf("colour writes: %v", statuses)
	}
	// The audit line carries the counts and the result, never a path and
	// never a colour.
	logs, _ := os.ReadFile(filepath.Join(e.logs, "hub.log"))
	if !strings.Contains(string(logs), "audit colours") || !strings.Contains(string(logs), "result=read_only") {
		t.Fatalf("hub audit:\n%s", logs)
	}
	for _, secret := range []string{"/home/alice", "mint", "crimson"} {
		if strings.Contains(string(logs), secret) {
			t.Fatalf("the log says %q:\n%s", secret, logs)
		}
	}
}

func TestFlow209_ColoursAreSharedTellEveryClientAndSurviveTheHub(t *testing.T) {
	e, _, _ := basic(t)
	full := e.token("full", []string{host + "/*"}, []string{host + "/*"})
	other := e.token("phone", []string{host + "/*"}, []string{host + "/*"})
	reader := e.token("reader", []string{host + "/*"}, nil)
	before := e.get(other, "/v1/events?limit=1")
	expect(t, before, http.StatusOK, "events")
	cursor := before.body[strings.LastIndex(before.body, `"next":`)+len(`"next":`):]
	cursor = strings.TrimRight(cursor, "}\n ")
	r := e.putColours(full, `{"colours":{"/home/alice/src/app":"mint","/home/alice/tmp":"none"},"rev":0}`)
	expect(t, r, http.StatusOK, "the map written")
	if !strings.Contains(r.body, `"rev":1`) || !strings.Contains(r.body, `"by":"full"`) || !strings.Contains(r.body, `"mint"`) {
		t.Fatalf("the answer: %s", r.body)
	}
	// The other client reads the same map, and its ETag says nothing new.
	r = e.get(other, "/v1/colours")
	expect(t, r, http.StatusOK, "read")
	if !strings.Contains(r.body, `"/home/alice/src/app":"mint"`) || !strings.Contains(r.body, `"/home/alice/tmp":"none"`) {
		t.Fatalf("read: %s", r.body)
	}
	etag := r.header.Get("ETag")
	if r := e.do("GET", other, "/v1/colours", "", "", "If-None-Match", etag); r.status != http.StatusNotModified {
		t.Fatalf("with the ETag: %d", r.status)
	}
	// A read-only principal is told neither the paths nor the colours.
	if r := e.get(reader, "/v1/colours"); r.status != http.StatusForbidden || strings.Contains(r.body, "mint") {
		t.Fatalf("the reader's map: %d %s", r.status, r.body)
	}
	// The event reached the other client: no pane, the revision as its text.
	ev := e.get(other, "/v1/events?after="+cursor+"&wait=2")
	expect(t, ev, http.StatusOK, "events after")
	if !strings.Contains(ev.body, `"kind":"colours"`) || !strings.Contains(ev.body, `"text":"1"`) || strings.Contains(ev.body, "/home/alice") {
		t.Fatalf("the colours event: %s", ev.body)
	}
	// The other client pins one more on the map it read: both hold.
	expect(t, e.putColours(other, `{"colours":{"/home/alice/src/app":"mint","/home/alice/tmp":"none","/srv/www":"tan"},"rev":1}`), http.StatusOK, "a second pin")
	// The hub restarts: the map is as it was.
	e.stopHub()
	e.startHub()
	e.waitOnline(host, true)
	r = e.get(full, "/v1/colours")
	if !strings.Contains(r.body, `"/srv/www":"tan"`) || !strings.Contains(r.body, `"rev":2`) {
		t.Fatalf("after the restart: %d %s", r.status, r.body)
	}
	// A share carries no directory and no colour.
	_, sh := e.share(full, shell0, `{}`)
	_, cookie := e.open(sh.ID, sh.Password)
	if r := e.observe(cookie, "GET", "/v1/share/"+sh.ID+"/pane"); strings.Contains(r.body, "cwd") || strings.Contains(r.body, "colour") {
		t.Fatalf("a share carries the directory: %s", r.body)
	}
}
