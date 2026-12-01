// Package ui holds Binnacle's screens.
package ui

import (
	"context"
	"errors"
	"time"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ananthanandanan/binnacle/internal/awsid"
	"github.com/ananthanandanan/binnacle/internal/awsprofile"
)

// screen says which screen is showing.
type screen int

const (
	screenPicker screen = iota
	screenHome
)

var (
	bodyStyle = lipgloss.NewStyle().Padding(1, 2)
	hintStyle = lipgloss.NewStyle().Faint(true)
	boldStyle = lipgloss.NewStyle().Bold(true)
)

// lookupTimeout is how long to wait for AWS to say which account a profile
// is in.
const lookupTimeout = 15 * time.Second

// LookupFunc finds the account for a profile. The real one is awsid.Lookup;
// tests use a fake so they make no AWS calls.
type LookupFunc func(ctx context.Context, profile string) (awsid.Identity, error)

// identity is what is known about the account of the picked profile.
type identity struct {
	loading bool
	id      awsid.Identity
	err     error
}

// identityMsg is the answer to a lookup, for one profile.
type identityMsg struct {
	profile string
	id      awsid.Identity
	err     error
}

// App is the whole program: which screen is showing and what was picked.
type App struct {
	screen  screen
	picker  list.Model
	profile awsprofile.Profile // the picked profile, once on Home
	width   int
	height  int
	isDark  bool // whether the terminal has a dark background
	lookup  LookupFunc
	ident   identity // the account of the picked profile
	demo    bool     // showing made-up data (--demo)
}

// barStyle is the style of the top bar. The blue is a bit lighter on a light
// background.
func barStyle(isDark bool) lipgloss.Style {
	lightDark := lipgloss.LightDark(isDark)
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(lightDark(lipgloss.Color("#3B5BDB"), lipgloss.Color("#364FC7"))).
		Padding(0, 1)
}

// NewApp starts on the profile picker.
func NewApp(profiles []awsprofile.Profile) App {
	// Assume a dark terminal until the terminal tells us its background.
	return App{screen: screenPicker, picker: newPickerList(profiles, true), isDark: true}
}

// WithLookup sets how the app finds the account of a profile. main passes
// awsid.Lookup; tests pass a fake. Without it, the app makes no AWS calls and
// the account shows as unknown, so tests can never call AWS by accident.
func (a App) WithLookup(f LookupFunc) App {
	a.lookup = f
	return a
}

// WithDemo marks the app as showing made-up data. The top bar then says
// DEMO, so fake data is never taken for a real account.
func (a App) WithDemo() App {
	a.demo = true
	return a
}

// NewAppWithProfile starts on Home with p already picked, for when the
// profile came from --profile or AWS_PROFILE. esc still opens the picker,
// with p highlighted.
func NewAppWithProfile(profiles []awsprofile.Profile, p awsprofile.Profile) App {
	a := NewApp(profiles)
	for i, q := range profiles {
		if q.Name == p.Name {
			a.picker.Select(i)
		}
	}
	a.profile = p
	a.screen = screenHome
	a.ident = identity{loading: true}
	return a
}

// Profile returns the picked profile, if any.
func (a App) Profile() (awsprofile.Profile, bool) {
	return a.profile, a.screen == screenHome
}

// Init asks the terminal for its background color, so the colors suit it.
// If a profile was given, it also starts looking up the account.
func (a App) Init() tea.Cmd {
	if a.screen == screenHome {
		return tea.Batch(tea.RequestBackgroundColor, a.lookupCmd())
	}
	return tea.RequestBackgroundColor
}

// startLookup goes to Home with p and starts looking up its account.
func (a App) startLookup(p awsprofile.Profile) (App, tea.Cmd) {
	a.profile = p
	a.screen = screenHome
	a.ident = identity{loading: true}
	return a, a.lookupCmd()
}

// lookupCmd runs the lookup in the background. The answer comes back to
// Update as an identityMsg.
func (a App) lookupCmd() tea.Cmd {
	name, lookup := a.profile.Name, a.lookup
	if lookup == nil {
		return func() tea.Msg {
			return identityMsg{profile: name, err: errors.New("account lookup is turned off")}
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		id, err := lookup(ctx, name)
		return identityMsg{profile: name, id: id, err: err}
	}
}

func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		// The picker gets the whole screen except the one-line top bar.
		a.picker.SetSize(msg.Width, msg.Height-1)
		return a, nil

	case identityMsg:
		// Ignore an answer for a profile that is no longer picked.
		if a.screen == screenHome && msg.profile == a.profile.Name {
			a.ident = identity{id: msg.id, err: msg.err}
		}
		return a, nil

	case tea.BackgroundColorMsg:
		a.isDark = msg.IsDark()
		setPickerColors(&a.picker, a.isDark)
		return a, nil

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return a, tea.Quit
		}
		switch a.screen {
		case screenPicker:
			return a.updatePicker(msg)
		case screenHome:
			return a.updateHome(msg)
		}
	}

	if a.screen == screenPicker {
		var cmd tea.Cmd
		a.picker, cmd = a.picker.Update(msg)
		return a, cmd
	}
	return a, nil
}

func (a App) updatePicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// While typing a filter, every key goes to the filter box.
	if a.picker.SettingFilter() {
		var cmd tea.Cmd
		a.picker, cmd = a.picker.Update(msg)
		return a, cmd
	}
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "enter":
		if item, ok := a.picker.SelectedItem().(profileItem); ok {
			return a.startLookup(item.profile)
		}
		return a, nil
	}
	var cmd tea.Cmd
	a.picker, cmd = a.picker.Update(msg)
	return a, cmd
}

func (a App) updateHome(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "esc":
		a.screen = screenPicker
		a.ident = identity{}
	case "r":
		// Try again, for example after running aws sso login.
		if !a.ident.loading {
			return a.startLookup(a.profile)
		}
	}
	return a, nil
}

func (a App) View() tea.View {
	v := tea.NewView(a.content())
	// AltScreen uses the whole terminal and puts it back as it was on exit.
	v.AltScreen = true
	return v
}

// content is the text of the screen that is showing.
func (a App) content() string {
	switch a.screen {
	case screenHome:
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.homeBody())
	default:
		return a.topBar() + "\n" + a.picker.View()
	}
}

// topBar is the line at the top of every screen. Once a profile is picked it
// shows profile, account, and region, so nobody reads production thinking it
// is staging.
func (a App) topBar() string {
	brand := "binnacle"
	if a.demo {
		brand = "binnacle DEMO (made-up data)"
	}
	text := brand + " · no profile picked yet"
	if a.screen == screenHome {
		text = brand + " · profile " + a.profile.Name +
			" · account " + a.accountText() + " · region " + regionText(a.profile.Region)
	}
	return barStyle(a.isDark).Width(max(a.width, lipgloss.Width(text)+2)).Render(text)
}

// accountText is the account part of the top bar.
func (a App) accountText() string {
	switch {
	case a.ident.loading:
		return "…"
	case a.ident.err != nil:
		return "?"
	}
	return a.ident.id.Account
}

// homeBody is the Home screen for now: who you are logged in as, or why the
// lookup failed and how to fix it.
func (a App) homeBody() string {
	keys := "esc pick another profile · q quit"
	var body string
	switch {
	case a.ident.loading:
		body = "Looking up the account…"
	case a.ident.err != nil:
		var e *awsid.Error
		if errors.As(a.ident.err, &e) {
			body = boldStyle.Render(e.Summary+".") + "\n\n"
			if e.Fix != "" {
				body += "To fix it, run this in another terminal:\n\n    " + boldStyle.Render(e.Fix) + "\n\n"
			}
			body += hintStyle.Render("Details: " + e.Err.Error())
		} else {
			body = boldStyle.Render("Could not look up the account.") + "\n\n" + hintStyle.Render(a.ident.err.Error())
		}
		keys = "r try again · " + keys
	default:
		body = "Logged in as " + a.ident.id.ARN + "\n\n" +
			"Home comes next. For now this only shows who you are logged in as."
	}
	return body + "\n\n" + hintStyle.Render(keys)
}
