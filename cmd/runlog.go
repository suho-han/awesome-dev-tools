package cmd

import (
	"os"
	"time"

	"github.com/spf13/cobra"
	"github.com/suho-han/one-click-ai-tools/internal/runlog"
)

// runLogEnabled is set by Execute only, so in-process CLI tests never write
// to the developer's home directory.
var runLogEnabled bool

// recordRun appends one line to ~/.oct/logs/oct-run.log for `oct feedback`.
// Failures are always recorded; successful runs of machine-polled commands
// (menubar/statusline --json and snapshot reads, help, completion) are
// skipped so they do not push useful history out of the bounded log.
func recordRun(executed *cobra.Command, started time.Time, exitCode int, err error) {
	if !runLogEnabled || !runLogWorthy(executed, err) {
		return
	}
	home, herr := os.UserHomeDir()
	if herr != nil {
		return
	}
	command := "oct"
	if executed != nil {
		command = executed.CommandPath()
	}
	_ = runlog.Append(home, runlog.NewEntry(rootCmd.Version, command, started, exitCode, err))
}

func runLogWorthy(executed *cobra.Command, err error) bool {
	if err != nil {
		return true
	}
	if executed == nil || !commandEligible(executed) {
		return false
	}
	if f := executed.Flags().Lookup("json"); f != nil && f.Value.String() == "true" {
		return false
	}
	return true
}
