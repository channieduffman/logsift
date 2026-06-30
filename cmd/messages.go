package cmd

import (
	"github.com/spf13/cobra"
	"logsift/internal/output"
	"logsift/internal/parser"
)

var sessionsMessagesCmd = &cobra.Command{
	Use:   "messages <id|#>",
	Short: "Show all messages in a session",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runSessionsMessages,
}

func init() {
	sessionsCmd.AddCommand(sessionsMessagesCmd)
}

func runSessionsMessages(_ *cobra.Command, args []string) error {
	path, errMsg := resolveSession("messages", firstArg(args))
	if errMsg != "" {
		return fail(errMsg)
	}
	output.Create(flagFormat).WriteMessages(parser.ParseMessages(path, false, false), "")
	return nil
}
