package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// resKind is which list the resources screen shows.
type resKind int

const (
	resStacks resKind = iota
	resDatabases
	resSecrets
)

// title is the list's name on screen.
func (k resKind) title() string {
	return [...]string{"stacks", "databases", "secret names"}[k]
}

// resourceFuncs read the lists. main passes the inventory ones; demo mode
// and tests pass made-up ones. Without them the lists make no AWS calls.
type resourceFuncs struct {
	stacks  inventory.StacksFunc
	stackOf inventory.StackOfFunc
	dbs     inventory.DatabasesFunc
	secrets inventory.SecretNamesFunc
	parts   inventory.PartsFunc
	stackPt inventory.StackPartsFunc
	exports inventory.ExportsFunc
	imports inventory.ImportsFunc
}

// WithStacks sets how the app lists stacks and finds a service's stack.
func (a App) WithStacks(list inventory.StacksFunc, of inventory.StackOfFunc) App {
	a.rf.stacks, a.rf.stackOf = list, of
	return a
}

// WithParts sets how the app lists logins, files, and websites, and finds
// the ones a stack made.
func (a App) WithParts(list inventory.PartsFunc, of inventory.StackPartsFunc) App {
	a.rf.parts, a.rf.stackPt = list, of
	return a
}

// WithExports sets how the app lists CloudFormation exports and the
// stacks importing one, to link services to databases.
func (a App) WithExports(list inventory.ExportsFunc, imports inventory.ImportsFunc) App {
	a.rf.exports, a.rf.imports = list, imports
	return a
}

// WithDatabases sets how the app lists RDS databases.
func (a App) WithDatabases(f inventory.DatabasesFunc) App {
	a.rf.dbs = f
	return a
}

// WithSecretNames sets how the app lists secret names.
func (a App) WithSecretNames(f inventory.SecretNamesFunc) App {
	a.rf.secrets = f
	return a
}

// resourcesView is the stacks, databases, or secret names list, reached
// from the palette.
type resourcesView struct {
	kind      resKind
	gen       int // goes up each time it opens, so old answers are dropped
	loading   bool
	err       error
	stacks    []inventory.Stack
	dbs       []inventory.Database
	secrets   []inventory.SecretName
	problems  []string
	at        time.Time
	cursor    int // counted in the filtered rows
	filter    string
	filtering bool
	note      string
	asking    bool // listing secrets is billed: waiting for y or n

	// Set when opened from the Service screen's product column.
	pick  string              // the row to select once the list is read
	only  []inventory.Service // for secrets: show only those these services read
	scope string              // says what only shows, like "read by storefront in staging"
	from  screen              // where esc goes: the screen it was opened on
	prev  *resourcesView      // the list open before this one, as it was; put back on esc
}

// resourcesMsg is the answer to reading a list.
type resourcesMsg struct {
	gen      int
	stacks   []inventory.Stack
	dbs      []inventory.Database
	secrets  []inventory.SecretName
	problems []string
	err      error
}

// openResources shows a list and reads it. Listing secrets is billed, so
// for secrets it first asks, once for each profile and region.
func (a App) openResources(kind resKind) (App, tea.Cmd) {
	from, prev := backTo(a.screen), (*resourcesView)(nil)
	switch {
	case a.screen == screenResources:
		from, prev = a.res.from, a.res.prev // r: the same way back
	case a.res.from != 0 && !a.res.loading && !a.res.asking:
		// A list is still open under this screen: keep it for going back.
		old := a.res
		prev = &old
	}
	a.screen = screenResources
	a.res = resourcesView{kind: kind, gen: a.res.gen + 1, loading: true, from: from, prev: prev}
	if kind == resSecrets && !a.billedOK[a.billedKey()] && a.rf.secrets != nil {
		a.res.loading, a.res.asking = false, true
		return a, nil
	}
	return a, a.readResources()
}

// billedKey is what a yes to a billed list is kept under: AWS bills by
// account and region, and each profile and region is read on its own.
func (a App) billedKey() string { return a.profile.Name + "@" + a.profile.Region }

// readResources reads the open list.
func (a App) readResources() tea.Cmd {
	kind := a.res.kind
	gen, profile, pin, rf := a.res.gen, a.profile.Name, a.pin(), a.rf
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		ctx = pin.ctx(ctx, profile)
		msg := resourcesMsg{gen: gen}
		switch kind {
		case resStacks:
			if rf.stacks == nil {
				return resourcesMsg{gen: gen, err: errNoAWS}
			}
			msg.stacks, msg.err = rf.stacks(ctx, profile)
		case resDatabases:
			if rf.dbs == nil {
				return resourcesMsg{gen: gen, err: errNoAWS}
			}
			var l inventory.DatabaseList
			l, msg.err = rf.dbs(ctx, profile)
			msg.dbs, msg.problems = l.Databases, l.Problems
		case resSecrets:
			if rf.secrets == nil {
				return resourcesMsg{gen: gen, err: errNoAWS}
			}
			var l inventory.SecretList
			l, msg.err = rf.secrets(ctx, profile)
			msg.secrets, msg.problems = l.Secrets, l.Problems
		}
		return msg
	}
}

// loadedResources keeps the list read.
func (a App) loadedResources(msg resourcesMsg) App {
	v := &a.res
	v.loading, v.err, v.at = false, msg.err, time.Now()
	v.stacks, v.dbs, v.secrets, v.problems = msg.stacks, msg.dbs, msg.secrets, msg.problems
	v.cursor = min(v.cursor, max(0, v.rows()-1))
	if v.pick != "" {
		for i, row := range v.visible() {
			if v.nameOf(row) == v.pick {
				v.cursor = i
			}
		}
		v.pick = ""
	}
	return a
}

// nameOf is row i's name.
func (v resourcesView) nameOf(i int) string {
	switch v.kind {
	case resStacks:
		return v.stacks[i].Name
	case resDatabases:
		return v.dbs[i].ID
	}
	return v.secrets[i].Name
}

// matchText is the text of row i that the filter looks in.
func (v resourcesView) matchText(i int) string {
	switch v.kind {
	case resStacks:
		s := v.stacks[i]
		return s.Name + " " + inventory.StatusText(s.Status)
	case resDatabases:
		d := v.dbs[i]
		return d.ID + " " + d.Engine + " " + d.Status
	}
	s := v.secrets[i]
	return s.Name + " " + s.Store
}

// visible is the index of each row that matches the filter.
func (v resourcesView) visible() []int {
	n := [...]int{len(v.stacks), len(v.dbs), len(v.secrets)}[v.kind]
	want := strings.ToLower(v.filter)
	var out []int
	for i := range n {
		if v.only != nil && v.kind == resSecrets && !slices.ContainsFunc(v.only, v.secrets[i].Uses) {
			continue
		}
		if want == "" || strings.Contains(strings.ToLower(v.matchText(i)), want) {
			out = append(out, i)
		}
	}
	return out
}

// copiedNote is the note after c copies n commands.
func copiedNote(n int) string {
	if n == 1 {
		return "Copied the command. Some terminals block this; then select it instead."
	}
	return fmt.Sprintf("Copied %d commands. Some terminals block this; then select them instead.", n)
}

// leaveResources is esc: back to the screen the list was opened on, and
// the list before it, if any, put back as it was.
func (a App) leaveResources() App {
	a.screen = a.res.from
	gen := a.res.gen + 1 // drops answers still on the way
	if a.res.prev != nil {
		a.res = *a.res.prev
	} else {
		a.res = resourcesView{}
	}
	a.res.gen = gen
	return a
}

// rows counts the rows shown.
func (v resourcesView) rows() int { return len(v.visible()) }

func (a App) updateResources(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	v := &a.res
	v.note = ""
	if v.asking {
		switch msg.String() {
		case "q":
			return a, tea.Quit
		case "y":
			if a.billedOK == nil {
				a.billedOK = map[string]bool{}
			}
			a.billedOK[a.billedKey()] = true
			v.asking, v.loading = false, true
			return a, a.readResources()
		case "n", "esc":
			a = a.leaveResources()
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
		a = a.leaveResources()
	case "r":
		if !v.loading {
			old := *v
			a, cmd := a.openResources(old.kind)
			a.res.filter, a.res.only, a.res.scope = old.filter, old.only, old.scope
			if rows := old.visible(); old.cursor < len(rows) {
				a.res.pick = old.nameOf(rows[old.cursor])
			}
			return a, cmd
		}
	case "/":
		if !v.loading && v.err == nil {
			v.filtering = true
		}
	case "up", "k":
		v.cursor = max(0, v.cursor-1)
	case "down", "j":
		v.cursor = min(max(0, rows-1), v.cursor+1)
	case "home", "g":
		v.cursor = 0
	case "end", "G":
		v.cursor = max(0, rows-1)
	case "enter":
		if rows == 0 || v.kind == resStacks {
			break
		}
		users := a.usedBy(v.visible()[v.cursor])
		if len(users) == 0 {
			v.note = "No service here uses it, so there is nothing to open."
			break
		}
		return a.openService(users[0], false)
	case "c":
		cmds := a.resourceCommands()
		v.note = copiedNote(len(cmds))
		return a, tea.SetClipboard(strings.Join(cmds, "\n"))
	}
	return a, nil
}

// usedBy is the services on Home that use database or secret i.
func (a App) usedBy(i int) []inventory.Service {
	var out []inventory.Service
	w := a.wiring()
	for _, s := range a.home.snap.Services {
		switch a.res.kind {
		case resDatabases:
			if _, ok := w.Uses(a.res.dbs[i], s); ok {
				out = append(out, s)
			}
		case resSecrets:
			if a.res.secrets[i].Uses(s) {
				out = append(out, s)
			}
		}
	}
	return out
}

// names joins service names.
func names(services []inventory.Service) string {
	var out []string
	for _, s := range services {
		out = append(out, s.Name)
	}
	return strings.Join(out, ", ")
}

// resourceCommands are the AWS CLI commands that read the list on screen.
func (a App) resourceCommands() []string {
	end := " --profile " + a.profile.Name
	if r := a.cliRegion(a.profile.Name); r != "" {
		end += " --region " + r
	}
	switch a.res.kind {
	case resStacks:
		return []string{"aws cloudformation describe-stacks" + end}
	case resDatabases:
		return []string{"aws rds describe-db-clusters" + end, "aws rds describe-db-instances" + end}
	}
	return []string{"aws secretsmanager list-secrets" + end, "aws ssm describe-parameters" + end}
}

// healthText is a stack status in colored words.
func (a App) healthText(status string) string {
	text := inventory.StatusText(status)
	switch inventory.StackHealth(status) {
	case inventory.HealthBad:
		return a.colored(text, colorBad)
	case inventory.HealthWarn, inventory.HealthWorking:
		return a.colored(text, colorWarn)
	}
	return a.colored(text, colorGood)
}

// ago says when t was, or "–" if never.
func ago(now, t time.Time) string {
	if t.IsZero() {
		return "–"
	}
	return inventory.Since(now, t) + " ago"
}

// resourcesBody is the list screen below the top bar.
func (a App) resourcesBody() string {
	v := a.res
	width := max(a.width, 20) - 4 // 4 is the body padding
	title := boldStyle.Render(v.kind.title())
	switch {
	case v.asking:
		ask := "List the secret names? This reads names only, never values, with " +
			"secretsmanager:ListSecrets, which AWS bills at about $0.05 per 10,000 calls " +
			"(one call for every 100 secrets). Parameter Store names are free. Binnacle asks once " +
			"for each profile and region, until you quit."
		return title + "\n\n" + ansi.Wordwrap(ask, width, "") + "\n\n" + hintStyle.Render("y list them · n back · q quit")
	case v.loading:
		return title + "\n\nReading " + v.kind.title() + "…\n\n" + hintStyle.Render("esc back · q quit")
	case v.err != nil:
		return title + "\n\n" + errorText(v.err) + "\n\n" + hintStyle.Render("r try again · esc back · q quit")
	}
	vis := v.visible()
	head := fmt.Sprintf("%s · %d", title, len(vis))
	if v.scope != "" {
		head += hintStyle.Render(" " + v.scope)
	}
	if v.filter != "" || v.filtering {
		head += hintStyle.Render(" matching “" + v.filter + "”")
		if v.filtering {
			head += "▌"
		}
	}

	var below []string
	if len(vis) > 0 {
		below = a.resourceDetail(vis[min(v.cursor, len(vis)-1)], width)
	}
	for _, p := range v.problems {
		below = append(below, a.colored(ansi.Truncate("Could not read "+p, width, "…"), colorWarn))
	}
	cmds := a.resourceCommands()
	below = append(below, "", hintStyle.Render(ansi.Truncate("$ "+cmds[0], width, "…")))
	if v.note != "" {
		below = append(below, "", ansi.Wordwrap(v.note, width, ""))
	}
	open := ""
	if v.kind != resStacks {
		open = "enter open service · "
	}
	var keys string
	for _, k := range []string{
		open + "/ filter · c copy commands · r refresh · esc back · ? help · q quit",
		open + "/ filter · c copy · r refresh · esc back · ? help · q quit",
		open + "/ filter · c copy · r refresh · esc back · ? help",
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

	var header []string
	var rows [][]string
	switch v.kind {
	case resStacks:
		header = []string{"NAME", "STATUS", "CHANGED"}
		for _, i := range vis {
			s := v.stacks[i]
			rows = append(rows, []string{s.Name, a.healthText(s.Status), ago(v.at, s.LastChange())})
		}
	case resDatabases:
		header = []string{"NAME", "STATUS", "NOTES", "USED BY", "ENGINE"}
		for _, i := range vis {
			d := v.dbs[i]
			used := names(a.usedBy(i))
			if used == "" {
				used = hintStyle.Render("–")
			}
			rows = append(rows, []string{d.ID, a.dbStatus(d.Status), orDash(a.dbNotes(d)), used, d.Engine + " " + d.Version})
		}
	case resSecrets:
		header = []string{"NAME", "STORE", "CHANGED", "USED BY"}
		for _, i := range vis {
			s := v.secrets[i]
			used := names(a.usedBy(i))
			if used == "" {
				used = hintStyle.Render("none here")
			}
			rows = append(rows, []string{s.Name, shortStore(s), ago(v.at, s.Changed), used})
		}
	}

	var b strings.Builder
	b.WriteString(ansi.Truncate(head, width, "…") + "\n\n")
	if len(rows) == 0 {
		empty := "None in this profile and region."
		if v.filter != "" {
			empty = "Nothing matches the filter."
		}
		b.WriteString(hintStyle.Render("  "+empty) + "\n")
	} else {
		b.WriteString(table(header, rows, min(v.cursor, len(rows)-1), room, width, a.colored("› ", colorAccent)))
	}
	b.WriteString(strings.Join(below, "\n"))
	return b.String()
}

// shortStore is where a secret is kept, for a narrow column.
func shortStore(s inventory.SecretName) string {
	switch {
	case s.Store != "Parameter Store":
		return "Secrets Manager"
	case s.Type == "SecureString":
		return "Parameter (secure)"
	}
	return "Parameter (plain)"
}

// short says how long ago t was, like "4d", or "–" if never.
func short(now, t time.Time) string {
	if t.IsZero() {
		return "–"
	}
	return inventory.Since(now, t)
}

// storeText is where a secret is kept, in words.
func storeText(s inventory.SecretName) string {
	if s.Store == "Parameter Store" {
		return "Parameter Store (" + s.Type + ")"
	}
	return s.Store
}

// dbStatus is a database status in a colored word.
func (a App) dbStatus(s string) string {
	switch s {
	case "available":
		return a.colored(s, colorGood)
	case "stopped", "stopping":
		return a.colored(s, colorInfo)
	case "failed", "incompatible-parameters", "incompatible-network", "storage-full", "inaccessible-encryption-credentials":
		return a.colored(s, colorBad)
	}
	return a.colored(s, colorWarn)
}

// dbNotes are the risky settings of a database, colored, or "".
func (a App) dbNotes(d inventory.Database) string {
	var out []string
	if d.Public {
		out = append(out, a.colored("open to the internet", colorBad))
	}
	if !d.Encrypted {
		out = append(out, a.colored("not encrypted", colorWarn))
	}
	return strings.Join(out, ", ")
}

// yesNo is "yes" or "no".
func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// resourceDetail is the picked row in full, below the list.
func (a App) resourceDetail(i, width int) []string {
	v := a.res
	out := []string{""}
	add := func(text string) {
		out = append(out, strings.Split(ansi.Wordwrap(text, width, ""), "\n")...)
	}
	switch v.kind {
	case resStacks:
		s := v.stacks[i]
		line := boldStyle.Render("Stack "+s.Name) + " · " + a.healthText(s.Status)
		if s.Nested {
			line += hintStyle.Render(" · made by another stack")
		}
		out = append(out, line)
		if s.Reason != "" {
			add("Why: " + s.Reason)
		}
		facts := "Made " + ago(v.at, s.Created)
		if !s.Updated.IsZero() {
			facts += " · last changed " + ago(v.at, s.Updated)
		}
		if s.Description != "" {
			facts += " · " + s.Description
		}
		add(facts)
	case resDatabases:
		d := v.dbs[i]
		kind := "instance"
		if d.Cluster {
			kind = "cluster of " + count(len(d.Members), "instance")
			if len(d.Members) > 0 {
				kind += " (writer " + d.Members[0] + ")"
			}
		}
		out = append(out, boldStyle.Render("Database "+d.ID)+hintStyle.Render(" · "+kind))
		size := d.Class
		if d.StorageGB > 0 {
			size += fmt.Sprintf(" · %d GB", d.StorageGB)
		}
		add(strings.Trim(size, " ·") + " · Multi-AZ " + yesNo(d.MultiAZ) + " · encrypted " + yesNo(d.Encrypted) +
			" · open to the internet " + yesNo(d.Public))
		if len(d.Hosts) > 0 {
			add(fmt.Sprintf("Address %s:%d", d.Hosts[0], d.Port))
		}
		if links := a.wiring().Users(d, a.home.snap.Services); len(links) > 0 {
			var parts []string
			for _, l := range links {
				parts = append(parts, l.Service.Name+hintStyle.Render(" ("+l.Text()+")"))
			}
			add("Used by " + strings.Join(parts, ", "))
		} else {
			out = append(out, hintStyle.Render(ansi.Truncate("No service found using it, by settings, its RDS secret, or CloudFormation. No secret value is read.", width, "…")))
		}
	case resSecrets:
		s := v.secrets[i]
		out = append(out, boldStyle.Render(ansi.Truncate(s.Name, width-20, "…"))+hintStyle.Render(" · "+storeText(s)+" · name only"))
		facts := "Changed " + ago(v.at, s.Changed)
		if !s.Accessed.IsZero() {
			facts += " · last read " + ago(v.at, s.Accessed)
		}
		if s.Store == "Secrets Manager" {
			facts += " · rotates " + yesNo(s.Rotates)
		}
		add(facts)
		if users := a.usedBy(i); len(users) > 0 {
			add("Used by " + names(users))
		} else {
			out = append(out, hintStyle.Render(ansi.Truncate("No ECS or App Runner service here uses it. Other tools may.", width, "…")))
		}
	}
	return out
}
