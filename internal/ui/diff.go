package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/secrets"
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

	// The Wiring check: v reads the secrets on screen to compare values.
	asking  []secrets.Need // the secrets v will read, while it asks y or n
	waiting bool           // reading secrets
	found   secrets.Found  // what reading gave; nil before v
	read    int            // how many secrets were read

	// m links two settings with different names, to compare them.
	links   []settings.Link
	linking *linkPick // picking the other setting, while m is open

	// back is the diff p was pressed on: esc on the pick screen returns
	// to it as it was. nil when the pick screen came from the Service
	// screen.
	back *diffView
}

// linkPick is the list m shows: the settings on the other side to link
// the picked row with, most alike first.
type linkPick struct {
	from     string // the picked row's name
	fromLeft bool   // the picked setting is on the left
	options  []settings.Row
	cursor   int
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

// secretsMsg is what reading the secrets on the diff gave.
type secretsMsg struct {
	profile string // the right side's profile
	target  inventory.Service
	found   secrets.Found
	read    int
}

// secretsTimeout is how long reading every secret on the diff may take.
const secretsTimeout = 30 * time.Second

// WithSecrets sets how the Wiring check reads a secret. main passes
// secrets.Read; demo mode passes made-up ones. Without it, v says reading
// is turned off.
func (a App) WithSecrets(f secrets.ReadFunc) App {
	a.readSecret = f
	return a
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

// openPick shows the pick screen. A diff is most often between
// environments, so it starts on this profile when it holds the same
// product in another environment, else on the next profile.
func (a App) openPick() (App, tea.Cmd) {
	from := a.diff.rightFrom
	if from == "" {
		from = a.nextProfile(a.profile.Name)
		if a.twinHere().Name != "" {
			from = a.profile.Name
		}
	}
	a.screen = screenPick
	return a.pickFrom(from)
}

// pickFrom reads the services of profile for the pick screen.
func (a App) pickFrom(profile string) (App, tea.Cmd) {
	a.diff = diffView{profile: profile, loading: true, rightFrom: a.diff.rightFrom, right: a.diff.right, back: a.diff.back}
	list := a.pin().list(a.home.list)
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
	if d.profile == a.profile.Name {
		// The open service itself is no use here: start on its twin.
		want = a.twinHere().Name
	}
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

// twinHere is the open service's product in another environment of this
// profile, from Home's list; empty when there is none.
func (a App) twinHere() inventory.Service {
	me := a.placeOf(a.svc.target)
	if me.Product == "" || me.Env.Name == "" {
		return inventory.Service{}
	}
	for _, s := range a.home.snap.Services {
		p := a.placeOf(s)
		if sameService(s, a.svc.target) || p.Product != me.Product || p.Env.Name == "" || p.Env == me.Env {
			continue
		}
		if p.Part == me.Part {
			return s
		}
	}
	return inventory.Service{}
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
		if d.back != nil { // opened with p: back to that diff
			a.diff, a.screen = *d.back, screenDiff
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
	describe := a.pin().describe(a.svc.describe)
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
		d.rows = a.compare()
	}
	d.at = 0
	return a
}

// compare puts both sides side by side, with what reading their secrets
// found, if they were read.
func (a App) compare() []settings.Row {
	left, right := a.svc.detail.Settings, a.diff.rightDetail.Settings
	if a.diff.found != nil {
		left = secrets.Apply(a.profile.Name, left, a.diff.found)
		right = secrets.Apply(a.diff.rightFrom, right, a.diff.found)
	}
	return settings.Compare(left, right, a.diff.links...)
}

// needs is the secrets both sides come from, each once.
func (a App) needs() []secrets.Need {
	return secrets.Unique(append(secrets.Needs(a.profile.Name, a.svc.detail.Settings),
		secrets.Needs(a.diff.rightFrom, a.diff.rightDetail.Settings)...))
}

// readSecrets reads the secrets the user said yes to.
func (a App) readSecrets(needs []secrets.Need) (App, tea.Cmd) {
	d := &a.diff
	d.asking, d.waiting = nil, true
	read, profile, target := a.pin().secret(a.readSecret), d.rightFrom, d.right
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), secretsTimeout)
		defer cancel()
		return secretsMsg{profile: profile, target: target, found: secrets.ReadAll(ctx, needs, read), read: len(needs)}
	}
}

// loadedSecrets compares again with the values read.
func (a App) loadedSecrets(msg secretsMsg) App {
	d := &a.diff
	d.waiting, d.found, d.read = false, msg.found, msg.read
	d.rows, d.at = a.compare(), 0
	return a
}

// askRead starts the Wiring check: it lists the secrets v would read and
// waits for y or n.
func (a App) askRead() App {
	d := &a.diff
	needs := a.needs()
	switch {
	case a.readSecret == nil:
		d.note = "Reading secrets is turned off."
	case len(needs) == 0:
		d.note = "No setting here comes from a secret, so there is nothing to read."
	default:
		d.asking = needs
	}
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
	left := inventory.Commands(a.svc.detail.Service, a.profile.Name, a.cliRegion(a.profile.Name))
	right := inventory.Commands(a.diff.rightDetail.Service, a.diff.rightFrom, a.cliRegion(a.diff.rightFrom))
	return append(left, right...)
}

func (a App) updateDiff(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := &a.diff
	d.note = ""
	n := len(d.shownRows())
	if d.asking != nil {
		switch msg.String() {
		case "q":
			return a, tea.Quit
		case "y":
			return a.readSecrets(d.asking)
		case "n", "esc":
			d.asking = nil
		}
		return a, nil
	}
	if d.linking != nil {
		return a.updateLink(msg)
	}
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "v":
		if !d.reading && !d.waiting && d.rightErr == nil {
			a = a.askRead()
		}
	case "esc":
		a.screen = screenService
		a.diff = diffView{}
	case "p":
		was := a.diff
		was.back = nil
		a, cmd := a.openPick()
		a.diff.back = &was
		return a, cmd
	case "m":
		if !d.reading && !d.waiting && d.rightErr == nil && n > 0 {
			a = a.startLink(d.shownRows()[min(d.at, n-1)])
		}
	case "r":
		if !d.reading && !d.waiting {
			// Links stay: it is the same service, read again.
			links := d.links
			a, cmd := a.openDiff(d.rightFrom, d.right, true)
			a.diff.links = links
			return a, cmd
		}
	case "h":
		d.hideSame = !d.hideSame
		d.at = 0
	case "c":
		if d.reading || d.rightErr != nil {
			break
		}
		cmds := a.diffCommands()
		d.note = copiedNote(len(cmds))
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

// startLink opens the m list for row r, or unlinks r if it is linked.
func (a App) startLink(r settings.Row) App {
	d := &a.diff
	if r.Linked {
		d.links = slices.DeleteFunc(d.links, func(l settings.Link) bool { return l.Left+" ↔ "+l.Right == r.Name })
		d.rows = a.compare()
		d.at = 0
		d.note = "Unlinked " + r.Name + "."
		return a
	}
	fromLeft := r.Left != nil
	var options []settings.Row
	for _, o := range d.rows {
		other := o.Right
		if !fromLeft {
			other = o.Left
		}
		if other != nil && !o.Linked && o.Name != r.Name {
			options = append(options, o)
		}
	}
	if len(options) == 0 {
		d.note = "There is no other setting on the other side to link with."
		return a
	}
	// Most alike first: names that share words, like LEDGER_SHARED_SECRET
	// and STOREFRONT_SHARED_SECRET; then secrets before plain text.
	slices.SortStableFunc(options, func(x, y settings.Row) int {
		if lx, ly := likeness(r.Name, x.Name), likeness(r.Name, y.Name); lx != ly {
			return ly - lx
		}
		if lx, ly := shared(r.Name, x.Name, true), shared(r.Name, y.Name, true); lx != ly {
			return ly - lx
		}
		return strings.Compare(x.Name, y.Name)
	})
	d.linking = &linkPick{from: r.Name, fromLeft: fromLeft, options: options}
	return a
}

// likeness counts the words two setting names share.
// Words found in many setting names, like KEY or SECRET, do not count:
// MAPS_PUBLIC_KEY and PAYMENTS_API_KEY share KEY but nothing else.
func likeness(a, b string) int {
	return shared(a, b, false)
}

// shared counts the words two names share, leaving out common words
// unless all is true.
func shared(a, b string, all bool) int {
	words := func(s string) []string {
		return slices.DeleteFunc(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
		}), func(w string) bool { return !all && commonWords[w] })
	}
	n := 0
	for _, w := range words(b) {
		if slices.Contains(words(a), w) {
			n++
		}
	}
	return n
}

// commonWords are words in so many setting names that sharing them says
// nothing.
var commonWords = map[string]bool{
	"key": true, "keys": true, "api": true, "secret": true, "secrets": true, "token": true,
	"id": true, "url": true, "uri": true, "password": true, "pass": true, "pwd": true,
	"name": true, "user": true, "username": true, "host": true, "port": true, "the": true,
}

// unrelated reports whether a linked row's two names share no words, so
// the link may be a mistake.
func unrelated(r settings.Row) bool {
	return r.Linked && likeness(r.Left.Name, r.Right.Name) == 0
}

// unrelatedNote is the warning for a link between unrelated names.
const unrelatedNote = "The names share no words. Are you sure they should hold the same value? m again unlinks."

// updateLink handles keys while the m list is open.
func (a App) updateLink(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := &a.diff
	p := d.linking
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "esc":
		d.linking = nil
	case "up", "k":
		p.cursor = max(0, p.cursor-1)
	case "down", "j":
		p.cursor = min(len(p.options)-1, p.cursor+1)
	case "home", "g":
		p.cursor = 0
	case "end", "G":
		p.cursor = len(p.options) - 1
	case "enter":
		link := settings.Link{Left: p.from, Right: p.options[p.cursor].Name}
		if !p.fromLeft {
			link = settings.Link{Left: p.options[p.cursor].Name, Right: p.from}
		}
		d.links = append(d.links, link)
		d.linking = nil
		d.rows = a.compare()
		name := link.Left + " ↔ " + link.Right
		d.at = 0
		for i, r := range d.shownRows() {
			if r.Name == name {
				d.at = i
			}
		}
		for _, r := range d.rows {
			if r.Name != name {
				continue
			}
			switch {
			case unrelated(r):
				d.note = a.colored("!", colorWarn) + " Linked. " + unrelatedNote
			case d.found == nil && (r.Left.Kind == settings.Secret || r.Right.Kind == settings.Secret):
				d.note = "Linked. Press v to read the secrets and compare the values."
			case r.Result == settings.Same && !r.Warn && d.hideSame:
				d.note = "Linked: same value. Press h to show it."
			}
		}
	}
	return a, nil
}

// linkLines is the m list, under the table.
func (a App) linkLines(width int) []string {
	p := a.diff.linking
	side := "right"
	if !p.fromLeft {
		side = "left"
	}
	out := []string{boldStyle.Render(ansi.Truncate("Link "+p.from+" with a setting on the "+side+":", width, "…"))}
	nameW := 0
	for _, o := range p.options {
		nameW = max(nameW, ansi.StringWidth(o.Name))
	}
	nameW = min(nameW, width/2)
	const most = 6
	start := max(0, min(p.cursor-most/2, len(p.options)-most))
	end := min(len(p.options), start+most)
	for i := start; i < end; i++ {
		o := p.options[i]
		s := o.Right
		if !p.fromLeft {
			s = o.Left
		}
		line := pad(ansi.Truncate(o.Name, nameW, "…"), nameW) + "  " + cellValue(s)
		line = ansi.Truncate(line, width-2, "…")
		if i == p.cursor {
			out = append(out, a.colored("› ", colorAccent)+boldStyle.Render(line))
		} else {
			out = append(out, "  "+line)
		}
	}
	if end-start < len(p.options) {
		out = append(out, hintStyle.Render(fmt.Sprintf("  %d–%d of %d", start+1, end, len(p.options))))
	}
	return out
}

// pad adds spaces to s up to width w.
func pad(s string, w int) string {
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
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
	)
	if d.found != nil {
		top = append(top, ansi.Truncate(a.readSummary(), width, "…"))
	}
	top = append(top, "")

	shown := d.shownRows()
	var below []string
	switch {
	case d.asking != nil:
		below = append(below, "")
		n := secretCount(a.svc.detail.Settings) + secretCount(d.rightDetail.Settings)
		below = append(below, a.askLines(d.asking, n, width)...)
	case d.linking != nil:
		below = append(below, "")
		below = append(below, a.linkLines(width)...)
	case d.waiting:
		below = append(below, "", "Reading "+count(len(a.needs()), "secret")+"…")
	case len(shown) > 0:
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
	keys = "v values · m link · h hide same · p pick · c copy · esc back · ? help"
	switch {
	case d.asking != nil:
		keys = "y read · n cancel · q quit"
	case d.linking != nil:
		keys = "↑↓ move · enter link · esc cancel · q quit"
	case d.waiting:
		keys = "esc back · q quit"
	}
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
	bothSecret := r.Left != nil && r.Right != nil && r.Left.Kind == settings.Secret && r.Right.Kind == settings.Secret
	bothRead := r.Left != nil && r.Right != nil && r.Left.Read.Done && r.Right.Read.Done
	switch {
	case r.KeyMissing():
		return a.colored("✘ key missing", colorBad)
	case r.Linked && r.Warn && r.Result == settings.Different:
		// Linked by hand, so they should hold the same value.
		return a.colored("✘ should match", colorBad)
	case r.Result == settings.Same && r.Warn && bothSecret:
		return a.colored("! same secret", colorWarn)
	case r.Warn && r.Left.Kind != r.Right.Kind:
		return a.colored("! secret / plain", colorWarn)
	case r.Result == settings.Same && r.Warn:
		return a.colored("! same value", colorWarn)
	case r.Result == settings.Same && bothSecret:
		return a.colored("=", colorGood) + " same value"
	case r.Result == settings.Same:
		return a.colored("=", colorGood) + " same"
	case r.Match != "":
		return a.colored("↔", colorGood) + " other name"
	case r.ReadErr() != "":
		return a.colored("?", colorInfo) + " cannot read"
	case r.Result == settings.Different && bothSecret && bothRead:
		return a.colored("≠", colorAccent) + " value differs"
	case r.Result == settings.Different && bothSecret:
		// The values are not read, so only the sources are known to differ.
		return a.colored("≠", colorAccent) + " other secret"
	case r.Result == settings.Different:
		return a.colored("≠", colorAccent) + " different"
	case r.Result == settings.LeftOnly:
		return a.colored("◀", colorInfo) + " left only"
	}
	return a.colored("▶", colorInfo) + " right only"
}

// readSummary is the line under the header once secrets were read.
func (a App) readSummary() string {
	var same, diff, missing, cannot, broken int
	pairs := map[[2]string]bool{} // a pair under two names shows on two rows
	for _, r := range a.diff.rows {
		if (r.Left == nil || r.Left.Kind != settings.Secret) && (r.Right == nil || r.Right.Kind != settings.Secret) {
			continue
		}
		switch {
		case r.KeyMissing():
			missing++
		case r.Linked && r.Warn && r.Result == settings.Different:
			broken++
		case r.Match != "":
			other, _, _ := strings.Cut(r.Match, " ")
			pair := [2]string{r.Name, other}
			if pair[0] > pair[1] {
				pair = [2]string{other, r.Name}
			}
			pairs[pair] = true
		case r.ReadErr() != "" && r.Result != settings.Same:
			cannot++
		case r.Left == nil || r.Right == nil:
		case r.Result == settings.Same:
			same++
		default:
			diff++
		}
	}
	var parts []string
	add := func(n int, text string, bad bool) {
		if n == 0 {
			return
		}
		text = fmt.Sprintf("%d %s", n, text)
		if bad {
			text = a.colored(text, colorBad)
		}
		parts = append(parts, text)
	}
	add(same, "same value", false)
	add(diff, "different", false)
	add(len(pairs), "same under another name", false)
	add(missing, "key missing", true)
	add(broken, "link differs", true)
	add(cannot, "cannot read", false)
	if len(parts) == 0 {
		parts = []string{"nothing to compare"}
	}
	return "Read " + count(a.diff.read, "secret") + ": " + strings.Join(parts, " · ")
}

// count is "1 secret", "3 secrets".
func count(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// secretCount counts the settings that come from a secret.
func secretCount(list []settings.Setting) int {
	n := 0
	for _, s := range list {
		if s.Kind == settings.Secret {
			n++
		}
	}
	return n
}

// askLines is the question v asks before reading: which secrets, with
// which profile.
func (a App) askLines(needs []secrets.Need, settingsN, width int) []string {
	per := map[string]int{}
	var order []string
	for _, n := range needs {
		if per[n.Profile] == 0 {
			order = append(order, n.Profile)
		}
		per[n.Profile]++
	}
	var counts []string
	for _, p := range order {
		counts = append(counts, fmt.Sprintf("%d in %s", per[p], p))
	}
	q := "Read " + count(len(needs), "secret") + " (" + strings.Join(counts, ", ") + ") to check " + count(settingsN, "setting") + "?"
	out := wrap(q, width, "", boldStyle)
	profW := 0
	for _, p := range order {
		profW = max(profW, len(p))
	}
	const most = 4
	for i, n := range needs {
		if i == most {
			out = append(out, hintStyle.Render(fmt.Sprintf("  …and %d more", len(needs)-most)))
			break
		}
		call := "secretsmanager get-secret-value"
		if n.Ref.Store == "Parameter Store" {
			call = "ssm get-parameter"
		}
		line := "  " + n.Profile + strings.Repeat(" ", profW-len(n.Profile)) + "  " + call + "  " + n.Ref.ShortName()
		out = append(out, ansi.Truncate(line, width, "…"))
	}
	billed := 0
	for _, n := range needs {
		if n.Ref.Store != "Parameter Store" {
			billed++
		}
	}
	if billed > 0 {
		out = append(out, hintStyle.Render(ansi.Truncate(fmt.Sprintf("AWS bills each Secrets Manager read: about $0.05 per 10,000; this is %d.", billed), width, "…")))
	}
	out = append(out, hintStyle.Render(ansi.Truncate("Values are never shown or saved. Only fingerprints are kept.", width, "…")))
	return out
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
		return cell(name, nameW) + "  " + cell(left, valueW) + "  " + cell(right, valueW) + "  " + ansi.Truncate(result, resultW, "…")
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
		left, right := cellText(r.Left, valueW), cellText(r.Right, valueW)
		// A setting on one side only, whose value the other side has under
		// another name: show that name in the empty cell.
		if name, _, ok := strings.Cut(r.Match, " on the "); ok {
			switch {
			case r.Left == nil:
				left = "= " + name
			case r.Right == nil:
				right = "= " + name
			}
		}
		text := line(r.Name, left, right, a.resultText(r))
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
			switch {
			case s.Read.Missing:
				text += " · key not in the secret"
			case s.Read.Err != "":
				text += " · cannot read: " + s.Read.Err
			case s.Read.Done:
				text += " · fingerprint " + settings.Short(s.Read.FP)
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
	note := r.Note
	switch {
	case r.KeyMissing():
		note += " → " + a.missingEffect(r)
	case r.Match != "":
		note = "same value as " + r.Match
	}
	if note != "" {
		mark := hintStyle.Render("  note   ")
		switch {
		case r.KeyMissing() || (r.Linked && r.Warn && r.Result == settings.Different):
			mark = "  " + a.colored("✘", colorBad) + "      "
		case r.Match != "":
			mark = "  " + a.colored("↔", colorGood) + "      "
		case r.Warn:
			mark = "  " + a.colored("!", colorWarn) + "      "
		}
		lines := wrap(note+".", width, "         ", lipgloss.NewStyle())
		lines[0] = mark + strings.TrimLeft(lines[0], " ")
		out = append(out, lines...)
	}
	if unrelated(r) {
		lines := wrap(unrelatedNote, width, "         ", lipgloss.NewStyle())
		lines[0] = "  " + a.colored("!", colorWarn) + "      " + strings.TrimLeft(lines[0], " ")
		out = append(out, lines...)
	}
	return out
}

// missingEffect is what a missing key does to the service that asks for
// it.
func (a App) missingEffect(r settings.Row) string {
	kind := a.svc.target.Kind
	if r.Left == nil || !r.Left.Read.Missing {
		kind = a.diff.right.Kind
	}
	if kind == inventory.KindAppRunner {
		return "the next deploy will fail"
	}
	return "no new task will start"
}
