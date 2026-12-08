package usage_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/R037/ayca/internal/discovery"
	"github.com/R037/ayca/internal/pathutil"
	"github.com/R037/ayca/internal/testfixture"
	"github.com/R037/ayca/internal/usage"
)

const (
	t1 = "2026-12-01T10:00:00.000Z"
	t2 = "2026-12-02T10:00:00.000Z"
	t3 = "2026-12-03T10:00:00.000Z"
)

func skill(id, name string) map[string]any {
	return testfixture.ToolUse(id, "Skill", map[string]any{"skill": name})
}

func agentUse(id, typ string) map[string]any {
	in := map[string]any{"prompt": "do things"}
	if typ != "" {
		in["subagent_type"] = typ
	}
	return testfixture.ToolUse(id, "Agent", in)
}

func mcp(id, name string) map[string]any { return testfixture.ToolUse(id, name, map[string]any{}) }

func asst(ts, session, cwd, uuid string, blocks ...map[string]any) string {
	return testfixture.Assistant(ts, session, cwd, uuid, blocks...)
}

func cmd(ts, session, cwd, uuid, name string) string {
	return testfixture.UserText(ts, session, cwd, uuid, testfixture.CommandText(name, ""))
}

// scan discovers the fixture project and scans its transcripts.
func scan(t *testing.T, f *testfixture.Fixture, opts usage.Options) (discovery.Result, usage.Report) {
	t.Helper()
	res := discovery.Discover(f.Env(f.Project), nil)
	return res, usage.Scan(res, opts)
}

func findItem(items []discovery.Item, path string) *discovery.Item {
	for i := range items {
		it := &items[i]
		if it.Path == path || strings.TrimSuffix(it.Path, "/") == path || slicesContains(it.Aliases, path) {
			return it
		}
		if c := findItem(it.Children, path); c != nil {
			return c
		}
	}
	return nil
}

func slicesContains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func usageOf(t *testing.T, res discovery.Result, rep usage.Report, path string) usage.Usage {
	t.Helper()
	it := findItem(res.Items, path)
	if it == nil {
		t.Fatalf("no item at %s", path)
	}
	u, ok := rep.ByItem[it.ID]
	if !ok {
		t.Fatalf("no usage entry for %s (%s)", path, it.ID)
	}
	return u
}

func connectorsID(t *testing.T, res discovery.Result) string {
	t.Helper()
	for _, it := range res.Items {
		if it.Name == "claude.ai connectors" {
			return it.ID
		}
	}
	t.Fatal("no connectors item")
	return ""
}

func TestSignals(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	testfixture.WriteLines(t, filepath.Join(f.ProjectsDir(), "-p", "s1.jsonl"),
		asst(t1, "s1", p, "u1", skill("a1", "pdf")),
		asst(t2, "s1", p, "u2", skill("a2", "pdf"), agentUse("a3", "reviewer"), mcp("a4", "mcp__linear__create_issue")),
		asst(t2, "s1", p, "u3", mcp("a5", "mcp__linear__create_issue"), mcp("a6", "mcp__linear__list_issues")),
		cmd(t3, "s1", p, "u4", "/ship"),
		cmd(t3, "s1", p, "u5", "/clear"),
		asst(t3, "s1", p, "u6", agentUse("a7", "Explore"), agentUse("a8", ""), agentUse("a9", "ghost-agent"),
			skill("a10", "removed-skill"), mcp("a11", "mcp__gone__tool")),
		// a skill invoked as a slash command
		cmd(t3, "s1", p, "u7", "/deploy"),
		// Bash and other tools are not counted
		asst(t3, "s1", p, "u8", testfixture.ToolUse("a12", "Bash", map[string]any{"command": "ls"})),
	)
	res, rep := scan(t, f, usage.Options{})

	pdf := usageOf(t, res, rep, f.H(".claude/skills/pdf"))
	if pdf.Sessions != 1 || pdf.Calls != 2 || pdf.Here != 1 || pdf.Ambiguous {
		t.Errorf("pdf: %+v", pdf)
	}
	if pdf.FirstUsed.Format(time.RFC3339) != "2026-12-01T10:00:00Z" || pdf.LastUsed.Format(time.RFC3339) != "2026-12-02T10:00:00Z" {
		t.Errorf("pdf times: %v %v", pdf.FirstUsed, pdf.LastUsed)
	}
	if u := usageOf(t, res, rep, f.H(".claude/agents/reviewer.md")); u.Sessions != 1 || u.Calls != 1 {
		t.Errorf("reviewer (child of a folder item): %+v", u)
	}
	if u := usageOf(t, res, rep, f.H(".claude/commands/ship.md")); u.Sessions != 1 || u.Calls != 1 {
		t.Errorf("ship: %+v", u)
	}
	if u := usageOf(t, res, rep, f.P(".claude/skills/deploy")); u.Sessions != 1 || u.Calls != 1 {
		t.Errorf("/deploy should credit the skill: %+v", u)
	}
	var linear usage.Usage
	for _, it := range res.Items {
		if it.Category == discovery.CategoryMCP && it.Name == "linear" {
			linear = rep.ByItem[it.ID]
		}
	}
	if linear.Sessions != 1 || linear.Calls != 3 || linear.Tools["create_issue"] != 2 || linear.Tools["list_issues"] != 1 {
		t.Errorf("linear: %+v", linear)
	}
	// An item nothing was found for still has an entry.
	if u := usageOf(t, res, rep, f.H(".claude/skills/frontend-design")); u.Sessions != 0 || u.Calls != 0 {
		t.Errorf("frontend-design: %+v", u)
	}

	h, ok := rep.HistoryFor("claude")
	if !ok || !h.Available || h.Files != 1 || h.Sessions != 1 {
		t.Errorf("history: %+v", h)
	}
	if h.Builtin["Explore"] != 1 || h.Builtin["general-purpose"] != 1 || len(h.Builtin) != 2 {
		t.Errorf("builtin: %v", h.Builtin)
	}
	if h.From.Format(time.RFC3339) != "2026-12-01T10:00:00Z" || h.To.Format(time.RFC3339) != "2026-12-03T10:00:00Z" {
		t.Errorf("window: %v %v", h.From, h.To)
	}
	got := map[string]bool{}
	for _, u := range rep.Unmatched {
		got[u.Kind+":"+u.Name] = true
		if u.Agent != "claude" || u.Sessions != 1 {
			t.Errorf("unmatched: %+v", u)
		}
	}
	for _, want := range []string{"subagent:ghost-agent", "skill:removed-skill", "mcp:gone"} {
		if !got[want] {
			t.Errorf("missing unmatched %s: %v", want, got)
		}
	}
	if len(got) != 3 {
		t.Errorf("unmatched should hold only those three (built-in /clear and Explore are not unmatched): %v", got)
	}
	if h, ok := rep.HistoryFor("cursor"); !ok || h.Available || h.Reason == "" {
		t.Errorf("cursor: %+v", h)
	}
	// Codex is read: no sessions folder means available with no sessions.
	if h, ok := rep.HistoryFor("codex"); !ok || !h.Available || h.Sessions != 0 {
		t.Errorf("codex: %+v", h)
	}
}

func TestDedupe(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	dir := filepath.Join(f.ProjectsDir(), "-p")
	main := []string{
		asst(t1, "s1", p, "u1", skill("dup", "pdf")),
		asst(t1, "s1", p, "u2", skill("dup", "pdf")), // same tool_use on another line
		asst(t1, "s1", p, "u3", skill("other", "pdf")),
		cmd(t2, "s1", p, "c1", "/ship"),
		cmd(t2, "s1", p, "c1", "/ship"), // same record twice
		cmd(t2, "s1", p, "c2", "/ship"),
	}
	testfixture.WriteLines(t, filepath.Join(dir, "s1.jsonl"), main...)
	// The subagent file repeats a tool_use id of the main file and adds one use.
	testfixture.WriteLines(t, filepath.Join(dir, "s1", "subagents", "agent-1.jsonl"),
		asst(t1, "s1", p, "u9", skill("dup", "pdf")),
		asst(t2, "s1", p, "u10", skill("sub-only", "pdf")),
	)
	res, rep := scan(t, f, usage.Options{})
	pdf := usageOf(t, res, rep, f.H(".claude/skills/pdf"))
	if pdf.Calls != 3 || pdf.Sessions != 1 {
		t.Errorf("pdf: want 3 calls in 1 session (subagent file counts toward the parent), got %+v", pdf)
	}
	if u := usageOf(t, res, rep, f.H(".claude/commands/ship.md")); u.Calls != 2 {
		t.Errorf("ship: %+v", u)
	}
	if h, _ := rep.HistoryFor("claude"); h.Files != 2 || h.Sessions != 1 {
		t.Errorf("history: %+v", h)
	}
}

func TestPluginPrefixAndAmbiguous(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	// A user skill with the same name as the plugin's skill, and a second
	// "deploy" skill next to the fixture's project one.
	if err := os.MkdirAll(f.H(".claude/skills/demo-skill"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.H(".claude/skills/demo-skill/SKILL.md"), []byte("---\nname: demo-skill\ndescription: user copy\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(f.H(".claude/skills/deploy-alias"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Folder name differs from the frontmatter name: both names are tried.
	if err := os.WriteFile(f.H(".claude/skills/deploy-alias/SKILL.md"), []byte("---\nname: deploy\ndescription: another deploy\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	testfixture.WriteLines(t, filepath.Join(f.ProjectsDir(), "-p", "s1.jsonl"),
		asst(t1, "s1", p, "u1", skill("a1", "demo:demo-skill")),
		asst(t1, "s1", p, "u2", skill("a2", "deploy")),
	)
	res, rep := scan(t, f, usage.Options{})
	plug := f.H(".claude/plugins/cache/market/demo/1.0.0/skills/demo-skill")
	if u := usageOf(t, res, rep, plug); u.Calls != 1 || u.Ambiguous {
		t.Errorf("plugin skill: %+v", u)
	}
	if u := usageOf(t, res, rep, f.H(".claude/skills/demo-skill")); u.Calls != 0 {
		t.Errorf("the prefix must go to the plugin's item only: %+v", u)
	}
	d1 := usageOf(t, res, rep, f.P(".claude/skills/deploy"))
	d2 := usageOf(t, res, rep, f.H(".claude/skills/deploy-alias"))
	if d1.Calls != 1 || d2.Calls != 1 || !d1.Ambiguous || !d2.Ambiguous {
		t.Errorf("ambiguous: %+v %+v", d1, d2)
	}
}

func TestMCPNormalisation(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	if err := os.WriteFile(f.P(".mcp.json"), []byte(`{"mcpServers":{"my server.v2":{"command":"x"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	testfixture.WriteLines(t, filepath.Join(f.ProjectsDir(), "-p", "s1.jsonl"),
		asst(t1, "s1", p, "u1", mcp("a1", "mcp__my_server_v2__run"), mcp("a2", "mcp__claude_ai_Google_Drive__search_files"),
			mcp("a3", "mcp__claude_ai_Foo__beta___do"), mcp("a4", "mcp__claude_ai_Google_Drive__read_file_content")),
	)
	res, rep := scan(t, f, usage.Options{})
	var srv usage.Usage
	for _, it := range res.Items {
		if it.Name == "my server.v2" {
			srv = rep.ByItem[it.ID]
		}
	}
	if srv.Calls != 1 || srv.Tools["run"] != 1 {
		t.Errorf("my server.v2: %+v", srv)
	}
	c := rep.ByItem[connectorsID(t, res)]
	if c.Sessions != 1 || c.Calls != 3 || c.Tools["Google_Drive"] != 2 || c.Tools["Foo__beta_"] != 1 {
		t.Errorf("connectors: %+v", c)
	}
	if len(rep.Unmatched) != 0 {
		t.Errorf("unmatched: %+v", rep.Unmatched)
	}
}

func TestHereAndTotal(t *testing.T) {
	f := testfixture.New(t)
	other := filepath.Join(f.Root, "elsewhere")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(f.P("services/api"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(f.Root, "link-to-api")
	if err := os.Symlink(f.P("services/api"), link); err != nil {
		t.Fatal(err)
	}
	// A sibling whose name only starts like the project's must not count.
	sibling := f.Project + "-two"
	dir := f.ProjectsDir()
	testfixture.WriteLines(t, filepath.Join(dir, "-p", "here.jsonl"),
		asst(t1, "here", f.Project, "u1", skill("a1", "pdf"), skill("a2", "deploy")))
	testfixture.WriteLines(t, filepath.Join(dir, "-q", "away.jsonl"),
		asst(t1, "away", other, "u2", skill("a3", "pdf"), skill("a4", "deploy")))
	testfixture.WriteLines(t, filepath.Join(dir, "-r", "linked.jsonl"),
		asst(t2, "linked", link, "u3", skill("a5", "pdf"), skill("a6", "deploy")))
	testfixture.WriteLines(t, filepath.Join(dir, "-s", "sibling.jsonl"),
		asst(t2, "sibling", sibling, "u4", skill("a7", "pdf")))
	// No cwd on the record: the folder name decides, best effort.
	testfixture.WriteLines(t, filepath.Join(dir, pathutil.ClaudeProjectKey(f.Project), "nocwd.jsonl"),
		strings.Replace(asst(t2, "nocwd", "", "u5", skill("a8", "pdf")), `"cwd":"",`, "", 1))

	res, rep := scan(t, f, usage.Options{})
	// pdf is global: every project counts in total, "here" only this one.
	pdf := usageOf(t, res, rep, f.H(".claude/skills/pdf"))
	if pdf.Sessions != 5 || pdf.Here != 3 || pdf.Calls != 5 {
		t.Errorf("global skill: %+v", pdf)
	}
	// deploy belongs to the project: only sessions inside it count.
	dep := usageOf(t, res, rep, f.P(".claude/skills/deploy"))
	if dep.Sessions != 2 || dep.Here != 2 || dep.Calls != 2 {
		t.Errorf("project skill: %+v", dep)
	}
}

func TestSince(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	dir := filepath.Join(f.ProjectsDir(), "-p")
	old := filepath.Join(dir, "old.jsonl")
	testfixture.WriteLines(t, old, asst("2026-10-01T10:00:00.000Z", "old", p, "u1", skill("a1", "pdf")))
	past := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	// A file that spans the boundary: only the later records count.
	testfixture.WriteLines(t, filepath.Join(dir, "span.jsonl"),
		asst("2026-10-01T10:00:00.000Z", "span", p, "u2", skill("a2", "pdf")),
		asst("2026-11-20T10:00:00.000Z", "span", p, "u3", skill("a3", "pdf")),
		asst("2026-11-21T10:00:00.000Z", "span", p, "u4", skill("a4", "docs")),
	)
	since := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	res, rep := scan(t, f, usage.Options{Since: since})
	pdf := usageOf(t, res, rep, f.H(".claude/skills/pdf"))
	if pdf.Calls != 1 || pdf.Sessions != 1 || pdf.FirstUsed.Day() != 20 {
		t.Errorf("pdf: %+v", pdf)
	}
	h, _ := rep.HistoryFor("claude")
	if h.Files != 1 {
		t.Errorf("the old file must be skipped without being opened: files=%d", h.Files)
	}
	if h.From.Format("2006-01-02") != "2026-11-20" || h.Sessions != 1 {
		t.Errorf("history: %+v", h)
	}
	// Without --since everything counts.
	res, rep = scan(t, f, usage.Options{})
	if u := usageOf(t, res, rep, f.H(".claude/skills/pdf")); u.Calls != 3 || u.Sessions != 2 {
		t.Errorf("all history: %+v", u)
	}
}

func TestHugeLineAndBrokenLines(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	path := filepath.Join(f.ProjectsDir(), "-p", "s1.jsonl")
	big := strings.Repeat("x", 5<<20)
	good := asst(t1, "s1", p, "u1", skill("a1", "pdf"), testfixture.Text(big))
	if len(good) < 5<<20 {
		t.Fatal("fixture line is too short")
	}
	testfixture.WriteLines(t, path,
		good,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":`, // malformed, has a marker
		asst(t2, "s1", p, "u2", skill("a2", "pdf")),
	)
	// A truncated last line (file still being written) adds no warning.
	fh, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(fh, `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"zz`)
	fh.Close()

	res, rep := scan(t, f, usage.Options{})
	if u := usageOf(t, res, rep, f.H(".claude/skills/pdf")); u.Calls != 2 {
		t.Errorf("pdf: %+v", u)
	}
	var warns []string
	for _, w := range rep.Warnings {
		warns = append(warns, w.Path+": "+w.Err)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "1 malformed line skipped") || !strings.HasPrefix(warns[0], path) {
		t.Errorf("warnings: %v", warns)
	}

	// Only the truncated last line: no warning.
	testfixture.WriteLines(t, path, asst(t1, "s1", p, "u1", skill("a1", "pdf")))
	fh, _ = os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	fmt.Fprint(fh, `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"zz`)
	fh.Close()
	_, rep = scan(t, f, usage.Options{})
	if len(rep.Warnings) != 0 {
		t.Errorf("truncated last line must not warn: %+v", rep.Warnings)
	}
}

func TestNoTranscripts(t *testing.T) {
	f := testfixture.New(t)
	res, rep := scan(t, f, usage.Options{})
	h, _ := rep.HistoryFor("claude")
	if !h.Available || h.Sessions != 0 || h.Files != 0 || len(rep.Warnings) != 0 {
		t.Errorf("%+v %+v", h, rep.Warnings)
	}
	if u := usageOf(t, res, rep, f.H(".claude/skills/pdf")); u.Sessions != 0 {
		t.Errorf("%+v", u)
	}
}

func TestOnlyRequestedAgents(t *testing.T) {
	f := testfixture.New(t)
	_, rep := scan(t, f, usage.Options{Agents: []string{"cursor"}})
	if len(rep.History) != 1 || rep.History[0].Agent != "cursor" || rep.History[0].Available {
		t.Errorf("%+v", rep.History)
	}
}

func TestParseSince(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	for in, want := range map[string]string{
		"30d":        "2026-11-07T12:00:00Z",
		"12w":        "2026-09-14T12:00:00Z",
		"48h":        "2026-12-05T12:00:00Z",
		"2026-10-01": "2026-10-01T00:00:00Z",
	} {
		got, err := usage.ParseSince(in, now)
		if err != nil || got.Format(time.RFC3339) != want {
			t.Errorf("%s: %v %v", in, got, err)
		}
	}
	for _, in := range []string{"", "x", "d", "-3d", "30x", "2026-13-45", "3.5d"} {
		if _, err := usage.ParseSince(in, now); err == nil {
			t.Errorf("%q should fail", in)
		}
	}
}

// BenchmarkScan50MB scans about 50 MB of realistic lines: mostly large
// records without a marker, some with duplicated tool uses.
func BenchmarkScan50MB(b *testing.B) {
	f := testfixture.New(b)
	p := f.Project
	body := strings.Repeat("lorem ipsum dolor sit amet ", 150) // ~4 KB of text
	dir := filepath.Join(f.ProjectsDir(), "-p")
	total := 0
	for n := 0; total < 50<<20; n++ {
		var lines []string
		session := fmt.Sprintf("s%d", n)
		for i := 0; i < 400; i++ {
			ts := fmt.Sprintf("2026-12-0%dT10:%02d:%02d.000Z", 1+n%6, i/60, i%60)
			uuid := fmt.Sprintf("u%d-%d", n, i)
			switch i % 10 {
			case 0:
				lines = append(lines, asst(ts, session, p, uuid, skill(fmt.Sprintf("t%d-%d", n, i/2), "pdf"), testfixture.Text(body)))
			case 1:
				lines = append(lines, asst(ts, session, p, uuid, mcp(fmt.Sprintf("m%d-%d", n, i), "mcp__linear__list_issues")))
			case 2:
				lines = append(lines, cmd(ts, session, p, uuid, "/ship"))
			case 3, 4, 5:
				lines = append(lines, testfixture.UserBlocks(ts, session, p, uuid, testfixture.ToolResult("x", body)))
			default:
				lines = append(lines, asst(ts, session, p, uuid, testfixture.Text(body), testfixture.ToolUse("b", "Bash", map[string]any{"command": body})))
			}
		}
		path := filepath.Join(dir, session+".jsonl")
		testfixture.WriteLines(b, path, lines...)
		fi, _ := os.Stat(path)
		total += int(fi.Size())
	}
	res := discovery.Discover(f.Env(f.Project), nil)
	b.SetBytes(int64(total))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rep := usage.Scan(res, usage.Options{})
		if h, _ := rep.HistoryFor("claude"); h.Sessions == 0 {
			b.Fatal("nothing scanned")
		}
	}
}

func TestCommandForms(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	// "<" escaped as <, and a command in a list of text blocks.
	escaped := strings.Replace(cmd(t1, "s1", p, "c1", "/ship"), "<", `<`, -1)
	escaped = strings.Replace(escaped, `<`, "<", 0) // keep as is
	blocks := testfixture.UserBlocks(t2, "s1", p, "c2", testfixture.Text(testfixture.CommandText("/ship", "args")))
	// Text that only mentions a command tag is not a command.
	mention := testfixture.UserText(t2, "s1", p, "c3", "I typed <command-name>/ship</command-name> earlier")
	result := testfixture.UserBlocks(t2, "s1", p, "c4", testfixture.ToolResult("x", testfixture.CommandText("/ship", "")))
	testfixture.WriteLines(t, filepath.Join(f.ProjectsDir(), "-p", "s1.jsonl"), escaped, blocks, mention, result)
	res, rep := scan(t, f, usage.Options{})
	if u := usageOf(t, res, rep, f.H(".claude/commands/ship.md")); u.Calls != 2 {
		t.Errorf("ship: %+v", u)
	}
}

// The record's own timestamp can sit anywhere in the line. A nested, older
// "timestamp" near the end must not drop a line that is decoded.
func TestNestedTimestampDoesNotDropUse(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	pad := strings.Repeat("x", 3000)
	l := `{"type":"assistant","uuid":"u1","timestamp":"2026-12-02T10:00:00.000Z","cwd":` + fmt.Sprintf("%q", p) +
		`,"sessionId":"s1","message":{"content":[{"type":"tool_use","id":"a1","name":"Skill","input":{"skill":"pdf"}}]},` +
		`"pad":"` + pad + `","snapshot":{"timestamp":"2026-01-01T00:00:00.000Z"}}`
	testfixture.WriteLines(t, filepath.Join(f.ProjectsDir(), "-p", "s1.jsonl"), l)
	since := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	res, rep := scan(t, f, usage.Options{Since: since})
	if u := usageOf(t, res, rep, f.H(".claude/skills/pdf")); u.Calls != 1 {
		t.Errorf("pdf: %+v", u)
	}
	if h, _ := rep.HistoryFor("claude"); h.From.Format("2006-01-02") != "2026-12-02" {
		t.Errorf("history: %+v", h)
	}
}
