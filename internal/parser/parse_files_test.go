package parser

import (
	"path/filepath"
	"testing"
	"time"
)

func tdata(name string) string { return filepath.Join("testdata", name) }

func TestParseSummary(t *testing.T) {
	s := ParseSummary(tdata("basic.jsonl"))
	if s == nil {
		t.Fatal("ParseSummary returned nil for basic.jsonl")
	}
	if s.SessionId != "basic" {
		t.Errorf("SessionId = %q, want basic", s.SessionId)
	}
	if s.UserMessageCount != 2 {
		t.Errorf("UserMessageCount = %d, want 2", s.UserMessageCount)
	}
	if s.AssistantMessageCount != 1 {
		t.Errorf("AssistantMessageCount = %d, want 1", s.AssistantMessageCount)
	}
	if s.ToolUseCount != 2 {
		t.Errorf("ToolUseCount = %d, want 2", s.ToolUseCount)
	}
	if s.GitBranch == nil || *s.GitBranch != "main" {
		t.Errorf("GitBranch = %v, want main", s.GitBranch)
	}
	if s.FirstPrompt == nil || *s.FirstPrompt != "Hello, fix the bug" {
		t.Errorf("FirstPrompt = %v, want %q", s.FirstPrompt, "Hello, fix the bug")
	}
	if s.ProjectPath != "/Users/test/proj" {
		t.Errorf("ProjectPath = %q, want /Users/test/proj", s.ProjectPath)
	}
	wantCreated := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	if s.Created == nil || !s.Created.Equal(wantCreated) {
		t.Errorf("Created = %v, want %v", s.Created, wantCreated)
	}
}

func TestParseSummaryEmpty(t *testing.T) {
	if s := ParseSummary(tdata("empty.jsonl")); s != nil {
		t.Errorf("ParseSummary(empty) = %+v, want nil", s)
	}
}

func TestParseSummaryMissingFile(t *testing.T) {
	if s := ParseSummary(tdata("does-not-exist.jsonl")); s != nil {
		t.Errorf("ParseSummary(missing) = %+v, want nil", s)
	}
}

func TestParseSummaryMalformedLinesSkipped(t *testing.T) {
	s := ParseSummary(tdata("malformed.jsonl"))
	if s == nil {
		t.Fatal("ParseSummary returned nil for malformed.jsonl")
	}
	if s.UserMessageCount != 2 {
		t.Errorf("UserMessageCount = %d, want 2 (bad+blank lines skipped)", s.UserMessageCount)
	}
	if s.AssistantMessageCount != 1 {
		t.Errorf("AssistantMessageCount = %d, want 1", s.AssistantMessageCount)
	}
}

func TestParseMessages(t *testing.T) {
	msgs := ParseMessages(tdata("basic.jsonl"), false)
	if len(msgs) != 3 {
		t.Fatalf("got %d messages, want 3", len(msgs))
	}
	if msgs[0].Role != "user" || msgs[0].Content != "Hello, fix the bug" {
		t.Errorf("msg[0] = %+v", msgs[0])
	}
	if msgs[1].Role != "assistant" || msgs[1].Content != "I'll look into it" {
		t.Errorf("msg[1] = %+v", msgs[1])
	}
	if len(msgs[1].ToolUses) != 2 || msgs[1].ToolUses[0].Name != "Read" || msgs[1].ToolUses[1].Name != "Edit" {
		t.Errorf("msg[1].ToolUses = %+v, want [Read Edit]", msgs[1].ToolUses)
	}
	if msgs[1].Model == nil || *msgs[1].Model != "claude-opus-4-8" {
		t.Errorf("msg[1].Model = %v, want claude-opus-4-8", msgs[1].Model)
	}
	// Nested tool_result content is recursed into (SPEC Gap 1).
	if msgs[2].Role != "user" || msgs[2].Content != "file contents here" {
		t.Errorf("msg[2] = %+v, want user/file contents here", msgs[2])
	}
}

func TestParseMessagesUserOnly(t *testing.T) {
	msgs := ParseMessages(tdata("basic.jsonl"), true)
	if len(msgs) != 2 {
		t.Fatalf("got %d, want 2 user messages", len(msgs))
	}
	for _, m := range msgs {
		if m.Role != "user" {
			t.Errorf("non-user message in userOnly output: %+v", m)
		}
	}
}

func TestSearchMessages(t *testing.T) {
	// Case-insensitive substring, matched across both roles.
	if got := SearchMessages(tdata("basic.jsonl"), "BUG"); len(got) != 1 || got[0].Role != "user" {
		t.Errorf("search BUG = %+v, want 1 user match", got)
	}
	if got := SearchMessages(tdata("basic.jsonl"), "look"); len(got) != 1 || got[0].Role != "assistant" {
		t.Errorf("search look = %+v, want 1 assistant match", got)
	}
	if got := SearchMessages(tdata("basic.jsonl"), "nonexistent-xyz"); len(got) != 0 {
		t.Errorf("search miss = %+v, want empty", got)
	}
}

func TestListSessions(t *testing.T) {
	sessions := ListSessions(tdata("project"))
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions, want 2 (snapshot-only file dropped)", len(sessions))
	}
	// Sorted ascending by Created: sess-b (01-10) before sess-a (01-15).
	if sessions[0].SessionId != "sess-b" || sessions[1].SessionId != "sess-a" {
		t.Errorf("order = [%s, %s], want [sess-b, sess-a]", sessions[0].SessionId, sessions[1].SessionId)
	}
}

func TestParseTimestamp(t *testing.T) {
	ts := "2026-01-15T10:00:00Z"
	got := parseTimestamp(&ts)
	if got == nil || !got.Equal(time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("parseTimestamp(%q) = %v", ts, got)
	}
	if parseTimestamp(nil) != nil {
		t.Error("parseTimestamp(nil) should be nil")
	}
	bad := "not a timestamp"
	if parseTimestamp(&bad) != nil {
		t.Error("parseTimestamp(bad) should be nil")
	}
}
