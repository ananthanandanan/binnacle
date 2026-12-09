package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// flat is a view without colors, with runs of spaces made one.
func flat(view string) string {
	return strings.Join(strings.Fields(ansi.Strip(view)), " ")
}

func TestGridIsFirstWithManyEnvs(t *testing.T) {
	a := demoHomeOf(t, "acme-main")
	if !a.home.grid.on {
		t.Fatal("a profile with two environments should open on the grid")
	}
	view := flat(a.View().Content)
	for _, want := range []string{
		"Products (4) · read at",
		"PRODUCT ▸ STAGING",
		"› helpdesk ▸ ◐ api 0/1 ● db +3 049b154 deploying",
		"storefront ● api 1/1 ● web ● db +2 298c84d 2h",
		"1 of 3 environments shown: ←→ for the others.",
		"Needs attention",
		"helpdesk-db-staging: not encrypted at rest",
		"more on :risks",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("the grid should show %q:\n%s", want, a.View().Content)
		}
	}
	checkFits(t, "grid", a.View().Content)

	// One environment per profile: the list, as before.
	if b := demoHomeOf(t, "acme-staging"); b.home.grid.on {
		t.Error("a profile with one environment should open on the list")
	}
}

func TestGridMoveAndOpen(t *testing.T) {
	a := demoHomeOf(t, "acme-main")
	// → shows production; enter opens helpdesk's service there.
	a, _ = press(t, a, tea.KeyPressMsg{Code: tea.KeyRight})
	if view := flat(a.View().Content); !strings.Contains(view, "PRODUCT ▸ PRODUCTION") || !strings.Contains(view, "● api 2/2 ● db +3 7d8242f 14d") {
		t.Errorf("→ should show production:\n%s", a.View().Content)
	}
	a, _ = press(t, a, enter)
	if a.screen != screenService || a.svc.target.Name != "helpdesk-api-production" {
		t.Fatalf("enter should open helpdesk-api-production: screen %v, %s", a.screen, a.svc.target.Name)
	}
	// esc comes back to the grid, where it was.
	a, _ = press(t, a, esc)
	if a.screen != screenHome || !a.home.grid.on || a.home.grid.col != 1 {
		t.Errorf("esc should come back to the grid: screen %v, %+v", a.screen, a.home.grid)
	}
	// e goes round the environments; no ENV cell for helpdesk says so.
	a, _ = press(t, a, runes("e"), enter)
	if a.screen != screenHome || !strings.Contains(ansi.Strip(a.View().Content), "No helpdesk service in no environment.") {
		t.Errorf("enter on an empty cell should say so:\n%s", a.View().Content)
	}
}

func TestGridTabAndFilter(t *testing.T) {
	a := demoHomeOf(t, "acme-main")
	a, _ = press(t, a, tab)
	if a.home.grid.on || !strings.Contains(ansi.Strip(a.View().Content), "Services (10)") {
		t.Fatalf("tab should show the list:\n%s", a.View().Content)
	}
	if !strings.Contains(ansi.Strip(a.View().Content), "tab grid") {
		t.Error("the list should offer tab back to the grid")
	}
	a, _ = press(t, a, tab)
	if !a.home.grid.on {
		t.Fatal("tab again should show the grid")
	}
	// / filters the list.
	a, _ = press(t, a, runes("/"), runes("l"), runes("e"), runes("d"))
	if view := ansi.Strip(a.View().Content); a.home.grid.on || !strings.Contains(view, "Services (3 of 10)") {
		t.Errorf("/ should filter the list:\n%s", view)
	}
}

func TestGridWide(t *testing.T) {
	a := demoHomeOf(t, "acme-main")
	for _, w := range []int{130, 170} {
		m, _ := a.Update(tea.WindowSizeMsg{Width: w, Height: 24})
		a = m.(App)
		view := flat(a.View().Content)
		if !strings.Contains(view, "PRODUCT ▸ STAGING PRODUCTION NO ENV") || strings.Contains(view, "environments shown") {
			t.Errorf("at %d every environment should show:\n%s", w, a.View().Content)
		}
		fitsIn(t, "wide grid", a.View().Content, w)
	}
	// At 170, Needs attention is beside the grid, on the title's line.
	first := strings.Split(ansi.Strip(a.View().Content), "\n")[2]
	if !strings.Contains(first, "Products (4)") || !strings.Contains(first, "Needs attention") {
		t.Errorf("at 170, Needs attention should be beside the grid: %q", first)
	}
}
