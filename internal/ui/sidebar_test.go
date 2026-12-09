package ui

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/demo"
	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// fitsIn checks a view fits w columns and 24 lines.
func fitsIn(t *testing.T, name, view string, w int) {
	t.Helper()
	if h := lipgloss.Height(view); h > 24 {
		t.Errorf("%s is %d lines, taller than 24:\n%s", name, h, view)
	}
	for _, l := range strings.Split(view, "\n") {
		if lw := lipgloss.Width(l); lw > w {
			t.Errorf("%s has a line %d wide, over %d: %q", name, lw, w, ansi.Strip(l))
		}
	}
}

func TestProductStrip(t *testing.T) {
	a := openNamed(t, demoHomeOf(t, "acme-main"), "storefront-staging-api")
	view := ansi.Strip(a.View().Content)
	if !strings.Contains(view, "storefront · STAGING ›[api] web db · PRODUCTION api web db  [ ] move") {
		t.Errorf("the product line should show at 80 columns:\n%s", view)
	}
	checkFits(t, "Service with the strip", a.View().Content)

	// The right side follows ]: a service opens at once, a database shows
	// its details; it goes round.
	for _, step := range []struct{ open, mark string }{
		{"storefront-staging-web", "›[web]"},
		{"storefront-staging-web", "›db"}, // a database: the service stays open
		{"storefront-prod-api", "›[api]"},
		{"storefront-prod-web", "›[web]"},
		{"storefront-prod-web", "›db"},
		{"storefront-staging-api", "›[api]"},
	} {
		a, _ = press(t, a, runes("]"))
		view := ansi.Strip(a.View().Content)
		if !strings.Contains(view, step.mark) || a.svc.target.Name != step.open {
			t.Fatalf("] should show %s with %s open (open: %s):\n%s", step.mark, step.open, a.svc.target.Name, view)
		}
	}
	// [ goes back.
	a, _ = press(t, a, runes("["))
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "PRODUCTION api web ›db") {
		t.Errorf("[ should go back to production's database:\n%s", view)
	}

	// One environment per profile: the line shows that one.
	b := demoService(t, "acme-staging", "storefront-api")
	if view := ansi.Strip(b.View().Content); !strings.Contains(view, "storefront · STAGING ›[api] web db") {
		t.Errorf("acme-staging's line:\n%s", view)
	}
}

func TestNoStripAlone(t *testing.T) {
	// reports is its product's only service; the line shows its
	// databases too, so ] can move there.
	a := openNamed(t, demoHomeOf(t, "acme-main"), "reports")
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "reports · PRODUCTION db · NO ENVIRONMENT ›[reports] db  [ ] move") {
		t.Errorf("the line should show the databases:\n%s", view)
	}
	a, _ = press(t, a, runes("]"))
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "[reports] ›db") || !strings.Contains(view, "reports-db-old") {
		t.Errorf("] should move to the database and show it:\n%s", view)
	}
}

func TestPreviewDatabase(t *testing.T) {
	a := openNamed(t, demoHomeOf(t, "acme-main"), "storefront-staging-web")
	a, _ = press(t, a, runes("]"))
	view := ansi.Strip(a.View().Content)
	for _, want := range []string{"storefront-db-staging  STAGING", "RDS database · instance", "Engine", "Multi-AZ", "Used by", "storefront-staging-api"} {
		if !strings.Contains(view, want) {
			t.Errorf("the database's details should show %q:\n%s", want, view)
		}
	}
	checkFits(t, "database preview", a.View().Content)
	// Keys for the service wait until esc.
	a, _ = press(t, a, runes("l"))
	if a.screen != screenService || !strings.Contains(ansi.Strip(a.View().Content), "esc goes back to it from db") {
		t.Errorf("l should say esc first:\n%s", a.View().Content)
	}
	a, _ = press(t, a, esc)
	if view := ansi.Strip(a.View().Content); a.screen != screenService || !strings.Contains(view, "Secret keys") {
		t.Errorf("esc should show the service again:\n%s", view)
	}
}

func TestOpenFromColumn(t *testing.T) {
	a := openNamed(t, demoHomeOf(t, "acme-main"), "storefront-staging-web")
	// The database: enter opens :databases with it picked; esc comes back.
	a, _ = press(t, a, runes("]"), enter)
	if a.screen != screenResources || a.res.kind != resDatabases {
		t.Fatalf("enter on db should open :databases: screen %v", a.screen)
	}
	if rows := a.res.visible(); a.res.nameOf(rows[a.res.cursor]) != "storefront-db-staging" {
		t.Errorf("storefront-db-staging should be picked, got %s", a.res.nameOf(rows[a.res.cursor]))
	}
	a, _ = press(t, a, esc)
	if a.screen != screenService || a.svc.target.Name != "storefront-staging-web" {
		t.Fatalf("esc should come back to the service: screen %v, %s", a.screen, a.svc.target.Name)
	}

	// Wide: stacks and secrets are rows too, and show on the right.
	m, _ := a.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	a = m.(App)
	a, _ = press(t, a, esc) // from the database row back to the service
	for range 10 {
		if it, ok := a.previewing(); ok && it.order == 2 {
			break
		}
		a, _ = press(t, a, runes("]"))
	}
	view := ansi.Strip(a.View().Content)
	for _, want := range []string{"storefront-staging  STAGING", "CloudFormation stack", "Status", "update complete"} {
		if !strings.Contains(view, want) {
			t.Errorf("the stack's details should show %q:\n%s", want, view)
		}
	}
	fitsIn(t, "stack preview", a.View().Content, 120)
	a, _ = press(t, a, enter)
	if a.screen != screenResources || a.res.kind != resStacks {
		t.Fatalf("enter on a stack should open :stacks: screen %v", a.screen)
	}
	if rows := a.res.visible(); a.res.nameOf(rows[a.res.cursor]) != "storefront-staging" {
		t.Errorf("storefront-staging should be picked, got %s", a.res.nameOf(rows[a.res.cursor]))
	}
	a, _ = press(t, a, esc)

	// Secrets: names and keys on the right, production's marked.
	a, _ = press(t, a, runes("]"))
	view = ansi.Strip(a.View().Content)
	for _, want := range []string{"Secrets read by storefront  STAGING", "No value is read.", "storefront/prod", "production's secret", "keys MAPS_API_KEY"} {
		if !strings.Contains(view, want) {
			t.Errorf("the secrets' details should show %q:\n%s", want, view)
		}
	}
	fitsIn(t, "secrets preview", a.View().Content, 120)
	a, _ = press(t, a, enter)
	view = ansi.Strip(a.View().Content)
	if a.screen != screenResources || a.res.kind != resSecrets || !strings.Contains(view, "read by storefront in staging") {
		t.Fatalf("enter on secrets should open :secrets for staging's storefront:\n%s", view)
	}
	var names []string
	for _, i := range a.res.visible() {
		names = append(names, a.res.secrets[i].Name)
	}
	if all := strings.Join(names, " "); len(names) != 2 || !strings.Contains(all, "storefront/staging") || !strings.Contains(all, "storefront/prod") {
		t.Errorf("want the two secrets staging's storefront reads, got %v", names)
	}
	a, _ = press(t, a, esc)
	if a.screen != screenService {
		t.Errorf("esc should come back to the service: %v", a.screen)
	}
}

func TestProductColumn(t *testing.T) {
	a := openNamed(t, demoHomeOf(t, "acme-main"), "storefront-staging-api")
	m, _ := a.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	a = m.(App)
	view := ansi.Strip(a.View().Content)
	for _, want := range []string{"/ storefront", "STAGING", "›● api                 ecs │", "PRODUCTION", "[ ] move"} {
		if !strings.Contains(view, want) {
			t.Errorf("the column should show %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "[ ] switch") {
		t.Error("a wide screen has the column, not the strip")
	}
	fitsIn(t, "Service with the column", a.View().Content, 120)
}

func TestProductColumnRows(t *testing.T) {
	// The column adds stacks (with their health) and how many secrets
	// each environment's services read; the strip leaves them out.
	a := openNamed(t, demoHomeOf(t, "acme-main"), "ledger-web")
	m, _ := a.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	a = m.(App)
	view := ansi.Strip(a.View().Content)
	for _, want := range []string{"/ ledger", "● ledger            stack", "● database          stack", "secrets               1", "›● web          app runner"} {
		if !strings.Contains(view, want) {
			t.Errorf("the column should show %q:\n%s", want, view)
		}
	}
	fitsIn(t, "column with stacks", a.View().Content, 120)
}

func TestSideReadOnce(t *testing.T) {
	// The databases and stacks are read once per profile and region, when
	// Home loads, not each time a service opens; r on a service reads them
	// again.
	a := demoHomeOf(t, "acme-main")
	if a.side.key == "" || len(a.side.dbs) == 0 {
		t.Fatalf("Home should have read the databases: %+v", a.side.key)
	}
	n := 0
	a.rf.dbs = func(ctx context.Context, profile string) (inventory.DatabaseList, error) {
		n++
		return demo.Databases(ctx, profile)
	}
	a = openNamed(t, a, "storefront-staging-api")
	a, _ = press(t, a, runes("]"), runes("[")) // opens web, then api again
	if n != 0 || a.svc.target.Name != "storefront-staging-api" {
		t.Errorf("read the databases %d times, want 0", n)
	}
	a, _ = press(t, a, runes("r"))
	if n != 1 {
		t.Errorf("r should read again: %d", n)
	}
}

func TestDatabaseLinkedBySettings(t *testing.T) {
	// A database named only "staging" belongs to the product whose
	// service names it in its settings, in that service's environment.
	// Set after opening: reading the service would put back its own.
	a := openNamed(t, demoHomeOf(t, "acme-main"), "helpdesk-api-staging")
	services := slices.Clone(a.home.snap.Services)
	for i := range services {
		if services[i].Name == "helpdesk-api-staging" {
			services[i].DBHosts = append(services[i].DBHosts, "staging.cx1a2b3c4d5e.eu-west-1.rds.amazonaws.com")
		}
	}
	a.home.snap.Services = services
	view := ansi.Strip(a.View().Content)
	if !strings.Contains(view, "STAGING ›[api] db db") {
		t.Errorf("staging's own database and the one its settings name should both show:\n%s", view)
	}
	rows, _ := a.sideRows()
	found := false
	for _, r := range rows {
		if r.name == "staging" && r.env.Name == "staging" && r.label == "db" {
			found = true
		}
	}
	if !found {
		t.Errorf("want a db row named staging in staging: %+v", rows)
	}
}
