package ui

import (
	"context"
	"errors"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// onHome opens Home for acme-dev with the fake data.
func onHome(t *testing.T) App {
	t.Helper()
	a, _ := press(t, newTestApp(), down, enter)
	return a
}

// highlighted is the name of the service the cursor is on.
func highlighted(a App) string {
	if rows := a.home.visible(); len(rows) > 0 {
		return rows[a.home.cursor].Name
	}
	return ""
}

func TestHomeShowsServices(t *testing.T) {
	view := onHome(t).View().Content
	for _, want := range []string{
		"Services (3)",
		"storefront-api", "ECS acme-dev", "1/1", "2h ago", "storefront-ap…",
		"ledger-api", "deploying", "0/1", "3m ago", "ledger-api:18",
		"helpdesk-web", "App Runner", "26h ago",
		"Needs attention", "ledger-api: deploy running (3m)",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("Home is missing %q:\n%s", want, view)
		}
	}
}

func TestHomeCursor(t *testing.T) {
	a := onHome(t)
	if got := highlighted(a); got != "storefront-api" {
		t.Fatalf("starts on %q, want the first row, storefront-api", got)
	}
	a, _ = press(t, a, down, down, down) // stops at the last row
	if got := highlighted(a); got != "helpdesk-web" {
		t.Errorf("after 3 downs on %q, want helpdesk-web", got)
	}
	a, _ = press(t, a, runes("k"))
	if got := highlighted(a); got != "ledger-api" {
		t.Errorf("after k on %q, want ledger-api", got)
	}
	a, _ = press(t, a, enter)
	if a.screen != screenService || a.svc.target.Name != "ledger-api" {
		t.Errorf("enter opened %q (screen %d), want the Service screen for ledger-api", a.svc.target.Name, a.screen)
	}
}

func TestHomeFilter(t *testing.T) {
	a, _ := press(t, onHome(t), runes("/"), runes("w"), runes("e"), runes("b"))
	view := a.View().Content
	if !strings.Contains(view, "Services (1 of 3)") || !strings.Contains(view, "filter: web") {
		t.Errorf("filter not shown:\n%s", view)
	}
	if strings.Contains(view, "storefront-api:55") {
		t.Error("a service that does not match is still shown")
	}
	// Typing q into the filter must not quit.
	if _, cmd := press(t, a, runes("q")); isQuit(cmd) {
		t.Error("q quit while typing a filter")
	}
	// enter keeps the filter, then esc clears it, then esc goes to the picker.
	a, _ = press(t, a, enter)
	if a.home.filter != "web" || a.home.filtering {
		t.Errorf("enter: filter %q, filtering %v; want web kept and typing done", a.home.filter, a.home.filtering)
	}
	a, _ = press(t, a, esc)
	if a.home.filter != "" || a.screen != screenHome {
		t.Error("the first esc should clear the filter and stay on Home")
	}
	a, _ = press(t, a, esc)
	if a.screen != screenPicker {
		t.Error("the second esc should go to the picker")
	}
}

func TestHomeListError(t *testing.T) {
	failing := func(context.Context, string) (inventory.Snapshot, error) {
		return inventory.Snapshot{}, errors.New("boom")
	}
	a, _ := press(t, newTestApp().WithList(failing), enter)
	view := a.View().Content
	if !strings.Contains(view, "boom") || !strings.Contains(view, "r try again") {
		t.Errorf("list error not shown:\n%s", view)
	}
}

func TestHomeProblemsAndEmpty(t *testing.T) {
	partial := func(context.Context, string) (inventory.Snapshot, error) {
		return inventory.Snapshot{At: testNow, Problems: []string{"App Runner: not available in this region"}}, nil
	}
	a, _ := press(t, newTestApp().WithList(partial), enter)
	view := a.View().Content
	for _, want := range []string{"No ECS or App Runner services", "Could not read App Runner: not available"} {
		if !strings.Contains(view, want) {
			t.Errorf("Home is missing %q:\n%s", want, view)
		}
	}
}

func TestHomeScrolls(t *testing.T) {
	// 40 services on a 24-line screen: the table scrolls with the cursor.
	many := func(context.Context, string) (inventory.Snapshot, error) {
		snap := inventory.Snapshot{At: testNow}
		for i := range 40 {
			snap.Services = append(snap.Services, inventory.Service{
				Kind: inventory.KindECS, Name: fmt.Sprintf("svc-%02d", i), Cluster: "c", Running: 1, Desired: 1})
		}
		return snap, nil
	}
	a, _ := press(t, newTestApp().WithList(many), enter)
	if h := strings.Count(a.View().Content, "\n") + 1; h > 24 {
		t.Errorf("Home is %d lines, taller than the 24-line screen", h)
	}
	keys := make([]tea.KeyPressMsg, 39)
	for i := range keys {
		keys[i] = down
	}
	a, _ = press(t, a, keys...)
	view := a.View().Content
	if !strings.Contains(view, "svc-39") || strings.Contains(view, "svc-00") {
		t.Errorf("the table did not scroll to the last row:\n%s", view)
	}
}

func TestHomeFitsWidth(t *testing.T) {
	// No line may be wider than the 80-column screen.
	for i, line := range strings.Split(onHome(t).View().Content, "\n") {
		if w := lipgloss.Width(line); w > 80 {
			t.Errorf("line %d is %d columns wide: %q", i, w, line)
		}
	}
}

func TestNoListMeansNoAWSCall(t *testing.T) {
	m, _ := NewApp(testProfiles).WithLookup(fakeLookup).Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	a, _ := press(t, m.(App), enter)
	if !strings.Contains(a.View().Content, "service list is turned off") {
		t.Errorf("want the list turned off:\n%s", a.View().Content)
	}
}

func TestTopBarFitsNarrowScreen(t *testing.T) {
	// The demo top bar at 80 columns, with the environment badge, drops
	// "(made-up data)" and "binnacle", but keeps DEMO, the labels, the
	// region, and the badge.
	a, _ := press(t, newTestApp().WithDemo(), down, enter)
	bar := strings.SplitN(a.View().Content, "\n", 2)[0]
	if w := lipgloss.Width(bar); w > 80 || !strings.Contains(bar, "DEMO · profile acme-dev") ||
		!strings.Contains(bar, "region eu-west-1") || !strings.Contains(ansi.Strip(bar), "DEV") {
		t.Errorf("top bar is %d wide: %q", w, bar)
	}
}

func TestHomeRefreshRereadsDatabases(t *testing.T) {
	// r on Home reads the databases and stacks again too, not only the
	// services: the help says r asks AWS again.
	a := demoHomeOf(t, "acme-main")
	reads := 0
	dbs := a.rf.dbs
	a.rf.dbs = func(ctx context.Context, profile string) (inventory.DatabaseList, error) {
		reads++
		return dbs(ctx, profile)
	}
	a, _ = press(t, a, runes("r"))
	if reads != 1 {
		t.Errorf("r should read the databases again: %d reads", reads)
	}
}

// Needs attention marks each service the way the list does: one mark
// per meaning, as the legend (m in help) says.
func TestAttentionUsesStateMarks(t *testing.T) {
	list := flat(demoHomeOf(t, "acme-dev").View().Content)
	grid := flat(demoHomeOf(t, "acme-main").View().Content)
	for view, wants := range map[string][]string{
		list: {"✘ ledger-api: last deploy failed", "▲ helpdesk-api: 1 of 2 tasks running"},
		grid: {"◐ helpdesk-api-staging: deploy running", "○ reports: paused"},
	} {
		for _, want := range wants {
			if !strings.Contains(view, want) {
				t.Errorf("Needs attention should show %q:\n%s", want, view)
			}
		}
	}
}
