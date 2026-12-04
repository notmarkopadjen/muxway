package agent

import (
	"os"
	"os/user"
	"path/filepath"
)

// homeDir is the home directory of the user the agent runs as: $HOME
// where it is set, and else the one the system's user database names. A
// service started by the system often has no $HOME at all, and its
// panes still have a home. Empty when neither names an existing
// directory by an absolute path.
func homeDir() string {
	dir := os.Getenv("HOME")
	if dir == "" {
		if u, err := user.Current(); err == nil {
			dir = u.HomeDir
		}
	}
	if !filepath.IsAbs(dir) {
		return ""
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return ""
	}
	return dir
}
