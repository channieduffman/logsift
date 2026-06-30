package output

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"logsift/internal/model"
)

// ANSI escape codes (raw, no isatty gating — matches the original; SPEC Gap 4).
const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiCyan   = "\x1b[36m"
	ansiYellow = "\x1b[33m"
)

// TableFormatter renders human-readable, column-aligned output.
type TableFormatter struct{}

func (TableFormatter) WriteSessions(sessions []model.SessionSummary) {
	if len(sessions) == 0 {
		fmt.Println("No sessions found.")
		return
	}

	fmt.Printf("%-4s %-18s %-16s %-6s %-7s %-8s %s\n",
		"#", "Created", "Branch", "Msgs", "Tools", "Size", "First Prompt")
	fmt.Println(strings.Repeat("-", 120))

	totalUser := 0
	for i, s := range sessions {
		created := "-"
		if s.Created != nil {
			created = s.Created.Format("2006-01-02 15:04")
		}
		prompt := "-"
		if s.FirstPrompt != nil {
			prompt = truncate(strings.ReplaceAll(*s.FirstPrompt, "\n", " "), 50)
		}
		fmt.Printf("%-4d %-18s %-16s %-6d %-7d %-8s %s\n",
			i+1, created, truncatePtr(s.GitBranch, 16),
			s.UserMessageCount, s.ToolUseCount, formatBytes(s.FileSizeBytes), prompt)
		totalUser += s.UserMessageCount
	}

	fmt.Println()
	fmt.Printf("%d sessions, %d total user messages\n", len(sessions), totalUser)
}

func (TableFormatter) WriteSession(s *model.SessionSummary) {
	if s == nil {
		fmt.Println("Session not found.")
		return
	}
	fmt.Printf("Session:    %s\n", s.SessionId)
	fmt.Printf("Branch:     %s\n", strOr(s.GitBranch, "-"))
	fmt.Printf("Project:    %s\n", s.ProjectPath)
	fmt.Printf("Created:    %s\n", timeOr(s.Created, "2006-01-02 15:04:05"))
	fmt.Printf("Modified:   %s\n", timeOr(s.Modified, "2006-01-02 15:04:05"))
	fmt.Printf("Messages:   %d user, %d assistant\n", s.UserMessageCount, s.AssistantMessageCount)
	fmt.Printf("Tool uses:  %d\n", s.ToolUseCount)
	fmt.Printf("Tokens:     %d in, %d out, %d cache-read\n",
		s.InputTokens, s.OutputTokens, s.CacheReadInputTokens)
	fmt.Printf("Size:       %s\n", formatBytes(s.FileSizeBytes))
	fmt.Printf("Prompt:     %s\n", strOr(s.FirstPrompt, "-"))
}

func (TableFormatter) WriteMessages(messages []model.SessionMessage, _ string) {
	if len(messages) == 0 {
		fmt.Println("No messages found.")
		return
	}

	for _, m := range messages {
		t := "??:??:??"
		if m.Timestamp != nil {
			t = m.Timestamp.Format("15:04:05")
		}
		role, color := "ASST", ansiYellow
		if m.Role == "user" {
			role, color = "USER", ansiCyan
		}
		fmt.Printf("%s[%s] %s%s\n", color, t, role, ansiReset)

		if len(m.ToolUses) > 0 {
			names := make([]string, len(m.ToolUses))
			for i, tu := range m.ToolUses {
				names[i] = tu.Name
			}
			fmt.Printf("  Tools: %s\n", strings.Join(names, ", "))
		}

		if m.Content != "" {
			lines := strings.Split(m.Content, "\n")
			limit := len(lines)
			if limit > 20 {
				limit = 20
			}
			for _, line := range lines[:limit] {
				fmt.Printf("  %s\n", line)
			}
			if len(lines) > 20 {
				fmt.Printf("  ... (%d more lines)\n", len(lines)-20)
			}
		}

		fmt.Println()
	}

	fmt.Printf("%d messages\n", len(messages))
}

func (f TableFormatter) WriteSearchResults(results []model.SearchResult, query string) {
	total := 0
	for _, r := range results {
		if len(r.Matches) == 0 {
			continue // self-defending: callers already filter zero-match sessions
		}
		branch := "no branch"
		if r.GitBranch != nil {
			branch = *r.GitBranch
		}
		created := ""
		if r.Created != nil {
			created = r.Created.Format("2006-01-02")
		}
		fmt.Printf("%s--- Session: %s (%s, %s) ---%s\n", ansiBold, r.SessionId, branch, created, ansiReset)
		f.WriteMessages(r.Matches, r.SessionId)
		total += len(r.Matches)
	}
	if total == 0 {
		fmt.Printf("No matches for %q.\n", query)
		return
	}
	fmt.Printf("\n%d total matches across sessions.\n", total)
}

func (TableFormatter) WriteToolStats(stats []model.ToolStat, sessionCount int) {
	if len(stats) == 0 {
		fmt.Println("No tool usage found.")
		return
	}
	fmt.Printf("%-30s %-8s\n", "Tool", "Count")
	fmt.Println("--------------------------------------") // 38 dashes
	total := 0
	for _, s := range stats {
		fmt.Printf("%-30s %-8d\n", s.Name, s.Count)
		total += s.Count
	}
	fmt.Printf("\n%d total tool uses across %d session(s)\n", total, sessionCount)
}

func (TableFormatter) WriteCommandStats(stats []model.CommandStat, sessionCount int) {
	if len(stats) == 0 {
		fmt.Println("No tool inputs found.")
		return
	}
	fmt.Printf("%-6s %-10s %s\n", "Count", "Tool", "Input")
	fmt.Println(strings.Repeat("-", 120))
	for _, s := range stats {
		fmt.Printf("%-6d %-10s %s\n", s.Count, s.Tool, truncate(strings.ReplaceAll(s.Input, "\n", " "), 100))
	}
	fmt.Printf("\n%d distinct (tool, input) pairs across %d session(s)\n", len(stats), sessionCount)
}

// truncate shortens s to maxLen runes, appending "..." when cut.
func truncate(s string, maxLen int) string {
	if s == "" {
		return "-"
	}
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen-3]) + "..."
}

func truncatePtr(s *string, maxLen int) string {
	if s == nil {
		return "-"
	}
	return truncate(*s, maxLen)
}

// formatBytes renders a byte count as B/KB/MB/GB with up to one decimal place
// and no trailing zero (matching the C# "0.#" format).
func formatBytes(bytes int64) string {
	sizes := []string{"B", "KB", "MB", "GB"}
	order := 0
	size := float64(bytes)
	for size >= 1024 && order < len(sizes)-1 {
		order++
		size /= 1024
	}
	s := strconv.FormatFloat(size, 'f', 1, 64)
	s = strings.TrimSuffix(s, ".0")
	return s + " " + sizes[order]
}

func strOr(s *string, def string) string {
	if s == nil {
		return def
	}
	return *s
}

func timeOr(t *time.Time, layout string) string {
	if t == nil {
		return "-"
	}
	return t.Format(layout)
}
