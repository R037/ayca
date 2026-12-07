package usage

import (
	"fmt"
	"time"

	"github.com/R037/ayca/internal/budget"
)

// Text is the usage column of a budget entry ("" when the entry has no usage,
// for example an instruction file, or when the agent's history is unavailable).
// It is shared by --list and the TUI.
func Text(r *Report, agent, id string, now time.Time) string {
	u, ok := r.For(agent, id)
	h, _ := r.HistoryFor(agent)
	if !ok || !h.Available {
		return ""
	}
	switch {
	case h.Sessions == 0:
		return "no history"
	case u.Sessions == 0:
		return "never (since " + Date(h.From) + ")"
	}
	return fmt.Sprintf("%d session%s · %s", u.Sessions, map[bool]string{true: "", false: "s"}[u.Sessions == 1], Ago(now, u.LastUsed))
}

// UnusedLine totals the entries that were never used (the "listed but never
// used" line under an agent's budget). It returns "" when the agent's history
// is unavailable.
func UnusedLine(r *Report, a budget.Agent) string {
	h, ok := r.HistoryFor(a.Agent)
	if !ok || !h.Available {
		return ""
	}
	if h.Sessions == 0 {
		return "usage: no history"
	}
	items, tokens := 0, 0
	for _, e := range a.Entries {
		if u, ok := r.For(a.Agent, e.ItemID); ok && u.Sessions == 0 {
			items++
			tokens += e.Tokens
		}
	}
	return fmt.Sprintf("listed but never used: %d item%s, %s tokens (history since %s, %d sessions)",
		items, map[bool]string{true: "", false: "s"}[items == 1], budget.Human(tokens), Date(h.From), h.Sessions)
}

// Date formats t as a UTC date ("?" when unknown).
func Date(t time.Time) string {
	if t.IsZero() {
		return "?"
	}
	return t.UTC().Format("2006-01-02")
}

// Ago formats how long before now t was ("3d ago").
func Ago(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case t.IsZero():
		return "unknown time"
	case d < time.Hour:
		return "<1h ago"
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}
