package hub

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"

	"github.com/notmarkopadjen/muxway/internal/colour"
)

// The colour map: the colours the person pinned on directories by hand.
// A pane takes its colour from the directory it runs in, worked out from
// the path alone (internal/colour, docs/ui-guideline.md §1.5), so nothing
// is stored for the usual case. This map is the exception, and it is kept
// where the desk is — one per hub, so it is the same from the browser and
// from the phone — read and written by every principal with a write
// grant, never shown to a principal that may only read (the listing
// tells it no directory either), never shown to an observer of a share,
// and never sent to a host.
const (
	coloursBody    = 64 << 10
	coloursEntries = 200
)

type Colours struct {
	Colours map[string]string `json:"colours"`
	// Rev counts the writes: a client writes the revision it read at, and
	// a hub whose revision has moved refuses, so one device's pick does
	// not quietly throw away another's.
	Rev uint64 `json:"rev"`
	// Updated and By are the hub's own, for the admin page; a client
	// sends neither.
	Updated int64  `json:"updated,omitempty"`
	By      string `json:"by,omitempty"`
}

// validColours checks a map a client sent. The paths are kept, never
// opened and never resolved, so they are kept in one shape only.
func validColours(c *Colours) string {
	if len(c.Colours) > coloursEntries {
		return "too_many"
	}
	for path, name := range c.Colours {
		if !colour.ValidPath(path) {
			return "bad_path"
		}
		if !colour.ValidName(name) {
			return "bad_colour"
		}
	}
	return ""
}

func (h *Hub) handleColours(w http.ResponseWriter, r *http.Request, t Principal) {
	// The map holds the person's own directories, and a path of a host is
	// for that pane's writers: the listing tells a principal that may only
	// read no `cwd` at all, so the map would hand it paths it is never
	// shown otherwise, and is of no use to it either. Reading it takes the
	// grant writing it takes.
	if len(t.Write) == 0 {
		fail(w, http.StatusForbidden, "read_only")
		return
	}
	c := h.store.colours()
	if c.Colours == nil {
		c.Colours = map[string]string{}
	}
	raw, _ := json.Marshal(c)
	sum := sha256.Sum256(raw)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(raw)
}

func (h *Hub) handlePutColours(w http.ResponseWriter, r *http.Request, t Principal) {
	attrs := []any{"token", t.ID, "method", t.Method}
	if len(t.Write) == 0 {
		h.log.Info("audit colours", append(attrs, "result", "read_only")...)
		fail(w, http.StatusForbidden, "read_only")
		return
	}
	var c Colours
	if !decodeLimited(w, r, &c, coloursBody) {
		return
	}
	// Updated and By are the hub's; a body that sets them is a body the
	// hub did not ask for.
	if c.Updated != 0 || c.By != "" {
		h.log.Info("audit colours", append(attrs, "result", "bad_input")...)
		fail(w, http.StatusBadRequest, "bad_input")
		return
	}
	if code := validColours(&c); code != "" {
		h.log.Info("audit colours", append(attrs, "result", code)...)
		fail(w, http.StatusBadRequest, "bad_input")
		return
	}
	// The limit is on maps taken; a refused body costs the principal's
	// own rate only.
	if !h.limits.allowColours(t.ID) {
		fail(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	c.Updated, c.By = time.Now().Unix(), t.Name
	stored, fresh, err := h.store.setColours(c)
	if err != nil {
		h.log.Error("colours not saved", "err", err)
		fail(w, http.StatusInternalServerError, "error")
		return
	}
	if !fresh {
		h.log.Info("audit colours", append(attrs, "rev", stored.Rev, "result", "stale")...)
		fail(w, http.StatusConflict, "stale")
		return
	}
	// The count and the revision, never a path and never a colour.
	h.log.Info("audit colours", append(attrs, "entries", len(stored.Colours), "rev", stored.Rev, "result", "ok")...)
	h.events.add("", wireColoursEvent(stored.Rev))
	reply(w, stored)
}
