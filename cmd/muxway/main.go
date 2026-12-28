// Command muxway is the hub, the host agent and the tools to expose panes.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/notmarkopadjen/muxway/internal/agent"
	"github.com/notmarkopadjen/muxway/internal/auth"
	"github.com/notmarkopadjen/muxway/internal/hub"
	"github.com/notmarkopadjen/muxway/internal/tmux"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

const usage = `muxway: your tmux, from anywhere

hub serve       run a hub
hub pair-code   print a one-time code to pair an agent
hub token       create, list or revoke client tokens
hub user        create, list or remove people who sign in through a provider
hub agents      list or remove paired agents
hub access      list or change the address lists
agent pair      pair this machine with a hub, or with a further one (--hub NAME)
agent hubs      list the hubs this machine is paired with
agent unpair    remove a further hub
agent run       run the agent
notify          tell the agent that this pane needs attention
ask             ask the owner a question with fixed answers, wait for one
mail            read the mail left for this pane, or reply to one; nothing is typed
hooks           print a harness's hooks that call notify: claude-code, codex, gemini, copilot, opencode, agy, opencode2
expose          make a session, window or pane reachable
unexpose        remove a mark
exposed         list what is reachable
client          a hub from the command line: panes, inbox, read, send, key, answer, mail, wait, events
mcp             the same as MCP tools over stdio, for an AI agent's MCP configuration
skill           print the guide an AI agent in a pane reads to use muxway

Run "muxway <command> -h" for the flags of a command.
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "muxway:", err)
		os.Exit(1)
	}
}

func defaultDir(role string) string {
	if dir := os.Getenv("MUXWAY_DIR"); dir != "" {
		return dir
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "muxway", role)
}

func logger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
}

func signals() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

type list []string

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(s string) error { *l = append(*l, s); return nil }

func run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	switch args[0] {
	case "hub":
		if len(args) < 2 {
			return fmt.Errorf("hub what? serve, pair-code, token, user, agents")
		}
		return runHub(args[1], args[2:])
	case "agent":
		if len(args) < 2 {
			return fmt.Errorf("agent what? pair, run")
		}
		return runAgent(args[1], args[2:])
	case "expose", "unexpose", "exposed":
		return runExpose(args[0], args[1:])
	case "notify":
		return runNotify(args[1:])
	case "hooks":
		return runHooks(args[1:])
	case "ask":
		return runAsk(args[1:])
	case "mail":
		return runMail(args[1:])
	case "client":
		return runClient(args[1:])
	case "mcp":
		return runMCP(args[1:])
	case "skill":
		return runSkill(args[1:])
	case "-h", "--help", "help":
		fmt.Print(usage)
		return nil
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func runHub(cmd string, args []string) error {
	fs := flag.NewFlagSet("hub "+cmd, flag.ContinueOnError)
	dir := fs.String("dir", defaultDir("hub"), "state directory")
	switch cmd {
	case "serve":
		listen := fs.String("listen", "127.0.0.1:7600", "address to listen on")
		public := fs.String("public-url", "", "URL agents use to reach this hub, e.g. https://hub.example.com")
		cert := fs.String("tls-cert", "", "TLS certificate file (without it, loopback only)")
		key := fs.String("tls-key", "", "TLS key file")
		proxy := fs.Bool("trust-proxy", false, "take client addresses from X-Forwarded-For set by a loopback proxy")
		sessionTTL := fs.Duration("session-ttl", 12*time.Hour, "how long a browser stays signed in")
		issuer := fs.String("oidc-issuer", "", "OpenID Connect issuer URL, to let people sign in with it")
		clientID := fs.String("oidc-client-id", "", "client id registered at the issuer")
		secretFile := fs.String("oidc-client-secret-file", "", "file (mode 600) holding the client secret")
		label := fs.String("oidc-label", "Sign in", "what the sign-in button says")
		claim := fs.String("oidc-claim", "email", "ID token claim that carries the e-mail")
		noWeb := fs.Bool("no-web", false, "do not serve the web client")
		sttURL := fs.String("stt-url", "", "transcriber for spoken clips: an OpenAI-compatible /v1/audio/transcriptions, e.g. whisper.cpp's server")
		sttKeyFile := fs.String("stt-key-file", "", "file (mode 600) holding the transcriber's key, if it needs one")
		sttModel := fs.String("stt-model", "whisper-1", "model name sent to the transcriber")
		sttPrompt := fs.String("stt-prompt", "", "vocabulary hint sent with every clip: host and project names")
		mcpOn := fs.Bool("mcp", false, "serve the reading tools to a remote assistant at /mcp; what it reads leaves the hub (needs --public-url and --oidc-issuer)")
		mcpWrite := fs.Bool("mcp-write", false, "with --mcp: let the person who connects an assistant also pick panes it may type into; that is a shell for a hosted model")
		mcpHosts := fs.String("mcp-redirect-hosts", "claude.ai", "hosts an assistant's redirect address may be on, comma separated")
		var peers repeated
		fs.Var(&peers, "peer", "origin of another hub of yours whose web page may use a session here, e.g. https://work.example.com (repeatable)")
		if err := fs.Parse(args); err != nil {
			return err
		}
		cfg := hub.Config{Dir: *dir, Listen: *listen, PublicURL: strings.TrimRight(*public, "/"),
			TLSCert: *cert, TLSKey: *key, TrustProxy: *proxy, SessionTTL: *sessionTTL, NoWeb: *noWeb}
		for _, p := range peers {
			origin, err := hub.PeerOrigin(p)
			if err != nil {
				return fmt.Errorf("--peer %q: %w", p, err)
			}
			cfg.Peers = append(cfg.Peers, origin)
		}
		if *sttURL != "" {
			if !strings.HasPrefix(*sttURL, "https://") && !strings.HasPrefix(*sttURL, "http://") {
				return fmt.Errorf("--stt-url must be an http(s) URL")
			}
			cfg.STT = hub.STT{URL: *sttURL, Model: *sttModel, Prompt: *sttPrompt}
			if *sttKeyFile != "" {
				key, err := readSecretFile(*sttKeyFile, "--stt-key-file")
				if err != nil {
					return err
				}
				cfg.STT.Key = key
			}
		}
		if *issuer != "" {
			if cfg.PublicURL == "" {
				return fmt.Errorf("--oidc-issuer needs --public-url for the redirect address")
			}
			secret, err := readSecretFile(*secretFile, "--oidc-client-secret-file")
			if err != nil {
				return err
			}
			prov, err := auth.NewOIDC(auth.OIDCConfig{Issuer: *issuer, ClientID: *clientID, ClientSecret: secret,
				RedirectURL: cfg.PublicURL + "/v1/auth/oidc/callback", Label: *label, Claim: *claim})
			if err != nil {
				return fmt.Errorf("oidc: %w", err)
			}
			cfg.Providers = append(cfg.Providers, prov)
		}
		cfg.MCPWrite = *mcpWrite
		if *mcpOn {
			cfg.MCP = true
			for _, host := range strings.Split(*mcpHosts, ",") {
				if host = strings.ToLower(strings.TrimSpace(host)); host != "" {
					cfg.MCPRedirectHosts = append(cfg.MCPRedirectHosts, host)
				}
			}
		}
		if err := hub.CheckMCP(cfg); err != nil {
			return err
		}
		h, err := hub.New(cfg, logger())
		if err != nil {
			return err
		}
		ctx, stop := signals()
		defer stop()
		return h.Serve(ctx)
	case "pair-code":
		host := fs.String("host", "", "alias the agent will have, e.g. alice-laptop")
		ttl := fs.Duration("ttl", 10*time.Minute, "how long the code is valid (at most 1h)")
		if err := fs.Parse(args); err != nil {
			return err
		}
		resp, err := hub.Admin(*dir, hub.AdminRequest{Cmd: "pair-code", Host: *host, TTL: *ttl})
		if err != nil {
			return err
		}
		fmt.Println(resp.Code)
		return nil
	case "token":
		if len(args) == 0 {
			return fmt.Errorf("token what? create, list, revoke")
		}
		sub := args[0]
		fs = flag.NewFlagSet("hub token "+sub, flag.ContinueOnError)
		dir = fs.String("dir", defaultDir("hub"), "state directory")
		switch sub {
		case "create":
			name := fs.String("name", "", "what the token is for")
			var read, write list
			fs.Var(&read, "read", "pattern the token may read, e.g. alice-laptop/work/* (repeatable)")
			fs.Var(&write, "write", "pattern the token may type into (repeatable)")
			ttl := fs.Duration("ttl", 0, "lifetime (default 30 days, 24h with --admin)")
			admin := fs.Bool("admin", false, "may administer the hub: mint tokens, end sessions, change the address lists")
			user := fs.String("user", "", "the person the token is for, by e-mail or id: it shares their desk and colours")
			if err := fs.Parse(args[1:]); err != nil {
				return err
			}
			resp, err := hub.Admin(*dir, hub.AdminRequest{Cmd: "token-create", Name: *name, Read: read, Write: write, TTL: *ttl, Admin: *admin, User: *user})
			if err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "token %s for %q, valid until %s. It is shown only now:\n",
				resp.Token.ID, resp.Token.Name, resp.Token.Expires.Format(time.RFC3339))
			fmt.Println(resp.Secret)
			return nil
		case "list":
			if err := fs.Parse(args[1:]); err != nil {
				return err
			}
			resp, err := hub.Admin(*dir, hub.AdminRequest{Cmd: "token-list"})
			if err != nil {
				return err
			}
			tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tNAME\tREAD\tWRITE\tADMIN\tUSER\tEXPIRES")
			for _, t := range resp.Tokens {
				owner := t.User
				if owner == "" {
					owner = "-"
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", t.ID, t.Name, strings.Join(t.Read, ","),
					strings.Join(t.Write, ","), yes(t.Admin), owner, t.Expires.Format("2006-01-02"))
			}
			return tw.Flush()
		case "revoke":
			if err := fs.Parse(args[1:]); err != nil {
				return err
			}
			if fs.NArg() != 1 {
				return fmt.Errorf("revoke takes a token id")
			}
			_, err := hub.Admin(*dir, hub.AdminRequest{Cmd: "token-revoke", ID: fs.Arg(0)})
			return err
		}
		return fmt.Errorf("token what? create, list, revoke")
	case "user":
		if len(args) == 0 {
			return fmt.Errorf("user what? create, list, remove")
		}
		sub := args[0]
		fs = flag.NewFlagSet("hub user "+sub, flag.ContinueOnError)
		dir = fs.String("dir", defaultDir("hub"), "state directory")
		switch sub {
		case "create":
			email := fs.String("email", "", "the address the identity provider verifies")
			name := fs.String("name", "", "display name")
			var read, write list
			fs.Var(&read, "read", "pattern the user may read (repeatable)")
			fs.Var(&write, "write", "pattern the user may type into (repeatable)")
			ttl := fs.Duration("ttl", 365*24*time.Hour, "how long the account lasts")
			admin := fs.Bool("admin", false, "may administer the hub")
			if err := fs.Parse(args[1:]); err != nil {
				return err
			}
			resp, err := hub.Admin(*dir, hub.AdminRequest{Cmd: "user-create", Email: *email, Name: *name, Read: read, Write: write, TTL: *ttl, Admin: *admin})
			if err != nil {
				return err
			}
			fmt.Printf("user %s (%s), valid until %s\n", resp.User.ID, resp.User.Email, resp.User.Expires.Format(time.RFC3339))
			return nil
		case "list":
			if err := fs.Parse(args[1:]); err != nil {
				return err
			}
			resp, err := hub.Admin(*dir, hub.AdminRequest{Cmd: "user-list"})
			if err != nil {
				return err
			}
			tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tEMAIL\tREAD\tWRITE\tADMIN\tEXPIRES")
			for _, u := range resp.Users {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", u.ID, u.Email, strings.Join(u.Read, ","),
					strings.Join(u.Write, ","), yes(u.Admin), u.Expires.Format("2006-01-02"))
			}
			return tw.Flush()
		case "remove":
			if err := fs.Parse(args[1:]); err != nil {
				return err
			}
			if fs.NArg() != 1 {
				return fmt.Errorf("remove takes a user id or e-mail")
			}
			_, err := hub.Admin(*dir, hub.AdminRequest{Cmd: "user-remove", ID: fs.Arg(0)})
			return err
		}
		return fmt.Errorf("user what? create, list, remove")
	case "agents":
		if err := fs.Parse(args); err != nil {
			return err
		}
		if fs.NArg() == 2 && fs.Arg(0) == "remove" {
			_, err := hub.Admin(*dir, hub.AdminRequest{Cmd: "agent-remove", Host: fs.Arg(1)})
			return err
		}
		resp, err := hub.Admin(*dir, hub.AdminRequest{Cmd: "agent-list"})
		if err != nil {
			return err
		}
		for _, a := range resp.Agents {
			state := "offline"
			if a.Online {
				state = "online"
			}
			fmt.Printf("%s\t%s\n", a.Host, state)
		}
		return nil
	case "access":
		// Over the socket, so this works when the lists shut out every client.
		sub := "list"
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			sub, args = args[0], args[1:]
		}
		if err := fs.Parse(args); err != nil {
			return err
		}
		var req hub.AdminRequest
		switch sub {
		case "list":
			req = hub.AdminRequest{Cmd: "access-list"}
		case "allow", "deny":
			if fs.NArg() == 0 {
				return fmt.Errorf("access %s takes one or more addresses or CIDRs", sub)
			}
			req = hub.AdminRequest{Cmd: "access-add", List: sub, Addrs: fs.Args()}
		case "clear":
			req = hub.AdminRequest{Cmd: "access-clear", List: fs.Arg(0)}
		default:
			return fmt.Errorf("access what? list, allow, deny, clear [allow|deny]")
		}
		resp, err := hub.Admin(*dir, req)
		if err != nil {
			return err
		}
		for _, a := range resp.Access.Allow {
			fmt.Printf("allow\t%s\n", a)
		}
		for _, a := range resp.Access.Deny {
			fmt.Printf("deny\t%s\n", a)
		}
		return nil
	}
	return fmt.Errorf("unknown hub command %q", cmd)
}

func yes(b bool) string {
	if b {
		return "yes"
	}
	return "-"
}

// readSecretFile reads a secret kept in a file only its owner can read.
func readSecretFile(path, flag string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("%s is required here", flag)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("%s must be readable by its owner only (chmod 600)", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	secret := strings.TrimSpace(string(raw))
	if secret == "" {
		return "", fmt.Errorf("%s is empty", path)
	}
	return secret, nil
}

// repeated is a flag given more than once.
type repeated []string

func (r *repeated) String() string     { return strings.Join(*r, ",") }
func (r *repeated) Set(v string) error { *r = append(*r, v); return nil }

func tmuxFlags(fs *flag.FlagSet) (*string, *string) {
	return fs.String("tmux-socket", "", "tmux socket path (tmux -S)"), fs.String("tmux-name", "", "tmux socket name (tmux -L)")
}

func runAgent(cmd string, args []string) error {
	fs := flag.NewFlagSet("agent "+cmd, flag.ContinueOnError)
	dir := fs.String("dir", defaultDir("agent"), "agent directory")
	switch cmd {
	case "pair":
		ca := fs.String("ca", "", "extra CA certificate to trust for the hub")
		hub := fs.String("hub", "", "pair a further hub under this name (a-z, 0-9, -), beside the one this host is paired with")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("pair takes the code printed by muxway hub pair-code")
		}
		into := *dir
		if *hub != "" {
			if !agent.ValidHubName(*hub) {
				return fmt.Errorf("--hub: a name is a-z, 0-9 and -, up to 32, and not %q", agent.DefaultHub)
			}
			if _, _, err := agent.LoadConfig(*dir); err != nil {
				return fmt.Errorf("pair this host with its first hub before a further one: %w", err)
			}
			into = agent.HubDir(*dir, *hub)
		}
		ctx, stop := signals()
		defer stop()
		c, err := agent.Pair(ctx, into, fs.Arg(0), *ca)
		if err != nil {
			return err
		}
		fmt.Printf("paired as %s with %s\n", c.Host, c.HubURL)
		if *hub != "" {
			fmt.Printf("hub %s is served once the agent starts again\n", *hub)
		}
		return nil
	case "hubs":
		if err := fs.Parse(args); err != nil {
			return err
		}
		first, _, err := agent.LoadConfig(*dir)
		if err != nil {
			return err
		}
		more, err := agent.LoadHubs(*dir)
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintf(w, "%s\t%s\t%s\n", agent.DefaultHub, first.HubURL, first.Host)
		for _, h := range more {
			fmt.Fprintf(w, "%s\t%s\t%s\n", h.Name, h.Config.HubURL, h.Config.Host)
		}
		return w.Flush()
	case "unpair":
		if err := fs.Parse(args); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("unpair takes the name of a further hub (muxway agent hubs)")
		}
		if err := agent.Unpair(*dir, fs.Arg(0)); err != nil {
			return err
		}
		fmt.Printf("hub %s removed; the agent serves it until it starts again\n", fs.Arg(0))
		return nil
	case "run":
		socket, name := tmuxFlags(fs)
		sessions := fs.Bool("allow-sessions", false, "let clients with a write grant start new sessions, marked writable")
		closes := fs.Bool("allow-close", false, "let clients with a write grant close writable panes, ending what runs in them")
		expose := map[string]string{}
		fs.Func("expose", "session=read|write: mark the session so whenever it exists (repeatable)", func(v string) error {
			name, mode, err := agent.ParseExpose(v)
			if err != nil {
				return err
			}
			expose[name] = mode
			return nil
		})
		inbox := fs.String("inbox", "", `directory for files clients send a writable pane ("default": inbox/ in --dir); off when empty`)
		inboxMax := fs.Int("inbox-max-files", 0, "files the inbox holds at most (default 500)")
		var preview []string
		fs.Func("preview", "directory under which clients with a write grant may preview files the pane printed paths of (repeatable); off without", func(dir string) error {
			abs, err := filepath.Abs(dir)
			if err != nil {
				return err
			}
			preview = append(preview, abs)
			return nil
		})
		watch := fs.Bool("watch", true, "read the screens of panes that run a known AI harness and report their state when no hook does")
		noBrief := fs.Bool("no-brief", false, "refuse the wish for a brief answer a small client sends with a prompt: the AI CLI in the pane is never given the hint")
		lastAnswers := fs.Bool("last-answers", false, "keep what each pane's AI CLI said last, as its turn-ended hook hands it over, and serve it to a client that may read the pane; in memory only. Off, a model's answer never leaves this host")
		mailWake := fs.Bool("mail-wake", false, "let a mail that arrives while an AI CLI's session is idle start a turn there, where its plugin can (OpenCode 2). Off, a mail waits for the end of a turn or the next prompt")
		mailTurns := fs.Int("mail-turns", agent.DefaultMailTurns, fmt.Sprintf("how often a pane's AI CLI is handed mail at the end of a turn, or woken with it, with no prompt of its owner between: 1 to %d", agent.MaxMailTurns))
		previewHidden := fs.Bool("preview-hidden", false, "serve hidden files and directories under the preview roots too (.github, .vscode); never .git, .ssh, .config, .env and the like")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if *mailTurns < 1 || *mailTurns > agent.MaxMailTurns {
			return fmt.Errorf("--mail-turns: 1 to %d", agent.MaxMailTurns)
		}
		cfg, key, err := agent.LoadConfig(*dir)
		if err != nil {
			return err
		}
		cfg.MailWake = *mailWake
		cfg.MailTurns = *mailTurns
		cfg.AllowSessions = *sessions
		cfg.AllowClose = *closes
		cfg.Expose = expose
		if *inbox != "" {
			path := *inbox
			if path == "default" {
				path = filepath.Join(*dir, "inbox")
			}
			if cfg.Inbox, err = filepath.Abs(path); err != nil {
				return err
			}
			cfg.InboxMaxFiles = *inboxMax
		}
		cfg.Preview = preview
		cfg.PreviewHidden = *previewHidden
		cfg.Watch = *watch
		cfg.NoBrief = *noBrief
		cfg.LastAnswers = *lastAnswers
		a, err := agent.New(cfg, key, tmux.Server{Socket: *socket, Name: *name}, logger())
		if err != nil {
			return err
		}
		more, err := agent.LoadHubs(*dir)
		if err != nil {
			return err
		}
		for _, h := range more {
			if err := a.AddHub(h); err != nil {
				return err
			}
		}
		ctx, stop := signals()
		defer stop()
		return a.Run(ctx)
	}
	return fmt.Errorf("unknown agent command %q", cmd)
}

// runNotify hands one notification to the agent. As a Claude Code hook it
// exits 0 whatever happens, so a stopped agent never disturbs the session.
func runNotify(args []string) error {
	fs := flag.NewFlagSet("notify", flag.ContinueOnError)
	dir := fs.String("dir", defaultDir("agent"), "agent directory")
	pane := fs.String("pane", os.Getenv("TMUX_PANE"), "pane id, default $TMUX_PANE")
	kind := fs.String("kind", "", "question, permission, idle, done or working")
	text := fs.String("text", "", "a short line about it")
	from := fs.String("from", "", "read a harness's hook payload from stdin: "+strings.Join(agent.Harnesses, ", "))
	if err := fs.Parse(args); err != nil {
		return err
	}
	hook := *from != ""
	// What the AI CLI said last, from a turn-ended hook: the agent keeps
	// it only where its owner turned that on.
	var answer string
	var cut bool
	quiet := func(err error) error {
		if hook && err != nil {
			fmt.Fprintln(os.Stderr, "muxway notify:", err)
			return nil
		}
		return err
	}
	if hook {
		if !agent.KnownHarness(*from) {
			return fmt.Errorf("unknown source %q; one of %s", *from, strings.Join(agent.Harnesses, ", "))
		}
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
		if err != nil {
			return quiet(err)
		}
		out := ""
		if agent.SelfKinded(*from) {
			// Antigravity's handler names its kind beside the payload;
			// OpenCode's plugin sends its kinds on their own and comes
			// here only to ask about a prompt.
		} else {
			k, t, ok := agent.ParseHook(*from, raw)
			if !ok {
				return nil
			}
			*kind, *text = k, t
		}
		answer, cut = agent.HookAnswer(*from, raw)
		// Mail waiting for the pane goes to the session with the hook's
		// output: at the end of a turn as the reason to go on, with the
		// next prompt as context. Never typed.
		if *from == "claude-code" && *pane != "" {
			mail, goesOn := deliverMail(*dir, *pane, agent.ClaudeEvent(raw))
			if goesOn {
				*kind, *text = wire.KindWorking, "reading mail"
			}
			out = mail
		}
		// A prompt a small client sent with the wish for a brief answer
		// gets the host's hint the same way, after the mail, in the
		// shape this harness takes.
		if prompt, is := agent.HookPrompt(*from, raw); is && *pane != "" {
			if hint, _ := agent.TakeBrief(*dir, *pane, prompt); hint != "" {
				if out != "" {
					out += "\n\n"
				}
				out += agent.BriefOutput(*from, hint)
			}
		}
		if out == "" && *from == "agy" {
			out = "{}\n" // Antigravity reads its hooks' output as JSON
		}
		if out != "" {
			defer os.Stdout.WriteString(out)
		}
		if *from == "opencode" || (*from == "agy" && *kind == "") {
			return nil
		}
	}
	if *pane == "" {
		return quiet(fmt.Errorf("not inside tmux and no --pane given"))
	}
	if *kind == "" {
		return fmt.Errorf("--kind is required: question, permission, idle, done or working")
	}
	return quiet(agent.SendNotify(*dir, agent.NotifyRequest{Pane: *pane, Kind: *kind, Text: *text, Answer: answer, Cut: cut}))
}

// deliverMail takes the pane's unread mail for a Claude Code hook. At
// Stop it is the block decision with the mail as the reason, so the turn
// goes on; at UserPromptSubmit the mail itself, which the session adds
// to its context. Nothing waits for mail; "" when there is none.
func deliverMail(dir, pane, event string) (out string, goesOn bool) {
	how := ""
	switch event {
	case "Stop":
		how = "stop-hook"
	case "UserPromptSubmit":
		how = "prompt"
	default:
		return "", false
	}
	mails, err := agent.ExchangeMail(dir, agent.NotifyRequest{Pane: pane, Mail: "take", How: how})
	if err != nil || len(mails) == 0 {
		return "", false
	}
	if event == "Stop" {
		raw, _ := json.Marshal(map[string]string{"decision": "block", "reason": agent.MailReason(mails)})
		return string(raw) + "\n", true
	}
	return agent.MailReason(mails), false
}

func runHooks(args []string) error {
	// OpenCode 2 takes a plugin of its own, in two parts; "opencode" stays
	// the plugin for the 1.x line.
	const opencode2 = "opencode2"
	if len(args) == 0 || !(agent.KnownHarness(args[0]) || args[0] == opencode2) {
		return fmt.Errorf("hooks what? one of %s, %s", strings.Join(agent.Harnesses, ", "), opencode2)
	}
	harness := args[0]
	fs := flag.NewFlagSet("hooks "+harness, flag.ContinueOnError)
	dir := fs.String("dir", defaultDir("agent"), "agent directory to pass to notify")
	part := "server"
	if harness == opencode2 {
		fs.StringVar(&part, "part", part, "which file of the plugin: "+strings.Join(agent.OpenCode2Parts, " or "))
	}
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		exe = "muxway"
	}
	if harness == opencode2 {
		config, where, err := agent.OpenCode2Plugin(part, exe, *dir)
		if err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "Save as "+where+":")
		os.Stdout.Write(config)
		return nil
	}
	// The directory is spelled out: hooks run in the harness's environment,
	// which may resolve the default differently from this shell. OpenCode's
	// plugin and Antigravity's handlers pass the kind themselves, and
	// --from where they hand over a prompt.
	cmd := exe + " notify --from " + harness + " --dir " + *dir
	if agent.SelfKinded(harness) {
		cmd = exe + " notify --dir " + *dir
	}
	config, where, err := agent.HookConfig(harness, cmd)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Add to "+where+":")
	os.Stdout.Write(config)
	return nil
}

// runAsk puts a question with fixed answers on this pane and waits for
// the answer: exit 0 with it on stdout, 2 when the time ran out, 3 when
// the owner answered in the pane instead, 1 for anything else.
func runAsk(args []string) error {
	fs := flag.NewFlagSet("ask", flag.ContinueOnError)
	dir := fs.String("dir", defaultDir("agent"), "agent directory")
	pane := fs.String("pane", os.Getenv("TMUX_PANE"), "pane id, default $TMUX_PANE")
	text := fs.String("text", "", "the question, a short line")
	timeout := fs.Duration("timeout", 10*time.Minute, "how long to wait for an answer; 0 waits a day")
	var choices list
	fs.Var(&choices, "choice", "an answer to offer (repeat: 2 to 8, each 1 to 40 characters)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *pane == "" {
		return fmt.Errorf("not inside tmux and no --pane given")
	}
	if *text == "" {
		return fmt.Errorf("--text is required: the question")
	}
	if !wire.ValidChoices(choices) {
		return fmt.Errorf("--choice: %d to %d distinct answers of 1 to %d characters, without | or control characters", wire.MinChoices, wire.MaxChoices, wire.MaxChoiceLen)
	}
	if *timeout < 0 || *timeout > agent.MaxAskWait {
		return fmt.Errorf("--timeout: up to %s", agent.MaxAskWait)
	}
	if *timeout == 0 {
		*timeout = agent.MaxAskWait
	}
	answer, err := agent.Exchange(*dir, agent.NotifyRequest{Pane: *pane, Kind: wire.KindQuestion, Text: *text,
		Choices: choices, Ask: true, Timeout: int(timeout.Seconds())})
	if err != nil {
		switch err.Error() {
		case agent.AskTimeout:
			fmt.Fprintln(os.Stderr, "muxway ask: no answer in time")
			os.Exit(2)
		case agent.AskTyped, agent.AskReplaced:
			fmt.Fprintln(os.Stderr, "muxway ask: answered in the pane")
			os.Exit(3)
		}
		return err
	}
	fmt.Println(answer)
	return nil
}

var aliasName = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

func runExpose(cmd string, args []string) error {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	socket, name := tmuxFlags(fs)
	target := fs.String("t", "", "session, session:window or session:window.pane")
	write := fs.Bool("write", false, "allow typing, not only reading")
	deny := fs.Bool("deny", false, "hide this pane or window even inside an exposed session or window")
	alias := fs.String("name", "", "short alias for one pane")
	if err := fs.Parse(args); err != nil {
		return err
	}
	srv := tmux.Server{Socket: *socket, Name: *name}
	ctx := context.Background()
	switch cmd {
	case "exposed":
		panes, skipped, err := srv.List(ctx)
		if err != nil {
			return err
		}
		if skipped > 0 {
			fmt.Fprintf(os.Stderr, "warning: %d panes could not be read (a name containing %q?)\n", skipped, "|mxw|")
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ADDRESS\tMODE\tALIAS\tCOMMAND")
		for _, p := range panes {
			if p.Exposed() {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", p.Address(), p.Mode, p.Alias, p.Command)
			}
		}
		return tw.Flush()
	case "unexpose":
		if *target == "" {
			return fmt.Errorf("-t is required")
		}
		if tmux.Scope(*target) == "pane" {
			srv.SetAlias(ctx, *target, "")
		}
		return srv.Mark(ctx, *target, "")
	}
	if *target == "" {
		return fmt.Errorf("-t is required: the session, window or pane to expose")
	}
	mode := tmux.ModeRead
	switch {
	case *deny && *write:
		return fmt.Errorf("-deny and -write together make no sense")
	case *deny:
		mode = tmux.ModeDeny
	case *write:
		mode = tmux.ModeWrite
	}
	if *alias != "" && !aliasName.MatchString(*alias) {
		return fmt.Errorf("an alias is 1 to 32 of a-z, 0-9 and -")
	}
	if err := srv.Mark(ctx, *target, mode); err != nil {
		return err
	}
	if *alias != "" {
		if err := srv.SetAlias(ctx, *target, *alias); err != nil {
			return err
		}
	}
	fmt.Printf("%s: %s\n", *target, mode)
	return nil
}
