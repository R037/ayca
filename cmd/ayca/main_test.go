package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/R037/ayca/internal/testfixture"
)

func TestJSONListConflict(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"--json", "--list"}, &out, &errb); code != 2 {
		t.Fatalf("code=%d", code)
	}
	if out.Len() != 0 || !strings.Contains(errb.String(), "--json") {
		t.Errorf("out=%q err=%q", out.String(), errb.String())
	}
}

func TestJSONOutput(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"--json", "--path", t.TempDir(), "--agent", "claude", "--window", "100k"}, &out, &errb); code != 0 {
		t.Fatalf("code=%d err=%s", code, errb.String())
	}
	var d struct {
		SchemaVersion int `json:"schema_version"`
		Budget        []struct {
			Agent  string `json:"agent"`
			Window int    `json:"window"`
		} `json:"budget"`
	}
	if err := json.Unmarshal(out.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.SchemaVersion != 1 || len(d.Budget) != 1 || d.Budget[0].Agent != "claude" || d.Budget[0].Window != 100000 {
		t.Errorf("%+v", d)
	}
}

// usageSetup points ayca at a synthetic home and project, with transcripts
// that carry a sentinel in every place AYCA must never read from.
func usageSetup(t *testing.T) *testfixture.Fixture {
	t.Helper()
	f := testfixture.New(t)
	t.Setenv("HOME", f.Home)
	t.Setenv("USERPROFILE", f.Home) // os.UserHomeDir on Windows
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	p := f.Project
	const s = sentinel
	testfixture.WriteLines(t, filepath.Join(f.ProjectsDir(), "-p", "s1.jsonl"),
		testfixture.Assistant("2026-12-01T10:00:00.000Z", "s1", p, "u1",
			testfixture.Text("message text "+s),
			testfixture.ToolUse("a1", "Skill", map[string]any{"skill": "pdf", "args": "skill args " + s}),
			testfixture.ToolUse("a2", "Agent", map[string]any{"subagent_type": "reviewer", "prompt": "prompt " + s, "description": s}),
			testfixture.ToolUse("a3", "Bash", map[string]any{"command": "echo " + s}),
			testfixture.ToolUse("a4", "mcp__linear__create_issue", map[string]any{"title": "title " + s}),
		),
		testfixture.UserBlocks("2026-12-01T10:00:01.000Z", "s1", p, "u2",
			testfixture.ToolResult("a3", "tool result "+s), testfixture.Text("user text "+s)),
		testfixture.UserText("2026-12-01T10:00:02.000Z", "s1", p, "u3", testfixture.CommandText("/ship", "command args "+s)),
		testfixture.UserText("2026-12-01T10:00:03.000Z", "s1", p, "u4", "plain prompt "+s),
		testfixture.Assistant("2026-12-01T10:00:04.000Z", "s1", p, "u5", testfixture.ToolUse("a5", "Skill", map[string]any{"skill": "gone-" + "skill"})),
	)
	// A Codex session with a sentinel in a command, a custom_tool_call input,
	// aggregated_output, an MCP result and user text.
	pdf := f.H(".agents/skills/pdf/SKILL.md")
	testfixture.WriteLines(t, f.CodexSessionPath("2026-12-01", "a"),
		testfixture.CodexSessionMeta("2026-12-01T10:00:00.000Z", "cs1", p, ""),
		testfixture.CodexTurnContext("2026-12-01T10:00:00.000Z", "t1", p),
		testfixture.CodexCommand("2026-12-01T10:00:01.000Z", "t1", "e1", "cat "+pdf+" "+s, []map[string]any{testfixture.CodexParsedRead(pdf)}, "output "+s),
		testfixture.CodexCustomToolCall("2026-12-01T10:00:02.000Z", "t1", "c1", `text(await tools.exec_command({cmd:"cat `+pdf+` `+s+`"}));`),
		testfixture.CodexCommand("2026-12-01T10:00:03.000Z", "t1", "e2", "cat /x/gone-codex-skill/SKILL.md "+s, nil, "output "+s),
		testfixture.CodexMcpCall("2026-12-01T10:00:04.000Z", "t1", "m1", "github", "list_issues", "result "+s),
		testfixture.CodexMcpCall("2026-12-01T10:00:05.000Z", "t1", "m2", "gone-server", "tool", "result "+s),
		testfixture.CodexUserMessage("2026-12-01T10:00:06.000Z", "t2", "um1", "/prompts:review "+s),
		testfixture.CodexUserMessage("2026-12-01T10:00:07.000Z", "t3", "um2", "plain text "+s),
	)
	return f
}

const sentinel = "SENTINEL-7f3a9c"

func TestCodexUsageJSON(t *testing.T) {
	f := usageSetup(t)
	var out, errb bytes.Buffer
	if code := run([]string{"--json", "--path", f.Project}, &out, &errb); code != 0 {
		t.Fatalf("code=%d err=%s", code, errb.String())
	}
	type use struct {
		Sessions int  `json:"sessions"`
		Calls    int  `json:"calls"`
		Inferred bool `json:"inferred"`
	}
	var doc struct {
		Items []struct {
			Name         string         `json:"name"`
			Category     string         `json:"category"`
			Path         string         `json:"path"`
			Usage        *use           `json:"usage"`
			UsageByAgent map[string]use `json:"usage_by_agent"`
		} `json:"items"`
		History []struct {
			Agent     string `json:"agent"`
			Available bool   `json:"available"`
			Sessions  int    `json:"sessions"`
		} `json:"usage_history"`
		Unmatched []struct{ Agent, Kind, Name string } `json:"usage_unmatched"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	var pdf, gh int
	for _, it := range doc.Items {
		switch {
		case it.Category == "skill" && it.Name == "pdf" && it.Usage != nil:
			pdf++
			c, cx := it.UsageByAgent["claude"], it.UsageByAgent["codex"]
			if cx.Sessions != 1 || cx.Calls != 1 || !cx.Inferred || c.Sessions != 1 || c.Inferred {
				t.Errorf("pdf by agent: %+v", it.UsageByAgent)
			}
			if it.Usage == nil || it.Usage.Sessions != 2 || it.Usage.Calls != 2 || !it.Usage.Inferred {
				t.Errorf("pdf combined: %+v", it.Usage)
			}
		case it.Name == "github":
			gh++
			if cx := it.UsageByAgent["codex"]; cx.Calls != 1 || it.UsageByAgent["claude"].Sessions != 0 && len(it.UsageByAgent) != 2 {
				t.Errorf("github: %+v", it.UsageByAgent)
			}
		}
	}
	if pdf != 1 || gh != 1 {
		t.Fatalf("items found: pdf=%d github=%d", pdf, gh)
	}
	var cxh bool
	for _, h := range doc.History {
		if h.Agent == "codex" && h.Available && h.Sessions == 1 {
			cxh = true
		}
	}
	if !cxh {
		t.Errorf("codex history: %+v", doc.History)
	}
	got := map[string]bool{}
	for _, u := range doc.Unmatched {
		got[u.Agent+":"+u.Kind+":"+u.Name] = true
	}
	if !got["codex:mcp:gone-server"] || got["codex:skill:gone-codex-skill"] {
		t.Errorf("unmatched: %v", got)
	}
}

func TestListCodexUsage(t *testing.T) {
	f := usageSetup(t)
	var out, errb bytes.Buffer
	if code := run([]string{"--list", "--agent", "codex", "--path", f.Project}, &out, &errb); code != 0 {
		t.Fatal(errb.String())
	}
	s := out.String()
	for _, want := range []string{"1 session · ", "never (since 2026-12-01)", "listed but never used: "} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, sentinel) {
		t.Error("leak")
	}
}

func TestUsagePrivacy(t *testing.T) {
	f := usageSetup(t)
	for _, mode := range []string{"--json", "--list"} {
		var out, errb bytes.Buffer
		if code := run([]string{mode, "--path", f.Project}, &out, &errb); code != 0 {
			t.Fatalf("%s: code=%d err=%s", mode, code, errb.String())
		}
		if strings.Contains(out.String(), sentinel) || strings.Contains(errb.String(), sentinel) {
			t.Errorf("%s leaks transcript content", mode)
		}
		if !strings.Contains(out.String(), "gone-skill") && mode == "--json" {
			t.Errorf("%s: expected the unmatched skill name in the output", mode)
		}
	}
}

func TestJSONUsage(t *testing.T) {
	f := usageSetup(t)
	var out, errb bytes.Buffer
	if code := run([]string{"--json", "--path", f.Project, "--since", "2026-11-01"}, &out, &errb); code != 0 {
		t.Fatalf("code=%d err=%s", code, errb.String())
	}
	type use struct {
		Sessions int            `json:"sessions"`
		Calls    int            `json:"calls"`
		Here     int            `json:"here"`
		Last     string         `json:"last_used"`
		Tools    map[string]int `json:"tools"`
	}
	type item struct {
		Name     string `json:"name"`
		Path     string `json:"path"`
		Category string `json:"category"`
		Usage    *use   `json:"usage"`
		Children []item `json:"children"`
	}
	var d struct {
		SchemaVersion int    `json:"schema_version"`
		Items         []item `json:"items"`
		History       []struct {
			Agent     string `json:"agent"`
			Available bool   `json:"available"`
			Reason    string `json:"reason"`
			Sessions  int    `json:"sessions"`
			From      string `json:"from"`
		} `json:"usage_history"`
		Unmatched []struct {
			Kind, Name string
			Sessions   int
		} `json:"usage_unmatched"`
	}
	if err := json.Unmarshal(out.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.SchemaVersion != 1 {
		t.Errorf("schema_version = %d", d.SchemaVersion)
	}
	byName := map[string]*use{}
	var walk func([]item)
	walk = func(items []item) {
		for _, it := range items {
			if it.Usage != nil {
				byName[it.Category+":"+it.Name] = it.Usage
			}
			walk(it.Children)
		}
	}
	walk(d.Items)
	// Subagents and commands are files inside a folder item: the children
	// carry the usage.
	if u := byName["agent:reviewer.md"]; u == nil || u.Sessions != 1 || u.Calls != 1 || u.Last != "2026-12-01T10:00:00Z" {
		t.Errorf("reviewer.md: %+v", u)
	}
	if u := byName["command:ship.md"]; u == nil || u.Sessions != 1 {
		t.Errorf("ship.md: %+v", u)
	}
	if u := byName["skill:pdf"]; u == nil || u.Sessions != 2 || u.Here != 2 { // Claude Code and Codex
		t.Errorf("pdf: %+v", u)
	}
	if u := byName["skill:frontend-design"]; u == nil || u.Sessions != 0 {
		t.Errorf("frontend-design: %+v", u)
	}
	if u := byName["mcp:linear"]; u == nil || u.Tools["create_issue"] != 1 {
		t.Errorf("linear: %+v", u)
	}
	if u := byName["runtime:claude.ai connectors"]; u == nil || u.Sessions != 0 {
		t.Errorf("connectors: %+v", u)
	}
	if _, ok := byName["instruction:~/.claude/CLAUDE.md"]; ok {
		t.Error("instruction files have no usage")
	}
	agents := map[string]bool{}
	for _, h := range d.History {
		agents[h.Agent] = h.Available
		if h.Agent == "claude" && (h.Sessions != 1 || !strings.HasPrefix(h.From, "2026-12-01")) {
			t.Errorf("claude history: %+v", h)
		}
		if h.Agent == "cursor" && !strings.Contains(h.Reason, "Cursor") {
			t.Errorf("cursor reason: %+v", h)
		}
	}
	if !agents["claude"] || !agents["codex"] || agents["cursor"] || len(agents) != 3 {
		t.Errorf("usage_history: %+v", d.History)
	}
	if len(d.Unmatched) != 2 || d.Unmatched[0].Name != "gone-skill" || d.Unmatched[1].Name != "gone-server" {
		t.Errorf("unmatched: %+v", d.Unmatched)
	}
}

func TestNoUsage(t *testing.T) {
	f := usageSetup(t)
	if os.Geteuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("file permissions don't apply to root, and chmod cannot make a file unreadable on Windows")
	}
	// The transcript can't be opened. With the scan on that is a warning; with
	// --no-usage nothing may even try to open it.
	tr := filepath.Join(f.ProjectsDir(), "-p", "s1.jsonl")
	if err := os.Chmod(tr, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(tr, 0o644) })

	var out, errb bytes.Buffer
	if code := run([]string{"--json", "--path", f.Project}, &out, &errb); code != 0 {
		t.Fatal(errb.String())
	}
	if !strings.Contains(out.String(), "s1.jsonl") {
		t.Fatal("setup: expected a warning about the unreadable transcript when scanning")
	}
	for _, mode := range []string{"--json", "--list"} {
		out.Reset()
		if code := run([]string{mode, "--no-usage", "--path", f.Project}, &out, &errb); code != 0 {
			t.Fatal(errb.String())
		}
		if strings.Contains(out.String(), "s1.jsonl") || strings.Contains(out.String(), "usage") && mode == "--json" {
			t.Errorf("%s --no-usage still touched transcripts or printed usage: %.300s", mode, out.String())
		}
		if mode == "--list" && (strings.Contains(out.String(), "never") || strings.Contains(out.String(), "sessions")) {
			t.Errorf("--list --no-usage prints usage")
		}
	}
}

func TestListUsage(t *testing.T) {
	f := usageSetup(t)
	var out, errb bytes.Buffer
	if code := run([]string{"--list", "--agent", "claude", "--path", f.Project}, &out, &errb); code != 0 {
		t.Fatal(errb.String())
	}
	s := out.String()
	for _, want := range []string{"1 session · ", "never (since 2026-12-01)", "listed but never used: "} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	// A home without transcripts says "no history", not "never".
	if err := os.RemoveAll(f.ProjectsDir()); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{"--list", "--agent", "claude", "--path", f.Project}, &out, &errb); code != 0 {
		t.Fatal(errb.String())
	}
	if s := out.String(); !strings.Contains(s, "no history") || strings.Contains(s, "never") {
		t.Errorf("want 'no history':\n%s", s)
	}
}

func TestBadSince(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"--json", "--since", "soon"}, &out, &errb); code != 2 || !strings.Contains(errb.String(), "--since") {
		t.Errorf("code=%d err=%q", code, errb.String())
	}
}
