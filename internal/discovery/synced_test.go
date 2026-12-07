package discovery

import (
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(f *fixture, dir, name string) string {
	f.write(filepath.Join(dir, name, "SKILL.md"), "---\nname: "+name+"\ndescription: does "+name+"\n---\nbody\n")
	return filepath.Join(dir, name)
}

func TestSyncedSkills(t *testing.T) {
	f := newFixture(t)
	synced := filepath.Join(f.home, ".claude", "skills", "synced")
	bucket := filepath.Join(synced, "b1")
	pdf := writeSkill(f, bucket, "pdf")
	inv := writeSkill(f, bucket, "holding-invoice")
	mine := writeSkill(f, bucket, "my-own")
	none := writeSkill(f, bucket, "not-in-manifest")
	f.write(filepath.Join(bucket, "manifest.json"), `{"lastUpdated":1,"skills":[
		{"skillId":"1","name":"pdf","description":"d","source":"anthropic","updatedAt":"x"},
		{"skillId":"2","name":"holding-invoice","source":"plugin"},
		{"skillId":"3","name":"my-own","source":"custom"},
		{"skillId":"4","name":"ex","source":"anthropic-example"}]}`)
	ex := writeSkill(f, bucket, "ex")
	// A bucket without a manifest: bare names, and no warning.
	bare := writeSkill(f, filepath.Join(synced, "b2"), "loose")
	// A bucket with a malformed manifest: bare names and one warning.
	broken := writeSkill(f, filepath.Join(synced, "b3"), "broken-one")
	f.write(filepath.Join(synced, "b3", "manifest.json"), `{nope`)
	plain := writeSkill(f, filepath.Join(f.home, ".claude", "skills"), "plain")

	res := f.discover(f.proj)
	for path, want := range map[string]string{
		pdf: "anthropic-skills:pdf", inv: "holding-invoice:holding-invoice", mine: "", none: "",
		ex: "anthropic-skills:ex", bare: "", broken: "", plain: "",
	} {
		it := find(t, res, path)
		mech := MechSyncedSkills
		if path == plain {
			mech = MechUserSkills
		}
		if !it.HasMechanism(AgentClaude, mech) || len(it.Found) != 1 {
			t.Errorf("%s: found %+v, want only %s", path, it.Found, mech)
		}
		if it.InvokeName != want || it.Scope != ScopeGlobal || it.Category != CategorySkill {
			t.Errorf("%s: InvokeName %q scope %s, want %q global", path, it.InvokeName, it.Scope, want)
		}
	}
	var malformed int
	for _, w := range res.Warnings {
		if strings.HasSuffix(w.Path, filepath.Join("b3", "manifest.json")) {
			malformed++
		} else {
			t.Errorf("unexpected warning %+v", w)
		}
	}
	if malformed != 1 {
		t.Errorf("warnings = %+v", res.Warnings)
	}
}

func TestSyncedQualifiedName(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{"anthropic", "anthropic-skills:x"}, {"anthropic-example", "anthropic-skills:x"},
		{"plugin", "x:x"}, {"", "x"}, {"whatever", "x"},
	} {
		if got := syncedQualifiedName(c.source, "x"); got != c.want {
			t.Errorf("%q: %q, want %q", c.source, got, c.want)
		}
	}
}

func TestBundledAndBuiltinRuntimeItems(t *testing.T) {
	f := newFixture(t)
	f.write(filepath.Join(f.home, ".claude", "settings.json"), `{"skillOverrides":{"loop":"off","simplify":"x"}}`)
	res := f.discover(f.proj)
	want := map[string]Mechanism{
		"Claude Code bundled skills":       MechBundledSkills,
		"Claude Code built-in MCP servers": MechBuiltinMCP,
	}
	for _, it := range res.Items {
		m, ok := want[it.Name]
		if !ok {
			continue
		}
		delete(want, it.Name)
		if it.Category != CategoryRuntime || it.Scope != ScopeSystem || len(it.Agents) != 1 || it.Agents[0] != AgentClaude ||
			len(it.Found) != 1 || it.Found[0].Mechanism != m {
			t.Errorf("%s: %+v", it.Name, it)
		}
		switch m {
		case MechBundledSkills:
			for _, s := range []string{"claude-api", "security-review", "skill-doctor", "2.1.337", "varies by version",
				"loop (turned off by skillOverrides)", "simplify (skillOverrides sets x, not modelled)"} {
				if !strings.Contains(it.Info, s) {
					t.Errorf("bundled info lacks %q", s)
				}
			}
		case MechBuiltinMCP:
			for _, s := range []string{"claude-in-chrome", "claude-artifacts", "/chrome"} {
				if !strings.Contains(it.Info, s) {
					t.Errorf("builtin MCP info lacks %q", s)
				}
			}
		}
	}
	if len(want) != 0 {
		t.Errorf("missing runtime items: %v", want)
	}
}
