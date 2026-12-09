package hub

import (
	"testing"

	"github.com/notmarkopadjen/muxway/internal/tmux"
)

func TestGrantPatterns(t *testing.T) {
	pane := tmux.Pane{SessionName: "work", WindowIndex: 1, WindowName: "logs", PaneIndex: 2, Alias: "build"}
	cases := map[string]bool{
		"alice-laptop": true, "alice-laptop/*": true, "*": true, "alice-*": true,
		"alice-laptop/work": true, "alice-laptop/work/1.2": true, "alice-laptop/work/logs.*": true,
		"alice-laptop/work/1.*": true, "alice-laptop/w*/*": true, "alice-laptop/@build": true,
		"bob-desktop": false, "alice-laptop/other": false, "alice-laptop/work/0.*": false,
		"alice-laptop/work/1.3": false, "alice-laptop/@logs": false, "*/@build": true,
	}
	for s, want := range cases {
		p, err := parsePattern(s)
		if err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		if got := p.matches("alice-laptop", pane); got != want {
			t.Errorf("%s: got %v, want %v", s, got, want)
		}
	}
	for _, bad := range []string{"", "/work", "alice-laptop/@Bad", "alice-laptop//x"} {
		if _, err := parsePattern(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	// A name full of glob characters is matched literally.
	star := tmux.Pane{SessionName: "*"}
	if p, _ := parsePattern("alice-laptop/work"); p.matches("alice-laptop", star) {
		t.Error("session named * matched a grant for work")
	}
}

// A pane's directory is a path of the host, said by the agent wherever it
// lies (#481): the view keeps it for the pane's writers and takes it from
// a principal who may only read the pane, and from a share's observer.
func TestViewKeepsTheDirectoryForWritersOnly(t *testing.T) {
	pane := tmux.Pane{SessionName: "work", WindowIndex: 0, PaneIndex: 0, Mode: tmux.ModeWrite, Cwd: "/srv/elsewhere"}
	writer := Principal{ID: "w", Read: []string{"*"}, Write: []string{"*"}}
	reader := Principal{ID: "r", Read: []string{"*"}}
	oneWrite := Principal{ID: "o", Read: []string{"*"}, Write: []string{"alice-laptop/work/1.*"}}
	if v := view("alice-laptop", writer, pane); v.Cwd != "/srv/elsewhere" || v.Mode != tmux.ModeWrite {
		t.Fatalf("a writer: %q %s", v.Cwd, v.Mode)
	}
	for name, p := range map[string]Principal{"a reader": reader, "a writer of another window": oneWrite, "a share": {}} {
		if v := view("alice-laptop", p, pane); v.Cwd != "" || v.Mode != tmux.ModeRead {
			t.Errorf("%s: %q %s", name, v.Cwd, v.Mode)
		}
	}
	// A pane the host exposes read-only tells no one.
	ro := pane
	ro.Mode = tmux.ModeRead
	if v := view("alice-laptop", writer, ro); v.Cwd != "" {
		t.Errorf("a read-only pane: %q", v.Cwd)
	}
}
