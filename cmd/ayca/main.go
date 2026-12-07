// Command ayca — All Your Context Are Belong To Us. Know what your agents know.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/R037/ayca/internal/budget"
	"github.com/R037/ayca/internal/discovery"
	"github.com/R037/ayca/internal/jsonout"
	"github.com/R037/ayca/internal/preview"
	"github.com/R037/ayca/internal/tree"
	"github.com/R037/ayca/internal/tui"
	"github.com/R037/ayca/internal/usage"
)

// version is set with -ldflags by `make build`; otherwise it comes from
// the module version that `go install …@v0.1.0` records in the binary.
var version = ""

func versionString() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("ayca", flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("path", "", "project directory to inspect (default: current directory)")
	agentFlag := fs.String("agent", "", "only show context for these agents, comma-separated: "+strings.Join(discovery.AllAgents, ","))
	window := fs.String("window", "", "context window size to compare against, e.g. 200k or 1m (default: per agent — claude 200k, codex 272k, cursor 200k)")
	list := fs.Bool("list", false, "print discovered context as plain text and exit (no TUI)")
	jsonOut := fs.Bool("json", false, "print discovered context and the startup budget as JSON to stdout and exit (no TUI; for scripts and AI agents; cannot be combined with --list)")
	view := fs.String("view", "", "view to start the TUI in: "+strings.Join(tui.ViewNames(), ", ")+" (default hierarchy)")
	since := fs.String("since", "", "only count usage since this time, for --list and --json: a duration (30d, 12w, 48h) or a date (2026-10-01) (default: all history still on disk)")
	noUsage := fs.Bool("no-usage", false, "don't read session transcripts: no usage history in --list and --json")
	showVersion := fs.Bool("version", false, "print version and exit")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "AYCA — All Your Context Are Belong To Us. Know what your agents know.\n\nUsage: ayca [flags]\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, "ayca", versionString())
		return 0
	}

	if *jsonOut && *list {
		fmt.Fprintln(stderr, "ayca: --json and --list cannot be used together")
		return 2
	}

	startView := *view
	if startView == "" {
		startView = tui.ViewNames()[0]
	}
	if !slices.Contains(tui.ViewNames(), strings.ToLower(startView)) {
		fmt.Fprintf(stderr, "ayca: unknown view %q (supported: %s)\n", *view, strings.Join(tui.ViewNames(), ", "))
		return 2
	}

	agents, err := parseAgents(*agentFlag)
	if err != nil {
		fmt.Fprintln(stderr, "ayca:", err)
		return 2
	}
	var windows map[string]int
	if *window != "" {
		w, err := budget.ParseWindow(*window)
		if err != nil {
			fmt.Fprintln(stderr, "ayca:", err)
			return 2
		}
		windows = map[string]int{}
		for _, a := range discovery.AllAgents {
			windows[a] = w
		}
	}
	var sinceTime time.Time
	if *since != "" {
		t, err := usage.ParseSince(*since, time.Now())
		if err != nil {
			fmt.Fprintln(stderr, "ayca:", err)
			return 2
		}
		sinceTime = t
	}
	env, err := discovery.NewEnv(*path)
	if err != nil {
		fmt.Fprintln(stderr, "ayca:", err)
		return 1
	}
	res := discovery.Discover(env, agents)

	// Transcripts are read only for --list and --json, and never with --no-usage.
	var usageRep *usage.Report
	if (*jsonOut || *list) && !*noUsage {
		r := usage.Scan(res, usage.Options{Since: sinceTime, Agents: agents})
		usageRep = &r
		res.Warnings = append(res.Warnings, r.Warnings...)
	}

	if *jsonOut {
		doc := jsonout.BuildWithUsage(res, budget.Estimate(res, agents, windows), versionString(), usageRep)
		if err := jsonout.Write(stdout, doc); err != nil {
			fmt.Fprintln(stderr, "ayca:", err)
			return 1
		}
		return 0
	}

	if *list {
		printList(stdout, res)
		printBudget(stdout, budget.Estimate(res, agents, windows), usageRep, time.Now())
		return 0
	}

	// Detect the background before Bubble Tea takes over the terminal.
	renderer := preview.NewRenderer(lipgloss.HasDarkBackground())
	model, err := tui.New(res, agents, windows, renderer).WithView(startView)
	if err != nil {
		fmt.Fprintln(stderr, "ayca:", err)
		return 2
	}
	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(stderr, "ayca:", err)
		return 1
	}
	return 0
}

func parseAgents(s string) ([]string, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	var out []string
	for _, a := range strings.Split(s, ",") {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" {
			continue
		}
		if !slices.Contains(discovery.AllAgents, a) {
			return nil, fmt.Errorf("unknown agent %q (supported: %s)", a, strings.Join(discovery.AllAgents, ", "))
		}
		if !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out, nil
}

func printList(w io.Writer, res discovery.Result) {
	env := res.Env
	fmt.Fprintf(w, "Project: %s\n", env.Tilde(env.ProjectRoot))
	if env.Cwd != env.ProjectRoot {
		fmt.Fprintf(w, "Cwd:     %s\n", env.Tilde(env.Cwd))
	}
	for _, cat := range tree.Build(res.Items) {
		fmt.Fprintf(w, "\n%s\n", cat.Label)
		for _, sc := range cat.Children {
			fmt.Fprintf(w, "  %s\n", sc.Label)
			for _, n := range sc.Children {
				it := n.Item
				line := fmt.Sprintf("    %-40s [%s]  %s", it.Name, strings.Join(it.Agents, ","), env.Tilde(it.Path))
				if it.Target != "" {
					line += " -> " + env.Tilde(it.Target)
				}
				if it.Note != "" {
					line += "  (" + it.Note + ")"
				}
				fmt.Fprintln(w, line)
				for _, a := range it.Aliases {
					fmt.Fprintf(w, "      also at %s\n", env.Tilde(a))
				}
			}
		}
	}
	if len(res.Warnings) > 0 {
		fmt.Fprintf(w, "\nWarnings\n")
		for _, wr := range res.Warnings {
			fmt.Fprintf(w, "  %s: %s\n", env.Tilde(wr.Path), wr.Err)
		}
	}
}

func printBudget(w io.Writer, rep budget.Report, ur *usage.Report, now time.Time) {
	fmt.Fprintf(w, "\nStartup context (estimate: bytes/4, files on disk only)\n")
	for _, a := range rep.Agents {
		fmt.Fprintf(w, "  %-8s ~%s tokens  %.1f%% of %s\n", a.Agent, budget.Human(a.Tokens), a.Percent(), budget.Human(a.Window))
		for _, st := range a.ByCategory() {
			fmt.Fprintf(w, "    %-14s %3d item%-2s %7s tokens\n", tree.CategoryLabel(st.Category), st.Count, map[bool]string{true: "", false: "s"}[st.Count == 1], budget.Human(st.Tokens))
		}
		for _, e := range a.Entries {
			if ur == nil {
				fmt.Fprintf(w, "    %7s  %-40s %s\n", budget.Human(e.Tokens), e.Name, e.How)
				continue
			}
			fmt.Fprintf(w, "    %7s  %-40s %-20s %s\n", budget.Human(e.Tokens), e.Name, e.How, usageText(ur, a.Agent, e.ItemID, now))
		}
		if ur != nil {
			if line := unusedLine(ur, a); line != "" {
				fmt.Fprintf(w, "    %s\n", line)
			}
		}
		for _, n := range a.Notes {
			fmt.Fprintf(w, "    note: %s\n", n)
		}
		if len(a.NotCounted) > 0 {
			fmt.Fprintf(w, "    not counted: %s\n", strings.Join(a.NotCounted, "; "))
		}
	}
}

// usageText is the usage column of a budget entry ("" when the entry has no
// usage, for example an instruction file).
func usageText(ur *usage.Report, agent, id string, now time.Time) string {
	u, ok := ur.ByItem[id]
	h, _ := ur.HistoryFor(agent)
	if !ok || !h.Available {
		return ""
	}
	switch {
	case h.Sessions == 0:
		return "no history"
	case u.Sessions == 0:
		return "never (since " + dateOf(h.From) + ")"
	}
	return fmt.Sprintf("%d session%s \u00b7 %s", u.Sessions, map[bool]string{true: "", false: "s"}[u.Sessions == 1], ago(now, u.LastUsed))
}

// unusedLine totals the entries that were never used (the "listed but never
// used" line under an agent's budget).
func unusedLine(ur *usage.Report, a budget.Agent) string {
	h, ok := ur.HistoryFor(a.Agent)
	if !ok || !h.Available {
		return ""
	}
	if h.Sessions == 0 {
		return "usage: no history"
	}
	items, tokens := 0, 0
	for _, e := range a.Entries {
		if u, ok := ur.ByItem[e.ItemID]; ok && u.Sessions == 0 {
			items++
			tokens += e.Tokens
		}
	}
	return fmt.Sprintf("listed but never used: %d item%s, %s tokens (history since %s, %d sessions)",
		items, map[bool]string{true: "", false: "s"}[items == 1], budget.Human(tokens), dateOf(h.From), h.Sessions)
}

func dateOf(t time.Time) string {
	if t.IsZero() {
		return "?"
	}
	return t.UTC().Format("2006-01-02")
}

// ago formats how long before now t was ("3d ago").
func ago(now, t time.Time) string {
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
