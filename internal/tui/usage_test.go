package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/R037/ayca/internal/discovery"
	"github.com/R037/ayca/internal/testfixture"
	"github.com/R037/ayca/internal/usage"
)

// findItem returns the first item (at any depth) with the given name.
func findItem(items []discovery.Item, name string) *discovery.Item {
	for i := range items {
		if items[i].Name == name {
			return &items[i]
		}
		if c := findItem(items[i].Children, name); c != nil {
			return c
		}
	}
	return nil
}

// synth builds a synthetic report: frontend-design used, pdf and ship unused.
func synth(m Model, sessions int) usage.Report {
	now := time.Now()
	rep := usage.Report{ByItem: map[string]usage.Usage{}, ByAgent: map[string]map[string]usage.Usage{discovery.AgentClaude: {}}}
	h := usage.History{Agent: discovery.AgentClaude, Available: true, Sessions: sessions, Files: 3,
		From: now.AddDate(0, 0, -30), To: now}
	rep.History = []usage.History{h,
		{Agent: discovery.AgentCursor, Reason: usage.CursorReason}}
	for _, n := range []string{"frontend-design", "pdf", "reviewer.md", "ship.md", "linear"} {
		it := findItem(m.base.Items, n)
		if it == nil {
			continue
		}
		u := usage.Usage{}
		if n == "frontend-design" {
			u = usage.Usage{Sessions: 12, Calls: 31, Here: 4, FirstUsed: now.AddDate(0, 0, -20), LastUsed: now.Add(-72 * time.Hour)}
		}
		if n == "linear" {
			u = usage.Usage{Sessions: 5, Calls: 9, Here: 1, LastUsed: now.Add(-2 * time.Hour), Tools: map[string]int{"list_issues": 6, "get_issue": 3}}
		}
		rep.ByItem[it.ID] = u
		rep.ByAgent[discovery.AgentClaude][it.ID] = u
	}
	return rep
}

func withUsage(t *testing.T, w, h int, agents ...string) Model {
	t.Helper()
	m, _ := fx(t, "", w, h, agents...)
	return m.WithUsage(usage.Options{})
}

func deliver(m Model, rep usage.Report) Model {
	next, _ := m.Update(usageDoneMsg{gen: m.usageGen, rep: rep})
	return next.(Model)
}

func TestUsageScanningThenBadges(t *testing.T) {
	m := withUsage(t, 260, 40)
	m = key(m, "1")
	m = expandAll(m)
	out := text(m)
	if !strings.Contains(out, "usage: scanning…") {
		t.Errorf("header should say scanning:\n%s", out)
	}
	if strings.Contains(out, "12×") || strings.Contains(out, "unused") {
		t.Errorf("no badges while scanning:\n%s", out)
	}
	m = deliver(m, synth(m, 32))
	m = expandAll(m)
	out = text(m)
	if !strings.Contains(out, "usage: 32 sessions since") {
		t.Errorf("header after scan:\n%s", out)
	}
	if !strings.Contains(out, "frontend-design 12×") || !strings.Contains(out, "pdf unused") {
		t.Errorf("badges missing:\n%s", out)
	}
	m = selectNode(t, m, itemNamed("frontend-design"))
	out = text(m)
	for _, want := range []string{"Usage", "12 sessions · 31 calls · last 3d ago · 4 in this project (history since", "used in 12 sessions, last 3d ago"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	md := m.explainMarkdown()
	for _, want := range []string{"## How much is it used?", "Used in **12 sessions** (31 calls)", "30 days by default", "--no-usage"} {
		if !strings.Contains(md, want) {
			t.Errorf("explanation missing %q:\n%s", want, md)
		}
	}
	m = key(m, "e")
	if !strings.Contains(text(m), "Explanation") {
		t.Error("e should open the explanation")
	}
	m = key(m, "e")
	m = selectNode(t, m, itemNamed("pdf"))
	if out = text(m); !strings.Contains(out, "never used (history since") || !strings.Contains(out, "unused since") {
		t.Errorf("unused pdf:\n%s", out)
	}
}

func TestUsageMCPToolsLine(t *testing.T) {
	m := withUsage(t, 260, 40)
	m = deliver(m, synth(m, 32))
	m = key(m, "1")
	m = expandAll(m)
	m = selectNode(t, m, itemNamed("linear"))
	if out := text(m); !strings.Contains(out, "tools: list_issues 6 · get_issue 3") {
		t.Errorf("tools line missing:\n%s", out)
	}
}

func TestUsageStaleResultIgnored(t *testing.T) {
	m := withUsage(t, 260, 40)
	m = deliver(m, synth(m, 32))
	old := m.usageGen
	m = key(m, "r") // drains: rescan, then a new scan with a newer generation
	if m.usageGen <= old {
		t.Fatalf("generation should advance (%d -> %d)", old, m.usageGen)
	}
	next, _ := m.Update(usageDoneMsg{gen: old, rep: synth(m, 999)})
	m = next.(Model)
	if m.usageRep != nil && m.usageRep.History[0].Sessions == 999 {
		t.Error("a stale result must be ignored")
	}
}

func TestUsageStaleWhileRescanning(t *testing.T) {
	m := withUsage(t, 260, 40)
	m = deliver(m, synth(m, 32))
	old := m.usageGen
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")}) // not drained
	m = next.(Model)
	if m.usageRep != nil || !strings.Contains(text(m), "usage: scanning…") {
		t.Errorf("r should clear usage and show scanning:\n%s", text(m))
	}
	next, _ = m.Update(usageDoneMsg{gen: old, rep: synth(m, 32)})
	if next.(Model).usageRep != nil {
		t.Error("result of the scan before r must be dropped")
	}
}

func TestUsageOffShowsNothing(t *testing.T) {
	m, _ := fx(t, "", 140, 40)
	if m.Init() != nil {
		t.Error("without WithUsage Init must start no command")
	}
	m = expandAll(m)
	out := text(m)
	if strings.Contains(out, "usage:") || strings.Contains(out, "unused") {
		t.Errorf("no usage UI expected:\n%s", out)
	}
	next, _ := m.Update(usageDoneMsg{gen: 0, rep: synth(m, 5)})
	if next.(Model).usageRep != nil {
		t.Error("usage off must ignore results")
	}
	m = key(m, "r")
	if m.usageRep != nil || strings.Contains(text(m), "usage:") {
		t.Error("rescan must not start usage")
	}
}

func TestUsageInitStartsScan(t *testing.T) {
	m, _ := fx(t, "", 140, 40)
	m = m.WithUsage(usage.Options{})
	if m.Init() == nil {
		t.Fatal("Init should return the scan command")
	}
	m = drain(m, m.Init())
	if m.usageRep == nil || strings.Contains(text(m), "scanning…") && m.usageBusy {
		t.Errorf("the scan result should have arrived:\n%s", text(m))
	}
}

func TestUsageEmptyAndUnavailable(t *testing.T) {
	m := withUsage(t, 260, 40)
	m = key(m, "1")
	m = deliver(m, synth(m, 0))
	m = expandAll(m)
	out := text(m)
	if strings.Contains(out, "unused") || strings.Contains(out, "12×") || !strings.Contains(out, "usage: no history") {
		t.Errorf("empty history: header only, no badges:\n%s", out)
	}
	m = selectNode(t, m, itemNamed("pdf"))
	if !strings.Contains(text(m), "no history") {
		t.Errorf("preview should say no history:\n%s", text(m))
	}

	m = deliver(m, synth(m, 10))
	m = key(m, "a") // Codex
	for m.agent != discovery.AgentCodex {
		m = key(m, "a")
	}
	m = expandAll(m)
	out = text(m)
	if !strings.Contains(out, "usage: n/a (not scanned)") || strings.Contains(out, "unused") {
		t.Errorf("codex:\n%s", out)
	}
	for m.agent != discovery.AgentCursor {
		m = key(m, "a")
	}
	if out = text(m); !strings.Contains(out, "usage: n/a (not readable)") || strings.Contains(out, "unused") {
		t.Errorf("cursor:\n%s", out)
	}
	// Inventory is not per agent: it uses the Claude Code usage.
	m = key(m, "4")
	m = expandAll(m)
	if out = text(m); !strings.Contains(out, "usage: 10 sessions") {
		t.Errorf("inventory header uses Claude usage:\n%s", out)
	}
	if b, _ := m.usageBadge(findItem(m.base.Items, "frontend-design")); b != "12×" {
		t.Errorf("inventory badge = %q, want 12×", b)
	}
}

func TestUsageBudgetPanel(t *testing.T) {
	m := withUsage(t, 260, 50)
	m = deliver(m, synth(m, 32))
	m = key(m, "c")
	out := text(m)
	if !strings.Contains(out, "Used") || !strings.Contains(out, "listed but never used:") || !strings.Contains(out, "history since") {
		t.Errorf("budget panel:\n%s", out)
	}
	if !strings.Contains(out, "12 sessions · 3d ago") {
		t.Errorf("usage column missing:\n%s", out)
	}
}

func TestUsageSurvivesWorkingDirChange(t *testing.T) {
	m := withUsage(t, 260, 40)
	m = deliver(m, synth(m, 32))
	m = key(m, "d")
	for i, d := range m.picker.dirs {
		if strings.HasSuffix(d, "services/api") {
			m.picker.cur = i
		}
	}
	gen := m.usageGen
	m = key(m, "enter")
	if m.usageGen != gen || m.usageRep == nil {
		t.Fatal("changing the working directory must not rescan transcripts")
	}
	m = key(m, "1")
	m = expandAll(m)
	if !strings.Contains(text(m), "frontend-design 12×") {
		t.Errorf("badge lost after d:\n%s", text(m))
	}
}

// Item IDs are paths, so an item found from the launch directory and from a
// subdirectory has the same ID.
func TestItemIDsStableAcrossWorkingDirs(t *testing.T) {
	f := testfixture.New(t)
	root := discovery.Discover(f.Env(f.Project), nil)
	sub := discovery.Discover(f.Env(f.P("services/api")), nil)
	ids := map[string]bool{}
	var collect func(items []discovery.Item)
	collect = func(items []discovery.Item) {
		for i := range items {
			ids[items[i].ID] = true
			collect(items[i].Children)
		}
	}
	collect(root.Items)
	checked := 0
	var check func(items []discovery.Item)
	check = func(items []discovery.Item) {
		for i := range items {
			it := &items[i]
			switch it.Category {
			case discovery.CategorySkill, discovery.CategoryAgent, discovery.CategoryCommand, discovery.CategoryMCP, discovery.CategoryRuntime:
				if it.Scope == discovery.ScopeGlobal || it.Scope == discovery.ScopeSystem {
					checked++
					if !ids[it.ID] {
						t.Errorf("%s (%s) has a different ID from the launch directory", it.Name, it.ID)
					}
				}
			}
			check(it.Children)
		}
	}
	check(sub.Items)
	if checked == 0 {
		t.Fatal("nothing checked")
	}
}

func TestUsageBadgeNarrow(t *testing.T) {
	m := withUsage(t, 50, 24)
	m = deliver(m, synth(m, 32))
	m = key(m, "1")
	m = expandAll(m)
	checkFit(t, m, 50, 24)
	m2 := withUsage(t, 100, 30)
	m2 = deliver(m2, synth(m2, 32))
	checkFit(t, m2, 100, 30)
}

// An item the agent doesn't load can't be used: no "unused" noise for it,
// but a count stays when it was used before it was turned off.
func TestUsageNotLoadedItems(t *testing.T) {
	m := withUsage(t, 260, 40)
	m = key(m, "1")
	m = deliver(m, synth(m, 32))
	// Mark both skills disabled for Claude Code (as skillOverrides would).
	for _, n := range []string{"pdf", "frontend-design"} {
		m.loadStates[discovery.AgentClaude+"|"+findItem(m.base.Items, n).ID] = "disabled"
	}
	m = expandAll(m)
	out := text(m)
	if strings.Contains(out, "pdf unused") || !strings.Contains(out, "frontend-design 12×") {
		t.Errorf("badges:\n%s", out)
	}
	m = selectNode(t, m, itemNamed("pdf"))
	if strings.Contains(text(m), "unused since") {
		t.Errorf("strip should not say unused since:\n%s", text(m))
	}
	if !strings.Contains(text(m), "not used — disabled for Claude Code") || strings.Contains(text(m), "never used (history") {
		t.Errorf("Usage line:\n%s", text(m))
	}
	md := m.explainMarkdown()
	if !strings.Contains(md, "Not used: it isn't loaded for Claude Code (disabled), so it can't be.") || strings.Contains(md, "**Unused.**") {
		t.Errorf("explanation:\n%s", md)
	}
	m = selectNode(t, m, itemNamed("frontend-design"))
	if !strings.Contains(text(m), "12 sessions · 31 calls") {
		t.Errorf("Usage line should stay for a used item:\n%s", text(m))
	}
	if !strings.Contains(text(m), "used in 12 sessions, last 3d ago") || !strings.Contains(m.explainMarkdown(), "Used in **12 sessions**") {
		t.Errorf("used-before-disabled should keep the count:\n%s", text(m))
	}
}

// Every meta line keeps a space between its label and value.
func TestMetaLabelsKeepAGap(t *testing.T) {
	m, _ := fx(t, "", 140, 40)
	m = key(m, "1")
	m = expandAll(m)
	m = selectNode(t, m, itemNamed("pdf"))
	m.selected().Item.InvokeName = "anthropic-skills:pdf"
	m.previewID = ""
	c, _ := m.document()
	for _, l := range m.docMeta(c, 120) {
		if strings.Contains(ansi.Strip(l), "Listed as") || strings.Contains(ansi.Strip(l), "asanthropic") {
			t.Errorf("label runs into value: %q", ansi.Strip(l))
		}
	}
	var found bool
	for _, l := range m.docMeta(c, 120) {
		if strings.HasPrefix(ansi.Strip(l), "Listed   as anthropic-skills:pdf") {
			found = true
		}
	}
	if !found {
		t.Errorf("Listed line missing or misaligned: %q", m.docMeta(c, 120))
	}
}

// An item read by both agents: the per-agent views show that agent's usage,
// the Inventory the combined usage, and Codex skill use is marked inferred.
func TestUsagePerAgentCodex(t *testing.T) {
	m := withUsage(t, 260, 50)
	rep := synth(m, 32)
	now := time.Now()
	pdf := findItem(m.base.Items, "pdf")
	cl := usage.Usage{Sessions: 12, Calls: 20, Here: 2, FirstUsed: now.AddDate(0, 0, -20), LastUsed: now.Add(-72 * time.Hour)}
	cx := usage.Usage{Sessions: 3, Calls: 4, Here: 1, FirstUsed: now.AddDate(0, 0, -5), LastUsed: now.Add(-2 * time.Hour), Inferred: true}
	rep.ByAgent[discovery.AgentClaude][pdf.ID] = cl
	rep.ByAgent[discovery.AgentCodex] = map[string]usage.Usage{pdf.ID: cx}
	rep.ByItem[pdf.ID] = usage.Usage{Sessions: 15, Calls: 24, Here: 3, FirstUsed: cl.FirstUsed, LastUsed: cx.LastUsed, Inferred: true}
	rep.History = append(rep.History, usage.History{Agent: discovery.AgentCodex, Available: true, Sessions: 7, Files: 7,
		From: now.AddDate(0, 0, -10), To: now})
	m = deliver(m, rep)

	// Claude Code view: its own numbers, no inferred note.
	m = key(m, "1")
	m = expandAll(m)
	m = selectNode(t, m, itemNamed("pdf"))
	if out := text(m); !strings.Contains(out, "12 sessions") || strings.Contains(out, "inferred") {
		t.Errorf("claude pdf:\n%s", out)
	}
	// Codex view: a badge, and the muted inferred note in the preview.
	for m.agent != discovery.AgentCodex {
		m = key(m, "a")
	}
	m = expandAll(m)
	m = selectNode(t, m, itemNamed("pdf"))
	out := text(m)
	for _, want := range []string{"pdf 3×", "3 sessions · 4 calls", "inferred from SKILL.md reads", "usage: 7 sessions since"} {
		if !strings.Contains(out, want) {
			t.Errorf("codex view missing %q:\n%s", want, out)
		}
	}
	md := m.explainMarkdown()
	for _, want := range []string{"Used in **3 sessions**", "Inferred from SKILL.md reads", "Codex's session transcripts"} {
		if !strings.Contains(md, want) {
			t.Errorf("codex explanation missing %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "30 days") {
		t.Errorf("the Claude Code retention note doesn't apply to Codex:\n%s", md)
	}
	// Inventory: combined usage over both agents, header sums their sessions.
	m = key(m, "4")
	m = expandAll(m)
	out = text(m)
	if !strings.Contains(out, "usage: 39 sessions since") {
		t.Errorf("inventory header should sum the agents:\n%s", out)
	}
	if b, _ := m.usageBadge(pdf); b != "15×" {
		t.Errorf("inventory badge = %q, want 15×", b)
	}
}
