package cmd

import (
	"fmt"
	"path/filepath"
	"sort"

	"github.com/spf13/cobra"
	"logsift/internal/parser"
)

var projectsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all Claude Code projects",
	Args:  cobra.NoArgs,
	RunE:  runProjectsList,
}

func init() {
	projectsCmd.AddCommand(projectsListCmd)
}

func runProjectsList(_ *cobra.Command, _ []string) error {
	dirs := parser.ListAllProjectDirs()
	if len(dirs) == 0 {
		fmt.Println("No Claude Code projects found.")
		return nil
	}

	sort.Strings(dirs)

	fmt.Printf("%-60s %-10s\n", "Project Key", "Sessions")
	fmt.Println("----------------------------------------------------------------------") // 70 dashes

	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
		fmt.Printf("%-60s %-10d\n", filepath.Base(dir), len(files))
	}
	return nil
}
