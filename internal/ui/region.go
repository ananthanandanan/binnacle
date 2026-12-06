package ui

import (
	"context"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
	"github.com/ananthanandanan/binnacle/internal/awsid"
	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/logs"
	"github.com/ananthanandanan/binnacle/internal/secrets"
	"github.com/ananthanandanan/binnacle/internal/settings"
)

// regionPin sends the calls for one profile to a region picked with
// :region. Calls for other profiles (the diff's right side, the
// every-environment view) keep their own region.
type regionPin struct{ profile, region string }

// pin is the region picked for the current profile, if any.
func (a App) pin() regionPin { return regionPin{a.profile.Name, a.region} }

// ctx marks ctx with the picked region when profile is the pinned one.
func (p regionPin) ctx(ctx context.Context, profile string) context.Context {
	if profile == p.profile {
		return awscfg.WithRegion(ctx, p.region)
	}
	return ctx
}

func (p regionPin) list(f inventory.ListFunc) inventory.ListFunc {
	if f == nil || p.region == "" {
		return f
	}
	return func(ctx context.Context, profile string) (inventory.Snapshot, error) {
		return f(p.ctx(ctx, profile), profile)
	}
}

func (p regionPin) describe(f inventory.DetailFunc) inventory.DetailFunc {
	if f == nil || p.region == "" {
		return f
	}
	return func(ctx context.Context, profile string, s inventory.Service) (inventory.Detail, error) {
		return f(p.ctx(ctx, profile), profile, s)
	}
}

func (p regionPin) secret(f secrets.ReadFunc) secrets.ReadFunc {
	if f == nil || p.region == "" {
		return f
	}
	return func(ctx context.Context, profile string, ref settings.Ref) (secrets.Info, error) {
		return f(p.ctx(ctx, profile), profile, ref)
	}
}

func (p regionPin) logs(f logs.ReadFunc) logs.ReadFunc {
	if f == nil || p.region == "" {
		return f
	}
	return func(ctx context.Context, profile string, q logs.Query) (logs.Result, error) {
		return f(p.ctx(ctx, profile), profile, q)
	}
}

func (p regionPin) tasks(f inventory.TasksFunc) inventory.TasksFunc {
	if f == nil || p.region == "" {
		return f
	}
	return func(ctx context.Context, profile string, s inventory.Service) ([]inventory.Task, error) {
		return f(p.ctx(ctx, profile), profile, s)
	}
}

func (p regionPin) rollout(f inventory.RolloutFunc) inventory.RolloutFunc {
	if f == nil || p.region == "" {
		return f
	}
	return func(ctx context.Context, profile string, s inventory.Service) (inventory.Rollout, error) {
		return f(p.ctx(ctx, profile), profile, s)
	}
}

func (p regionPin) lookup(f LookupFunc) LookupFunc {
	if f == nil || p.region == "" {
		return f
	}
	return func(ctx context.Context, profile string) (awsid.Identity, error) {
		return f(p.ctx(ctx, profile), profile)
	}
}

// cliRegion is the --region the AWS CLI commands for profile need: the
// region picked with :region, or the default when the profile sets none.
// It is "" when the profile's own region applies, so no flag is needed.
func (a App) cliRegion(profile string) string {
	if profile == a.profile.Name {
		switch {
		case a.region != "":
			return a.region
		case a.profile.Region == "":
			return awscfg.DefaultRegion
		}
		return ""
	}
	for _, p := range a.profiles() {
		if p.Name == profile && p.Region == "" {
			return awscfg.DefaultRegion
		}
	}
	return ""
}
