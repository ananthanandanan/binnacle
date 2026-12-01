// Package ui holds Binnacle's screens.
package ui

import (
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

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
)

// App is the whole program: which screen is showing and what was picked.
type App struct {
	screen  screen
	picker  list.Model
	profile awsprofile.Profile // the picked profile, once on Home
	width   int
	height  int
	isDark  bool // whether the terminal has a dark background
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
	return a
}

// Profile returns the picked profile, if any.
func (a App) Profile() (awsprofile.Profile, bool) {
	return a.profile, a.screen == screenHome
}

// Init asks the terminal for its background color, so the colors suit it.
func (a App) Init() tea.Cmd { return tea.RequestBackgroundColor }

func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		// The picker gets the whole screen except the one-line top bar.
		a.picker.SetSize(msg.Width, msg.Height-1)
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
			a.profile = item.profile
			a.screen = screenHome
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
		return a.topBar() + "\n" + bodyStyle.Render(
			"Home comes next. For now this only shows the profile you picked.\n\n"+
				hintStyle.Render("esc pick another profile · q quit"))
	default:
		return a.topBar() + "\n" + a.picker.View()
	}
}

// topBar is the line at the top of every screen. Once a profile is picked it
// shows profile, account, and region, so nobody reads production thinking it
// is staging.
func (a App) topBar() string {
	text := "binnacle · no profile picked yet"
	if a.screen == screenHome {
		// The account number needs one AWS call (sts:GetCallerIdentity). That
		// comes in step 4; until then it shows a dash.
		text = "binnacle · profile " + a.profile.Name +
			" · account – · region " + regionText(a.profile.Region)
	}
	return barStyle(a.isDark).Width(max(a.width, lipgloss.Width(text)+2)).Render(text)
}
