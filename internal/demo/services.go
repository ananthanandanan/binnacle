package demo

import (
	"context"
	"errors"
	"time"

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
func List(_ context.Context, profile string) (inventory.Snapshot, error) {
	list, ok := services[profile]
	if !ok {
		return inventory.Snapshot{}, errors.New("demo: no services for profile " + profile)
	}
	now := time.Now()
	snap := inventory.Snapshot{At: now}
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
		snap.Services = append(snap.Services, s)
	}
	inventory.Sort(snap.Services)
	return snap, nil
}
