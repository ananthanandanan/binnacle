// Package ui holds Binnacle's screens.
package ui

import (
	"context"
	"errors"
	"time"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/awsid"
	"github.com/ananthanandanan/binnacle/internal/awsprofile"
	"github.com/ananthanandanan/binnacle/internal/cache"
	"github.com/ananthanandanan/binnacle/internal/changes"
	"github.com/ananthanandanan/binnacle/internal/cost"
	"github.com/ananthanandanan/binnacle/internal/groups"
	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/risks"
	"github.com/ananthanandanan/binnacle/internal/secrets"
)

// screen says which screen is showing.
type screen int

const (
	screenPicker screen = iota
	screenHome
	screenService
	screenLogs
	screenPick      // pick the service to compare settings with
	screenDiff      // the Settings diff
	screenAcross    // one app in every environment
	screenTasks     // the tasks of one ECS service
	screenWatch     // Deploy watch: one ECS service's rollout
	screenResources // stacks, databases, or secret names
	screenChanges   // Who changed what
	screenGroups    // how services are sorted into products and environments
	screenRisks     // Risks and cost
)

var (
	bodyStyle = lipgloss.NewStyle().Padding(1, 2)
	hintStyle = lipgloss.NewStyle().Faint(true)
	boldStyle = lipgloss.NewStyle().Bold(true)
)

// lookupTimeout is how long to wait for AWS to say which account a profile
// is in.
const lookupTimeout = 15 * time.Second

// backTo is where esc goes from a screen opened on screen s: back to s
// when s keeps its state while away, else Home.
func backTo(s screen) screen {
	switch s {
	case screenService, screenResources, screenRisks, screenGroups, screenChanges:
		return s
	}
	return screenHome
}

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
	region  string // the region picked with :region, if any
	id      awsid.Identity
	err     error
	fresh   bool // the lookup skipped the cache, so the list should too
}

// cacheContext marks ctx to skip the cache when fresh is true.
func cacheContext(ctx context.Context, fresh bool) context.Context {
	if fresh {
		return cache.Fresh(ctx)
	}
	return ctx
}

// App is the whole program: which screen is showing and what was picked.
type App struct {
	screen  screen
	picker  list.Model
	profile awsprofile.Profile // the picked profile, once on Home
	// region is a region picked with :region for this profile, or "" to
	// use the profile's own. profile.Region then shows the picked one.
	region string
	width  int
	height int
	isDark bool // whether the terminal has a dark background
	lookup LookupFunc
	ident  identity      // the account of the picked profile
	demo   bool          // showing made-up data (--demo)
	home   home          // the Home screen's service list
	svc    serviceView   // the Service screen
	logs   logView       // the Logs screen
	diff   diffView      // the pick and Settings diff screens
	across acrossView    // the every-environment view
	tasks  tasksView     // the Tasks screen
	watch  watchView     // Deploy watch
	res    resourcesView // the stacks, databases, or secret names list
	rf     resourceFuncs // how those lists are read
	chg    changesView   // Who changed what
	// readChanges reads CloudTrail's write actions.
	readChanges changes.ReadFunc
	rk          risksView            // Risks and cost
	readScans   risks.ScansFunc      // reads image scan results
	readCost    cost.ReadFunc        // reads cost: billed, so only after a yes
	costs       map[string]costState // cost read for each profile, kept until quit
	billedOK    map[string]bool      // billed lists said yes to, by billedKey, until quit
	cfg         groups.Config        // the .binnacle.yaml, if any
	grp         groupsView           // :groups
	sorted      *sortCache           // the last Sorter made, shared by copies of App
	side        sideData             // databases and stacks for the Service screen's product
	// readSecret reads a secret for the Wiring check (v on the diff).
	readSecret secrets.ReadFunc
	help       bool        // showing the keys for the current screen
	marks      bool        // in help: showing what the marks mean
	pal        paletteView // the : command palette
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
	return App{screen: screenPicker, picker: newPickerList(profiles, true), isDark: true, sorted: &sortCache{}}
}

// WithLookup sets how the app finds the account of a profile. main passes
// awsid.Lookup; tests pass a fake. Without it, the app makes no AWS calls and
// the account shows as unknown, so tests can never call AWS by accident.
func (a App) WithLookup(f LookupFunc) App {
	a.lookup = f
	return a
}

// WithList sets how the app reads the services for Home. main passes
// inventory.List; demo mode and tests pass made-up ones. Without it, Home
// lists nothing and makes no AWS calls.
func (a App) WithList(f inventory.ListFunc) App {
	a.home.list = f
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
	return a.profile, a.screen != screenPicker
}

// Init asks the terminal for its background color, so the colors suit it.
// If a profile was given, it also starts looking up the account.
func (a App) Init() tea.Cmd {
	if a.screen == screenHome {
		return tea.Batch(tea.RequestBackgroundColor, a.lookupCmd(false))
	}
	return tea.RequestBackgroundColor
}

// startLookup goes to Home with p and starts looking up its account. fresh
// skips answers kept in the cache, for the r (refresh) key.
func (a App) startLookup(p awsprofile.Profile, fresh bool) (App, tea.Cmd) {
	a.profile = p
	a.screen = screenHome
	a.ident = identity{loading: true}
	a.home = a.home.reset()
	return a, a.lookupCmd(fresh)
}

// lookupCmd runs the lookup in the background. The answer comes back to
// Update as an identityMsg.
func (a App) lookupCmd(fresh bool) tea.Cmd {
	name, lookup, region := a.profile.Name, a.pin().lookup(a.lookup), a.region
	if lookup == nil {
		return func() tea.Msg {
			return identityMsg{profile: name, err: errors.New("account lookup is turned off")}
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		id, err := lookup(cacheContext(ctx, fresh), name)
		return identityMsg{profile: name, region: region, id: id, err: err, fresh: fresh}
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
		if a.screen == screenHome && msg.profile == a.profile.Name && msg.region == a.region {
			a.ident = identity{id: msg.id, err: msg.err}
			// Logged in: now read the services.
			if msg.err == nil {
				a.home.loading = true
				return a, a.home.listCmd(a.pin(), msg.fresh)
			}
		}
		return a, nil

	case servicesMsg:
		if a.screen == screenHome && msg.profile == a.profile.Name && msg.region == a.region {
			a.home = a.home.loaded(msg)
			if msg.err == nil {
				envs := 0
				for _, e := range a.homeEnvs() {
					if e != unknownEnv {
						envs++
					}
				}
				a.home = a.home.useGrid(envs)
				// The databases and stacks, for the grid's db parts and
				// Needs attention: once per profile and region, and again
				// on r.
				return a.sideCmd(msg.fresh)
			}
		}
		return a, nil

	case detailMsg:
		// Ignore an answer for a service that is no longer open. It still
		// counts while another screen opened from it shows (h, l, t, …):
		// esc comes back to it, and it must not stay on "Reading…".
		if a.svc.loading && msg.profile == a.profile.Name && sameService(msg.target, a.svc.target) {
			a = a.loadedDetail(msg)
		}
		return a, nil

	case logsMsg:
		// Ignore an answer for logs that are no longer open.
		if a.screen == screenLogs && msg.gen == a.logs.gen {
			return a.loadedLogs(msg)
		}
		return a, nil

	case pickListMsg:
		if a.screen == screenPick && msg.profile == a.diff.profile {
			a = a.loadedPick(msg)
		}
		return a, nil

	case rightMsg:
		if a.screen == screenDiff && msg.profile == a.diff.rightFrom && sameService(msg.target, a.diff.right) {
			a = a.loadedRight(msg)
		}
		return a, nil

	case secretsMsg:
		if a.screen == screenDiff && a.diff.waiting && msg.profile == a.diff.rightFrom && sameService(msg.target, a.diff.right) {
			a = a.loadedSecrets(msg)
		}
		return a, nil

	case acrossMsg:
		if a.screen == screenAcross && msg.gen == a.across.gen {
			a = a.loadedAcross(msg)
		}
		return a, nil

	case acrossSecretsMsg:
		if a.screen == screenAcross && msg.gen == a.across.gen && a.across.waiting {
			a = a.loadedAcrossSecrets(msg)
		}
		return a, nil

	case serviceSecretsMsg:
		if a.svc.waiting && msg.profile == a.profile.Name && sameService(msg.target, a.svc.target) {
			a = a.loadedServiceSecrets(msg)
		}
		return a, nil

	case tasksMsg:
		if a.screen == screenTasks && msg.profile == a.profile.Name && sameService(msg.target, a.svc.target) {
			a = a.loadedTasks(msg)
		}
		return a, nil

	case watchMsg:
		if a.screen == screenWatch && msg.gen == a.watch.gen {
			return a.loadedWatch(msg)
		}
		return a, nil

	case resourcesMsg:
		if a.screen == screenResources && msg.gen == a.res.gen {
			a = a.loadedResources(msg)
		}
		return a, nil

	case risksMsg:
		if a.screen == screenRisks && msg.gen == a.rk.gen {
			a = a.loadedRisks(msg)
		}
		return a, nil

	case costMsg:
		// Kept whatever screen shows: it was paid for.
		return a.loadedCost(msg), nil

	case changesMsg:
		if a.screen == screenChanges && msg.gen == a.chg.gen {
			a = a.loadedChanges(msg)
		}
		return a, nil

	case sideMsg:
		if msg.key == a.side.key {
			a.side.dbs, a.side.stacks, a.side.parts, a.side.loading = msg.dbs, msg.stacks, msg.parts, false
			a.side.exports, a.side.imports = msg.exports, msg.imports
		}
		return a.madeCmd()

	case madeMsg:
		return a.loadedMade(msg), nil

	case stackMsg:
		if a.screen == screenService && msg.profile == a.profile.Name && sameService(msg.target, a.svc.target) {
			a.svc.stack, a.svc.stackFound, a.svc.stackErr, a.svc.stackLoading = msg.stack, msg.found, msg.err, false
			return a.madeCmd()
		}
		return a, nil

	case watchTickMsg:
		if a.screen == screenWatch && msg.gen == a.watch.gen && !a.watch.loading {
			a.watch.loading = true
			return a, a.watchCmd()
		}
		return a, nil

	case twinMsg:
		if a.screen == screenLogs && msg.gen == a.logs.gen {
			return a.loadedTwin(msg)
		}
		return a, nil

	case logTickMsg:
		if a.screen == screenLogs && msg.gen == a.logs.gen && a.logs.follow {
			return a, a.poll()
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
		if a.pal.open {
			return a.updatePalette(msg)
		}
		if a.help || (msg.String() == "?" && a.canHelp()) {
			return a.updateHelp(msg)
		}
		if msg.String() == ":" && a.canPalette() {
			a.pal = paletteView{open: true}
			return a, nil
		}
		switch a.screen {
		case screenPicker:
			return a.updatePicker(msg)
		case screenHome:
			return a.updateHome(msg)
		case screenService:
			return a.updateService(msg)
		case screenLogs:
			return a.updateLogs(msg)
		case screenPick:
			return a.updatePick(msg)
		case screenDiff:
			return a.updateDiff(msg)
		case screenAcross:
			return a.updateAcross(msg)
		case screenTasks:
			return a.updateTasks(msg)
		case screenWatch:
			return a.updateWatch(msg)
		case screenResources:
			return a.updateResources(msg)
		case screenChanges:
			return a.updateChanges(msg)
		case screenRisks:
			return a.updateRisks(msg)
		case screenGroups:
			return a.updateGroups(msg)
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
			a.region = ""
			return a.startLookup(item.profile, false)
		}
		return a, nil
	}
	var cmd tea.Cmd
	a.picker, cmd = a.picker.Update(msg)
	return a, cmd
}

func (a App) View() tea.View {
	v := tea.NewView(a.content())
	// AltScreen uses the whole terminal and puts it back as it was on exit.
	v.AltScreen = true
	return v
}

// content is the text of the screen that is showing.
func (a App) content() string {
	if a.pal.open {
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.paletteBody())
	}
	if a.help {
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.helpBody())
	}
	switch a.screen {
	case screenHome:
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.homeBody())
	case screenService:
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.serviceBody())
	case screenLogs:
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.logsBody())
	case screenPick:
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.pickBody())
	case screenDiff:
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.diffBody())
	case screenAcross:
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.acrossBody())
	case screenTasks:
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.tasksBody())
	case screenWatch:
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.watchBody())
	case screenResources:
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.resourcesBody())
	case screenChanges:
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.changesBody())
	case screenRisks:
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.risksBody())
	case screenGroups:
		return a.topBar() + "\n" + bodyStyle.Width(max(a.width, 20)).Render(a.groupsBody())
	default:
		return a.topBar() + "\n" + a.picker.View()
	}
}

// logsElsewhere is the profile whose logs show, when t opened another
// profile's logs.
func (a App) logsElsewhere() (awsprofile.Profile, bool) {
	if a.screen != screenLogs || a.logs.profile == "" || a.logs.profile == a.profile.Name {
		return awsprofile.Profile{}, false
	}
	for _, p := range a.profiles() {
		if p.Name == a.logs.profile {
			return p, true
		}
	}
	return awsprofile.Profile{Name: a.logs.profile}, true
}

// topBar is the line at the top of every screen. Once a profile is picked it
// shows profile, account, and region, so nobody reads production thinking it
// is staging.
func (a App) topBar() string {
	brand, short := "binnacle", "binnacle"
	if a.demo {
		brand, short = "binnacle DEMO (made-up data)", "binnacle DEMO"
	}
	// Longest first. On a narrow screen, use the first that fits, so the
	// account and region are never cut off.
	texts := []string{brand + " · no profile picked yet"}
	if p, ok := a.logsElsewhere(); ok {
		// Logs from another profile (t): say whose they are, never the
		// account of the profile Home is on.
		labeled := "logs from profile " + p.Name + " · region " + regionText(p.Region) + " · Home is on " + a.profile.Name
		texts = []string{brand + " · " + labeled, short + " · " + labeled,
			short + " · logs from " + p.Name + " · " + regionText(p.Region)}
	} else if a.screen != screenPicker {
		account, region := a.accountText(), regionText(a.profile.Region)
		labeled := "profile " + a.profile.Name + " · account " + account + " · region " + region
		bare := labeled // without "binnacle", but never without DEMO
		if a.demo {
			bare = "DEMO · " + labeled
		}
		texts = []string{
			brand + " · " + labeled,
			short + " · " + labeled,
			bare,
			short + " · " + a.profile.Name + " · " + account + " · " + region,
		}
	}
	// The environment badges go at the right end. They are never left out:
	// on a narrow screen they shorten to 4 letters, then the text is cut.
	for _, short := range []bool{false, true} {
		badges := a.badges(short)
		room := a.width
		if badges != "" {
			room -= lipgloss.Width(badges) + 1
		}
		for _, t := range texts {
			if lipgloss.Width(t)+2 <= room {
				return a.withBadges(t, room, badges)
			}
		}
	}
	badges := a.badges(true)
	room := a.width
	if badges != "" {
		room -= lipgloss.Width(badges) + 1
	}
	text := ansi.Truncate(texts[len(texts)-1], max(1, room-2), "…")
	return a.withBadges(text, max(room, lipgloss.Width(text)+2), badges)
}

// withBadges is the top bar: text on the bar color, room wide, then the
// badges.
func (a App) withBadges(text string, room int, badges string) string {
	bar := barStyle(a.isDark).Width(room).Render(text)
	if badges == "" {
		return bar
	}
	return bar + " " + badges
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
