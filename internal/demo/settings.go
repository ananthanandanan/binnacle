package demo

import (
	"strings"

	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/settings"
)

// demoSettings makes up a service's environment variables and secrets.
// Between the profiles they show each thing the Settings diff screen
// points out:
//
//   - values that differ, as they should (LOG_LEVEL, DATABASE_URL)
//   - staging using the production MAPS_API_KEY secret
//   - WEBHOOK_SECRET as plain text with the same value in staging and prod
//   - LEDGER_SIGNING_KEY as plain text in dev but a secret elsewhere
//   - names on one side only (CDN_URL, DEBUG_TOOLBAR, SEED_DATA)
//
// What the secrets hold is in secrets.go.
//
// Every value is invented.
func demoSettings(profile, account string, s inventory.Service) (list []settings.Setting, envFiles int) {
	env := envFor(profile, s.Name)
	product := productOf(s.Name)
	container := "app"
	if s.Kind == inventory.KindAppRunner {
		container = ""
	}
	plain := func(name, value string) {
		list = append(list, settings.FromPlain(container, name, value))
	}
	secret := func(name, inAccount, secretName string) {
		arn := "arn:aws:secretsmanager:eu-west-1:" + inAccount + ":secret:" + secretName + ":" + name + "::"
		list = append(list, settings.FromSecret(container, name, arn))
	}
	ownSecret := product + "/" + env + "-" + suffixFor(env)
	prodSecret := product + "/prod-" + suffixFor("prod")

	plain("APP_ENV", env)
	logLevel, checkout := "info", "true"
	if env == "dev" {
		logLevel = "debug"
	}
	if env == "prod" {
		checkout = "false"
	}
	plain("LOG_LEVEL", logLevel)
	plain("PORT", "8080")
	// Most name their database in a plain setting. Helpdesk, Ledger's
	// website, and Reports read the address from a secret instead.
	// Helpdesk's stack made both service and database. Ledger's secret is
	// made by ledger-ENV-base, which imports the address its database
	// stack exports. Nothing links Reports: it shows "db?".
	if readsDBFromSecret(s.Name) {
		secret("DATABASE_URL", account, ownSecret)
	} else {
		plain("DATABASE_URL", "postgres://app:"+env+"-made-up-pass@"+dbHost(product, env)+":5432/"+product)
	}
	plain("SENTRY_DSN", "https://"+env+"key@sentry.example.com/"+product)
	secret("DB_PASSWORD", account, ownSecret)

	webhook := "whsec-shared-made-up"
	if env == "dev" {
		webhook = "whsec-dev-made-up"
	}
	plain("WEBHOOK_SECRET", webhook)

	switch product {
	case "storefront":
		plain("FEATURE_NEW_CHECKOUT", checkout)
		if env == "staging" {
			// Staging uses the production key: the thing to catch. In
			// acme-main, production is in the same account.
			prodAccount := accounts["acme-prod"]
			if len(envsOf(profile)) > 1 {
				prodAccount = account
			}
			secret("MAPS_API_KEY", prodAccount, prodSecret)
		} else {
			secret("MAPS_API_KEY", account, ownSecret)
		}
		plain("LEDGER_API_URL", "https://ledger."+env+".example.com")
		secret("LEDGER_SHARED_SECRET", account, ownSecret)
	case "ledger":
		secret("STOREFRONT_SHARED_SECRET", account, ownSecret)
		if env == "staging" {
			secret("NEW_FEATURE_KEY", account, ownSecret)
		}
		if env == "dev" {
			plain("LEDGER_SIGNING_KEY", "dev-signing-made-up")
		} else {
			secret("LEDGER_SIGNING_KEY", account, ownSecret)
		}
		if env == "prod" && s.Kind == inventory.KindECS {
			envFiles = 1
		}
	}
	switch env {
	case "prod":
		plain("CDN_URL", "https://cdn."+product+".example.com")
	case "staging":
		plain("DEBUG_TOOLBAR", "on")
	case "dev":
		plain("SEED_DATA", "true")
	}
	return list, envFiles
}

// suffixFor is the 6 made-up characters Secrets Manager adds to a secret's
// name.
func suffixFor(env string) string {
	return map[string]string{"dev": "Dv1a2B", "staging": "St3c4D", "prod": "Pr5e6F"}[env]
}

// dbHost is the made-up RDS address of a product's database. Ledger runs on
// an Aurora cluster; the others on single instances.
func dbHost(product, env string) string {
	if product == "ledger" {
		return "ledger-db-" + env + ".cluster-cx1a2b3c4d5e.eu-west-1.rds.amazonaws.com"
	}
	return product + "-db-" + env + ".cx1a2b3c4d5e.eu-west-1.rds.amazonaws.com"
}

// link sets what s's settings point at, like inventory does.
func link(s *inventory.Service, list []settings.Setting) {
	var values []string
	for _, st := range list {
		if st.Kind == settings.Plain {
			values = append(values, st.Value)
		}
	}
	s.Link(list, values)
}

// readsDBFromSecret says whether a demo service reads its database's
// address from its secret, not a plain setting.
func readsDBFromSecret(service string) bool {
	return productOf(service) == "helpdesk" || productOf(service) == "reports" || strings.HasPrefix(service, "ledger-web")
}
