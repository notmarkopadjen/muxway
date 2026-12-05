package hub

import "testing"

// 254 (the hub's half): which resize the agent is told may move panes.
// A host whose agent does not say it moves panes only when asked keeps
// the rule every host had: the shape decides.
func TestMayArrange(t *testing.T) {
	for _, c := range []struct {
		name                     string
		legacy, differs, all     bool
		wantArrange, wantRefused bool
	}{
		{"a move without every grant is refused", false, true, false, false, true},
		{"the same for an older agent", true, true, false, false, true},
		{"a move with every grant", false, true, true, true, false},
		{"the window as listed is stale: the agent is still told", false, false, true, true, false},
		{"same shape, fewer grants: nothing may move", false, false, false, false, false},
		{"an older agent, another shape: moves, as it did", true, true, true, true, false},
		{"an older agent, same shape: sizes, as it did", true, false, true, false, false},
	} {
		arrange, refused := mayArrange(c.legacy, c.differs, c.all)
		if arrange != c.wantArrange || refused != c.wantRefused {
			t.Errorf("%s: arrange %v refused %v, want %v %v", c.name, arrange, refused, c.wantArrange, c.wantRefused)
		}
	}
}
