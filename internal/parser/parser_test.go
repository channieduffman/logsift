package parser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestGetProjectKey verifies Claude Code's naming scheme: every
// non-alphanumeric character becomes '-' (SPEC Gotcha 5). In particular a '.'
// in the path (e.g. a dotted username) must be replaced — the bug that broke
// the original C# tool.
func TestGetProjectKey(t *testing.T) {
	got := GetProjectKey("/Users/chandler.duffey/Develop/experiments/logsift")
	want := "-Users-chandler-duffey-Develop-experiments-logsift"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// TestClaudeProjectsDir_ConfigDirOverride verifies CLAUDE_CONFIG_DIR relocates
// the projects dir, matching Claude Code's own resolution.
func TestClaudeProjectsDir_ConfigDirOverride(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "/custom/cfg")
	got := claudeProjectsDir()
	want := filepath.Join("/custom/cfg", "projects")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// TestClaudeProjectsDir_HomeFallback verifies the default is ~/.claude/projects
// when CLAUDE_CONFIG_DIR is unset.
func TestClaudeProjectsDir_HomeFallback(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home dir")
	}
	got := claudeProjectsDir()
	want := filepath.Join(home, ".claude", "projects")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// TestExtractText_StringContent covers the plain-string form of `content`.
func TestExtractText_StringContent(t *testing.T) {
	got := extractText(json.RawMessage(`"hello world"`))
	if got != "hello world" {
		t.Fatalf("got %q, want %q", got, "hello world")
	}
}

// TestExtractText_ArrayContent covers []ContentBlock, joining only text blocks.
func TestExtractText_ArrayContent(t *testing.T) {
	raw := json.RawMessage(`[
		{"type":"text","text":"first"},
		{"type":"tool_use","name":"Bash"},
		{"type":"text","text":"second"}
	]`)
	got := extractText(raw)
	want := "first\nsecond"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// TestExtractText_NestedToolResult covers SPEC Gap 1: tool_result blocks carry a
// nested polymorphic content field that must be recursed into.
func TestExtractText_NestedToolResult(t *testing.T) {
	raw := json.RawMessage(`[
		{"type":"tool_result","content":"nested string"}
	]`)
	if got := extractText(raw); got != "nested string" {
		t.Fatalf("string-nested: got %q, want %q", got, "nested string")
	}

	rawArr := json.RawMessage(`[
		{"type":"tool_result","content":[{"type":"text","text":"deep text"}]}
	]`)
	if got := extractText(rawArr); got != "deep text" {
		t.Fatalf("array-nested: got %q, want %q", got, "deep text")
	}
}

// TestExtractText_Empty returns "" for array content with no text.
func TestExtractText_Empty(t *testing.T) {
	if got := extractText(json.RawMessage(`[{"type":"tool_use","name":"Bash"}]`)); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
	if got := extractText(json.RawMessage(``)); got != "" {
		t.Fatalf("empty raw: got %q, want empty", got)
	}
}

// TestCountToolUses counts top-level tool_use blocks only; string content -> 0.
func TestCountToolUses(t *testing.T) {
	raw := json.RawMessage(`[
		{"type":"text","text":"x"},
		{"type":"tool_use","name":"Bash"},
		{"type":"tool_use","name":"Read"}
	]`)
	if got := countToolUses(raw); got != 2 {
		t.Fatalf("got %d, want 2", got)
	}
	if got := countToolUses(json.RawMessage(`"plain string"`)); got != 0 {
		t.Fatalf("string content: got %d, want 0", got)
	}
}

// TestExtractToolUses collects named tool_use blocks; unnamed are skipped.
func TestExtractToolUses(t *testing.T) {
	raw := json.RawMessage(`[
		{"type":"tool_use","name":"Bash"},
		{"type":"tool_use"},
		{"type":"tool_use","name":"Read"}
	]`)
	uses := extractToolUses(raw)
	if len(uses) != 2 {
		t.Fatalf("got %d uses, want 2", len(uses))
	}
	if uses[0].Name != "Bash" || uses[1].Name != "Read" {
		t.Fatalf("got %+v, want [Bash Read]", uses)
	}
}
