# Preview: a file a pane printed the path of, shown over the page

A pane is full of paths: `docs/plans/2026-10-26-fit-keeps-still.md`,
`~/notes/todo.txt`, `/var/log/app.log`, the CSV an agent just wrote. On
a host whose owner named **preview roots**, such a path printed in a
writable pane is a link: a click opens a window over the page with the
file, text as the text it is, an image as itself, a PDF in a frame, and
a `⤓` that downloads it. The window is the one inbox files open in (see
[attachments](attachments.md)), download included.

## Using it

On the host, once, naming the directories writers may read under:

```sh
muxway agent run --preview ~/work --preview ~/notes
muxway agent run --preview ~/work --preview-hidden   # .github, .vscode and such too
```

In the browser, on a writable pane of that host, a run of text that
looks like a path, with a slash in it or from `~`, and ends in a type
the host serves: any extension but a secret's (`.pem`, `.key`, `.env`,
…), or a name it shows without one (`Makefile`, `Dockerfile`,
`LICENSE`); the types shown are in [the
protocol](../protocol/v1.md#get-v1panesaddresspreviewpath), every
source, script, markup, data, config and template type a project holds,
images and PDF, and anything else under a root is a download,
is underlined. A click opens the window: the bar has
the path, the size, for a text its line count, `⤓` and `×`; `Escape`,
`×` or a click outside closes it. A relative path is taken from the
directory the pane's shell is in, `~` from the agent's home. A relative
path with no such file there is looked for where the pane's repository
has it: up the tree to the repository's top (a shell in `web/` printing
`docs/a.md`), then in the repository's other worktrees (a coding agent
working in a worktree prints paths relative to it while its pane's
shell never left the main checkout; the owner met this daily). The
newest copy wins among worktrees. A file found that way opens like any
other, and the bar names it after the printed path, dim, `found
/home/alice/src/feature/docs/a.md`, so the reader sees which tree
answered. What the host will not serve, a path outside the roots, a hidden file on an
agent without `--preview-hidden`, a secret, a missing file, says so in
one sentence, naming those four reasons, since the host gives one code
for all of them (the owner, who reads it most, adds a root or the flag;
the log on the host says which it was).

A Markdown file opens **rendered**: headings, lists, quotes, tables,
rules, emphasis, inline code, fenced code with its colours, web links
and the host's file paths as links; `plain` in the bar shows the source
instead, and the choice is remembered by the browser for every Markdown
file. The rendering builds elements from the parsed text and never from
HTML, so a tag or a script in a file is shown as the text it is. Code
files show with their colours, the one place a second hue carries
meaning (the owner's decision of 2026-10-30): comments dim and italic,
strings, numbers, keywords (bold too) and names (keys, tags, `$vars`)
each in a hue of its own per theme, punctuation dim, every run glowing
in its colour under the screen's scanlines and vignette. A small
scanner per language classifies the runs (JSON, YAML, TOML, INI,
JavaScript, TypeScript, C#, Go, Python, Ruby, PHP, Lua, Perl, R, Julia,
Swift, Dart, Scala, Groovy, Haskell, Elixir, Erlang, OCaml and F#,
Visual Basic, PowerShell, batch, Rust, Java, Kotlin, C and C++, Zig,
Nim, D, the Lisps, TeX, Fortran, assembly, shell, make, Dockerfile,
CMake, SQL, protobuf, GraphQL, HCL, Nix, `.http`, HTML, XML and the
templates, CSS); a language it does not know is shown plain. A `.diff`
or `.patch` opens in the diff view of [changes](changes.md): added rows
in the ok colour, removed rows dim and struck. A type with no preview,
an archive or an office file, says `no preview for this type; ⤓
downloads it`.

![a plan rendered over the pane](images/web-preview-rendered.png)
![code with its colours](images/web-preview-code.png) A click on the link
is not a click on the pane, mouse mode or not. On a host without roots
nothing is underlined but inbox paths and web addresses. Text beyond
1 MiB is left to the download.

![a plan previewed over the pane](images/web-preview.png)

## How it works

```mermaid
sequenceDiagram
    participant P as Person
    participant C as Client
    participant H as Hub
    participant A as Agent
    P->>C: click docs/plans/a.md in a pane
    C->>H: GET /v1/panes/{address}/preview?path=docs/plans/a.md
    H->>H: write grant? writable pane? path sane? two a second?
    H->>A: read-path {pane, path}
    A->>A: roots? pane's cwd + path, symlinks followed, under a root? no dot component? regular, ≤ 8 MiB, a shown type by extension or name?
    A->>A: a relative path missed: the same from each directory up to the repository's top, then from its other worktrees (git's metadata, no git process), newest copy wins
    A-->>H: {type, data, path when found elsewhere} or no_file
    H-->>C: 200 the file, nosniff, no-store, Muxway-File when found elsewhere, or 404
    C->>P: window: preview, size, ⤓ download, the file found when not the pane's own
```

```mermaid
flowchart TD
    P[path as printed] --> K{absolute or from home?}
    K -- yes --> R[resolve as a typed path]
    K -- no --> C[pane directory plus path]
    C --> C1{served?}
    C1 -- yes --> R
    C1 -- no --> U[each ancestor up to the git top plus path]
    U --> U1{first served?}
    U1 -- yes --> F[answer, path set]
    U1 -- no --> W[each other worktree of the repository plus path]
    W --> W1{any served?}
    W1 -- newest --> F
    W1 -- none --> N[no_file]
```

Protocol: [`GET /v1/panes/{address}/preview`](../protocol/v1.md) and the
agent op `read-path`; `"preview": true` in the hosts listing says a host
has roots.

## Security considerations

This takes the rule that nothing is exposed unless the owner marked it
from panes to files, by the owner's explicit decision (2026-10-26):

- **Off** without `--preview`; the roots are named at start and printed
  in the agent's log, and nothing outside them is ever read. The hub
  cannot add a root.
- **The write grant** is required, and a writable pane. A writer can
  already read any such file by typing `cat` into the shell, so the
  roots add convenience, not reach; a reader gains nothing.
- **Being told a directory opens nothing.** A writer hears the pane's
  directory outside the roots too; every read still resolves under
  them, so knowing the path adds no reach, and a reader, a share's
  observer and a reader's text listing are told no directory at all.
- **The agent reads with its own rights.** Where it runs with more rights
  than the pane's shell, a root is chosen with that in mind.
- **Resolution, not text.** The path is resolved from the pane's
  directory with every symlink followed, on it and on the roots, and the
  result must lie under a root; `..` and absolute paths are fine because
  the check is on the result. Any component starting with a dot below
  the root is refused unless the agent runs with `--preview-hidden`,
  and even then `.git`, `.ssh`, `.config`, `.aws`, `.kube`, `.docker`,
  `.gnupg` and such are never entered; a secret by name (`.env`,
  `.netrc`, `credentials`, `id_rsa`, a `.pem`, a `.key`, …) is never
  served from anywhere. Every text type, scripts and markup included,
  is served as plain text with `nosniff`, so HTML, SVG or a Razor page
  never render as a page, and the browser shows the file from a blob of
  its own (the policy allows `img-src blob:` and `frame-src blob:`).
  Anything else under a root, an archive, an executable, a database, is
  `application/octet-stream`, shown only as its download: under a root
  nothing is out of reach but a secret, by the owner's decision of
  2026-10-30 ("when it's unable to preview, should be able to download
  at least"), since a writer can read it through the shell anyway.
- **One refusal** (`404 not_found`) for everything the host will not
  serve, so the endpoint cannot be used to map the host. Two a second
  per principal.
- **The repository lookup reads nothing new.** Every candidate, an
  ancestor's or a worktree's, goes through the same checks as a path
  typed in full, and a writer of the pane can already read any of them
  through the shell. What is new is where the agent looks: it reads
  `.git`, `.git/worktrees/*/gitdir` and a worktree's one-line `.git`
  file as metadata, never as served content; `.git` stays a denied
  directory and asking for a `gitdir` by name stays `not_found`. The
  metadata is read with the agent's rights, so a repository under a
  root could point at a worktree anywhere on the host: that worktree is
  a base only, and a file under it is served only when it lies under a
  root itself, so a forged `gitdir` line reaches nothing the owner did
  not name. Bounds: 64 worktrees, 4 KiB per `gitdir` file, the walk up
  ends at the first `.git` or at the file system's root; no git
  process. The header names a file only with its bytes, so it says
  nothing the caller could not then read. The agent's audit line gains
  `found=ancestor` or `found=worktree` when the lookup hit.
- **Audit** on hub and agent: who, pane, the path as asked and as
  resolved, the size, the result. Never the content.
- **Rendering** is the only surface in the browser: the Markdown
  renderer emits elements from its own parse, never raw HTML, and the
  only links it makes are web addresses and the host's paths under the
  rules above, with `rel="noopener noreferrer"`; the code scanner only
  classifies runs of text. Scripts among the previewed types are read
  and shown, never run.

**Listing.** With roots, the agent also lists directories under them for
a writer of a shell pane, names and kinds only, under the same rules
and the same limit, so the names a pane prints can be links (see [shell
helper](shell-helper.md)).

**The roots govern reading, not the pane listing.** The listing gives
a pane's directory (`cwd`) to its writers wherever it lies, inside the
roots or not, with or without `--preview`: it tells a writer where
their own shell stands, which `pwd` would, and it is what a pane's
[colour](colours.md) and group key on. It reads nothing. A preview of
a file in a directory outside the roots, the listing of that directory
and a split that names it are refused exactly as before; the roots
alone decide what a client may read (#481).
