// Package demo is made-up data for binnacle --demo. It reads no files and
// makes no AWS calls, so the app can be tried, tested, and shown in
// screenshots without an AWS account.
//
// Everything here is invented: the profiles, the account numbers, and the
// products (Storefront, Helpdesk, Ledger) that later screens will show.
package demo

import (
	"context"
	"errors"

	"github.com/ananthanandanan/binnacle/internal/awsid"
	"github.com/ananthanandanan/binnacle/internal/awsprofile"
)

// ExpiredProfile is the demo profile whose login has run out, so the
// "how to fix it" screen can be seen.
const ExpiredProfile = "acme-sandbox"

// accounts maps each demo profile to its made-up account.
var accounts = map[string]string{
	"acme-dev":     "123456789012",
	"acme-staging": "234567890123",
	"acme-prod":    "345678901234",
	// acme-main holds staging and production in one account, told apart by
	// the services' names and tags.
	"acme-main": "456789012345",
}

// Profiles returns the made-up profiles, in the order the picker shows them.
func Profiles() []awsprofile.Profile {
	return []awsprofile.Profile{
		{Name: "acme-dev", Region: "eu-west-1", Kind: awsprofile.KindSSO},
		{Name: "acme-staging", Region: "eu-west-1", Kind: awsprofile.KindSSO},
		{Name: "acme-prod", Region: "eu-west-1", Kind: awsprofile.KindSSO},
		{Name: ExpiredProfile, Region: "us-east-1", Kind: awsprofile.KindSSO},
		{Name: "acme-main", Region: "eu-west-1", Kind: awsprofile.KindSSO},
	}
}

// Lookup answers like sts:GetCallerIdentity would, with made-up data. It
// has the same shape as awsid.Lookup, so the app can use either.
func Lookup(_ context.Context, profile string) (awsid.Identity, error) {
	if profile == ExpiredProfile {
		return awsid.Identity{}, &awsid.Error{
			Summary: "Your SSO login has expired or is missing",
			Fix:     "aws sso login --profile " + profile,
			Err:     errors.New("demo: this profile's login has run out on purpose"),
		}
	}
	account, ok := accounts[profile]
	if !ok {
		return awsid.Identity{}, &awsid.Error{
			Summary: "Could not look up the account",
			Err:     errors.New("demo: no such demo profile"),
		}
	}
	return awsid.Identity{
		Account: account,
		ARN:     "arn:aws:sts::" + account + ":assumed-role/ReadOnly/demo-user",
	}, nil
}
