package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// demoHome is the demo on Home for profile, with its services read.
func demoHome(t *testing.T, profile string) App {
	t.Helper()
	a, _ := press(t, demoService(t, profile, "ledger-api"), esc, esc) // back, then clear the filter
	if a.screen != screenHome || len(a.home.snap.Services) == 0 {
		t.Fatalf("not on Home with services: screen %v", a.screen)
	}
	return a
}

// typePalette opens the palette, types text, and presses enter.
func typePalette(t *testing.T, a App, text string) App {
	t.Helper()
	a, _ = press(t, a, runes(":"))
	for _, r := range text {
		a, _ = press(t, a, runes(string(r)))
	}
	a, _ = press(t, a, enter)
	return a
}

func TestPaletteOpensAndCloses(t *testing.T) {
	a := demoHome(t, "acme-staging")
	a, cmd := press(t, a, runes(":"))
	view := ansi.Strip(a.View().Content)
	if !a.pal.open || cmd != nil || !strings.Contains(view, "› home") || !strings.Contains(view, "profile acme-prod") {
		t.Fatalf(": should open the palette:\n%s", view)
	}
	checkFits(t, "palette", a.View().Content)

	a, _ = press(t, a, runes("z"), runes("z"), runes("z"))
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "Nothing matches") {
		t.Errorf("no match should say so:\n%s", view)
	}
	a, _ = press(t, a, esc)
	if a.pal.open || a.screen != screenHome {
		t.Errorf("esc should close the palette and stay on Home")
	}
	// q in the palette is text, not quit.
	a, cmd = press(t, a, runes(":"), runes("q"))
	if isQuit(cmd) || a.pal.query != "q" {
		t.Errorf("q in the palette should be typed, query %q", a.pal.query)
	}
}

func TestPaletteNotWhileFiltering(t *testing.T) {
	a := demoHome(t, "acme-staging")
	a, _ = press(t, a, runes("/"), runes(":"))
	if a.pal.open || !strings.HasSuffix(a.home.filter, ":") {
		t.Errorf(": while filtering should be text: open %v, filter %q", a.pal.open, a.home.filter)
	}
}

func TestPaletteOpensService(t *testing.T) {
	a := demoHome(t, "acme-staging")
	a = typePalette(t, a, "storefront-api")
	if a.screen != screenService || a.svc.target.Name != "storefront-api" {
		t.Fatalf("should open storefront-api: screen %v, %q", a.screen, a.svc.target.Name)
	}
	// From the Service screen, home goes back to the list.
	a = typePalette(t, a, "home")
	if a.screen != screenHome {
		t.Errorf("home should go to Home: screen %v", a.screen)
	}
}

func TestPaletteSwitchesProfile(t *testing.T) {
	a := demoHome(t, "acme-staging")
	a = typePalette(t, a, "profile prod")
	view := ansi.Strip(a.View().Content)
	if a.screen != screenHome || a.profile.Name != "acme-prod" || a.ident.id.Account != "345678901234" ||
		len(a.home.snap.Services) == 0 || !strings.Contains(view, "profile acme-prod") {
		t.Fatalf("should be on acme-prod's Home:\n%s", view)
	}
	// esc to the picker has acme-prod highlighted.
	a, _ = press(t, a, esc)
	if p, ok := a.picker.SelectedItem().(profileItem); !ok || p.profile.Name != "acme-prod" {
		t.Errorf("picker should highlight acme-prod")
	}
}

func TestPaletteSwitchesRegion(t *testing.T) {
	a := demoHome(t, "acme-staging")
	a = typePalette(t, a, "region us-west-2")
	view := ansi.Strip(a.View().Content)
	if a.region != "us-west-2" || a.profile.Region != "us-west-2" || !strings.Contains(view, "region us-west-2") ||
		!strings.Contains(view, "No ECS or App Runner services in this region.") {
		t.Fatalf("should show acme-staging in us-west-2, with no demo services:\n%s", view)
	}
	checkFits(t, "Home in another region", a.View().Content)

	// The profile's own region goes back to normal.
	a = typePalette(t, a, "region eu-west-1")
	if a.region != "" || a.profile.Region != "eu-west-1" || len(a.home.snap.Services) == 0 {
		t.Errorf("eu-west-1 should be acme-staging's own region again: region %q, %d services", a.region, len(a.home.snap.Services))
	}

	// Picking a profile drops the picked region.
	a = typePalette(t, a, "region us-west-2")
	a = typePalette(t, a, "profile acme-dev")
	if a.region != "" || a.profile.Region != "eu-west-1" {
		t.Errorf("a new profile should use its own region, got %q", a.profile.Region)
	}
}

func TestLateListForOldRegionIsIgnored(t *testing.T) {
	a := demoHome(t, "acme-staging")
	a = typePalette(t, a, "region us-west-2")
	m, _ := a.Update(servicesMsg{profile: "acme-staging", snap: inventory.Snapshot{Services: []inventory.Service{{Name: "old"}}}})
	if got := m.(App).home.snap.Services; len(got) != 0 {
		t.Errorf("a list from the old region should be ignored, got %v", got)
	}
}

func TestRegionPinOnlyForItsProfile(t *testing.T) {
	var seen []string
	list := func(ctx context.Context, profile string) (inventory.Snapshot, error) {
		seen = append(seen, profile+"="+awscfg.Region(ctx))
		return inventory.Snapshot{}, nil
	}
	f := regionPin{"acme-dev", "us-west-2"}.list(list)
	_, _ = f(context.Background(), "acme-dev")
	_, _ = f(context.Background(), "acme-prod")
	if strings.Join(seen, " ") != "acme-dev=us-west-2 acme-prod=" {
		t.Errorf("got %v", seen)
	}
	if (regionPin{"acme-dev", ""}).list(nil) != nil {
		t.Error("no function should stay no function")
	}
}
