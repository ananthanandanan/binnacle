package inventory

import (
	"slices"
	"strings"
	"testing"

	"github.com/ananthanandanan/binnacle/internal/settings"
)

func TestLink(t *testing.T) {
	var s Service
	list := []settings.Setting{
		settings.FromPlain("app", "DATABASE_URL", "postgres://app:made-up@Ledger-DB.cluster-cx1a2b3c4d5e.eu-west-1.rds.amazonaws.com:5432/ledger"),
		settings.FromSecret("app", "API_KEY", "arn:aws:secretsmanager:eu-west-1:123456789012:secret:ledger/dev-AbC123:API_KEY::"),
	}
	s.Link(list, []string{
		"postgres://app:made-up@Ledger-DB.cluster-cx1a2b3c4d5e.eu-west-1.rds.amazonaws.com:5432/ledger",
		"reports-db.cx1a2b3c4d5e.eu-west-1.rds.amazonaws.com",
		"not a host",
	})
	if !slices.Equal(s.DBHosts, []string{"ledger-db.cluster-cx1a2b3c4d5e.eu-west-1.rds.amazonaws.com", "reports-db.cx1a2b3c4d5e.eu-west-1.rds.amazonaws.com"}) {
		t.Errorf("DBHosts = %v", s.DBHosts)
	}
	if len(s.Secrets) != 1 || s.Secrets[0].Name != "ledger/dev-AbC123" {
		t.Errorf("Secrets = %v", s.Secrets)
	}
	for _, h := range s.DBHosts {
		if strings.Contains(h, "made-up") {
			t.Error("a password was kept with the address")
		}
	}
}

func TestDatabaseUses(t *testing.T) {
	cluster := Database{ID: "ledger-db", Cluster: true, Hosts: []string{"ledger-db.cluster-cx1a2b3c4d5e.eu-west-1.rds.amazonaws.com"}}
	s := Service{DBHosts: []string{"ledger-db.cluster-ro-cx1a2b3c4d5e.eu-west-1.rds.amazonaws.com"}}
	if !cluster.Uses(s) {
		t.Error("the reader address should count for the cluster")
	}
	if (Database{ID: "other-db"}).Uses(s) {
		t.Error("another database should not match")
	}
	if got := DatabaseName("storefront-db.cx1.eu-west-1.rds.amazonaws.com"); got != "storefront-db" {
		t.Errorf("DatabaseName = %q", got)
	}
}

func TestSecretRef(t *testing.T) {
	sm := SecretName{Store: "Secrets Manager", Name: "ledger/dev", ARN: "arn:aws:secretsmanager:eu-west-1:123456789012:secret:ledger/dev-AbC123"}
	full := settings.ParseRef("arn:aws:secretsmanager:eu-west-1:123456789012:secret:ledger/dev-AbC123:API_KEY::")
	other := settings.ParseRef("arn:aws:secretsmanager:eu-west-1:210987654321:secret:ledger/dev-AbC123")
	if !SecretRef(full, sm) || SecretRef(other, sm) {
		t.Error("a full ARN should match, another account should not")
	}
	ps := SecretName{Store: "Parameter Store", Name: "/acme/dev/token"}
	for _, ref := range []string{"/acme/dev/token", "arn:aws:ssm:eu-west-1:123456789012:parameter/acme/dev/token"} {
		if !SecretRef(settings.ParseRef(ref), ps) {
			t.Errorf("%s should match %s", ref, ps.Name)
		}
	}
	plain := SecretName{Store: "Parameter Store", Name: "token"}
	if !SecretRef(settings.ParseRef("arn:aws:ssm:eu-west-1:123456789012:parameter/token"), plain) {
		t.Error("a parameter without a slash should match its ARN")
	}
	if !sm.Uses(Service{Secrets: []settings.Ref{full}}) {
		t.Error("Uses should find the secret")
	}
}

func TestStackHealth(t *testing.T) {
	for status, want := range map[string]Health{
		"CREATE_COMPLETE": HealthOK, "UPDATE_COMPLETE": HealthOK, "UPDATE_IN_PROGRESS": HealthWorking,
		"UPDATE_ROLLBACK_COMPLETE": HealthWarn, "ROLLBACK_COMPLETE": HealthBad, "UPDATE_ROLLBACK_FAILED": HealthBad,
		"UPDATE_ROLLBACK_IN_PROGRESS": HealthWorking, "DELETE_FAILED": HealthBad,
	} {
		if got := StackHealth(status); got != want {
			t.Errorf("StackHealth(%s) = %v, want %v", status, got, want)
		}
	}
	list := []Stack{{Name: "b"}, {Name: "a", Status: "UPDATE_ROLLBACK_FAILED"}, {Name: "c", Status: "UPDATE_IN_PROGRESS"}}
	SortStacks(list)
	if list[0].Name != "a" || list[1].Name != "c" {
		t.Errorf("worst first: %v", list)
	}
}
