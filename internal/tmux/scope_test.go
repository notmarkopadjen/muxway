package tmux

import (
	"slices"
	"strings"
	"testing"
)

func TestScopePrefix(t *testing.T) {
	const run = "/usr/bin/systemd-run"
	system := "0::/system.slice/muxway-agent.service\n"
	user := "0::/user.slice/user-1000.slice/user@1000.service/app.slice/muxway-agent.service\n"
	cases := []struct {
		name string
		env  startEnv
		want []string
	}{
		{"not under systemd", startEnv{cgroup: system, systemdRun: run}, nil},
		{"no systemd-run", startEnv{invocation: "x", cgroup: system}, nil},
		{"a system service", startEnv{invocation: "x", cgroup: system, systemdRun: run},
			[]string{run, "--scope", "--quiet", "--collect", "--unit=u"}},
		{"a user unit", startEnv{invocation: "x", cgroup: user, systemdRun: run},
			[]string{run, "--user", "--scope", "--quiet", "--collect", "--unit=u"}},
	}
	for _, c := range cases {
		if got := scopePrefix(c.env, "u"); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestStartCommandKeepsTheServerAndTheArguments(t *testing.T) {
	e := startEnv{invocation: "x", cgroup: "0::/system.slice/a.service\n", systemdRun: "/usr/bin/systemd-run"}
	got := Server{Socket: "/tmp/s"}.startCommand(e, "new-session", "-d", "-s", "work")
	line := strings.Join(got, " ")
	if !strings.HasPrefix(line, "/usr/bin/systemd-run --scope --quiet --collect --unit=muxway-tmux-") ||
		!strings.HasSuffix(line, " tmux -S /tmp/s new-session -d -s work") {
		t.Fatalf("got %q", line)
	}
	if got := (Server{Name: "n"}).startCommand(startEnv{}, "new-session"); !slices.Equal(got, []string{"tmux", "-L", "n", "new-session"}) {
		t.Fatalf("without systemd: got %q", got)
	}
}
