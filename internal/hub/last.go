package hub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/notmarkopadjen/muxway/internal/text"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

// The last answer of a pane: what its AI CLI said when its turn ended,
// where the host's agent keeps that, and the last lines of its screen
// where it does not. The hub holds nothing of either.

// screenLines is how many of the screen's last lines stand in for an
// answer the agent does not hold.
const screenLines = 40

// A principal asks for last answers this often: a client asks when a
// turn ends or its user asks, not on a timer.
const (
	lastRate  = 2.0
	lastBurst = 20.0
)

// LastView is what GET /v1/panes/{address}/last answers.
type LastView struct {
	Text string `json:"text"`
	// Source is "hook" for the AI CLI's own answer, "screen" for the
	// pane's last lines.
	Source  string `json:"source"`
	At      int64  `json:"at,omitempty"`
	Cut     bool   `json:"cut"`
	Interim bool   `json:"interim"`
}

// handleLast answers a reader: GET /v1/panes/{address}/last.
func (h *Hub) handleLast(w http.ResponseWriter, r *http.Request, t Principal, path string) {
	charset, ok := charsetParam(r)
	if !ok {
		fail(w, http.StatusBadRequest, "bad_parameter")
		return
	}
	a, p, status := h.locate(r.Context(), t, r.PathValue("host"), path)
	if status != 0 {
		if status == http.StatusServiceUnavailable {
			fail(w, status, "host_offline")
		} else {
			fail(w, status, "not_found")
		}
		return
	}
	if !h.limits.allowNamed("last:"+t.ID, lastRate, lastBurst) {
		fail(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	var v *LastView
	if a.keepsAnswers(r.Context()) {
		resp, err := a.request(r.Context(), wire.Request{Op: wire.OpLast, Actor: t.ID, Pane: p.PaneID})
		if err != nil {
			fail(w, http.StatusServiceUnavailable, "host_offline")
			return
		}
		if resp.Error != "" {
			a.forget()
			status, code := statusFor(resp.Error)
			fail(w, status, code)
			return
		}
		if l := resp.Last; l != nil {
			// Cleaned on the host; again here, since the hub answers for it.
			v = &LastView{Text: plainText(l.Text), Source: "hook", At: l.At, Cut: l.Cut, Interim: l.Interim}
		}
	}
	if v == nil {
		resp, err := a.read(r.Context(), wire.Request{Op: wire.OpRead, Actor: t.ID, Pane: p.PaneID, Lines: 100})
		if err != nil {
			fail(w, http.StatusServiceUnavailable, "host_offline")
			return
		}
		if resp.Error != "" {
			a.forget()
			status, code := statusFor(resp.Error)
			fail(w, status, code)
			return
		}
		v = &LastView{Text: lastLines(plainText(resp.Content), screenLines), Source: "screen"}
	}
	h.log.Info("last", "host", r.PathValue("host"), "pane", p.PaneID, "token", t.ID, "source", v.Source, "bytes", len(v.Text))
	if paneID.MatchString(p.PaneID) {
		w.Header().Set("Muxway-Pane", p.PaneID)
	}
	if wantsText(r) {
		w.Header().Set("Content-Type", text.ContentType(charset))
		at := ""
		if v.At != 0 {
			at = fmt.Sprint(v.At)
		}
		flag := func(b bool) string {
			if b {
				return "1"
			}
			return "0"
		}
		head := v.Source + "\t" + at + "\t" + flag(v.Cut) + "\t" + flag(v.Interim) + "\n\n"
		w.Write(text.Encode(head+text.Fold(v.Text, charset)+"\n", charset))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// plainText keeps newlines and tabs and drops every other control
// character: an answer is served as text, never as terminal output.
func plainText(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || r == 0xfffd {
			return -1
		}
		return r
	}, s)
}

// lastLines is the last n lines of s that hold anything, each without
// its trailing blanks.
func lastLines(s string, n int) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimRight(l, " \t"); l != "" {
			out = append(out, l)
		}
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return strings.Join(out, "\n")
}
