package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/settings"
)

// diffView is the Settings diff: the open service on the left, a service
// picked from any profile on the right. It has two screens: screenPick to
// choose the right side, and screenDiff to compare.
type diffView struct {
	// screenPick
	profile   string // the profile the pick list is from
	loading   bool   // reading the pick list
	snap      inventory.Snapshot
	err       error
	cursor    int
	filter    string
	filtering bool

	// screenDiff
	right       inventory.Service
	rightFrom   string // the right side's profile
	reading     bool   // reading the right side
	rightDetail inventory.Detail
	rightErr    error
	rows        []settings.Row
	hideSame    bool
	at          int // the picked row, counted in shownRows
	note        string
}

// pickListMsg is the list of services for the pick screen.
type pickListMsg struct {
	profile string
	snap    inventory.Snapshot
	err     error
}

// rightMsg is the answer to describing the right side.
type rightMsg struct {
	profile string
	target  inventory.Service
	detail  inventory.Detail
	err     error
}

// profileNames is every profile in the picker, in order.
func (a App) profileNames() []string {
	var out []string
	for _, it := range a.picker.Items() {
		if p, ok := it.(profileItem); ok {
			out = append(out, p.profile.Name)
		}
	}
	if len(out) == 0 {
		out = []string{a.profile.Name}
	}
	return out
}

// nextProfile is the profile after p in the picker, going round.
func (a App) nextProfile(p string) string {
	names := a.profileNames()
	for i, n := range names {
		if n == p {
			return names[(i+1)%len(names)]
		}
	}
	return names[0]
}

// openPick shows the pick screen. It starts on the next profile, since a
// diff is most often between environments.
func (a App) openPick() (App, tea.Cmd) {
	from := a.diff.rightFrom
	if from == "" {
		from = a.nextProfile(a.profile.Name)
	}
	a.screen = screenPick
	return a.pickFrom(from)
}

// pickFrom reads the services of profile for the pick screen.
func (a App) pickFrom(profile string) (App, tea.Cmd) {
	a.diff = diffView{profile: profile, loading: true, rightFrom: a.diff.rightFrom, right: a.diff.right}
	list := a.home.list
	if list == nil {
		return a, func() tea.Msg {
			return pickListMsg{profile: profile, err: errors.New("service list is turned off")}
		}
	}
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		snap, err := list(ctx, profile)
		return pickListMsg{profile: profile, snap: snap, err: err}
	}
}

// loadedPick stores the pick list and puts the cursor on the service last
// compared, or else on one with the same name as the open service.
func (a App) loadedPick(msg pickListMsg) App {
	d := &a.diff
	d.loading = false
	d.snap, d.err = msg.snap, msg.err
	want := a.svc.target.Name
	if d.right.Name != "" && d.rightFrom == d.profile {
		want = d.right.Name
	}
	for i, s := range d.snap.Services {
		if s.Name == want {
			d.cursor = i
			break
		}
	}
	return a
}

// pickVisible is the pick list's services that match the filter.
func (d diffView) pickVisible() []inventory.Service {
	if d.filter == "" {
		return d.snap.Services
	}
	want := strings.ToLower(d.filter)
	var out []inventory.Service
	for _, s := range d.snap.Services {
		if strings.Contains(strings.ToLower(s.Name+" "+s.Cluster+" "+string(s.Kind)), want) {
			out = append(out, s)
		}
	}
	return out
}

func (a App) updatePick(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := &a.diff
	if d.filtering {
		switch msg.String() {
		case "esc":
			d.filtering, d.filter = false, ""
		case "enter":
			d.filtering = false
		case "backspace":
			if r := []rune(d.filter); len(r) > 0 {
				d.filter = string(r[:len(r)-1])
			}
		default:
			if msg.Text != "" {
				d.filter += msg.Text
			}
		}
		d.cursor = 0
		return a, nil
	}
	rows := len(d.pickVisible())
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "esc":
		if d.filter != "" {
			d.filter, d.cursor = "", 0
			return a, nil
		}
		a.screen = screenService
		a.diff = diffView{}
	case "tab":
		return a.pickFrom(a.nextProfile(d.profile))
	case "/":
		if !d.loading && d.err == nil {
			d.filtering = true
		}
	case "up", "k":
		d.cursor = max(0, d.cursor-1)
	case "down", "j":
		d.cursor = min(max(0, rows-1), d.cursor+1)
	case "home", "g":
		d.cursor = 0
	case "end", "G":
		d.cursor = max(0, rows-1)
	case "enter":
		if rows > 0 && !d.loading {
			return a.openDiff(d.profile, d.pickVisible()[d.cursor], false)
		}
	}
	return a, nil
}

// openDiff shows the diff screen and reads the right side. fresh skips the
// cache.
func (a App) openDiff(profile string, s inventory.Service, fresh bool) (App, tea.Cmd) {
	a.screen = screenDiff
	a.diff = diffView{right: s, rightFrom: profile, reading: true, hideSame: true}
	describe := a.svc.describe
	if describe == nil {
		return a, func() tea.Msg {
			return rightMsg{profile: profile, target: s, err: errors.New("service details are turned off")}
		}
	}
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		d, err := describe(cacheContext(ctx, fresh), profile, s)
		return rightMsg{profile: profile, target: s, detail: d, err: err}
	}
}

// loadedRight stores the right side and compares.
func (a App) loadedRight(msg rightMsg) App {
	d := &a.diff
	d.reading = false
	d.rightDetail, d.rightErr = msg.detail, msg.err
	if msg.err == nil {
		d.rows = settings.Compare(a.svc.detail.Settings, msg.detail.Settings)
	}
	d.at = 0
	return a
}

// shownRows is the rows on screen: all, or without the plain same ones.
func (d diffView) shownRows() []settings.Row {
	if !d.hideSame {
		return d.rows
	}
	var out []settings.Row
	for _, r := range d.rows {
		if r.Result != settings.Same || r.Warn {
			out = append(out, r)
		}
	}
	return out
}

// diffCommands are the AWS CLI commands that read both sides.
func (a App) diffCommands() []string {
	region := ""
	if a.profile.Region == "" {
		region = awscfg.DefaultRegion
	}
	left := inventory.Commands(a.svc.detail.Service, a.profile.Name, region)
	right := inventory.Commands(a.diff.rightDetail.Service, a.diff.rightFrom, region)
	return append(left, right...)
}

func (a App) updateDiff(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := &a.diff
	d.note = ""
	n := len(d.shownRows())
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "esc":
		a.screen = screenService
		a.diff = diffView{}
	case "p":
		return a.openPick()
	case "r":
		if !d.reading {
			return a.openDiff(d.rightFrom, d.right, true)
		}
	case "h":
		d.hideSame = !d.hideSame
		d.at = 0
	case "c":
		if d.reading || d.rightErr != nil {
			break
		}
		cmds := a.diffCommands()
		d.note = fmt.Sprintf("Copied %d commands. Some terminals block this; then select them instead.", len(cmds))
		return a, tea.SetClipboard(strings.Join(cmds, "\n"))
	case "up", "k":
		d.at = max(0, d.at-1)
	case "down", "j":
		d.at = min(max(0, n-1), d.at+1)
	case "home", "g":
		d.at = 0
	case "end", "G":
		d.at = max(0, n-1)
	}
	return a, nil
}

// pickBody is the pick screen below the top bar.
func (a App) pickBody() string {
	d := a.diff
	width := max(a.width, 20) - 4
	var b strings.Builder
	b.WriteString(boldStyle.Render(ansi.Truncate("Compare "+a.svc.target.Name+" ("+a.profile.Name+") with…", width, "…")) + "\n")
	b.WriteString("profile " + a.colored(d.profile, colorAccent) + hintStyle.Render("   tab next profile"))
	if d.filtering || d.filter != "" {
		cursor := ""
		if d.filtering {
			cursor = "▏"
		}
		b.WriteString("   filter: " + d.filter + cursor)
	}
	b.WriteString("\n\n")

	keys := "↑↓ move · tab profile · / filter · enter pick · esc back · ? help · q quit"
	if d.filtering {
		keys = "type to filter · enter keep filter · esc clear"
	}
	switch {
	case d.loading:
		b.WriteString("Reading services…\n")
	case d.err != nil:
		b.WriteString(errorText(d.err) + "\n")
	default:
		shown := d.pickVisible()
		if len(shown) == 0 {
			b.WriteString("  No services to show.\n")
		}
		room := max(3, a.height-1-2-3-2)
		if len(shown) > room {
			room = max(1, room-1)
		}
		start := max(0, d.cursor-room+1)
		end := min(len(shown), start+room)
		nameW := 0
		for _, s := range shown {
			nameW = max(nameW, len(s.Name))
		}
		for i := start; i < end; i++ {
			s := shown[i]
			where := string(s.Kind)
			if s.Cluster != "" {
				where += " " + s.Cluster
			}
			if d.profile == a.profile.Name && sameService(s, a.svc.target) {
				where += " · this one"
			}
			line := ansi.Truncate(s.Name+strings.Repeat(" ", nameW-len(s.Name))+"  "+where, width-2, "…")
			if i == d.cursor {
				b.WriteString(a.colored("› ", colorAccent) + boldStyle.Render(line) + "\n")
			} else {
				b.WriteString("  " + line + "\n")
			}
		}
		if end-start < len(shown) {
			b.WriteString(hintStyle.Render(fmt.Sprintf("  rows %d–%d of %d", start+1, end, len(shown))) + "\n")
		}
	}
	b.WriteString("\n" + hintStyle.Render(ansi.Truncate(keys, width, "…")))
	return b.String()
}

// sideNames are the column titles: the profiles, or the services when both
// sides are in one profile.
func (a App) sideNames() (string, string) {
	if a.diff.rightFrom != a.profile.Name {
		return a.profile.Name, a.diff.rightFrom
	}
	return a.svc.target.Name, a.diff.right.Name
}

// diffBody is the diff screen below the top bar.
func (a App) diffBody() string {
	d := a.diff
	width := max(a.width, 20) - 4
	keys := "esc back · q quit"
	switch {
	case d.reading:
		return "Reading " + d.right.Name + " (" + d.rightFrom + ")…\n\n" + hintStyle.Render(keys)
	case d.rightErr != nil:
		return errorText(d.rightErr) + "\n\n" + hintStyle.Render("r try again · p pick another · "+keys)
	}

	c := settings.Count(d.rows)
	hide := "off"
	if d.hideSame {
		hide = "on"
	}
	head := fmt.Sprintf("%d settings · %d same · %d different · %d on one side · hide same: %s",
		len(d.rows), c.Same, c.Different, c.OneSide, hide)
	var top []string
	top = append(top,
		boldStyle.Render(ansi.Truncate(head, width, "…")),
		hintStyle.Render(ansi.Truncate("left  "+a.svc.target.Name+" ("+a.profile.Name+")   right  "+d.right.Name+" ("+d.rightFrom+")", width, "…")),
		"",
	)

	shown := d.shownRows()
	var below []string
	if len(shown) > 0 {
		below = append(below, "")
		below = append(below, a.rowDetail(shown[min(d.at, len(shown)-1)], width)...)
	}
	if l, r := a.svc.detail.EnvFiles, d.rightDetail.EnvFiles; l+r > 0 {
		below = append(below, "", hintStyle.Render(ansi.Truncate(fmt.Sprintf(
			"Env files from S3 are not read or compared (left %d, right %d).", l, r), width, "…")))
	}
	if d.note != "" {
		below = append(below, "", ansi.Truncate(d.note, width, "…"))
	}
	keys = "↑↓ move · h hide same · p pick other · c copy · esc back · ? help · q quit"
	below = append(below, "", hintStyle.Render(ansi.Truncate(keys, width, "…")))

	room := max(3, a.height-1-2-len(top)-1-len(below)) // top bar, padding, header row
	table := a.diffTable(shown, width, room)

	var b strings.Builder
	for _, l := range top {
		b.WriteString(l + "\n")
	}
	switch {
	case len(d.rows) == 0:
		b.WriteString("Neither service has any settings.\n")
	case len(shown) == 0:
		b.WriteString(fmt.Sprintf("All %d settings are the same. Press h to show them.\n", len(d.rows)))
	default:
		b.WriteString(table)
	}
	for i, l := range below {
		if i == len(below)-1 {
			b.WriteString(l)
		} else {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

// resultText is the short result for the table.
func (a App) resultText(r settings.Row) string {
	switch {
	case r.Result == settings.Same && r.Warn && r.Left.Kind == settings.Secret:
		return a.colored("! same secret", colorWarn)
	case r.Result == settings.Same && r.Warn:
		return a.colored("! same value", colorWarn)
	case r.Result == settings.Same:
		return a.colored("=", colorGood) + " same"
	case r.Warn:
		return a.colored("! secret / plain", colorWarn)
	case r.Result == settings.Different && r.Left.Kind == settings.Secret && r.Right.Kind == settings.Secret:
		// The values are never read, so only the sources are known to differ.
		return a.colored("≠", colorAccent) + " other secret"
	case r.Result == settings.Different:
		return a.colored("≠", colorAccent) + " different"
	case r.Result == settings.LeftOnly:
		return a.colored("◀", colorInfo) + " left only"
	}
	return a.colored("▶", colorInfo) + " right only"
}

// cellText is one side of a row in at most w columns, for the table. A
// secret's name keeps its end, where names usually say the environment:
// "secret …front/prod".
func cellText(s *settings.Setting, w int) string {
	text := cellValue(s)
	if s != nil && s.Kind == settings.Secret && ansi.StringWidth(text) > w {
		r := []rune(s.From.ShortName())
		keep := max(0, w-len("secret …"))
		return "secret …" + string(r[max(0, len(r)-keep):])
	}
	return ansi.Truncate(text, w, "…")
}

// cellValue is one side of a row, in full.
func cellValue(s *settings.Setting) string {
	switch {
	case s == nil:
		return "–"
	case s.Kind == settings.Secret:
		return "secret " + s.From.ShortName()
	case s.Kind == settings.Hidden:
		return "hidden · fp " + settings.Short(s.FP)
	case s.Value == "":
		return `""`
	}
	return s.Value
}

// diffTable lays out the rows: name, left, right, result.
func (a App) diffTable(rows []settings.Row, width, room int) string {
	leftName, rightName := a.sideNames()
	const resultW = 16
	nameW := len("NAME")
	for _, r := range rows {
		nameW = max(nameW, ansi.StringWidth(r.Name))
	}
	nameW = min(nameW, max(12, width/3))
	valueW := max(6, (width-2-nameW-resultW-6)/2)

	line := func(name, left, right, result string) string {
		cell := func(s string, w int) string {
			s = ansi.Truncate(s, w, "…")
			return s + strings.Repeat(" ", w-ansi.StringWidth(s))
		}
		return cell(name, nameW) + "  " + cell(left, valueW) + "  " + cell(right, valueW) + "  " + result
	}

	var b strings.Builder
	b.WriteString("  " + hintStyle.Render(line("NAME", strings.ToUpper(leftName), strings.ToUpper(rightName), "RESULT")) + "\n")
	if len(rows) > room {
		room = max(1, room-1)
	}
	at := a.diff.at
	start := max(0, at-room+1)
	end := min(len(rows), start+room)
	for i := start; i < end; i++ {
		r := rows[i]
		text := line(r.Name, cellText(r.Left, valueW), cellText(r.Right, valueW), a.resultText(r))
		if i == at {
			b.WriteString(a.colored("› ", colorAccent) + boldStyle.Render(text) + "\n")
		} else {
			b.WriteString("  " + text + "\n")
		}
	}
	if end-start < len(rows) {
		b.WriteString(hintStyle.Render(fmt.Sprintf("  rows %d–%d of %d", start+1, end, len(rows))) + "\n")
	}
	return b.String()
}

// rowDetail is the picked row in full, under the table.
func (a App) rowDetail(r settings.Row, width int) []string {
	side := func(label string, s *settings.Setting) []string {
		var text string
		switch {
		case s == nil:
			text = "not set"
		case s.Kind == settings.Secret:
			text = s.From.String()
			if s.From.Account != "" {
				text += " · account " + s.From.Account
			}
		case s.Kind == settings.Hidden:
			text = "plain text that looks secret · fingerprint " + settings.Short(s.FP)
		default:
			text = cellValue(s)
		}
		lines := wrap(text, width, "         ", lipgloss.NewStyle())
		lines[0] = "  " + hintStyle.Render(label) + "  " + strings.TrimLeft(lines[0], " ")
		return lines
	}
	out := []string{boldStyle.Render(ansi.Truncate(r.Name, width, "…"))}
	out = append(out, side("left ", r.Left)...)
	out = append(out, side("right", r.Right)...)
	if r.Note != "" {
		mark := hintStyle.Render("  note   ")
		if r.Warn {
			mark = "  " + a.colored("!", colorWarn) + "      "
		}
		out = append(out, ansi.Truncate(mark+r.Note+".", width, "…"))
	}
	return out
}
