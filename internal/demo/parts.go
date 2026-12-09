package demo

import (
	"context"
	"errors"
	"time"

	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// Parts answers like inventory.Parts would. In each environment, Helpdesk
// has a login for its agents and a bucket for attachments, and a website
// whose branches are the environments; Storefront has a bucket for images
// and a login whose name a stack made up, so only its stack ties it to
// Storefront. CDK's own bucket belongs to no product.
func Parts(_ context.Context, profile string) (inventory.PartList, error) {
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
			site.Tags = map[string]string{"stage": "production"}
		}
		out = append(out, site)
	}
	out = append(out, inventory.Part{Kind: inventory.PartFiles, Name: "cdk-hnb659fds-assets-" + account + "-eu-west-1",
		ID: "cdk-hnb659fds-assets-" + account + "-eu-west-1", Created: day(300)})
	inventory.SortParts(out)
	return inventory.PartList{Parts: out}, nil
}

// StackParts answers like inventory.StackParts would: Storefront's stack
// made its login and bucket, Helpdesk's its login and bucket. The website
// was made in the Amplify console, so no stack holds it.
func StackParts(_ context.Context, profile, stack string) ([]inventory.StackPart, error) {
	if _, ok := accounts[profile]; !ok {
		return nil, errors.New("demo: no stacks for profile " + profile)
	}
	for _, env := range envsOf(profile) {
		switch stack {
		case "storefront-" + env:
			return []inventory.StackPart{
				{Kind: inventory.PartLogin, ID: "eu-west-1_Sf" + suffixFor(env)},
				{Kind: inventory.PartFiles, ID: "acme-storefront-images-" + env},
			}, nil
		case "helpdesk-" + env:
			return []inventory.StackPart{
				{Kind: inventory.PartLogin, ID: "eu-west-1_Hd" + suffixFor(env)},
				{Kind: inventory.PartFiles, ID: "helpdesk-attachments-" + env},
			}, nil
		}
	}
	return nil, nil
}
