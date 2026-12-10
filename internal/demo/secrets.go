package demo

import (
	"context"
	"strings"

	"github.com/aws/smithy-go"

	"github.com/ananthanandanan/binnacle/internal/secrets"
	"github.com/ananthanandanan/binnacle/internal/settings"
)

// Secret answers like secrets.Read would, with a made-up secret for each
// product and environment. Every value is invented. Between the profiles
// they show each thing the Wiring check (v on the Settings diff) points
// out:
//
//   - DB_PASSWORD differs between environments, as it should
//   - MAPS_API_KEY is the same in dev and prod, in two different secrets
//   - Storefront's LEDGER_SHARED_SECRET is Ledger's STOREFRONT_SHARED_SECRET:
//     the same value under another name, except in staging, where it was
//     changed on one side only
//   - staging ledger-api asks for NEW_FEATURE_KEY, which its secret lacks
//   - a profile cannot read a secret in another account (staging's
//     MAPS_API_KEY lives in the prod account)
func Secret(_ context.Context, profile string, ref settings.Ref) (secrets.Info, error) {
	// ref.ID ends in "secret:PRODUCT/ENV-SUFFIX".
	_, name, _ := strings.Cut(ref.ID, ":secret:")
	product, rest, ok := strings.Cut(name, "/")
	env, _, _ := strings.Cut(rest, "-")
	account, known := accounts[profile]
	switch {
	case !known || profile == ExpiredProfile:
		return secrets.Info{}, &smithy.GenericAPIError{Code: "ExpiredTokenException", Message: "made-up demo login has expired"}
	case ref.Account != "" && ref.Account != account:
		return secrets.Info{}, &smithy.GenericAPIError{Code: "AccessDeniedException", Message: "made-up: not authorized"}
	case !ok:
		return secrets.Info{}, &smithy.GenericAPIError{Code: "ResourceNotFoundException"}
	}
	keys := []string{`"DB_PASSWORD":"` + product + "-" + env + `-db-made-up"`}
	if product == "helpdesk" || product == "ledger" || product == "reports" {
		// Helpdesk, Ledger's website, and Reports read their database's
		// address from here (see settings.go).
		keys = append(keys, `"DATABASE_URL":"postgres://app:made-up@`+dbHost(product, env)+`/`+product+`"`)
	}
	shared := "shared-" + env + "-made-up"
	switch product {
	case "storefront":
		keys = append(keys, `"MAPS_API_KEY":"maps-made-up"`)
		if env == "staging" {
			// Changed on one side only: the thing to catch.
			shared = "shared-staging-rotated-made-up"
		}
		keys = append(keys, `"LEDGER_SHARED_SECRET":"`+shared+`"`)
	case "ledger":
		keys = append(keys, `"LEDGER_SIGNING_KEY":"signing-`+env+`-made-up"`,
			`"STOREFRONT_SHARED_SECRET":"`+shared+`"`)
		// NEW_FEATURE_KEY is missing on purpose.
	}
	return secrets.Summarize("{" + strings.Join(keys, ",") + "}"), nil
}
