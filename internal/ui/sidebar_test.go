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
	// reports is its product's only service; the line shows db? (it reads
	// a database address from a secret nothing links), so ] can move
	// there. The database only named like it is named in db?'s details.
	a := openNamed(t, demoHomeOf(t, "acme-main"), "reports")
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "reports · NO ENVIRONMENT ›[reports] db?  [ ] move") {
		t.Errorf("the line should show db?:\n%s", view)
	}
	a, _ = press(t, a, runes("]"))
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "[reports] ›db?") || !strings.Contains(view, "reports-db-old") {
		t.Errorf("] should move to db? and name the database:\n%s", view)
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
		if it, ok := a.previewing(); ok && it.order == rowStack {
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
	if !a.res.asking {
		t.Fatalf("enter on secrets should ask before the billed list")
	}
	a, _ = press(t, a, runes("y"))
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

func TestProductParts(t *testing.T) {
	a := demoHomeOf(t, "acme-main")
	// The grid shows them from Home: storefront's login only its stack
	// ties to storefront; CDK's bucket belongs to no product.
	if g := a.gridOf(); len(g.cells["storefront"][g.envs[0]].parts) != 2 {
		t.Errorf("storefront in %s should have a login and files: %+v", g.envs[0].Name, g.cells["storefront"][g.envs[0]].parts)
	}
	if view := flat(a.View().Content); !strings.Contains(view, "● db +3") {
		t.Errorf("at 80 columns, helpdesk's cell should count its parts:\n%s", a.View().Content)
	}
	m, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 24})
	if view := flat(m.(App).View().Content); !strings.Contains(view, "● db files login site") {
		t.Errorf("wide, helpdesk's cell should name its parts:\n%s", m.(App).View().Content)
	}

	a = openNamed(t, a, "storefront-staging-web")
	m, _ = a.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	a = m.(App)
	_, gs, _ := a.productParts()
	var got []string
	for _, it := range gs[0].items {
		if it.order == rowPart {
			got = append(got, it.label+"/"+it.kind+"/"+it.via)
		}
	}
	if want := "acme-images/S3/storefront-staging login/Cognito/storefront-staging"; strings.Join(got, " ") != want {
		t.Errorf("storefront's staging parts = %q, want %q", strings.Join(got, " "), want)
	}
	for range 10 {
		if it, ok := a.previewing(); ok && it.order == rowPart && it.kind == "Cognito" {
			break
		}
		a, _ = press(t, a, runes("]"))
	}
	view := ansi.Strip(a.View().Content)
	for _, want := range []string{"Cognito user pool", "Pool ID", "Made by the stack storefront-staging", "[ ] move · esc back"} {
		if !strings.Contains(view, want) {
			t.Errorf("the login's details should show %q:\n%s", want, view)
		}
	}
	fitsIn(t, "login preview", a.View().Content, 120)
	if a, _ = press(t, a, enter); a.screen != screenService || !strings.Contains(a.svc.note, "no list of their own") {
		t.Errorf("enter on a login should say it has no list: %v %q", a.screen, a.svc.note)
	}

	// Helpdesk's website: one Amplify app, its branches in each environment.
	a = openNamed(t, demoHomeOf(t, "acme-main"), "helpdesk-api-production")
	_, gs, _ = a.productParts()
	sites := map[string]string{}
	for _, g := range gs {
		for _, it := range g.items {
			if it.order == rowPart && it.kind == "Amplify" {
				sites[g.env.Name] = it.part.Branch
			}
		}
	}
	if sites["staging"] != "staging" || sites["production"] != "main" {
		t.Errorf("helpdesk-portal's branches by environment = %v", sites)
	}
}

func TestDatabaseLinkedByStacks(t *testing.T) {
	// Helpdesk reads its database's address from a secret; its stack made
	// both, so the database still shows, used by the "same stack".
	a := openNamed(t, demoHomeOf(t, "acme-main"), "helpdesk-api-staging")
	a, _ = press(t, a, runes("]"))
	if it, ok := a.previewing(); !ok || it.name != "helpdesk-db-staging" {
		t.Fatalf("] should preview helpdesk-db-staging, got %+v", it)
	}
	if view := flat(a.View().Content); !strings.Contains(view, "helpdesk-api-staging · same stack helpdesk-staging") {
		t.Errorf("Used by should say the same stack:\n%s", a.View().Content)
	}

	// Ledger's website reads a secret that ledger-staging-base made, and
	// that stack imports the address the database's stack exports.
	a = openNamed(t, demoHomeOf(t, "acme-main"), "ledger-web-staging")
	_, gs, _ := a.productParts()
	found := false
	for _, it := range gs[0].items {
		found = found || it.name == "ledger-db-staging"
	}
	if !found {
		t.Fatalf("ledger's staging column should hold ledger-db-staging: %+v", gs[0].items)
	}
	d, _ := a.findDB("ledger-db-staging")
	links := a.wiring().Users(d, a.home.snap.Services)
	if len(links) != 1 || links[0].Text() != "secret ledger/staging, made by stack ledger-staging-base, which imports ledger-staging-db-endpoint" {
		t.Errorf("ledger-db-staging's users = %+v", links)
	}
}

func TestDatabaseGap(t *testing.T) {
	// reports reads its database's address from a secret that nothing
	// links to a database: db? says so, and why.
	a := openNamed(t, demoHomeOf(t, "acme-main"), "reports")
	m, _ := a.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	a = m.(App)
	for range 4 {
		if it, ok := a.previewing(); ok && it.gap {
			break
		}
		a, _ = press(t, a, runes("]"))
	}
	view := ansi.Strip(a.View().Content)
	for _, want := range []string{"Database not found", "reports · DATABASE_URL from reports/prod", "does not read secret values", "[ ] move · esc back"} {
		if !strings.Contains(view, want) {
			t.Errorf("db? should show %q:\n%s", want, view)
		}
	}
	fitsIn(t, "db? preview", a.View().Content, 120)
	if a, _ = press(t, a, enter); a.screen != screenService || !strings.Contains(a.svc.note, "No database is linked") {
		t.Errorf("enter on db? should explain, not open a list: %v %q", a.screen, a.svc.note)
	}
	// The grid says it too.
	g := demoHomeOf(t, "acme-main")
	if c := g.gridOf().cells["reports"]; c == nil {
		t.Fatal("reports should be on the grid")
	} else {
		gap := false
		for _, cell := range c {
			gap = gap || cell.gap
		}
		if !gap {
			t.Error("reports' grid cell should say db?")
		}
	}
}

// A product whose service reads its database's address from a secret
// nothing links shows db?, not also a db row for a database only named
// like it: that one is named in db?'s details instead, as maybe the one.
func TestDBGapNamesUnlinkedDatabase(t *testing.T) {
	a := openNamed(t, demoHomeOf(t, "acme-main"), "reports")
	m, _ := a.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	a = m.(App)
	rows, _ := a.sideRows()
	var gap *sideItem
	for i, r := range rows {
		if r.order == rowDB && !r.gap {
			t.Errorf("reports should show no db row next to db?, has %q", r.name)
		}
		if r.gap {
			gap = &rows[i]
		}
	}
	if gap == nil {
		t.Fatal("reports should have a db? row")
	}
	view := ansi.Strip(strings.Join(a.gapLines(*gap, "", 60), "\n"))
	if !strings.Contains(view, "Named like this product, but nothing links it:") || !strings.Contains(view, "reports-db-old") {
		t.Errorf("db?'s details should name reports-db-old:\n%s", view)
	}
}
