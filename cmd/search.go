package cmd

import (
	"path/filepath"

	"github.com/spf13/cobra"
	"logsift/internal/model"
	"logsift/internal/output"
	"logsift/internal/parser"
)

var sessionsSearchCmd = &cobra.Command{
	Use:   "search <query>",
	Short: "Search across all sessions",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runSessionsSearch,
}

func init() {
	sessionsCmd.AddCommand(sessionsSearchCmd)
}

func runSessionsSearch(_ *cobra.Command, args []string) error {
	query := firstArg(args)
	if query == "" {
		return fail("Usage: logsift sessions search <query> [--path <project-path>]")
	}

	dir := parser.FindProjectDir(flagPath)
	if dir == "" {
		return fail("No Claude Code sessions found. Use --path to specify a project directory.")
	}

	sessions := parser.ListSessions(dir)
	var results []model.SearchResult
	for _, s := range sessions {
		path := filepath.Join(dir, s.SessionId+".jsonl")
		matches := parser.SearchMessages(path, query)
		if len(matches) == 0 {
			continue
		}
		results = append(results, model.SearchResult{
			SessionId: s.SessionId,
			GitBranch: s.GitBranch,
			Created:   s.Created,
			Matches:   matches,
		})
	}

	output.Create(flagFormat).WriteSearchResults(results, query)
	return nil
}
