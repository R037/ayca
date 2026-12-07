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

// ---------------------------------------------------------------- Codex
//
// Writers for synthetic Codex rollout files: one JSON record per line,
// {"timestamp", "type", "payload"}.

// CodexHome is where the fixture's Codex keeps its data.
func (f *Fixture) CodexHome() string { return f.H(".codex") }

// CodexSessionPath is the rollout file of a session started on the given
// day (YYYY-MM-DD) under sessions/YYYY/MM/DD.
func (f *Fixture) CodexSessionPath(day, name string) string {
	return filepath.Join(f.CodexHome(), "sessions", strings.ReplaceAll(day, "-", "/"), "rollout-"+name+".jsonl")
}

func codexRecord(ts, typ string, payload map[string]any) string {
	return `{"timestamp":` + line(ts) + `,"type":` + line(typ) + `,"payload":` + line(payload) + `}`
}

// CodexSessionMeta is a session_meta record. parent may be "".
func CodexSessionMeta(ts, id, cwd, parent string) string {
	p := map[string]any{"id": id, "session_id": id, "cwd": cwd, "cli_version": "0.171.0", "source": "cli"}
	if parent != "" {
		p["parent_thread_id"] = parent
	}
	return codexRecord(ts, "session_meta", p)
}

// CodexTurnContext is a turn_context record.
func CodexTurnContext(ts, turn, cwd string) string {
	return codexRecord(ts, "turn_context", map[string]any{"turn_id": turn, "cwd": cwd})
}

func codexItem(ts, turn string, item map[string]any) string {
	return codexRecord(ts, "event_msg", map[string]any{"type": "item_completed", "turn_id": turn, "item": item})
}

// CodexMcpCall is an item_completed McpToolCall.
func CodexMcpCall(ts, turn, id, server, tool, result string) string {
	return codexItem(ts, turn, map[string]any{"type": "McpToolCall", "id": id, "server": server, "tool": tool,
		"arguments": map[string]any{}, "status": "completed",
		"result": map[string]any{"content": []any{map[string]any{"type": "text", "text": result}}}})
}

// CodexMcpEnd is the older mcp_tool_call_end event.
func CodexMcpEnd(ts, callID, server, tool string) string {
	return codexRecord(ts, "event_msg", map[string]any{"type": "mcp_tool_call_end", "call_id": callID,
		"invocation": map[string]any{"server": server, "tool": tool}})
}

// CodexParsedRead is a parsed_cmd entry for a file read.
func CodexParsedRead(path string) map[string]any {
	return map[string]any{"type": "read", "name": filepath.Base(path), "path": path, "cmd": "cat " + path}
}

// CodexCommand is an item_completed CommandExecution. command is a string or a
// list of strings; output goes into aggregated_output.
func CodexCommand(ts, turn, id string, command any, parsed []map[string]any, output string) string {
	if parsed == nil {
		parsed = []map[string]any{{"type": "unknown", "cmd": "x"}}
	}
	return codexItem(ts, turn, map[string]any{"type": "CommandExecution", "id": id, "command": command,
		"parsed_cmd": parsed, "aggregated_output": output, "status": "completed", "exit_code": 0})
}

// CodexCustomToolCall is a response_item custom_tool_call (the exec tool,
// whose input is JavaScript).
func CodexCustomToolCall(ts, turn, callID, input string) string {
	return codexRecord(ts, "response_item", map[string]any{"type": "custom_tool_call", "call_id": callID, "name": "exec",
		"input": input, "internal_chat_message_metadata_passthrough": map[string]any{"turn_id": turn}})
}

// CodexFunctionCall is a response_item function_call (older versions).
func CodexFunctionCall(ts, callID, arguments string) string {
	return codexRecord(ts, "response_item", map[string]any{"type": "function_call", "call_id": callID, "name": "shell", "arguments": arguments})
}

// CodexUserMessage is an item_completed UserMessage.
func CodexUserMessage(ts, turn, id, text string) string {
	return codexItem(ts, turn, map[string]any{"type": "UserMessage", "id": id,
		"content": []any{map[string]any{"type": "text", "text": text, "text_elements": []any{}}}})
}
