package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/R037/ayca/internal/discovery"
	"github.com/R037/ayca/internal/pathutil"
)

// Markers a Codex line must contain before it is decoded.
var codexMarkers = [][]byte{
	[]byte(`McpToolCall`), []byte(`mcp_tool_call`), []byte(`SKILL.md`), []byte(`/prompts:`),
	[]byte(`session_meta`), []byte(`turn_context`),
}

// codexBuiltinTools are the tools of Codex's own "codex" resource server.
var codexBuiltinTools = map[string]bool{
	"list_mcp_resources": true, "list_mcp_resource_templates": true, "read_mcp_resource": true,
}

// ---------------------------------------------------------------- skill paths

// skillMatcher recognises the SKILL.md of discovered Codex skills inside a
// piece of text. It only ever returns item IDs: the text is never kept.
type skillMatcher struct {
	paths   []string            // full SKILL.md paths, absolute and ~/ form
	byPath  map[string][]string // path -> item IDs
	folders map[string][]string // folder name -> item IDs
}

// newSkillMatcher builds the match set from every Codex skill item's Path,
// Target and Aliases.
func newSkillMatcher(items []discovery.Item, home string) *skillMatcher {
	m := &skillMatcher{byPath: map[string][]string{}, folders: map[string][]string{}}
	for i := range items {
		it := &items[i]
		if it.Category != discovery.CategorySkill || !it.IsDir || it.Missing || !slices.Contains(it.Agents, discovery.AgentCodex) {
			continue
		}
		dirs := append([]string{it.Path, it.Target}, it.Aliases...)
		var folderNames []string
		for _, d := range dirs {
			if d == "" {
				continue
			}
			d = filepath.Clean(d)
			p := filepath.Join(d, "SKILL.md")
			// A command may name the file with either separator.
			forms := []string{p}
			if sl := filepath.ToSlash(p); sl != p {
				forms = append(forms, sl)
			}
			if home != "" {
				if rel, ok := pathutil.Under(home, p); ok {
					forms = append(forms, "~/"+filepath.ToSlash(rel))
				}
			}
			for _, f := range forms {
				if !slices.Contains(m.byPath[f], it.ID) {
					if _, known := m.byPath[f]; !known {
						m.paths = append(m.paths, f)
					}
					m.byPath[f] = append(m.byPath[f], it.ID)
				}
			}
			if b := filepath.Base(d); !slices.Contains(folderNames, b) {
				folderNames = append(folderNames, b)
			}
		}
		for _, b := range folderNames {
			m.folders[b] = append(m.folders[b], it.ID)
		}
	}
	return m
}

// find returns the IDs of the skills whose SKILL.md s refers to. rel says s is
// a path that may be relative ("skills/foo/SKILL.md").
func (m *skillMatcher) find(s string, rel bool) []string {
	if m == nil || !strings.Contains(s, "SKILL.md") {
		return nil
	}
	var ids []string
	add := func(list []string) {
		for _, id := range list {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	for _, p := range m.paths {
		if strings.Contains(s, p) {
			add(m.byPath[p])
		}
	}
	if len(ids) > 0 {
		return ids
	}
	// Fallback: "/<folder>/SKILL.md" when exactly one skill has that folder
	// name (a backslash works as the separator too).
	if rel {
		s = "/" + s
	}
	for _, tail := range []string{"/SKILL.md", `\SKILL.md`} {
		m.findByFolder(s, tail, add)
	}
	return ids
}

// findByFolder calls add with the skills whose folder name precedes each
// occurrence of tail in s.
func (m *skillMatcher) findByFolder(s, tail string, add func([]string)) {
	for off := 0; ; {
		i := strings.Index(s[off:], tail)
		if i < 0 {
			break
		}
		i += off
		off = i + len(tail)
		j := i
		for j > 0 && !strings.ContainsRune(" \t\r\n\"'`\\()<>;|&=:,/", rune(s[j-1])) {
			j--
		}
		if list := m.folders[s[j:i]]; len(list) == 1 {
			add(list)
		}
	}
}

// ---------------------------------------------------------------- decoding
//
// Like claude.go, these types hold names and ids, never text. Command
// strings, tool inputs and message text are inspected while being decoded
// (the probe types below) and only the matched skill IDs and the /prompts:
// name survive. aggregated_output and results are not decoded at all.

type cRecord struct {
	Type      string   `json:"type"`
	Timestamp string   `json:"timestamp"`
	Payload   cPayload `json:"payload"`
}

type cPayload struct {
	Type           string `json:"type"`
	ID             string `json:"id"`
	SessionID      string `json:"session_id"`
	Cwd            string `json:"cwd"`
	ParentThreadID string `json:"parent_thread_id"`
	TurnID         string `json:"turn_id"`
	CallID         string `json:"call_id"`
	Invocation     struct {
		Server string `json:"server"`
		Tool   string `json:"tool"`
	} `json:"invocation"`
	Meta struct {
		TurnID string `json:"turn_id"`
	} `json:"internal_chat_message_metadata_passthrough"`
	Item cItem `json:"item"`
	// response_item custom_tool_call / function_call, and the older
	// exec_command_end event.
	Input     textProbe `json:"input"`
	Arguments textProbe `json:"arguments"`
	Command   textProbe `json:"command"`
	ParsedCmd parsedCmd `json:"parsed_cmd"`
}

type cItem struct {
	Type      string    `json:"type"`
	ID        string    `json:"id"`
	Server    string    `json:"server"`
	Tool      string    `json:"tool"`
	Command   textProbe `json:"command"`
	ParsedCmd parsedCmd `json:"parsed_cmd"`
	Content   userText  `json:"content"`
}

// newCodexRecord returns a record whose probes look for m's skills.
func newCodexRecord(m *skillMatcher) *cRecord {
	r := &cRecord{}
	r.Payload.Input.m, r.Payload.Arguments.m, r.Payload.Command.m = m, m, m
	r.Payload.ParsedCmd.m = m
	r.Payload.Item.Command.m = m
	r.Payload.Item.ParsedCmd.m = m
	return r
}

// textProbe inspects a string (or a list of strings) for SKILL.md paths.
type textProbe struct {
	m   *skillMatcher
	ids []string
}

func (p *textProbe) UnmarshalJSON(b []byte) error {
	if p.m == nil || len(b) == 0 || (b[0] != '"' && b[0] != '[') {
		return nil
	}
	if b[0] == '"' {
		var s string
		if json.Unmarshal(b, &s) == nil {
			p.ids = p.m.find(s, false)
		}
		return nil
	}
	var list []string
	if json.Unmarshal(b, &list) != nil {
		return nil
	}
	for _, s := range list {
		for _, id := range p.m.find(s, false) {
			if !slices.Contains(p.ids, id) {
				p.ids = append(p.ids, id)
			}
		}
	}
	return nil
}

// parsedCmd inspects the path of every parsed_cmd entry.
type parsedCmd struct {
	m   *skillMatcher
	ids []string
}

func (p *parsedCmd) UnmarshalJSON(b []byte) error {
	if p.m == nil || len(b) == 0 || b[0] != '[' {
		return nil
	}
	var entries []struct {
		Type string `json:"type"`
		Path string `json:"path"`
	}
	if json.Unmarshal(b, &entries) != nil {
		return nil
	}
	for _, e := range entries {
		for _, id := range p.m.find(e.Path, true) {
			if !slices.Contains(p.ids, id) {
				p.ids = append(p.ids, id)
			}
		}
	}
	return nil
}

// userText keeps the /prompts:<name> of a UserMessage's content, nothing else.
type userText struct{ prompt string }

func (u *userText) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || b[0] != '[' {
		return nil
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(b, &blocks) != nil {
		return nil
	}
	for _, bl := range blocks {
		if bl.Type == "text" || bl.Type == "" {
			if name := promptName(bl.Text); name != "" {
				u.prompt = name
				return nil
			}
		}
	}
	return nil
}

// promptName returns "name" for text that starts with "/prompts:name", else "".
func promptName(s string) string {
	rest, ok := strings.CutPrefix(strings.TrimSpace(s), "/prompts:")
	if !ok {
		return ""
	}
	end := 0
	for end < len(rest) && end < 80 {
		c := rest[end]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			break
		}
		end++
	}
	return rest[:end]
}

// ---------------------------------------------------------------- files

// codexStamp reads a line's own timestamp (the first key of a record).
func codexStamp(line []byte) (stamp, bool) {
	head := line
	if len(head) > 256 {
		head = head[:256]
	}
	i := bytes.Index(head, tsKey)
	if i < 0 {
		return stamp{}, false
	}
	s := head[i+len(tsKey):]
	j := bytes.IndexByte(s, '"')
	if j < 0 {
		return stamp{}, false
	}
	s = s[:j]
	if len(s) == tsLen && s[tsLen-1] == 'Z' {
		var st stamp
		copy(st[:], s)
		return st, true
	}
	t, err := time.Parse(time.RFC3339Nano, string(s))
	if err != nil {
		return stamp{}, false
	}
	return stampOf(t), true
}

// codexJobs lists the session files that may be in the window.
func codexJobs(home string, since time.Time) ([]fileJob, []discovery.Warning) {
	var jobs []fileJob
	var warns []discovery.Warning
	walk := func(root string) {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if path == root && errors.Is(err, os.ErrNotExist) {
					return nil
				}
				warns = append(warns, discovery.Warning{Path: path, Err: err.Error()})
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
				return nil
			}
			if !since.IsZero() {
				if fi, err := d.Info(); err == nil && fi.ModTime().Before(since) {
					return nil
				}
			}
			jobs = append(jobs, fileJob{path: path, session: strings.TrimSuffix(d.Name(), ".jsonl")})
			return nil
		})
		if err != nil {
			warns = append(warns, discovery.Warning{Path: root, Err: err.Error()})
		}
	}
	walk(filepath.Join(home, "sessions"))
	walk(filepath.Join(home, "archived_sessions"))
	return jobs, warns
}

// codexState is what a file's earlier records say about the later ones.
type codexState struct {
	session string // from session_meta (the parent's for a child thread)
	cwd     string
	turn    string // latest turn_context turn id
}

// pending is a use whose session may not be known yet (it is resolved when
// the file ends, since session_meta can come after other records).
type pending struct {
	use         Use
	key         string
	needSession bool
}

func parseCodexFile(job fileJob, since time.Time, m *skillMatcher) fileResult {
	fr := fileResult{job: job}
	f, err := os.Open(job.path)
	if err != nil {
		fr.err = err
		return fr
	}
	defer f.Close()
	fr.opened = true
	parseCodexStream(f, job, since, m, &fr)
	return fr
}

func parseCodexStream(r io.Reader, job fileJob, since time.Time, m *skillMatcher, fr *fileResult) {
	br := bufio.NewReaderSize(r, 1<<20)
	var since24 stamp
	if !since.IsZero() {
		since24 = stampOf(since)
	}
	var st codexState
	var pend []pending
	var buf []byte
	for {
		var line []byte
		var err error
		line, buf, err = readLine(br, buf)
		last := err != nil
		if len(line) > 0 {
			processCodexLine(line, last, &st, m, since, since24, fr, &pend)
		}
		if err != nil {
			if err != io.EOF {
				fr.err = err
			}
			break
		}
	}
	fr.session = st.session
	if fr.session == "" {
		fr.session = job.session
	}
	for _, p := range pend {
		u := p.use
		if u.Session == "" {
			u.Session = fr.session
		}
		if p.needSession {
			p.key = u.Session + "|" + p.key
		}
		u.key = p.key
		fr.uses = append(fr.uses, u)
	}
}

func hashLine(line []byte) string {
	h := fnv.New64a()
	h.Write(line)
	return fmt.Sprintf("%x", h.Sum64())
}

func processCodexLine(line []byte, last bool, st *codexState, m *skillMatcher, since time.Time, since24 stamp, fr *fileResult, pend *[]pending) {
	interesting := false
	for _, mk := range codexMarkers {
		if bytes.Contains(line, mk) {
			interesting = true
			break
		}
	}
	if !interesting {
		// Only feeds the history bounds (see processLine in claude.go).
		if stp, ok := codexStamp(line); ok {
			if !since.IsZero() && bytes.Compare(stp[:], since24[:]) < 0 {
				return
			}
			fr.widen(stp)
		}
		return
	}
	rec := newCodexRecord(m)
	if err := json.Unmarshal(line, rec); err != nil {
		if !last {
			fr.malformed++
		}
		return
	}
	pl := &rec.Payload
	// State comes from every session_meta and turn_context, in or out of the
	// window: a session that began before --since still has its id and cwd.
	switch rec.Type {
	case "session_meta":
		if st.session == "" {
			switch {
			case pl.ParentThreadID != "":
				st.session = pl.ParentThreadID // a subagent or reviewer thread counts toward its parent
			case pl.ID != "":
				st.session = pl.ID
			default:
				st.session = pl.SessionID
			}
		}
		if pl.Cwd != "" {
			st.cwd = pl.Cwd
		}
	case "turn_context":
		if pl.Cwd != "" {
			st.cwd = pl.Cwd
		}
		if pl.TurnID != "" {
			st.turn = pl.TurnID
		}
	}
	var ts time.Time
	if rec.Timestamp != "" {
		ts, _ = time.Parse(time.RFC3339Nano, rec.Timestamp)
	}
	if !since.IsZero() && (ts.IsZero() || ts.Before(since)) {
		return
	}
	if !ts.IsZero() {
		fr.widen(stampOf(ts))
	}
	base := Use{Agent: discovery.AgentCodex, Session: st.session, Time: ts.UTC(), Cwd: st.cwd}
	turn := firstNonEmpty(pl.TurnID, pl.Meta.TurnID, st.turn)

	mcp := func(server, tool, id string) {
		if server == "" {
			return
		}
		u := base
		u.Kind, u.Name, u.Tool = KindMCP, server, tool
		key := "m:" + id
		if id == "" {
			key = "m:l:" + hashLine(line)
		}
		*pend = append(*pend, pending{use: u, key: key})
	}
	skills := func(ids []string) {
		for _, id := range ids {
			u := base
			u.Kind, u.Name = KindSkill, id
			*pend = append(*pend, pending{use: u, key: "s:" + turn + "|" + id, needSession: true})
		}
	}

	switch rec.Type {
	case "event_msg":
		switch pl.Type {
		case "item_completed":
			it := &pl.Item
			switch it.Type {
			case "McpToolCall":
				mcp(it.Server, it.Tool, it.ID)
			case "CommandExecution":
				skills(it.Command.ids)
				skills(it.ParsedCmd.ids)
			case "UserMessage":
				if name := it.Content.prompt; name != "" {
					u := base
					u.Kind, u.Name = KindCommand, name
					key, need := "p:"+it.ID, false
					if it.ID == "" {
						key, need = "p:"+rec.Timestamp+"|"+name, true
					}
					*pend = append(*pend, pending{use: u, key: key, needSession: need})
				}
			}
		case "mcp_tool_call_end":
			mcp(pl.Invocation.Server, pl.Invocation.Tool, pl.CallID)
		case "exec_command_end":
			skills(pl.Command.ids)
			skills(pl.ParsedCmd.ids)
		}
	case "response_item":
		switch pl.Type {
		case "custom_tool_call":
			skills(pl.Input.ids)
		case "function_call":
			skills(pl.Arguments.ids)
		}
	}
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

// ---------------------------------------------------------------- scan

type codexScan struct {
	uses    []Use
	history History
	warns   []discovery.Warning
}

func readCodex(home string, since time.Time, m *skillMatcher) codexScan {
	jobs, warns := codexJobs(home, since)
	results := runPool(jobs, func(j fileJob) fileResult { return parseCodexFile(j, since, m) })

	cs := codexScan{warns: warns, history: History{Agent: discovery.AgentCodex, Available: true}}
	sessions := map[string]struct{}{}
	seen := map[string]int{}
	var from, to stamp
	has := false
	for i := range results {
		r := &results[i]
		if r.err != nil {
			cs.warns = append(cs.warns, discovery.Warning{Path: r.job.path, Err: r.err.Error()})
		}
		if !r.opened {
			continue
		}
		cs.history.Files++
		if r.malformed > 0 {
			cs.warns = append(cs.warns, discovery.Warning{Path: r.job.path, Err: fmt.Sprintf("%d malformed line%s skipped", r.malformed, plural(r.malformed))})
		}
		if r.active {
			sessions[r.session] = struct{}{}
		}
		if r.has {
			if !has || bytes.Compare(r.from[:], from[:]) < 0 {
				from = r.from
			}
			if !has || bytes.Compare(r.to[:], to[:]) > 0 {
				to = r.to
			}
			has = true
		}
		for _, u := range r.uses {
			if j, dup := seen[u.key]; dup {
				if !u.Time.IsZero() && (cs.uses[j].Time.IsZero() || u.Time.Before(cs.uses[j].Time)) {
					cs.uses[j].Time = u.Time
				}
				continue
			}
			seen[u.key] = len(cs.uses)
			cs.uses = append(cs.uses, u)
			sessions[u.Session] = struct{}{}
		}
	}
	cs.history.Sessions = len(sessions)
	if has {
		cs.history.From, cs.history.To = from.time(), to.time()
	}
	return cs
}

func scanCodex(res discovery.Result, opts Options, rep *Report) {
	cs := readCodex(res.Env.CodexHome, opts.Since, newSkillMatcher(res.Items, res.Env.Home))
	rep.Warnings = append(rep.Warnings, cs.warns...)
	h := cs.history

	pm := newProjectMatcher(res.Env.ProjectRoot)
	targets := collectTargets(res.Items, discovery.AgentCodex)
	byID := map[string]*target{}
	for _, t := range targets {
		byID[t.id] = t
	}
	groups := map[string]*group{}
	var order []*group
	for _, u := range cs.uses {
		name := u.Name
		if u.Kind == KindMCP {
			name = normServer(name)
		}
		k := u.Kind + "\x00" + name
		if u.Kind == KindMCP && u.Name == "codex" && codexBuiltinTools[u.Tool] {
			k = KindMCP + "\x00builtin:codex"
		}
		g := groups[k]
		if g == nil {
			g = &group{kind: u.Kind, name: name}
			if strings.HasPrefix(k, KindMCP+"\x00builtin:") {
				g.name = "codex"
				g.builtin = true
			}
			groups[k] = g
			order = append(order, g)
		}
		g.all.addUse(u)
		if pm.inside(u) {
			g.here.addUse(u)
		}
	}

	commands := buildIndex(targets, KindCommand)
	servers := buildIndex(targets, KindMCP)
	unmatched := func(g *group) {
		rep.Unmatched = append(rep.Unmatched, Unmatched{
			Agent: discovery.AgentCodex, Kind: g.kind, Name: g.name,
			Sessions: len(g.all.sessions), Calls: g.all.calls, LastUsed: g.all.last,
		})
	}
	builtin := func(g *group) {
		if h.Builtin == nil {
			h.Builtin = map[string]int{}
		}
		h.Builtin[g.name] = len(g.all.sessions)
	}
	for _, g := range order {
		switch g.kind {
		case KindSkill:
			if t := byID[g.name]; t != nil {
				t.inferred = true
				creditTargets([]*target{t}, g, "")
			} else {
				unmatched(g)
			}
		case KindCommand:
			if ts := commands.find(g.name); len(ts) > 0 {
				creditTargets(ts, g, "")
			} else {
				unmatched(g)
			}
		case KindMCP:
			if g.builtin {
				builtin(g)
			} else if ts := servers.find(g.name); len(ts) > 0 {
				creditTargets(ts, g, "")
			} else if g.name == "codex" {
				builtin(g)
			} else {
				unmatched(g)
			}
		}
	}
	rep.finish(discovery.AgentCodex, targets)
	rep.History = append(rep.History, h)
}
