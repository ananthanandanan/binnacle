package demo

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// envOf is the environment word of a demo profile: "acme-dev" gives "dev".
func envOf(profile string) string { return strings.TrimPrefix(profile, "acme-") }

// Stacks answers like inventory.Stacks would. Between the profiles they
// show each kind of status: fine, changing, rolled back, and failed.
func Stacks(_ context.Context, profile string) ([]inventory.Stack, error) {
	if _, ok := accounts[profile]; !ok {
		return nil, errors.New("demo: no stacks for profile " + profile)
	}
	var out []inventory.Stack
	for _, env := range envsOf(profile) {
		out = append(out, stacksIn(env)...)
	}
	inventory.SortStacks(out)
	return out, nil
}

// stacksIn are one environment's demo stacks.
func stacksIn(env string) []inventory.Stack {
	now := time.Now()
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	out := []inventory.Stack{
		{Name: "network-" + env, Status: "CREATE_COMPLETE", Created: ago(200 * 24 * time.Hour), Description: "VPC, subnets, and load balancer"},
		{Name: "storefront-" + env, Status: "UPDATE_COMPLETE", Created: ago(150 * 24 * time.Hour), Updated: ago(2 * time.Hour)},
		{Name: "helpdesk-" + env, Status: "UPDATE_COMPLETE", Created: ago(120 * 24 * time.Hour), Updated: ago(26 * time.Hour)},
		{Name: "ledger-" + env, Status: "UPDATE_COMPLETE", Created: ago(90 * 24 * time.Hour), Updated: ago(3 * 24 * time.Hour)},
		{Name: "ledger-" + env + "-database", Status: "CREATE_COMPLETE", Created: ago(90 * 24 * time.Hour), Nested: true},
		{Name: "ledger-" + env + "-base", Status: "CREATE_COMPLETE", Created: ago(90 * 24 * time.Hour), Description: "Ledger's roles and database secret"},
	}
	switch env {
	case "dev":
		out[3].Status, out[3].Updated = "UPDATE_ROLLBACK_COMPLETE", ago(40*time.Minute)
		out[3].Reason = "The following resource(s) failed to update: [LedgerApiService]."
	case "staging":
		out[3].Status, out[3].Updated = "UPDATE_IN_PROGRESS", ago(3*time.Minute)
		out[3].Reason = "User Initiated"
	case "prod":
		out = append(out, inventory.Stack{Name: "reports-prod", Status: "ROLLBACK_COMPLETE", Created: ago(30 * 24 * time.Hour),
			Reason: "The following resource(s) failed to create: [ReportsBucket]."})
	}
	return out
}

// StackOf answers like inventory.StackOf would: each product's services
// are in its own stack, except ledger-reports, which was made by hand.
func StackOf(ctx context.Context, profile string, s inventory.Service) (inventory.Stack, bool, error) {
	stacks, err := Stacks(ctx, profile)
	if err != nil {
		return inventory.Stack{}, false, err
	}
	if s.Name == "ledger-reports" {
		return inventory.Stack{}, false, nil
	}
	product := productOf(s.Name)
	for _, st := range stacks {
		if st.Name == product+"-"+envFor(profile, s.Name) {
			return st, true, nil
		}
	}
	return inventory.Stack{}, false, nil
}

// Databases answers like inventory.Databases would. Storefront and Helpdesk
// use single instances, Ledger an Aurora cluster. Dev's storefront database
// is open to the internet and staging's helpdesk one is not encrypted, the
// kind of thing to catch; prod has an old one no service uses.
func Databases(_ context.Context, profile string) (inventory.DatabaseList, error) {
	if _, ok := accounts[profile]; !ok {
		return inventory.DatabaseList{}, errors.New("demo: no databases for profile " + profile)
	}
	var out inventory.DatabaseList
	for _, env := range envsOf(profile) {
		out.Databases = append(out.Databases, databasesIn(env)...)
	}
	return out, nil
}

// databasesIn are one environment's demo databases.
func databasesIn(env string) []inventory.Database {
	class, multi := "db.t4g.medium", false
	if env == "prod" {
		class, multi = "db.r6g.large", true
	}
	ledger := inventory.Database{
		ID: "ledger-db-" + env, Cluster: true, Engine: "aurora-postgresql", Version: "16.4", Class: class,
		Status: "available", Members: []string{"ledger-db-" + env + "-1"}, MultiAZ: multi, Encrypted: true, Port: 5432,
		Hosts: []string{dbHost("ledger", env), strings.Replace(dbHost("ledger", env), ".cluster-", ".cluster-ro-", 1)},
	}
	if env == "prod" {
		ledger.Members = append(ledger.Members, "ledger-db-prod-2")
	}
	out := []inventory.Database{
		{ID: "helpdesk-db-" + env, Engine: "mysql", Version: "8.0.39", Class: class, Status: "available", MultiAZ: multi,
			Encrypted: env != "staging", StorageGB: 50, Hosts: []string{dbHost("helpdesk", env)}, Port: 3306},
		ledger,
		{ID: "storefront-db-" + env, Engine: "postgres", Version: "16.4", Class: class, Status: "available", MultiAZ: multi,
			Encrypted: true, Public: env == "dev", StorageGB: 100, Hosts: []string{dbHost("storefront", env)}, Port: 5432},
	}
	if env == "prod" {
		out = append(out, inventory.Database{ID: "reports-db-old", Engine: "postgres", Version: "12.19", Class: "db.t3.medium",
			Status: "stopped", Encrypted: true, StorageGB: 200, Hosts: []string{dbHost("reports", "old")}, Port: 5432})
	}
	return out
}

// SecretNames answers like inventory.SecretNames would: each product's
// secret, a shared parameter, and an old token no service uses. Only
// names; the demo has no values here either.
func SecretNames(_ context.Context, profile string) (inventory.SecretList, error) {
	account, ok := accounts[profile]
	if !ok {
		return inventory.SecretList{}, errors.New("demo: no secrets for profile " + profile)
	}
	var out []inventory.SecretName
	for _, env := range envsOf(profile) {
		out = append(out, secretNamesIn(env, account)...)
	}
	inventory.SortSecretNames(out)
	return inventory.SecretList{Secrets: out}, nil
}

// secretNamesIn are one environment's demo secret names.
func secretNamesIn(env, account string) []inventory.SecretName {
	now := time.Now()
	day := func(d int) time.Time { return now.Add(-time.Duration(d) * 24 * time.Hour).Truncate(24 * time.Hour) }
	var out []inventory.SecretName
	for i, product := range []string{"storefront", "helpdesk", "ledger"} {
		name := product + "/" + env
		out = append(out, inventory.SecretName{
			Store: "Secrets Manager", Name: name,
			ARN:     "arn:aws:secretsmanager:eu-west-1:" + account + ":secret:" + name + "-" + suffixFor(env),
			Changed: day(10 + 30*i), Accessed: day(0), Rotates: product == "storefront",
		})
	}
	ps := func(name, typ string, changed int) inventory.SecretName {
		return inventory.SecretName{Store: "Parameter Store", Name: name, Type: typ, Changed: day(changed),
			ARN: "arn:aws:ssm:eu-west-1:" + account + ":parameter" + name}
	}
	out = append(out,
		ps("/acme/"+env+"/feature-flags", "String", 4),
		ps("/acme/"+env+"/old-partner-token", "SecureString", 400),
	)
	return out
}
