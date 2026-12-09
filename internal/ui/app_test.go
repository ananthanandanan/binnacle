package ui

import (
	"context"
	"errors"
	"image/color"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"

	"github.com/ananthanandanan/binnacle/internal/awsid"
	"github.com/ananthanandanan/binnacle/internal/awsprofile"
	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// Made-up profiles. Not a real setup.
var testProfiles = []awsprofile.Profile{
	{Name: "default", Region: "us-east-1", Kind: awsprofile.KindKeys},
	{Name: "acme-dev", Region: "eu-west-1", Kind: awsprofile.KindSSO},
	{Name: "acme-prod", Region: "", Kind: awsprofile.KindRole},
}

// fakeLookup answers like AWS would, with a made-up account. It never calls
// AWS.
func fakeLookup(_ context.Context, profile string) (awsid.Identity, error) {
	return awsid.Identity{
		Account: "123456789012",
		ARN:     "arn:aws:sts::123456789012:assumed-role/ReadOnly/" + profile,
	}, nil
}

// expiredLookup answers like an expired SSO login.
func expiredLookup(_ context.Context, profile string) (awsid.Identity, error) {
	return awsid.Identity{}, &awsid.Error{
		Summary: "Your SSO login has expired or is missing",
		Fix:     "aws sso login --profile " + profile,
		Err:     errors.New("the SSO session has expired or is invalid"),
	}
}

// testNow is the made-up time the fake list was read.
var testNow = time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)

// fakeList answers like inventory.List would, with made-up services. It
// never calls AWS.
func fakeList(_ context.Context, profile string) (inventory.Snapshot, error) {
	ago := func(d time.Duration) time.Time { return testNow.Add(-d) }
	return inventory.Snapshot{At: testNow, Services: []inventory.Service{
		{Kind: inventory.KindECS, Name: "storefront-api", Cluster: profile, Running: 1, Desired: 1,
			LastDeploy: ago(2 * time.Hour), Version: "storefront-api:55"},
		{Kind: inventory.KindECS, Name: "ledger-api", Cluster: profile, State: inventory.StateDeploying,
			Running: 0, Desired: 1, LastDeploy: ago(3 * time.Minute), Version: "ledger-api:18"},
		{Kind: inventory.KindAppRunner, Name: "helpdesk-web", Running: -1, Desired: -1,
			LastDeploy: ago(26 * time.Hour)},
	}}, nil
}

// newTestApp makes an app with an 80x24 terminal and the fake lookup and
// list.
func newTestApp() App {
	m, _ := NewApp(testProfiles).WithLookup(fakeLookup).WithList(fakeList).WithDetail(fakeDetail).WithLogs(fakeLogs).
		Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return m.(App)
}

// press sends keys to the app, one at a time, and returns the app and the
// last command. Like the real runtime, it runs the commands for the list's
// filter and the account lookup and sends the results back, because both
// happen in the background.
func press(t *testing.T, a App, keys ...tea.KeyPressMsg) (App, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		var m tea.Model
		m, cmd = a.Update(k)
		a = m.(App)
		a = settle(a, cmd)
	}
	return a, cmd
}

// settle runs cmd and sends its results back to the app, and so on for the
// commands those return, like the runtime does: the account lookup is
// followed by the service list.
func settle(a App, cmd tea.Cmd) App {
	for _, msg := range filterResults(cmd) {
		m, next := a.Update(msg)
		a = settle(m.(App), next)
	}
	return a
}

// filterResults runs cmd and returns any list.FilterMatchesMsg,
// identityMsg, servicesMsg, detailMsg, logsMsg, pickListMsg, rightMsg, or
// secretsMsg it produces.
// Commands that wait (like the cursor blink timer) are given up on after a
// short time, since the tests don't need them.
func filterResults(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-done:
	case <-time.After(50 * time.Millisecond):
		return nil
	}
	switch msg := msg.(type) {
	case list.FilterMatchesMsg, identityMsg, servicesMsg, detailMsg, logsMsg, pickListMsg, rightMsg, secretsMsg, serviceSecretsMsg, acrossMsg, acrossSecretsMsg, tasksMsg, twinMsg, watchMsg, resourcesMsg, stackMsg, changesMsg, risksMsg, costMsg, sideMsg, madeMsg:
		return []tea.Msg{msg}
	case tea.BatchMsg:
		var out []tea.Msg
		for _, c := range msg {
			out = append(out, filterResults(c)...)
		}
		return out
	}
	return nil
}

var (
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	down  = tea.KeyPressMsg{Code: tea.KeyDown}
	up    = tea.KeyPressMsg{Code: tea.KeyUp}
	esc   = tea.KeyPressMsg{Code: tea.KeyEscape}
	ctrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
)

// runes is a key press that types one letter, like "q".
func runes(s string) tea.KeyPressMsg {
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

// isQuit reports whether cmd quits the program.
func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestPickerListsProfiles(t *testing.T) {
	view := newTestApp().View().Content
	for _, want := range []string{"Pick an AWS profile", "acme-dev", "SSO · eu-west-1", "no region set", "no profile picked yet"} {
		if !strings.Contains(view, want) {
			t.Errorf("picker view is missing %q", want)
		}
	}
}

func TestEnterPicksHighlightedProfile(t *testing.T) {
	a, _ := press(t, newTestApp(), down, enter)

	got, ok := a.Profile()
	if !ok || got.Name != "acme-dev" {
		t.Fatalf("picked %+v (ok=%v), want acme-dev", got, ok)
	}
	view := a.View().Content
	for _, want := range []string{"profile acme-dev", "region eu-west-1", "account 123456789012",
		"logged in as arn:aws:sts::123456789012:assumed-role/ReadOnly/acme-dev"} {
		if !strings.Contains(view, want) {
			t.Errorf("home view is missing %q:\n%s", want, view)
		}
	}
}

func TestFilterThenPick(t *testing.T) {
	// "/" opens the filter, "prod" narrows the list, the first enter closes
	// the filter box, and the second enter picks.
	a, _ := press(t, newTestApp(), runes("/"), runes("p"), runes("r"), runes("o"), runes("d"), enter, enter)

	got, ok := a.Profile()
	if !ok || got.Name != "acme-prod" {
		t.Fatalf("picked %+v (ok=%v), want acme-prod", got, ok)
	}
}

func TestQWhileFilteringIsText(t *testing.T) {
	// Typing "q" into the filter must not quit.
	_, cmd := press(t, newTestApp(), runes("/"), runes("q"))
	if isQuit(cmd) {
		t.Fatal("q quit while typing a filter")
	}
}

func TestEscGoesBackToPicker(t *testing.T) {
	a, _ := press(t, newTestApp(), enter, esc)
	if _, ok := a.Profile(); ok {
		t.Fatal("still on Home after esc")
	}
	if !strings.Contains(a.View().Content, "Pick an AWS profile") {
		t.Error("picker not shown after esc")
	}
}

func TestStartWithProfile(t *testing.T) {
	// As if run with --profile acme-prod: Home first, and esc opens the
	// picker with acme-prod highlighted.
	a := NewAppWithProfile(testProfiles, testProfiles[2]).WithLookup(fakeLookup)
	m, _ := a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	a = m.(App)
	if got, ok := a.Profile(); !ok || got.Name != "acme-prod" {
		t.Fatalf("started on %+v (ok=%v), want Home with acme-prod", got, ok)
	}
	if !strings.Contains(a.View().Content, "profile acme-prod · account …") {
		t.Error("top bar does not show acme-prod with the account loading")
	}
	// Init starts the lookup.
	a = settle(a, a.Init())
	if !strings.Contains(a.View().Content, "account 123456789012") {
		t.Errorf("account not shown after Init:\n%s", a.View().Content)
	}
	a, _ = press(t, a, esc)
	if item, ok := a.picker.SelectedItem().(profileItem); !ok || item.profile.Name != "acme-prod" {
		t.Errorf("picker highlights %+v, want acme-prod", item.profile)
	}
}

func TestUsesWholeScreen(t *testing.T) {
	if !newTestApp().View().AltScreen {
		t.Error("the view should use the whole terminal (AltScreen)")
	}
}

func TestLightBackground(t *testing.T) {
	// A white background makes the app switch to light colors.
	m, _ := newTestApp().Update(tea.BackgroundColorMsg{Color: color.White})
	if m.(App).isDark {
		t.Error("app still uses dark colors on a white background")
	}
}

func TestQuitKeys(t *testing.T) {
	if _, cmd := press(t, newTestApp(), runes("q")); !isQuit(cmd) {
		t.Error("q on the picker should quit")
	}
	if _, cmd := press(t, newTestApp(), enter, runes("q")); !isQuit(cmd) {
		t.Error("q on Home should quit")
	}
	if _, cmd := press(t, newTestApp(), ctrlC); !isQuit(cmd) {
		t.Error("ctrl+c should quit")
	}
}

func TestExpiredLoginShowsFix(t *testing.T) {
	a := newTestApp().WithLookup(expiredLookup)
	a, _ = press(t, a, down, enter)
	view := a.View().Content
	for _, want := range []string{"account ?", "Your SSO login has expired", "aws sso login --profile acme-dev", "r try again"} {
		if !strings.Contains(view, want) {
			t.Errorf("view is missing %q:\n%s", want, view)
		}
	}
	// After logging in, r looks again.
	a = a.WithLookup(fakeLookup)
	a, _ = press(t, a, runes("r"))
	if !strings.Contains(a.View().Content, "account 123456789012") {
		t.Errorf("r did not look the account up again:\n%s", a.View().Content)
	}
}

func TestLateAnswerForOldProfileIsIgnored(t *testing.T) {
	// Pick acme-dev, then send an answer meant for default, as if it came
	// back late. The top bar must not show it.
	a, _ := press(t, newTestApp(), down, enter)
	m, _ := a.Update(identityMsg{profile: "default", id: awsid.Identity{Account: "999999999999"}})
	if strings.Contains(m.(App).View().Content, "999999999999") {
		t.Error("showed the account of a profile that is not picked")
	}
}

func TestNoLookupMeansNoAWSCall(t *testing.T) {
	// Without WithLookup the app makes no AWS calls.
	m, _ := NewApp(testProfiles).Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	a, _ := press(t, m.(App), enter)
	if !strings.Contains(a.View().Content, "account ?") {
		t.Errorf("want an unknown account:\n%s", a.View().Content)
	}
}

func TestDemoSaysDemo(t *testing.T) {
	if strings.Contains(newTestApp().View().Content, "DEMO") {
		t.Error("a normal run must not say DEMO")
	}
	a := newTestApp().WithDemo()
	if !strings.Contains(a.View().Content, "binnacle DEMO") {
		t.Error("the picker top bar does not say DEMO")
	}
	a, _ = press(t, a, enter)
	if !strings.Contains(a.View().Content, "binnacle DEMO · profile default") {
		t.Errorf("the Home top bar does not say DEMO:\n%s", a.View().Content)
	}
}
