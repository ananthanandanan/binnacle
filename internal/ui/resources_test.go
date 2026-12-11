package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// openList opens a list from the palette on Home.
func openList(t *testing.T, profile, word string) App {
	t.Helper()
	a := demoHome(t, profile)
	a = typePalette(t, a, word)
	if a.res.asking { // listing secrets is billed: say yes
		a, _ = press(t, a, runes("y"))
	}
	if a.screen != screenResources || a.res.loading {
		t.Fatalf(": %s should open the list: screen %v", word, a.screen)
	}
	return a
}

func TestStacksList(t *testing.T) {
	a := openList(t, "acme-dev", "stacks")
	view := ansi.Strip(a.View().Content)
	// The rolled-back stack comes first, with why.
	if a.res.kind != resStacks || !strings.Contains(view, "› ledger-dev") ||
		!strings.Contains(view, "update rollback complete") || !strings.Contains(view, "Why: The following resource(s) failed to update") ||
		!strings.Contains(view, "aws cloudformation describe-stacks --profile acme-dev") {
		t.Errorf("stacks list:\n%s", view)
	}
	checkFits(t, "stacks", a.View().Content)

	// / filters; esc clears, then goes Home.
	a, _ = press(t, a, runes("/"), runes("n"), runes("e"), runes("t"), enter)
	if a.res.rows() != 1 {
		t.Errorf("the filter should leave network-dev only, got %d rows", a.res.rows())
	}
	a, _ = press(t, a, esc, esc)
	if a.screen != screenHome {
		t.Errorf("esc should clear the filter, then go Home: screen %v", a.screen)
	}
}

func TestDatabasesList(t *testing.T) {
	a := openList(t, "acme-dev", "databases")
	a, _ = press(t, a, runes("G"))
	view := ansi.Strip(a.View().Content)
	if !strings.Contains(view, "› storefront-db-dev  available  open to the internet") || !strings.Contains(view, "Used by storefront-api (settings), storefront-web (settings)") {
		t.Errorf("databases list should show the public one and who uses it:\n%s", view)
	}
	checkFits(t, "databases", a.View().Content)

	// enter opens a service that uses it.
	a, _ = press(t, a, enter)
	if a.screen != screenService || a.svc.target.Name != "storefront-api" {
		t.Errorf("enter should open storefront-api: screen %v, %s", a.screen, a.svc.target.Name)
	}

	// prod has an old database nobody uses.
	a = openList(t, "acme-prod", "databases")
	a, _ = press(t, a, runes("G"))
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "reports-db-old") || !strings.Contains(view, "No service found using it") {
		t.Errorf("an unused database should say so:\n%s", view)
	}
}

func TestSecretNamesList(t *testing.T) {
	a := openList(t, "acme-dev", "secrets")
	view := ansi.Strip(a.View().Content)
	if !strings.Contains(view, "storefront/dev") || !strings.Contains(view, "none here") || !strings.Contains(view, "name only") {
		t.Errorf("secrets list:\n%s", view)
	}
	for _, i := range a.res.visible() {
		if a.res.secrets[i].Name == "ledger/dev" && names(a.usedBy(i)) != "ledger-api" {
			t.Errorf("ledger/dev should be used by ledger-api, got %q", names(a.usedBy(i)))
		}
	}
	checkFits(t, "secrets", a.View().Content)

	// enter on one nobody uses says so.
	a, _ = press(t, a, runes("G"), enter)
	if a.screen != screenResources || !strings.Contains(ansi.Strip(a.View().Content), "No service here uses it") {
		t.Errorf("enter on an unused secret should say so:\n%s", ansi.Strip(a.View().Content))
	}

	a, _ = press(t, a, runes("?"))
	view = ansi.Strip(a.View().Content)
	if !strings.Contains(view, "Keys on the secret names list") || !strings.Contains(view, "$0.05 per 10,000") {
		t.Errorf("help should name the billed call:\n%s", view)
	}
	checkFits(t, "secrets help", a.View().Content)
}

func TestServiceLinks(t *testing.T) {
	a := demoService(t, "acme-dev", "ledger-api")
	view := ansi.Strip(strings.Join(a.serviceLines(76), "\n"))
	if !strings.Contains(view, "Stack     ledger-dev · update rollback complete") ||
		!strings.Contains(view, "Why: The following resource(s) failed") ||
		!strings.Contains(view, "Database  ledger-db-dev") {
		t.Errorf("Service screen links:\n%s", view)
	}

	a = demoService(t, "acme-staging", "ledger-reports")
	view = ansi.Strip(strings.Join(a.serviceLines(76), "\n"))
	if !strings.Contains(view, "Stack     none; not made with CloudFormation") {
		t.Errorf("a service no stack made should say so:\n%s", view)
	}
}

// Listing secrets is billed: :secrets asks first, with the price, and
// makes no call until y. A yes holds for the profile until quit.
func TestSecretsAskFirst(t *testing.T) {
	a := demoHome(t, "acme-dev")
	calls := 0
	list := a.rf.secrets
	a.rf.secrets = func(ctx context.Context, profile string) (inventory.SecretList, error) {
		calls++
		return list(ctx, profile)
	}
	a = typePalette(t, a, "secrets")
	view := ansi.Strip(a.View().Content)
	if !a.res.asking || calls != 0 || !strings.Contains(view, "$0.05 per 10,000") || !strings.Contains(view, "y list them") {
		t.Fatalf(":secrets should ask first and read nothing (calls %d):\n%s", calls, view)
	}
	checkFits(t, "secrets question", a.View().Content)
	a, _ = press(t, a, runes("n"))
	if a.screen != screenHome || calls != 0 {
		t.Fatalf("n should go back without reading: screen %v, calls %d", a.screen, calls)
	}

	a = typePalette(t, a, "secrets")
	a, _ = press(t, a, runes("y"))
	if calls != 1 || len(a.res.secrets) == 0 {
		t.Fatalf("y should read once: calls %d", calls)
	}
	a, _ = press(t, a, runes("r"))
	a, _ = press(t, a, esc)
	a = typePalette(t, a, "secrets")
	if a.res.asking || calls != 3 {
		t.Errorf("after a yes, r and opening again should read without asking: asking %v, calls %d", a.res.asking, calls)
	}
}
