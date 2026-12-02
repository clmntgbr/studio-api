package main

import (
	"fmt"
	"os"

	cliCommand "go-api/cmd/cli/command"

	"github.com/spf13/cobra"
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "cli",
		Short: "Analyse CLI - cmd commands",
		Long:  "Analyse CLI provides commands for cmd tasks",
	}

	rootCmd.AddCommand(
		cliCommand.NewMigrateCommand(),
		cliCommand.NewPurgeCommand(),
	)

	if err := rootCmd.Execute(); err != nil {
		fmt.Printf("%+v\n", err)
		os.Exit(1)
	}
}
