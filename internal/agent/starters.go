package agent

import (
	"os"
	"path/filepath"
	"time"

	"github.com/notmarkopadjen/muxway/internal/wire"
)

// How long a look for the installed CLIs is believed.
const startersFor = 30 * time.Second

// starterDirs are the directories a CLI is looked for in: the agent's
// own PATH, then the places under the user's home where these tools put
// themselves and which a service's PATH usually leaves out. A pane's
// shell has them from its profile; the agent reads no profile.
func starterDirs(path, home string) []string {
	dirs := filepath.SplitList(path)
	if home != "" && filepath.IsAbs(home) {
		for _, d := range []string{".local/bin", "bin", ".npm-global/bin", ".bun/bin", ".opencode/bin", ".volta/bin"} {
			dirs = append(dirs, filepath.Join(home, d))
		}
		if nvm, _ := filepath.Glob(filepath.Join(home, ".nvm/versions/node/*/bin")); len(nvm) <= 32 {
			dirs = append(dirs, nvm...)
		}
	}
	return dirs
}

// installed lists the starters with an executable file of their name in
// one of dirs, in the order of the fixed list.
func installed(dirs []string) []string {
	out := []string{}
	for _, name := range wire.Starters {
		for _, d := range dirs {
			if !filepath.IsAbs(d) {
				continue
			}
			if info, err := os.Stat(filepath.Join(d, name)); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
				out = append(out, name)
				break
			}
		}
	}
	return out
}

// starters is what a split may begin a new pane with on this host, looked
// up at most once in startersFor.
func (a *Agent) starters() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.startersAt.IsZero() || time.Since(a.startersAt) > startersFor {
		home, _ := os.UserHomeDir()
		a.startersList, a.startersAt = installed(starterDirs(os.Getenv("PATH"), home)), time.Now()
	}
	return a.startersList
}

// canStart says whether name is a starter found on this host.
func (a *Agent) canStart(name string) bool {
	for _, s := range a.starters() {
		if s == name {
			return true
		}
	}
	return false
}
