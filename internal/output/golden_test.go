package output

import (
	"bytes"
	"flag"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"logsift/internal/model"
)

var update = flag.Bool("update", false, "update .golden files")

// capture redirects os.Stdout for the duration of fn and returns what was written.
func capture(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	done := make(chan string, 1)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		done <- buf.String()
	}()
	fn()
	_ = w.Close()
	os.Stdout = old
	return <-done
}

// assertGolden compares got against testdata/<name>, or rewrites it under -update.
func assertGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v (regenerate with: go test ./internal/output -update)", path, err)
	}
	if got != string(want) {
		t.Errorf("%s mismatch\n--- got ---\n%s\n--- want ---\n%s", name, got, string(want))
	}
}

// All fixtures use fixed UTC times so both table (.Format) and JSON (RFC3339)
// output are deterministic regardless of the host timezone.

func sampleSessions() []model.SessionSummary {
	branch := "main"
	prompt := "Fix the parser bug"
	created := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	modified := time.Date(2026, 1, 15, 11, 30, 0, 0, time.UTC)
	return []model.SessionSummary{{
		SessionId:             "11111111-1111-1111-1111-111111111111",
		GitBranch:             &branch,
		FirstPrompt:           &prompt,
		Created:               &created,
		Modified:              &modified,
		UserMessageCount:      3,
		AssistantMessageCount: 5,
		ToolUseCount:          12,
		FileSizeBytes:         2048,
		ProjectPath:           "/Users/test/proj",

		InputTokens:              1500,
		OutputTokens:             420,
		CacheReadInputTokens:     8000,
		CacheCreationInputTokens: 300,
	}}
}

func sampleCommandStats() []model.CommandStat {
	return []model.CommandStat{
		{Tool: "Bash", Input: "go build ./...", Count: 4},
		{Tool: "Read", Input: "/Users/test/proj/main.go", Count: 2},
	}
}

func sampleMessages() []model.SessionMessage {
	tsU := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	tsA := time.Date(2026, 1, 15, 10, 0, 5, 0, time.UTC)
	mdl := "claude-opus-4-8"
	return []model.SessionMessage{
		{Role: "user", Content: "Hello there", Timestamp: &tsU, ToolUses: []model.ToolUse{}},
		{Role: "assistant", Content: "On it", Timestamp: &tsA, Model: &mdl,
			ToolUses: []model.ToolUse{{Name: "Read"}, {Name: "Edit"}}},
	}
}

func sampleSearchResults() []model.SearchResult {
	branch := "main"
	created := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	return []model.SearchResult{{
		SessionId: "11111111-1111-1111-1111-111111111111",
		GitBranch: &branch,
		Created:   &created,
		Matches:   sampleMessages(),
	}}
}

func sampleToolStats() []model.ToolStat {
	return []model.ToolStat{{Name: "Bash", Count: 31}, {Name: "Read", Count: 19}}
}

func TestGolden(t *testing.T) {
	tbl := TableFormatter{}
	js := JSONFormatter{}
	cases := []struct {
		name string
		run  func()
	}{
		{"table_sessions.golden", func() { tbl.WriteSessions(sampleSessions()) }},
		{"table_sessions_empty.golden", func() { tbl.WriteSessions(nil) }},
		{"table_session.golden", func() { tbl.WriteSession(&sampleSessions()[0]) }},
		{"table_session_nil.golden", func() { tbl.WriteSession(nil) }},
		{"table_messages.golden", func() { tbl.WriteMessages(sampleMessages(), "") }},
		{"table_messages_empty.golden", func() { tbl.WriteMessages(nil, "") }},
		{"table_search.golden", func() { tbl.WriteSearchResults(sampleSearchResults(), "hello") }},
		{"table_search_empty.golden", func() { tbl.WriteSearchResults(nil, "needle") }},
		{"table_tools.golden", func() { tbl.WriteToolStats(sampleToolStats(), 3) }},
		{"table_tools_empty.golden", func() { tbl.WriteToolStats(nil, 0) }},
		{"table_commands.golden", func() { tbl.WriteCommandStats(sampleCommandStats(), 3) }},
		{"table_commands_empty.golden", func() { tbl.WriteCommandStats(nil, 0) }},

		{"json_sessions.golden", func() { js.WriteSessions(sampleSessions()) }},
		{"json_sessions_empty.golden", func() { js.WriteSessions(nil) }},
		{"json_session.golden", func() { js.WriteSession(&sampleSessions()[0]) }},
		{"json_session_nil.golden", func() { js.WriteSession(nil) }},
		{"json_messages.golden", func() { js.WriteMessages(sampleMessages(), "") }},
		{"json_messages_empty.golden", func() { js.WriteMessages(nil, "") }},
		{"json_search.golden", func() { js.WriteSearchResults(sampleSearchResults(), "hello") }},
		{"json_search_empty.golden", func() { js.WriteSearchResults(nil, "needle") }},
		{"json_tools.golden", func() { js.WriteToolStats(sampleToolStats(), 3) }},
		{"json_tools_empty.golden", func() { js.WriteToolStats(nil, 0) }},
		{"json_commands.golden", func() { js.WriteCommandStats(sampleCommandStats(), 3) }},
		{"json_commands_empty.golden", func() { js.WriteCommandStats(nil, 0) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assertGolden(t, c.name, capture(t, c.run))
		})
	}
}
