import type { Host } from '../api/types';
import type { Agent } from './describe';

// What a new pane begins with. A host's agent names the AI CLIs it found
// installed, each by a word of a fixed list (docs/protocol/v1.md); a
// split may carry one of those words, and the agent types the CLI's
// command into the new pane. The list here is that fixed list, in its
// order, with the name a person reads, the mark it is drawn with and the
// key that chooses it in the empty tile. A word the client does not know
// is not offered: there would be nothing to draw.
export interface Starter {
  word: string;
  name: string;
  agent: Agent;
  key: string;
}

export const STARTERS: Starter[] = [
  { word: 'claude', name: 'Claude', agent: 'claude', key: 'c' },
  { word: 'codex', name: 'Codex', agent: 'codex', key: 'x' },
  { word: 'agy', name: 'Antigravity', agent: 'antigravity', key: 'a' },
  { word: 'gemini', name: 'Gemini', agent: 'gemini', key: 'g' },
  { word: 'copilot', name: 'Copilot', agent: 'copilot', key: 'p' },
  { word: 'opencode', name: 'OpenCode', agent: 'opencode', key: 'o' },
];

// The shell's own card has a key as the CLIs' have.
export const SHELL_KEY = 's';

// The card chosen last is the browser's to remember: one word, kept in
// its storage for the next empty tile, on any host. The empty word is
// the shell. Anything but a word of the list reads as the shell.
const KEY = 'mx-start';

export function lastStarter(): string {
  try {
    const v = localStorage.getItem(KEY) ?? '';
    return STARTERS.some((s) => s.word === v) ? v : '';
  } catch {
    return '';
  }
}

export function noteStarter(word: string) {
  try {
    if (STARTERS.some((s) => s.word === word)) localStorage.setItem(KEY, word);
    else localStorage.removeItem(KEY);
  } catch {
    // a browser without storage chooses again each time
  }
}

// startersOf is what the empty tile offers on a host: every starter of
// the list, each with whether the host has it. Nothing at all for a host
// whose agent begins a pane with a shell only.
export function startersOf(host: Host | undefined): (Starter & { on: boolean })[] | undefined {
  if (!host?.start) return undefined;
  const have = new Set(host.starters ?? []);
  return STARTERS.map((s) => ({ ...s, on: have.has(s.word) }));
}
