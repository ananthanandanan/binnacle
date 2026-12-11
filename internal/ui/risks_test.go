package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/aws/smithy-go"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/cost"
	"github.com/ananthanandanan/binnacle/internal/demo"
)

// openRisksOn opens Risks from the palette on profile's Home.
func openRisksOn(t *testing.T, profile string) App {
	t.Helper()
	a := typePalette(t, demoHome(t, profile), "risks")
	if a.screen != screenRisks || a.rk.loading || a.rk.err != nil {
		t.Fatalf(":risks should open: screen %v, err %v", a.screen, a.rk.err)
	}
	return a
}

func TestRisksList(t *testing.T) {
	for _, c := range []struct {
		profile string
		want    []string
	}{
		{"acme-dev", []string{"Risks · ", "HIGH   database  storefront-db-dev", "open to the internet", "2 critical, 11 high", "Image scan found 2 critical, 11 high, 30 medium.", "No scan for 1 image"}},
		{"acme-staging", []string{"MED", "secret from another account", "Reads storefront/prod from account 345678901234.", "not encrypted at rest"}},
		{"acme-prod", []string{"production", "reports-db-old", "No service here uses it", "failed to create", "failed to create: [ReportsBucket]"}},
	} {
		a := openRisksOn(t, c.profile)
		var all string
		for range a.rk.list {
			all += ansi.Strip(a.View().Content)
			checkFits(t, "risks "+c.profile, a.View().Content)
			a, _ = press(t, a, down)
		}
		for _, w := range c.want {
			if !strings.Contains(all, w) {
				t.Errorf("%s risks should show %q:\n%s", c.profile, w, ansi.Strip(a.View().Content))
			}
		}
	}

	// enter opens the service a risk is about.
	a := openRisksOn(t, "acme-dev")
	for i, r := range a.rk.list {
		if r.Kind == "image" && strings.HasPrefix(r.What, "storefront-api") {
			a.rk.cursor = i
		}
	}
	a, _ = press(t, a, enter)
	if a.screen != screenService || a.svc.target.Name != "storefront-api" {
		t.Errorf("enter on the image risk should open storefront-api: screen %v, %s", a.screen, a.svc.target.Name)
	}
}

func TestCostAsksFirstAndIsKept(t *testing.T) {
	calls := 0
	counting := func(ctx context.Context, profile string, now time.Time) (cost.Report, error) {
		calls++
		return demo.Cost(ctx, profile, now)
	}
	a := typePalette(t, demoHome(t, "acme-dev").WithCost(counting), "cost")
	if a.screen != screenRisks || a.rk.tab != tabCost {
		t.Fatalf(":cost should open the cost tab: screen %v tab %d", a.screen, a.rk.tab)
	}
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "$0.01") || calls != 0 {
		t.Errorf("before $, cost should say its price and not be read (%d calls):\n%s", calls, view)
	}
	// $ asks; n cancels without a call.
	a, _ = press(t, a, runes("$"))
	if view := ansi.Strip(a.View().Content); !a.rk.asking || !strings.Contains(view, "one ce:GetCostAndUsage call, which AWS bills at $0.01") {
		t.Errorf("$ should ask first:\n%s", view)
	}
	a, _ = press(t, a, runes("n"))
	if a.rk.asking || calls != 0 {
		t.Errorf("n should cancel without a call: %d calls", calls)
	}
	// $ then y reads once.
	a, _ = press(t, a, runes("$"), runes("y"))
	view := ansi.Strip(a.View().Content)
	if calls != 1 || !strings.Contains(view, "This month so far $35.02") || !strings.Contains(view, "Amazon Relational Database Service") ||
		!strings.Contains(view, "kept until you quit") {
		t.Errorf("y should read cost once (%d calls):\n%s", calls, view)
	}
	checkFits(t, "cost", a.View().Content)

	// Going away and back keeps it, with no new call.
	a, _ = press(t, a, esc)
	a = typePalette(t, a, "cost")
	if calls != 1 || !strings.Contains(ansi.Strip(a.View().Content), "This month so far") {
		t.Errorf("cost should be kept for the session: %d calls", calls)
	}
}

func TestCostDenied(t *testing.T) {
	denied := func(context.Context, string, time.Time) (cost.Report, error) {
		return cost.Report{}, &smithy.GenericAPIError{Code: "AccessDeniedException", Message: "not allowed"}
	}
	a := typePalette(t, demoHome(t, "acme-dev").WithCost(denied), "cost")
	a, _ = press(t, a, runes("$"), runes("y"))
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "not allowed to read cost") || !strings.Contains(view, "ce:GetCostAndUsage") {
		t.Errorf("a missing permission should be explained:\n%s", view)
	}
	checkFits(t, "cost denied", a.View().Content)
}

func TestRisksNoAllClearWhenReadsFailed(t *testing.T) {
	// Nothing found and nothing failed: an all-clear. Nothing found but a
	// read failed: no all-clear, since its risks are unknown.
	a := openRisksOn(t, "acme-dev")
	a = a.loadedRisks(risksMsg{gen: a.rk.gen})
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "✔ Nothing to fix found.") {
		t.Errorf("an empty, complete read is an all-clear:\n%s", view)
	}
	a = a.loadedRisks(risksMsg{gen: a.rk.gen, problems: []string{"databases: AccessDenied"}})
	view := ansi.Strip(a.View().Content)
	if strings.Contains(view, "✔") || !strings.Contains(view, "some reads failed") || !strings.Contains(view, "Could not read databases: AccessDenied") {
		t.Errorf("failed reads are no all-clear:\n%s", view)
	}
	checkFits(t, "risks with failed reads", a.View().Content)
}
