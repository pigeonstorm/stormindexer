package cmd

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
	"github.com/pigeonstorm/stormindexer/internal/version"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the version information",
	Long:  `Print the version number and build information for stormindexer.`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("stormindexer version %s\n", version.GetVersion())
		fmt.Printf("Go version: %s\n", runtime.Version())
		fmt.Printf("OS/Arch: %s/%s\n", runtime.GOOS, runtime.GOARCH)
		if version.BuildDate != "unknown" {
			fmt.Printf("Build date: %s\n", version.BuildDate)
		}
		if version.GitCommit != "unknown" {
			fmt.Printf("Git commit: %s\n", version.GitCommit)
		}
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}

