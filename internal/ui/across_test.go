package ui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/groups"
	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/settings"
)

// All data here is the demo's made-up data.

// spreadRow is the letters of the row named name, like "A B B".
func spreadRow(t *testing.T, a App, name string) string {
	t.Helper()
	for _, r := range a.across.rows {
		if r.Name == name {
			var cells []string
			for c := range r.Cells {
				cells = append(cells, ansi.Strip(a.spreadCell(r, c)))
			}
			return strings.Join(cells, " ")
		}
	}
	t.Fatalf("no row %s", name)
	return ""
}

func TestAcrossFlow(t *testing.T) {
	a := demoService(t, "acme-staging", "ledger-api")
	a, _ = press(t, a, runes("e"))
	view := ansi.Strip(a.View().Content)
	if a.screen != screenAcross || a.across.loading {
		t.Fatalf("e should open the view:\n%s", view)
	}
	var labels []string
	for _, c := range a.across.cols {
		labels = append(labels, c.label)
	}
	if strings.Join(labels, " ") != "acme-dev acme-staging acme-prod" {
		t.Errorf("columns %v", labels)
	}
	for _, want := range []string{"ledger-api in every environment", "3 services", "could not read acme-sandbox",
		"NAME", "acme-dev", "acme-prod"} {
		if !strings.Contains(view, want) {
			t.Errorf("want %q in:\n%s", want, view)
		}
	}
	checkFits(t, "every environment", a.View().Content)
	if got := spreadRow(t, a, "LOG_LEVEL"); got != "A B B" {
		t.Errorf("LOG_LEVEL: %s", got)
	}
	if got := spreadRow(t, a, "DB_PASSWORD"); got != "secret secret secret" {
		t.Errorf("unread secrets: %s", got)
	}

	a, _ = press(t, a, runes("v"))
	if a.across.asking == nil || !strings.Contains(ansi.Strip(a.View().Content), "1 in acme-dev, 1 in acme-staging, 1 in acme-prod") {
		t.Fatalf("v should ask:\n%s", ansi.Strip(a.View().Content))
	}
	a, _ = press(t, a, runes("y"))
	if got := spreadRow(t, a, "NEW_FEATURE_KEY"); got != "– ✘ key –" {
		t.Errorf("NEW_FEATURE_KEY: %s", got)
	}
	if got := spreadRow(t, a, "DB_PASSWORD"); got != "A B C" {
		t.Errorf("DB_PASSWORD: %s", got)
	}
	if a.across.shownRows()[0].Name != "NEW_FEATURE_KEY" {
		t.Errorf("a missing key comes first, not %s", a.across.shownRows()[0].Name)
	}
	view = ansi.Strip(a.View().Content)
	for _, want := range []string{"1 key missing", "acme-staging  ✘ key   secret ledger/staging → NEW_FEATURE_KEY · key", "missing → no new task will start"} {
		if !strings.Contains(view, want) {
			t.Errorf("want %q in:\n%s", want, view)
		}
	}
	checkFits(t, "every environment read", a.View().Content)

	// h shows the rows that are the same everywhere.
	n := len(a.across.shownRows())
	a, _ = press(t, a, runes("h"))
	if len(a.across.shownRows()) <= n {
		t.Error("h should show more rows")
	}
	a, _ = press(t, a, runes("?"))
	if !strings.Contains(a.View().Content, "Keys on the every-environment view") {
		t.Errorf("help:\n%s", a.View().Content)
	}
	a, _ = press(t, a, esc, esc)
	if a.screen != screenService {
		t.Errorf("esc: screen %v", a.screen)
	}
}

// TestAcrossNeverShowsSecrets looks at every row after reading: no value
// may reach the screen.
func TestAcrossNeverShowsSecrets(t *testing.T) {
	a := demoService(t, "acme-staging", "storefront-api")
	a, _ = press(t, a, runes("e"), runes("v"), runes("y"), runes("h"))
	var view strings.Builder
	for range a.across.rows {
		view.WriteString(ansi.Strip(a.View().Content))
		a, _ = press(t, a, down)
	}
	for _, secret := range []string{"maps-made-up", "shared-", "-db-made-up", "whsec", "made-up-pass", "stagingkey"} {
		if strings.Contains(view.String(), secret) {
			t.Errorf("the screen shows %q", secret)
		}
	}
}

func TestAcrossColumns(t *testing.T) {
	// Names with the environment in them: one profile, two columns.
	cols := []acrossCol{
		{profile: "acme", service: inventory.Service{Name: "helpdesk-staging"}, env: groups.Env{Name: "staging"}, envFrom: "name"},
		{profile: "acme", service: inventory.Service{Name: "helpdesk-production"}, env: groups.Env{Name: "production"}, envFrom: "name"},
		{profile: "acme-dev", service: inventory.Service{Name: "helpdesk"}, env: groups.Env{Name: "dev"}, envFrom: "profile"},
	}
	labelColumns(cols)
	if cols[0].label != "staging" || cols[1].label != "production" || cols[2].label != "acme-dev" {
		t.Errorf("labels %q %q %q", cols[0].label, cols[1].label, cols[2].label)
	}

	// More columns than fit: ← → move.
	a := demoService(t, "acme-staging", "ledger-api")
	a, _ = press(t, a, runes("e"))
	m, _ := a.Update(tea.WindowSizeMsg{Width: 40, Height: 24})
	a = m.(App)
	view := ansi.Strip(a.View().Content)
	if !strings.Contains(view, "columns 1–1 of 3") {
		t.Errorf("want a column count:\n%s", view)
	}
	a, _ = press(t, a, tea.KeyPressMsg{Code: tea.KeyRight})
	if a.across.first != 1 {
		t.Errorf("→: first %d", a.across.first)
	}
}

func TestAcrossDetailFollowsColumns(t *testing.T) {
	// With more columns than the detail shows (6), ← → move the detail
	// with the table: the later columns must be reachable there too.
	var a App
	for i := range 9 {
		a.across.cols = append(a.across.cols, acrossCol{label: fmt.Sprintf("env%d", i+1)})
	}
	r := settings.Spread{Name: "APP_ENV", Cells: make([]*settings.Setting, 9), Groups: make([]int, 9)}
	for i := range r.Groups {
		r.Groups[i] = settings.NotSet
	}
	detail := func() string { return ansi.Strip(strings.Join(a.spreadDetail(r, 80), "\n")) }

	if d := detail(); !strings.Contains(d, "env1") || strings.Contains(d, "env7") || !strings.Contains(d, "…and 3 more columns") {
		t.Errorf("first: env1 to env6, then a note:\n%s", d)
	}
	a.across.first = 3
	if d := detail(); !strings.Contains(d, "…3 columns before") || !strings.Contains(d, "env9") || strings.Contains(d, "env3 ") || strings.Contains(d, "more columns") {
		t.Errorf("after → → →: env4 to env9:\n%s", d)
	}
	a.across.first = 8 // past what fits: the last six
	if d := detail(); !strings.Contains(d, "env4") || !strings.Contains(d, "env9") {
		t.Errorf("at the end: the last six:\n%s", d)
	}
}

// e and Logs t find the app the way Home sorts services, so a team's own
// environment word from the config file counts: storefront-live-api is
// the same app as storefront-staging-api once "live" is an environment.
func TestAcrossUsesConfigWords(t *testing.T) {
	cfg := groups.Config{Environments: []groups.EnvRule{{Name: "staging"}, {Name: "live", Production: true}}}
	snap := inventory.Snapshot{Services: []inventory.Service{
		{Name: "storefront-live-api"}, {Name: "storefront-staging-api"}, {Name: "storefront-live-web"},
	}}
	list := func(context.Context, string) (inventory.Snapshot, error) { return snap, nil }
	describe := func(context.Context, string, inventory.Service) (inventory.Detail, error) {
		return inventory.Detail{}, nil
	}
	key := appKey{name: "storefront-live-api", product: "storefront", part: "api", cfg: cfg}
	cols, _, _ := findEverywhere(context.Background(), []string{"acme-main"}, key, list, describe)
	var got []string
	for _, c := range cols {
		got = append(got, c.service.Name+"="+c.label)
	}
	if want := "storefront-staging-api=staging storefront-live-api=live"; strings.Join(got, " ") != want {
		t.Errorf("columns %q, want %q", strings.Join(got, " "), want)
	}
}
