package agent

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestInstalled(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	write := func(dir, name string, mode os.FileMode) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(a, "codex", 0o755)
	write(b, "claude", 0o755)
	write(b, "gemini", 0o644)                // not executable
	write(b, "rm", 0o755)                    // not a starter
	os.Mkdir(filepath.Join(a, "agy"), 0o755) // a directory of the name
	got := installed([]string{"relative", a, b, filepath.Join(a, "missing")})
	if want := []string{"claude", "codex"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("installed = %v, want %v", got, want)
	}
	if got := installed(nil); got == nil || len(got) != 0 {
		t.Fatalf("installed(nil) = %#v, want an empty list", got)
	}
}

func TestStarterDirs(t *testing.T) {
	home := t.TempDir()
	nvm := filepath.Join(home, ".nvm/versions/node/v0.0.0/bin")
	if err := os.MkdirAll(nvm, 0o755); err != nil {
		t.Fatal(err)
	}
	dirs := starterDirs("/x/bin"+string(os.PathListSeparator)+"/y/bin", home)
	has := func(d string) bool {
		for _, x := range dirs {
			if x == d {
				return true
			}
		}
		return false
	}
	for _, d := range []string{"/x/bin", "/y/bin", filepath.Join(home, ".local/bin"), nvm} {
		if !has(d) {
			t.Errorf("starterDirs lacks %s: %v", d, dirs)
		}
	}
	if d := starterDirs("/x/bin", "relative/home"); len(d) != 1 {
		t.Errorf("a home that is no absolute path adds nothing: %v", d)
	}
}

func TestKeptOutlivesAnUpdate(t *testing.T) {
	seen := map[string]time.Time{}
	t0 := time.Unix(1_700_000_000, 0)
	if got := kept(seen, []string{"claude", "codex"}, t0); !reflect.DeepEqual(got, []string{"claude", "codex"}) {
		t.Fatalf("found: %v", got)
	}
	// The file is away while the CLI replaces itself: it stays offered.
	if got := kept(seen, []string{"codex"}, t0.Add(40*time.Second)); !reflect.DeepEqual(got, []string{"claude", "codex"}) {
		t.Fatalf("during an update: %v", got)
	}
	// One that stays away is gone after starterKept, and only that one.
	if got := kept(seen, []string{"codex"}, t0.Add(starterKept+time.Second)); !reflect.DeepEqual(got, []string{"codex"}) {
		t.Fatalf("removed: %v", got)
	}
	if _, ok := seen["claude"]; ok {
		t.Fatal("a removed starter is still remembered")
	}
	if got := kept(seen, nil, t0.Add(3*starterKept)); len(got) != 0 || got == nil {
		t.Fatalf("none: %#v", got)
	}
}
