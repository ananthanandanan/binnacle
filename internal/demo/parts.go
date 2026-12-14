package demo

import (
	"context"
	"errors"
	"github.com/ananthanandanan/binnacle/internal/groups"
	"slices"
	"time"

	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// Parts answers like inventory.Parts would. In each environment, Helpdesk
// has a login for its agents and a bucket for attachments, and a website
// whose branches are the environments; Storefront has a bucket for images
// and a login whose name a stack made up, so only its stack ties it to
// Storefront. CDK's own bucket belongs to no product.
func Parts(ctx context.Context, profile string) (inventory.PartList, error) {
	account, ok := accounts[profile]
	if !ok {
		return inventory.PartList{}, errors.New("demo: no parts for profile " + profile)
	}
	now := time.Now()
	day := func(d int) time.Time { return now.Add(-time.Duration(d) * 24 * time.Hour) }
	var out []inventory.Part
	for _, env := range envsOf(profile) {
		out = append(out,
			inventory.Part{Kind: inventory.PartLogin, Name: "helpdesk-agents-" + env, ID: "eu-west-1_Hd" + suffixFor(env), Created: day(120), Updated: day(9)},
			inventory.Part{Kind: inventory.PartLogin, Name: "UserPool6BA7E5F2-" + suffixFor(env), ID: "eu-west-1_Sf" + suffixFor(env), Created: day(150)},
			inventory.Part{Kind: inventory.PartFiles, Name: "helpdesk-attachments-" + env, ID: "helpdesk-attachments-" + env, Created: day(120)},
			inventory.Part{Kind: inventory.PartFiles, Name: "acme-storefront-images-" + env, ID: "acme-storefront-images-" + env, Created: day(150)},
		)
		branch, stage := env, "DEVELOPMENT"
		switch env {
		case "staging":
			stage = "BETA"
		case "prod":
			branch, stage = "main", "PRODUCTION"
		}
		site := inventory.Part{Kind: inventory.PartSite, Name: "helpdesk-portal", ID: "d2hdportal" + account[:4],
			Branch: branch, Stage: stage, URL: "https://" + branch + ".d2hdportal" + account[:4] + ".amplifyapp.com",
			Repo: "https://github.com/acme/helpdesk-portal", Created: day(100), Updated: day(1)}
		if stage == "PRODUCTION" {
			site.Tags = map[string]string{groups.StageTag: "production"}
		}
		out = append(out, site)
	}
	out = append(out, inventory.Part{Kind: inventory.PartFiles, Name: "cdk-hnb659fds-assets-" + account + "-eu-west-1",
		ID: "cdk-hnb659fds-assets-" + account + "-eu-west-1", Created: day(300)})
	if inventory.BucketsOff(ctx) { // buckets: false
		out = slices.DeleteFunc(out, func(p inventory.Part) bool { return p.Kind == inventory.PartFiles })
	}
	inventory.SortParts(out)
	return inventory.PartList{Parts: out}, nil
}

// StackParts answers like inventory.StackParts would. Each product's stack
// made its services; Storefront's also its login, bucket, and database;
// Helpdesk's its login, bucket, and database. Ledger's database has a stack
// of its own. The website was made in the Amplify console, so no stack
// holds it, and ledger-reports was made by hand.
func StackParts(ctx context.Context, profile, stack string) ([]inventory.StackPart, error) {
	if _, ok := accounts[profile]; !ok {
		return nil, errors.New("demo: no stacks for profile " + profile)
	}
	snap, err := List(ctx, profile)
	if err != nil {
		return nil, err
	}
	servicesOf := func(product, env string) []inventory.StackPart {
		var out []inventory.StackPart
		for _, s := range snap.Services {
			if productOf(s.Name) == product && envFor(profile, s.Name) == env && s.Name != "ledger-reports" {
				out = append(out, inventory.StackPart{Kind: inventory.PartService, ID: s.ARN})
			}
		}
		return out
	}
	for _, env := range envsOf(profile) {
		switch stack {
		case "storefront-" + env:
			return append(servicesOf("storefront", env),
				inventory.StackPart{Kind: inventory.PartLogin, ID: "eu-west-1_Sf" + suffixFor(env)},
				inventory.StackPart{Kind: inventory.PartFiles, ID: "acme-storefront-images-" + env},
				inventory.StackPart{Kind: inventory.PartDB, ID: "storefront-db-" + env},
			), nil
		case "helpdesk-" + env:
			return append(servicesOf("helpdesk", env),
				inventory.StackPart{Kind: inventory.PartLogin, ID: "eu-west-1_Hd" + suffixFor(env)},
				inventory.StackPart{Kind: inventory.PartFiles, ID: "helpdesk-attachments-" + env},
				inventory.StackPart{Kind: inventory.PartDB, ID: "helpdesk-db-" + env},
			), nil
		case "ledger-" + env:
			return servicesOf("ledger", env), nil
		case "ledger-" + env + "-database":
			return []inventory.StackPart{{Kind: inventory.PartDB, ID: "ledger-db-" + env}}, nil
		case "ledger-" + env + "-base":
			// Ledger's base: its secret, filled in with the address it
			// imports from the database stack.
			return []inventory.StackPart{{Kind: inventory.PartSecret,
				ID: "arn:aws:secretsmanager:eu-west-1:" + accounts[profile] + ":secret:ledger/" + env + "-" + suffixFor(env)}}, nil
		}
	}
	return nil, nil
}

// Exports answers like inventory.Exports would: Ledger's database stack
// exports the database's address, and the network stack its VPC.
func Exports(_ context.Context, profile string) ([]inventory.Export, error) {
	if _, ok := accounts[profile]; !ok {
		return nil, errors.New("demo: no exports for profile " + profile)
	}
	var out []inventory.Export
	for _, env := range envsOf(profile) {
		out = append(out,
			inventory.Export{Name: "ledger-" + env + "-db-endpoint", Value: dbHost("ledger", env), Stack: "ledger-" + env + "-database"},
			inventory.Export{Name: "network-" + env + "-vpc-id", Value: "vpc-0" + suffixFor(env), Stack: "network-" + env},
		)
	}
	return out, nil
}

// Imports answers like inventory.Imports would: Ledger's base stack
// imports its database's address, to fill in Ledger's secret.
func Imports(_ context.Context, profile, export string) ([]string, error) {
	for _, env := range envsOf(profile) {
		if export == "ledger-"+env+"-db-endpoint" {
			return []string{"ledger-" + env + "-base"}, nil
		}
	}
	return nil, nil
}
