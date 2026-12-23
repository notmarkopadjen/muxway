package agent

import (
	"encoding/json"
	"fmt"
	"strings"
)

// OpenCode 2 runs its plugins in two places. The server part runs in
// OpenCode's server, which is one background service for every terminal
// of the user: its $TMUX_PANE is the first terminal's and says nothing
// about the pane a prompt was typed in. The TUI part runs in each
// terminal, in the pane. So the plugin muxway prints for OpenCode 2 is
// two files in one directory: the TUI part sends the notifications,
// from the events of the session its terminal shows, and tells the
// server part which pane that session is in; the server part asks for a
// brief answer's sentence, for that pane, and adds it to the request to
// the model, never to the prompt. The server part also hands the pane's
// mail to its session, as a message nobody typed: at the end of a turn,
// with the owner's next prompt, and, where the agent's owner turned that
// on, when a mail arrives while the session is idle.

// OpenCode2Parts are the parts of the plugin, in the order they are
// printed; the first is the default.
var OpenCode2Parts = []string{"server", "tui"}

// OpenCode2Plugin is one part of the plugin for OpenCode 2 and where it
// goes. exe and dir are the muxway binary and the agent directory the
// part runs notify with: as an argument list, through no shell.
func OpenCode2Plugin(part, exe, dir string) (config []byte, where string, err error) {
	var src string
	switch part {
	case "server":
		src, where = opencode2Server, "~/.config/opencode/plugins/muxway/index.ts"
	case "tui":
		src, where = opencode2TUI, "~/.config/opencode/plugins/muxway/tui.ts"
	default:
		return nil, "", fmt.Errorf("unknown part %q; one of %s", part, strings.Join(OpenCode2Parts, ", "))
	}
	quote := func(s string) string {
		raw, _ := json.Marshal(s)
		return string(raw)
	}
	src = strings.NewReplacer("__MUXWAY__", quote(exe), "__DIR__", quote(dir)).Replace(src)
	return []byte(src), where, nil
}

// What both parts share: the command, and the one method the TUI part
// calls on the server part.
const opencode2Shared = `import { spawn } from "node:child_process";
import { hostname } from "node:os";
import { Rpc } from "@opencode/plugin/rpc";

const MUXWAY = __MUXWAY__;
const DIR = __DIR__;
const PANE = /^%[0-9]{1,9}$/;
const SESSION = /^ses_[A-Za-z0-9]{8,64}$/;
const text = { type: "string", maxLength: 256 };
const Here = Rpc.define({
  id: "muxway",
  methods: {
    here: {
      input: {
        type: "object",
        properties: { sessionID: text, pane: text, machine: text },
        required: ["sessionID", "pane", "machine"],
        additionalProperties: false,
      },
      output: { type: "object", additionalProperties: false },
    },
    away: {
      input: {
        type: "object",
        properties: { pane: text, machine: text },
        required: ["pane", "machine"],
        additionalProperties: false,
      },
      output: { type: "object", additionalProperties: false },
    },
  },
  events: {},
});
`

const opencode2Server = `// muxway: a brief answer's hint and the pane's mail for OpenCode 2. This
// part runs in OpenCode's server. Printed by "muxway hooks opencode2" for
// ~/.config/opencode/plugins/muxway/index.ts; the part beside it, tui.ts
// ("muxway hooks opencode2 --part tui"), says which pane a session is in.
` + opencode2Shared + `
const PANES = 64; // sessions whose pane is remembered
const NOTED = 64; // prompts waiting for their first model request
const PROMPT_MAX = 64 << 10; // a longer prompt has no hint to get
const HINT_MAX = 512;
const WAIT = 500; // ms a first prompt waits for its terminal to say where it is
const ASK = 2000; // ms muxway notify has, and muxway mail at a hook
const FRESH = 90_000; // ms a terminal's word on what it shows holds; it says it every 30 s
const MAIL_OUT = 2 << 20; // bytes muxway mail may print: 50 mails of 4000 characters, escaped
const LINE_MAX = 200; // characters of the line OpenCode draws for a mail
const AGAIN = 30_000; // ms before a waiter that failed is started again

// One state for the server, however many times the plugin is loaded in
// it (once per location). In memory only.
const state = (globalThis[Symbol.for("muxway.opencode2")] ??= {
  panes: new Map(), // session -> pane
  noted: new Map(), // message -> the prompt's text, until it is asked about
  hinted: new Map(), // session -> { id: message, hint }
  shown: new Map(), // pane -> { sessionID, at }: what its terminal shows, and when it said so
  prompted: new Set(), // sessions whose owner prompted since their last step
  rest: new Set(), // sessions whose last turn succeeded: a mail may start the next
  waiters: new Map(), // pane -> the muxway mail that waits for it
  quiet: new Set(), // panes the agent starts no turn for, until a prompt
  ctxs: new Map(), // session -> the plugin context its hooks ran in
  nowhere: new Map(), // session -> when its prompt last waited in vain for a pane
  stepped: false, // this OpenCode runs the step hook, so a prompt is told to the agent
});
const keep = (map, key, value, most) => {
  map.delete(key);
  map.set(key, value);
  while (map.size > most) map.delete(map.keys().next().value);
};
const sleep = (ms) => new Promise((done) => setTimeout(done, ms));

// The sentence muxway notify prints when the prompt was sent to that
// pane with the wish, else "". The prompt goes on stdin, in no argument.
const clean = (out) => {
  const t = out.trim();
  return t && Buffer.byteLength(t) <= HINT_MAX && !/[\u0000-\u001f\u007f]/.test(t) ? t : "";
};
const ask = (pane, prompt) =>
  new Promise((resolve) => {
    let out = "";
    let over = false;
    let timer;
    const end = (hint) => {
      if (over) return;
      over = true;
      clearTimeout(timer);
      resolve(hint);
    };
    try {
      const child = spawn(MUXWAY, ["notify", "--dir", DIR, "--from", "opencode", "--pane", pane], {
        stdio: ["pipe", "pipe", "ignore"],
      });
      timer = setTimeout(() => {
        child.kill("SIGKILL");
        end("");
      }, ASK);
      child.on("error", () => end(""));
      child.on("close", (code) => end(code === 0 ? clean(out) : ""));
      child.stdout.on("data", (chunk) => {
        if (out.length <= 4 * HINT_MAX) out += chunk;
      });
      child.stdin.on("error", () => {});
      child.stdin.end(JSON.stringify({ prompt }));
    } catch {
      end("");
    }
  });

// Mail. muxway mail --hook prints the pane's unread mail as one line of
// JSON, the text for the model and the line OpenCode draws for it, and
// marks it read; this part writes no word of either and hands them to
// the session as a message nobody typed. Nothing is typed into a pane
// and no prompt is edited.
const letter = (out) => {
  try {
    const v = JSON.parse(out);
    if (v && typeof v === "object" && !Array.isArray(v) &&
        typeof v.text === "string" && v.text && typeof v.description === "string" && v.description &&
        v.description.length <= LINE_MAX && !/[\u0000-\u001f\u007f-\u009f]/.test(v.description))
      return { text: v.text, description: v.description };
  } catch {
    // no JSON is no mail
  }
  return null;
};
// One muxway mail --hook: its exit code and the mail it printed. With ms
// it is ended after that long; without, it waits (wake) and its stdin
// stays open for as long as this server lives, so it ends with it.
const mail = (pane, moment, ms, started) =>
  new Promise((resolve) => {
    let out = "";
    let over = false;
    let timer;
    const end = (code) => {
      if (over) return;
      over = true;
      clearTimeout(timer);
      resolve({ code, mail: code === 0 && out.length <= MAIL_OUT ? letter(out) : null });
    };
    try {
      const args = ["mail", "--dir", DIR, "--pane", pane, "--hook", moment];
      if (!ms) args.push("--timeout", "1h");
      const child = spawn(MUXWAY, args, { stdio: [ms ? "ignore" : "pipe", "pipe", "ignore"] });
      if (ms)
        timer = setTimeout(() => {
          child.kill("SIGKILL");
          end(-1);
        }, ms);
      else child.stdin.on("error", () => {});
      child.on("error", () => end(-1));
      child.on("close", (code) => end(code ?? -1));
      child.stdout.on("data", (chunk) => {
        if (out.length <= MAIL_OUT) out += chunk;
      });
      if (started) started(child);
    } catch {
      end(-1);
    }
  });
const fresh = (pane) => {
  const s = state.shown.get(pane);
  return s && Date.now() - s.at < FRESH ? s.sessionID : "";
};
const panesOf = (sessionID) => [...state.shown.keys()].filter((pane) => fresh(pane) === sessionID);
const hand = (ctx, sessionID, got) =>
  (state.ctxs.get(sessionID) ?? ctx).session.synthetic({ sessionID, text: got.text, description: got.description });
// A mail may start a turn in the session a pane shows only after a turn
// that succeeded there, while the pane's terminal still says it shows
// it, and not where the agent said no since the last prompt.
const may = (pane, sessionID) =>
  state.stepped && fresh(pane) === sessionID && state.rest.has(sessionID) && !state.quiet.has(pane);
const stop = (pane) => {
  const w = state.waiters.get(pane);
  if (!w) return;
  state.waiters.delete(pane);
  w.stopped = true;
  try {
    // Its stdin closes first: a muxway behind a wrapper of the owner's
    // is not this child, and ends when the pipe it inherited does.
    w.child?.stdin?.destroy();
    w.child?.kill("SIGKILL");
  } catch {
    // gone already
  }
};
const stopAll = (sessionID) => {
  for (const [pane, w] of state.waiters) if (w.sessionID === sessionID) stop(pane);
};
const wait = (ctx, pane, sessionID) => {
  if (state.waiters.has(pane) || !may(pane, sessionID)) return;
  const w = { sessionID, child: null, stopped: false };
  state.waiters.set(pane, w);
  mail(pane, "wake", 0, (child) => (w.child = child)).then(async (got) => {
    if (state.waiters.get(pane) === w) state.waiters.delete(pane);
    if (got.mail) {
      // Taken is taken: a mail printed in the instant the waiter was
      // stopped still goes to the session, whose inbox takes it in any
      // state and never lets it answer a prompt.
      try {
        await hand(ctx, fresh(pane) || sessionID, got.mail);
      } catch {
        // a session that is gone has no reader
      }
      return;
    }
    if (w.stopped) return;
    if (got.code === 4) state.quiet.add(pane); // no wake here, or the budget is spent
    else if (got.code === 2) wait(ctx, pane, sessionID); // an hour with no mail
    else setTimeout(() => wait(ctx, pane, sessionID), AGAIN).unref?.();
  });
};
process.once("exit", () => {
  for (const pane of [...state.waiters.keys()]) stop(pane);
});

export default {
  id: "muxway",
  async setup(ctx) {
    // Where a session is shown: taken from a terminal on this machine only.
    await ctx.rpc.register(Here, {
      here: async (input) => {
        const { sessionID, pane, machine } = input ?? {};
        if (typeof sessionID === "string" && SESSION.test(sessionID) &&
            typeof pane === "string" && PANE.test(pane) && machine === hostname()) {
          keep(state.panes, sessionID, pane, PANES);
          if (state.shown.get(pane)?.sessionID !== sessionID) stop(pane);
          keep(state.shown, pane, { sessionID, at: Date.now() }, PANES);
          wait(ctx, pane, sessionID);
        }
        return {};
      },
      away: async (input) => {
        const { pane, machine } = input ?? {};
        if (typeof pane === "string" && PANE.test(pane) && machine === hostname()) {
          stop(pane);
          state.shown.delete(pane);
        }
        return {};
      },
    });
    // The pane's mail: two hooks and a waiter, on an OpenCode that has
    // both hooks (2.6). On one that has not, nothing is handed over,
    // since without the step hook the agent would never hear that its
    // owner prompted, and this part does what it did.
    try {
      // A turn ends: unread mail goes on in the same execution.
      await ctx.session.hook("experimental.idle", async (event) => {
        try {
          const id = event?.sessionID;
          if (!state.stepped || typeof id !== "string" || !SESSION.test(id)) return;
          keep(state.ctxs, id, ctx, PANES);
          for (const pane of panesOf(id)) {
            const got = await mail(pane, "end", ASK);
            if (got.mail) await hand(ctx, id, got.mail);
          }
        } catch {
          // a turn is never held up by mail
        }
      });
      // The owner's next prompt carries the unread mail, beside it; and
      // the agent hears that its owner was here.
      await ctx.session.hook("experimental.step", async (event) => {
        try {
          state.stepped = true;
          const id = event?.sessionID;
          if (typeof id !== "string" || !SESSION.test(id) || !state.prompted.delete(id)) return;
          keep(state.ctxs, id, ctx, PANES);
          for (let waited = 0; !panesOf(id).length && waited < WAIT; waited += 50) await sleep(50);
          // A session no pane shows waited for one here: not again for its hint.
          if (!panesOf(id).length) keep(state.nowhere, id, Date.now(), PANES);
          for (const pane of panesOf(id)) {
            state.quiet.delete(pane);
            const got = await mail(pane, "prompt", ASK);
            if (got.mail && Array.isArray(event.messages)) event.messages.push(got.mail);
          }
        } catch {
          // a prompt is never held up by mail
        }
      });
      // A turn that succeeded leaves a session a mail may wake; one that
      // was interrupted or failed does not, until its owner prompts.
      const turns = ["session.execution.started", "session.execution.succeeded",
        "session.execution.interrupted", "session.execution.failed"];
      void (async () => {
        try {
          for await (const event of ctx.event.subscribe({ types: turns })) {
            const id = event?.data?.sessionID;
            if (typeof id !== "string" || !SESSION.test(id)) continue;
            if (event.type === "session.execution.succeeded") {
              state.rest.delete(id);
              state.rest.add(id);
              while (state.rest.size > PANES) state.rest.delete(state.rest.values().next().value);
              for (const pane of panesOf(id)) wait(ctx, pane, id);
            } else if (turns.includes(event.type)) {
              state.rest.delete(id);
              stopAll(id);
            }
          }
        } catch {
          // no events, no waiter
        }
      })();
      // A terminal that fell silent shows nothing any more.
      setInterval(() => {
        for (const [pane, w] of state.waiters) if (!may(pane, w.sessionID)) stop(pane);
      }, 5000).unref?.();
    } catch {
      // an OpenCode before these hooks
    }
    // The prompt is noted and never edited: what the person wrote stays
    // what the person wrote.
    await ctx.session.hook("prompt", (event) => {
      if (typeof event?.sessionID === "string" && SESSION.test(event.sessionID)) {
        state.prompted.delete(event.sessionID);
        state.prompted.add(event.sessionID);
        while (state.prompted.size > PANES) state.prompted.delete(state.prompted.values().next().value);
      }
      const prompt = event?.prompt?.text;
      if (typeof event?.messageID !== "string" || typeof prompt !== "string") return;
      if (!prompt.trim() || prompt.length > PROMPT_MAX) return;
      keep(state.noted, event.messageID, prompt, NOTED);
    });
    // Before each model request of the agent loop: the turn's prompt is
    // asked about once, and its sentence goes into this request beside
    // the prompt, for every request of the turn. Nothing of it is stored.
    await ctx.session.hook("context", async (event) => {
      try {
        const users = event.messages.filter((m) => m.role === "user");
        const last = users[users.length - 1];
        if (!last) return;
        const prompt = state.noted.get(last.id);
        if (prompt !== undefined) {
          state.noted.delete(last.id);
          let pane = state.panes.get(event.sessionID);
          const waitedAlready = Date.now() - (state.nowhere.get(event.sessionID) ?? 0) < 2 * WAIT;
          for (let waited = 0; !pane && !waitedAlready && waited < WAIT; waited += 50) {
            await sleep(50);
            pane = state.panes.get(event.sessionID);
          }
          const hint = pane ? await ask(pane, prompt) : "";
          if (hint) keep(state.hinted, event.sessionID, { id: last.id, hint }, PANES);
        }
        const hinted = state.hinted.get(event.sessionID);
        if (hinted && hinted.id === last.id && Array.isArray(last.content))
          last.content.push({ type: "text", text: hinted.hint });
      } catch {
        // a prompt is never held up by its hint
      }
    });
  },
};
`

const opencode2TUI = `// muxway: tell the hub what OpenCode 2 in this pane is up to. This part
// runs in the terminal, where $TMUX_PANE names the pane. Printed by
// "muxway hooks opencode2 --part tui" for
// ~/.config/opencode/plugins/muxway/tui.ts, beside index.ts.
` + opencode2Shared + `
const SEEN = 256; // event ids remembered, so that none is told twice
const TELL = 30_000; // ms after which the server part is told again

// One notification after another, each with two seconds: the kind and a
// constant text, never anything an event carries.
let line = Promise.resolve();
const notify = (kind, words = "") => {
  line = line.then(
    () =>
      new Promise((done) => {
        let timer;
        const end = () => {
          clearTimeout(timer);
          done();
        };
        try {
          const child = spawn(MUXWAY, ["notify", "--dir", DIR, "--kind", kind, "--text", words], {
            stdio: "ignore",
          });
          timer = setTimeout(() => {
            child.kill("SIGKILL");
            end();
          }, 2000);
          child.on("error", end);
          child.on("close", end);
        } catch {
          end();
        }
      }),
  );
};

export default {
  id: "muxway.tui",
  setup(context) {
    const pane = process.env.TMUX_PANE ?? "";
    if (!PANE.test(pane)) return; // not in tmux: nobody to tell
    const shown = () => {
      const route = context.ui.router.current();
      return route?.type === "session" && SESSION.test(route.sessionID ?? "") ? route.sessionID : "";
    };
    const root = (id) => {
      try {
        return context.data.session.root(id) ?? id;
      } catch {
        return id;
      }
    };
    // The session shown here, or one it started: a subagent asks in its
    // parent's pane.
    const mine = (id, family = false) => {
      const here = shown();
      if (!here || typeof id !== "string") return false;
      return id === here || (family && root(id) === root(here));
    };
    // The server part hears where the session is shown, again when it
    // changes and now and then, since the server keeps that in memory;
    // and that none is shown here any more, so that no mail starts a
    // turn for a terminal that left.
    let told = "";
    let at = 0;
    const away = () => {
      if (!told) return;
      told = "";
      at = 0;
      Promise.resolve()
        .then(() => context.client.rpc(Here).away({ pane, machine: hostname() }))
        .catch(() => {});
    };
    const tell = () => {
      const sessionID = shown();
      if (!sessionID) return away(); // another screen: no session is shown here
      if (sessionID === told && Date.now() - at < TELL) return;
      const was = told;
      told = sessionID;
      at = Date.now();
      Promise.resolve()
        .then(() => context.client.rpc(Here).here({ sessionID, pane, machine: hostname() }))
        .catch(() => {
          if (told === sessionID) told = was === sessionID ? "" : was;
          at = 0;
        });
    };
    const seen = new Set();
    const running = new Set();
    const stop = context.data.listen(({ details }) => {
      try {
        tell();
        const id = details?.id;
        if (typeof id === "string") {
          if (seen.has(id)) return;
          seen.add(id);
          if (seen.size > SEEN) seen.delete(seen.values().next().value);
        }
        const data = details?.data ?? {};
        switch (details?.type) {
          case "server.connected":
            told = "";
            break;
          case "session.execution.started":
            running.add(data.sessionID);
            if (mine(data.sessionID)) notify("working");
            break;
          case "session.execution.succeeded":
            running.delete(data.sessionID);
            if (mine(data.sessionID)) notify("done");
            break;
          case "session.execution.interrupted":
          case "session.execution.failed":
            running.delete(data.sessionID);
            if (mine(data.sessionID)) notify("idle");
            break;
          case "permission.asked":
            if (mine(data.sessionID, true)) notify("permission", "OpenCode asks for a permission");
            break;
          case "form.created":
            if (data.form?.metadata?.kind === "question" && mine(data.form?.sessionID, true))
              notify("question", "OpenCode asks a question");
            break;
          case "permission.replied":
          case "form.replied":
          case "form.cancelled":
            if (mine(data.sessionID, true) && running.has(shown())) notify("working");
            break;
        }
      } catch {
        // an event the plugin cannot read is no event
      }
    });
    const timer = setInterval(tell, 250);
    tell();
    return () => {
      stop();
      clearInterval(timer);
      away();
    };
  },
};
`
