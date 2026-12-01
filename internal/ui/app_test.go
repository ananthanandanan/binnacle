package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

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
func press(t *testing.T, a App, keys ...tea.KeyMsg) (App, tea.Cmd) {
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
	enter = tea.KeyMsg{Type: tea.KeyEnter}
	down  = tea.KeyMsg{Type: tea.KeyDown}
	esc   = tea.KeyMsg{Type: tea.KeyEsc}
)

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

// isQuit reports whether cmd quits the program.
func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestPickerListsProfiles(t *testing.T) {
	view := newTestApp().View()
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
	view := a.View()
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
	if !strings.Contains(a.View(), "Pick an AWS profile") {
		t.Error("picker not shown after esc")
	}
}

func TestQuitKeys(t *testing.T) {
	if _, cmd := press(t, newTestApp(), runes("q")); !isQuit(cmd) {
		t.Error("q on the picker should quit")
	}
	if _, cmd := press(t, newTestApp(), enter, runes("q")); !isQuit(cmd) {
		t.Error("q on Home should quit")
	}
	if _, cmd := press(t, newTestApp(), tea.KeyMsg{Type: tea.KeyCtrlC}); !isQuit(cmd) {
		t.Error("ctrl+c should quit")
	}
}
