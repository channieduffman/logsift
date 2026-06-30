package cmd

import (
	"github.com/spf13/cobra"
	"logsift/internal/output"
	"logsift/internal/parser"
)

var sessionsShowCmd = &cobra.Command{
	Use:   "show <id|#>",
	Short: "Show session details",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runSessionsShow,
}

func init() {
	sessionsCmd.AddCommand(sessionsShowCmd)
}

func runSessionsShow(_ *cobra.Command, args []string) error {
	path, errMsg := resolveSession("show", firstArg(args))
	if errMsg != "" {
		return fail(errMsg)
	}
	summary := parser.ParseSummary(path)
	if summary == nil {
		// The session file resolved but holds no user/assistant messages
		// (snapshot-only, or truncated since `sessions list` ran). Report it
		// distinctly from "not found" and exit non-zero rather than emitting
		// a misleading message (table) or a silent `null` (json).
		return fail("Session has no user or assistant messages (snapshot-only).")
	}
	output.Create(flagFormat).WriteSession(summary)
	return nil
}
