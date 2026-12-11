package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
	"github.com/ananthanandanan/binnacle/internal/awsid"
	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// home is the Home screen: every service the profile can see, and what
// needs attention.
type home struct {
	list      inventory.ListFunc
	loading   bool
	snap      inventory.Snapshot
	err       error
	cursor    int    // the highlighted row, counted in the filtered list
	filter    string // only rows containing this text are shown
	filtering bool   // typing into the filter
	note      string // a one-line message
	grid      gridView
}

// servicesMsg is the answer to a list, for one profile.
type servicesMsg struct {
	profile string
	region  string // the region picked with :region, if any
	snap    inventory.Snapshot
	err     error
	fresh   bool // read for r: what is read after it skips the cache too
}

// reset clears the list, keeping how it is read.
func (h home) reset() home {
	return home{list: h.list, grid: gridView{on: h.grid.on, chosen: h.grid.chosen}}
}

// listCmd reads the services in the background. The answer comes back to
// Update as a servicesMsg. fresh skips answers kept in the cache.
func (h home) listCmd(pin regionPin, fresh bool) tea.Cmd {
	profile, region, list := pin.profile, pin.region, pin.list(h.list)
	if list == nil {
		return func() tea.Msg {
			return servicesMsg{profile: profile, region: region, err: errors.New("service list is turned off")}
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		snap, err := list(cacheContext(ctx, fresh), profile)
		return servicesMsg{profile: profile, region: region, snap: snap, err: err, fresh: fresh}
	}
}

// loaded stores a list answer.
func (h home) loaded(msg servicesMsg) home {
	h.loading = false
	h.snap, h.err = msg.snap, msg.err
	h.cursor = min(h.cursor, max(0, len(h.visible())-1))
	return h
}

// visible is the services that match the filter.
func (h home) visible() []inventory.Service {
	if h.filter == "" {
		return h.snap.Services
	}
	want := strings.ToLower(h.filter)
	var out []inventory.Service
	for _, s := range h.snap.Services {
		text := strings.ToLower(s.Name + " " + s.Cluster + " " + string(s.Kind) + " " + s.State.String())
		if strings.Contains(text, want) {
			out = append(out, s)
		}
	}
	return out
}

func (a App) updateHome(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	h := &a.home
	h.note = ""

	// While typing a filter, keys go into the filter.
	if h.filtering {
		switch msg.String() {
		case "esc":
			h.filtering, h.filter = false, ""
		case "enter":
			h.filtering = false
		case "backspace":
			if r := []rune(h.filter); len(r) > 0 {
				h.filter = string(r[:len(r)-1])
			}
		default:
			if msg.Text != "" {
				h.filter += msg.Text
			}
		}
		h.cursor = 0
		return a, nil
	}

	if msg.String() == "tab" {
		h.grid.on, h.grid.chosen = !h.grid.on, true
		return a, nil
	}
	if h.grid.on && a.ident.err == nil && !h.loading && h.err == nil {
		app, cmd, ok := a.updateGrid(msg)
		if ok {
			return app, cmd
		}
		a = app // the grid may have handed over to the list
		h = &a.home
	}

	rows := len(h.visible())
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "esc":
		if h.filter != "" {
			h.filter, h.cursor = "", 0
			return a, nil
		}
		a.screen = screenPicker
		a.ident = identity{}
		a.home = a.home.reset()
	case "r":
		// Read everything again, for example after running aws sso login.
		if !a.ident.loading && !h.loading {
			return a.startLookup(a.profile, true)
		}
	case "/":
		if a.ident.err == nil && !h.loading && h.err == nil {
			h.filtering = true
		}
	case "up", "k":
		h.cursor = max(0, h.cursor-1)
	case "down", "j":
		h.cursor = min(max(0, rows-1), h.cursor+1)
	case "home", "g":
		h.cursor = 0
	case "end", "G":
		h.cursor = max(0, rows-1)
	case "enter":
		if rows > 0 {
			return a.openService(h.visible()[h.cursor], false)
		}
	}
	return a, nil
}

// homeBody is the Home screen below the top bar.
func (a App) homeBody() string {
	keys := "esc pick another profile · q quit"
	switch {
	case a.ident.loading:
		return "Looking up the account…\n\n" + hintStyle.Render(keys)
	case a.ident.err != nil:
		return errorText(a.ident.err) + "\n\n" + hintStyle.Render("r try again · "+keys)
	case a.home.loading:
		return "Reading services…\n\n" + hintStyle.Render(keys)
	case a.home.err != nil:
		return errorText(a.home.err) + "\n\n" + hintStyle.Render("r try again · "+keys)
	}
	if a.home.grid.on && !a.home.filtering && a.home.filter == "" {
		return a.gridScreen()
	}
	return a.serviceScreen()
}

// errorText shows an error in plain words, with the fix when there is one.
func errorText(err error) string {
	var e *awsid.Error
	if !errors.As(err, &e) {
		return boldStyle.Render("Something went wrong.") + "\n\n" + hintStyle.Render(err.Error())
	}
	text := boldStyle.Render(e.Summary+".") + "\n\n"
	if e.Fix != "" {
		text += "To fix it, run this in another terminal:\n\n    " + boldStyle.Render(e.Fix) + "\n\n"
	}
	return text + hintStyle.Render("Details: "+e.Err.Error())
}

// serviceScreen is the service table, "Needs attention", and the keys.
func (a App) serviceScreen() string {
	h := a.home
	all, shown := h.snap.Services, h.visible()

	var b strings.Builder
	title := fmt.Sprintf("Services (%d)", len(all))
	if h.filter != "" || h.filtering {
		title = fmt.Sprintf("Services (%d of %d)", len(shown), len(all))
	}
	b.WriteString(boldStyle.Render(title))
	if h.filtering || h.filter != "" {
		cursor := ""
		if h.filtering {
			cursor = "▏"
		}
		b.WriteString("   filter: " + h.filter + cursor)
	}
	b.WriteString("\n\n")

	// What goes under the table, so the table knows how much room it has.
	var below strings.Builder
	if alerts := inventory.Attention(all, h.snap.At); len(alerts) > 0 {
		below.WriteString(boldStyle.Render("Needs attention") + "\n")
		for _, al := range alerts {
			mark := a.colored("●", colorInfo)
			if al.Urgent {
				mark = a.colored("▲", colorBad)
			}
			below.WriteString(mark + " " + al.Service + ": " + al.Text + "\n")
		}
	}
	for _, p := range h.snap.Problems {
		below.WriteString(hintStyle.Render("Could not read "+p) + "\n")
	}
	if a.profile.Region == "" {
		below.WriteString(hintStyle.Render("This profile has no region set, so this is "+awscfg.DefaultRegion+".") + "\n")
	}
	below.WriteString(hintStyle.Render("logged in as "+a.ident.id.ARN) + "\n")
	if h.note != "" {
		below.WriteString("\n" + h.note + "\n")
	}
	keys := "↑↓ move · / filter · enter open · r refresh · esc profiles · ? help · q quit"
	if len(a.homeEnvs()) > 1 {
		keys = "↑↓ move · / filter · enter open · tab grid · r refresh · esc profiles · ? help"
	}
	if h.filtering {
		keys = "type to filter · enter keep filter · esc clear"
	}
	below.WriteString("\n" + hintStyle.Render(keys))

	// Room for rows: the screen minus the top bar, the body padding, the
	// title, the table header, the blank line after the table, and what goes
	// below.
	room := a.height - 1 - 2 - 2 - 1 - 1 - lipgloss.Height(below.String())
	b.WriteString(a.table(shown, max(3, room)))
	b.WriteString("\n")
	b.WriteString(below.String())
	return b.String()
}

// table renders the services with a header, showing at most room rows and
// scrolling to keep the cursor in view.
func (a App) table(services []inventory.Service, room int) string {
	h := a.home
	header := []string{"", "SERVICE", "WHERE", "TASKS", "DEPLOYED", "VERSION"}
	rows := make([][]string, len(services))
	for i, s := range services {
		where := string(s.Kind)
		if s.Cluster != "" {
			where += " " + s.Cluster
		}
		tasks := "–"
		if s.Desired >= 0 {
			tasks = fmt.Sprintf("%d/%d", s.Running, s.Desired)
		}
		deployed := "–"
		if !s.LastDeploy.IsZero() {
			deployed = inventory.Since(h.snap.At, s.LastDeploy) + " ago"
		}
		rows[i] = []string{a.stateMark(s.State) + " " + s.State.String(), s.Name, where, tasks, deployed, versionText(s)}
	}

	widths := make([]int, len(header))
	for c := range header {
		widths[c] = lipgloss.Width(header[c])
		for _, r := range rows {
			widths[c] = max(widths[c], lipgloss.Width(r[c]))
		}
	}
	// If the table is wider than the screen, make VERSION, then SERVICE,
	// then WHERE narrower, and cut long text with "…".
	total := 2 + 2*(len(widths)-1) // the cursor, and the gaps between columns
	for _, w := range widths {
		total += w
	}
	over := total - (max(a.width, 20) - 4) // 4 is the body padding
	for _, c := range []int{5, 1, 2} {
		if over <= 0 {
			break
		}
		cut := min(over, widths[c]-lipgloss.Width(header[c]))
		widths[c] -= cut
		over -= cut
	}
	for _, r := range rows {
		for c := 1; c < len(r); c++ {
			r[c] = shorten(r[c], widths[c])
		}
	}
	line := func(cells []string) string {
		var parts []string
		for c, cell := range cells {
			parts = append(parts, cell+strings.Repeat(" ", widths[c]-lipgloss.Width(cell)))
		}
		return strings.TrimRight(strings.Join(parts, "  "), " ")
	}

	var b strings.Builder
	b.WriteString("  " + hintStyle.Render(line(header)) + "\n")
	if len(rows) == 0 {
		if h.filter != "" {
			return b.String() + "  No services match the filter.\n"
		}
		return b.String() + "  No ECS or App Runner services in this region.\n"
	}
	if len(rows) > room {
		room = max(1, room-1) // keep a line for "rows x–y of n"
	}
	start := max(0, h.cursor-room+1)
	end := min(len(rows), start+room)
	for i := start; i < end; i++ {
		if i == h.cursor {
			b.WriteString(a.colored("› ", colorAccent) + boldStyle.Render(line(rows[i])) + "\n")
		} else {
			b.WriteString("  " + line(rows[i]) + "\n")
		}
	}
	if end-start < len(rows) {
		b.WriteString(hintStyle.Render(fmt.Sprintf("  rows %d–%d of %d", start+1, end, len(rows))) + "\n")
	}
	return b.String()
}

// shorten cuts plain text to at most n columns, ending in "…" when cut.
func shorten(text string, n int) string {
	r := []rune(text)
	if len(r) <= n {
		return text
	}
	if n <= 1 {
		return string(r[:max(0, n)])
	}
	return string(r[:n-1]) + "…"
}

// The colors Home uses, as light-background and dark-background pairs.
var (
	colorGood   = [2]string{"#2B8A3E", "#69DB7C"}
	colorWarn   = [2]string{"#E67700", "#FFD43B"}
	colorBad    = [2]string{"#C92A2A", "#FF6B6B"}
	colorInfo   = [2]string{"#868E96", "#ADB5BD"}
	colorAccent = [2]string{"#3B5BDB", "#91A7FF"}
)

// colored draws text in a color that suits the terminal's background.
func (a App) colored(text string, c [2]string) string {
	pick := lipgloss.LightDark(a.isDark)
	return lipgloss.NewStyle().Foreground(pick(lipgloss.Color(c[0]), lipgloss.Color(c[1]))).Render(text)
}

// stateMark is the colored symbol for a state.
func (a App) stateMark(s inventory.State) string {
	switch s {
	case inventory.StateDeploying:
		return a.colored("◐", colorWarn)
	case inventory.StateDegraded:
		return a.colored("▲", colorWarn)
	case inventory.StateFailed:
		return a.colored("✘", colorBad)
	case inventory.StatePaused:
		return a.colored("○", colorInfo)
	}
	return a.colored("●", colorGood)
}

// versionText is what Home shows as a service's version: the image tag,
// which is often the commit it was built from, or else the ECS task
// definition.
func versionText(s inventory.Service) string {
	if s.Image != "" {
		if tag := inventory.ImageTag(s.Image); tag != "" {
			return tag
		}
		return "latest"
	}
	return s.Version
}
