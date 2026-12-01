// Binnacle is a read-only terminal app for looking at an AWS account.
package main

import (
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/ananthanandanan/binnacle/internal/awsid"
	"github.com/ananthanandanan/binnacle/internal/awsprofile"
	"github.com/ananthanandanan/binnacle/internal/demo"
	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/logs"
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
	demoFlag := flag.Bool("demo", false, "show made-up data; reads no AWS files and makes no AWS calls")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: binnacle [--profile NAME] [--demo]\n\n"+
			"Binnacle is a read-only terminal app for looking at an AWS account.\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 0 {
		flag.Usage()
		return fmt.Errorf("unexpected argument %q", flag.Arg(0))
	}

	if *demoFlag {
		return runDemo(*profileFlag)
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
	// All AWS calls are read-only: sts:GetCallerIdentity for the account,
	// the ECS and App Runner list calls for Home, and the describe calls
	// for the Service screen.
	app = app.WithLookup(awsid.Lookup).WithList(inventory.List).WithDetail(inventory.Describe).WithLogs(logs.Read)
	_, err = tea.NewProgram(app).Run()
	return err
}

// runDemo starts the app with made-up data. It never reads ~/.aws and never
// calls AWS. AWS_PROFILE is ignored, since it names a real profile; --profile
// can pick one of the demo profiles.
func runDemo(profileFlag string) error {
	profiles := demo.Profiles()
	profile, ok, err := awsprofile.Choose(profiles, profileFlag, "")
	if err != nil {
		return err
	}
	app := ui.NewApp(profiles)
	if ok {
		app = ui.NewAppWithProfile(profiles, profile)
	}
	app = app.WithLookup(demo.Lookup).WithList(demo.List).WithDetail(demo.Detail).WithLogs(demo.Logs).WithDemo()
	_, err = tea.NewProgram(app).Run()
	return err
}
