package wire

// Starters are the AI CLIs a split may begin a new pane with, by the
// command each is started with. The list is fixed: a client names one
// of these words, and the agent types that word, and nothing a client
// wrote, into the new pane.
var Starters = []string{"claude", "codex", "agy", "gemini", "copilot", "opencode"}

// ValidStarter says whether s is one of Starters.
func ValidStarter(s string) bool {
	for _, x := range Starters {
		if s == x {
			return true
		}
	}
	return false
}
