package discovery

import (
	"fmt"
	"slices"
	"strings"
)

// info adds an explanatory item for context that exists at runtime but has
// no file AYCA can read (built-in prompts, account connectors, ...).
func (c *collector) info(m Mechanism, name, markdown string, agents ...string) {
	c.via(m, func() { c.infoItem(name, markdown, agents) })
}

func (c *collector) infoItem(name, markdown string, agents []string) {
	c.add(Item{
		Name:     name,
		Category: CategoryRuntime,
		Scope:    ScopeSystem,
		Agents:   agents,
		Virtual:  true,
		Info:     markdown,
		Note:     "not inspectable from disk",
	})
}

// Claude Code's built-in skills and MCP servers have no file on disk. The
// lists below are as of Claude Code 2.1.337 and vary by version.
var (
	// BundledSkillsListed are the bundled skills whose names and descriptions
	// are listed in context at startup.
	BundledSkillsListed = []string{
		"claude-api", "claude-approvals", "claude-in-chrome", "code-review", "dataviz",
		"fewer-permission-prompts", "init", "keybindings-help", "loop", "plugin-authoring", "run",
		"schedule", "security-review", "ship-local", "simplify", "steward", "update-config",
	}
	// BundledSkillsTyped are bundled skills you can only run by typing /name;
	// they are not listed.
	BundledSkillsTyped = []string{"design", "skill-doctor"}
	// BuiltinMCPServers are MCP servers Claude Code provides itself, with
	// what they are.
	BuiltinMCPServers = []struct{ Name, What string }{
		{"claude-in-chrome", "the Chrome extension, turned on with `/chrome` or `--chrome`"},
		{"claude-artifacts", "artifact publishing tools"},
	}
)

// IsBundledSkill reports whether name is a known bundled skill (listed or
// typed-only).
func IsBundledSkill(name string) bool {
	return slices.Contains(BundledSkillsListed, name) || slices.Contains(BundledSkillsTyped, name)
}

// IsBuiltinMCPServer reports whether name is a known built-in MCP server.
func IsBuiltinMCPServer(name string) bool {
	for _, s := range BuiltinMCPServers {
		if s.Name == name {
			return true
		}
	}
	return false
}

func claudeRuntime(c *collector, s claudeSettings, claudeJSON map[string]any) {
	style := "default"
	if s.outputStyle != "" {
		style = s.outputStyle
	}
	c.info(MechBuiltinPrompt, "Claude Code system prompt", fmt.Sprintf(`# Claude Code system prompt

Claude Code sends its own system prompt with every request: how to behave, how
to use tools, and the definitions of every built-in tool plus every connected
MCP tool. It ships inside the Claude Code program and changes between
versions, so there's no file to show.

- **Output style:** %s. A custom output style (see *Output styles*) replaces
  the parts of the system prompt about software engineering.
- **Skills, subagents and commands:** their names and descriptions are listed
  in context so Claude can pick them. The full content loads only when one is
  used.
- **Launch flags:** `+"`--system-prompt`, `--append-system-prompt`"+` (and their
  `+"`-file`"+` variants) replace or extend it for a single run.
`, style), AgentClaude)

	c.info(MechSessionEnv, "Session environment", `# Session environment

When a session starts, Claude Code adds facts about the environment, such as:

- the working directory, and whether it's a git repository
- platform, OS version and shell
- today's date and the model in use
- a snapshot of `+"`git status`"+` and recent commits

These are computed fresh for every session. Directories added with
`+"`--add-dir`"+` or `+"`/add-dir`"+` also become accessible. Whether their CLAUDE.md
files load depends on the Claude Code version and settings.
`, AgentClaude)

	var b strings.Builder
	b.WriteString(`# claude.ai connectors

When you sign in to Claude Code with a claude.ai account, the connectors
enabled on that account (Gmail, Google Drive, Notion, Slack, ...) can be added
as MCP servers in every session. Their tools then appear in the system prompt.

They're configured in your claude.ai account, not in a local file, so AYCA
can't list which are active. Check ` + "`/mcp`" + ` inside Claude Code, or
claude.ai → Settings → Connectors.
`)
	if seen, ok := claudeJSON["claudeAiMcpEverConnected"].([]any); ok && len(seen) > 0 {
		b.WriteString("\n## Seen on this machine before\n\nFrom `~/.claude.json`. This is a history list: a connector here may since have been disconnected.\n\n")
		for _, v := range seen {
			if name, ok := v.(string); ok {
				fmt.Fprintf(&b, "- %s\n", name)
			}
		}
	}
	c.info(MechConnectors, "claude.ai connectors", b.String(), AgentClaude)

	var bs strings.Builder
	bs.WriteString(`# Claude Code bundled skills

Claude Code ships with skills that have no file on disk, so AYCA can't read
them. Their names and descriptions are listed in context at the start of every
session, like your own skills. AYCA doesn't size them.

The list below is as of Claude Code 2.1.337 and varies by version.

## Listed at startup

`)
	for _, n := range BundledSkillsListed {
		fmt.Fprintf(&bs, "- %s%s\n", n, overrideTag(s, n))
	}
	bs.WriteString("\n## Typed only (`/name`, not listed)\n\n")
	for _, n := range BundledSkillsTyped {
		fmt.Fprintf(&bs, "- %s%s\n", n, overrideTag(s, n))
	}
	c.info(MechBundledSkills, "Claude Code bundled skills", bs.String(), AgentClaude)

	var ms strings.Builder
	ms.WriteString(`# Claude Code built-in MCP servers

Claude Code provides some MCP servers itself. They aren't configured in any
file AYCA reads, so they don't show up under MCP servers. Their tools can
appear in the system prompt, though Claude Code may defer their definitions
(tool search). Whether they're active depends on your setup.

The list below is as of Claude Code 2.1.337 and varies by version.

`)
	for _, srv := range BuiltinMCPServers {
		fmt.Fprintf(&ms, "- **%s:** %s\n", srv.Name, srv.What)
	}
	c.info(MechBuiltinMCP, "Claude Code built-in MCP servers", ms.String(), AgentClaude)

	c.info(MechLaunchFlags, "Launch flags & hook output", `# Launch flags & hook output

Some context is decided each time Claude Code starts, so AYCA can't see it:

- **Flags:** `+"`--append-system-prompt`, `--system-prompt`, `--mcp-config`, `--strict-mcp-config`, `--settings`, `--agents`, `--plugin-dir`, `--add-dir`"+`
- **Environment variables**, such as `+"`CLAUDE_CONFIG_DIR`"+` (AYCA honours this one
  if it's set in the shell you start AYCA from)
- **Hook output:** SessionStart and UserPromptSubmit hooks print text that's
  added to the context. AYCA shows which hooks exist and the scripts they run
  (see *Hooks*), but never runs them, so it can't show their output.
`, AgentClaude)
}

// overrideTag marks a bundled skill that skillOverrides sets.
func overrideTag(s claudeSettings, name string) string {
	ov, ok := s.skillOverrides[name]
	switch {
	case !ok:
		return ""
	case ov.value == "off":
		return " (turned off by skillOverrides)"
	}
	return " (skillOverrides sets " + ov.value + ", not modelled)"
}
