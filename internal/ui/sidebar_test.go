package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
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
	if !strings.Contains(view, "storefront · STAGING [api] web db · PRODUCTION api web db  [ ] switch") {
		t.Errorf("the product strip should show at 80 columns:\n%s", view)
	}
	checkFits(t, "Service with the strip", a.View().Content)

	// ] goes to the next service of the product, skipping databases; [
	// goes back; both go round.
	for _, step := range []struct {
		key, want string
	}{
		{"]", "storefront-staging-web"},
		{"]", "storefront-prod-api"},
		{"]", "storefront-prod-web"},
		{"]", "storefront-staging-api"},
		{"[", "storefront-prod-web"},
	} {
		a, _ = press(t, a, runes(step.key))
		if a.screen != screenService || a.svc.target.Name != step.want {
			t.Fatalf("%s: want %s, got %s", step.key, step.want, a.svc.target.Name)
		}
	}
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "PRODUCTION api [web] db") {
		t.Errorf("the strip should mark the open service:\n%s", view)
	}

	// One environment per profile: the strip shows that one.
	b := demoService(t, "acme-staging", "storefront-api")
	if view := ansi.Strip(b.View().Content); !strings.Contains(view, "storefront · STAGING [api] web db") {
		t.Errorf("acme-staging's strip:\n%s", view)
	}
}

func TestNoStripAlone(t *testing.T) {
	// reports is its product's only service; the strip shows its
	// database, but no [ ] hint, and ] says there is nowhere to go.
	a := openNamed(t, demoHomeOf(t, "acme-main"), "reports")
	if view := ansi.Strip(a.View().Content); strings.Contains(view, "[ ] switch") || !strings.Contains(view, "reports · PRODUCTION db · NO ENVIRONMENT [reports]") {
		t.Errorf("the strip should show the database, with no [ ] hint:\n%s", view)
	}
	a, _ = press(t, a, runes("]"))
	if a.svc.target.Name != "reports" || !strings.Contains(ansi.Strip(a.View().Content), "No other service of this product on Home.") {
		t.Errorf("] should say there is nothing to go to:\n%s", a.View().Content)
	}
}

func TestProductColumn(t *testing.T) {
	a := openNamed(t, demoHomeOf(t, "acme-main"), "storefront-staging-api")
	m, _ := a.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	a = m.(App)
	view := ansi.Strip(a.View().Content)
	for _, want := range []string{"/ storefront", "STAGING", "›● api                 ecs │", "PRODUCTION", "[ ] previous, next"} {
		if !strings.Contains(view, want) {
			t.Errorf("the column should show %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "[ ] switch") {
		t.Error("a wide screen has the column, not the strip")
	}
	fitsIn(t, "Service with the column", a.View().Content, 120)
}
