package cmd

import (
	"path/filepath"
	"sort"

	"github.com/spf13/cobra"
	"logsift/internal/model"
	"logsift/internal/output"
	"logsift/internal/parser"
)

var sessionsToolsCmd = &cobra.Command{
	Use:   "tools [id|#]",
	Short: "Show tool usage stats",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runSessionsTools,
}

func init() {
	sessionsCmd.AddCommand(sessionsToolsCmd)
}

func runSessionsTools(_ *cobra.Command, args []string) error {
	dir := parser.FindProjectDir(flagPath)
	if dir == "" {
		return fail("No Claude Code sessions found. Use --path to specify a project directory.")
	}

	sessions := parser.ListSessions(dir)
	if positional := firstArg(args); positional != "" {
		m := resolveSessionID(positional, sessions)
		if m == nil {
			return fail("Session not found: " + positional)
		}
		sessions = []model.SessionSummary{*m}
	}

	// Count tool uses by name, tracking first-seen order for stable tie-breaks.
	counts := map[string]int{}
	var order []string
	for _, s := range sessions {
		path := filepath.Join(dir, s.SessionId+".jsonl")
		for _, msg := range parser.ParseMessages(path, false, false) {
			for _, t := range msg.ToolUses {
				if _, seen := counts[t.Name]; !seen {
					order = append(order, t.Name)
				}
				counts[t.Name]++
			}
		}
	}

	sort.SliceStable(order, func(i, j int) bool {
		return counts[order[i]] > counts[order[j]]
	})

	stats := make([]model.ToolStat, len(order))
	for i, name := range order {
		stats[i] = model.ToolStat{Name: name, Count: counts[name]}
	}

	output.Create(flagFormat).WriteToolStats(stats, len(sessions))
	return nil
}
