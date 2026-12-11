package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/changes"
	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/settings"
)

// changesNote is what the screen says about CloudTrail's event history.
const changesNote = "New events take 5 to 15 minutes to show · this region and global (IAM) events only · the last 90 days"

// WithChanges sets how the app reads who changed what. main passes
// changes.Read; demo mode and tests pass made-up ones. Without it, the
// screen makes no AWS calls.
func (a App) WithChanges(f changes.ReadFunc) App {
	a.readChanges = f
	return a
}

// changesView is Who changed what: CloudTrail's write actions, newest
// first. It shows every change (from the palette) or one service's (h on
// the Service screen).
type changesView struct {
	gen     int // goes up each time it opens, so old answers are dropped
	service string
	fromSvc bool // opened from the Service screen, so esc goes back there

	loading bool // reading the first page
	more    bool // reading the next page
	err     error
	moreErr error
	events  []changes.Event
	next    string // where the next page starts; "" when all are read
	at      time.Time

	cursor    int // counted in the filtered rows
	filter    string
	filtering bool

	open   bool // showing the picked event in full
	offset int  // scroll of the full event
	note   string
}

// changesMsg is the answer to reading a page.
type changesMsg struct {
	gen  int
	page changes.Page
	err  error
	more bool // a next page, to add to what is there
}

// openChanges shows Who changed what and reads its first page. service is
// "" for every change, or the name of the service on screen.
func (a App) openChanges(service string) (App, tea.Cmd) {
	from := a.screen == screenService
	a.screen = screenChanges
	a.chg = changesView{gen: a.chg.gen + 1, service: service, fromSvc: from, loading: true}
	return a, a.changesCmd("")
}

// changesCmd reads one page, starting at next.
func (a App) changesCmd(next string) tea.Cmd {
	gen, profile, pin, read := a.chg.gen, a.profile.Name, a.pin(), a.readChanges
	q := changes.Query{Resource: a.chg.service, Next: next}
	return func() tea.Msg {
		if read == nil {
			return changesMsg{gen: gen, err: errNoAWS, more: next != ""}
		}
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		page, err := read(pin.ctx(ctx, profile), profile, q)
		return changesMsg{gen: gen, page: page, err: err, more: next != ""}
	}
}

// loadedChanges keeps a page read.
func (a App) loadedChanges(msg changesMsg) App {
	v := &a.chg
	if msg.more {
		v.more, v.moreErr = false, msg.err
		if msg.err == nil {
			v.events = append(v.events, msg.page.Events...)
			v.next = msg.page.Next
		}
		return a
	}
	v.loading, v.err, v.at = false, msg.err, time.Now()
	v.events, v.next = msg.page.Events, msg.page.Next
	v.cursor = min(v.cursor, max(0, v.rows()-1))
	return a
}

// visible is the index of each event that matches the filter.
func (v changesView) visible() []int {
	want := strings.ToLower(v.filter)
	var out []int
	for i, e := range v.events {
		if want == "" || strings.Contains(strings.ToLower(matchChange(e)), want) {
			out = append(out, i)
		}
	}
	return out
}

// matchChange is the text of an event that the filter looks in: who, the
// action, its AWS service, and the resources. Never the request.
func matchChange(e changes.Event) string {
	parts := []string{e.Name, e.Role, e.Through, e.Action, e.Source, e.Error}
	for _, r := range e.Resources {
		parts = append(parts, r.Type, r.Name)
	}
	return strings.Join(parts, " ")
}

// rows counts the rows shown.
func (v changesView) rows() int { return len(v.visible()) }

// picked is the event under the cursor.
func (v changesView) picked() (changes.Event, bool) {
	vis := v.visible()
	if len(vis) == 0 {
		return changes.Event{}, false
	}
	return v.events[vis[min(v.cursor, len(vis)-1)]], true
}

func (a App) updateChanges(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	v := &a.chg
	v.note = ""
	if v.open {
		switch msg.String() {
		case "q":
			return a, tea.Quit
		case "esc", "enter":
			v.open, v.offset = false, 0
		case "up", "k":
			v.offset = max(0, v.offset-1)
		case "down", "j":
			v.offset++ // changesBody stops it at the end
		case "home", "g":
			v.offset = 0
		case "end", "G":
			v.offset = 1 << 30
		case "c":
			if e, ok := v.picked(); ok {
				v.note = "Copied the command. It prints the whole event, values included. Some terminals block copying; then select it instead."
				return a, tea.SetClipboard(a.eventCommand(e))
			}
		}
		return a, nil
	}
	if v.filtering {
		switch msg.String() {
		case "esc":
			v.filtering, v.filter = false, ""
		case "enter":
			v.filtering = false
		case "backspace":
			if r := []rune(v.filter); len(r) > 0 {
				v.filter = string(r[:len(r)-1])
			}
		default:
			if msg.Text != "" {
				v.filter += msg.Text
			}
		}
		v.cursor = 0
		return a, nil
	}
	rows := v.rows()
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "esc":
		if v.filter != "" {
			v.filter, v.cursor = "", 0
			break
		}
		a.screen = screenHome
		if v.fromSvc {
			a.screen = screenService
		}
		a.chg.gen++
	case "r":
		if !v.loading {
			filter := v.filter
			a, cmd := a.openChanges(v.service)
			a.chg.fromSvc, a.chg.filter = v.fromSvc, filter
			return a, cmd
		}
	case "/":
		if !v.loading && v.err == nil {
			v.filtering = true
		}
	case "up", "k":
		v.cursor = max(0, v.cursor-1)
	case "down", "j":
		if v.cursor >= rows-1 {
			return a.moreChanges()
		}
		v.cursor++
	case "home", "g":
		v.cursor = 0
	case "end", "G":
		v.cursor = max(0, rows-1)
	case "n":
		return a.moreChanges()
	case "enter":
		if _, ok := v.picked(); ok {
			v.open, v.offset = true, 0
		}
	case "c":
		v.note = "Copied the command. Some terminals block this; then select it instead."
		return a, tea.SetClipboard(a.changesCommand())
	}
	return a, nil
}

// moreChanges reads the next page, if there is one and none is being read.
// One call at a time keeps well under CloudTrail's 2 calls a second.
func (a App) moreChanges() (App, tea.Cmd) {
	v := &a.chg
	if v.loading || v.more || v.err != nil || v.next == "" {
		return a, nil
	}
	v.more, v.moreErr = true, nil
	return a, a.changesCmd(v.next)
}

// cliEnd is the --profile and --region part of a command.
func (a App) cliEnd() string {
	end := " --profile " + a.profile.Name
	if r := a.cliRegion(a.profile.Name); r != "" {
		end += " --region " + r
	}
	return end
}

// changesCommand is the AWS CLI command that reads the list on screen.
func (a App) changesCommand() string {
	attr := "AttributeKey=ReadOnly,AttributeValue=false"
	if a.chg.service != "" {
		attr = "AttributeKey=ResourceName,AttributeValue=" + a.chg.service
	}
	return fmt.Sprintf("aws cloudtrail lookup-events --lookup-attributes %s --max-results %d", attr, changes.PageSize) + a.cliEnd()
}

// eventCommand is the AWS CLI command that reads one event in full.
func (a App) eventCommand(e changes.Event) string {
	return "aws cloudtrail lookup-events --lookup-attributes AttributeKey=EventId,AttributeValue=" + e.ID + a.cliEnd()
}

// sharedBy is the services on Home that use the secret an event changed.
// It is empty when the event is not about a secret.
func (a App) sharedBy(e changes.Event) []inventory.Service {
	store := e.Store()
	r, ok := e.Main()
	if store == "" || !ok {
		return nil
	}
	n := inventory.SecretName{Store: store, Name: changes.ShortName(r.Name)}
	if strings.HasPrefix(r.Name, "arn:") {
		n.ARN = r.Name
	}
	if store == "Secrets Manager" {
		n.Name = settings.Ref{Store: store, Name: n.Name}.ShortName()
	}
	var out []inventory.Service
	for _, s := range a.home.snap.Services {
		if n.Uses(s) {
			out = append(out, s)
		}
	}
	return out
}

// whoText is who made a change, for the list: a login without its
// @domain, an IAM user, root, or "AWS (ecs)" for AWS itself.
func whoText(e changes.Event) string {
	switch e.Who {
	case changes.WhoService:
		return "AWS (" + strings.TrimSuffix(e.Name, ".amazonaws.com") + ")"
	case changes.WhoUnknown:
		return orDash(e.Name)
	}
	name, _, _ := strings.Cut(e.Name, "@")
	if e.Through != "" {
		name += " via " + strings.TrimSuffix(e.Through, ".amazonaws.com")
	}
	return name
}

// resourceText is the resource an event touched, short, with a mark when it
// is a secret that more than one service uses.
func (a App) resourceText(e changes.Event) string {
	r, ok := e.Main()
	if !ok {
		return hintStyle.Render("–")
	}
	name := changes.ShortName(r.Name)
	if e.Store() == "Secrets Manager" {
		name = settings.Ref{Store: "Secrets Manager", Name: name}.ShortName()
	}
	if users := a.sharedBy(e); len(users) > 1 {
		name += " " + a.colored(fmt.Sprintf("⚑ %d services", len(users)), colorWarn)
	}
	return name
}

// actionText is an event's action: marked red with ✘ when the call
// failed, else red when prod: in production on a profile that also holds
// other environments. On a profile that is all production the title says
// so, and plain actions let the failed ones stand out.
func (a App) actionText(e changes.Event, prod bool) string {
	text := e.Action
	switch {
	case e.Error != "":
		return a.colored("✘ "+text, colorBad)
	case prod:
		return a.colored(text, colorBad)
	}
	return text
}

// changesBody is Who changed what below the top bar.
func (a App) changesBody() string {
	v := a.chg
	width := max(a.width, 20) - 4 // 4 is the body padding
	prod := a.profileProd()
	title := boldStyle.Render("Who changed what")
	if v.service != "" {
		title = boldStyle.Render("Changes to " + v.service)
	}
	if prod {
		title += " · " + a.colored("production", colorBad)
	} else if slices.ContainsFunc(v.events, a.eventProd) {
		title += hintStyle.Render(" · ") + a.colored("red", colorBad) + hintStyle.Render(": production")
	}
	switch {
	case v.loading:
		return title + "\n\nReading CloudTrail…\n\n" + hintStyle.Render("esc back · q quit")
	case v.err != nil:
		return title + "\n\n" + errorText(v.err) + "\n\n" + hintStyle.Render("r try again · esc back · q quit")
	case v.open:
		return a.eventBody(title, width)
	}

	vis := v.visible()
	head := fmt.Sprintf("%s · %d", title, len(vis))
	if v.filter != "" || v.filtering {
		head += hintStyle.Render(" matching “" + v.filter + "”")
		if v.filtering {
			head += "▌"
		}
	}

	var below []string
	if e, ok := v.picked(); ok {
		below = append(below, "", a.changeSummary(e, width))
		if users := a.sharedBy(e); len(users) > 1 {
			below = append(below, a.colored(ansi.Truncate("⚑ Shared secret: used by "+names(users)+". Check each of them.", width, "…"), colorWarn))
		}
	}
	var status string
	switch {
	case v.more:
		status = "Reading the next page…"
	case v.moreErr != nil:
		status = a.colored("Could not read the next page: "+oneLine(v.moreErr), colorWarn)
	case v.next != "":
		status = "More to read: ↓ at the end, or n, reads the next page."
	case len(v.events) > 0:
		status = "That is all CloudTrail has."
	}
	if v.filter != "" && v.next != "" {
		status += " The filter looks in the pages read so far."
	}
	if status != "" {
		below = append(below, hintStyle.Render(ansi.Truncate(status, width, "…")))
	}
	below = append(below, strings.Split(hintStyle.Render(ansi.Wordwrap(changesNote, width, "")), "\n")...)
	below = append(below, hintStyle.Render(ansi.Truncate("$ "+a.changesCommand(), width, "…")))
	if v.note != "" {
		below = append(below, "", ansi.Wordwrap(v.note, width, ""))
	}
	keys := "enter full event · n more · / filter · c copy command · r refresh · esc back · ? help · q quit"
	for _, k := range []string{keys,
		"enter event · n more · / filter · c copy · r refresh · esc back · ? help · q quit",
		"enter event · n more · / filter · c copy · esc back · ? help",
		"enter event · n more · / filter · esc back · ? help",
	} {
		keys = k
		if ansi.StringWidth(k) <= width {
			break
		}
	}
	if v.filtering {
		keys = "type to filter · enter done · esc clear"
	}
	below = append(below, "", hintStyle.Render(ansi.Truncate(keys, width, "…")))
	room := max(2, a.height-1-2-2-1-lipglossHeight(below)) // top bar, padding, title and blank, header

	header := []string{"WHEN", "WHO", "ACTION", "RESOURCE"}
	var rows [][]string
	for _, i := range vis {
		e := v.events[i]
		rows = append(rows, []string{short(v.at, e.At), whoText(e), a.actionText(e, !prod && a.eventProd(e)), a.resourceText(e)})
	}

	var b strings.Builder
	b.WriteString(ansi.Truncate(head, width, "…") + "\n\n")
	if len(rows) == 0 {
		empty := "No changes in the last 90 days in this region."
		switch {
		case v.filter != "":
			empty = "Nothing read so far matches the filter."
		case v.next != "":
			empty = "None on this page. Press n to read the next one."
		case v.service != "":
			empty = "No changes to " + v.service + " in the last 90 days in this region."
		}
		b.WriteString(hintStyle.Render("  "+empty) + "\n")
	} else {
		b.WriteString(table(header, rows, min(v.cursor, len(rows)-1), room, width, a.colored("› ", colorAccent)))
	}
	b.WriteString(strings.Join(below, "\n"))
	return b.String()
}

// changeSummary is one line about the picked event, under the list.
func (a App) changeSummary(e changes.Event, width int) string {
	line := orDash(e.Name) + " · " + ago(a.chg.at, e.At) + " · " + e.ServiceName() + " · " + e.Region
	if e.Role != "" {
		line += " · role " + e.Role
	}
	return ansi.Truncate(line, width, "…")
}

// eventBody is the picked event in full. The request shows field names
// only: it can hold settings and secrets.
func (a App) eventBody(title string, width int) string {
	v := a.chg
	e, _ := v.picked()
	var lines []string
	// add is one labeled fact; a long one wraps under its text, and a
	// long word (an ARN) breaks where it must.
	add := func(label, text string) {
		for i, l := range strings.Split(ansi.Wrap(text, max(10, width-10), " /:"), "\n") {
			if i == 0 {
				lines = append(lines, pad(label, 10)+l)
			} else {
				lines = append(lines, strings.Repeat(" ", 10)+l)
			}
		}
	}
	result := a.colored("worked", colorGood)
	if e.Error != "" {
		result = a.colored("failed: "+e.Error, colorBad)
	}
	lines = append(lines, boldStyle.Render(e.Action)+hintStyle.Render(" · "+e.Source)+" · "+result, "")
	add("When", e.At.UTC().Format("2006-01-02 15:04:05 UTC")+" ("+ago(v.at, e.At)+")")
	who := orDash(e.Name) + hintStyle.Render(" · "+e.Who.String())
	add("Who", who)
	if e.Role != "" {
		add("Role", e.Role)
	}
	if e.Through != "" {
		add("Through", e.Through)
	}
	add("Region", orDash(e.Region))
	for i, r := range e.Resources {
		label := ""
		if i == 0 {
			label = "Resource"
		}
		text := r.Name
		if r.Type != "" {
			text += hintStyle.Render(" · " + r.Type)
		}
		add(label, text)
	}
	if users := a.sharedBy(e); len(users) > 0 {
		text := "Used by " + names(users)
		if len(users) > 1 {
			text = a.colored("⚑ Shared secret: used by "+names(users)+". Check each of them.", colorWarn)
		}
		add("Secret", text)
	}
	add("Event ID", e.ID)
	lines = append(lines, "", boldStyle.Render("Request fields")+hintStyle.Render(" · names only; values are hidden"))
	if len(e.Fields) == 0 {
		lines = append(lines, hintStyle.Render("  none"))
	}
	for _, f := range e.Fields {
		lines = append(lines, "  "+f+hintStyle.Render(" ·····"))
	}
	lines = append(lines, "", hintStyle.Render("Command behind this (prints the whole event, values included):"))
	for _, l := range strings.Split(ansi.Wrap("$ "+a.eventCommand(e), width-2, " "), "\n") {
		lines = append(lines, "  "+hintStyle.Render(l))
	}

	var below []string
	if v.note != "" {
		below = append(below, "", ansi.Wordwrap(v.note, width, ""))
	}
	room := a.height - 1 - 2 - 2 - 1 - 1 - lipglossHeight(below) // top bar, padding, title and blank, blank, keys
	keys := "c copy command · esc back to the list · q quit"
	if len(lines) > room {
		keys = "↑↓ scroll · " + keys
		room = max(1, room-1) // keep a line for "lines x–y of n"
	}
	room = max(1, room)
	offset := min(v.offset, max(0, len(lines)-room))
	end := min(len(lines), offset+room)

	var b strings.Builder
	b.WriteString(ansi.Truncate(title, width, "…") + "\n\n")
	for _, l := range lines[offset:end] {
		b.WriteString(ansi.Truncate(l, width, "…") + "\n")
	}
	if end-offset < len(lines) {
		b.WriteString(hintStyle.Render(fmt.Sprintf("lines %d–%d of %d", offset+1, end, len(lines))) + "\n")
	}
	for _, l := range below {
		b.WriteString(l + "\n")
	}
	b.WriteString("\n" + hintStyle.Render(ansi.Truncate(keys, width, "…")))
	return b.String()
}

// eventProd reports whether a change is to something in production, by the
// name of the resource it touched.
func (a App) eventProd(e changes.Event) bool {
	r, ok := e.Main()
	return ok && a.isProd(changes.ShortName(r.Name), nil)
}
