package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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
	// A Codex session with a sentinel in a command (not read yet, but must never leak).
	testfixture.WriteLines(t, f.H(".codex/sessions/2026/12/01/rollout-1.jsonl"),
		`{"timestamp":"2026-12-01T10:00:00.000Z","type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","command":"cat skills/pdf/SKILL.md `+sentinel+`"}}}`)
	return f
}

const sentinel = "SENTINEL-7f3a9c"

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
	if u := byName["skill:pdf"]; u == nil || u.Sessions != 1 || u.Here != 1 {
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
	if !agents["claude"] || agents["codex"] || agents["cursor"] || len(agents) != 3 {
		t.Errorf("usage_history: %+v", d.History)
	}
	if len(d.Unmatched) != 1 || d.Unmatched[0].Name != "gone-skill" || d.Unmatched[0].Kind != "skill" {
		t.Errorf("unmatched: %+v", d.Unmatched)
	}
}

func TestNoUsage(t *testing.T) {
	f := usageSetup(t)
	if os.Geteuid() == 0 {
		t.Skip("file permissions don't apply to root")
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
