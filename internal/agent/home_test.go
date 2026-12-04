package agent

import (
	"os/user"
	"path/filepath"
	"testing"
)

func TestHomeDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	if got := homeDir(); got != dir {
		t.Fatalf("homeDir = %q, want %q", got, dir)
	}
	// No $HOME, as under a system service: the user database answers.
	t.Setenv("HOME", "")
	if u, err := user.Current(); err == nil && filepath.IsAbs(u.HomeDir) {
		if got := homeDir(); got != u.HomeDir && got != "" {
			t.Fatalf("homeDir without $HOME = %q, want %q", got, u.HomeDir)
		}
	}
	for _, bad := range []string{"relative/home", filepath.Join(dir, "missing")} {
		t.Setenv("HOME", bad)
		if got := homeDir(); got != "" {
			t.Fatalf("homeDir(%q) = %q, want none", bad, got)
		}
	}
}
