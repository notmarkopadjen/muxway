package agent

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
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
