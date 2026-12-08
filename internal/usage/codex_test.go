package usage_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/R037/ayca/internal/discovery"
	"github.com/R037/ayca/internal/testfixture"
	"github.com/R037/ayca/internal/usage"
)

const (
	c1 = "2026-12-01T10:00:00.000Z"
	c2 = "2026-12-01T10:05:00.000Z"
	c3 = "2026-12-02T10:00:00.000Z"
	c4 = "2026-12-03T10:00:00.000Z"
)

func codexUsage(t *testing.T, res discovery.Result, rep usage.Report, path string) usage.Usage {
	t.Helper()
	var it *discovery.Item
	if path == "github" {
		for i := range res.Items {
			if res.Items[i].Category == discovery.CategoryMCP && res.Items[i].Name == "github" {
				it = &res.Items[i]
			}
		}
	} else {
		it = findItem(res.Items, path)
	}
	if it == nil {
		t.Fatalf("no item at %s", path)
	}
	u, ok := rep.For("codex", it.ID)
	if !ok {
		t.Fatalf("no codex usage entry for %s", path)
	}
	return u
}

func TestCodexMCP(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	testfixture.WriteLines(t, f.CodexSessionPath("2026-12-01", "a"),
		testfixture.CodexSessionMeta(c1, "sess-a", p, ""),
		testfixture.CodexTurnContext(c1, "t1", p),
		testfixture.CodexMcpCall(c1, "t1", "m1", "github", "list_issues", "result"),
		testfixture.CodexMcpCall(c1, "t1", "m1", "github", "list_issues", "result"), // duplicate id
		testfixture.CodexMcpCall(c2, "t1", "m2", "github", "get_issue", "result"),
		testfixture.CodexMcpEnd(c2, "call-3", "github", "list_issues"), // older shape
		testfixture.CodexMcpEnd(c2, "call-3", "github", "list_issues"),
		testfixture.CodexMcpCall(c2, "t1", "m3", "codex", "list_mcp_resources", "{}"),
		testfixture.CodexMcpCall(c2, "t1", "m4", "codex", "list_mcp_resource_templates", "{}"),
		testfixture.CodexMcpCall(c2, "t1", "m5", "gone", "x", "{}"),
	)
	res, rep := scan(t, f, usage.Options{})
	u := codexUsage(t, res, rep, "github")
	if u.Sessions != 1 || u.Calls != 3 || u.Tools["list_issues"] != 2 || u.Tools["get_issue"] != 1 || u.Inferred {
		t.Errorf("github: %+v", u)
	}
	h, _ := rep.HistoryFor("codex")
	if !h.Available || h.Files != 1 || h.Sessions != 1 || h.Builtin["codex"] != 1 {
		t.Errorf("history: %+v", h)
	}
	if h.From.IsZero() || h.To.Before(h.From) {
		t.Errorf("from/to: %v %v", h.From, h.To)
	}
	if len(rep.Unmatched) != 1 || rep.Unmatched[0].Name != "gone" || rep.Unmatched[0].Agent != "codex" {
		t.Errorf("unmatched: %+v", rep.Unmatched)
	}
}

func readOf(path string) []map[string]any { return []map[string]any{testfixture.CodexParsedRead(path)} }

func TestCodexSkills(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	pdfAgents := f.H(".agents/skills/pdf/SKILL.md")
	pdfClaude := f.H(".claude/skills/pdf/SKILL.md")
	testfixture.WriteLines(t, f.CodexSessionPath("2026-12-01", "a"),
		testfixture.CodexSessionMeta(c1, "sess-a", p, ""),
		// Turn 1: the same read as a custom_tool_call, a parsed_cmd read and a
		// command string, then read again: one use.
		testfixture.CodexTurnContext(c1, "t1", p),
		testfixture.CodexCustomToolCall(c1, "t1", "call-1", `text(await tools.exec_command({cmd:"cat `+pdfAgents+`"}));`),
		testfixture.CodexCommand(c1, "t1", "e1", []string{"/bin/bash", "-lc", "cat " + pdfAgents}, readOf(pdfAgents), "out"),
		testfixture.CodexCommand(c2, "t1", "e2", "sed -n 1,40p "+pdfAgents, nil, "out"),
		// Turn 2: through the symlink alias, an absolute command string.
		testfixture.CodexTurnContext(c3, "t2", p),
		testfixture.CodexCommand(c3, "t2", "e3", "cat "+pdfClaude, nil, "out"),
		// Turn 3: ~/ form.
		testfixture.CodexTurnContext(c3, "t3", p),
		testfixture.CodexCommand(c3, "t3", "e4", []string{"bash", "-lc", "cat ~/.agents/skills/pdf/SKILL.md"}, nil, "out"),
		// Turn 4: only a parsed_cmd read.
		testfixture.CodexTurnContext(c4, "t4", p),
		testfixture.CodexCommand(c4, "t4", "e5", "true", readOf(pdfAgents), "out"),
		// Turn 5: an older function_call.
		testfixture.CodexTurnContext(c4, "t5", p),
		testfixture.CodexFunctionCall(c4, "fc1", `{"command":["bash","-lc","cat ~/.claude/skills/pdf/SKILL.md"]}`),
		// A command that merely mentions a skill name does not count.
		testfixture.CodexCommand(c4, "t5", "e6", "echo pdf", nil, "out"),
	)
	// The same skill, used by Claude Code too.
	testfixture.WriteLines(t, filepath.Join(f.ProjectsDir(), "-p", "s1.jsonl"),
		asst(t1, "s1", p, "u1", skill("a1", "pdf")), asst(t2, "s2", p, "u2", skill("a2", "pdf")))

	res, rep := scan(t, f, usage.Options{})
	u := codexUsage(t, res, rep, f.H(".agents/skills/pdf"))
	if u.Sessions != 1 || u.Calls != 5 || !u.Inferred || u.Ambiguous {
		t.Errorf("codex pdf: %+v", u)
	}
	if u.FirstUsed.Format(time.RFC3339) != "2026-12-01T10:00:00Z" || u.LastUsed.Format(time.RFC3339) != "2026-12-03T10:00:00Z" {
		t.Errorf("codex pdf times: %v %v", u.FirstUsed, u.LastUsed)
	}
	it := findItem(res.Items, f.H(".agents/skills/pdf"))
	cl, _ := rep.For("claude", it.ID)
	if cl.Sessions != 2 || cl.Calls != 2 || cl.Inferred {
		t.Errorf("claude pdf: %+v", cl)
	}
	all := rep.ByItem[it.ID]
	if all.Sessions != 3 || all.Calls != 7 || !all.Inferred || all.Here != 3 {
		t.Errorf("combined pdf: %+v", all)
	}
	if all.FirstUsed.Format(time.RFC3339) != "2026-12-01T10:00:00Z" || all.LastUsed.Format(time.RFC3339) != "2026-12-03T10:00:00Z" {
		t.Errorf("combined times: %v %v", all.FirstUsed, all.LastUsed)
	}
	if len(rep.Unmatched) != 0 {
		t.Errorf("unmatched: %+v", rep.Unmatched)
	}
}

func TestCodexSkillSuffixFallback(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	testfixture.WriteLines(t, f.CodexSessionPath("2026-12-01", "a"),
		testfixture.CodexSessionMeta(c1, "sess-a", p, ""),
		testfixture.CodexTurnContext(c1, "t1", p),
		// An unknown location: only the folder name can match.
		testfixture.CodexCommand(c1, "t1", "e1", "cat /opt/elsewhere/lint/SKILL.md", nil, "out"),
		testfixture.CodexCommand(c1, "t1", "e2", "cat /opt/elsewhere/nothing/SKILL.md", nil, "out"),
	)
	res, rep := scan(t, f, usage.Options{})
	if u := codexUsage(t, res, rep, filepath.Join(p, ".agents", "skills", "lint")); u.Calls != 1 || !u.Inferred {
		t.Errorf("lint should match by suffix: %+v", u)
	}

	// A second Codex skill with the same folder name: the suffix is ambiguous.
	testfixture.WriteLines(t, f.H(".codex/skills/lint/SKILL.md"), "---\nname: lint\ndescription: Another lint.\n---\n")
	testfixture.WriteLines(t, f.CodexSessionPath("2026-12-01", "a"),
		testfixture.CodexSessionMeta(c1, "sess-a", p, ""),
		testfixture.CodexCommand(c1, "t1", "e1", "cat /opt/elsewhere/lint/SKILL.md", nil, "out"),
		testfixture.CodexCommand(c1, "t1", "e3", "cat "+filepath.Join(p, ".agents", "skills", "lint", "SKILL.md"), nil, "out"),
	)
	res, rep = scan(t, f, usage.Options{})
	if u := codexUsage(t, res, rep, filepath.Join(p, ".agents", "skills", "lint")); u.Calls != 1 {
		t.Errorf("full path still matches: %+v", u)
	}
	if u := codexUsage(t, res, rep, f.H(".codex/skills/lint")); u.Calls != 0 {
		t.Errorf("suffix must not fire for a shared folder name: %+v", u)
	}
}

func TestCodexPrompts(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	testfixture.WriteLines(t, f.CodexSessionPath("2026-12-01", "a"),
		testfixture.CodexSessionMeta(c1, "sess-a", p, ""),
		testfixture.CodexUserMessage(c1, "t1", "um1", "/prompts:review the diff"),
		testfixture.CodexUserMessage(c2, "t2", "um2", "  /prompts:ghost"),
		testfixture.CodexUserMessage(c2, "t3", "um3", "please run /prompts:review later"),
		testfixture.CodexUserMessage(c2, "t4", "um1", "/prompts:review the diff"), // same id
	)
	res, rep := scan(t, f, usage.Options{})
	if u := codexUsage(t, res, rep, f.H(".codex/prompts/review.md")); u.Sessions != 1 || u.Calls != 1 || u.Inferred {
		t.Errorf("review prompt: %+v", u)
	}
	if len(rep.Unmatched) != 1 || rep.Unmatched[0].Name != "ghost" || rep.Unmatched[0].Kind != "command" {
		t.Errorf("unmatched: %+v", rep.Unmatched)
	}
}

func TestCodexChildThread(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	pdf := f.H(".agents/skills/pdf/SKILL.md")
	testfixture.WriteLines(t, f.CodexSessionPath("2026-12-01", "parent"),
		testfixture.CodexSessionMeta(c1, "parent-1", p, ""),
		testfixture.CodexTurnContext(c1, "t1", p),
		testfixture.CodexCommand(c1, "t1", "e1", "cat "+pdf, nil, ""),
	)
	testfixture.WriteLines(t, f.CodexSessionPath("2026-12-01", "child"),
		testfixture.CodexSessionMeta(c2, "child-1", p, "parent-1"),
		testfixture.CodexTurnContext(c2, "c1", p),
		testfixture.CodexCommand(c2, "c1", "e1", "cat "+pdf, nil, ""),
		testfixture.CodexMcpCall(c2, "c1", "m1", "github", "x", ""),
	)
	res, rep := scan(t, f, usage.Options{})
	if u := codexUsage(t, res, rep, f.H(".agents/skills/pdf")); u.Sessions != 1 || u.Calls != 2 {
		t.Errorf("pdf: %+v", u)
	}
	if u := codexUsage(t, res, rep, "github"); u.Sessions != 1 || u.Calls != 1 {
		t.Errorf("github: %+v", u)
	}
	if h, _ := rep.HistoryFor("codex"); h.Sessions != 1 || h.Files != 2 {
		t.Errorf("history: %+v", h)
	}
}

func TestCodexCwd(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	other := filepath.Join(f.Root, "elsewhere")
	// A: starts outside the project and stays there. B: moves into the project.
	testfixture.WriteLines(t, f.CodexSessionPath("2026-12-01", "a"),
		testfixture.CodexSessionMeta(c1, "A", other, ""),
		testfixture.CodexMcpCall(c1, "t1", "m1", "github", "x", ""),
	)
	testfixture.WriteLines(t, f.CodexSessionPath("2026-12-01", "b"),
		testfixture.CodexSessionMeta(c1, "B", other, ""),
		testfixture.CodexMcpCall(c1, "t1", "m2", "github", "x", ""),
		testfixture.CodexTurnContext(c2, "t2", p),
		testfixture.CodexMcpCall(c2, "t2", "m3", "github", "x", ""),
	)
	res, rep := scan(t, f, usage.Options{})
	if u := codexUsage(t, res, rep, "github"); u.Sessions != 2 || u.Here != 1 || u.Calls != 3 {
		t.Errorf("github: %+v", u)
	}
}

func TestCodexSince(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	old := f.CodexSessionPath("2026-11-01", "old") // old folder date, recent mtime, no record in the window
	testfixture.WriteLines(t, old,
		testfixture.CodexSessionMeta("2026-11-01T10:00:00.000Z", "old", p, ""),
		testfixture.CodexMcpCall("2026-11-01T10:00:00.000Z", "t1", "m1", "github", "x", ""))
	// A long session: filed under an old day, still written after the boundary.
	long := f.CodexSessionPath("2026-11-15", "long")
	testfixture.WriteLines(t, long,
		testfixture.CodexSessionMeta("2026-11-15T10:00:00.000Z", "long", p, ""),
		testfixture.CodexMcpCall("2026-12-06T11:00:00.000Z", "t1", "m5", "github", "x", ""))
	span := f.CodexSessionPath("2026-12-05", "span") // records on both sides of the boundary
	testfixture.WriteLines(t, span,
		testfixture.CodexSessionMeta("2026-11-30T10:00:00.000Z", "span", p, ""),
		testfixture.CodexMcpCall("2026-11-30T11:00:00.000Z", "t1", "m2", "github", "x", ""),
		testfixture.CodexMcpCall("2026-12-05T11:00:00.000Z", "t1", "m3", "github", "x", ""))
	stale := f.CodexSessionPath("2026-12-02", "stale") // modified before the window
	testfixture.WriteLines(t, stale,
		testfixture.CodexSessionMeta("2026-12-02T10:00:00.000Z", "stale", p, ""),
		testfixture.CodexMcpCall("2026-12-02T10:00:00.000Z", "t1", "m4", "github", "x", ""))
	past := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(stale, past, past); err != nil {
		t.Fatal(err)
	}

	since := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	res, rep := scan(t, f, usage.Options{Since: since})
	if u := codexUsage(t, res, rep, "github"); u.Calls != 2 || u.Sessions != 2 {
		t.Errorf("github since: %+v", u)
	}
	h, _ := rep.HistoryFor("codex")
	if h.Files != 3 || h.Sessions != 2 || h.From.Before(since) {
		t.Errorf("history since: %+v", h)
	}
	_, rep = scan(t, f, usage.Options{})
	if u := codexUsage(t, res, rep, "github"); u.Calls != 5 || u.Sessions != 4 {
		t.Errorf("github all: %+v", u)
	}
}

func TestCodexMalformed(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	path := f.CodexSessionPath("2026-12-01", "a")
	testfixture.WriteLines(t, path,
		testfixture.CodexSessionMeta(c1, "sess-a", p, ""),
		`{"timestamp":"`+c1+`","type":"event_msg","payload":{"type":"item_completed","item":{"type":"McpToolCall" garbage`,
		`not json at all`,
		testfixture.CodexMcpCall(c1, "t1", "m1", "github", "x", ""),
	)
	// A truncated last line (the file is still being written) is not a warning.
	fh, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	fh.WriteString(`{"timestamp":"` + c2 + `","type":"event_msg","payload":{"type":"item_completed","item":{"type":"McpToolCall","id":"m2","ser`)
	fh.Close()

	res, rep := scan(t, f, usage.Options{})
	if u := codexUsage(t, res, rep, "github"); u.Calls != 1 {
		t.Errorf("github: %+v", u)
	}
	var warn string
	for _, w := range rep.Warnings {
		if w.Path == path {
			warn = w.Err
		}
	}
	if !strings.HasPrefix(warn, "1 malformed line skipped") {
		t.Errorf("want one warning counting 1 malformed line, got %q (%v)", warn, rep.Warnings)
	}
}

func TestCodexLongLineAndArchive(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	big := strings.Repeat("x", 5<<20)
	testfixture.WriteLines(t, f.CodexSessionPath("2026-12-01", "a"),
		testfixture.CodexSessionMeta(c1, "sess-a", p, ""),
		testfixture.CodexMcpCall(c1, "t1", "m1", "github", "x", big),
		testfixture.CodexMcpCall(c2, "t1", "m2", "github", "x", ""),
	)
	testfixture.WriteLines(t, filepath.Join(f.CodexHome(), "archived_sessions", "rollout-b.jsonl"),
		testfixture.CodexSessionMeta(c3, "sess-b", p, ""),
		testfixture.CodexMcpCall(c3, "t1", "m3", "github", "x", ""),
	)
	res, rep := scan(t, f, usage.Options{})
	if u := codexUsage(t, res, rep, "github"); u.Calls != 3 || u.Sessions != 2 {
		t.Errorf("github: %+v", u)
	}
	if h, _ := rep.HistoryFor("codex"); h.Files != 2 || h.Sessions != 2 {
		t.Errorf("history: %+v", h)
	}
}

func TestCodexOnly(t *testing.T) {
	// Restricting to Claude Code leaves Codex out of the report.
	f := testfixture.New(t)
	_, rep := scan(t, f, usage.Options{Agents: []string{"claude"}})
	if _, ok := rep.HistoryFor("codex"); ok || len(rep.ByAgent["codex"]) != 0 {
		t.Errorf("codex should not be scanned: %+v", rep.History)
	}
}
