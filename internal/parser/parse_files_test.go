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
	// message.usage summed across assistant turns (one assistant turn here).
	if s.InputTokens != 100 || s.OutputTokens != 20 ||
		s.CacheReadInputTokens != 50 || s.CacheCreationInputTokens != 10 {
		t.Errorf("tokens = in %d/out %d/cr %d/cc %d, want 100/20/50/10",
			s.InputTokens, s.OutputTokens, s.CacheReadInputTokens, s.CacheCreationInputTokens)
	}
}

func TestSalientInput(t *testing.T) {
	cases := []struct {
		name, raw string
		want      string // "" means nil expected
	}{
		{"Bash", `{"command":"go build ./...","description":"build"}`, "go build ./..."},
		{"Read", `{"file_path":"/p/main.go","limit":50}`, "/p/main.go"},
		{"Edit", `{"file_path":"/p/x.go","old_string":"a","new_string":"b"}`, "/p/x.go"},
		{"Grep", `{"pattern":"func main","path":"."}`, "func main"},
		{"AskUserQuestion", `{"questions":[]}`, ""}, // not a sliced tool
		{"Bash", ``, ""}, // missing input
	}
	for _, c := range cases {
		got := salientInput(c.name, []byte(c.raw))
		if c.want == "" {
			if got != nil {
				t.Errorf("salientInput(%s,%s) = %q, want nil", c.name, c.raw, *got)
			}
			continue
		}
		if got == nil || *got != c.want {
			t.Errorf("salientInput(%s,%s) = %v, want %q", c.name, c.raw, got, c.want)
		}
	}
}

func TestParseMessagesPopulatesToolInput(t *testing.T) {
	msgs := ParseMessages(tdata("basic.jsonl"), false, false)
	// msgs[1] is the assistant turn with Read + Edit, both on /Users/test/proj/main.go.
	tus := msgs[1].ToolUses
	if len(tus) != 2 {
		t.Fatalf("got %d tool uses, want 2", len(tus))
	}
	for _, tu := range tus {
		if tu.Input == nil || *tu.Input != "/Users/test/proj/main.go" {
			t.Errorf("%s input = %v, want /Users/test/proj/main.go", tu.Name, tu.Input)
		}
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
	msgs := ParseMessages(tdata("basic.jsonl"), false, false)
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
	msgs := ParseMessages(tdata("basic.jsonl"), true, false)
	if len(msgs) != 2 {
		t.Fatalf("got %d, want 2 user messages", len(msgs))
	}
	for _, m := range msgs {
		if m.Role != "user" {
			t.Errorf("non-user message in userOnly output: %+v", m)
		}
	}
}

func TestParseMessagesGenuine(t *testing.T) {
	// basic.jsonl has 2 user entries: a typed prompt and a tool_result (msg[2]
	// in TestParseMessages). --genuine must drop the tool_result.
	msgs := ParseMessages(tdata("basic.jsonl"), true, true)
	if len(msgs) != 1 {
		t.Fatalf("genuine: got %d, want 1 human prompt", len(msgs))
	}
	if msgs[0].Content != "Hello, fix the bug" {
		t.Errorf("genuine msg[0] = %+v, want the typed prompt", msgs[0])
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
