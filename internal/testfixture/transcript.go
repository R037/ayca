package testfixture

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Helpers that write synthetic Claude Code transcripts. Tests must never read
// real transcripts.

// ProjectsDir is where the fixture's Claude Code keeps transcripts.
func (f *Fixture) ProjectsDir() string { return f.H(".claude/projects") }

// line encodes v like Node's JSON.stringify: no HTML escaping.
func line(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err)
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

// ToolUse is a tool_use content block.
func ToolUse(id, name string, input map[string]any) map[string]any {
	return map[string]any{"type": "tool_use", "id": id, "name": name, "input": input}
}

// Text is a text content block.
func Text(s string) map[string]any { return map[string]any{"type": "text", "text": s} }

// ToolResult is a tool_result content block.
func ToolResult(id, text string) map[string]any {
	return map[string]any{"type": "tool_result", "tool_use_id": id, "content": text}
}

// Assistant is an assistant record with content blocks. Like Claude Code, it
// writes the timestamp after the message.
func Assistant(ts, session, cwd, uuid string, blocks ...map[string]any) string {
	return recordLine("assistant", ts, session, cwd, uuid, blocks)
}

// UserBlocks is a user record whose content is a list of blocks.
func UserBlocks(ts, session, cwd, uuid string, blocks ...map[string]any) string {
	return recordLine("user", ts, session, cwd, uuid, blocks)
}

func recordLine(typ, ts, session, cwd, uuid string, blocks []map[string]any) string {
	msg := line(map[string]any{"role": typ, "content": blocks})
	return `{"type":"` + typ + `","uuid":` + line(uuid) + `,"message":` + msg +
		`,"timestamp":` + line(ts) + `,"userType":"external","cwd":` + line(cwd) + `,"sessionId":` + line(session) + `,"version":"2.1.337"}`
}

// UserText is a user record whose content is a plain string.
func UserText(ts, session, cwd, uuid, text string) string {
	msg := line(map[string]any{"role": "user", "content": text})
	return `{"type":"user","uuid":` + line(uuid) + `,"message":` + msg +
		`,"timestamp":` + line(ts) + `,"cwd":` + line(cwd) + `,"sessionId":` + line(session) + `}`
}

// CommandText is the text Claude Code stores for a typed slash command.
func CommandText(name, args string) string {
	return "<command-message>" + strings.TrimPrefix(name, "/") + "</command-message>\n<command-name>" + name +
		"</command-name>\n<command-args>" + args + "</command-args>"
}

// WriteLines writes a transcript file (parent folders are created).
func WriteLines(t testing.TB, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}
