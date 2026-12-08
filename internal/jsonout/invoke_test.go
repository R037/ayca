package jsonout

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/R037/ayca/internal/budget"
	"github.com/R037/ayca/internal/discovery"
	"github.com/R037/ayca/internal/testfixture"
)

func TestInvokeNameAndOverrideInJSON(t *testing.T) {
	root := testfixture.TempDir(t)
	home, proj := filepath.Join(root, "home"), filepath.Join(root, "proj")
	if err := os.MkdirAll(filepath.Join(proj, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	b := filepath.Join(home, ".claude", "skills", "synced", "b")
	write(t, filepath.Join(b, "pdf", "SKILL.md"), "---\nname: pdf\ndescription: d\n---\n")
	write(t, filepath.Join(b, "local", "SKILL.md"), "---\nname: local\ndescription: d\n---\n")
	write(t, filepath.Join(b, "manifest.json"), `{"skills":[{"name":"pdf","source":"anthropic"}]}`)
	write(t, filepath.Join(home, ".claude", "settings.json"), `{"skillOverrides":{"anthropic-skills:pdf":"off"}}`)
	env := discovery.NewEnvWith(proj, home, func(string) string { return "" })
	env.ManagedDir = filepath.Join(root, "managed")
	res := discovery.Discover(env, nil)

	var buf strings.Builder
	if err := Write(&buf, Build(res, budget.Estimate(res, nil, nil), "test")); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal([]byte(buf.String()), &doc); err != nil {
		t.Fatal(err)
	}
	got := map[string]map[string]any{}
	for _, it := range doc.Items {
		got[it["name"].(string)] = it
	}
	if got["pdf"]["invoke_name"] != "anthropic-skills:pdf" {
		t.Errorf("pdf: %v", got["pdf"])
	}
	if _, ok := got["local"]["invoke_name"]; ok {
		t.Errorf("invoke_name must be omitted when it equals the name: %v", got["local"])
	}
	f := got["pdf"]["found"].([]any)[0].(map[string]any)
	if f["mechanism"] != "synced-skills" || f["disabled"] != true || !strings.HasSuffix(f["disabled_by"].(string), "settings.json") {
		t.Errorf("found: %v", f)
	}
	l := got["pdf"]["load"].([]any)[0].(map[string]any)
	if l["state"] != "disabled" || !strings.Contains(l["reason"].(string), "skillOverrides") {
		t.Errorf("load: %v", l)
	}
}
