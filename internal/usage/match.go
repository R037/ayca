package usage

import (
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/R037/ayca/internal/discovery"
	"github.com/R037/ayca/internal/frontmatter"
)

// Built-in subagent types of Claude Code. They aren't items on disk.
var builtinSubagents = map[string]bool{
	"general-purpose": true, "Explore": true, "Plan": true, "statusline-setup": true,
	"claude-code-guide": true, "output-style-setup": true, "fork": true, "claude": true, "web-fetch": true,
}

// Built-in slash commands of Claude Code. They aren't items on disk and
// aren't reported as unmatched. Names that are bundled skills (init,
// security-review, ...) are credited to the bundled-skills item instead.
var builtinCommands = func() map[string]bool {
	m := map[string]bool{}
	for _, c := range strings.Fields(`add-dir agents bug clear color compact config context copy cost
		diff doctor effort exit export fast feedback help hooks ide install-github-app keybindings login
		logout mcp memory model output-style permissions plugin plugins pr-comments privacy-settings quit
		release-notes remote-control rename restart resume review rewind status statusline
		tasks terminal-setup theme todos upgrade usage vim voice web-setup bashes branch btw chrome
		desktop extra-usage insights loop mobile passes rate-limits schedule stats stickers think-back
		fork`) {
		m[c] = true
	}
	return m
}()

var nonServerChar = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// normServer is how Claude Code turns a server name into the part of a tool
// name between "mcp__" and the tool: every character outside [A-Za-z0-9_-]
// becomes "_".
func normServer(s string) string { return nonServerChar.ReplaceAllString(s, "_") }

const connectorPrefix = "claude_ai_"

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// claudeProjectKey is how Claude Code names a project's folder under
// ~/.claude/projects (the same rule as in discovery).
func claudeProjectKey(dir string) string { return nonAlnum.ReplaceAllString(dir, "-") }

func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// splitMCP splits "<server>__<tool>". The server name is normalised, so it can
// contain "__" itself (a connector called "Foo [beta]" becomes "Foo__beta_").
// A configured server name that fits wins (the longest one); a claude.ai
// connector splits at the last "__"; anything else at the first.
func splitMCP(rest string, known []string) (server, tool string) {
	best := ""
	for _, k := range known {
		if len(k) > len(best) && strings.HasPrefix(rest, k+"__") && len(rest) > len(k)+2 {
			best = k
		}
	}
	if best != "" {
		return best, rest[len(best)+2:]
	}
	// Positions of "__" that are followed by something other than "_".
	cut := -1
	for i := 0; i+2 < len(rest); i++ {
		if rest[i] == '_' && rest[i+1] == '_' && rest[i+2] != '_' {
			if cut < 0 || strings.HasPrefix(rest, connectorPrefix) {
				cut = i
			}
		}
	}
	if cut < 0 {
		return rest, ""
	}
	return rest[:cut], rest[cut+2:]
}

// ---------------------------------------------------------------- targets

// target is one discovered item that can be credited with usage.
type target struct {
	id        string
	kind      string
	names     []string
	provider  string // "plugin:<name>" or ""
	scope     discovery.Scope
	connector bool // the claude.ai connectors runtime item
	bundled   bool // the Claude Code bundled skills runtime item
	builtin   bool // the Claude Code built-in MCP servers runtime item
	inferred  bool // Codex skill: found through SKILL.md reads
	acc       acc
}

// collectTargets lists the items of agent that usage can be matched to.
func collectTargets(items []discovery.Item, agent string) []*target {
	var out []*target
	var walk func(it *discovery.Item, root *discovery.Item, rel []string)
	file := func(it *discovery.Item, root *discovery.Item, rel []string, kind string) {
		stem := strings.TrimSuffix(it.Name, filepath.Ext(it.Name))
		names := []string{stem}
		if len(rel) > 0 {
			names = append(names, strings.Join(append(slices.Clone(rel), stem), ":"))
		}
		if n := frontmatter.Map(readFields(it.Path))["name"]; n != "" {
			names = append(names, n)
		}
		out = append(out, &target{id: it.ID, kind: kind, names: uniq(names), provider: providerFor(root, agent), scope: root.Scope})
	}
	walk = func(it *discovery.Item, root *discovery.Item, rel []string) {
		kind := KindSubagent
		if root.Category == discovery.CategoryCommand {
			kind = KindCommand
		}
		if it.Missing || it.Cycle {
			return
		}
		if it.IsDir {
			sub := rel
			if it != root {
				sub = append(slices.Clone(rel), strings.TrimSuffix(it.Name, "/"))
			}
			for i := range it.Children {
				walk(&it.Children[i], root, sub)
			}
			return
		}
		file(it, root, rel, kind)
	}
	for i := range items {
		it := &items[i]
		if !slices.Contains(it.Agents, agent) || it.Missing {
			continue
		}
		switch {
		case it.Category == discovery.CategorySkill && it.IsDir:
			// InvokeName is the qualified name of a synced skill
			// (anthropic-skills:pdf), which Claude Code invokes it by.
			names := []string{it.InvokeName, it.Name}
			if n := frontmatter.Map(readFields(filepath.Join(it.Path, "SKILL.md")))["name"]; n != "" {
				names = append(names, n)
			}
			out = append(out, &target{id: it.ID, kind: KindSkill, names: uniq(names), provider: providerFor(it, agent), scope: it.Scope})
		case it.Category == discovery.CategoryAgent && agent == discovery.AgentCodex:
			// Codex has no subagent files: nothing to credit.
		case it.Category == discovery.CategoryAgent || it.Category == discovery.CategoryCommand:
			walk(it, it, nil)
		case it.Category == discovery.CategoryMCP && it.Virtual:
			names := []string{normServer(it.Name)}
			prov := providerFor(it, agent)
			if p, ok := strings.CutPrefix(prov, "plugin:"); ok {
				names = append(names, "plugin_"+normServer(p)+"_"+normServer(it.Name))
			}
			out = append(out, &target{id: it.ID, kind: KindMCP, names: uniq(names), provider: prov, scope: it.Scope})
		case it.Category == discovery.CategoryRuntime && agent == discovery.AgentClaude && it.HasMechanism(agent, discovery.MechConnectors):
			out = append(out, &target{id: it.ID, kind: KindMCP, scope: it.Scope, connector: true})
		case it.Category == discovery.CategoryRuntime && agent == discovery.AgentClaude && it.HasMechanism(agent, discovery.MechBundledSkills):
			out = append(out, &target{id: it.ID, kind: KindSkill, scope: it.Scope, bundled: true})
		case it.Category == discovery.CategoryRuntime && agent == discovery.AgentClaude && it.HasMechanism(agent, discovery.MechBuiltinMCP):
			out = append(out, &target{id: it.ID, kind: KindMCP, scope: it.Scope, builtin: true})
		}
	}
	return out
}

func readFields(path string) []frontmatter.Field {
	f, _ := frontmatter.ReadFile(path)
	return f
}

func providerFor(it *discovery.Item, agent string) string {
	for _, f := range it.FindingsFor(agent) {
		if f.Provider != "" {
			return f.Provider
		}
	}
	return ""
}

func uniq(s []string) []string {
	var out []string
	for _, x := range s {
		if x != "" && !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

type index map[string][]*target // name -> items

func buildIndex(ts []*target, kinds ...string) index {
	idx := index{}
	for _, t := range ts {
		if !slices.Contains(kinds, t.kind) {
			continue
		}
		for _, n := range t.names {
			idx[n] = append(idx[n], t)
		}
	}
	return idx
}

// find matches a skill, subagent or command name. An exact name wins (this
// is how a synced skill's qualified name, "anthropic-skills:pdf", matches).
// Otherwise a plugin prefix ("plugin:name") is tried against the plugin's own
// items first, then the bare name.
func (idx index) find(name string) []*target {
	if ts := idx[name]; len(ts) > 0 {
		return ts
	}
	p, rest, ok := strings.Cut(name, ":")
	if !ok {
		return nil
	}
	var own []*target
	for _, t := range idx[rest] {
		if t.provider == "plugin:"+p {
			own = append(own, t)
		}
	}
	if len(own) > 0 {
		return own
	}
	return idx[rest]
}

// ---------------------------------------------------------------- aggregation

// side sums the uses of one name, either over all projects or inside the
// project root.
type side struct {
	sessions map[string]struct{}
	calls    int
	first    time.Time
	last     time.Time
	tools    map[string]int
}

func (s *side) addUse(u Use) {
	if s.sessions == nil {
		s.sessions = map[string]struct{}{}
	}
	s.sessions[u.Session] = struct{}{}
	s.calls++
	s.stretch(u.Time, u.Time)
	if u.Tool != "" {
		if s.tools == nil {
			s.tools = map[string]int{}
		}
		s.tools[u.Tool]++
	}
}

func (s *side) stretch(first, last time.Time) {
	if !first.IsZero() && (s.first.IsZero() || first.Before(s.first)) {
		s.first = first
	}
	if last.After(s.last) {
		s.last = last
	}
}

// merge adds o. toolAs, when set, records o's calls as one "tool" of that name
// (used for claude.ai connectors).
func (s *side) merge(o *side, toolAs string) {
	if s.sessions == nil {
		s.sessions = map[string]struct{}{}
	}
	for k := range o.sessions {
		s.sessions[k] = struct{}{}
	}
	s.calls += o.calls
	s.stretch(o.first, o.last)
	if toolAs != "" {
		if s.tools == nil {
			s.tools = map[string]int{}
		}
		s.tools[toolAs] += o.calls
		return
	}
	if len(o.tools) > 0 {
		if s.tools == nil {
			s.tools = map[string]int{}
		}
		for k, v := range o.tools {
			s.tools[k] += v
		}
	}
}

type acc struct {
	all, here side
	ambiguous bool
}

type group struct {
	kind, name string
	builtin    bool // Codex: calls of its own "codex" resource server
	all, here  side
}

func (t *target) usage() Usage {
	// Items that load everywhere count all projects; the others only
	// count the project they belong to.
	global := t.scope == discovery.ScopeGlobal || t.scope == discovery.ScopeSystem
	main := &t.acc.here
	if global {
		main = &t.acc.all
	}
	u := Usage{
		Sessions: len(main.sessions), Calls: main.calls, Here: len(t.acc.here.sessions),
		FirstUsed: main.first, LastUsed: main.last, Ambiguous: t.acc.ambiguous,
		Inferred: t.inferred,
	}
	if len(main.tools) > 0 {
		u.Tools = main.tools
	}
	return u
}

// ---------------------------------------------------------------- matching

// projectMatcher says whether a use happened inside the project root.
type projectMatcher struct {
	roots  []string // the root and its resolved form
	key    string
	cache  map[string]bool
	rcache map[string]string
}

func newProjectMatcher(root string) *projectMatcher {
	roots := []string{filepath.Clean(root)}
	if r := realPath(root); r != roots[0] {
		roots = append(roots, r)
	}
	return &projectMatcher{roots: roots, key: claudeProjectKey(roots[0]), cache: map[string]bool{}, rcache: map[string]string{}}
}

func within(dir, root string) bool {
	return dir == root || strings.HasPrefix(dir, strings.TrimSuffix(root, "/")+"/")
}

func (m *projectMatcher) inside(u Use) bool {
	if u.Cwd == "" {
		// Best effort: the folder name can't be reversed, but it can be
		// compared with the project's own folder name.
		return u.folder == m.key || strings.HasPrefix(u.folder, m.key+"-")
	}
	if v, ok := m.cache[u.Cwd]; ok {
		return v
	}
	cwd := filepath.Clean(u.Cwd)
	res, ok := m.rcache[cwd]
	if !ok {
		res = realPath(cwd)
		m.rcache[cwd] = res
	}
	v := false
	for _, r := range m.roots {
		if within(cwd, r) || within(res, r) {
			v = true
		}
	}
	m.cache[u.Cwd] = v
	return v
}

func scanClaude(res discovery.Result, opts Options, rep *Report) {
	cs := readClaude(res.Env.ClaudeDir, opts.Since)
	rep.Warnings = append(rep.Warnings, cs.warns...)
	h := cs.history

	pm := newProjectMatcher(res.Env.ProjectRoot)
	targets := collectTargets(res.Items, discovery.AgentClaude)
	var known []string
	for _, t := range targets {
		if t.kind == KindMCP {
			known = append(known, t.names...)
		}
	}
	groups := map[string]*group{}
	var order []*group
	for _, u := range cs.uses {
		if u.Kind == KindMCP {
			u.Name, u.Tool = splitMCP(u.Name, known)
		}
		k := u.Kind + "\x00" + u.Name
		g := groups[k]
		if g == nil {
			g = &group{kind: u.Kind, name: u.Name}
			groups[k] = g
			order = append(order, g)
		}
		g.all.addUse(u)
		if pm.inside(u) {
			g.here.addUse(u)
		}
	}

	skills := buildIndex(targets, KindSkill)
	agents := buildIndex(targets, KindSubagent)
	commands := buildIndex(targets, KindCommand)
	servers := buildIndex(targets, KindMCP)
	var connectors, bundled, builtinMCP *target
	for _, t := range targets {
		switch {
		case t.connector:
			connectors = t
		case t.bundled:
			bundled = t
		case t.builtin:
			builtinMCP = t
		}
	}
	// bundledName is the bare name of a skill or command that is a Claude
	// Code bundled skill ("" when it is not one). Items on disk are tried
	// first, so a skill of the same name on disk wins.
	bundledName := func(name string) string {
		if i := strings.LastIndex(name, ":"); i >= 0 {
			name = name[i+1:]
		}
		if bundled != nil && discovery.IsBundledSkill(name) {
			return name
		}
		return ""
	}

	credit := creditTargets
	unmatched := func(g *group) {
		rep.Unmatched = append(rep.Unmatched, Unmatched{
			Agent: discovery.AgentClaude, Kind: g.kind, Name: g.name,
			Sessions: len(g.all.sessions), Calls: g.all.calls, LastUsed: g.all.last,
		})
	}

	for _, g := range order {
		switch g.kind {
		case KindSkill:
			if ts := skills.find(g.name); len(ts) > 0 {
				credit(ts, g, "")
			} else if n := bundledName(g.name); n != "" {
				credit([]*target{bundled}, g, n)
			} else {
				unmatched(g)
			}
		case KindSubagent:
			switch ts := agents.find(g.name); {
			case len(ts) > 0:
				credit(ts, g, "")
			case builtinSubagents[g.name]:
				if h.Builtin == nil {
					h.Builtin = map[string]int{}
				}
				h.Builtin[g.name] = len(g.all.sessions)
			default:
				unmatched(g)
			}
		case KindCommand:
			if ts := commands.find(g.name); len(ts) > 0 {
				credit(ts, g, "")
			} else if ts := skills.find(g.name); len(ts) > 0 {
				credit(ts, g, "")
			} else if n := bundledName(g.name); n != "" {
				credit([]*target{bundled}, g, n)
			} else if !builtinCommands[g.name] && !strings.HasPrefix(g.name, "mcp__") {
				unmatched(g)
			}
		case KindMCP:
			if name, ok := strings.CutPrefix(g.name, connectorPrefix); ok && connectors != nil {
				credit([]*target{connectors}, g, name)
			} else if ts := servers.find(g.name); len(ts) > 0 {
				credit(ts, g, "")
			} else if builtinMCP != nil && discovery.IsBuiltinMCPServer(g.name) {
				credit([]*target{builtinMCP}, g, g.name)
			} else {
				unmatched(g)
			}
		}
	}

	rep.finish(discovery.AgentClaude, targets)
	rep.History = append(rep.History, h)
}

// finish stores the usage of an agent's targets and orders the unmatched list.
func (rep *Report) finish(agent string, targets []*target) {
	m := rep.ByAgent[agent]
	if m == nil {
		m = map[string]Usage{}
		rep.ByAgent[agent] = m
	}
	for _, t := range targets {
		m[t.id] = t.usage()
	}
	sort.SliceStable(rep.Unmatched, func(i, j int) bool {
		a, b := rep.Unmatched[i], rep.Unmatched[j]
		if a.Sessions != b.Sessions {
			return a.Sessions > b.Sessions
		}
		return a.Agent+a.Kind+a.Name < b.Agent+b.Kind+b.Name
	})
}

// creditTargets adds a group's uses to the targets. toolAs, when set, records
// the calls as one "tool" of that name (claude.ai connectors).
func creditTargets(ts []*target, g *group, toolAs string) {
	for _, t := range ts {
		t.acc.all.merge(&g.all, toolAs)
		t.acc.here.merge(&g.here, toolAs)
		if len(ts) > 1 {
			t.acc.ambiguous = true
		}
	}
}
