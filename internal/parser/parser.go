// Package parser reads and parses Claude Code's local JSONL conversation logs.
// It mirrors the original C# SessionParser. No network calls.
package parser

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"logsift/internal/model"
)

// Debug, when true, prints malformed-line parse errors to stderr instead of
// silently skipping them (SPEC decision 2). Set from the --debug flag.
var Debug bool

// maxLineBytes bounds bufio.Scanner so very long JSONL lines don't error out.
const maxLineBytes = 64 * 1024 * 1024

// claudeProjectsDir returns the directory holding per-project JSONL logs.
//
// It mirrors Claude Code's own resolution: if CLAUDE_CONFIG_DIR is set, the
// config dir (normally ~/.claude) is relocated there, so logs live under
// $CLAUDE_CONFIG_DIR/projects. Otherwise it falls back to ~/.claude/projects,
// and finally to a relative ".claude/projects" if the home dir is unknown.
func claudeProjectsDir() string {
	if cfg := os.Getenv("CLAUDE_CONFIG_DIR"); cfg != "" {
		return filepath.Join(cfg, "projects")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".claude", "projects")
	}
	return filepath.Join(home, ".claude", "projects")
}

// GetProjectKey derives Claude's project-folder name from a project path.
//
// Claude Code names ~/.claude/projects/ subdirs by taking the absolute project
// path and replacing every non-alphanumeric character with '-' (so '/', '\',
// '.', '_', spaces, etc. all become '-'). This is broader than the original C#
// tool, which only replaced '/' and '\' — that under-handling makes the
// original fail to locate projects whose path contains a '.' (e.g. a username
// like "chandler.duffey"). See SPEC.md Gotcha 5.
func GetProjectKey(projectPath string) string {
	full, err := filepath.Abs(projectPath)
	if err != nil {
		full = projectPath
	}
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return '-'
	}, full)
}

// FindProjectDir resolves the ~/.claude/projects subdirectory for a project.
// With an explicit path it maps directly; otherwise it walks up from cwd
// looking for a matching project folder. Returns "" if none found.
func FindProjectDir(projectPath string) string {
	base := claudeProjectsDir()

	if projectPath != "" {
		dir := filepath.Join(base, GetProjectKey(projectPath))
		if isDir(dir) {
			return dir
		}
		return ""
	}

	candidate, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		dir := filepath.Join(base, GetProjectKey(candidate))
		if isDir(dir) {
			return dir
		}
		parent := filepath.Dir(candidate)
		if parent == candidate {
			break
		}
		candidate = parent
	}
	return ""
}

// ListAllProjectDirs returns every project dir under ~/.claude/projects that
// contains at least one .jsonl file.
func ListAllProjectDirs() []string {
	base := claudeProjectsDir()
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		full := filepath.Join(base, e.Name())
		if jsonlFiles(full) > 0 {
			dirs = append(dirs, full)
		}
	}
	return dirs
}

// ListSessions parses every .jsonl in projectDir into a summary, dropping
// snapshot-only files, sorted by creation time (nulls first).
func ListSessions(projectDir string) []model.SessionSummary {
	files, _ := filepath.Glob(filepath.Join(projectDir, "*.jsonl"))
	var sessions []model.SessionSummary
	for _, f := range files {
		if s := ParseSummary(f); s != nil {
			sessions = append(sessions, *s)
		}
	}
	sort.SliceStable(sessions, func(i, j int) bool {
		return lessCreated(sessions[i].Created, sessions[j].Created)
	})
	return sessions
}

// ParseSummary builds a SessionSummary from a single .jsonl file, or nil if the
// file has no user or assistant messages (e.g. snapshot-only files).
func ParseSummary(jsonlPath string) *model.SessionSummary {
	info, err := os.Stat(jsonlPath)
	if err != nil {
		return nil
	}
	modUTC := info.ModTime().UTC()
	s := &model.SessionSummary{
		SessionId:     strings.TrimSuffix(filepath.Base(jsonlPath), ".jsonl"),
		FileSizeBytes: info.Size(),
		Modified:      &modUTC,
	}

	err = eachLine(jsonlPath, func(entry *model.JsonlEntry) {
		switch {
		case entry.Type != nil && *entry.Type == "user":
			s.UserMessageCount++
			if s.GitBranch == nil {
				s.GitBranch = entry.GitBranch
			}
			if s.Created == nil && entry.Timestamp != nil {
				s.Created = parseTimestamp(entry.Timestamp)
			}
			if s.ProjectPath == "" && entry.Cwd != nil {
				s.ProjectPath = *entry.Cwd
			}
			if s.FirstPrompt == nil && entry.Message != nil && entry.Message.Content != nil {
				if t := extractText(entry.Message.Content); t != "" {
					s.FirstPrompt = &t
				}
			}
		case entry.Message != nil && entry.Message.Role != nil && *entry.Message.Role == "assistant":
			s.AssistantMessageCount++
			if entry.Message.Content != nil {
				s.ToolUseCount += countToolUses(entry.Message.Content)
			}
			if u := entry.Message.Usage; u != nil {
				s.InputTokens += u.InputTokens
				s.OutputTokens += u.OutputTokens
				s.CacheReadInputTokens += u.CacheReadInputTokens
				s.CacheCreationInputTokens += u.CacheCreationInputTokens
			}
		}
	})
	if err != nil {
		return nil
	}

	if s.UserMessageCount == 0 && s.AssistantMessageCount == 0 {
		return nil
	}
	return s
}

// ParseMessages renders the messages in a session. With userOnly, assistant
// messages are skipped (used by `sessions prompts`). With genuine, user entries
// that are not human input -- tool_results, hook/meta entries, and slash-command
// wrappers -- are also skipped (see isGenuineUserEntry); genuine has no effect on
// assistant messages.
func ParseMessages(jsonlPath string, userOnly, genuine bool) []model.SessionMessage {
	var messages []model.SessionMessage

	_ = eachLine(jsonlPath, func(entry *model.JsonlEntry) {
		switch {
		case entry.Type != nil && *entry.Type == "user" && entry.Message != nil && entry.Message.Content != nil:
			if genuine && !isGenuineUserEntry(entry) {
				break
			}
			if text := extractText(entry.Message.Content); text != "" {
				messages = append(messages, model.SessionMessage{
					Role:      "user",
					Content:   text,
					Timestamp: parseTimestampFrom(entry),
					ToolUses:  []model.ToolUse{},
				})
			}
		case !userOnly && entry.Message != nil && entry.Message.Role != nil &&
			*entry.Message.Role == "assistant" && entry.Message.Content != nil:
			text := extractText(entry.Message.Content)
			tools := extractToolUses(entry.Message.Content)
			if text != "" || len(tools) > 0 {
				messages = append(messages, model.SessionMessage{
					Role:      "assistant",
					Content:   text,
					Model:     entry.Message.Model,
					Timestamp: parseTimestampFrom(entry),
					ToolUses:  tools,
				})
			}
		}
	})

	return messages
}

// SearchMessages returns messages whose extracted text contains query
// (case-insensitive), across both roles.
func SearchMessages(jsonlPath, query string) []model.SessionMessage {
	var results []model.SessionMessage
	qLower := strings.ToLower(query)

	_ = eachLine(jsonlPath, func(entry *model.JsonlEntry) {
		if entry.Message == nil || entry.Message.Content == nil {
			return
		}
		text := extractText(entry.Message.Content)
		if text == "" || !strings.Contains(strings.ToLower(text), qLower) {
			return
		}
		role := "unknown"
		if entry.Type != nil && *entry.Type == "user" {
			role = "user"
		} else if entry.Message.Role != nil {
			role = *entry.Message.Role
		}
		results = append(results, model.SessionMessage{
			Role:      role,
			Content:   text,
			Timestamp: parseTimestampFrom(entry),
			ToolUses:  []model.ToolUse{},
		})
	})

	return results
}

// eachLine scans a JSONL file line by line, decoding each non-blank line into a
// JsonlEntry and invoking fn. Malformed lines are skipped (logged with --debug).
func eachLine(jsonlPath string, fn func(*model.JsonlEntry)) error {
	f, err := os.Open(jsonlPath)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLineBytes)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(strings.TrimSpace(string(line))) == 0 {
			continue
		}
		var entry model.JsonlEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			if Debug {
				fmt.Fprintf(os.Stderr, "warn: skipping malformed line: %v\n", err)
			}
			continue
		}
		fn(&entry)
	}
	if err := scanner.Err(); err != nil {
		// Surface scan failures (e.g. a single line exceeding maxLineBytes)
		// under --debug; without this they vanish silently — ParseSummary
		// drops the whole session and the message readers truncate output.
		if Debug {
			fmt.Fprintf(os.Stderr, "warn: scan error in %s: %v\n", jsonlPath, err)
		}
		return err
	}
	return nil
}

// extractText flattens a polymorphic content payload to plain text.
//   - string  -> the string
//   - []block -> "text" blocks joined by "\n"; tool_result blocks are recursed
//     into via their nested content (SPEC Gap 1).
func extractText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}

	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}

	var blocks []model.ContentBlock
	if err := json.Unmarshal(raw, &blocks); err == nil {
		var parts []string
		for _, b := range blocks {
			if b.Type == "text" {
				if b.Text != "" {
					parts = append(parts, b.Text)
				}
			} else if len(b.Content) > 0 {
				if nested := extractText(b.Content); nested != "" {
					parts = append(parts, nested)
				}
			}
		}
		if len(parts) == 0 {
			return ""
		}
		return strings.Join(parts, "\n")
	}

	return ""
}

// genuinePrefixes are wrapper-text prefixes that mark a user entry as harness- or
// command-generated rather than typed prose. Such entries are technically
// user-initiated but carry no human message worth analyzing.
var genuinePrefixes = []string{
	"<command-name>", "<command-message>", "<command-args>",
	"<bash-input>", "<bash-stdout>", "<bash-stderr>",
	"<local-command", "<system-reminder>", "<task-notification>",
	"<user-prompt-submit-hook>", "<post-tool-use-hook>",
}

// isGenuineUserEntry reports whether a type=="user" entry is a message a human
// actually typed. Claude Code stores tool_results, slash-command invocations, and
// hook/meta output all with type=="user", so `sessions prompts` otherwise mixes
// them into the prompt stream. Excludes: entries delivering a tool result
// (toolUseResult set, or content carrying a tool_result block), harness meta
// entries (isMeta), and command/hook wrapper text.
func isGenuineUserEntry(entry *model.JsonlEntry) bool {
	if entry.ToolUseResult != nil {
		return false
	}
	if entry.IsMeta != nil && *entry.IsMeta {
		return false
	}
	if entry.Message == nil || entry.Message.Content == nil {
		return false
	}
	if contentHasToolResult(entry.Message.Content) {
		return false
	}
	text := strings.TrimSpace(extractText(entry.Message.Content))
	if text == "" {
		return false
	}
	for _, p := range genuinePrefixes {
		if strings.HasPrefix(text, p) {
			return false
		}
	}
	return true
}

// contentHasToolResult reports whether an array-form content payload contains a
// tool_result block. String content (a plain user message) returns false.
func contentHasToolResult(raw json.RawMessage) bool {
	var blocks []model.ContentBlock
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return false
	}
	for _, b := range blocks {
		if b.Type == "tool_result" {
			return true
		}
	}
	return false
}

// countToolUses counts top-level tool_use blocks. tool_use never nests inside
// tool_result, so no recursion is needed (SPEC Gap 1).
func countToolUses(raw json.RawMessage) int {
	var blocks []model.ContentBlock
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return 0
	}
	count := 0
	for _, b := range blocks {
		if b.Type == "tool_use" {
			count++
		}
	}
	return count
}

// extractToolUses collects named top-level tool_use blocks. Blocks without a
// name field are skipped (matching the original's TryGetProperty("name")).
func extractToolUses(raw json.RawMessage) []model.ToolUse {
	uses := []model.ToolUse{}
	var blocks []model.ContentBlock
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return uses
	}
	for _, b := range blocks {
		if b.Type == "tool_use" && b.Name != nil {
			name := *b.Name
			if name == "" {
				name = "unknown"
			}
			uses = append(uses, model.ToolUse{Name: name, Input: salientInput(name, b.Input)})
		}
	}
	return uses
}

// salientInput extracts the single informative argument from a tool_use input,
// keeping the exposed slice small (raw inputs can be many KB of file contents).
// Returns nil for tools whose arguments carry no useful workflow signal.
func salientInput(name string, raw json.RawMessage) *string {
	if len(raw) == 0 {
		return nil
	}
	var key string
	switch name {
	case "Bash":
		key = "command"
	case "Read", "Edit", "MultiEdit", "Write", "NotebookEdit":
		key = "file_path"
	case "Grep", "Glob":
		key = "pattern"
	default:
		return nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	var v string
	if err := json.Unmarshal(m[key], &v); err != nil || v == "" {
		return nil
	}
	return &v
}

func parseTimestampFrom(entry *model.JsonlEntry) *time.Time {
	return parseTimestamp(entry.Timestamp)
}

// parseTimestamp parses an ISO-8601 timestamp and converts it to local time,
// or nil if absent/unparseable.
func parseTimestamp(ts *string) *time.Time {
	if ts == nil {
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, *ts); err == nil {
			local := t.Local()
			return &local
		}
	}
	return nil
}

// lessCreated orders by creation time ascending with nils first, matching the
// original's OrderBy(s => s.Created).
func lessCreated(a, b *time.Time) bool {
	if a == nil {
		return b != nil
	}
	if b == nil {
		return false
	}
	return a.Before(*b)
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func jsonlFiles(dir string) int {
	files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	return len(files)
}
