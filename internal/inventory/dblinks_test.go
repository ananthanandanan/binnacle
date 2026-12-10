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
