package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/demo"
)

var tab = tea.KeyPressMsg{Code: tea.KeyTab}

// demoOn opens storefront-api in profile on the demo data.
func demoOn(t *testing.T, profile string) App {
	t.Helper()
	var p int
	for i, q := range demo.Profiles() {
		if q.Name == profile {
			p = i
		}
	}
	m, _ := NewApp(demo.Profiles()).WithLookup(demo.Lookup).WithList(demo.List).WithDetail(demo.Detail).WithSecrets(demo.Secret).WithLogs(demo.Logs).WithTasks(demo.Tasks).WithRollout(demo.Rollout).WithStacks(demo.Stacks, demo.StackOf).WithDatabases(demo.Databases).WithSecretNames(demo.SecretNames).WithChanges(demo.Changes).WithScans(demo.Scans).WithCost(demo.Cost).
		Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	a := m.(App)
	for range p {
		a, _ = press(t, a, down)
	}
	a, _ = press(t, a, enter, runes("/"))
	for _, r := range "storefront-api" {
		a, _ = press(t, a, runes(string(r)))
	}
	a, _ = press(t, a, enter, enter)
	if a.screen != screenService || a.svc.target.Name != "storefront-api" || a.svc.loading {
		t.Fatalf("not on storefront-api: screen %v, %+v", a.screen, a.svc.target)
	}
	return a
}

func TestDiffFlow(t *testing.T) {
	a, _ := press(t, demoOn(t, "acme-staging"), runes("d"))
	if a.screen != screenPick || a.diff.profile != "acme-prod" {
		t.Fatalf("d should pick from the next profile: screen %v, profile %q", a.screen, a.diff.profile)
	}
	if got := a.diff.pickVisible()[a.diff.cursor].Name; got != "storefront-api" {
		t.Errorf("the cursor should start on the same name, is on %s", got)
	}

	a, _ = press(t, a, enter)
	view := ansi.Strip(a.View().Content)
	if a.screen != screenDiff {
		t.Fatalf("enter should compare:\n%s", view)
	}
	for _, want := range []string{"left  storefront-api (acme-staging)", "right  storefront-api (acme-prod)",
		"MAPS_API_KEY", "! same secret", "! same value", "◀ left only", "▶ right only", "hide same: on",
		"same secret in both", "≠ other secret", "≠ different"} {
		if !strings.Contains(view, want) {
			t.Errorf("diff is missing %q:\n%s", want, view)
		}
	}
	// Rows that need a look come first, and plain same rows are hidden.
	if a.diff.shownRows()[0].Name != "MAPS_API_KEY" || strings.Contains(view, "LOG_LEVEL") {
		t.Errorf("wrong rows:\n%s", view)
	}
	checkFits(t, "diff", view)
	if !strings.Contains(view, "DB_PASSWORD           secret …taging    secret …t/prod    ≠ other secret") {
		t.Errorf("two different secrets should say other secret:\n%s", view)
	}

	a, _ = press(t, a, runes("h"))
	if a.diff.hideSame || !strings.Contains(a.View().Content, "hide same: off") {
		t.Errorf("h should show the same rows")
	}
	if len(a.diff.shownRows()) != len(a.diff.rows) {
		t.Errorf("h: %d of %d rows shown", len(a.diff.shownRows()), len(a.diff.rows))
	}

	// p picks again, starting where the last pick was.
	a, _ = press(t, a, runes("p"))
	if a.screen != screenPick || a.diff.profile != "acme-prod" || a.diff.pickVisible()[a.diff.cursor].Name != "storefront-api" {
		t.Errorf("p: screen %v profile %s", a.screen, a.diff.profile)
	}
	// tab goes round the profiles.
	a, _ = press(t, a, tab)
	if a.diff.profile != demo.ExpiredProfile {
		t.Errorf("tab: profile %s", a.diff.profile)
	}
	if a.diff.err == nil || !strings.Contains(a.View().Content, "Something went wrong") {
		t.Errorf("a profile that cannot be read should say so:\n%s", a.View().Content)
	}
	a, _ = press(t, a, tab, tab) // acme-main, then round
	if a.diff.profile != "acme-dev" || a.diff.err != nil {
		t.Errorf("tab: profile %s, %v", a.diff.profile, a.diff.err)
	}

	// esc goes back to the diff p was pressed on, as it was, then to the
	// Service screen, still open.
	a, _ = press(t, a, esc)
	if a.screen != screenDiff || a.diff.right.Name != "storefront-api" || a.diff.rightFrom != "acme-prod" || len(a.diff.rows) == 0 {
		t.Errorf("esc on a pick opened with p should go back to the diff: screen %v, right %s in %s", a.screen, a.diff.right.Name, a.diff.rightFrom)
	}
	a, _ = press(t, a, esc)
	if a.screen != screenService || a.svc.target.Name != "storefront-api" {
		t.Errorf("esc: screen %v", a.screen)
	}
}

func TestDiffCopyAndHelp(t *testing.T) {
	a, _ := press(t, demoOn(t, "acme-staging"), runes("d"), enter)
	a, cmd := press(t, a, runes("c"))
	if cmd == nil || !strings.Contains(a.diff.note, "Copied 4 commands") {
		t.Errorf("c: note %q", a.diff.note)
	}
	cmds := strings.Join(a.diffCommands(), "\n")
	if !strings.Contains(cmds, "--profile acme-staging") || !strings.Contains(cmds, "--profile acme-prod") {
		t.Errorf("commands should read both sides:\n%s", cmds)
	}

	a, _ = press(t, a, runes("?"))
	view := a.View().Content
	if !a.help || !strings.Contains(view, "Keys on the Settings diff") || !strings.Contains(view, "never shown") {
		t.Errorf("? on the diff:\n%s", view)
	}
	checkFits(t, "diff help", view)
	a, _ = press(t, a, esc, runes("p"), runes("?"))
	if !a.help || !strings.Contains(a.View().Content, "Keys on the pick screen") {
		t.Errorf("? on the pick screen:\n%s", a.View().Content)
	}
}

func TestDiffPickFilter(t *testing.T) {
	a, _ := press(t, demoOn(t, "acme-dev"), runes("d"), runes("/"), runes("w"), runes("?"))
	if a.help || a.diff.filter != "w?" {
		t.Errorf("? while filtering should be typed: filter %q", a.diff.filter)
	}
	a, _ = press(t, a, tea.KeyPressMsg{Code: tea.KeyBackspace}, runes("e"), runes("b"), enter)
	for _, s := range a.diff.pickVisible() {
		if !strings.Contains(s.Name, "web") {
			t.Errorf("filter web shows %s", s.Name)
		}
	}
	a, _ = press(t, a, esc, esc)
	if a.screen != screenService {
		t.Errorf("esc clears the filter, then goes back: screen %v", a.screen)
	}
}

// TestDiffNeverShowsSecrets checks that no plain value that looks secret
// reaches the screen. The demo's values are made up, but are treated as
// real.
func TestDiffNeverShowsSecrets(t *testing.T) {
	a, _ := press(t, demoOn(t, "acme-staging"), runes("d"), enter, runes("h"))
	var view strings.Builder
	for range a.diff.rows {
		view.WriteString(ansi.Strip(a.View().Content))
		a, _ = press(t, a, down)
	}
	for _, secret := range []string{"whsec", "made-up-pass", "stagingkey", "prodkey"} {
		if strings.Contains(view.String(), secret) {
			t.Errorf("the screen shows %q", secret)
		}
	}
}

// checkFits fails if view is bigger than the 80x24 test screen.
func checkFits(t *testing.T, name, view string) {
	t.Helper()
	if h := lipgloss.Height(view); h > 24 {
		t.Errorf("%s is %d lines, taller than the 24-line screen:\n%s", name, h, view)
	}
	for _, l := range strings.Split(view, "\n") {
		if w := lipgloss.Width(l); w > 80 {
			t.Errorf("%s has a line %d wide: %q", name, w, l)
		}
	}
}

// A profile that holds the same product in another environment: d picks
// from it, on the twin, not from the next profile.
func TestDiffPicksHereWhenTwinHere(t *testing.T) {
	a := openNamed(t, demoHomeOf(t, "acme-main"), "storefront-staging-api")
	a, _ = press(t, a, runes("d"))
	if a.screen != screenPick || a.diff.profile != "acme-main" {
		t.Fatalf("d should pick from this profile: screen %v, profile %q", a.screen, a.diff.profile)
	}
	if got := a.diff.pickVisible()[a.diff.cursor].Name; got != "storefront-prod-api" {
		t.Errorf("the cursor should start on the twin, is on %s", got)
	}

	// No twin here: the next profile, as before.
	a = openNamed(t, demoHomeOf(t, "acme-main"), "ledger-worker")
	a, _ = press(t, a, runes("d"))
	if a.diff.profile != "acme-dev" {
		t.Errorf("with no twin here, d should pick from the next profile, is on %q", a.diff.profile)
	}
}
