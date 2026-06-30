// Package output renders sessions and messages as ANSI tables or JSON.
package output

import (
	"strings"

	"logsift/internal/model"
)

// Formatter renders parsed data to stdout.
type Formatter interface {
	WriteSessions(sessions []model.SessionSummary)
	WriteSession(session *model.SessionSummary)
	WriteMessages(messages []model.SessionMessage, sessionID string)
	WriteSearchResults(results []model.SearchResult, query string)
	WriteToolStats(stats []model.ToolStat, sessionCount int)
	WriteCommandStats(stats []model.CommandStat, sessionCount int)
}

// Create returns a formatter for the given format name. Unknown formats fall
// back to the table formatter (matching the original).
func Create(format string) Formatter {
	switch strings.ToLower(format) {
	case "json":
		return JSONFormatter{}
	default:
		return TableFormatter{}
	}
}
