// Binnacle is a read-only terminal app for looking at an AWS account.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/ananthanandanan/binnacle/internal/awsid"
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
	profileFlag := flag.String("profile", "", "AWS profile to use (otherwise AWS_PROFILE, otherwise a picker)")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: binnacle [--profile NAME]\n\n"+
			"Binnacle is a read-only terminal app for looking at an AWS account.\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 0 {
		flag.Usage()
		return fmt.Errorf("unexpected argument %q", flag.Arg(0))
	}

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

	// Order: --profile, then AWS_PROFILE, then the picker.
	profile, ok, err := awsprofile.Choose(profiles, *profileFlag, os.Getenv("AWS_PROFILE"))
	if err != nil {
		return err
	}
	app := ui.NewApp(profiles)
	if ok {
		app = ui.NewAppWithProfile(profiles, profile)
	}
	// The one AWS call so far: sts:GetCallerIdentity, to show the account.
	app = app.WithLookup(awsid.Lookup)
	_, err = tea.NewProgram(app).Run()
	return err
}
