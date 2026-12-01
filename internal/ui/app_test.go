package ui

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"

	"github.com/ananthanandanan/binnacle/internal/awsprofile"
)

// Made-up profiles. Not a real setup.
var testProfiles = []awsprofile.Profile{
	{Name: "default", Region: "us-east-1", Kind: awsprofile.KindKeys},
	{Name: "acme-dev", Region: "eu-west-1", Kind: awsprofile.KindSSO},
	{Name: "acme-prod", Region: "", Kind: awsprofile.KindRole},
}

// newTestApp makes an app with an 80x24 terminal.
func newTestApp() App {
	m, _ := NewApp(testProfiles).Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return m.(App)
}

// press sends keys to the app, one at a time, and returns the app and the
// last command. Like the real runtime, it runs the list's filter commands
// and sends the results back, because the list filters in the background.
func press(t *testing.T, a App, keys ...tea.KeyPressMsg) (App, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		var m tea.Model
		m, cmd = a.Update(k)
		a = m.(App)
		for _, msg := range filterResults(cmd) {
			m, _ = a.Update(msg)
			a = m.(App)
		}
	}
	return a, cmd
}

// filterResults runs cmd and returns any list.FilterMatchesMsg it produces.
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
	case list.FilterMatchesMsg:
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
	for _, want := range []string{"profile acme-dev", "region eu-west-1", "account –"} {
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
	m, _ := NewAppWithProfile(testProfiles, testProfiles[2]).Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	a := m.(App)
	if got, ok := a.Profile(); !ok || got.Name != "acme-prod" {
		t.Fatalf("started on %+v (ok=%v), want Home with acme-prod", got, ok)
	}
	if !strings.Contains(a.View().Content, "profile acme-prod") {
		t.Error("top bar does not show acme-prod")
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
