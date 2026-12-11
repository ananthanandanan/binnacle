package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/secrets"
	"github.com/ananthanandanan/binnacle/internal/settings"
)

// serviceView is the Service screen: one service in full.
type serviceView struct {
	from     screen       // where esc goes: the screen it was opened on
	prev     *serviceView // the service open before this one, as it was; put back on esc
	describe inventory.DetailFunc
	target   inventory.Service // the service picked on Home
	loading  bool
	detail   inventory.Detail
	err      error
	offset   int    // the first line shown, when the screen scrolls
	note     string // a one-line message, like "Copied 2 commands"

	// v checks that every secret key the service asks for is there.
	asking  []secrets.Need     // the secrets v will read, while it asks y or n
	waiting bool               // reading secrets
	keys    []settings.Setting // the secret settings with what reading found; nil before v
	read    int                // how many secrets were read

	// The CloudFormation stack that made the service, read next to it.
	stack        inventory.Stack
	stackFound   bool
	stackErr     error
	stackLoading bool

	// The highlighted row of the product column, once [ or ] moved it;
	// before that, the open service's row.
	sideAt    int
	sideMoved bool
}

// stackMsg is the answer to finding a service's stack.
type stackMsg struct {
	profile string
	target  inventory.Service
	stack   inventory.Stack
	found   bool
	err     error
}

// serviceSecretsMsg is what reading the service's secrets gave.
type serviceSecretsMsg struct {
	profile string
	target  inventory.Service
	found   secrets.Found
	read    int
}

// detailMsg is the answer to a describe, for one service of one profile.
type detailMsg struct {
	profile string
	target  inventory.Service
	detail  inventory.Detail
	err     error
}

// sameService reports whether a and b are the same service.
func sameService(a, b inventory.Service) bool {
	return a.Kind == b.Kind && a.Cluster == b.Cluster && a.Name == b.Name
}

// WithDetail sets how the app reads one service for the Service screen.
// main passes inventory.Describe; demo mode and tests pass made-up ones.
// Without it, the Service screen makes no AWS calls.
func (a App) WithDetail(f inventory.DetailFunc) App {
	a.svc.describe = f
	return a
}

// openService shows the Service screen for s and starts reading it. fresh
// skips answers kept in the cache, for the r (refresh) key.
func (a App) openService(s inventory.Service, fresh bool) (App, tea.Cmd) {
	from, prev := backTo(a.screen), (*serviceView)(nil)
	switch {
	case a.screen == screenService && sameService(a.svc.target, s):
		from, prev = a.svc.from, a.svc.prev // r: read it again, same way back
	case a.svc.target.Name != "":
		// Another service is still open (maybe under a list or Risks):
		// keep it, so going back finds it as it was.
		old := a.svc
		prev = &old
	}
	a.screen = screenService
	a.svc = serviceView{from: from, prev: prev, describe: a.svc.describe, target: s, loading: true, stackLoading: a.rf.stackOf != nil}
	a, side := a.sideCmd(fresh)
	a, made := a.madeCmd()
	return a, tea.Batch(a.detailCmd(fresh), a.stackCmd(), side, made)
}

// stackCmd finds the stack that made the open service, in the background.
// It is nil when finding stacks is turned off.
func (a App) stackCmd() tea.Cmd {
	of, profile, target, pin := a.rf.stackOf, a.profile.Name, a.svc.target, a.pin()
	if of == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		st, found, err := of(pin.ctx(ctx, profile), profile, target)
		return stackMsg{profile: profile, target: target, stack: st, found: found, err: err}
	}
}

// detailCmd reads the service in the background. The answer comes back to
// Update as a detailMsg.
func (a App) detailCmd(fresh bool) tea.Cmd {
	profile, target, describe := a.profile.Name, a.svc.target, a.pin().describe(a.svc.describe)
	if describe == nil {
		return func() tea.Msg {
			return detailMsg{profile: profile, target: target, err: errors.New("service details are turned off")}
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		d, err := describe(cacheContext(ctx, fresh), profile, target)
		return detailMsg{profile: profile, target: target, detail: d, err: err}
	}
}

// loadedDetail stores a describe answer. The fresh service also replaces
// its row on Home, so going back shows the same state.
func (a App) loadedDetail(msg detailMsg) App {
	a.svc.loading = false
	a.svc.detail, a.svc.err = msg.detail, msg.err
	a.svc.offset = 0
	if msg.err == nil {
		// Change a copy: the old list may be kept in the cache, and is
		// shared with it.
		services := slices.Clone(a.home.snap.Services)
		for i, s := range services {
			if sameService(s, msg.target) {
				services[i] = msg.detail.Service
			}
		}
		a.home.snap.Services = services
	}
	return a
}

// commands are the AWS CLI commands for the service on screen.
func (a App) commands() []string {
	s := a.svc.target
	if !a.svc.loading && a.svc.err == nil {
		s = a.svc.detail.Service
	}
	return inventory.Commands(s, a.profile.Name, a.cliRegion(a.profile.Name))
}

func (a App) updateService(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	v := &a.svc
	v.note = ""
	if v.asking != nil {
		switch msg.String() {
		case "q":
			return a, tea.Quit
		case "y":
			return a.readServiceSecrets()
		case "n", "esc":
			v.asking = nil
		}
		return a, nil
	}
	if it, ok := a.previewing(); ok {
		switch msg.String() {
		case "q", "[", "]", "enter", "up", "k", "down", "j", "home", "g", "end", "G":
		case "esc":
			v.sideMoved, v.offset = false, 0
			return a, nil
		default:
			v.note = "That key is for " + v.target.Name + ": esc goes back to it from " + it.label + "."
			return a, nil
		}
	}
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "esc":
		a.screen = v.from
		if v.prev != nil {
			a.svc = *v.prev // the service before this one, as it was
		} else {
			a.svc = serviceView{describe: a.svc.describe}
		}
	case "r":
		if !v.loading {
			return a.openService(v.target, true)
		}
	case "l":
		if v.loading || v.err != nil {
			break
		}
		if len(v.detail.Logs) == 0 {
			v.note = "Binnacle cannot tell where this service writes its logs."
			break
		}
		return a.openLogs(0)
	case "d":
		if v.loading || v.err != nil {
			break
		}
		return a.openPick()
	case "v":
		if v.loading || v.err != nil || v.waiting {
			break
		}
		needs := secrets.Needs(a.profile.Name, v.detail.Settings)
		switch {
		case a.readSecret == nil:
			v.note = "Reading secrets is turned off."
		case len(needs) == 0:
			v.note = "No setting here comes from a secret, so there is nothing to check."
		default:
			v.asking = needs
		}
	case "e":
		if v.loading || v.err != nil {
			break
		}
		return a.openAcross(false)
	case "t":
		if v.loading || v.err != nil {
			break
		}
		if v.target.Kind != inventory.KindECS {
			v.note = "App Runner does not show its instances, so there are no tasks to list."
			break
		}
		return a.openTasks()
	case "w":
		if v.loading || v.err != nil {
			break
		}
		if v.target.Kind != inventory.KindECS {
			v.note = "Deploy watch is for ECS services only, for now."
			break
		}
		return a.openWatch()
	case "h":
		return a.openChanges(v.target.Name)
	case "c":
		cmds := a.commands()
		v.note = fmt.Sprintf("Copied %d commands. Some terminals block this; then select them instead.", len(cmds))
		if len(cmds) == 1 {
			v.note = "Copied the command. Some terminals block this; then select it instead."
		}
		return a, tea.SetClipboard(strings.Join(cmds, "\n"))
	case "[":
		return a.moveSide(-1)
	case "]":
		return a.moveSide(+1)
	case "enter":
		return a.openSide()
	case "up", "k":
		v.offset = max(0, v.offset-1)
	case "down", "j":
		v.offset++ // serviceBody stops it at the end
	case "home", "g":
		v.offset = 0
	case "end", "G":
		v.offset = 1 << 30
	}
	return a, nil
}

// serviceBody is the Service screen below the top bar.
func (a App) serviceBody() string {
	v := a.svc
	keys := "esc back · q quit"
	switch {
	case v.loading:
		return "Reading " + v.target.Name + "…\n\n" + hintStyle.Render(keys)
	case v.err != nil:
		return errorText(v.err) + "\n\n" + hintStyle.Render("r try again · "+keys)
	}

	width := max(a.width, 20) - 4 // 4 is the body padding
	// The product's other parts: a column on a wide screen, else a line.
	side, strip := a.sideColumn(), ""
	if side != nil && a.width < sideWide {
		side, strip = nil, a.sideStrip(width)
	}
	if side != nil {
		width -= sideWidth + 3 // the column and " │ "
	}
	lines := a.serviceLines(width)
	preview, previewing := a.previewing()
	if previewing {
		lines = a.previewLines(preview, width)
	}

	var below []string
	switch {
	case v.asking != nil:
		below = append(below, "")
		below = append(below, a.askLines(v.asking, secretCount(v.detail.Settings), width)...)
	case v.waiting:
		below = append(below, "", "Reading "+count(v.read, "secret")+"…")
	}
	if v.note != "" {
		below = append(below, "", v.note)
	}
	room := a.height - 1 - 2 - 1 - 1 - len(below) // top bar, padding, blank line, keys
	if strip != "" {
		room -= 2 // the strip and a blank line
	}
	scroll := ""
	if len(lines) > room {
		scroll = "↑↓ scroll · "
		room = max(1, room-1) // keep a line for "lines x–y of n"
	}
	// The longest keys line that fits; ? help lists them all.
	for _, k := range []string{
		"w watch deploy · v check keys · e every env · h changes · t tasks · l logs · d diff · c copy · r refresh · esc back · ? help · q quit",
		"w watch · v keys · e envs · h changes · t tasks · l logs · d diff · c copy · r refresh · esc back · ? help · q quit",
		"w watch · v keys · e envs · h changes · t tasks · l logs · d diff · c copy · esc back · ? help · q quit",
		"w watch · v keys · e envs · h changes · t tasks · l logs · d diff · esc back · ? help",
		"w watch · v keys · e envs · h changes · t tasks · l logs · d diff · ? help",
		"w watch · v keys · e envs · t tasks · l logs · d diff · ? help",
	} {
		keys = scroll + k
		if ansi.StringWidth(keys) <= width {
			break
		}
	}
	if v.asking != nil {
		keys = "y read · n cancel · q quit"
	}
	if previewing {
		keys = scroll + "[ ] move · enter open its list · esc back to " + v.target.Name + " · q quit"
		if preview.order == rowPart || preview.gap {
			keys = scroll + "[ ] move · esc back to " + v.target.Name + " · q quit"
		}
	}
	room = max(1, room)
	offset := min(v.offset, max(0, len(lines)-room))
	end := min(len(lines), offset+room)

	var b strings.Builder
	if strip != "" {
		b.WriteString(strip + "\n\n")
	}
	for _, l := range lines[offset:end] {
		b.WriteString(ansi.Truncate(l, width, "…") + "\n")
	}
	if end-offset < len(lines) {
		b.WriteString(hintStyle.Render(fmt.Sprintf("lines %d–%d of %d", offset+1, end, len(lines))) + "\n")
	}
	for _, l := range below {
		b.WriteString(ansi.Truncate(l, width, "…") + "\n")
	}
	b.WriteString("\n" + hintStyle.Render(ansi.Truncate(keys, width, "…")))
	if side != nil {
		return besideColumn(side, b.String(), a.height-1-2)
	}
	return b.String()
}

// serviceLines is everything about the service, one screen line each.
// Lines longer than width are cut later, except events and commands, which
// wrap so nothing is lost.
func (a App) serviceLines(width int) []string {
	d := a.svc.detail
	s := d.Service
	var out []string
	add := func(l ...string) { out = append(out, l...) }
	section := func(title string) { add("", boldStyle.Render(title)) }

	add(boldStyle.Render(s.Name) + "  " + a.stateMark(s.State) + " " + s.State.String())
	facts := []string{string(s.Kind)}
	if s.Cluster != "" {
		facts = append(facts, "cluster "+s.Cluster)
	}
	if s.Desired >= 0 {
		facts = append(facts, fmt.Sprintf("%d/%d tasks running", s.Running, s.Desired))
	}
	if size := strings.Trim(d.CPU+" · "+d.Memory, " ·"); size != "" {
		facts = append(facts, size)
	}
	add(strings.Join(facts, " · "))
	section("Secret keys")
	switch n := secretCount(d.Settings); {
	case a.svc.keys != nil:
		add(a.keyLines(width)...)
	case n == 0:
		add(hintStyle.Render("  No setting comes from a secret."))
	default:
		from := count(len(secrets.Needs(a.profile.Name, d.Settings)), "secret")
		add("  " + count(n, "setting") + " from " + from + hintStyle.Render(" · press v to check every key is there"))
	}

	section("Links")
	add(a.serviceLinks(width)...)

	if s.Kind == inventory.KindAppRunner {
		section("Service")
		deployed := "–"
		if !s.LastDeploy.IsZero() {
			deployed = inventory.Since(d.At, s.LastDeploy) + " ago"
		}
		url := "–"
		if s.URL != "" {
			url = "https://" + s.URL
		}
		add(a.pairs([][2]string{
			{"URL", url},
			{"Health check", orDash(d.HealthCheck)},
			{"Source", orDash(inventory.ShortImage(d.Source))},
			{"Instance role", orDash(d.InstanceRole)},
			{"Last change", deployed},
		})...)
	} else {
		section("Deploys")
		if len(s.Deployments) == 0 {
			add(hintStyle.Render("  No deploys reported."))
		}
		for i, dep := range s.Deployments {
			which := "now"
			if i > 0 {
				which = "old"
			}
			started := ""
			if !dep.Started.IsZero() {
				started = "  started " + inventory.Since(d.At, dep.Started) + " ago"
			}
			add(fmt.Sprintf("  %s %s  %s  %s  %d/%d tasks%s", a.rolloutMark(dep.Rollout), which, dep.Version,
				rolloutText(dep.Rollout), dep.Running, dep.Desired, started))
			if dep.Rollout != "COMPLETED" && dep.Reason != "" {
				add(wrap(dep.Reason, width, "      ", hintStyle)...)
			}
		}

		section("Containers")
		if len(d.Containers) == 0 {
			add(hintStyle.Render("  No containers reported."))
		} else {
			add(a.containerTable(d.Containers)...)
		}

		section("Roles")
		add(a.pairs([][2]string{
			{"Task role", orDash(d.TaskRole)},
			{"Execution role", orDash(d.ExecutionRole)},
		})...)

		section("Recent events")
		if len(s.Events) == 0 {
			add(hintStyle.Render("  No events."))
		}
		prefix := "(service " + s.Name + ") "
		for _, e := range s.Events {
			when := fmt.Sprintf("%-4s", inventory.Since(d.At, e.At))
			msg := wrap(strings.TrimPrefix(e.Message, prefix), width, "        ", lipgloss.NewStyle())
			msg[0] = "  " + hintStyle.Render(when) + "  " + strings.TrimLeft(msg[0], " ")
			add(msg...)
		}
	}

	section("Logs")
	if len(d.Logs) == 0 {
		add(hintStyle.Render("  Binnacle cannot tell where this service writes its logs."))
	}
	for _, l := range d.Logs {
		where := "  " + l.Group
		if l.Container != "" {
			where += hintStyle.Render("  (container " + l.Container + ")")
		}
		add(where)
	}
	if len(d.Logs) > 0 {
		add(hintStyle.Render("  Press l to read them."))
	}

	section("Command behind this")
	add(hintStyle.Render("  Run these to read the same data yourself. Binnacle never runs them."))
	for _, c := range a.commands() {
		// "$ " marks where each command starts, since long ones wrap.
		lines := wrap(c, width, "      ", lipgloss.NewStyle())
		lines[0] = "    " + hintStyle.Render("$") + " " + strings.TrimLeft(lines[0], " ")
		add(lines...)
	}
	return out
}

// containerTable lists the containers with a header row.
func (a App) containerTable(cs []inventory.Container) []string {
	rows := [][]string{{"NAME", "ESSENTIAL", "PORTS", "IMAGE"}}
	for _, c := range cs {
		essential := "no (sidecar)"
		if c.Essential {
			essential = "yes"
		}
		var ports []string
		for _, p := range c.Ports {
			ports = append(ports, fmt.Sprint(p))
		}
		rows = append(rows, []string{c.Name, essential, orDash(strings.Join(ports, ",")), inventory.ShortImage(c.Image)})
	}
	widths := make([]int, 4)
	for _, r := range rows {
		for i, cell := range r {
			widths[i] = max(widths[i], lipgloss.Width(cell))
		}
	}
	var out []string
	for n, r := range rows {
		var parts []string
		for i, cell := range r {
			parts = append(parts, cell+strings.Repeat(" ", widths[i]-lipgloss.Width(cell)))
		}
		line := "  " + strings.TrimRight(strings.Join(parts, "  "), " ")
		if n == 0 {
			line = hintStyle.Render(line)
		}
		out = append(out, line)
	}
	return out
}

// pairs lines up label and value pairs.
func (a App) pairs(ps [][2]string) []string {
	w := 0
	for _, p := range ps {
		w = max(w, lipgloss.Width(p[0]))
	}
	var out []string
	for _, p := range ps {
		out = append(out, "  "+hintStyle.Render(p[0]+strings.Repeat(" ", w-lipgloss.Width(p[0])))+"  "+p[1])
	}
	return out
}

// wrap breaks plain text into lines that fit width, each starting with
// indent and drawn in style. It breaks only at spaces, so a command like
// "--profile" is never split, unless a word is longer than a whole line.
func wrap(text string, width int, indent string, style lipgloss.Style) []string {
	w := max(10, width-len(indent))
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		switch {
		case line == "":
			line = word
		case len([]rune(line))+1+len([]rune(word)) <= w:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
		for r := []rune(line); len(r) > w; r = []rune(line) {
			lines = append(lines, string(r[:w]))
			line = string(r[w:])
		}
	}
	lines = append(lines, line)
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = indent + style.Render(l)
	}
	return out
}

// orDash is s, or "–" when s is empty.
func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}

// rolloutText says a rollout state in plain words: "IN_PROGRESS" is
// "in progress".
func rolloutText(r string) string {
	if r == "" {
		return "unknown"
	}
	return strings.ToLower(strings.ReplaceAll(r, "_", " "))
}

// rolloutMark is the colored symbol for a rollout state.
func (a App) rolloutMark(r string) string {
	switch r {
	case "COMPLETED":
		return a.colored("●", colorGood)
	case "IN_PROGRESS":
		return a.colored("◐", colorWarn)
	case "FAILED":
		return a.colored("✖", colorBad)
	}
	return a.colored("○", colorInfo)
}

// readServiceSecrets reads the secrets the user said yes to.
func (a App) readServiceSecrets() (App, tea.Cmd) {
	v := &a.svc
	needs := v.asking
	v.asking, v.waiting, v.read = nil, true, len(needs)
	read, profile, target := a.pin().secret(a.readSecret), a.profile.Name, v.target
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), secretsTimeout)
		defer cancel()
		return serviceSecretsMsg{profile: profile, target: target, found: secrets.ReadAll(ctx, needs, read), read: len(needs)}
	}
}

// loadedServiceSecrets keeps what reading found, for the Secret keys
// section, and scrolls to the top so it shows.
func (a App) loadedServiceSecrets(msg serviceSecretsMsg) App {
	v := &a.svc
	v.waiting, v.read, v.offset = false, msg.read, 0
	v.keys = []settings.Setting{}
	for _, s := range secrets.Apply(a.profile.Name, v.detail.Settings, msg.found) {
		if s.Kind == settings.Secret {
			v.keys = append(v.keys, s)
		}
	}
	return a
}

// keyLines is the Secret keys section: each key the service asks for that
// is missing or cannot be read, then how many are fine.
func (a App) keyLines(width int) []string {
	effect := "no new task will start"
	if a.svc.target.Kind == inventory.KindAppRunner {
		effect = "the next deploy will fail"
	}
	nameW := 0
	for _, s := range a.svc.keys {
		if s.Read.Missing || s.Read.Err != "" {
			nameW = max(nameW, ansi.StringWidth(s.Name))
		}
	}
	var out []string
	ok := 0
	for _, s := range a.svc.keys {
		var mark, text string
		switch {
		case s.Read.Missing:
			mark, text = a.colored("✘", colorBad), "key not in "+s.From.ShortName()+" → "+effect
		case s.Read.Err != "":
			mark, text = a.colored("?", colorInfo), "cannot read "+s.From.ShortName()+": "+s.Read.Err
		default:
			ok++
			continue
		}
		lines := wrap(text, width, strings.Repeat(" ", 4+nameW+2), lipgloss.NewStyle())
		lines[0] = "  " + mark + " " + pad(s.Name, nameW) + "  " + strings.TrimLeft(lines[0], " ")
		out = append(out, lines...)
	}
	// ✔ only when every key was found; otherwise the lines above say what
	// is wrong, and the sum is plain.
	all := fmt.Sprintf("%d of %s found", ok, count(len(a.svc.keys), "key"))
	mark := " "
	if ok == len(a.svc.keys) {
		all, mark = "all "+count(ok, "key")+" found", a.colored("✔", colorGood)
	}
	out = append(out, "  "+mark+" "+all+" (read "+count(a.svc.read, "secret")+"; values are never shown)")
	return out
}

// serviceLinks are the stack that made the service and the databases its
// settings point at.
func (a App) serviceLinks(width int) []string {
	v := a.svc
	var stack string
	switch {
	case a.rf.stackOf == nil:
		stack = hintStyle.Render("not read")
	case v.stackLoading:
		stack = hintStyle.Render("reading…")
	case v.stackErr != nil:
		stack = a.colored("cannot read: "+oneLine(v.stackErr), colorWarn)
	case !v.stackFound:
		stack = hintStyle.Render("none; not made with CloudFormation, or made in another way")
	default:
		stack = v.stack.Name + " · " + a.healthText(v.stack.Status)
		if t := v.stack.LastChange(); !t.IsZero() {
			stack += hintStyle.Render(" · changed " + ago(v.detail.At, t))
		}
	}
	var dbs []string
	for _, h := range v.detail.Service.DBHosts {
		if name := inventory.DatabaseName(h); !slices.Contains(dbs, name) {
			dbs = append(dbs, name)
		}
	}
	db := strings.Join(dbs, ", ")
	if db == "" {
		db = hintStyle.Render("none named in plain settings (a secret may hold it)")
	}
	rows := a.pairs([][2]string{{"Stack", stack}, {"Database", db}})
	out := rows[:1:1]
	if v.stackFound && v.stack.Reason != "" && inventory.StackHealth(v.stack.Status) != inventory.HealthOK {
		out = append(out, wrap("Why: "+v.stack.Reason, width, "            ", hintStyle)...)
	}
	out = append(out, rows[1])
	return append(out, hintStyle.Render("  : stacks, : databases, and : secrets list them all."))
}

// oneLine is an error's text on one line.
func oneLine(err error) string {
	return strings.Join(strings.Fields(err.Error()), " ")
}
