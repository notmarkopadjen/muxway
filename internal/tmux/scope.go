package tmux

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"strings"
)

// A tmux server the agent starts must not live in the agent's own
// cgroup. Under systemd the agent is a service, and stopping or
// restarting a service stops every process of its cgroup
// (KillMode=control-group, the default): an upgrade of the agent would
// end every pane of a server it started, and every program in them
// (muxway#485). So when no server is running yet, the session that
// starts one is started in a scope of its own, beside the agent and not
// under it, through systemd-run. Where there is no systemd, or it
// refuses (a system service run as a user without the right to make a
// system scope), the server starts as before.

// startEnv is what decides how a server is started: whether the agent
// runs under systemd, whether that is the user's manager, and where
// systemd-run is.
type startEnv struct {
	invocation string // $INVOCATION_ID: set by systemd for a unit's processes
	cgroup     string // /proc/self/cgroup
	systemdRun string // the path of systemd-run, or empty
}

func currentStartEnv() startEnv {
	cg, _ := os.ReadFile("/proc/self/cgroup")
	run, _ := exec.LookPath("systemd-run")
	return startEnv{invocation: os.Getenv("INVOCATION_ID"), cgroup: string(cg), systemdRun: run}
}

// scopePrefix is the command that wraps the tmux client which starts a
// server, or nil to start it as it is. The unit name carries a random
// part so two agents never ask for the same one.
func scopePrefix(e startEnv, unit string) []string {
	if e.invocation == "" || e.systemdRun == "" {
		return nil
	}
	args := []string{e.systemdRun}
	// An agent run by a user's manager (a user unit, as the docs show)
	// asks that manager; a system service asks the system's.
	if strings.Contains(e.cgroup, "/user@") {
		args = append(args, "--user")
	}
	return append(args, "--scope", "--quiet", "--collect", "--unit="+unit)
}

func scopeUnit() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "muxway-tmux"
	}
	return "muxway-tmux-" + hex.EncodeToString(b)
}

// running reports whether this server answers.
func (s Server) running(ctx context.Context) bool {
	_, err := s.run(ctx, "list-sessions", "-F", "#{session_id}")
	return err == nil
}

// startCommand is the tmux command line, in full, for a new-session that
// also starts the server.
func (s Server) startCommand(e startEnv, args ...string) []string {
	cmd := append(scopePrefix(e, scopeUnit()), "tmux")
	return append(append(cmd, s.prefix()...), args...)
}
