package tui

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/R037/ayca/internal/budget"
	"github.com/R037/ayca/internal/discovery"
	"github.com/R037/ayca/internal/effective"
	"github.com/R037/ayca/internal/explain"
	"github.com/R037/ayca/internal/usage"
)

// usageDoneMsg carries a finished transcript scan. gen identifies the scan
// that was started for it: a result from an older generation is dropped.
type usageDoneMsg struct {
	gen int
	rep usage.Report
}

// nowFunc is the clock for relative times (replaced in tests).
var nowFunc = time.Now

// WithUsage turns on usage history: the transcripts are scanned in the
// background once the model starts (see Init), and again after every rescan.
// Without it the TUI never reads a transcript and shows no usage.
func (m Model) WithUsage(opts usage.Options) Model {
	m.usageOn = true
	m.usageOpts = opts
	m.usageGen = 1
	m.usageBusy = true
	m.loadStates = map[string]effective.State{}
	return m
}

// usageCmd scans the transcripts against res off the UI goroutine.
func usageCmd(res discovery.Result, opts usage.Options, gen int) tea.Cmd {
	return func() tea.Msg { return usageDoneMsg{gen: gen, rep: usage.Scan(res, opts)} }
}

// usageChanged redraws everything that shows usage.
func (m *Model) usageChanged() {
	m.rendered = map[string]string{}
	m.explCache = map[string]explain.Explanation{}
	m.previewID = ""
	clear(m.loadStates)
	m.layout()
}

// usageAgent is the agent whose usage is shown in the per-agent views. The
// Inventory and Filesystem views aren't per agent: they show the combined usage
// of every agent that reads the item (see usageAgentsOf).
func (m Model) usageAgent() string { return m.agent }

// usageAgentsOf lists the agents whose usage counts for it in the current
// view: the selected agent in the per-agent views, else every enabled agent
// that reads the item and has history available.
func (m Model) usageAgentsOf(it *discovery.Item) []string {
	if m.usageRep == nil || it == nil {
		return nil
	}
	var out []string
	for _, a := range m.enabledAgents() {
		if !slices.Contains(it.Agents, a) || (m.view.perAgent() && a != m.agent) {
			continue
		}
		if h, ok := m.usageRep.HistoryFor(a); ok && h.Available {
			out = append(out, a)
		}
	}
	return out
}

// usageReason is the short reason shown when an agent's history isn't available.
func usageReason(agent string, h usage.History, ok bool) string {
	switch {
	case agent == discovery.AgentCursor:
		return "not readable"
	case !ok:
		return "not scanned"
	case h.Reason != "":
		return h.Reason
	}
	return "unavailable"
}

// combinedHistory sums the history of the given agents (sessions are distinct
// per agent; From is the earliest start).
func (m Model) combinedHistory(agents []string) usage.History {
	h := usage.History{Available: len(agents) > 0}
	for _, a := range agents {
		ah, _ := m.usageRep.HistoryFor(a)
		h.Sessions += ah.Sessions
		h.Files += ah.Files
		if !ah.From.IsZero() && (h.From.IsZero() || ah.From.Before(h.From)) {
			h.From = ah.From
		}
	}
	return h
}

// usageHeader is the text of the header's usage part ("" with --no-usage).
func (m Model) usageHeader() string {
	if !m.usageOn {
		return ""
	}
	if m.usageRep == nil {
		return mutedStyle.Render("usage: ") + warnStyle.Render("scanning…")
	}
	var h usage.History
	var ok bool
	a := m.usageAgent()
	if m.view.perAgent() {
		h, ok = m.usageRep.HistoryFor(a)
	} else {
		var avail []string
		for _, e := range m.enabledAgents() {
			if eh, eok := m.usageRep.HistoryFor(e); eok && eh.Available {
				avail = append(avail, e)
			}
		}
		if len(avail) > 0 {
			h, ok = m.combinedHistory(avail), true
		} else {
			h, ok = m.usageRep.HistoryFor(a)
		}
	}
	var v string
	switch {
	case !ok || !h.Available:
		v = "n/a (" + usageReason(a, h, ok) + ")"
	case h.Sessions == 0:
		v = "no history"
	default:
		v = fmt.Sprintf("%d session%s since %s", h.Sessions, plural(h.Sessions), usage.Date(h.From))
	}
	return mutedStyle.Render("usage: ") + v
}

// itemUsage is the usage of an item for the shown agent (the combined usage
// of its agents in the views that aren't per agent). ok is false while
// scanning, with --no-usage, when no agent's history is available, and for
// items usage doesn't apply to.
func (m Model) itemUsage(it *discovery.Item) (u usage.Usage, h usage.History, ok bool) {
	if !m.usageOn || m.usageRep == nil || it == nil {
		return
	}
	agents := m.usageAgentsOf(it)
	if len(agents) == 0 {
		return
	}
	if m.view.perAgent() {
		h, _ = m.usageRep.HistoryFor(agents[0])
		u, ok = m.usageRep.For(agents[0], it.ID)
		return
	}
	h = m.combinedHistory(agents)
	u, ok = m.usageRep.ByItem[it.ID]
	return
}

// usageBadge is the tree badge: "12×", or "unused" when the history has
// sessions and the item wasn't in any.
func (m Model) usageBadge(it *discovery.Item) (text string, warn bool) {
	u, h, ok := m.itemUsage(it)
	switch {
	case !ok || h.Sessions == 0:
		return "", false
	case u.Sessions == 0:
		if _, off := m.notLoaded(it); off {
			return "", false // it can't be used, so "unused" would only be noise
		}
		return "unused", true
	}
	return fmt.Sprintf("%d×", u.Sessions), false
}

// relTime is "3d ago", or a date once it is more than 60 days back.
func relTime(t time.Time) string {
	now := nowFunc()
	if now.Sub(t) > 60*24*time.Hour {
		return usage.Date(t)
	}
	return usage.Ago(now, t)
}

func countOf(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// topNames lists up to n entries of a calls-per-name map, most used first.
func topNames(m map[string]int, n int) string {
	type kv struct {
		k string
		v int
	}
	var all []kv
	for k, v := range m {
		all = append(all, kv{k, v})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].v != all[j].v {
			return all[i].v > all[j].v
		}
		return all[i].k < all[j].k
	})
	if len(all) > n {
		all = all[:n]
	}
	var parts []string
	for _, e := range all {
		parts = append(parts, fmt.Sprintf("%s %d", e.k, e.v))
	}
	return strings.Join(parts, " · ")
}

// namesLabel names what an item's Tools map counts.
func namesLabel(it *discovery.Item) string {
	for _, a := range it.Agents {
		switch {
		case it.HasMechanism(a, discovery.MechConnectors):
			return "connectors"
		case it.HasMechanism(a, discovery.MechBundledSkills):
			return "skills"
		}
	}
	return "tools"
}

// usageAgentNames is "Claude Code and Codex" for the agents counted for it.
func (m Model) usageAgentNames(it *discovery.Item) string {
	var names []string
	for _, a := range m.usageAgentsOf(it) {
		names = append(names, explain.AgentName(a))
	}
	return strings.Join(names, " and ")
}

// usageMeta are the preview header lines for the item: the Usage line and
// an optional line with its most used tools. nil when there is nothing to show.
func (m Model) usageMeta(it *discovery.Item) []string {
	u, h, ok := m.itemUsage(it)
	if !ok {
		return nil
	}
	var main string
	switch {
	case h.Sessions == 0:
		main = "no history"
	case u.Sessions == 0 && m.isNotLoaded(it):
		st, _ := m.notLoaded(it)
		main = fmt.Sprintf("not used — %s for %s", st, m.usageAgentNames(it))
	case u.Sessions == 0:
		main = "never used (history since " + usage.Date(h.From) + ")"
	default:
		parts := []string{countOf(u.Sessions, "session"), countOf(u.Calls, "call"), "last " + relTime(u.LastUsed)}
		if it.Scope == discovery.ScopeGlobal || it.Scope == discovery.ScopeSystem {
			parts = append(parts, fmt.Sprintf("%d in this project", u.Here))
		}
		main = strings.Join(parts, " · ") + " (history since " + usage.Date(h.From) + ")"
	}
	if u.Ambiguous {
		main += mutedStyle.Render(" · ambiguous (shared name)")
	}
	if u.Inferred {
		main += mutedStyle.Render(" · inferred from SKILL.md reads")
	}
	lines := []string{labelStyle.Render("Usage") + main}
	if len(u.Tools) > 0 && u.Sessions > 0 {
		lines = append(lines, labelStyle.Render("")+namesLabel(it)+": "+topNames(u.Tools, 5))
	}
	return lines
}

// usageStrip is the usage phrase for the explanation strip's Loads line.
func (m Model) usageStrip(it *discovery.Item) string {
	u, h, ok := m.itemUsage(it)
	switch {
	case !ok || h.Sessions == 0:
		return ""
	case u.Sessions == 0:
		if _, off := m.notLoaded(it); off {
			return ""
		}
		return "unused since " + usage.Date(h.From)
	}
	return fmt.Sprintf("used in %s, last %s", countOf(u.Sessions, "session"), relTime(u.LastUsed))
}

// usageMarkdown is the "How much is it used?" section of the full explanation.
func (m Model) usageMarkdown(it *discovery.Item) string {
	u, h, ok := m.itemUsage(it)
	if !ok {
		return ""
	}
	agents := m.usageAgentsOf(it)
	names := m.usageAgentNames(it)
	var b strings.Builder
	b.WriteString("\n## How much is it used?\n\n")
	switch {
	case h.Sessions == 0:
		fmt.Fprintf(&b, "There is no %s history on disk to count from.\n", names)
	case u.Sessions == 0 && m.isNotLoaded(it):
		st, _ := m.notLoaded(it)
		fmt.Fprintf(&b, "Not used: it isn't loaded for %s (%s), so it can't be.\n", names, st)
	case u.Sessions == 0:
		fmt.Fprintf(&b, "**Unused.** It was not used in any of the %d sessions since %s.\n", h.Sessions, usage.Date(h.From))
	default:
		fmt.Fprintf(&b, "Used in **%s** (%s), last %s, first %s.", countOf(u.Sessions, "session"), countOf(u.Calls, "call"),
			relTime(u.LastUsed), relTime(u.FirstUsed))
		if it.Scope == discovery.ScopeGlobal || it.Scope == discovery.ScopeSystem {
			fmt.Fprintf(&b, " %d of those sessions were in this project.", u.Here)
		}
		b.WriteString("\n")
		if len(u.Tools) > 0 {
			fmt.Fprintf(&b, "\nMost used %s: %s.\n", namesLabel(it), topNames(u.Tools, 5))
		}
	}
	if u.Ambiguous {
		b.WriteString("\n_Ambiguous: more than one item has this name, so all of them were credited._\n")
	}
	if u.Inferred {
		b.WriteString("\n_Inferred from SKILL.md reads: Codex has no skill tool, so a use is counted when the model reads the skill's `SKILL.md`. " +
			"A skill the model applied from its description alone, without reading the file, isn't counted._\n")
	}
	note := ""
	if slices.Contains(agents, discovery.AgentClaude) {
		note = "Claude Code deletes transcripts after 30 days by default (`cleanupPeriodDays`), so \"unused\" only means \"not in the history that is left\". "
	}
	fmt.Fprintf(&b, "\n_Source: %s's session transcripts on disk, which cover history since %s (%d sessions). "+note+
		"`ayca --no-usage` skips this._\n", names, usage.Date(h.From), h.Sessions)
	return b.String()
}

// usageShownFor reports whether the budget panel has a usage column for the agent.
func (m Model) usageShownFor(agent string) bool {
	if !m.usageOn || m.usageRep == nil {
		return false
	}
	h, ok := m.usageRep.HistoryFor(agent)
	return ok && h.Available
}

// budgetUsageNote is the line under an agent's budget table: the "listed but
// never used" total, or why there is no usage.
func (m Model) budgetUsageNote(a budget.Agent) string {
	if !m.usageOn {
		return ""
	}
	if m.usageRep == nil {
		return "\n_Usage: scanning…_\n"
	}
	if m.usageShownFor(a.Agent) {
		return "\n**" + usage.UnusedLine(m.usageRep, a) + "**\n"
	}
	h, ok := m.usageRep.HistoryFor(a.Agent)
	return "\n_Usage: n/a (" + usageReason(a.Agent, h, ok) + ")_\n"
}

// notLoaded reports whether the item isn't loaded for the agents its usage
// is shown for (disabled, shadowed or not loaded), with that state. Cached: it
// is asked per row. In the views that aren't per agent, it must be off for
// every agent that reads it.
func (m Model) notLoaded(it *discovery.Item) (effective.State, bool) {
	agents := m.usageAgentsOf(it)
	if len(agents) == 0 {
		agents = []string{m.usageAgent()}
	}
	var first effective.State
	for i, a := range agents {
		st, off := m.notLoadedFor(it, a)
		if i == 0 {
			first = st
		}
		if !off {
			return st, false
		}
	}
	return first, true
}

func (m Model) notLoadedFor(it *discovery.Item, a string) (effective.State, bool) {
	key := a + "|" + it.ID
	if st, ok := m.loadStates[key]; ok {
		return st, st == effective.Disabled || st == effective.Shadowed || st == effective.NotLoaded
	}
	st := effective.Classify(it, a, effective.ContextOf(m.viewResult())).State
	if m.loadStates != nil {
		m.loadStates[key] = st
	}
	return st, st == effective.Disabled || st == effective.Shadowed || st == effective.NotLoaded
}

func (m Model) isNotLoaded(it *discovery.Item) bool {
	_, off := m.notLoaded(it)
	return off
}
