package usage_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/R037/ayca/internal/discovery"
	"github.com/R037/ayca/internal/testfixture"
	"github.com/R037/ayca/internal/usage"
)

func write(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func itemByName(t *testing.T, res discovery.Result, name string) *discovery.Item {
	t.Helper()
	for i := range res.Items {
		if res.Items[i].Name == name {
			return &res.Items[i]
		}
	}
	t.Fatalf("no item %q", name)
	return nil
}

func unmatchedNames(rep usage.Report) map[string]bool {
	m := map[string]bool{}
	for _, u := range rep.Unmatched {
		m[u.Kind+":"+u.Name] = true
	}
	return m
}

func TestSyncedSkillQualifiedNameMatchesExactly(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	// The fixture already has a user skill "pdf"; this synced one has the same bare name.
	b := f.H(".claude/skills/synced/b")
	write(t, filepath.Join(b, "pdf", "SKILL.md"), "---\nname: pdf\ndescription: d\n---\n")
	write(t, filepath.Join(b, "inv", "SKILL.md"), "---\nname: inv\ndescription: d\n---\n")
	write(t, filepath.Join(b, "manifest.json"), `{"skills":[{"name":"pdf","source":"anthropic"},{"name":"inv","source":"plugin"}]}`)
	testfixture.WriteLines(t, filepath.Join(f.ProjectsDir(), "-p", "s1.jsonl"),
		asst(t1, "s1", p, "u1", skill("a1", "anthropic-skills:pdf"), skill("a2", "inv:inv")))
	res, rep := scan(t, f, usage.Options{})

	synced := usageOf(t, res, rep, filepath.Join(b, "pdf"))
	if synced.Calls != 1 || synced.Ambiguous {
		t.Errorf("synced pdf: %+v", synced)
	}
	// The qualified name does not credit the other item called pdf.
	if u := usageOf(t, res, rep, f.H(".claude/skills/pdf")); u.Calls != 0 {
		t.Errorf("user pdf: %+v", u)
	}
	if u := usageOf(t, res, rep, filepath.Join(b, "inv")); u.Calls != 1 || u.Ambiguous {
		t.Errorf("inv: %+v", u)
	}
	if len(unmatchedNames(rep)) != 0 {
		t.Errorf("unmatched: %v", rep.Unmatched)
	}
}

func TestBundledSkillsAndBuiltinMCPCrediting(t *testing.T) {
	f := testfixture.New(t)
	p := f.Project
	// A skill on disk with a bundled name wins over the bundled skill.
	write(t, f.P(".claude/skills/dataviz/SKILL.md"), "---\nname: dataviz\ndescription: mine\n---\n")
	// A configured server with a built-in server's name wins too.
	write(t, f.P(".mcp.json"), `{"mcpServers":{"claude-artifacts":{"command":"x"}}}`)
	testfixture.WriteLines(t, filepath.Join(f.ProjectsDir(), "-p", "s1.jsonl"),
		asst(t1, "s1", p, "u1", skill("a1", "simplify"), skill("a2", "plugin-x:code-review"), skill("a3", "dataviz"),
			skill("a4", "not-bundled"),
			mcp("a5", "mcp__claude-in-chrome__navigate"), mcp("a6", "mcp__claude-in-chrome__read_page"),
			mcp("a7", "mcp__claude-artifacts__publish_version"), mcp("a8", "mcp__other__tool")),
		cmd(t2, "s1", p, "u2", "/init"),
		cmd(t2, "s1", p, "u3", "/security-review"),
		cmd(t2, "s1", p, "u4", "/review"), // a built-in command that is not a bundled skill
		cmd(t2, "s1", p, "u5", "/loop"),
	)
	res, rep := scan(t, f, usage.Options{})

	b := rep.ByItem[itemByName(t, res, "Claude Code bundled skills").ID]
	if b.Calls != 5 || b.Sessions != 1 || b.Ambiguous {
		t.Errorf("bundled: %+v", b)
	}
	for name, n := range map[string]int{"simplify": 1, "code-review": 1, "init": 1, "security-review": 1, "loop": 1} {
		if b.Tools[name] != n {
			t.Errorf("bundled tools[%s] = %d (%v)", name, b.Tools[name], b.Tools)
		}
	}
	if _, ok := b.Tools["dataviz"]; ok {
		t.Errorf("dataviz on disk must win: %v", b.Tools)
	}
	if u := usageOf(t, res, rep, f.P(".claude/skills/dataviz")); u.Calls != 1 {
		t.Errorf("dataviz on disk: %+v", u)
	}

	m := rep.ByItem[itemByName(t, res, "Claude Code built-in MCP servers").ID]
	if m.Calls != 2 || m.Tools["claude-in-chrome"] != 2 || len(m.Tools) != 1 {
		t.Errorf("built-in MCP: %+v", m)
	}
	for _, it := range res.Items {
		if it.Category == discovery.CategoryMCP && it.Name == "claude-artifacts" {
			if u := rep.ByItem[it.ID]; u.Calls != 1 {
				t.Errorf("configured claude-artifacts: %+v", u)
			}
		}
	}

	un := unmatchedNames(rep)
	if len(un) != 2 || !un["skill:not-bundled"] || !un["mcp:other"] {
		t.Errorf("unmatched: %v", rep.Unmatched)
	}
}
