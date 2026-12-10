package inventory

import (
	"testing"

	"github.com/ananthanandanan/binnacle/internal/settings"
)

func TestWiringUses(t *testing.T) {
	const arn = "arn:aws:ecs:eu-west-1:123456789012:service/acme-dev/ledger-api"
	db := Database{ID: "ledger-db-dev", Hosts: []string{"ledger-db-dev.cluster-x1.eu-west-1.rds.amazonaws.com"},
		Members:   []string{"ledger-db-dev-1"},
		SecretARN: "arn:aws:secretsmanager:eu-west-1:123456789012:secret:rds!cluster-1a2b-AbCdEf"}
	svc := Service{Name: "ledger-api", ARN: arn}

	cases := []struct {
		name string
		svc  Service
		w    Wiring
		want string // Link.Text, or "" for no link
	}{
		{"nothing links them", svc, Wiring{}, ""},
		{"a plain setting holds the address", Service{Name: "ledger-api", ARN: arn, DBHosts: db.Hosts}, Wiring{}, "settings"},
		{"a setting reads its RDS secret", Service{Name: "ledger-api", ARN: arn, Secrets: []settings.Ref{
			{Store: "Secrets Manager", Name: "rds!cluster-1a2b", Key: "host", ID: "arn:aws:secretsmanager:eu-west-1:123456789012:secret:rds!cluster-1a2b"}}},
			Wiring{}, "its secret"},
		{"one stack made both", svc, Wiring{Made: map[string][]StackPart{"ledger-dev": {
			{Kind: PartService, ID: arn}, {Kind: PartDB, ID: "ledger-db-dev-1"}}}}, "same stack ledger-dev"},
		{"the old ARN form still matches", svc, Wiring{Made: map[string][]StackPart{"ledger-dev": {
			{Kind: PartService, ID: "arn:aws:ecs:eu-west-1:123456789012:service/ledger-api"}, {Kind: PartDB, ID: "ledger-db-dev"}}}}, "same stack ledger-dev"},
		{"another stack made the database only", svc, Wiring{Made: map[string][]StackPart{
			"ledger-dev": {{Kind: PartService, ID: arn}}, "ledger-dev-database": {{Kind: PartDB, ID: "ledger-db-dev"}}}}, ""},
		{"an export of its address is imported by the service's stack", svc, Wiring{
			Made:    map[string][]StackPart{"ledger-dev": {{Kind: PartService, ID: arn}}},
			Exports: []Export{{Name: "ledger-dev-db-host", Value: db.Hosts[0], Stack: "ledger-dev-database"}},
			Imports: map[string][]string{"ledger-dev-db-host": {"ledger-dev"}}}, "stack export ledger-dev-db-host"},
		{"an export of its secret, without the suffix", svc, Wiring{
			Made:    map[string][]StackPart{"ledger-dev": {{Kind: PartService, ID: arn}}},
			Exports: []Export{{Name: "ledger-dev-db-secret", Value: "arn:aws:secretsmanager:eu-west-1:123456789012:secret:rds!cluster-1a2b"}},
			Imports: map[string][]string{"ledger-dev-db-secret": {"ledger-dev"}}}, "stack export ledger-dev-db-secret"},
		{"an export of something else (a VPC) links nothing", svc, Wiring{
			Made:    map[string][]StackPart{"ledger-dev": {{Kind: PartService, ID: arn}}},
			Exports: []Export{{Name: "network-dev-vpc", Value: "vpc-0abc"}},
			Imports: map[string][]string{"network-dev-vpc": {"ledger-dev"}}}, ""},
	}
	for _, c := range cases {
		l, ok := c.w.Uses(db, c.svc)
		got := ""
		if ok {
			got = l.Text()
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestStackName(t *testing.T) {
	for in, want := range map[string]string{
		"arn:aws:cloudformation:eu-west-1:123456789012:stack/ledger-dev/1a2b-3c4d": "ledger-dev",
		"ledger-dev": "ledger-dev",
	} {
		if got := StackName(in); got != want {
			t.Errorf("StackName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWiringViaSecretStack(t *testing.T) {
	// A layered setup: a shared stack makes the database and exports its
	// address; the product's base stack makes a secret and imports the
	// address; another stack runs the service, which reads that secret.
	const svcARN = "arn:aws:ecs:eu-west-1:123456789012:service/acme/ledger-api"
	const secretARN = "arn:aws:secretsmanager:eu-west-1:123456789012:secret:ledger/db-AbCdEf"
	db := Database{ID: "shared-db", Hosts: []string{"shared-db.cx1.eu-west-1.rds.amazonaws.com"}}
	svc := Service{Name: "ledger-api", ARN: svcARN, Secrets: []settings.Ref{
		{Store: "Secrets Manager", Name: "ledger/db", Key: "host", ID: "arn:aws:secretsmanager:eu-west-1:123456789012:secret:ledger/db"}}}
	w := Wiring{
		Made: map[string][]StackPart{
			"ledger-base":    {{Kind: PartSecret, ID: secretARN}},
			"ledger-service": {{Kind: PartService, ID: svcARN}},
		},
		Exports: []Export{{Name: "shared-db-host", Value: db.Hosts[0], Stack: "shared"}},
		Imports: map[string][]string{"shared-db-host": {"ledger-base"}},
	}
	l, ok := w.Uses(db, svc)
	if want := "secret ledger/db, made by stack ledger-base, which imports shared-db-host"; !ok || l.Text() != want {
		t.Errorf("got %q (%v), want %q", l.Text(), ok, want)
	}
	// The stack made a different secret: no link.
	w.Made["ledger-base"] = []StackPart{{Kind: PartSecret, ID: "arn:aws:secretsmanager:eu-west-1:123456789012:secret:other-XyZ123"}}
	if _, ok := w.Uses(db, svc); ok {
		t.Error("a secret the service does not read links nothing")
	}
	// The stack made the secret but imports nothing about the database.
	w.Made["ledger-base"] = []StackPart{{Kind: PartSecret, ID: secretARN}}
	w.Imports = map[string][]string{"shared-db-host": {"someone-else"}}
	if _, ok := w.Uses(db, svc); ok {
		t.Error("a stack that does not import the database links nothing")
	}
}

func TestDBAddressSetting(t *testing.T) {
	for _, c := range []struct {
		name, key string
		want      bool
	}{
		{"DATABASE_URL", "", true},
		{"DB_HOST", "", true},
		{"PGHOST", "", true},
		{"POSTGRES_CONNECTION", "", true},
		{"DB_CONFIG", "host", true},
		{"DB_PASSWORD", "password", false},
		{"DB_PASSWORD", "", false},
		{"REDIS_URL", "", false},
		{"API_HOST", "", false},
		{"SETTINGS", "host", false},
	} {
		if got := DBAddressSetting(c.name, c.key); got != c.want {
			t.Errorf("DBAddressSetting(%q, %q) = %v, want %v", c.name, c.key, got, c.want)
		}
	}
}
