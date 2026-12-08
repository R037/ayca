// Package pathutil holds the small path helpers every package shares, so that
// containment checks, parent walks and slash-written references behave the
// same on Linux, macOS and Windows.
package pathutil

import (
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// caseInsensitive says whether paths compare without regard to case. Windows
// file systems are case-insensitive (and case-preserving). A variable so
// tests can exercise that branch on any OS.
var caseInsensitive = runtime.GOOS == "windows"

func eq(a, b string) bool {
	if caseInsensitive {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// Equal reports whether a and b name the same path (after cleaning), ignoring
// case on Windows.
func Equal(a, b string) bool {
	return eq(filepath.Clean(a), filepath.Clean(b))
}

// Under reports whether p is strictly inside dir and returns p relative to
// dir, in native separators. It is separator-aware (/foo/bar is not inside
// /foo/ba) and case-insensitive on Windows.
func Under(dir, p string) (string, bool) {
	if dir == "" || p == "" {
		return "", false
	}
	dir, p = filepath.Clean(dir), filepath.Clean(p)
	prefix := dir
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}
	if len(p) <= len(prefix) || !eq(p[:len(prefix)], prefix) {
		return "", false
	}
	return p[len(prefix):], true
}

// Within reports whether path is root itself or inside it.
func Within(path, root string) bool {
	if path == "" || root == "" {
		return false
	}
	if Equal(path, root) {
		return true
	}
	_, ok := Under(root, path)
	return ok
}

// Parent returns the parent directory of p and false once p is the top of
// its file system (its own parent). Walks of the form
//
//	for d := start; ; { ...; next, ok := Parent(d); if !ok { break }; d = next }
//
// end at the root on any OS, including Windows volume roots.
func Parent(p string) (string, bool) {
	d := filepath.Dir(p)
	if d == p || d == "." {
		return p, false
	}
	return d, true
}

// FromRef converts a reference written inside file content ("docs/x.md",
// "..\x.md") to native separators. Forward slashes always work; backslashes
// are accepted too on Windows.
func FromRef(ref string) string { return filepath.FromSlash(ref) }

// ToSlash renders a path for display with forward slashes.
func ToSlash(p string) string { return filepath.ToSlash(p) }

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// ClaudeProjectKey is how Claude Code names a project's folder under
// ~/.claude/projects: the absolute path with every character outside
// [A-Za-z0-9] replaced by "-" (so C:\Users\me\proj becomes C--Users-me-proj).
func ClaudeProjectKey(dir string) string { return nonAlnum.ReplaceAllString(dir, "-") }
