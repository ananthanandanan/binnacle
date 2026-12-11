package ui

import (
	"context"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/awsid"
	"github.com/ananthanandanan/binnacle/internal/cache"
	"github.com/ananthanandanan/binnacle/internal/inventory"
)

func TestHelpOnEachScreen(t *testing.T) {
	home := onHome(t)
	for _, tc := range []struct {
		name string
		a    App
		want []string
	}{
		{"Home", home, []string{"open the service", "pick another profile", "kept for 10s"}},
		{"Service", openOn(t, 0), []string{"read this service's logs", "Command behind this"}},
		{"Logs", onLogs(t, onHome(t)), []string{"following on or off", "every line of the request", "never written to a"}},
	} {
		a, _ := press(t, tc.a, runes("?"))
		view := a.View().Content
		if !a.help || !strings.Contains(view, "Keys on ") {
			t.Errorf("%s: ? did not open the help:\n%s", tc.name, view)
			continue
		}
		for _, w := range tc.want {
			if !strings.Contains(view, w) {
				t.Errorf("%s help is missing %q:\n%s", tc.name, w, view)
			}
		}
		if h := lipgloss.Height(view); h > 24 {
			t.Errorf("%s help is %d lines, taller than the 24-line screen", tc.name, h)
		}
		for _, l := range strings.Split(view, "\n") {
			if w := lipgloss.Width(l); w > 80 {
				t.Errorf("%s help has a line %d wide: %q", tc.name, w, l)
			}
		}
		// ? closes it again, on the same screen.
		b, _ := press(t, a, runes("?"))
		if b.help || b.screen != tc.a.screen {
			t.Errorf("%s: ? did not close the help", tc.name)
		}
	}
}

func TestHelpKeysDoNothingElse(t *testing.T) {
	a, _ := press(t, onHome(t), runes("?"), down, enter)
	if !a.help || a.screen != screenHome || a.home.cursor != 0 {
		t.Fatalf("keys acted under the help: help=%v screen=%v cursor=%d", a.help, a.screen, a.home.cursor)
	}
	// esc closes the help and stays on Home, instead of going to the picker.
	a, _ = press(t, a, esc)
	if a.help || a.screen != screenHome {
		t.Errorf("esc: help=%v screen=%v; want Home without help", a.help, a.screen)
	}
	// q closes the help instead of quitting.
	a, _ = press(t, a, runes("?"))
	a, cmd := press(t, a, runes("q"))
	if a.help || cmd != nil {
		t.Errorf("q under the help should only close it")
	}
}

func TestHelpWhileTypingFilter(t *testing.T) {
	a, _ := press(t, onHome(t), runes("/"), runes("?"))
	if a.help || a.home.filter != "?" {
		t.Errorf("? while filtering should be typed: help=%v filter=%q", a.help, a.home.filter)
	}
	a, _ = press(t, onLogs(t, onHome(t)), runes("/"), runes("?"))
	if a.help || a.logs.filter != "?" {
		t.Errorf("? while filtering logs should be typed: help=%v filter=%q", a.help, a.logs.filter)
	}
}

func TestHelpNotOnPicker(t *testing.T) {
	a, _ := press(t, newTestApp(), runes("?"))
	if a.help {
		t.Error("the picker has its own help; ours should not open")
	}
}

// TestCacheAndRefresh checks that going back to a screen uses the kept
// answers, and that r asks again.
func TestCacheAndRefresh(t *testing.T) {
	var lookups, lists, details int
	ids := cache.New[string, awsid.Identity](cache.TTL)
	snaps := cache.New[string, inventory.Snapshot](cache.TTL)
	descs := cache.New[string, inventory.Detail](cache.TTL)
	a := newTestApp().
		WithLookup(func(ctx context.Context, p string) (awsid.Identity, error) {
			return ids.Get(ctx, p, func(ctx context.Context) (awsid.Identity, error) { lookups++; return fakeLookup(ctx, p) })
		}).
		WithList(func(ctx context.Context, p string) (inventory.Snapshot, error) {
			return snaps.Get(ctx, p, func(ctx context.Context) (inventory.Snapshot, error) { lists++; return fakeList(ctx, p) })
		}).
		WithDetail(func(ctx context.Context, p string, s inventory.Service) (inventory.Detail, error) {
			return descs.Get(ctx, p+"/"+s.Name, func(ctx context.Context) (inventory.Detail, error) {
				details++
				return fakeDetail(ctx, p, s)
			})
		})

	a, _ = press(t, a, down, enter)       // Home for acme-dev
	a, _ = press(t, a, esc, enter)        // back to the picker, and the same profile again
	a, _ = press(t, a, enter, esc, enter) // open a service, back, open it again
	if lookups != 1 || lists != 1 || details != 1 {
		t.Fatalf("calls: lookup %d, list %d, detail %d; want 1 each", lookups, lists, details)
	}
	a, _ = press(t, a, runes("r")) // refresh the service
	if details != 2 {
		t.Errorf("r on the Service screen made %d detail calls; want 2", details)
	}
	a, _ = press(t, a, esc, runes("r")) // refresh Home
	if lookups != 2 || lists != 2 {
		t.Errorf("r on Home: lookup %d, list %d; want 2 each", lookups, lists)
	}
	if a.screen != screenHome || !strings.Contains(a.View().Content, "storefront-api") {
		t.Errorf("Home did not come back:\n%s", a.View().Content)
	}
}

// m in help shows what every mark means; m or esc goes back to the keys.
func TestHelpMarks(t *testing.T) {
	for _, s := range []App{demoHome(t, "acme-dev"), demoService(t, "acme-dev", "storefront-api")} {
		a, _ := press(t, s, runes("?"))
		if view := ansi.Strip(a.View().Content); !strings.Contains(view, "m what the marks mean") || strings.Contains(view, "region…") {
			t.Errorf("help should offer m, untruncated:\n%s", view)
		}
		a, _ = press(t, a, runes("m"))
		view := ansi.Strip(a.View().Content)
		for _, want := range []string{"What the marks mean", "◐", "in progress", "✘", "failed, or missing", "db?", "NO ENV", "red production, failed, or a high risk"} {
			if !strings.Contains(view, want) {
				t.Errorf("the legend should show %q:\n%s", want, view)
			}
		}
		checkFits(t, "marks", a.View().Content)
		a, _ = press(t, a, esc)
		if !a.help || a.marks {
			t.Error("esc should go back to the keys")
		}
		a, _ = press(t, a, esc)
		if a.help {
			t.Error("esc again should close help")
		}
	}
}

// The help's footer offers ":", so : there closes the help and opens the
// palette.
func TestColonInHelpOpensPalette(t *testing.T) {
	a, _ := press(t, demoHome(t, "acme-dev"), runes("?"), runes(":"))
	if a.help || !a.pal.open {
		t.Errorf(": in the help should close it and open the palette: help %v, palette %v", a.help, a.pal.open)
	}
}

// The help names the screen's page on the docs site.
func TestHelpLinksDocs(t *testing.T) {
	a, _ := press(t, demoService(t, "acme-dev", "ledger-api"), runes("?"))
	view := ansi.Strip(a.View().Content)
	if !strings.Contains(view, "docs https://ananthanandanan.github.io/binnacle/screens/service/") {
		t.Errorf("the help should link the Service page:\n%s", view)
	}
	checkFits(t, "service help", a.View().Content)
}
