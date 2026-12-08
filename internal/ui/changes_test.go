package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// openChangesList opens Who changed what from the palette on Home.
func openChangesList(t *testing.T, profile string) App {
	t.Helper()
	a := typePalette(t, demoHome(t, profile), "changes")
	if a.screen != screenChanges || a.chg.loading || a.chg.err != nil {
		t.Fatalf(":changes should open the list: screen %v, err %v", a.screen, a.chg.err)
	}
	return a
}

func TestChangesList(t *testing.T) {
	a := openChangesList(t, "acme-staging")
	view := ansi.Strip(a.View().Content)
	for _, want := range []string{
		"Who changed what · 8",
		"› 4m    maya.chen",               // newest first, the login without its domain
		"UpdateService",                   //
		"AWS (ecs)",                       // AWS acting by itself
		"storefront/staging ⚑ 2 services", // a secret two services use
		"5 to 15 minutes",                 // the notes about event history
		"$ aws cloudtrail lookup-events",  // the command, cut to fit
	} {
		if !strings.Contains(view, want) {
			t.Errorf("the list should show %q:\n%s", want, view)
		}
	}
	if got := a.changesCommand(); got != "aws cloudtrail lookup-events --lookup-attributes AttributeKey=ReadOnly,AttributeValue=false --max-results 50 --profile acme-staging" {
		t.Errorf("command: %s", got)
	}
	if strings.Contains(view, "production") {
		t.Errorf("staging is not production:\n%s", view)
	}
	checkFits(t, "changes", a.View().Content)

	// ↓ on the last row reads the next page.
	a, _ = press(t, a, runes("G"), down)
	if len(a.chg.events) != 14 || a.chg.next != "" {
		t.Errorf("↓ at the end should read the last page: %d events, next %q", len(a.chg.events), a.chg.next)
	}
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "That is all CloudTrail has.") {
		t.Errorf("the end of the list should say so:\n%s", view)
	}

	// / filters what was read; esc clears it, then goes Home.
	a, _ = press(t, a, runes("/"))
	for _, r := range "accessdenied" {
		a, _ = press(t, a, runes(string(r)))
	}
	a, _ = press(t, a, enter)
	if a.chg.rows() != 1 || !strings.Contains(ansi.Strip(a.View().Content), "✘ UpdateService") {
		t.Errorf("the filter should leave the failed call only, got %d rows:\n%s", a.chg.rows(), ansi.Strip(a.View().Content))
	}
	a, _ = press(t, a, esc, esc)
	if a.screen != screenHome {
		t.Errorf("esc should clear the filter, then go Home: screen %v", a.screen)
	}
}

func TestChangesEventHidesValues(t *testing.T) {
	a := openChangesList(t, "acme-dev")
	a, _ = press(t, a, down, enter) // the task definition change
	if !a.chg.open {
		t.Fatal("enter should open the event")
	}
	view := ansi.Strip(a.View().Content)
	for _, want := range []string{"RegisterTaskDefinition", "maya.chen@acme.example", "AWSReservedSSO_Developer_3f2a", "Request fields", "containerDefinitions[]", "environment[]"} {
		if !strings.Contains(view, want) {
			t.Errorf("the event should show %q:\n%s", want, view)
		}
	}
	// Scroll to the end too, so every line is checked.
	a, _ = press(t, a, runes("G"))
	all := view + ansi.Strip(a.View().Content)
	for _, value := range []string{"made-up-never-shown", "WEBHOOK_SECRET", "LOG_LEVEL", "DB_PASSWORD", "ledger-api:made-up", "8080"} {
		if strings.Contains(all, value) {
			t.Errorf("a request value %q is on screen:\n%s", value, all)
		}
	}
	if !strings.Contains(all, "AttributeKey=EventId,AttributeValue=demo-dev-1") {
		t.Errorf("the event's command should be shown:\n%s", all)
	}
	checkFits(t, "event", a.View().Content)

	a, _ = press(t, a, esc)
	if a.chg.open || a.screen != screenChanges {
		t.Errorf("esc should go back to the list: open %v, screen %v", a.chg.open, a.screen)
	}
}

func TestChangesProductionIsRed(t *testing.T) {
	a := openChangesList(t, "acme-prod")
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "Who changed what · production") {
		t.Errorf("prod should say production:\n%s", view)
	}
	red := a.colored("UpdateService", colorBad)
	if !strings.Contains(a.View().Content, red) {
		t.Error("in production the actions should be red")
	}
}

func TestChangesOfOneService(t *testing.T) {
	a := demoService(t, "acme-staging", "ledger-api")
	a, _ = press(t, a, runes("h"))
	if a.screen != screenChanges || a.chg.service != "ledger-api" {
		t.Fatalf("h should open the service's changes: screen %v, service %q", a.screen, a.chg.service)
	}
	view := ansi.Strip(a.View().Content)
	if a.chg.rows() != 1 || !strings.Contains(view, "Changes to ledger-api · 1") ||
		!strings.Contains(a.changesCommand(), "AttributeKey=ResourceName,AttributeValue=ledger-api") {
		t.Errorf("only ledger-api's changes should show, got %d:\n%s", a.chg.rows(), view)
	}
	checkFits(t, "service changes", a.View().Content)
	a, _ = press(t, a, esc)
	if a.screen != screenService || a.svc.target.Name != "ledger-api" {
		t.Errorf("esc should go back to the Service screen: screen %v", a.screen)
	}
}

func TestChangesInAnotherRegion(t *testing.T) {
	a := typePalette(t, demoHome(t, "acme-dev"), "region us-west-2")
	a = typePalette(t, a, "changes")
	for _, e := range a.chg.events {
		if e.Source != "iam.amazonaws.com" {
			t.Errorf("another region should show only global IAM events, got %s %s", e.Source, e.Action)
		}
	}
	if len(a.chg.events) == 0 {
		t.Error("the global IAM events should still show")
	}
}
