package cmd

import (
	"github.com/spf13/cobra"
	"logsift/internal/output"
	"logsift/internal/parser"
)

var sessionsPromptsCmd = &cobra.Command{
	Use:   "prompts <id|#>",
	Short: "Show only user prompts from a session",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runSessionsPrompts,
}

func init() {
	sessionsCmd.AddCommand(sessionsPromptsCmd)
}

func runSessionsPrompts(_ *cobra.Command, args []string) error {
	path, errMsg := resolveSession("prompts", firstArg(args))
	if errMsg != "" {
		return fail(errMsg)
	}
	output.Create(flagFormat).WriteMessages(parser.ParseMessages(path, true), "")
	return nil
}
