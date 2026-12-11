// Binnacle is a read-only terminal app for looking at an AWS account.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime/debug"

	tea "charm.land/bubbletea/v2"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
	"github.com/ananthanandanan/binnacle/internal/awsid"
	"github.com/ananthanandanan/binnacle/internal/awsprofile"
	"github.com/ananthanandanan/binnacle/internal/cache"
	"github.com/ananthanandanan/binnacle/internal/changes"
	"github.com/ananthanandanan/binnacle/internal/cost"
	"github.com/ananthanandanan/binnacle/internal/demo"
	"github.com/ananthanandanan/binnacle/internal/groups"
	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/logs"
	"github.com/ananthanandanan/binnacle/internal/risks"
	"github.com/ananthanandanan/binnacle/internal/secrets"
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
	configFlag := flag.String("config", "", "the config file (otherwise ./"+groups.FileName+", then ~/"+groups.FileName+"); see docs/config.md")
	versionFlag := flag.Bool("version", false, "print the version and stop")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: binnacle [--profile NAME] [--config FILE] [--demo] [--version]\n\n"+
			"Binnacle is a read-only terminal app for looking at an AWS account.\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 0 {
		flag.Usage()
		return fmt.Errorf("unexpected argument %q", flag.Arg(0))
	}
	if *versionFlag {
		info, _ := debug.ReadBuildInfo()
		fmt.Println(versionText(info))
		return nil
	}

	if *demoFlag {
		// The demo reads a config file only when one is named, so it shows
		// the same thing everywhere.
		var cfg groups.Config
		if *configFlag != "" {
			var err error
			if cfg, err = groups.Load(*configFlag); err != nil {
				return fmt.Errorf("reading the config file: %w", err)
			}
		}
		return runDemo(*profileFlag, cfg)
	}

	cfg, err := groups.Find(*configFlag)
	if err != nil {
		return fmt.Errorf("reading the config file: %w\nSee docs/config.md for how it is written", err)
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
	// the ECS and App Runner list calls for Home (with the describe calls
	// that give each image), the describe calls for the Service screen,
	// ecs:ListTasks and ecs:DescribeTasks for the Tasks screen,
	// elasticloadbalancing:DescribeTargetHealth for Deploy watch,
	// cloudformation:DescribeStackResources and DescribeStacks for a
	// service's stack, the : lists (cloudformation:DescribeStacks,
	// rds:DescribeDBClusters and DescribeDBInstances,
	// secretsmanager:ListSecrets and ssm:DescribeParameters; names only, and
	// ListSecrets is billed at about $0.05 per 10,000 calls),
	// for the product column and the Home grid, cognito-idp:ListUserPools,
	// amplify:ListApps and ListBranches, cloudformation:ListStackResources,
	// ListExports and ListImports (to link services to databases; all free), and s3:ListBuckets (S3 bills it as a list request, about
	// $0.005 per 1,000), cloudtrail:LookupEvents for Who changed what (free; one page at a
	// time), ecr:DescribeImageScanFindings for Risks, and, only
	// when the user presses v on the Settings diff and says yes, reading the
	// secrets on it
	// (secretsmanager:GetSecretValue and ssm:GetParameter). Only
	// fingerprints of those are kept. Cost Explorer (ce:GetCostAndUsage)
	// bills $0.01 a call, so cost is read only when the user presses $ and
	// says yes, and kept until the app quits.
	app = withCache(app, awsid.Lookup, inventory.List, inventory.Describe).WithLogs(logs.Read).
		WithTasks(inventory.Tasks).WithRollout(inventory.ReadRollout).WithSecrets(secrets.Read).
		WithStacks(inventory.Stacks, inventory.StackOf).WithDatabases(inventory.Databases).
		WithParts(inventory.Parts, inventory.StackParts).WithExports(inventory.Exports, inventory.Imports).WithSecretNames(inventory.SecretNames).WithChanges(changes.Read).
		WithScans(risks.Scans).WithCost(cost.Read).WithConfig(cfg)
	_, err = tea.NewProgram(app).Run()
	return err
}

// runDemo starts the app with made-up data. It never reads ~/.aws and never
// calls AWS. AWS_PROFILE is ignored, since it names a real profile; --profile
// can pick one of the demo profiles.
func runDemo(profileFlag string, cfg groups.Config) error {
	profiles := demo.Profiles()
	profile, ok, err := awsprofile.Choose(profiles, profileFlag, "")
	if err != nil {
		return err
	}
	app := ui.NewApp(profiles)
	if ok {
		app = ui.NewAppWithProfile(profiles, profile)
	}
	app = withCache(app, demo.Lookup, demo.List, demo.Detail).WithLogs(demo.Logs).WithDemo().
		WithTasks(demo.Tasks).WithRollout(demo.Rollout).WithSecrets(demo.Secret).
		WithStacks(demo.Stacks, demo.StackOf).WithDatabases(demo.Databases).WithParts(demo.Parts, demo.StackParts).WithExports(demo.Exports, demo.Imports).WithSecretNames(demo.SecretNames).
		WithChanges(demo.Changes).WithScans(demo.Scans).WithCost(demo.Cost).WithConfig(cfg)
	_, err = tea.NewProgram(app).Run()
	return err
}

// withCache gives the app the account lookup, the service list, and the
// service details, each keeping its answers for a few seconds. Going back
// and forth between screens then does not call AWS again. Logs are not
// kept: new lines come all the time.
func withCache(app ui.App, lookup ui.LookupFunc, list inventory.ListFunc, describe inventory.DetailFunc) ui.App {
	// Keys hold the region picked with :region (empty for the profile's
	// own), so answers for one region are never shown for another.
	ids := cache.New[[2]string, awsid.Identity](cache.TTL)
	lists := cache.New[[2]string, inventory.Snapshot](cache.TTL)
	details := cache.New[[5]string, inventory.Detail](cache.TTL)
	return app.
		WithLookup(func(ctx context.Context, profile string) (awsid.Identity, error) {
			return ids.Get(ctx, [2]string{profile, awscfg.Region(ctx)}, func(ctx context.Context) (awsid.Identity, error) {
				return lookup(ctx, profile)
			})
		}).
		WithList(func(ctx context.Context, profile string) (inventory.Snapshot, error) {
			return lists.Get(ctx, [2]string{profile, awscfg.Region(ctx)}, func(ctx context.Context) (inventory.Snapshot, error) {
				return list(ctx, profile)
			})
		}).
		WithDetail(func(ctx context.Context, profile string, s inventory.Service) (inventory.Detail, error) {
			key := [5]string{profile, awscfg.Region(ctx), string(s.Kind), s.Cluster, s.Name}
			return details.Get(ctx, key, func(ctx context.Context) (inventory.Detail, error) {
				return describe(ctx, profile, s)
			})
		})
}
