package pathutil

import (
	"path/filepath"
	"testing"
)

func TestUnderAndWithin(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "a", "b")
	cases := []struct {
		p      string
		rel    string
		under  bool
		within bool
	}{
		{filepath.Join(root, "c", "d"), filepath.Join("c", "d"), true, true},
		{root, "", false, true},
		{root + "x", "", false, false},
		{filepath.Join(string(filepath.Separator), "a"), "", false, false},
		{filepath.Join(root, "..", "z"), "", false, false},
	}
	for _, c := range cases {
		rel, ok := Under(root, c.p)
		if ok != c.under || rel != c.rel {
			t.Errorf("Under(%q, %q) = %q, %v", root, c.p, rel, ok)
		}
		if got := Within(c.p, root); got != c.within {
			t.Errorf("Within(%q, %q) = %v", c.p, root, got)
		}
	}
	if !Within(filepath.Join(root, "x"), string(filepath.Separator)) {
		t.Error("everything is within the file system root")
	}
}

func TestCaseInsensitive(t *testing.T) {
	old := caseInsensitive
	defer func() { caseInsensitive = old }()
	root := filepath.Join(string(filepath.Separator), "Users", "Me")
	p := filepath.Join(string(filepath.Separator), "users", "me", "Proj")
	caseInsensitive = false
	if Within(p, root) {
		t.Error("case-sensitive: should not match")
	}
	caseInsensitive = true
	if !Within(p, root) || !Equal(root, filepath.Join(string(filepath.Separator), "USERS", "ME")) {
		t.Error("case-insensitive: should match")
	}
}

func TestParentTerminates(t *testing.T) {
	p, _ := filepath.Abs(filepath.Join("x", "y", "z"))
	n := 0
	for d := p; ; n++ {
		next, ok := Parent(d)
		if !ok {
			break
		}
		d = next
		if n > 100 {
			t.Fatal("walk did not terminate")
		}
	}
}

func TestClaudeProjectKey(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Users\me\proj`:   "C--Users-me-proj",
		"/home/me/my.proj_x": "-home-me-my-proj-x",
	} {
		if got := ClaudeProjectKey(in); got != want {
			t.Errorf("ClaudeProjectKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFromRef(t *testing.T) {
	want := filepath.Join("docs", "x.md")
	if got := FromRef("docs/x.md"); got != want {
		t.Errorf("FromRef = %q, want %q", got, want)
	}
}
