# AYCA — All Your Context Are Belong To Us

*Know what your agents know.*

AYCA is a local-first terminal explorer for the context that AI coding agents
read: instruction files and their `@imports`, auto memory, rules, skills,
subagents, commands, output styles, hooks, MCP servers and the context that
exists only at runtime. It covers **Claude Code**, **Codex** and **Cursor**,
at project, parent-directory, user-global and system-wide (managed policy)
level.

It is built for learning how your agents work: **explore → read → understand
→ improve.** Open AYCA in a project and you can

- see how the selected agent's context is organised (global, project, nested,
  plugins, hooks, MCP, runtime),
- open a skill like a folder, read its `SKILL.md`, follow its links to
  reference docs and scripts, and come back to where you were,
- ask *what is this, where does it come from, how is it discovered and when
  does it load?* for any item,
- pick a working directory and see which context applies from there, and why,
- see the physical files behind it all, including symlinks shared between
  agents.

```
AYCA — All Your Context Are Belong To Us  Know what your agents know.
Agent: Claude Code (a)  ·  View: Hierarchy (1-4)  ·  Working dir: . (project root) (d)
╭──────────────────────────────────────╮╭──────────────────────────────────────────────────────────╮
│▼ Global context (~/.claude) (6)      ││Global context (~/.claude) › Skills › frontend-design     │
│  ▼ Instructions (1)                  ││[ ] links (6)                                             │
│    └─ ▸ ~/.claude/CLAUDE.md          ││Path     ~/.claude/skills/frontend-design/SKILL.md        │
│  ▼ Rules (1)                         ││File     644 B · ~161 tokens (est.) · rendered view       │
│    └─ ▸ ~/.claude/rules/             ││──────────────────────────────────────────────────────────│
│  ▼ Skills (2)                        ││                                                          │
│    ├─ ▸ frontend-design              ││  Frontmatter                                             │
│    └─ ▸ pdf ⇆1                       ││                                                          │
│  ▼ Subagents (1)                     ││  • name: frontend-design                                 │
│    └─ ▸ ~/.claude/agents/            ││  • description: Build distinctive, production-grade      │
│  ▼ Commands (1)                      ││  frontend interfaces. Use when asked to design or        │
│    └─ ▸ ~/.claude/commands/          ││  restyle web pages and components.                       │
│▼ Project context (4)                 ││  • allowed-tools: Read, Write, Bash                      │
│  ▼ Instructions (2)                  ││                                                          │
│    ├─ ▸ CLAUDE.md                    ││  --------                                                │
│    └─ • CLAUDE.local.md              ││                                                          │
│  ▼ Rules (1)                         ││   Frontend design                                        │
│    └─ ▸ .claude/rules/               ││                                                          │
│  ▼ Skills (1)                        ││  Pick a clear aesthetic direction before writing any     │
│    └─ ▸ deploy                       ││  code.                                                   │
│▼ Parent directories (1)              ││                                                          │
╰──────────────────────────────────────╯╰──────────────────────────────────────────────────────────╯
╭──────────────────────────────────────────────────────────────────────────────────────────────────╮
│What     Skill · global · A skill: a folder with a SKILL.md and optional supporting files that te…│
│From     ~/.claude/skills/frontend-design                                                         │
│Loads    Claude Code: Listed (name + description) — Name and description listed at startup; SKILL…│
│Related  5 supporting files: assets/template.json, references/accessibility.md, references/patter…│
╰──────────────────────────────────────────────────────────────────────────────────────────────────╯
↑↓ move  ←→ fold  enter read  1-4 view  a agent  d dir  e explain  / filter  ? help  q quit
```

AYCA is **read-only**. It never modifies, creates or deletes files, never runs
agents, hooks, scripts or MCP servers, and makes no network calls. Its
explanations come from built-in, per-agent rules, not from an LLM.

## Install

### Download a prebuilt binary

On macOS and Linux:

```sh
curl -fsSL https://ayca.roelnuyts.com/install.sh | sh
```

This downloads the right archive for your system, checks its SHA-256 and
installs `ayca` to `~/.local/bin` (override with `AYCA_INSTALL_DIR`). It never
uses `sudo`. Or download an archive yourself:

| System | Archive |
| --- | --- |
| macOS, Apple silicon | [ayca_darwin_arm64.tar.gz](https://github.com/R037/ayca/releases/latest/download/ayca_darwin_arm64.tar.gz) |
| macOS, Intel | [ayca_darwin_amd64.tar.gz](https://github.com/R037/ayca/releases/latest/download/ayca_darwin_amd64.tar.gz) |
| Linux, x86-64 | [ayca_linux_amd64.tar.gz](https://github.com/R037/ayca/releases/latest/download/ayca_linux_amd64.tar.gz) |
| Linux, ARM64 | [ayca_linux_arm64.tar.gz](https://github.com/R037/ayca/releases/latest/download/ayca_linux_arm64.tar.gz) |
| Windows, x64 | [ayca_windows_amd64.zip](https://github.com/R037/ayca/releases/latest/download/ayca_windows_amd64.zip) |
| Windows, ARM64 | [ayca_windows_arm64.zip](https://github.com/R037/ayca/releases/latest/download/ayca_windows_arm64.zip) |

Verify an archive against
[checksums.txt](https://github.com/R037/ayca/releases/latest/download/checksums.txt)
(`sha256sum -c --ignore-missing checksums.txt`).

On Windows, download the zip and extract `ayca.exe` into a folder on your
`PATH`. For example, in PowerShell:

```powershell
Invoke-WebRequest https://github.com/R037/ayca/releases/latest/download/ayca_windows_amd64.zip -OutFile ayca.zip
Expand-Archive ayca.zip -DestinationPath "$env:LOCALAPPDATA\Programs\ayca"
[Environment]::SetEnvironmentVariable("Path", $env:Path + ";$env:LOCALAPPDATA\Programs\ayca", "User")
```

The last line adds the folder to your `PATH` for the current user; new
terminals pick it up.

Windows support is new in v0.3.2. The test suite runs on Windows in CI, but it
has seen little real use yet: please report problems. On Windows, ayca looks in
`%USERPROFILE%\.claude`, `%USERPROFILE%\.codex` (or `CODEX_HOME`),
`%USERPROFILE%\.cursor`, and `C:\Program Files\ClaudeCode` for managed policy.

The binaries aren't signed. macOS quarantines a file downloaded with a
browser (Gatekeeper); run `xattr -d com.apple.quarantine ./ayca` on it, or use
the install script, since files downloaded with `curl` aren't quarantined.

### Build it yourself

Requires Go 1.24.2 or later.

```sh
go install github.com/R037/ayca/cmd/ayca@latest
```

`go install` puts the binary in `$(go env GOPATH)/bin`, which is usually
`~/go/bin`. If running `ayca` then gives `command not found`, that directory
isn't on your `PATH` yet. Add it to your shell profile (`~/.bashrc`,
`~/.zshrc`, ...) and open a new terminal:

```sh
export PATH="$PATH:$(go env GOPATH)/bin"
```

If you set `GOBIN`, the binary goes there instead, so put that directory on
your `PATH`.

Or from a clone, which also stamps the version:

```sh
git clone https://github.com/R037/ayca && cd ayca
make install            # installs to ~/.local/bin/ayca
```

Make sure `~/.local/bin` is on your `PATH`. To install somewhere else, use
`make install PREFIX=/usr/local`. To build without installing, run
`make build`; the binary ends up at `./bin/ayca`.

> If you use a version manager such as mise or asdf, prefer `make install`.
> `go install` puts the binary in the toolchain's own directory, and the
> shim then only works in projects that use that Go version.

## Usage

```sh
ayca                         # inspect the current directory
ayca --path ~/code/my-app    # inspect another project
ayca --agent claude,cursor   # only show context for some agents
ayca --window 1m             # compare against a 1M-token context window
ayca --view effective        # start the TUI in another view (hierarchy, effective, filesystem, inventory)
ayca --list                  # print the discovered context as plain text (no TUI)
ayca --json                  # print it as JSON, for scripts and AI agents
ayca --list --since 30d      # count usage since 30 days ago (also 12w, 48h, 2026-10-01)
ayca --json --no-usage       # don't read session transcripts: no usage fields
ayca --version
```

## Exploring your context

### Four views of one inventory

AYCA discovers everything once and shows it four ways. Press `1`–`4` to
switch views. Each view remembers its own cursor and folds, so you can switch
back and forth without losing your place.

| Key | View | Shows |
| --- | --- | --- |
| `1` | **Hierarchy** (default) | One agent's context, organised the way that agent sees it: managed policy, global context, project context, parent directories, nested / conditional context, plugins, hooks, MCP servers, runtime context. |
| `2` | **Effective** | What applies to one agent started in one working directory, grouped by when it loads (see [Effective context](#effective-context)). |
| `3` | **Filesystem** | The real directories and files behind the context. A symlink appears as a link (`→ target`) at its own location. The physical folder is marked `⇆ N locations`. Config files such as `settings.json` or `.mcp.json` hold their hooks and servers. |
| `4` | **Inventory** | Everything for all agents, by category and scope. This was AYCA's original view. |

Press `a` to switch the agent (Claude Code → Codex → Cursor). Hierarchy and
Effective follow it, and explanations use it in every view. With `--agent`
only the agents you named are offered.

The same skill can be one folder exposed in several places, or separate
copies. For example, `~/.claude/skills/pdf` may be a symlink to the shared
`~/.agents/skills/pdf`, while `~/.cursor/skills/pdf` is a separate folder.
The Filesystem view shows the first as one physical folder with a link
pointing at it, and the second as a folder of its own.

### Reading a multi-file skill

Skills are folders. AYCA treats them as small documentation sites you can
browse:

1. In the Hierarchy view, move to **Global context → Skills →
   frontend-design** and press `→` to unfold it. You see its files:
   `SKILL.md`, `references/`, `scripts/`, `assets/`.
2. Move to `SKILL.md` and press `enter`. The preview pane takes focus and
   shows a breadcrumb, the frontmatter (name, description, allowed tools)
   separated from the instructions, and then the instructions themselves.
   Press `v` to see the raw file.
3. The status line says `[ ] links (6)`. Press `]` to step through the links
   in the document. Each one is marked:
   - `✓` an existing file
   - `✗ missing` a broken reference
   - `URL — AYCA never fetches` a web link
   - `outside the skill and config folders — not opened` a file AYCA won't open
4. With `references/patterns.md` selected, press `enter`. The tree jumps to
   that file and the preview shows it. Links to files that aren't in the tree
   open as a loose document.
5. Press `esc` (or `backspace`) to go back. You return to `SKILL.md` at the
   same scroll position. `esc` with nothing to go back to returns to the tree.
6. Open `scripts/validate.sh`. It renders as read-only, syntax-highlighted
   source. AYCA never runs it.
7. Press `/` in the preview to find text in a long document. `n` and `N`
   move between matches.

Reading `SKILL.md`, with the first link selected:

```
AYCA — All Your Context Are Belong To Us  Know what your agents know.
Agent: Claude Code (a)  ·  View: Hierarchy (1-4)  ·  Working dir: . (project root) (d)
╭──────────────────────────────────────╮╭──────────────────────────────────────────────────────────╮
│▼ Global context (~/.claude) (6)      ││… › Skills › frontend-design › SKILL.md                   │
│  ▼ Instructions (1)                  ││Link 1/6 → references/patterns.md ✓ (enter opens)         │
│    └─ ▸ ~/.claude/CLAUDE.md          ││Path     ~/.claude/skills/frontend-design/SKILL.md        │
│  ▼ Rules (1)                         ││File     644 B · ~161 tokens (est.) · rendered view       │
│    └─ ▸ ~/.claude/rules/             ││──────────────────────────────────────────────────────────│
│  ▼ Skills (2)                        ││                                                          │
│    ├─ ▾ frontend-design              ││   Frontend design                                        │
│    │  ├─ ▸ assets/                   ││                                                          │
│    │  ├─ ▸ references/               ││  Pick a clear aesthetic direction before writing any     │
│    │  ├─ ▸ scripts/                  ││  code.                                                   │
│    │  └─ • SKILL.md                  ││                                                          │
│    └─ ▸ pdf ⇆1                       ││  • Read the patterns /references/patterns.md for         │
│  ▼ Subagents (1)                     ││  layout and component rules.                             │
│    └─ ▸ ~/.claude/agents/            ││  • Read the a11y /references/accessibility.md            │
│  ▼ Commands (1)                      ││  checklist before shipping.                              │
│    └─ ▸ ~/.claude/commands/          ││  • Run  scripts/validate.sh  to lint the result.         │
│▼ Project context (4)                 ││  • Start from  assets/template.json  for theme tokens.   │
│  ▼ Instructions (2)                  ││  • See the old guide /references/missing.md (removed).   │
│    ├─ ▸ CLAUDE.md                    ││  • Upstream docs: https://example.com/design-guide       │
│    └─ • CLAUDE.local.md              ││                                                          │
│  ▼ Rules (1)                         ││                                                          │
╰──────────────────────────────────────╯╰──────────────────────────────────────────────────────────╯
╭──────────────────────────────────────────────────────────────────────────────────────────────────╮
│What     Skill entry file · global · The entry file of the frontend-design skill: frontmatter wit…│
│From     ~/.claude/skills/frontend-design/SKILL.md                                                │
│Loads    Claude Code: Only when invoked — Full text loads when the skill is invoked               │
│Related  5 supporting files: assets/template.json, references/accessibility.md, references/patter…│
╰──────────────────────────────────────────────────────────────────────────────────────────────────╯
↑↓ scroll  [ ] links  enter open  esc back  / find  n/N next  v raw  e explain  ? help
```

AYCA follows links only to files inside the item's own folder, the project
and the agents' config folders. Links are resolved relative to the document,
and symlink cycles aren't followed.

### Explaining what you see

When the terminal is at least 26 lines tall, a four-line strip under the
panes describes the selected item:

```
What     Skill · global · A skill: a folder with a SKILL.md and optional supporting files…
From     ~/.claude/skills/pdf → ~/.agents/skills/pdf · +1 other location
Loads    Claude Code: Listed (name + description) — Name and description listed at startup…
Related  ~/.claude/skills/pdf is a symlink to ~/.agents/skills/pdf · 2 supporting files…
```

Press `e` for the full explanation, which answers five questions:

- **What is this?** The item's role. For a skill, subagent or command, its
  own description.
- **Where does it come from?** The full path, real path, other locations,
  scope, plugin and parent item.
- **How does the agent discover it?** The discovery rule for the selected
  agent, for example "Claude Code starts in the working directory and walks
  up to the filesystem root, reading CLAUDE.md…".
- **When does it load?** The loading state for each agent that reads it, with
  the reason.
- **How does it relate to other context?** Imports, symlinks, aliases,
  shadowing, the plugin that provides it, supporting files and missing
  references.

#### Loading states

| State | Meaning |
| --- | --- |
| Startup | In context from the start of every session (instruction files, imports, unconditional rules, `MEMORY.md`, the active output style, built-in prompts). |
| Listed | Only the name and description are in context. The full content loads when it is used (skills, subagents, Claude commands with a description, Cursor *Agent Requested* rules). |
| On demand | Loaded when the agent works in that path or follows a pointer to it (nested `CLAUDE.md`, a skill's supporting files). |
| Conditional | Applies when a condition matches (Claude rules with `paths:`, Cursor rules with `globs`). |
| Only when invoked | Loaded only when you call it (`/prompts:<name>` in Codex, manual Cursor rules, skills with `disable-model-invocation`). |
| Runs on events | A hook. It isn't context itself, but its output can be (SessionStart, UserPromptSubmit). |
| Enforced by the program | Applied by the agent program, never sent to the model (Codex `.rules` execution policy). |
| Disabled / Shadowed / Not loaded | Present on disk but not used: a disabled plugin, a skill turned off by `skillOverrides`, an `AGENTS.md` overridden by `AGENTS.override.md`, a file above the Codex project root, a broken import. |
| Unknown | Depends on runtime state (MCP servers, claude.ai connectors, launch flags). |

*Listed* and *Startup* describe what takes up context before you type
anything. *Available* is not the same as *consumed*: a listed skill costs its
description until it is used.

### Effective context

Press `2` for the Effective view, and `d` to pick a working directory. The
picker lists the project root, the directory you started in, and every
directory with its own instructions or rules. AYCA then rescans as if the
agent had been started there and groups the result:

Claude Code started in `services/api`. Its own `CLAUDE.md` has moved into *Applicable*:

```
AYCA — All Your Context Are Belong To Us  Know what your agents know.
Agent: Claude Code (a)  ·  View: Effective (1-4)  ·  Working dir: services/api (d)
╭──────────────────────────────────────╮╭──────────────────────────────────────────────────────────╮
│▼ Applicable — loaded at startup (11) ││Applicable — loaded at startup                            │
│  ├─ • ~/.claude/CLAUDE.md startup    ││                                                          │
│  ├─ • @~/.claude/shared/style.md sta…││                                                          │
│  ├─ • ~/.claude/rules/security.md st…││   Applicable — loaded at startup                         │
│  ├─ • CLAUDE.md startup              ││                                                          │
│  ├─ • @docs/architecture.md startup  ││  Read at the start of every session from this working    │
│  ├─ • CLAUDE.local.md startup        ││  directory. These take up context before you type        │
│  ├─ • services/api/CLAUDE.md startup ││  anything.                                               │
│  ├─ • ~/code/CLAUDE.md startup       ││                                                          │
│  ├─ • .claude/rules/style.md startup ││  Shown for Claude Code starting in  services/api/ .      │
│  ├─ ◇ Claude Code system prompt star…││                                                          │
│  └─ ◇ Session environment startup    ││  How things load                                         │
│▼ Discoverable — listed, loaded when …││                                                          │
│  ├─ ▸ deploy listed                  ││  • Startup — Loaded into the agent's context at the      │
│  ├─ ▸ frontend-design listed         ││  start of every session.                                 │
│  ├─ ▸ pdf ⇆1 listed                  ││  • Listed (name + description) — Only the name and       │
│  ├─ • ~/.claude/agents/reviewer.md l…││  description take up context at startup; the full        │
│  └─ • ~/.claude/commands/ship.md lis…││  content loads when it is invoked or used.               │
│▼ Conditional / on demand (3)         ││  • Conditional — Applies only when a condition (file     │
│  ├─ • .claude/rules/backend.md condi…││  patterns or a nested directory) matches.                │
│  ├─ ▸ SessionStart · ~/.claude/hooks…││  • On demand — Not loaded at startup; loaded when the    │
╰──────────────────────────────────────╯╰──────────────────────────────────────────────────────────╯
╭──────────────────────────────────────────────────────────────────────────────────────────────────╮
│What     Applicable — loaded at startup (11) — Read at the start of every session from this worki…│
│                                                                                                  │
│                                                                                                  │
│                                                                                                  │
╰──────────────────────────────────────────────────────────────────────────────────────────────────╯
↑↓ move  ←→ fold  enter read  1-4 view  a agent  d dir  e explain  / filter  ? help  q quit
```

- **Applicable**: loaded at startup from this directory.
- **Discoverable**: listed at startup, loaded when used.
- **Conditional / on demand**: rules with file patterns, nested
  instructions, supporting files and hooks.
- **Not loaded**: disabled, shadowed or ignored, each with the reason.
- **Unknown**: depends on runtime state.
- **Excluded from this working directory**: in the project, but not on the
  path from the root to this directory (for example `web/CLAUDE.md` when you
  pick `services/api`).

Switch agents with `a` to see how the same project looks to Codex or Cursor.
The Hierarchy view follows the selected working directory too. The Inventory
and Filesystem views always show the full inventory from where you started
AYCA.

This is a projection based on each agent's documented discovery rules, not a
recording of a live session (see [How AYCA models loading](#how-ayca-models-loading)).

## Keyboard shortcuts

Press `?` in AYCA for the same list.

**Everywhere**

| Key | Action |
| --- | --- |
| `1` `2` `3` `4` | Hierarchy, Effective, Filesystem, Inventory view |
| `a` | Next agent |
| `d` | Choose the working directory (`↑` `↓`, `enter`, `esc` in the picker) |
| `e` | Full explanation of the selected item (press again to close) |
| `tab` | Switch between tree and preview |
| `v` | Rendered or raw view |
| `c` | Startup context budget per agent, with each item's usage and the tokens of items never used |
| `w` | Discovery warnings (unreadable or malformed files) |
| `r` | Rescan (the transcripts are scanned again once discovery is done) |
| `?` | Keyboard help |
| `q` / `ctrl+c` | Quit |

**Context tree**

| Key | Action |
| --- | --- |
| `↑` `↓` / `k` `j` | Move |
| `←` / `h` | Collapse, or jump to parent |
| `→` / `l` | Expand, or step into the first child |
| `space` | Toggle expand/collapse |
| `enter` | Read the item in the preview; on a group, toggle it |
| `pgup` `pgdn` / `ctrl+u` `ctrl+d` | Page |
| `g` `G` / `home` `end` | First / last |
| `/` | Filter by name or path (`enter` keeps the filter, `esc` clears it) |
| `esc` | Clear the filter or close a panel |

**Preview (reading)**

| Key | Action |
| --- | --- |
| `↑` `↓` / `k` `j`, `pgup` `pgdn` | Scroll |
| `g` `G` / `home` `end` | Top / bottom |
| `]` `[` | Next / previous link in the document |
| `enter` | Open the selected link |
| `esc` / `backspace` | Go back to the previous document, or to the tree |
| `←` / `h` | Back to the tree |
| `/` | Find in the document; `n` `N` next / previous match, `esc` clears |

Below 72 columns AYCA shows one pane at a time (`tab`, `enter` and `esc`
switch). Below 26 lines the explanation strip is hidden, but `e` still opens
the full explanation.

## Reading the tree

- **Colours mark scope.** Project (green) is inside the project root, which
  is the nearest git root or else the current directory. Ancestor (yellow) is
  above the project root. Global (blue) is user-wide configuration. System
  (red) is machine-wide managed policy set by an administrator, plus context
  built into the agents themselves.
- In the Hierarchy view, groups follow the agent's own structure. In the
  Inventory view, items are grouped by **category** (Instructions, Memory,
  Rules, Skills, Subagents, Commands, Output styles, Hooks, MCP Servers,
  Runtime), then by scope. Selecting a group shows what it means for the
  selected agent.
- In the Inventory and Filesystem views, the tags after a name
  (`claude·codex`) are the agents known to read that location. Badges such as
  `startup`, `listed`, `conditional`, `disabled` and `overridden` give the
  loading state (Effective view) or a special status.
- Under a CLAUDE.md, `@path` entries are files it imports. They're nested
  the way Claude Code expands them. `✗ … missing` marks a broken import.
- Under a hook, the entries are the scripts its command runs. You can read
  them; AYCA never runs them.
- `◇` entries (Runtime) describe context with no file behind it. The preview
  explains what it is and where to check it.
- `⇆N` means the same file or folder was found at N other paths, for example
  a skill symlinked into `~/.claude/skills`, `~/.codex/skills` and
  `~/.agents/skills`. It is listed once. The preview shows every path and the
  real target.
- In the Filesystem view, `→ ~/…` marks a symlink or alias location, and
  `⇆ N locations` marks the physical folder or file behind it.
- **Usage badges.** After the name of a skill, subagent file, command file,
  MCP server and the Claude Code runtime items for connectors, bundled skills
  and built-in MCP servers, a dim `12×` is the number of sessions that used
  it, and `unused` (in the warning colour) means none of the sessions in the
  history did. They come from the Claude Code and Codex session files, are left out
  while the scan runs (the header says `usage: scanning…`) and for agents whose
  history isn't read (`usage: n/a (not readable)` for Cursor), and `--no-usage`
  turns them off, with the scan itself. The per-agent views show the selected
  agent's usage; the Inventory and Filesystem views, which aren't per agent,
  show the combined usage of every agent that reads the item. A Codex skill's
  preview notes that its usage is inferred from `SKILL.md` reads. See
  [Usage history](#usage-history).
- The preview header shows a breadcrumb, the absolute path, size and a rough
  token estimate (bytes ÷ 4), and for items with usage a `Usage` line (sessions,
  calls, last use, sessions in this project and how far the history goes; MCP
  servers and connectors also list their most used tools). The explanation strip below the panes gives the
  kind, origin, loading state and related context.

## Let an agent prune your context

`ayca --json` gives agents the same data as the TUI. It lists every item with
its absolute path, scope, the agents that read it, size, estimated tokens and
whether it loads at session start, followed by the startup budget per agent.
The format is versioned (`schema_version`, still `1`). Two optional fields
were added without breaking it (`usage`, `usage_by_agent`, `usage_history` and
`usage_unmatched` are described under [Usage history](#usage-history)):

- `found`: how each agent finds the item. Each entry has `agent`, `path`,
  `mechanism` (for example `user-skills` or `nested-instructions`), and
  `provider`, `disabled`, `disabled_by` (the settings file whose
  `skillOverrides` turned a skill off), `override` (any other `skillOverrides`
  value) and `shadowed_by` when they apply.
- `invoke_name`: the name the agent lists and invokes the item by, present only
  when it differs from `name`. Skills synced from claude.ai have one, for
  example `anthropic-skills:pdf`.
- `load`: the loading state per agent. Each entry has `agent`, `state` (one
  of the [loading states](#loading-states) as `startup`, `listed`,
  `on-demand`, `conditional`, `invocation`, `event`, `enforced`, `disabled`,
  `shadowed`, `not-loaded`, `unknown`), `reason` and `confidence`
  (`documented`, `version-dependent`, `runtime-dependent`).

Paths in the JSON are absolute and native: `id`, `path`, `target`, `aliases`
and `found[].path` use backslashes on Windows. Everything meant for display
(`name`, and the paths inside `note` and `reason`) uses `/` on every OS.

The repo includes a skill that uses it to audit your setup and suggest cuts:
[`skills/prune-context`](skills/prune-context/SKILL.md).

### Install the skill

You need `ayca` v0.2.0 or later on your `PATH` (`ayca --version`), because
the skill runs `ayca --json`. With v0.3.0 or later it also uses the
[usage history](#usage-history) instead of asking which skills you use. Then
put the skill folder where your agent looks for skills:

| Agent | User-wide (all projects) | One project only |
| --- | --- | --- |
| Claude Code | `~/.claude/skills/prune-context/` | `<project>/.claude/skills/prune-context/` |
| Codex | `~/.agents/skills/prune-context/` | |

To keep the skill up to date, link it to a clone of this repo. A `git pull`
then updates it:

```sh
git clone https://github.com/R037/ayca ~/src/ayca
mkdir -p ~/.claude/skills
ln -s ~/src/ayca/skills/prune-context ~/.claude/skills/prune-context
```

Or take a one-off copy instead:

```sh
cp -r ~/src/ayca/skills/prune-context ~/.claude/skills/
```

Agents load skills when a session starts, so open a new session after you
install it. Other agents that can run shell commands can use the skill too:
tell them to read `skills/prune-context/SKILL.md` and follow it.

### Use it

Start a session in the project you want to check and ask, for example:

- "Prune my context."
- "Why is my startup context so big?"
- "Find duplicate or stale instructions in my CLAUDE.md and AGENTS.md."
- "Which of my skills and MCP servers could I drop?"

In Claude Code you can also run it directly with `/prune-context`.

The agent then:

1. Runs `ayca --json` in the project (add "for Codex only" or similar to
   limit it to one agent).
2. Reads the largest items that load at startup.
3. Looks for broken imports, unused skills and MCP servers, instructions
   duplicated across scopes, bloated files, long skill descriptions and stale
   memory. For skills, subagents, commands and MCP servers it uses ayca's
   usage history: an item that loads at startup and wasn't used in any
   session of the history is a strong candidate. When the history is short
   or unavailable (Cursor, `--no-usage`, an older ayca), it asks you which
   ones you use instead.
4. Proposes cuts in a table: what to remove, trim, merge, move or fix, how
   much each was used, the tokens each saves, and the risk.
5. Makes only the changes you approve, preferring reversible ones (archiving
   instead of deleting), then runs ayca again to show the before and after.

Token counts are estimates (bytes ÷ 4) of files on disk only. The agent's
built-in prompt and MCP tool definitions aren't included. In Claude Code,
`/context` shows the real totals. AYCA itself stays read-only.

## Supported context locations

`<dir>` means every directory from the project root down to the current
directory. *Nested* means any subdirectory below the current directory. Those
files are loaded on demand when an agent works there. The nested scan goes up
to 6 levels deep, skips hidden, `node_modules`, `vendor`, `dist`, `build` and
`target` directories, and is skipped when you run AYCA from `$HOME` or `/`.

### Claude Code

| Category | Project | Ancestors | Global | System |
| --- | --- | --- | --- | --- |
| Instructions | `<dir>/CLAUDE.md`, `<dir>/.claude/CLAUDE.md`, `<dir>/CLAUDE.local.md`, nested `CLAUDE.md` | same files, up to `/` | `~/.claude/CLAUDE.md` | managed `CLAUDE.md` |
| `@imports` | expanded under every CLAUDE.md, up to 5 levels deep, ignoring code blocks | | | |
| Memory | `~/.claude/projects/<project>/memory/` (auto memory; `MEMORY.md` loads every session) | | | |
| Rules | `<dir>/.claude/rules/**/*.md` | | `~/.claude/rules/**/*.md` | |
| Skills | `<dir>/.claude/skills/*/SKILL.md` | | `~/.claude/skills/**/SKILL.md`, synced claude.ai skills (`~/.claude/skills/synced/<bucket>/<name>/SKILL.md`), plugin skills | |
| Subagents | `<dir>/.claude/agents/` | | `~/.claude/agents/`, plugin `agents/` | |
| Commands | `<dir>/.claude/commands/` | | `~/.claude/commands/`, plugin `commands/` | |
| Output styles | `<dir>/.claude/output-styles/` | | `~/.claude/output-styles/`, plugin `output-styles/` | |
| Hooks | `.claude/settings.json`, `.claude/settings.local.json` | | `~/.claude/settings.json`, plugin `hooks/hooks.json` | `managed-settings.json` |
| MCP | `.mcp.json` (project scope); `~/.claude.json` → `projects[<root>].mcpServers` (local scope) | | `~/.claude.json` → `mcpServers` (user scope), plugin `.mcp.json` | `managed-mcp.json` |

The managed policy directory is `/etc/claude-code` on Linux,
`/Library/Application Support/ClaudeCode` on macOS and
`C:\Program Files\ClaudeCode` on Windows. `$CLAUDE_CONFIG_DIR` is honoured.
Plugins come from `~/.claude/plugins/installed_plugins.json`. Plugins disabled
in `settings.json` are marked as disabled. The active `outputStyle` is noted.

**Synced claude.ai skills.** Claude Code syncs the skills of your claude.ai
account into `~/.claude/skills/synced/<bucket>/`. AYCA lists them with the
`synced-skills` mechanism instead of as plain user skills. Each bucket has a
`manifest.json`, and its `source` decides the name Claude Code lists and
invokes a skill by: `anthropic` and `anthropic-example` skills are
`anthropic-skills:<name>`, `plugin` skills are `<name>:<name>`, and any other
source uses the bare name. That last rule is version-dependent. AYCA shows
this as "Listed as" and as `invoke_name`, and matches usage by it. A missing
manifest means bare names; a malformed one adds a warning.

**`skillOverrides`.** The `skillOverrides` map in `settings.json` (user,
project, local and managed files; the later file wins) is matched against each
skill's qualified name, then its folder name, then its frontmatter `name`.
`"off"` marks the skill as disabled ("turned off by skillOverrides in
<file>"): it appears under *Not loaded* in the Effective view and doesn't
count towards the startup budget. Any other value leaves the state alone and
adds the note "skillOverrides sets <value> (not modelled)", marked
version-dependent.

### Codex

| Category | Project | Ancestors | Global |
| --- | --- | --- | --- |
| Instructions | `<dir>/AGENTS.override.md` / `<dir>/AGENTS.md`, nested `AGENTS.md` | `AGENTS.md`, flagged as likely not loaded | `$CODEX_HOME/AGENTS.override.md` / `AGENTS.md` |
| Rules | | | `$CODEX_HOME/rules/*.rules` (execution policy) |
| Skills | `<dir>/.agents/skills`, `<dir>/.codex/skills` | | `~/.agents/skills`, `$CODEX_HOME/skills` |
| Commands | | | `$CODEX_HOME/prompts/*.md` (custom prompts) |
| Hooks | | | `$CODEX_HOME/hooks.json` |
| MCP | `.codex/config.toml` `[mcp_servers.*]` (trusted projects) | | `$CODEX_HOME/config.toml` `[mcp_servers.*]` |

`$CODEX_HOME` defaults to `~/.codex`.

### Cursor

| Category | Project | Global |
| --- | --- | --- |
| Instructions | `AGENTS.md` (root and nested) | |
| Rules | `<dir>/.cursor/rules/**/*.{mdc,md}`, nested `.cursor/rules`, legacy `.cursorrules` | |
| Skills | `<dir>/.cursor/skills` | `~/.cursor/skills` |
| Commands | `.cursor/commands/*.md` | `~/.cursor/commands/*.md` |
| Hooks | `.cursor/hooks.json` | `~/.cursor/hooks.json` |
| MCP | `.cursor/mcp.json` | `~/.cursor/mcp.json` |

Cursor's *User Rules* live inside the app's settings database, not in a file,
so AYCA can't see them.

### Hooks

Each hook command is its own entry, labelled with its event and command.
SessionStart and UserPromptSubmit hooks are flagged because their output goes
straight into the agent's context. AYCA finds the scripts a command
references: absolute paths, `~`, `$HOME`, `${CLAUDE_PLUGIN_ROOT}`,
`$CLAUDE_PROJECT_DIR`, paths relative to the config file, and arguments that
name a file next to such a script. It lists them under the hook so you can
read what would run.

### Runtime context (not on disk)

Some context is present in every session but has no file behind it. AYCA
lists it under **Runtime** with an explanation instead of pretending it
doesn't exist:

- the built-in system prompts of Claude Code, Codex and Cursor
- Claude Code's session environment (working directory, platform, date,
  git status)
- Claude Code's bundled skills (`init`, `simplify`, `security-review`, …).
  They have no file, but their names and descriptions are listed at startup.
  AYCA shows the names known as of Claude Code 2.1.337, which varies by
  version, and doesn't size them.
- Claude Code's built-in MCP servers (`claude-in-chrome`, `claude-artifacts`).
  No file AYCA reads configures them, and their tool definitions may be
  deferred.
- claude.ai account connectors. AYCA lists connectors that `~/.claude.json`
  records as used on this machine, clearly marked as history rather than
  current state.
- launch flags (`--append-system-prompt`, `--mcp-config`, …), environment
  variables, and the output hooks produce when they run
- Cursor User Rules and Memories, which live in the app's settings

### MCP servers, hooks and secrets

Each MCP server and hook appears as its own entry, backed by the config file
it came from. The preview shows only that entry's configuration, never the
whole file: `~/.claude.json`, for example, also holds account data. Values that look
like secrets are masked as `••••••••`. That covers every value in `env` and
`headers` maps, keys such as `token`, `secret`, `password`, `api_key` and
`auth`, arguments after flags like `--api-key`, URL passwords and credential
query parameters, and well-known token formats (`sk-…`, `ghp_…`, `xox…-`,
JWTs and similar), including tokens embedded in a longer command line.
Environment variable references such as `${GITHUB_TOKEN}`
are left visible because they aren't secrets.

## Startup context budget

The header shows roughly how much of each agent's context window the context
on disk fills before you type anything, for example
`startup context on disk: claude 1.9% · codex 0.2%`. Press `c` for the
breakdown by category and item. `--list` prints the same at the end, and
each item's details include a *Startup* line.

What counts:

| Context | Counted as |
| --- | --- |
| Instruction files and their `@imports` | full text |
| Auto memory | the first 200 lines of `MEMORY.md` |
| Claude Code rules without `paths:`, Cursor rules with `alwaysApply: true`, `.cursorrules` | full text |
| Cursor rules with only a `description` | the description (the agent decides whether to read the rest) |
| Skills, Claude Code subagents, Claude Code commands with a `description` | name and description |
| The active Claude Code output style | its body |
| Codex project `AGENTS.md` files | full text, capped at 32 KiB in total (`project_doc_max_bytes`) |

What doesn't count: nested files (they load on demand), shadowed files, files
an agent likely ignores, disabled plugins, skills turned off by `skillOverrides`,
conditional rules, Codex `.rules`
(they're enforced by the CLI, not sent to the model), and Codex prompts and
Cursor commands (they load only when typed).

The panel also lists what AYCA knows is there but can't size: the built-in
system prompt and tool definitions, the names and descriptions of Claude
Code's bundled skills, the tools of each MCP server, and the output of SessionStart and UserPromptSubmit hooks. These are often the
largest part of the real total, so treat the percentage as a lower bound.
Tokens are estimated as bytes ÷ 4. The windows default to 200k for Claude
Code and Cursor and 272k for Codex, but the real size depends on the model;
set yours with `--window`. For exact numbers, run `/context` in Claude Code.

## Usage history

`--list` and `--json` show how often each skill, subagent, command and MCP
server was used. The TUI shows it as badges, a `Usage` line in the preview
header, a phrase in the explanation, and a usage column in the budget panel
(`c`). The TUI scans in the background after the first screen is drawn, so it
never waits for it; `r` scans again. Changing the working directory with `d`
doesn't scan again: item IDs are paths, so the same result applies.

**What is read.** The session files the agents keep on disk:

- Claude Code: `projects/*/*.jsonl` and `projects/*/<session>/subagents/*.jsonl`
  inside `$CLAUDE_CONFIG_DIR` (default `~/.claude`).
- Codex: `sessions/YYYY/MM/DD/rollout-*.jsonl` and `archived_sessions/*.jsonl`
  inside `$CODEX_HOME` (default `~/.codex`).

Cursor isn't read: its history is in an app database. Its usage shows as
unavailable.

**What is taken from them.** Names, ids, times, session ids and working
directories, and nothing else.

- Claude Code: the `Skill` tool's skill name, the `Agent` or `Task` tool's
  `subagent_type`, the name of an `mcp__server__tool` call, and the name in a
  typed `/command`.
- Codex: the server and tool of an MCP call, the `/prompts:<name>` a message
  starts with, and, for skills, only which discovered skill's `SKILL.md` was
  read. Command lines, tool inputs and message text are checked while they are
  read for the known `SKILL.md` paths and the `/prompts:` prefix and then
  dropped; command output and tool results aren't decoded at all.

Message text, other tool inputs, command arguments and tool results are never
kept and never printed. Nothing is written to disk, and there's no cache.

**Codex skills are inferred.** Codex has no skill tool: the model reads the
skill's `SKILL.md` itself. AYCA counts a use when a command, a `parsed_cmd`
read or an `exec` / `function_call` input refers to the `SKILL.md` of a
discovered Codex skill (its path, its symlink target or alias, in absolute and
`~/` form; failing that, `/<folder>/SKILL.md` when exactly one Codex skill has
that folder name). At most one use per skill is counted per turn, because the
same read usually shows up more than once. These items carry `inferred: true`,
which is weaker evidence than a Claude Code `Skill` call: a skill the model
applied from its description alone, without reading the file, isn't counted,
so "never used" is likelier to be wrong for Codex skills. A `/prompts:<name>`
message counts as a use of that custom prompt. Subagent and reviewer threads
(`parent_thread_id`) count toward their parent session. Codex's own `codex`
server (`list_mcp_resources`, ...) isn't an item: it is listed under `builtin`
in `usage_history`.

**Per agent.** An item can be read by several agents (a skill folder linked
into both `~/.claude/skills` and `~/.agents/skills`). `usage` is the combined
usage: sessions and calls are summed (sessions are distinct per agent), first
and last use are the earliest and latest, `tools` are merged, and `ambiguous`
and `inferred` are set when any part is. `usage_by_agent` is added next to it on
each item that has usage from a scanned agent, as `{"claude": {...},
"codex": {...}}` with the same fields. `--list` and the per-agent views of the
TUI use the agent's own numbers.

The `--json` usage fields are `usage` and `usage_by_agent` per item
(`sessions`, `calls`, `here`, `first_used`, `last_used`, `tools`, `ambiguous`,
`inferred`), and at the top `usage_history` (`agent`, `available`, `reason`,
`files`, `sessions`, `from`, `to`, `builtin`) and `usage_unmatched` (`agent`,
`kind`, `name`, `sessions`, `last_used`).

**How it is counted.** Per item: the sessions it was used in, the calls, and
the first and last use. A tool call that appears on several lines counts once,
and a subagent's calls count toward the session that started it. Items that
load in every project (user-level skills and servers) show sessions from all
projects, and `here` shows the sessions inside the current project. Items that
belong to one project count only that project. A skill's name is matched with
its folder, its frontmatter `name` and, for a synced claude.ai skill, its
qualified name (`anthropic-skills:pdf`), which matches exactly before
anything else; otherwise `plugin:name` goes to that plugin's item first. If two items match one name, both are credited and marked
`ambiguous`. Built-in subagents (such as `Explore`) and built-in slash
commands aren't items: the first are listed under `builtin` in `usage_history`,
the second are ignored. Uses that match nothing go to `usage_unmatched`.

A skill or command that matches nothing on disk but is one of Claude Code's
bundled skills (the bare name, after any prefix) is credited to the
*Claude Code bundled skills* item, with calls per skill in its `tools` map.
An MCP server that matches no configured server but is built in
(`claude-in-chrome`, `claude-artifacts`) is credited to *Claude Code built-in
MCP servers*, with calls per server. Items on disk always win over these
lists.

claude.ai connectors (`claude_ai_<Name>` servers) are counted on the claude.ai
connectors item. Its `tools` map holds calls per connector, keyed by the
connector's name with unusual characters turned into `_` (so
`claude.ai Google Drive` is `Google_Drive`).

**How far back.** Claude Code deletes transcripts older than
`cleanupPeriodDays` (30 days by default), so "never used" only means "not in
the history that is left". `--list` says "never (since 2026-11-07)", and
`usage_history` has the `from` and `to` dates. With no transcripts at all it
says "no history". `--since` narrows the window: `30d`, `12w`, `48h` or a date
such as `2026-10-01` (UTC). Files last changed before that aren't opened.

**Turn it off.** `--no-usage` skips the scan, and no transcript is opened. This applies to the
TUI too, which then shows no usage at all.

A scan of a few hundred MB takes about a second. A line that can't be parsed
is skipped, and the file gets one warning with the count. A last line that
doesn't parse is ignored, because the file may still be written.

## How AYCA models loading

Loading states and explanations come from explicit, per-agent rules in
`internal/effective` and `internal/explain`. They are based on Claude Code
2.1.337 and Codex CLI 0.167.1 (the versions installed when the rules were
written) and on Cursor's documentation (Cursor itself wasn't installed). The
main assumptions:

- **Claude Code** walks up from the working directory to `/`, loading every
  `CLAUDE.md`, `.claude/CLAUDE.md` and `CLAUDE.local.md` on the way, plus
  managed policy, `~/.claude/CLAUDE.md`, unconditional rules and the first 200
  lines of `MEMORY.md`. Files below the working directory load when Claude
  reads files there. Skills, subagents and described commands are listed by
  name and description. A skill with `disable-model-invocation: true` is only
  available as `/name`.
- **Codex** reads `$CODEX_HOME/AGENTS.md` and the `AGENTS.md` files from the
  git root down to the working directory, preferring `AGENTS.override.md` in
  each directory, capped at 32 KiB. It doesn't read above the git root.
  Whether it reads nested `AGENTS.md` files below the working directory is up
  to the model, following Codex's built-in instructions, so AYCA marks this
  *version-dependent*. Execution-policy `.rules` are enforced by the CLI and
  never sent to the model.
- **Cursor** reads the root `AGENTS.md` and `.cursor/rules`. The rule type
  comes from its frontmatter: `alwaysApply` makes it Always, `globs` makes it
  Auto Attached, a description alone makes it Agent Requested, and anything
  else is Manual. Nested `AGENTS.md` and `.cursor/rules` apply when the agent
  works in that directory.
- **Bundled skills** of Claude Code are listed at startup like your own, so
  AYCA marks that runtime item *Listed*, *version-dependent*. The
  `skillOverrides` setting turns skills off (`"off"`); other values aren't
  modelled.
- **MCP servers** are marked *Unknown*. Their tools appear only once a server
  starts, project servers may need approval, and agents can defer tool
  definitions. AYCA never starts servers.

When a rule depends on the agent version or on runtime state, the
explanation says so (*version-dependent* or *runtime-dependent*). Agents
change. If you see a mismatch with your version, the rules live in one place
and are covered by tests.

## What AYCA does *not* know

AYCA shows what is **configured on disk**. It can't see what an agent actually
received in a given session. Agents may skip files, load them lazily, or apply
precedence rules that change between versions. The loading states, the
Effective view and notes like "likely not loaded" describe documented
behaviour; they don't come from inspecting a running agent. Other known limits:

- The Effective view rescans as if the agent had started in the chosen
  directory. It can't know about `--add-dir`, launch flags, settings passed on
  the command line, or which project MCP servers you approved.
- Conditional rules are shown as conditional. AYCA doesn't evaluate whether
  their globs match the files you will touch.
- Cursor's User Rules, Memories and built-in prompt live inside the app and
  can't be read. Cursor's usage history isn't read either.
- Usage comes from the Claude Code and Codex session files and covers only
  what is still on disk (see [Usage history](#usage-history)). Codex skill use
  is inferred from `SKILL.md` reads, so a skill applied from its description
  alone isn't seen.
- Duplicate detection is by physical file (symlinks and shared folders). Two
  files with similar or identical text at different paths aren't flagged yet.
- Links are found in Markdown links, path-like text and `@imports`. A link
  that wraps across rendered lines scrolls to its first line.

## Development

```sh
make test     # go test ./...
make lint     # gofmt check + go vet
make build    # ./bin/ayca
make snapshot # all release archives into ./dist (needs network, publishes nothing)
```

One discovery inventory powers every view. Discovery records *how* each item
was found. Separate packages classify, explain and present it:

```
cmd/ayca/              CLI flags, --list output, program start-up
internal/discovery/    Env (paths), agent adapters (claude.go, codex.go, cursor.go), hooks,
                       @imports, runtime info, de-duplication, MCP parsing & masking.
                       Every item records Findings: agent, path, mechanism, plugin,
                       disabled, shadowed-by
internal/effective/    Per-agent loading rules (Classify) and working-directory
                       projection (Project, CandidateDirs)
internal/explain/      Rule-based explanations; knowledge.go maps (agent, mechanism)
                       to how discovery works
internal/frontmatter/  Small YAML frontmatter parser shared by budget, preview, effective
internal/budget/       Startup context estimate per agent (tokens, % of window)
internal/usage/        Reads Claude Code transcripts (claude.go), matches uses to items
                       (match.go): sessions, calls, first/last use. Read-only, no cache
internal/tree/         Hierarchy, Filesystem and Inventory trees, expansion state, filtering
internal/preview/      Read-only file loading, Glamour rendering, frontmatter,
                       document links, in-document search
internal/tui/          Bubble Tea model: views, picker, reader history, explain strip
internal/testfixture/  A realistic fake home + project used by the tests
```

To try AYCA against the test fixture without touching your own config:

```sh
go run ./internal/testfixture/demo /tmp/ayca-demo
HOME=/tmp/ayca-demo/home ayca --path /tmp/ayca-demo/ws/proj
```

To add an agent, write a `discoverX(c *collector)` function in its own file
and register it in `Adapters` in `internal/discovery/adapters.go`. Use
`c.file`, `c.fileDir`, `c.skills`, `c.hooksFile`, `c.mcpJSONFile`,
`c.mcpTOMLFile` and `c.info`, each wrapped in `c.via(<mechanism>, …)`. The
collector handles de-duplication, symlink resolution, scope fixes and
warnings. Then add the agent's loading rules to `internal/effective`, its
discovery texts to `internal/explain/knowledge.go`, and its group help to
`internal/tree/hierarchy.go`. The completeness tests tell you what's missing.

## License

MIT. See [LICENSE](LICENSE).
