package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// esc goes back to the screen something was opened on, as it was, not
// always to Home.

func TestEscBackFromRiskToList(t *testing.T) {
	a := openRisksOn(t, "acme-prod")
	for _, kind := range []string{"database", "stack"} {
		at := -1
		for i, r := range a.rk.list {
			if r.Kind == kind && len(r.Services) == 0 {
				at = i
				break
			}
		}
		if at < 0 {
			t.Fatalf("acme-prod should have a %s risk no service uses", kind)
		}
		a.rk.cursor = at
		want := a.rk.list[at].What
		a, _ = press(t, a, enter)
		if a.screen != screenResources || a.res.loading {
			t.Fatalf("enter on the %s risk should open its list: screen %v", kind, a.screen)
		}
		if rows := a.res.visible(); a.res.nameOf(rows[a.res.cursor]) != want {
			t.Errorf("the list should open on %s, is on %s", want, a.res.nameOf(rows[a.res.cursor]))
		}
		a, _ = press(t, a, esc)
		if a.screen != screenRisks || a.rk.cursor != at {
			t.Fatalf("esc should go back to Risks, on the same risk: screen %v, cursor %d", a.screen, a.rk.cursor)
		}
	}
	a, _ = press(t, a, esc)
	if a.screen != screenHome {
		t.Errorf("esc on Risks opened from Home should go Home: screen %v", a.screen)
	}
}

func TestEscBackFromServiceToList(t *testing.T) {
	a := openList(t, "acme-dev", "databases")
	at := -1
	for row, i := range a.res.visible() {
		if len(a.usedBy(i)) > 0 {
			at = row
			break
		}
	}
	if at < 0 {
		t.Fatal("acme-dev should have a database a service uses")
	}
	a.res.cursor = at
	a, _ = press(t, a, enter)
	if a.screen != screenService {
		t.Fatalf("enter should open the service: screen %v", a.screen)
	}
	a, _ = press(t, a, esc)
	if a.screen != screenResources || a.res.cursor != at || a.res.kind != resDatabases {
		t.Fatalf("esc should go back to the list, on the same row: screen %v, cursor %d", a.screen, a.res.cursor)
	}
	a, _ = press(t, a, esc)
	if a.screen != screenHome {
		t.Errorf("esc on a list opened from Home should go Home: screen %v", a.screen)
	}
}

// Service → its secrets row → a list → another service → esc, esc, esc
// comes back the same way, and the first service is as it was.
func TestEscBackThroughTwoServices(t *testing.T) {
	a := openNamed(t, demoHomeOf(t, "acme-main"), "storefront-staging-api")
	first := a.svc.target
	m, _ := a.Update(tea.WindowSizeMsg{Width: 120, Height: 24}) // the column shows from 100 wide
	a = m.(App)
	for range 12 {
		if it, ok := a.previewing(); ok && it.order == rowSecrets {
			break
		}
		a, _ = press(t, a, runes("]"))
	}
	if it, ok := a.previewing(); !ok || it.order != rowSecrets {
		t.Fatal("no secrets row in the column")
	}
	if a.svc.prev != nil || a.svc.from != screenHome {
		t.Errorf("moving through the column should leave no way back but Home: from %v, prev %v", a.svc.from, a.svc.prev != nil)
	}
	first = a.svc.target // the column may have moved to another service
	a, _ = press(t, a, enter, runes("y"))
	if a.screen != screenResources || a.res.kind != resSecrets {
		t.Fatalf("enter on secrets should open the list: screen %v", a.screen)
	}
	rows := a.res.visible()
	a.res.cursor = -1
	for row, i := range rows {
		for _, s := range a.usedBy(i) {
			if !sameService(s, first) && a.res.cursor < 0 {
				a.res.cursor = row
			}
		}
	}
	if a.res.cursor < 0 {
		t.Skip("no secret here is used by another service first")
	}
	a, _ = press(t, a, enter)
	if a.screen != screenService || sameService(a.svc.target, first) {
		t.Fatalf("enter should open another service: %s", a.svc.target.Name)
	}
	a, _ = press(t, a, esc)
	if a.screen != screenResources {
		t.Fatalf("esc should go back to the list: screen %v", a.screen)
	}
	a, _ = press(t, a, esc)
	if a.screen != screenService || !sameService(a.svc.target, first) || a.svc.loading {
		t.Fatalf("esc should go back to %s, as it was: screen %v, %s", first.Name, a.screen, a.svc.target.Name)
	}
	// It was previewing its secrets row: esc leaves that first, then Home.
	a, _ = press(t, a, esc)
	if _, ok := a.previewing(); ok || a.screen != screenService {
		t.Fatalf("esc should leave the preview first: screen %v", a.screen)
	}
	a, _ = press(t, a, esc)
	if a.screen != screenHome {
		t.Errorf("esc should end on Home: screen %v", a.screen)
	}
}

func TestEscBackFromGroups(t *testing.T) {
	a := typePalette(t, demoService(t, "acme-dev", "ledger-api"), "groups")
	if a.screen != screenGroups {
		t.Fatalf(":groups should open: screen %v", a.screen)
	}
	a, _ = press(t, a, esc)
	if a.screen != screenService || a.svc.target.Name != "ledger-api" {
		t.Errorf("esc on :groups opened from a service should go back to it: screen %v, service %q", a.screen, a.svc.target.Name)
	}
	a = typePalette(t, demoHome(t, "acme-dev"), "groups")
	if a, _ = press(t, a, esc); a.screen != screenHome {
		t.Errorf("esc on :groups opened from Home should go Home: screen %v", a.screen)
	}
}

func TestEscBackFromChanges(t *testing.T) {
	a := typePalette(t, openList(t, "acme-dev", "stacks"), "changes")
	if a.screen != screenChanges {
		t.Fatalf(":changes should open: screen %v", a.screen)
	}
	if a, _ = press(t, a, esc); a.screen != screenResources {
		t.Errorf("esc on :changes opened from a list should go back to it: screen %v", a.screen)
	}
	a, _ = press(t, demoService(t, "acme-dev", "ledger-api"), runes("h"))
	if a, _ = press(t, a, esc); a.screen != screenService {
		t.Errorf("esc on h's changes should go back to the service: screen %v", a.screen)
	}
}
