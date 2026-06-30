package cmd

import (
	"github.com/spf13/cobra"
	"logsift/internal/output"
	"logsift/internal/parser"
)

var flagGenuine bool

var sessionsPromptsCmd = &cobra.Command{
	Use:   "prompts <id|#>",
	Short: "Show only user prompts from a session",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runSessionsPrompts,
}

func init() {
	sessionsPromptsCmd.Flags().BoolVar(&flagGenuine, "genuine", false,
		"Show only human-typed prompts, excluding tool_results, hook/meta entries, and slash-command wrappers")
	sessionsCmd.AddCommand(sessionsPromptsCmd)
}

func runSessionsPrompts(_ *cobra.Command, args []string) error {
	path, errMsg := resolveSession("prompts", firstArg(args))
	if errMsg != "" {
		return fail(errMsg)
	}
	output.Create(flagFormat).WriteMessages(parser.ParseMessages(path, true, flagGenuine), "")
	return nil
}
