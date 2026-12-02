package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// The Wiring check is v on the Settings diff. All data here is the demo's
// made-up data.

// compareWith opens the diff from storefront-api in from with service in
// the profile to, going round the profiles with tab.
func compareWith(t *testing.T, from, to, service string) App {
	t.Helper()
	a, _ := press(t, demoOn(t, from), runes("d"))
	for range 5 {
		if a.diff.profile == to {
			break
		}
		a, _ = press(t, a, tab)
	}
	a, _ = press(t, a, runes("/"))
	for _, r := range service {
		a, _ = press(t, a, runes(string(r)))
	}
	a, _ = press(t, a, enter)
	if a.diff.profile != to || len(a.diff.pickVisible()) == 0 || a.diff.pickVisible()[0].Name != service {
		t.Fatalf("cannot pick %s in %s: %v", service, to, a.diff.pickVisible())
	}
	a, _ = press(t, a, enter)
	if a.screen != screenDiff || a.diff.reading {
		t.Fatalf("not on the diff: screen %v", a.screen)
	}
	return a
}

// row is the diff row named name.
func row(t *testing.T, a App, name string) string {
	t.Helper()
	for _, r := range a.diff.rows {
		if r.Name == name {
			return ansi.Strip(a.resultText(r))
		}
	}
	t.Fatalf("no row %s", name)
	return ""
}

func TestWiringAsksFirst(t *testing.T) {
	a := compareWith(t, "acme-staging", "acme-prod", "storefront-api")
	a, cmd := press(t, a, runes("v"))
	view := ansi.Strip(a.View().Content)
	if a.diff.asking == nil || cmd != nil {
		t.Fatalf("v should ask before reading:\n%s", view)
	}
	for _, want := range []string{"Read 3 secrets (2 in acme-staging, 1 in acme-prod) to check",
		"acme-staging  secretsmanager get-secret-value  storefront/staging",
		"acme-prod     secretsmanager get-secret-value  storefront/prod",
		"Values are never shown or saved", "y read · n cancel"} {
		if !strings.Contains(view, want) {
			t.Errorf("want %q in:\n%s", want, view)
		}
	}
	checkFits(t, "Wiring question", a.View().Content)

	// n reads nothing, and other keys do nothing while it asks.
	a, _ = press(t, a, runes("h"), runes("n"))
	if a.diff.asking != nil || a.diff.found != nil || !a.diff.hideSame {
		t.Errorf("n should cancel: asking %v, found %v", a.diff.asking, a.diff.found)
	}

	a, _ = press(t, a, runes("v"), runes("y"))
	view = ansi.Strip(a.View().Content)
	if a.diff.found == nil || a.diff.waiting {
		t.Fatalf("y should read:\n%s", view)
	}
	if !strings.Contains(view, "Read 3 secrets: 1 same value · 2 different") {
		t.Errorf("want the summary in:\n%s", view)
	}
	if got := row(t, a, "DB_PASSWORD"); got != "≠ value differs" {
		t.Errorf("DB_PASSWORD: %s", got)
	}
	// Changed on one side only.
	if got := row(t, a, "LEDGER_SHARED_SECRET"); got != "≠ value differs" {
		t.Errorf("LEDGER_SHARED_SECRET: %s", got)
	}
	// Staging cannot read the prod secret, but both use the same one.
	if got := row(t, a, "MAPS_API_KEY"); got != "! same secret" {
		t.Errorf("MAPS_API_KEY: %s", got)
	}
	checkFits(t, "Wiring check", a.View().Content)
}

func TestWiringSameValue(t *testing.T) {
	a := compareWith(t, "acme-dev", "acme-prod", "storefront-api")
	a, _ = press(t, a, runes("v"), runes("y"))
	if got := row(t, a, "MAPS_API_KEY"); got != "= same value" {
		t.Errorf("two secrets with one value: %s", got)
	}
	// Same rows hide until h.
	if !strings.Contains(a.View().Content, "1 same value") || strings.Contains(ansi.Strip(a.View().Content), "MAPS_API_KEY") {
		t.Errorf("same value should count and hide:\n%s", ansi.Strip(a.View().Content))
	}
}

func TestWiringOtherName(t *testing.T) {
	a := compareWith(t, "acme-prod", "acme-prod", "ledger-api")
	a, _ = press(t, a, runes("v"))
	if !strings.Contains(ansi.Strip(a.View().Content), "Read 2 secrets (2 in acme-prod)") {
		t.Errorf("one profile:\n%s", ansi.Strip(a.View().Content))
	}
	a, _ = press(t, a, runes("y"))
	if !strings.Contains(ansi.Strip(a.View().Content), "· 1 same under another name") {
		t.Errorf("a pair counts once:\n%s", ansi.Strip(a.View().Content))
	}
	if got := row(t, a, "LEDGER_SHARED_SECRET"); got != "↔ other name" {
		t.Errorf("LEDGER_SHARED_SECRET: %s", got)
	}
	for i, r := range a.diff.shownRows() {
		if r.Name == "LEDGER_SHARED_SECRET" {
			a.diff.at = i
		}
	}
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "same value as STOREFRONT_SHARED_SECRET on the right.") {
		t.Errorf("want the match under the table:\n%s", view)
	}
	// The table names the match in the empty cell.
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "LEDGER_SHARED_SECRET      secret …prod    = STOREFRONT_…") {
		t.Errorf("want the matched name in the table:\n%s", view)
	}

	// In staging the value was changed on one side, so there is no match.
	a = compareWith(t, "acme-staging", "acme-staging", "ledger-api")
	a, _ = press(t, a, runes("v"), runes("y"))
	if got := row(t, a, "LEDGER_SHARED_SECRET"); got != "◀ left only" {
		t.Errorf("staging LEDGER_SHARED_SECRET: %s", got)
	}
}

func TestWiringKeyMissing(t *testing.T) {
	a := compareWith(t, "acme-prod", "acme-staging", "ledger-api")
	a, _ = press(t, a, runes("v"), runes("y"))
	if got := row(t, a, "NEW_FEATURE_KEY"); got != "✘ key missing" {
		t.Errorf("NEW_FEATURE_KEY: %s", got)
	}
	// It needs a look, so it comes first.
	if a.diff.shownRows()[0].Name != "NEW_FEATURE_KEY" {
		t.Errorf("first row %s", a.diff.shownRows()[0].Name)
	}
	view := ansi.Strip(a.View().Content)
	for _, want := range []string{"key NEW_FEATURE_KEY is not in secret ledger/staging →", "1 key missing"} {
		if !strings.Contains(view, want) {
			t.Errorf("want %q in:\n%s", want, view)
		}
	}
}

func TestWiringCannotRead(t *testing.T) {
	a := compareWith(t, "acme-dev", "acme-staging", "storefront-api")
	a, _ = press(t, a, runes("v"), runes("y"))
	// Staging's MAPS_API_KEY is in the prod account.
	if got := row(t, a, "MAPS_API_KEY"); got != "? cannot read" {
		t.Errorf("MAPS_API_KEY: %s", got)
	}
	if !strings.Contains(ansi.Strip(a.View().Content), "1 cannot read") {
		t.Errorf("want the count:\n%s", ansi.Strip(a.View().Content))
	}
}

func TestWiringTurnedOff(t *testing.T) {
	a := compareWith(t, "acme-staging", "acme-prod", "storefront-api")
	a.readSecret = nil
	a, _ = press(t, a, runes("v"))
	if a.diff.asking != nil || !strings.Contains(a.diff.note, "turned off") {
		t.Errorf("v without a reader: %q", a.diff.note)
	}
}

// TestWiringNeverShowsSecrets reads every secret and looks at every row:
// no value may reach the screen. The demo's values are made up, but are
// treated as real.
func TestWiringNeverShowsSecrets(t *testing.T) {
	for _, pair := range [][3]string{
		{"acme-staging", "acme-prod", "storefront-api"},
		{"acme-prod", "acme-prod", "ledger-api"},
		{"acme-prod", "acme-staging", "ledger-api"},
	} {
		a := compareWith(t, pair[0], pair[1], pair[2])
		a, _ = press(t, a, runes("v"))
		view := ansi.Strip(a.View().Content)
		a, _ = press(t, a, runes("y"), runes("h"))
		for range a.diff.rows {
			view += ansi.Strip(a.View().Content)
			a, _ = press(t, a, down)
		}
		for _, secret := range []string{"maps-made-up", "shared-", "-db-made-up", "signing-prod", "signing-staging"} {
			if strings.Contains(view, secret) {
				t.Errorf("%v: the screen shows %q", pair, secret)
			}
		}
	}
}
