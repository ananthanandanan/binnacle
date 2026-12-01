package ui

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"

	"github.com/ananthanandanan/binnacle/internal/awsprofile"
)

// profileItem shows one profile as a row in the picker.
type profileItem struct{ profile awsprofile.Profile }

func (i profileItem) Title() string       { return i.profile.Name }
func (i profileItem) FilterValue() string { return i.profile.Name }

// Description is the second line of the row, for example "SSO · eu-west-1".
func (i profileItem) Description() string {
	kind := string(i.profile.Kind)
	if i.profile.Kind == awsprofile.KindNone {
		kind = "no login set"
	}
	return kind + " · " + regionText(i.profile.Region)
}

// newPickerList builds the list of profiles, with colors for a dark or light
// terminal.
func newPickerList(profiles []awsprofile.Profile, isDark bool) list.Model {
	items := make([]list.Item, len(profiles))
	for i, p := range profiles {
		items[i] = profileItem{profile: p}
	}

	l := list.New(items, list.NewDefaultDelegate(), 0, 0)
	l.Title = "Pick an AWS profile"
	l.SetStatusBarItemName("profile", "profiles")
	// The app handles q and ctrl+c itself, so the list must not quit on its own.
	l.DisableQuitKeybindings()
	pickKey := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "pick"))
	quitKey := key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit"))
	l.AdditionalShortHelpKeys = func() []key.Binding { return []key.Binding{pickKey, quitKey} }
	l.AdditionalFullHelpKeys = l.AdditionalShortHelpKeys
	setPickerColors(&l, isDark)
	return l
}

// setPickerColors gives the list colors for a dark or light terminal.
func setPickerColors(l *list.Model, isDark bool) {
	l.Styles = list.DefaultStyles(isDark)
	d := list.NewDefaultDelegate()
	d.Styles = list.NewDefaultItemStyles(isDark)
	l.SetDelegate(d)
}

// regionText shows a region, or says none is set.
func regionText(region string) string {
	if region == "" {
		return "no region set"
	}
	return region
}
