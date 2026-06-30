// Package cmd defines the logsift cobra command tree.
package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"logsift/internal/model"
	"logsift/internal/parser"
)

var (
	flagPath   string
	flagFormat string
	flagDebug  bool

	// Version is set by main at startup.
	Version = "dev"
)

// errHandled signals an already-reported failure: the message has been printed
// to stderr, and Execute should exit non-zero without cobra re-printing it.
var errHandled = errors.New("")

var rootCmd = &cobra.Command{
	Use:   "logsift",
	Short: "Parse and analyze Claude Code chat logs",
	Long: `logsift - Parse and analyze Claude Code chat logs

Reads Claude Code's local JSONL conversation logs (~/.claude/projects/**/*.jsonl,
or $CLAUDE_CONFIG_DIR/projects when that env var is set). No network calls.

Session Identifier:
  Sessions can be referenced by their full UUID or by their 1-based index
  number from 'sessions list'.`,
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRun: func(_ *cobra.Command, _ []string) {
		parser.Debug = flagDebug
	},
}

var sessionsCmd = &cobra.Command{
	Use:   "sessions",
	Short: "List and inspect sessions for the current project",
	Args:  cobra.NoArgs,
	RunE:  runSessionsList, // bare `sessions` behaves like `sessions list`
}

var projectsCmd = &cobra.Command{
	Use:   "projects",
	Short: "List all Claude Code projects",
	Args:  cobra.NoArgs,
	RunE:  runProjectsList, // bare `projects` behaves like `projects list`
}

// Execute wires up the command tree and runs it.
func Execute() error {
	rootCmd.Version = Version
	rootCmd.AddCommand(sessionsCmd, projectsCmd)
	return rootCmd.Execute()
}

func init() {
	rootCmd.PersistentFlags().StringVar(&flagPath, "path", "", "Project path (default: auto-detect from cwd)")
	rootCmd.PersistentFlags().StringVar(&flagFormat, "format", "table", "Output format (table|json)")
	rootCmd.PersistentFlags().BoolVar(&flagDebug, "debug", false, "Print malformed-line parse errors to stderr")
}

// fail prints msg to stderr and returns the handled-error sentinel.
func fail(msg string) error {
	fmt.Fprintln(os.Stderr, msg)
	return errHandled
}

func firstArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return ""
}

// resolveSessionID matches a session by 1-based index or exact UUID
// (case-insensitive). UUID-prefix lookup is intentionally not supported
// (SPEC Gap 2).
func resolveSessionID(input string, sessions []model.SessionSummary) *model.SessionSummary {
	if n, err := strconv.Atoi(input); err == nil && n >= 1 && n <= len(sessions) {
		return &sessions[n-1]
	}
	for i := range sessions {
		if strings.EqualFold(sessions[i].SessionId, input) {
			return &sessions[i]
		}
	}
	return nil
}

// resolveSession locates the .jsonl path for a session identifier, returning
// (path, "") on success or ("", message) with a user-facing error message.
func resolveSession(sub, positional string) (string, string) {
	dir := parser.FindProjectDir(flagPath)
	if dir == "" {
		return "", "No Claude Code sessions found. Use --path to specify a project directory."
	}
	if positional == "" {
		return "", fmt.Sprintf("Usage: logsift sessions %s <session-id-or-number> [--path <project-path>]", sub)
	}
	sessions := parser.ListSessions(dir)
	m := resolveSessionID(positional, sessions)
	if m == nil {
		return "", fmt.Sprintf("Session not found: %s. Use 'logsift sessions list' to see available sessions.", positional)
	}
	return filepath.Join(dir, m.SessionId+".jsonl"), ""
}
