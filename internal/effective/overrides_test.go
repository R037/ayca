package effective

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/R037/ayca/internal/budget"
	"github.com/R037/ayca/internal/discovery"
	"github.com/R037/ayca/internal/testfixture"
)

func skillOverridesSetup(t *testing.T, user, project string) (discovery.Result, string, string) {
	t.Helper()
	root := testfixture.TempDir(t)
	home, proj := filepath.Join(root, "home"), filepath.Join(root, "proj")
	w := func(p, c string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w(filepath.Join(proj, ".git", "HEAD"), "ref: x")
	skill := func(dir, name string) {
		w(filepath.Join(dir, name, "SKILL.md"), "---\nname: "+name+"\ndescription: does "+name+"\n---\nbody\n")
	}
	synced := filepath.Join(home, ".claude", "skills", "synced", "b")
	skill(synced, "pdf")
	skill(synced, "xlsx")
	w(filepath.Join(synced, "manifest.json"), `{"skills":[{"name":"pdf","source":"anthropic"},{"name":"xlsx","source":"anthropic"}]}`)
	skill(filepath.Join(home, ".claude", "skills"), "solo")
	skill(filepath.Join(home, ".claude", "skills"), "mixed")
	skill(filepath.Join(home, ".claude", "skills"), "untouched")
	w(filepath.Join(home, ".claude", "settings.json"), user)
	if project != "" {
		w(filepath.Join(proj, ".claude", "settings.json"), project)
	}
	env := discovery.NewEnvWith(proj, home, func(string) string { return "" })
	env.ManagedDir = filepath.Join(root, "managed")
	return discovery.Discover(env, nil), home, proj
}

func TestSkillOverrides(t *testing.T) {
	res, _, _ := skillOverridesSetup(t,
		`{"skillOverrides":{"anthropic-skills:pdf":"off","xlsx":"off","solo":"off","mixed":"off"}}`,
		`{"skillOverrides":{"solo":"user-invocable-only","mixed":"off"}}`)
	ctx := ContextOf(res)
	load := func(name string) Load {
		c := byName(res, name)
		if c == nil {
			t.Fatalf("no skill %s", name)
		}
		return Classify(c[0], claude, ctx)
	}

	// Keyed by the qualified name.
	if l := load("pdf"); l.State != Disabled || l.Reason != "turned off by skillOverrides in ~/.claude/settings.json" || l.Confidence != ConfDocumented {
		t.Errorf("pdf: %+v", l)
	}
	// Keyed by the bare name: a synced skill still matches its Name.
	if l := load("xlsx"); l.State != Disabled {
		t.Errorf("xlsx: %+v", l)
	}
	// Project settings override the user value; an unknown value leaves the state alone.
	l := load("solo")
	if l.State != Listed || l.Confidence != ConfVersionDependent || !strings.Contains(l.Reason, "skillOverrides sets user-invocable-only (not modelled)") {
		t.Errorf("solo: %+v", l)
	}
	// Both say off: the file that wins (project) is named.
	if l := load("mixed"); l.State != Disabled || l.Reason != "turned off by skillOverrides in .claude/settings.json" {
		t.Errorf("mixed: %+v", l)
	}
	if l := load("untouched"); l.State != Listed || l.Confidence != ConfDocumented || strings.Contains(l.Reason, "skillOverrides") {
		t.Errorf("untouched: %+v", l)
	}
	// Children of a turned-off skill are not loaded either.
	pdf := byName(res, "pdf")[0]
	if l := ClassifyPath([]*discovery.Item{pdf, &pdf.Children[0]}, claude, ctx); l.State != Disabled {
		t.Errorf("pdf child: %+v", l)
	}

	// Budget: turned-off skills don't count; the others do.
	ag := budget.Estimate(res, []string{claude}, nil).Agents[0]
	counted := map[string]bool{}
	for _, e := range ag.Entries {
		counted[e.Name] = true
	}
	for name, want := range map[string]bool{"pdf": false, "xlsx": false, "mixed": false, "solo": true, "untouched": true} {
		if counted[name] != want {
			t.Errorf("budget counts %s = %v, want %v", name, counted[name], want)
		}
	}
	var bundled bool
	for _, n := range ag.NotCounted {
		bundled = bundled || n == "names and descriptions of Claude Code's bundled skills"
	}
	if !bundled {
		t.Errorf("NotCounted lacks the bundled skills: %v", ag.NotCounted)
	}

	// The Effective view's "Not loaded" group carries the reason.
	p := Project(res, res, claude)
	var group *Group
	for i := range p.Groups {
		if p.Groups[i].Key == GroupNotLoaded {
			group = &p.Groups[i]
		}
	}
	found := map[string]string{}
	for _, e := range group.Entries {
		found[e.Item().Name] = e.Load.Reason
	}
	if !strings.Contains(found["pdf"], "turned off by skillOverrides") || found["solo"] != "" {
		t.Errorf("not loaded group: %v", found)
	}
}

func TestBundledRuntimeLoads(t *testing.T) {
	res, _, _ := skillOverridesSetup(t, `{}`, "")
	ctx := ContextOf(res)
	for name, want := range map[string]State{"Claude Code bundled skills": Listed, "Claude Code built-in MCP servers": Unknown} {
		c := byName(res, name)
		if c == nil {
			t.Fatalf("no %s", name)
		}
		if l := Classify(c[0], claude, ctx); l.State != want {
			t.Errorf("%s: %+v", name, l)
		}
	}
}
