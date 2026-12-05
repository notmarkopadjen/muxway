package client

import (
	"context"
	"strings"
)

// Last is the last answer of a pane as the hub gives it: the AI CLI's
// own words where the host keeps them (Source "hook"), the last lines
// of the screen where it does not ("screen").
type Last struct {
	Text    string `json:"text"`
	Source  string `json:"source"`
	At      int64  `json:"at,omitempty"`
	Cut     bool   `json:"cut"`
	Interim bool   `json:"interim"`
}

// Last asks for the last answer of a pane.
func (c *Client) Last(ctx context.Context, address string) (Last, error) {
	var v Last
	err := c.JSON(ctx, "/v1/panes/"+address+"/last", &v)
	return v, err
}

// LastSentence is the last sentence of a text: what follows the last
// full stop, question mark, exclamation mark or line break that has
// something after it.
func LastSentence(s string) string {
	s = strings.TrimSpace(s)
	for i := len(s) - 2; i >= 0; i-- {
		end := s[i] == '\n' || (strings.IndexByte(".!?", s[i]) >= 0 && (s[i+1] == ' ' || s[i+1] == '\n' || s[i+1] == '\t'))
		if !end {
			continue
		}
		if rest := strings.TrimSpace(s[i+1:]); rest != "" {
			return rest
		}
	}
	return s
}

// LastLines is the last n lines of a text that hold anything.
func LastLines(s string, n int) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	if n > 0 && len(out) > n {
		out = out[len(out)-n:]
	}
	return strings.Join(out, "\n")
}
