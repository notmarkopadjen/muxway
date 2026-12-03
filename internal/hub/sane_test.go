package hub

import (
	"testing"
	"time"

	"github.com/notmarkopadjen/muxway/internal/tmux"
)

func TestSanePanes(t *testing.T) {
	panes := []tmux.Pane{
		{Width: 80, Height: 24, CursorX: 3, CursorY: 24},
		{Width: 80, Height: 24, CursorX: 81, CursorY: 1},
		{Width: 80, Height: 24, CursorX: 1, CursorY: 25},
		{Width: 80, Height: 24, CursorX: 0, CursorY: 0},
		{Width: 80, Height: 24, CursorX: -4, CursorY: 2},
	}
	sanePanes(panes)
	if panes[0].CursorX != 3 || panes[0].CursorY != 24 {
		t.Fatal("a cursor inside the pane was changed")
	}
	for _, p := range panes[1:] {
		if p.CursorX != 0 || p.CursorY != 0 {
			t.Fatalf("a cursor outside the pane kept: %+v", p)
		}
	}
}

func TestSanePanesDoneAt(t *testing.T) {
	now := time.Now().Unix()
	panes := []tmux.Pane{
		{DoneAt: now - 60},
		{DoneAt: now + 60},
		{DoneAt: -1},
		{DoneAt: now + 3600},
	}
	sanePanes(panes)
	if panes[0].DoneAt != now-60 || panes[1].DoneAt != now+60 {
		t.Fatalf("a turn's end that has been, or is a skewed clock's, was changed: %+v", panes[:2])
	}
	if panes[2].DoneAt != 0 || panes[3].DoneAt != 0 {
		t.Fatalf("a time before time or an hour ahead kept: %+v", panes[2:])
	}
}
