package ui

import (
	"context"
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

	// ] moves the highlight through every row the line shows, databases
	// included, without opening anything; it goes round.
	for _, want := range []string{"›web", "›db", "›api", "›web", "›db", "›[api]"} {
		a, _ = press(t, a, runes("]"))
		view := ansi.Strip(a.View().Content)
		if !strings.Contains(view, want) || a.svc.target.Name != "storefront-staging-api" {
			t.Fatalf("] should move to %s and open nothing (open: %s):\n%s", want, a.svc.target.Name, view)
		}
	}
	// enter opens the highlighted service.
	a, _ = press(t, a, runes("["), runes("["), runes("["))
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "PRODUCTION ›api") || !strings.Contains(view, "enter open") {
		t.Fatalf("the highlight should be on production's api:\n%s", view)
	}
	a, _ = press(t, a, enter)
	if a.screen != screenService || a.svc.target.Name != "storefront-prod-api" {
		t.Fatalf("enter should open storefront-prod-api: %s", a.svc.target.Name)
	}
	// enter on the open service says so.
	a, _ = press(t, a, enter)
	if !strings.Contains(ansi.Strip(a.View().Content), "That is the service open now.") {
		t.Errorf("enter on the open service should say so:\n%s", a.View().Content)
	}

	// One environment per profile: the line shows that one.
	b := demoService(t, "acme-staging", "storefront-api")
	if view := ansi.Strip(b.View().Content); !strings.Contains(view, "storefront · STAGING ›[api] web db") {
		t.Errorf("acme-staging's line:\n%s", view)
	}
}

func TestOpenFromColumn(t *testing.T) {
	a := openNamed(t, demoHomeOf(t, "acme-main"), "storefront-staging-api")
	// The database: :databases with it picked; esc comes back.
	a, _ = press(t, a, runes("]"), runes("]"), enter)
	if a.screen != screenResources || a.res.kind != resDatabases {
		t.Fatalf("enter on db should open :databases: screen %v", a.screen)
	}
	if rows := a.res.visible(); a.res.nameOf(rows[a.res.cursor]) != "storefront-db-staging" {
		t.Errorf("storefront-db-staging should be picked, got %s", a.res.nameOf(rows[a.res.cursor]))
	}
	a, _ = press(t, a, esc)
	if a.screen != screenService || a.svc.target.Name != "storefront-staging-api" {
		t.Fatalf("esc should come back to the service: screen %v, %s", a.screen, a.svc.target.Name)
	}

	// Wide: stacks and secrets are rows too.
	m, _ := a.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	a = m.(App)
	rows, _ := a.sideRows()
	at := func(label, kind string) int {
		for i, r := range rows {
			if r.label == label && r.kind == kind && r.env.Name == "staging" {
				return i
			}
		}
		t.Fatalf("no %s %s row", label, kind)
		return -1
	}
	a.svc.sideAt, a.svc.sideMoved = at("storefront", "stack"), true
	a, _ = press(t, a, enter)
	if a.screen != screenResources || a.res.kind != resStacks {
		t.Fatalf("enter on a stack should open :stacks: screen %v", a.screen)
	}
	if rows := a.res.visible(); a.res.nameOf(rows[a.res.cursor]) != "storefront-staging" {
		t.Errorf("storefront-staging should be picked, got %s", a.res.nameOf(rows[a.res.cursor]))
	}
	a, _ = press(t, a, esc)

	a.svc.sideAt, a.svc.sideMoved = at("secrets", "2"), true
	a, _ = press(t, a, enter)
	view := ansi.Strip(a.View().Content)
	if a.screen != screenResources || a.res.kind != resSecrets || !strings.Contains(view, "read by storefront in staging") {
		t.Fatalf("enter on secrets should open :secrets for staging's storefront:\n%s", view)
	}
	// Staging's storefront reads its own secret, and production's maps
	// key: the made-up mistake the demo carries.
	var names []string
	for _, i := range a.res.visible() {
		names = append(names, a.res.secrets[i].Name)
	}
	if len(names) != 2 || !strings.HasPrefix(names[0]+names[1], "storefront/") ||
		!strings.Contains(strings.Join(names, " "), "storefront/staging") || !strings.Contains(strings.Join(names, " "), "storefront/prod") {
		t.Errorf("want the two secrets staging's storefront reads, got %v", names)
	}
	fitsIn(t, "secrets read by storefront", a.View().Content, 120)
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
	// The databases and stacks are read once per profile and region, not
	// each time a service opens; r reads them again.
	n := 0
	a := demoHomeOf(t, "acme-main")
	a.rf.dbs = func(ctx context.Context, profile string) (inventory.DatabaseList, error) {
		n++
		return demo.Databases(ctx, profile)
	}
	a = openNamed(t, a, "storefront-staging-api")
	a, _ = press(t, a, runes("]"), enter, runes("["), enter) // to web and back
	if n != 1 || a.svc.target.Name != "storefront-staging-api" {
		t.Errorf("read the databases %d times, want 1", n)
	}
	a, _ = press(t, a, runes("r"))
	if n != 2 {
		t.Errorf("r should read again: %d", n)
	}
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "db") {
		t.Errorf("the strip should show the database:\n%s", view)
	}
}
