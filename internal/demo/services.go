package demo

import (
	"context"
	"errors"
	"time"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// demoService is a made-up service. age is how long ago its last deploy
// started.
type demoService struct {
	kind             inventory.Kind
	name             string
	state            inventory.State
	running, desired int
	age              time.Duration
	version          string
}

// services holds each demo profile's services. Between them they show every
// state the Home screen knows: ok, deploying, degraded, failed, and paused.
var services = map[string][]demoService{
	"acme-dev": {
		{inventory.KindECS, "storefront-api", inventory.StateOK, 1, 1, 20 * time.Minute, "storefront-api:57"},
		{inventory.KindECS, "helpdesk-api", inventory.StateDegraded, 1, 2, 5 * time.Hour, "helpdesk-api:31"},
		{inventory.KindECS, "ledger-api", inventory.StateFailed, 0, 1, 40 * time.Minute, "ledger-api:19"},
		{inventory.KindAppRunner, "storefront-web", inventory.StateOK, -1, -1, 3 * time.Hour, ""},
	},
	"acme-staging": {
		{inventory.KindECS, "storefront-api", inventory.StateOK, 1, 1, 2 * time.Hour, "storefront-api:55"},
		{inventory.KindECS, "helpdesk-api", inventory.StateOK, 1, 1, 26 * time.Hour, "helpdesk-api:30"},
		{inventory.KindECS, "ledger-api", inventory.StateDeploying, 0, 1, 3 * time.Minute, "ledger-api:18"},
		{inventory.KindAppRunner, "storefront-web", inventory.StateOK, -1, -1, 2 * time.Hour, ""},
		{inventory.KindAppRunner, "helpdesk-web", inventory.StateOK, -1, -1, 26 * time.Hour, ""},
		{inventory.KindAppRunner, "ledger-web", inventory.StateOK, -1, -1, 3 * 24 * time.Hour, ""},
		{inventory.KindAppRunner, "ledger-reports", inventory.StatePaused, -1, -1, 30 * 24 * time.Hour, ""},
	},
	// One account, two environments. The names follow the usual pattern in
	// a few word orders; ledger-worker says its environment only in its
	// tags; ledger-web is plain, as production names often are, next to
	// ledger-web-staging; and reports says none at all.
	"acme-main": {
		{inventory.KindECS, "storefront-staging-api", inventory.StateOK, 1, 1, 2 * time.Hour, "storefront-staging-api:55"},
		{inventory.KindECS, "storefront-prod-api", inventory.StateOK, 2, 2, 11 * 24 * time.Hour, "storefront-prod-api:52"},
		{inventory.KindECS, "helpdesk-api-staging", inventory.StateDeploying, 0, 1, 3 * time.Minute, "helpdesk-api-staging:31"},
		{inventory.KindECS, "helpdesk-api-production", inventory.StateOK, 2, 2, 14 * 24 * time.Hour, "helpdesk-api-production:28"},
		{inventory.KindECS, "ledger-worker", inventory.StateOK, 1, 1, 3 * 24 * time.Hour, "ledger-worker:9"},
		{inventory.KindAppRunner, "storefront-staging-web", inventory.StateOK, -1, -1, 2 * time.Hour, ""},
		{inventory.KindAppRunner, "storefront-prod-web", inventory.StateOK, -1, -1, 11 * 24 * time.Hour, ""},
		{inventory.KindAppRunner, "ledger-web-staging", inventory.StateOK, -1, -1, 5 * time.Hour, ""},
		{inventory.KindAppRunner, "ledger-web", inventory.StateOK, -1, -1, 3 * 24 * time.Hour, ""},
		{inventory.KindAppRunner, "reports", inventory.StatePaused, -1, -1, 30 * 24 * time.Hour, ""},
	},
	"acme-prod": {
		{inventory.KindECS, "storefront-api", inventory.StateOK, 2, 2, 11 * 24 * time.Hour, "storefront-api:52"},
		{inventory.KindECS, "helpdesk-api", inventory.StateOK, 2, 2, 14 * 24 * time.Hour, "helpdesk-api:28"},
		{inventory.KindECS, "ledger-api", inventory.StateOK, 2, 2, 3 * 24 * time.Hour, "ledger-api:17"},
		{inventory.KindAppRunner, "storefront-web", inventory.StateOK, -1, -1, 11 * 24 * time.Hour, ""},
		{inventory.KindAppRunner, "helpdesk-web", inventory.StateOK, -1, -1, 14 * 24 * time.Hour, ""},
		{inventory.KindAppRunner, "ledger-web", inventory.StateOK, -1, -1, 3 * 24 * time.Hour, ""},
	},
}

// List answers like inventory.List would, with made-up services. Times are
// counted back from now, so "deployed 2h ago" stays true whenever it runs.
func List(ctx context.Context, profile string) (inventory.Snapshot, error) {
	list, ok := services[profile]
	if !ok {
		return inventory.Snapshot{}, errors.New("demo: no services for profile " + profile)
	}
	now := time.Now()
	snap := inventory.Snapshot{At: now}
	// The made-up services all run in the profile's own region, so a
	// region picked with :region shows an empty list, as it would in AWS.
	if r := awscfg.Region(ctx); r != "" && r != homeRegion(profile) {
		return snap, nil
	}
	for _, d := range list {
		s := inventory.Service{
			Kind:       d.kind,
			Name:       d.name,
			State:      d.state,
			Running:    d.running,
			Desired:    d.desired,
			LastDeploy: now.Add(-d.age),
			Version:    d.version,
		}
		if d.kind == inventory.KindECS {
			s.Cluster = profile
		}
		s.ARN = serviceARN(profile, s)
		s.Image = image(accounts[profile], s)
		s.Tags = demoTags[profile+"/"+s.Name]
		list, _ := demoSettings(profile, accounts[profile], s)
		link(&s, list)
		snap.Services = append(snap.Services, s)
	}
	inventory.Sort(snap.Services)
	return snap, nil
}

// serviceARN is a demo service's made-up ARN.
func serviceARN(profile string, s inventory.Service) string {
	if s.Kind == inventory.KindAppRunner {
		return "arn:aws:apprunner:eu-west-1:" + accounts[profile] + ":service/" + s.Name + "/0a1b2c3d4e5f"
	}
	return "arn:aws:ecs:eu-west-1:" + accounts[profile] + ":service/" + profile + "/" + s.Name
}

// homeRegion is the region of the demo profile.
func homeRegion(profile string) string {
	for _, p := range Profiles() {
		if p.Name == profile {
			return p.Region
		}
	}
	return ""
}
