// Binnacle is a read-only terminal app for looking at an AWS account.
package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ananthanandanan/binnacle/internal/awsprofile"
	"github.com/ananthanandanan/binnacle/internal/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "binnacle:", err)
		os.Exit(1)
	}
}

func run() error {
	profiles, err := awsprofile.Load()
	if err != nil {
		return fmt.Errorf("reading AWS profiles: %w", err)
	}
	if len(profiles) == 0 {
		configPath, credentialsPath, _ := awsprofile.Paths()
		return fmt.Errorf("no AWS profiles found.\n"+
			"Binnacle looked in:\n  %s\n  %s\n"+
			"To add one, run: aws configure sso", configPath, credentialsPath)
	}

	// WithAltScreen uses the whole terminal and puts it back as it was on exit.
	_, err = tea.NewProgram(ui.NewApp(profiles), tea.WithAltScreen()).Run()
	return err
}
