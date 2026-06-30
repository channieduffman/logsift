package cmd

import (
	"github.com/spf13/cobra"
	"logsift/internal/output"
	"logsift/internal/parser"
)

var sessionsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all sessions for the current project",
	Args:  cobra.NoArgs,
	RunE:  runSessionsList,
}

func init() {
	sessionsCmd.AddCommand(sessionsListCmd)
}

func runSessionsList(_ *cobra.Command, _ []string) error {
	dir := parser.FindProjectDir(flagPath)
	if dir == "" {
		return fail("No Claude Code sessions found. Use --path to specify a project directory.")
	}
	output.Create(flagFormat).WriteSessions(parser.ListSessions(dir))
	return nil
}
