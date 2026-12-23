package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/notmarkopadjen/muxway/internal/agent"
	"github.com/notmarkopadjen/muxway/internal/wire"
)

const mailUsage = `muxway mail: the mail left for this pane, through the agent on this machine

mail [--wait] [--timeout D] [--all] [--peek] [--json]   print the unread mail, then it counts as read
mail reply ID TEXT                                       answer a mail to the pane it came from
mail --hook end|prompt|wake --pane %N                    for an AI CLI's plugin: the unread mail as one line of JSON

--wait blocks until a mail arrives (exit 2 when the time runs out), --all
prints read mail too, --peek prints without marking anything read. The
pane is $TMUX_PANE, or --pane. Nothing here is ever typed into a pane.

--hook is what the plugin "muxway hooks opencode2" prints runs: at the end
of a turn, with the owner's next prompt, and (wake) waiting for a mail to
an idle session, up to --timeout. It prints {"text":…,"description":…} or
nothing; wake exits 2 when the time runs out and 4 where the agent starts
no turn with a mail (no --mail-wake) or the pane's --mail-turns are spent.
`

// runMail reads or answers this pane's mail over the agent's socket; no
// token is needed, the pane is its own.
func runMail(args []string) error {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Print(mailUsage)
		return nil
	}
	if len(args) > 0 && args[0] == "reply" {
		return runMailReply(args[1:])
	}
	fs := flag.NewFlagSet("mail", flag.ContinueOnError)
	dir := fs.String("dir", defaultDir("agent"), "agent directory")
	pane := fs.String("pane", os.Getenv("TMUX_PANE"), "pane id, default $TMUX_PANE")
	wait := fs.Bool("wait", false, "block until a mail arrives")
	timeout := fs.Duration("timeout", 10*time.Minute, "with --wait, how long at most; 0 waits a day")
	all := fs.Bool("all", false, "print read mail too")
	peek := fs.Bool("peek", false, "print without marking anything read")
	asJSON := fs.Bool("json", false, "print the mail as JSON")
	hook := fs.String("hook", "", "for an AI CLI's plugin: end, prompt or wake")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *pane == "" {
		return errors.New("not inside tmux and no --pane given")
	}
	if *hook != "" && (*wait || *all || *peek || *asJSON) {
		return errors.New("--hook goes with --pane, --dir and --timeout only")
	}
	if *timeout < 0 || *timeout > agent.MaxAskWait {
		return fmt.Errorf("--timeout: up to %s", agent.MaxAskWait)
	}
	if *timeout == 0 {
		*timeout = agent.MaxAskWait
	}
	if *hook != "" {
		return runMailHook(*dir, *pane, *hook, *timeout)
	}
	req := agent.NotifyRequest{Pane: *pane, Mail: "take", How: "pull"}
	switch {
	case *wait:
		req.Mail, req.Timeout = "wait", int(timeout.Seconds())
	case *peek, *all:
		req.Mail = "list"
	}
	mails, err := agent.ExchangeMail(*dir, req)
	if err != nil {
		return err
	}
	if *peek && !*all {
		unread := mails[:0]
		for _, m := range mails {
			if m.ReadAt == 0 {
				unread = append(unread, m)
			}
		}
		mails = unread
	}
	if *wait && len(mails) == 0 {
		fmt.Fprintln(os.Stderr, "muxway mail: nothing came in time")
		os.Exit(2)
	}
	if *asJSON {
		if mails == nil {
			mails = []wire.Mail{}
		}
		return json.NewEncoder(os.Stdout).Encode(mails)
	}
	fmt.Print(agent.FormatMail(mails))
	return nil
}

// runMailHook hands a plugin the pane's unread mail as one line of JSON,
// the text for the model and the line the harness draws; nothing when
// there is none.
func runMailHook(dir, pane, moment string, timeout time.Duration) error {
	req := agent.NotifyRequest{Pane: pane, Mail: "take"}
	switch moment {
	case "end":
		req.How = agent.HowTurnEnd
	case "prompt":
		req.How = agent.HowPrompt
	case "wake":
		req.Mail, req.How, req.Timeout = "wait", agent.HowWake, int(timeout.Seconds())
		// The plugin holds the other end of this command's stdin, a
		// pipe or (from Node) a socket, open until it stops the wait or
		// is gone: then nobody would read the mail, so the wait ends
		// before it takes any. A terminal or /dev/null is no such end.
		if info, err := os.Stdin.Stat(); err == nil && info.Mode()&(os.ModeNamedPipe|os.ModeSocket) != 0 {
			go func() {
				io.Copy(io.Discard, os.Stdin)
				os.Exit(3)
			}()
		}
	default:
		return errors.New("--hook: end, prompt or wake")
	}
	mails, err := agent.ExchangeMail(dir, req)
	if err != nil {
		if e := err.Error(); e == agent.ErrWakeOff || e == agent.ErrHeld {
			fmt.Fprintln(os.Stderr, "muxway mail:", e)
			os.Exit(4)
		}
		return err
	}
	if len(mails) == 0 {
		if moment == "wake" {
			os.Exit(2)
		}
		return nil
	}
	text, description := agent.MailHandOver(mails, pane)
	return json.NewEncoder(os.Stdout).Encode(map[string]string{"text": text, "description": description})
}

func runMailReply(args []string) error {
	fs := flag.NewFlagSet("mail reply", flag.ContinueOnError)
	dir := fs.String("dir", defaultDir("agent"), "agent directory")
	pane := fs.String("pane", os.Getenv("TMUX_PANE"), "pane id, default $TMUX_PANE")
	hub := fs.String("hub", "", "the hub the mail came through, where two hubs gave the same number")
	var pos []string
	for i := 0; i < len(args); i++ {
		if len(args[i]) > 1 && args[i][0] == '-' {
			if err := fs.Parse(args[i:]); err != nil {
				return err
			}
			break
		}
		pos = append(pos, args[i])
	}
	if len(pos) != 2 {
		return errors.New("mail reply ID TEXT")
	}
	id, err := strconv.ParseUint(pos[0], 10, 64)
	if err != nil || id == 0 {
		return errors.New("mail reply: ID is the number on the mail's header line")
	}
	if !wire.ValidMail(pos[1]) {
		return fmt.Errorf("mail reply: 1 to %d characters, no control characters but newline and tab", wire.MaxMailChars)
	}
	if *pane == "" {
		return errors.New("not inside tmux and no --pane given")
	}
	_, err = agent.ExchangeMail(*dir, agent.NotifyRequest{Pane: *pane, Mail: "reply", MailID: id, Text: pos[1], Hub: *hub})
	if err != nil {
		switch err.Error() {
		case wire.ErrNoMail:
			return errors.New("mail reply: no such mail here, or the hub forgot it (a day)")
		case wire.ErrNoOrigin:
			return errors.New("mail reply: that mail came from no pane; its sender reads your screen")
		case wire.ErrReplied:
			return errors.New("mail reply: answered already")
		case agent.ErrTwoHubs:
			return errors.New("mail reply: two hubs gave a mail that number; name the one on its header line with --hub")
		case wire.ErrReplyToReply:
			return errors.New("mail reply: that was a reply, and a reply is one message back; to go on, mail the pane with a token (muxway client mail)")
		case wire.ErrReadOnly, wire.ErrNotExposed:
			return errors.New("mail reply: the sender's pane takes no mail any more")
		}
		return fmt.Errorf("mail reply: %w", err)
	}
	fmt.Println("replied")
	return nil
}
