package cmd

import (
	"path/filepath"
	"sort"

	"github.com/spf13/cobra"
	"logsift/internal/model"
	"logsift/internal/output"
	"logsift/internal/parser"
)

var flagCommandsTop int

var sessionsCommandsCmd = &cobra.Command{
	Use:   "commands [id|#]",
	Short: "Show recurring tool inputs (Bash commands, file paths) by frequency",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runSessionsCommands,
}

func init() {
	sessionsCommandsCmd.Flags().IntVar(&flagCommandsTop, "top", 50,
		"Limit output to the N most frequent (tool, input) pairs (0 = all)")
	sessionsCmd.AddCommand(sessionsCommandsCmd)
}

// commandKey pairs a tool with its salient input for aggregation.
type commandKey struct {
	tool, input string
}

func runSessionsCommands(_ *cobra.Command, args []string) error {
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

	// Count distinct (tool, salient-input) pairs, tracking first-seen order for
	// stable tie-breaks (matching `sessions tools`).
	counts := map[commandKey]int{}
	var order []commandKey
	for _, s := range sessions {
		path := filepath.Join(dir, s.SessionId+".jsonl")
		for _, msg := range parser.ParseMessages(path, false, false) {
			for _, t := range msg.ToolUses {
				if t.Input == nil {
					continue
				}
				k := commandKey{tool: t.Name, input: *t.Input}
				if _, seen := counts[k]; !seen {
					order = append(order, k)
				}
				counts[k]++
			}
		}
	}

	sort.SliceStable(order, func(i, j int) bool {
		return counts[order[i]] > counts[order[j]]
	})
	if flagCommandsTop > 0 && len(order) > flagCommandsTop {
		order = order[:flagCommandsTop]
	}

	stats := make([]model.CommandStat, len(order))
	for i, k := range order {
		stats[i] = model.CommandStat{Tool: k.tool, Input: k.input, Count: counts[k]}
	}

	output.Create(flagFormat).WriteCommandStats(stats, len(sessions))
	return nil
}
