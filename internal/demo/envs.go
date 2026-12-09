package demo

import (
	"strings"

	"github.com/ananthanandanan/binnacle/internal/groups"
)

// demoTags are the made-up AWS tags of some services, by profile/name.
// ledger-worker's name has no environment word: only its tags say where it
// runs, as AWS's tagging guide suggests.
var demoTags = map[string]map[string]string{
	"acme-main/ledger-worker": {"Environment": "production", "Application": "ledger", "Component": "worker"},
}

// envsOf are the environments a demo profile holds: one for most, staging
// and prod for acme-main.
func envsOf(profile string) []string {
	if profile == "acme-main" {
		return []string{"staging", "prod"}
	}
	return []string{envOf(profile)}
}

// envFor is the environment a demo service runs in: the profile's, or in
// acme-main the one its name or tags say (prod when they say none).
func envFor(profile, service string) string {
	if profile != "acme-main" {
		return envOf(profile)
	}
	p := groups.New(groups.Config{}, profile).Place(service, demoTags[profile+"/"+service])
	if p.Env.Kind == groups.KindStaging || p.Env.Kind == groups.KindDev {
		return "staging"
	}
	return "prod"
}

// productOf is the product of a demo service: the first word of its name.
func productOf(service string) string {
	product, _, _ := strings.Cut(service, "-")
	return product
}
