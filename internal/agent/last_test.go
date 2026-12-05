package agent

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCleanAnswer(t *testing.T) {
	got, cut := CleanAnswer("one\x1b[2J two\r\nthree\t4  \n\n\x00\x9b")
	if got != "one[2J two\nthree\t4" || cut {
		t.Fatalf("got %q cut %v", got, cut)
	}
	// A long answer keeps its end, cut at a rune boundary.
	long := strings.Repeat("é", MaxAnswer) + " the end."
	got, cut = CleanAnswer(long)
	if !cut || len(got) > MaxAnswer || !utf8.ValidString(got) || !strings.HasSuffix(got, " the end.") {
		t.Fatalf("cut %v len %d valid %v", cut, len(got), utf8.ValidString(got))
	}
	if got, cut = CleanAnswer(" \n\x07\n"); got != "" || cut {
		t.Fatalf("got %q", got)
	}
}

func TestHookAnswer(t *testing.T) {
	for _, c := range []struct{ harness, raw, want string }{
		{"claude-code", `{"hook_event_name":"Stop","last_assistant_message":"done\u001b[31m, two warnings"}`, "done[31m, two warnings"},
		{"codex", `{"hook_event_name":"Stop","last_assistant_message":"ok"}`, "ok"},
		{"claude-code", `{"hook_event_name":"UserPromptSubmit","last_assistant_message":"no"}`, ""},
		{"claude-code", `{"hook_event_name":"Stop"}`, ""},
		{"gemini", `{"hook_event_name":"Stop","last_assistant_message":"no"}`, ""},
		{"claude-code", `not json`, ""},
	} {
		if got, _ := HookAnswer(c.harness, []byte(c.raw)); got != c.want {
			t.Errorf("%s %s: got %q, want %q", c.harness, c.raw, got, c.want)
		}
	}
}
