// Package jsonout converts discovery and budget results into a stable,
// machine-readable JSON document. It uses dedicated output structs so that
// internal renames cannot change the format. It is read-only.
package jsonout

import (
	"encoding/json"
	"io"
	"os"
	"time"

	"github.com/R037/ayca/internal/budget"
	"github.com/R037/ayca/internal/discovery"
	"github.com/R037/ayca/internal/effective"
	"github.com/R037/ayca/internal/usage"
)

// SchemaVersion is bumped on incompatible changes to the document.
const SchemaVersion = 1

// Doc is the top-level JSON document.
type Doc struct {
	SchemaVersion int       `json:"schema_version"`
	AycaVersion   string    `json:"ayca_version"`
	Project       Project   `json:"project"`
	OutputStyle   string    `json:"output_style,omitempty"`
	Items         []Item    `json:"items"`
	Budget        []Agent   `json:"budget"`
	Warnings      []Warning `json:"warnings"`
	// Present only when transcripts were scanned (no --no-usage).
	UsageHistory   []History   `json:"usage_history,omitempty"`
	UsageUnmatched []Unmatched `json:"usage_unmatched,omitempty"`
}

// Usage is how often a skill, subagent, command or MCP item was used,
// according to the agent's local transcripts. It is present on every such item
// when transcripts were scanned. {"sessions": 0} means scanned, nothing found.
// "here" counts the sessions inside the project root; for items that apply
// only to this project, "sessions" is the same number. On the claude.ai
// connectors item, "tools" holds calls per connector.
type Usage struct {
	Sessions  int            `json:"sessions"`
	Calls     int            `json:"calls,omitempty"`
	Here      int            `json:"here,omitempty"`
	FirstUsed string         `json:"first_used,omitempty"`
	LastUsed  string         `json:"last_used,omitempty"`
	Tools     map[string]int `json:"tools,omitempty"`
	Ambiguous bool           `json:"ambiguous,omitempty"`
	Inferred  bool           `json:"inferred,omitempty"`
}

// History says what the usage scan covered for one agent.
type History struct {
	Agent     string         `json:"agent"`
	Available bool           `json:"available"`
	Reason    string         `json:"reason,omitempty"`
	Files     int            `json:"files"`
	Sessions  int            `json:"sessions"`
	From      string         `json:"from,omitempty"`
	To        string         `json:"to,omitempty"`
	Builtin   map[string]int `json:"builtin,omitempty"` // built-in subagent types -> sessions
}

// Unmatched is a use that matches no discovered item.
type Unmatched struct {
	Agent    string `json:"agent"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Sessions int    `json:"sessions"`
	LastUsed string `json:"last_used,omitempty"`
}

func utc(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// Project locates the inspected project.
type Project struct {
	Root string `json:"root"`
	Cwd  string `json:"cwd"`
}

// Item is one discovered piece of context.
//
// The optional "found" and "load" fields were added without changing the
// schema version (they are purely additive):
//
//   - found: one entry per (agent, path, mechanism) that found the item, as
//     {"agent", "path", "mechanism", "provider"?, "disabled"?, "disabled_by"?,
//     "override"?, "shadowed_by"?}. "disabled_by" is the settings file whose
//     skillOverrides turned the skill off; "override" is any other
//     skillOverrides value (not modelled).
//     Only top-level items carry findings.
//   - invoke_name: the name the agent lists and invokes the item by, present
//     only when it differs from "name" (skills synced from claude.ai, for
//     example "anthropic-skills:pdf").
//   - load: one entry per agent in "agents", classifying how that agent loads
//     the item (including child items, classified under their parents), as
//     {"agent", "state", "reason", "confidence"}. State is one of startup,
//     listed, on-demand, conditional, invocation, event, enforced, disabled,
//     shadowed, not-loaded, unknown. It documents known agent behaviour and
//     does not claim what a running session received.
type Item struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	InvokeName  string         `json:"invoke_name,omitempty"`
	Path        string         `json:"path"`
	Target      string         `json:"target,omitempty"`
	Aliases     []string       `json:"aliases,omitempty"`
	Category    string         `json:"category"`
	Scope       string         `json:"scope"`
	Agents      []string       `json:"agents"`
	IsDir       bool           `json:"is_dir,omitempty"`
	Virtual     bool           `json:"virtual,omitempty"`
	Missing     bool           `json:"missing,omitempty"`
	DeferredFor []string       `json:"deferred_for,omitempty"`
	Note        string         `json:"note,omitempty"`
	Info        string         `json:"info,omitempty"`
	Config      map[string]any `json:"config,omitempty"`
	SizeBytes   int64          `json:"size_bytes,omitempty"`
	TokensEst   int64          `json:"tokens_est,omitempty"`
	Startup     []Startup      `json:"startup,omitempty"`
	Children    []Item         `json:"children,omitempty"`
	Found       []Found        `json:"found,omitempty"`
	Load        []Load         `json:"load,omitempty"`
	Usage       *Usage         `json:"usage,omitempty"`
	// UsageByAgent is the same per agent that read the item ("claude", "codex");
	// "usage" is the combined total.
	UsageByAgent map[string]Usage `json:"usage_by_agent,omitempty"`
}

// Found records one way an agent finds an item.
type Found struct {
	Agent      string `json:"agent"`
	Path       string `json:"path"`
	Mechanism  string `json:"mechanism"`
	Provider   string `json:"provider,omitempty"`
	Disabled   bool   `json:"disabled,omitempty"`
	DisabledBy string `json:"disabled_by,omitempty"`
	Override   string `json:"override,omitempty"`
	ShadowedBy string `json:"shadowed_by,omitempty"`
}

// Load says how one agent loads an item.
type Load struct {
	Agent      string `json:"agent"`
	State      string `json:"state"`
	Reason     string `json:"reason"`
	Confidence string `json:"confidence"`
}

// Startup says how an item counts toward one agent's startup context.
type Startup struct {
	Agent  string `json:"agent"`
	Tokens int    `json:"tokens"`
	How    string `json:"how"`
}

// Agent is the startup budget of one agent.
type Agent struct {
	Agent      string     `json:"agent"`
	Window     int        `json:"window"`
	Tokens     int        `json:"tokens"`
	Percent    float64    `json:"percent"`
	ByCategory []Category `json:"by_category"`
	Entries    []Entry    `json:"entries"`
	NotCounted []string   `json:"not_counted,omitempty"`
	Notes      []string   `json:"notes,omitempty"`
}

// Category is a per-category subtotal.
type Category struct {
	Category string `json:"category"`
	Items    int    `json:"items"`
	Tokens   int    `json:"tokens"`
}

// Entry is one counted startup entry.
type Entry struct {
	ItemID   string `json:"item_id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Category string `json:"category"`
	Tokens   int    `json:"tokens"`
	How      string `json:"how"`
}

// Warning is a non-fatal discovery problem.
type Warning struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// Build converts a discovery result and budget report into a Doc.
func Build(res discovery.Result, rep budget.Report, version string) Doc {
	return BuildWithUsage(res, rep, version, nil)
}

// BuildWithUsage is Build plus the usage report (nil: no usage fields).
func BuildWithUsage(res discovery.Result, rep budget.Report, version string, ur *usage.Report) Doc {
	d := Doc{
		SchemaVersion: SchemaVersion,
		AycaVersion:   version,
		Project:       Project{Root: res.Env.ProjectRoot, Cwd: res.Env.Cwd},
		OutputStyle:   res.OutputStyle,
		Items:         []Item{},
		Budget:        []Agent{},
		Warnings:      []Warning{},
	}

	// Index startup entries by item ID, per agent, in report order.
	startup := map[string][]Startup{}
	for _, a := range rep.Agents {
		sums := map[string]int{}
		var order []string
		hows := map[string]string{}
		for _, e := range a.Entries {
			if _, ok := sums[e.ItemID]; !ok {
				order = append(order, e.ItemID)
				hows[e.ItemID] = e.How
			}
			sums[e.ItemID] += e.Tokens
		}
		for _, id := range order {
			startup[id] = append(startup[id], Startup{Agent: a.Agent, Tokens: sums[id], How: hows[id]})
		}
	}

	ctx := effective.ContextOf(res)
	for i := range res.Items {
		d.Items = append(d.Items, buildItemAt(&res.Items[i], nil, startup, ctx, ur))
	}
	for _, a := range rep.Agents {
		ag := Agent{
			Agent: a.Agent, Window: a.Window, Tokens: a.Tokens,
			Percent:    float64(int(a.Percent()*10+0.5)) / 10,
			ByCategory: []Category{}, Entries: []Entry{},
			NotCounted: a.NotCounted, Notes: a.Notes,
		}
		for _, st := range a.ByCategory() {
			ag.ByCategory = append(ag.ByCategory, Category{Category: string(st.Category), Items: st.Count, Tokens: st.Tokens})
		}
		for _, e := range a.Entries {
			ag.Entries = append(ag.Entries, Entry{ItemID: e.ItemID, Name: e.Name, Path: e.Path, Category: string(e.Category), Tokens: e.Tokens, How: e.How})
		}
		d.Budget = append(d.Budget, ag)
	}
	for _, w := range res.Warnings {
		d.Warnings = append(d.Warnings, Warning{Path: w.Path, Error: w.Err})
	}
	if ur != nil {
		for _, w := range ur.Warnings {
			d.Warnings = append(d.Warnings, Warning{Path: w.Path, Error: w.Err})
		}
		for _, h := range ur.History {
			d.UsageHistory = append(d.UsageHistory, History{Agent: h.Agent, Available: h.Available, Reason: h.Reason,
				Files: h.Files, Sessions: h.Sessions, From: utc(h.From), To: utc(h.To), Builtin: h.Builtin})
		}
		for _, u := range ur.Unmatched {
			d.UsageUnmatched = append(d.UsageUnmatched, Unmatched{Agent: u.Agent, Kind: u.Kind, Name: u.Name, Sessions: u.Sessions, LastUsed: utc(u.LastUsed)})
		}
	}
	return d
}

func buildItem(it *discovery.Item, startup map[string][]Startup) Item {
	return buildItemAt(it, nil, startup, effective.Context{}, nil)
}

// buildItemAt converts it; parents are its ancestors (outermost first), so
// children are classified under their parents.
func buildItemAt(it *discovery.Item, parents []*discovery.Item, startup map[string][]Startup, ctx effective.Context, ur *usage.Report) Item {
	chain := append(append([]*discovery.Item{}, parents...), it)
	out := Item{
		ID: it.ID, Name: it.Name, InvokeName: it.InvokeName, Path: it.Path, Target: it.Target,
		Aliases: it.Aliases, Category: string(it.Category), Scope: string(it.Scope),
		Agents: it.Agents, IsDir: it.IsDir, Virtual: it.Virtual, Missing: it.Missing,
		DeferredFor: it.DeferredFor, Note: it.Note, Info: it.Info, Config: it.Config,
		Startup: startup[it.ID],
	}
	if out.Agents == nil {
		out.Agents = []string{}
	}
	if !it.IsDir && !it.Virtual && !it.Missing {
		if fi, err := os.Stat(it.Path); err == nil && fi.Mode().IsRegular() {
			out.SizeBytes = fi.Size()
			out.TokensEst = (fi.Size() + 3) / 4 // same bytes/4 rule as the preview
		}
	}
	for i := range it.Children {
		out.Children = append(out.Children, buildItemAt(&it.Children[i], chain, startup, ctx, ur))
	}
	if ur != nil {
		if u, ok := ur.ByItem[it.ID]; ok {
			c := jsonUsage(u)
			out.Usage = &c
			for _, a := range discovery.AllAgents {
				if au, ok := ur.For(a, it.ID); ok {
					if out.UsageByAgent == nil {
						out.UsageByAgent = map[string]Usage{}
					}
					out.UsageByAgent[a] = jsonUsage(au)
				}
			}
		}
	}
	for _, f := range it.Found {
		out.Found = append(out.Found, Found{Agent: f.Agent, Path: f.Path, Mechanism: string(f.Mechanism),
			Provider: f.Provider, Disabled: f.Disabled, DisabledBy: f.DisabledBy, Override: f.Override, ShadowedBy: f.ShadowedBy})
	}
	for _, a := range it.Agents {
		l := effective.ClassifyPath(chain, a, ctx)
		out.Load = append(out.Load, Load{Agent: a, State: string(l.State), Reason: l.Reason, Confidence: string(l.Confidence)})
	}
	return out
}

func jsonUsage(u usage.Usage) Usage {
	return Usage{Sessions: u.Sessions, Calls: u.Calls, Here: u.Here, FirstUsed: utc(u.FirstUsed), LastUsed: utc(u.LastUsed),
		Tools: u.Tools, Ambiguous: u.Ambiguous, Inferred: u.Inferred}
}

// Write encodes d as indented JSON without HTML escaping.
func Write(w io.Writer, d Doc) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(d)
}
