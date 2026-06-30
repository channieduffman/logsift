package output

import (
	"encoding/json"
	"fmt"
	"os"

	"logsift/internal/model"
)

// JSONFormatter renders indented (2-space) camelCase JSON, matching the
// original's System.Text.Json WriteIndented output.
type JSONFormatter struct{}

func (JSONFormatter) WriteSessions(sessions []model.SessionSummary) {
	if sessions == nil {
		sessions = []model.SessionSummary{}
	}
	printJSON(sessions)
}

func (JSONFormatter) WriteSession(session *model.SessionSummary) {
	printJSON(session)
}

func (JSONFormatter) WriteMessages(messages []model.SessionMessage, _ string) {
	if messages == nil {
		messages = []model.SessionMessage{}
	}
	printJSON(messages)
}

func (JSONFormatter) WriteSearchResults(results []model.SearchResult, _ string) {
	if results == nil {
		results = []model.SearchResult{}
	}
	printJSON(results)
}

func (JSONFormatter) WriteToolStats(stats []model.ToolStat, _ int) {
	if stats == nil {
		stats = []model.ToolStat{}
	}
	printJSON(stats)
}

func (JSONFormatter) WriteCommandStats(stats []model.CommandStat, _ int) {
	if stats == nil {
		stats = []model.CommandStat{}
	}
	printJSON(stats)
}

func printJSON(v any) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: failed to serialize JSON: %v\n", err)
		return
	}
	fmt.Println(string(b))
}
