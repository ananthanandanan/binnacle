package risks

import (
	"strings"
	"testing"

	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/settings"
)

func TestFind(t *testing.T) {
	api := inventory.Service{Name: "storefront-api", Image: "123456789012.dkr.ecr.eu-west-1.amazonaws.com/storefront-api:abc",
		DBHosts: []string{"storefront-db.x.eu-west-1.rds.amazonaws.com"},
		Secrets: []settings.Ref{{Store: "Secrets Manager", Account: "999999999999", Name: "storefront/prod-Ab12Cd"}}}
	in := Input{
		Account: "123456789012", Prod: func(string, map[string]string) bool { return true },
		Services: []inventory.Service{api},
		Databases: []inventory.Database{
			{ID: "storefront-db", Public: true, Encrypted: true, MultiAZ: true, Status: "available", Hosts: []string{"storefront-db.x.eu-west-1.rds.amazonaws.com"}},
			{ID: "old-db", Encrypted: false, Status: "stopped"},
		},
		Stacks: []inventory.Stack{{Name: "ok", Status: "UPDATE_COMPLETE"}, {Name: "left", Status: "ROLLBACK_COMPLETE"}, {Name: "stuck", Status: "UPDATE_ROLLBACK_FAILED"}},
		Scans:  map[string]Scan{api.Image: {Critical: 2, High: 5}, "other": {NotScanned: true}},
	}
	got := Find(in)
	var lines []string
	for _, r := range got {
		lines = append(lines, r.Level.String()+" "+r.Kind+" "+r.What+": "+r.Text+" ["+strings.Join(r.Services, ",")+"]")
	}
	want := []string{
		"HIGH database old-db: not encrypted at rest []", // high in production
		"HIGH database storefront-db: open to the internet [storefront-api]",
		"HIGH image storefront-api:abc: 2 critical, 5 high [storefront-api]",
		"MED service storefront-api: secret from another account [storefront-api]",
		"MED stack stuck: update rollback failed []",
		"LOW database old-db: stopped []",
		"LOW stack left: failed to create []",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("Find:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	if got[3].Detail != "Reads storefront/prod from account 999999999999." || got[5].Detail == "" || got[2].Detail != "Image scan found 2 critical, 5 high." {
		t.Errorf("details: %q / %q / %q", got[3].Detail, got[5].Detail, got[2].Detail)
	}
	for _, r := range got {
		if r.Fix == "" {
			t.Errorf("%s %s has no fix", r.Kind, r.What)
		}
	}
	// Outside production an unencrypted database is medium, and a
	// single-zone one is fine.
	in.Prod = nil
	in.Databases = []inventory.Database{{ID: "dev-db", Encrypted: false, Status: "available"}}
	in.Stacks, in.Scans, in.Services = nil, nil, nil
	if got := Find(in); len(got) != 1 || got[0].Level != Medium {
		t.Errorf("dev database: %+v", got)
	}
}

func TestECRImage(t *testing.T) {
	account, region, repo, tag, digest, ok := ECRImage("123456789012.dkr.ecr.eu-west-1.amazonaws.com/team/ledger-api:abc1234")
	if !ok || account != "123456789012" || region != "eu-west-1" || repo != "team/ledger-api" || tag != "abc1234" || digest != "" {
		t.Errorf("tag: %v %s %s %s %s %s", ok, account, region, repo, tag, digest)
	}
	_, _, repo, tag, digest, ok = ECRImage("123456789012.dkr.ecr.eu-west-1.amazonaws.com/ledger-api@sha256:ff00")
	if !ok || repo != "ledger-api" || tag != "" || digest != "sha256:ff00" {
		t.Errorf("digest: %v %s %s %s", ok, repo, tag, digest)
	}
	_, _, repo, tag, _, _ = ECRImage("123456789012.dkr.ecr.eu-west-1.amazonaws.com/ledger-api")
	if repo != "ledger-api" || tag != "latest" {
		t.Errorf("no tag: %s %s", repo, tag)
	}
	for _, other := range []string{"public.ecr.aws/nginx/nginx:1", "nginx:1", "ghcr.io/acme/app:2"} {
		if _, _, _, _, _, ok := ECRImage(other); ok {
			t.Errorf("%s is not in a private ECR registry", other)
		}
	}
}
