package inventory

import "testing"

// All names here are made up.

func TestAppName(t *testing.T) {
	for _, tc := range []struct{ name, app, env string }{
		{"storefront-api", "storefront-api", ""},
		{"helpdesk-staging", "helpdesk", "staging"},
		{"helpdesk_production", "helpdesk", "production"},
		{"prod-ledger-api", "ledger-api", "prod"},
		{"staging", "", "staging"},
	} {
		if app, env := AppName(tc.name); app != tc.app || env != tc.env {
			t.Errorf("%s: %q %q", tc.name, app, env)
		}
	}
	if !SameApp("helpdesk-staging", "helpdesk-production") || !SameApp("Storefront-API", "storefront-api") ||
		SameApp("helpdesk-staging", "helpdesk-worker-staging") || SameApp("staging", "prod") {
		t.Error("SameApp")
	}
}

func TestFindApp(t *testing.T) {
	snap := Snapshot{Services: []Service{
		{Name: "helpdesk-production"}, {Name: "helpdesk-worker-dev"}, {Name: "helpdesk-dev"}, {Name: "helpdesk-staging"},
	}}
	got := FindApp(snap, "helpdesk-staging")
	if len(got) != 3 || got[0].Name != "helpdesk-dev" || got[1].Name != "helpdesk-staging" || got[2].Name != "helpdesk-production" {
		t.Errorf("got %v", got)
	}
}
