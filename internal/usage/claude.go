package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/R037/ayca/internal/discovery"
)

// Markers a line must contain before it is decoded. Most lines have none.
var (
	markerToolUse = []byte(`"tool_use"`)
	markerCommand = []byte(`<command-name>`)
	// Some writers escape "<" as \u003c.
	markerCommandEsc = []byte(`\u003ccommand-name`)
)

// ---------------------------------------------------------------- decoding
//
// These types are the only view AYCA takes of a transcript line. They hold
// names and ids, never text. content and cmdText implement json.Unmarshaler
// so that message text and tool inputs are inspected while being decoded and
// then dropped: nothing but the extracted names outlives the line.

type record struct {
	Type      string  `json:"type"`
	Timestamp string  `json:"timestamp"`
	Cwd       string  `json:"cwd"`
	SessionID string  `json:"sessionId"`
	UUID      string  `json:"uuid"`
	Message   message `json:"message"`
}

type message struct {
	Content content `json:"content"`
}

func (m *message) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || b[0] != '{' {
		return nil
	}
	var v struct {
		Content content `json:"content"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	m.Content = v.Content
	return nil
}

// toolUse is what a tool_use block gives: ids and names only.
type toolUse struct {
	ID, Name, Skill, SubagentType string
}

// content keeps the tool uses and the slash command of one message.
type content struct {
	tools   []toolUse
	command string // name from <command-name>, without the slash
}

type block struct {
	Type  string    `json:"type"`
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Input toolInput `json:"input"`
	Text  cmdText   `json:"text"`
}

// toolInput decodes only the two names AYCA needs out of a tool's input.
type toolInput struct{ skill, subagentType string }

func (t *toolInput) UnmarshalJSON(b []byte) error {
	if len(b) == 0 || b[0] != '{' {
		return nil
	}
	var v struct {
		Skill        string `json:"skill"`
		SubagentType string `json:"subagent_type"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return nil // an odd input is not a malformed line
	}
	t.skill, t.subagentType = v.Skill, v.SubagentType
	return nil
}

// cmdText inspects a text value. Only text that starts with a command tag is
// decoded, and only the command name is kept.
type cmdText struct{ command string }

var (
	cmdPrefix    = []byte(`"<command-`)
	cmdPrefixEsc = []byte(`"\u003ccommand-`)
)

func (c *cmdText) UnmarshalJSON(b []byte) error {
	if !bytes.HasPrefix(b, cmdPrefix) && !bytes.HasPrefix(b, cmdPrefixEsc) {
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return nil
	}
	c.command = commandName(s)
	return nil
}

// commandName extracts the name from "<command-message>…</command-message>
// <command-name>/name</command-name>…". It returns "" for any text that
// doesn't start with a command tag, so pasted text that merely mentions one
// doesn't count.
func commandName(s string) string {
	if !strings.HasPrefix(strings.TrimSpace(s), "<command-") {
		return ""
	}
	const open, closeTag = "<command-name>", "</command-name>"
	i := strings.Index(s, open)
	if i < 0 {
		return ""
	}
	rest := s[i+len(open):]
	j := strings.Index(rest, closeTag)
	if j < 0 {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(rest[:j]), "/")
}

func (c *content) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return nil
	}
	switch b[0] {
	case '"':
		var t cmdText
		if err := t.UnmarshalJSON(b); err != nil {
			return err
		}
		c.command = t.command
	case '[':
		var blocks []block
		if err := json.Unmarshal(b, &blocks); err != nil {
			return err
		}
		for _, bl := range blocks {
			switch bl.Type {
			case "tool_use":
				c.tools = append(c.tools, toolUse{ID: bl.ID, Name: bl.Name, Skill: bl.Input.skill, SubagentType: bl.Input.subagentType})
			case "text":
				if c.command == "" {
					c.command = bl.Text.command
				}
			}
		}
	}
	return nil
}

// ---------------------------------------------------------------- timestamps

// Transcript timestamps are UTC with millisecond precision
// ("2026-12-07T10:11:12.345Z", 24 bytes), which sort as text. Lines are
// compared as text so that most of them need no time parsing.

const tsLen = 24

type stamp [tsLen]byte

const tsLayout = "2006-01-02T15:04:05.000Z"

var tsKey = []byte(`"timestamp":"`)

// quickStamp looks for the record's timestamp near the end of the line.
func quickStamp(line []byte) (stamp, bool) {
	tail := line
	if len(tail) > 1500 {
		tail = tail[len(tail)-1500:]
	}
	i := bytes.LastIndex(tail, tsKey)
	if i < 0 {
		return stamp{}, false
	}
	s := tail[i+len(tsKey):]
	if len(s) <= tsLen || s[tsLen] != '"' || s[tsLen-1] != 'Z' {
		return stamp{}, false
	}
	var st stamp
	copy(st[:], s[:tsLen])
	return st, true
}

func stampOf(t time.Time) stamp {
	var st stamp
	copy(st[:], t.UTC().Format(tsLayout))
	return st
}

func (s stamp) time() time.Time {
	t, _ := time.Parse(tsLayout, string(s[:]))
	return t
}

// ---------------------------------------------------------------- files

type fileJob struct {
	path    string
	session string // from the file name (or, for subagent files, the folder)
	sub     bool
	folder  string // project folder name under projects/
}

type fileResult struct {
	job       fileJob
	opened    bool
	uses      []Use
	from, to  stamp
	has       bool // from and to are set
	active    bool // at least one record in the window
	malformed int
	err       error
	session   string // Codex: the session the file belongs to
}

// listFiles returns every transcript file that may be in the window.
func listFiles(projects string, since time.Time) ([]fileJob, []discovery.Warning) {
	var jobs []fileJob
	var warns []discovery.Warning
	dirs, err := os.ReadDir(projects)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			warns = append(warns, discovery.Warning{Path: projects, Err: err.Error()})
		}
		return nil, warns
	}
	fresh := func(e os.DirEntry) bool {
		if since.IsZero() {
			return true
		}
		fi, err := e.Info()
		return err != nil || !fi.ModTime().Before(since)
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		dir := filepath.Join(projects, d.Name())
		entries, err := os.ReadDir(dir)
		if err != nil {
			warns = append(warns, discovery.Warning{Path: dir, Err: err.Error()})
			continue
		}
		for _, e := range entries {
			switch {
			case e.IsDir():
				sdir := filepath.Join(dir, e.Name(), "subagents")
				subs, err := os.ReadDir(sdir)
				if err != nil {
					continue // most sessions have no subagents
				}
				for _, s := range subs {
					if !s.IsDir() && strings.HasSuffix(s.Name(), ".jsonl") && fresh(s) {
						jobs = append(jobs, fileJob{path: filepath.Join(sdir, s.Name()), session: e.Name(), sub: true, folder: d.Name()})
					}
				}
			case strings.HasSuffix(e.Name(), ".jsonl") && fresh(e):
				jobs = append(jobs, fileJob{path: filepath.Join(dir, e.Name()), session: strings.TrimSuffix(e.Name(), ".jsonl"), folder: d.Name()})
			}
		}
	}
	return jobs, warns
}

// parseFiles scans the files with a worker pool. Results come back in job
// order, so merging them is deterministic.
func parseFiles(jobs []fileJob, since time.Time) []fileResult {
	return runPool(jobs, func(j fileJob) fileResult { return parseFile(j, since) })
}

// runPool applies f to every job on GOMAXPROCS workers, keeping job order.
func runPool[J, R any](jobs []J, f func(J) R) []R {
	results := make([]R, len(jobs))
	idx := make(chan int)
	var wg sync.WaitGroup
	for range max(1, min(runtime.GOMAXPROCS(0), len(jobs))) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range idx {
				results[i] = f(jobs[i])
			}
		}()
	}
	for i := range jobs {
		idx <- i
	}
	close(idx)
	wg.Wait()
	return results
}

func parseFile(job fileJob, since time.Time) fileResult {
	fr := fileResult{job: job}
	f, err := os.Open(job.path)
	if err != nil {
		fr.err = err
		return fr
	}
	defer f.Close()
	fr.opened = true
	parseStream(f, job, since, &fr)
	return fr
}

// parseStream reads lines of any length from r.
func parseStream(r io.Reader, job fileJob, since time.Time, fr *fileResult) {
	br := bufio.NewReaderSize(r, 1<<20)
	var since24 stamp
	if !since.IsZero() {
		since24 = stampOf(since)
	}
	var buf []byte
	lastCwd := ""
	for {
		var line []byte
		var err error
		line, buf, err = readLine(br, buf)
		last := err != nil // io.EOF: no newline after this line
		if len(line) > 0 {
			processLine(line, last, job, since, since24, &lastCwd, fr)
		}
		if err != nil {
			if err != io.EOF {
				fr.err = err
			}
			return
		}
	}
}

// readLine returns the next line without its newline, however long it is.
// buf is scratch space for lines longer than the reader's buffer.
func readLine(br *bufio.Reader, buf []byte) (line, scratch []byte, err error) {
	buf = buf[:0]
	for {
		frag, e := br.ReadSlice('\n')
		switch e {
		case nil:
			if len(buf) == 0 {
				return trimEOL(frag), buf, nil
			}
			buf = append(buf, frag...)
			return trimEOL(buf), buf, nil
		case bufio.ErrBufferFull:
			buf = append(buf, frag...)
		default:
			buf = append(buf, frag...)
			return trimEOL(buf), buf, e
		}
	}
}

func trimEOL(b []byte) []byte {
	b = bytes.TrimSuffix(b, []byte("\n"))
	return bytes.TrimSuffix(b, []byte("\r"))
}

func (fr *fileResult) widen(st stamp) {
	fr.active = true
	if !fr.has {
		fr.from, fr.to, fr.has = st, st, true
		return
	}
	if bytes.Compare(st[:], fr.from[:]) < 0 {
		fr.from = st
	}
	if bytes.Compare(st[:], fr.to[:]) > 0 {
		fr.to = st
	}
}

func processLine(line []byte, last bool, job fileJob, since time.Time, since24 stamp, lastCwd *string, fr *fileResult) {
	isTool := bytes.Contains(line, markerToolUse)
	isCmd := bytes.Contains(line, markerCommand) || bytes.Contains(line, markerCommandEsc)
	if !isTool && !isCmd {
		// Lines that are not decoded only feed the history bounds. quickStamp
		// is approximate: it finds most record timestamps, may miss some and
		// may hit a nested one. That only affects the history's from/to and
		// session count, never a counted use.
		if st, ok := quickStamp(line); ok {
			if !since.IsZero() && bytes.Compare(st[:], since24[:]) < 0 {
				return // before the window
			}
			fr.widen(st)
		}
		return
	}
	var rec record
	if err := json.Unmarshal(line, &rec); err != nil {
		if !last { // an unparseable last line is a file still being written
			fr.malformed++
		}
		return
	}
	if rec.Cwd != "" {
		*lastCwd = rec.Cwd
	}
	cwd := rec.Cwd
	if cwd == "" {
		cwd = *lastCwd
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
	session := job.session
	if !job.sub && rec.SessionID != "" {
		session = rec.SessionID
	}
	base := Use{Agent: discovery.AgentClaude, Session: session, Time: ts.UTC(), Cwd: cwd, folder: job.folder}

	switch rec.Type {
	case "assistant":
		for _, tu := range rec.Message.Content.tools {
			u := base
			switch {
			case tu.Name == "Skill" && tu.Skill != "":
				u.Kind, u.Name = KindSkill, tu.Skill
			case tu.Name == "Agent" || tu.Name == "Task":
				u.Kind, u.Name = KindSubagent, tu.SubagentType
				if u.Name == "" {
					u.Name = "general-purpose"
				}
			case strings.HasPrefix(tu.Name, "mcp__"):
				// Name holds "<server>__<tool>"; match.go splits it, because
				// a server name may itself contain "__".
				u.Kind, u.Name = KindMCP, strings.TrimPrefix(tu.Name, "mcp__")
			default:
				continue
			}
			if tu.ID != "" {
				u.key = "t:" + tu.ID
			} else {
				u.key = "t:" + rec.UUID + ":" + tu.Name + ":" + u.Name
			}
			fr.uses = append(fr.uses, u)
		}
	case "user":
		if name := rec.Message.Content.command; name != "" {
			u := base
			u.Kind, u.Name = KindCommand, name
			if rec.UUID != "" {
				u.key = "c:" + rec.UUID
			} else {
				u.key = "c:" + session + ":" + rec.Timestamp + ":" + name
			}
			fr.uses = append(fr.uses, u)
		}
	}
}

// ---------------------------------------------------------------- scan

type claudeScan struct {
	uses    []Use
	files   int
	history History
	warns   []discovery.Warning
}

// readClaude lists, parses and merges the transcripts under dir.
func readClaude(claudeDir string, since time.Time) claudeScan {
	jobs, warns := listFiles(filepath.Join(claudeDir, "projects"), since)
	results := parseFiles(jobs, since)

	cs := claudeScan{warns: warns, history: History{Agent: discovery.AgentClaude, Available: true}}
	sessions := map[string]struct{}{}
	seen := map[string]int{} // dedupe key -> index in cs.uses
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
			sessions[r.job.session] = struct{}{}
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

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
