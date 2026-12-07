# Spec: usage from local transcripts

Status: implemented (phases 1-4) · Target: v0.3.0

## Why

AYCA shows what an agent *could* load and what that costs at startup. It
can't say whether any of it is used. So the prune-context skill has to ask
"which of these skills and MCP servers do you use?", and people guess.

Claude Code and Codex already write every session to disk as JSON lines,
including each skill, subagent and MCP tool call. AYCA can read those files,
match the calls to the items it found, and show for each item **how often it
was used and when it was last used**. "These 19 skills cost 3.4k tokens per
session and none was used in 60 days" is a decision you can act on.

## Goals

- For every skill, subagent, command and MCP server (and every plugin, as the
  sum of its items): the number of sessions it was used in, the number of
  calls, and the time of first and last use.
- The same data in the TUI, `--list` and `--json`.
- The time span the history covers per agent, so that "never used" always
  comes with a "since when".
- Local and read-only, like the rest of AYCA. AYCA only takes names out of the
  transcripts. Message text, tool inputs and tool output never reach memory
  beyond the line being parsed, and never reach output.

## Non-goals

- Cursor. Its history is in a SQLite settings database with no documented
  layout. Its usage shows as *unavailable*.
- Built-in tools (Bash, Read, …), token accounting from transcripts, cost,
  and anything that reads what was said.
- Caching. A cache would mean AYCA writes files, which it promises never to
  do. Scan speed has to be good enough without one.
- Observed loading. Claude Code transcripts also record which instruction
  files were loaded (see [Later](#later-observed-loading)). That's a separate
  feature.

## Sources

The formats below were observed in Claude Code 2.1.337 and Codex CLI
0.162–0.171. They aren't documented interfaces. The parser must accept missing
fields, unknown record types and malformed lines without failing.

### Claude Code

Files: `<claude dir>/projects/*/*.jsonl` (one per session) and
`<claude dir>/projects/*/<session id>/subagents/*.jsonl` (subagent
sidechains). `<claude dir>` is `$CLAUDE_CONFIG_DIR` or `~/.claude`, as
discovery already resolves it.

Each line is one JSON record. Fields used: `timestamp` (RFC 3339), `cwd`,
`sessionId`, `uuid`, `type`, `message`.

| Signal | Where | Gives |
| --- | --- | --- |
| Skill used by the model | `type: "assistant"`, `message.content[]` block `{"type":"tool_use","name":"Skill","input":{"skill":"<name>"}}`. The name may have a plugin prefix: `"<plugin>:<name>"` | skill use |
| Subagent | `tool_use` with `name` `"Agent"` or `"Task"`, `input.subagent_type`. If it's missing, the type is `general-purpose` | subagent use |
| MCP tool | `tool_use` whose `name` is `mcp__<server>__<tool>` | MCP server use, per tool |
| Slash command or user-invoked skill | `type: "user"`, `message.content` as a string or as text blocks, containing `<command-name>/<name></command-name>` | command or skill use |

**Remove duplicates.** The same `tool_use` block shows up on several lines (in
this machine's history, 2,347 of 4,957 ids appear more than once). Count a
tool use once per `tool_use.id`, over all files of one scan. Count a command
once per record `uuid`.

**Session.** A record's session is its `sessionId`. A subagent file belongs to
the session in its parent folder's name, so a skill used inside a subagent
counts toward the parent session.

**Project.** Use the record's `cwd`, not the folder name. The folder name is
the path with every non-alphanumeric character replaced by `-`, which can't be
reversed. The folder name may be used only to skip folders quickly.

**Retention.** Claude Code deletes transcripts older than `cleanupPeriodDays`
(default 30) at startup. The history window is often only a month long, and
the output has to say so.

### Codex

Files: `$CODEX_HOME/sessions/YYYY/MM/DD/rollout-*.jsonl`, and
`$CODEX_HOME/archived_sessions/*.jsonl` if it exists. If `sessions` doesn't
exist, the history is `available: true` with zero sessions.

Each line is `{"timestamp", "type", "payload"}`.

- `session_meta`: `payload.id` (or `session_id`), `payload.cwd`,
  `payload.parent_thread_id`. A thread with a `parent_thread_id` is a subagent
  or reviewer thread: its uses count toward the parent session.
- `turn_context`: `payload.cwd` (may change `cwd` for the records after it)
  and `payload.turn_id`.

| Signal | Where | Gives |
| --- | --- | --- |
| MCP tool | `type: "event_msg"`, `payload.type: "item_completed"`, `payload.item.type: "McpToolCall"` with `item.server`, `item.tool` and a unique `item.id`. Older versions: `payload.type: "mcp_tool_call_end"` with `call_id` and `invocation.server` / `invocation.tool` | MCP server use |
| Skill | Codex has no skill tool: the model reads `SKILL.md` itself. A use is a read of a discovered Codex skill's `SKILL.md`, seen in a `CommandExecution` item's `parsed_cmd[].path` (a `read` entry) and `command` (a string or a list), and in the input of a `response_item` `custom_tool_call` (the `exec` tool, JavaScript) or `function_call` (`arguments`, older versions). The model sometimes reads through `exec` without a matching `CommandExecution`, so all of them are scanned | skill use, `inferred: true` |
| Custom prompt | A `UserMessage` item whose text starts (after trimming) with `/prompts:<name>` | command use |

**Skill paths.** The match set is built from each Codex skill item's `Path`,
`Target` and `Aliases`, each joined with `/SKILL.md`, in absolute and `~/`
form. If none matches, fall back to `/<folder name>/SKILL.md` when exactly one
Codex skill has that folder name. Only the matched skill is kept, never the
command or input. **At most one use per skill per turn** is counted (by
`turn_id`, or by session plus the latest `turn_context` when there is none),
since the same read shows up as a `custom_tool_call` and a `CommandExecution`,
and a model may re-read the file.

**Built-in server.** The `codex` MCP server (`list_mcp_resources`,
`list_mcp_resource_templates`) is Codex's own resource tool: it goes to
`builtin` in the history, not to `unmatched`.

Remove duplicates by `item.id` (MCP calls, prompts) or `call_id`, and if
neither is there, by the whole line. Skills are deduplicated per turn, as
above. The `command`, `aggregated_output`, tool inputs and results and message
text are never kept: `aggregated_output` isn't decoded at all, and the others
are inspected while decoding for the known paths and the `/prompts:` prefix.

**Window.** Files are skipped only when their modification time is before
`--since` (the folder date is the session's start day, so it can't be used:
a long session keeps writing to its original file). Records are filtered by
their own timestamp.

### Cursor

Not read. Every Cursor-only item gets `usage: unavailable` with the reason
"Cursor keeps its history in an app database AYCA doesn't read."

## Matching uses to items

A use carries an agent, a kind (skill, subagent, command or MCP), a name, a
time, a session and a `cwd`. Match it to discovered items like this:

- **Skills.** Compare with the skill's folder name and with its frontmatter
  `name`. A plugin prefix (`<plugin>:<name>`) is matched first against items
  whose provider is `plugin:<plugin>`, then against any item with that name.
  If more than one item matches for the same agent, credit all of them and
  set `ambiguous: true`. Don't try to guess precedence.
- **Subagents.** Compare with the file name without `.md` and with
  frontmatter `name`. Subagents are children of a folder item
  (`~/.claude/agents/`), so match the files, not the folder. Built-in types
  (`general-purpose`, `Explore`, `Plan`, …) aren't items: list them under
  `builtin` in the agent history, not as unmatched.
- **Commands.** Compare with the file name without extension. A skill can
  also be invoked as `/name`, so try skills when no command matches. Built-in
  commands (`/clear`, `/compact`, `/model`, …) are ignored.
- **MCP servers.** Normalise the config key and the transcript's server part
  in the same way: replace every character outside `[A-Za-z0-9_-]` with `_`.
  Claude Code connector servers look like `claude_ai_<Name>`. Put them on the
  claude.ai connectors runtime item as one row per connector.
- **Plugins.** A plugin's usage is the sum of the usage of its items. It
  isn't a separate signal.
- **Unmatched.** A use that matches no item (a removed skill, or a server
  that is no longer configured) goes into `unmatched` with its agent, kind,
  name, sessions and last use. It's useful ("you still call X, but it's gone")
  and it shows when the matching is wrong.

### Which sessions count

- Items with scope `global` or `system` load in every project, so count
  sessions from all projects (`total`), and separately the sessions whose
  `cwd` is inside this project's root (`here`).
- Items with scope `project` or `ancestor` count only sessions whose `cwd` is
  inside the project root. `total` and `here` are then the same.
- Compare paths after resolving symlinks, the same way discovery already does
  (`realPath`).

## Time window

- By default, all history that is still on disk.
- `--since <dur|date>` narrows it (`30d`, `12w`, `2026-10-01`). Files whose
  modification time is before the start are skipped without being opened.
- For each agent, report `from` (the earliest record seen) and `to` (the
  latest), the number of sessions and the number of files. Each "never used"
  is shown as "never used since <from>".

## Privacy

This is the part the tests have to prove.

- Get the name fields listed above and nothing else. Use a small struct
  for each record type with only those fields. Don't decode into
  `map[string]any`, and don't keep the raw line after parsing.
- Never put message text, tool inputs (apart from `skill` and
  `subagent_type`), command arguments or tool results into a struct that
  outlives the line.
- For Codex skill detection, check the command string for known skill paths
  and keep only the matched skill name, never the command.
- `--no-usage` turns the scan off completely, and no transcript is opened.
- The README says that AYCA reads transcript files, what it takes from them,
  and how to turn it off.

## Performance

This machine has 264 MB of Claude Code transcripts (the largest file is
15 MB) and 5 MB of Codex sessions.

- Read lines with `bufio.Reader` and no line-length limit (lines can be
  several MB). Don't use `bufio.Scanner` with its default buffer.
- Before decoding JSON, check the line with `bytes.Contains` for a marker
  (`"tool_use"`, `<command-name>`, `McpToolCall`, `mcp_tool_call`,
  `SKILL.md`, `session_meta`, `turn_context`, `/prompts:`). Most lines are
  dropped at that point.
- Scan files in parallel with a worker pool (`runtime.GOMAXPROCS`) and merge
  the results at the end. Removing duplicates needs one shared set of ids, so
  merge after the workers finish.
- Goal: under 1.5 s for 300 MB on a laptop, with the files already in the
  OS cache.
  Add a benchmark.
- TUI: start the scan as a `tea.Cmd` after the first render. The tree appears
  at once and the usage badges appear when the scan finishes. `r` (rescan)
  scans the transcripts again.

## Code layout

New package `internal/usage`:

```go
type Options struct {
    Since   time.Time // zero = all history
    Agents  []string
}

type Use struct {        // one deduplicated use; internal only
    Agent, Kind, Name, Tool string
    Session string
    Time    time.Time
    Cwd     string
}

type Usage struct {
    Sessions  int            // distinct sessions, all projects
    Calls     int
    Here      int            // distinct sessions inside the project root
    FirstUsed time.Time
    LastUsed  time.Time
    Tools     map[string]int // MCP: calls per tool
    Ambiguous bool
    Inferred  bool           // Codex skills found through SKILL.md reads
}

type History struct {
    Agent     string
    Available bool
    Reason    string        // when not available
    Files     int
    Sessions  int
    From, To  time.Time
    Builtin   map[string]int // built-in subagent types → sessions
}

type Report struct {
    History   []History
    ByItem    map[string]Usage // discovery item ID → usage
    Unmatched []Unmatched
    Warnings  []discovery.Warning // unreadable files; malformed lines counted per file, not per line
}

func Scan(res discovery.Result, opts Options) Report
```

- `claude.go` and `codex.go` each parse one format into `[]Use`.
- `match.go` matches uses to items (the section above) and builds `Report`.
- `--list` and `--json` call `Scan` after discovery. The TUI calls it
  asynchronously.

## Output

### `--json`

The changes are additive, so `schema_version` stays `1`.

- Each skill, subagent, command and MCP item gets an optional `usage`:
  `{"sessions", "calls", "here", "first_used", "last_used", "tools",
  "ambiguous", "inferred"}`. Leave it out when usage wasn't scanned. Report
  `{"sessions": 0}` when it was scanned and nothing was found.
- `usage` is the combined usage over all scanned agents (sessions and calls
  summed, first and last as min and max, tools merged, `ambiguous` and
  `inferred` OR'd). `usage_by_agent: {"claude": {...}, "codex": {...}}` holds
  the same fields per agent, on each item with usage from a scanned agent.
  `Report.ByAgent` (agent, then item ID) backs it; `--list` and the per-agent
  TUI views use it.
- A top-level `usage_history`: one entry per agent with `available`,
  `reason`, `files`, `sessions`, `from` and `to`.
- A top-level `usage_unmatched`.
- Times are RFC 3339 in UTC.

### `--list`

The budget list gets a usage column:

```
        255  docs                 name + description   12 sessions · 3d ago
        245  google-workspace     name + description   never (since 2026-11-07)
```

Under each agent's budget, add a line such as `listed but never used: 19 items,
3.4k tokens (history since 2026-11-07, 214 sessions)`.

### TUI

- Tree: after the name of a skill, subagent, command or MCP item, a dim badge
  `12×`, or `unused` in the warning colour when there are zero sessions and the
  history isn't empty. Leave the badge out while the scan runs and when usage
  is unavailable.
- Preview header: a `Usage` line, for example `12 sessions · 31 calls · last
  3d ago · 4 in this project (history since 2026-11-07)`. For MCP, also the
  five most used tools.
- Explanation strip: add usage to the `Loads` line (`Listed · used in 12
  sessions`).
- Budget panel (`c`): a usage column, and the "listed but never used"
  subtotal per agent.
- Header: `usage: 214 sessions since 2026-11-07`. While the scan runs, it says
  `usage: scanning…`.

## The prune-context skill

Update step 2 and step 3.2 of `skills/prune-context/SKILL.md`:

- Read `usage` and `usage_history`. Lead with items that load at startup, have
  zero sessions and have a long history.
- Still ask before removing anything. Say how long the history is ("no use
  in the 30 days of history Claude Code keeps"). Treat `ambiguous` and
  `inferred` as weaker evidence.
- When `usage_history` is short (under 14 days) or unavailable, go back to
  asking, as the skill does now.

## Edge cases

- A file that is still being written: ignore a last line that doesn't parse.
- Malformed lines: skip them, and add one warning per file with the count.
- A `cwd` missing on some records: use the last `cwd` seen in the same file,
  and if there is none, decode the folder name only to decide whether it's
  "here" (best effort).
- `--path` pointing at another project: `here` is about that project.
- The same skill under several aliases (symlinks): it's one item, so it
  counts once.
- A skill renamed in frontmatter but not its folder: try both names.
- A home directory with no transcripts: `available: true`, zero sessions.
  Say "no history" instead of "never used".
- Times: transcripts use UTC. Show relative times ("3d ago") in the TUI and
  absolute dates in `--list`.

## Tests

Use synthetic fixtures in `internal/testfixture` and never real transcripts.

- One fixture for each signal, in both formats.
- Duplicate `tool_use` ids on several lines and in a subagent file count once.
- A plugin-prefixed skill matches the plugin item. A plain name with two
  matching items gives `ambiguous`.
- MCP name normalisation, including connector names with spaces and brackets.
- Counting `here` against `total` across two projects, and a symlinked
  project path.
- `--since` skips old files, and filters records by time inside a file that
  spans the boundary.
- A 5 MB line is handled, and a malformed and a truncated last line produce a
  warning, not a failure.
- **Privacy test:** put a sentinel string in message text, in tool inputs, in
  tool results and in a Codex command. Run `--json` and `--list` and check the
  sentinel never appears in the output.
- `--no-usage`: a fake file system that records opens shows that no
  transcript file was opened.
- Benchmark: generate about 50 MB of realistic lines and measure the scan.

## Phases

1. `internal/usage` with the Claude Code parser and matching, plus `--json`,
   `--list`, `--since` and `--no-usage`. Includes the privacy test.
2. TUI: asynchronous scan, badges, the preview line, the budget panel and the
   header.
3. The Codex parser (done), with usage per agent (`by_agent`, `usage_by_agent`).
4. Updates to the prune-context skill and the README (done).

Each phase can be released on its own.

## Later: observed loading

Claude Code transcripts include `attachment` records of type `instructions`
with `files[]` entries `{path, type}` (`User`, `Project`, `AutoMem`, …): the
instruction files that were actually loaded in that session. Comparing that
with AYCA's own *Startup* prediction for the same `cwd` would turn "AYCA
thinks this loads" into "this loaded in your last session", and would find
mistakes in AYCA's loading rules. The format is internal and undocumented, so
it needs its own spec and a version check.

## Decisions

- The scan is **on by default**; `--no-usage` turns it off (decided 2026-12-07).

## Open questions

1. Should items that load at startup and were never used be flagged in
   `ayca check` (if that's built) or only shown?
