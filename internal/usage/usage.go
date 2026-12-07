// Package usage reads the local session transcripts of coding agents and
// reports how often each discovered skill, subagent, command and MCP server
// was used. It is strictly read-only and keeps no cache.
//
// Privacy: transcripts are decoded line by line into small structs that hold
// only names (see claude.go). Message text, tool inputs (apart from the skill
// and subagent names) and tool results are never kept, and never output.
package usage

import (
	"fmt"
	"slices"
	"time"

	"github.com/R037/ayca/internal/discovery"
)

// Use kinds.
const (
	KindSkill    = "skill"
	KindSubagent = "subagent"
	KindCommand  = "command"
	KindMCP      = "mcp"
)

// CursorReason is why Cursor usage is unavailable.
const CursorReason = "Cursor keeps its history in an app database AYCA doesn't read."

// Options controls a scan.
type Options struct {
	Since  time.Time // zero = all history on disk
	Agents []string  // agents to report on; empty = all
}

// Use is one deduplicated use found in a transcript. Internal.
type Use struct {
	Agent, Kind, Name, Tool string
	Session                 string
	Time                    time.Time
	Cwd                     string
	folder                  string // transcript folder name, a fallback for a missing cwd
	key                     string // deduplication key
}

// Usage is the usage of one item.
type Usage struct {
	Sessions  int // distinct sessions (items that load everywhere: all projects)
	Calls     int
	Here      int // distinct sessions inside the project root
	FirstUsed time.Time
	LastUsed  time.Time
	// Tools holds calls per MCP tool. On the claude.ai connectors item it
	// holds calls per connector instead (the connector's name as the key).
	Tools     map[string]int
	Ambiguous bool // several items matched this name; all of them were credited
	Inferred  bool // found indirectly (Codex skills read through SKILL.md)
}

// History describes what was scanned for one agent.
type History struct {
	Agent     string
	Available bool
	Reason    string // when not available
	Files     int
	Sessions  int
	From, To  time.Time
	Builtin   map[string]int // built-in subagent types -> sessions
}

// Unmatched is a use that matches no discovered item.
type Unmatched struct {
	Agent, Kind, Name string
	Sessions, Calls   int
	LastUsed          time.Time
}

// Report is the outcome of a scan.
type Report struct {
	Since   time.Time // the requested start (zero = all history)
	History []History
	// ByItem maps a discovery item ID to its usage. Every eligible item
	// (skill, subagent, command, MCP server, claude.ai connectors) of a
	// scanned agent has an entry, zero-valued when nothing was found.
	// It is the combined usage over all scanned agents: sessions and calls
	// are summed (sessions are distinct per agent), first and last are the
	// min and max, tools are merged, Ambiguous is OR'd and Inferred is set
	// when any part is inferred.
	ByItem map[string]Usage
	// ByAgent maps an agent to its own usage per item ID. An item read by
	// several agents has an entry under each.
	ByAgent   map[string]map[string]Usage
	Unmatched []Unmatched
	Warnings  []discovery.Warning
}

// For returns the usage of one item for one agent.
func (r Report) For(agent, id string) (Usage, bool) {
	u, ok := r.ByAgent[agent][id]
	return u, ok
}

// HistoryFor returns the history of one agent.
func (r Report) HistoryFor(agent string) (History, bool) {
	for _, h := range r.History {
		if h.Agent == agent {
			return h, true
		}
	}
	return History{}, false
}

// Scan reads the transcripts of the requested agents and matches the uses to
// the items in res.
func Scan(res discovery.Result, opts Options) Report {
	agents := opts.Agents
	if len(agents) == 0 {
		agents = discovery.AllAgents
	}
	rep := Report{Since: opts.Since, ByItem: map[string]Usage{}, ByAgent: map[string]map[string]Usage{}}
	for _, a := range discovery.AllAgents {
		if !slices.Contains(agents, a) {
			continue
		}
		switch a {
		case discovery.AgentClaude:
			scanClaude(res, opts, &rep)
		case discovery.AgentCodex:
			scanCodex(res, opts, &rep)
		case discovery.AgentCursor:
			rep.History = append(rep.History, History{Agent: a, Reason: CursorReason})
		}
	}
	for _, a := range discovery.AllAgents {
		for id, u := range rep.ByAgent[a] {
			rep.ByItem[id] = combine(rep.ByItem[id], u, rep.hasItem(id))
		}
	}
	return rep
}

func (r Report) hasItem(id string) bool { _, ok := r.ByItem[id]; return ok }

// combine adds the usage of one more agent to an item's combined usage.
func combine(a, b Usage, have bool) Usage {
	if !have {
		return b
	}
	a.Sessions += b.Sessions
	a.Calls += b.Calls
	a.Here += b.Here
	if !b.FirstUsed.IsZero() && (a.FirstUsed.IsZero() || b.FirstUsed.Before(a.FirstUsed)) {
		a.FirstUsed = b.FirstUsed
	}
	if b.LastUsed.After(a.LastUsed) {
		a.LastUsed = b.LastUsed
	}
	if len(b.Tools) > 0 {
		tools := map[string]int{}
		for k, v := range a.Tools {
			tools[k] += v
		}
		for k, v := range b.Tools {
			tools[k] += v
		}
		a.Tools = tools
	}
	a.Ambiguous = a.Ambiguous || b.Ambiguous
	a.Inferred = a.Inferred || b.Inferred
	return a
}

// ParseSince parses a --since value: a duration counted back from now (30d,
// 12w, 48h) or a date (2026-10-01, or a full RFC 3339 time; dates are UTC).
func ParseSince(s string, now time.Time) (time.Time, error) {
	bad := fmt.Errorf("invalid --since %q (examples: 30d, 12w, 48h, 2026-10-01)", s)
	if len(s) >= 2 {
		unit := s[len(s)-1]
		var n int
		if _, err := fmt.Sscanf(s[:len(s)-1], "%d", &n); err == nil && n >= 0 && fmt.Sprint(n) == s[:len(s)-1] {
			switch unit {
			case 'h':
				return now.Add(-time.Duration(n) * time.Hour), nil
			case 'd':
				return now.AddDate(0, 0, -n), nil
			case 'w':
				return now.AddDate(0, 0, -7*n), nil
			}
			return time.Time{}, bad
		}
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	return time.Time{}, bad
}
