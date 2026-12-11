package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// watchEvery is how often Deploy watch reads the rollout again while it is
// going on. Every call it makes is free.
const watchEvery = 5 * time.Second

// watchView is the Deploy watch screen: one ECS service's rollout, step by
// step, read again every few seconds until it ends.
type watchView struct {
	read    inventory.RolloutFunc
	gen     int // goes up each time the screen opens, so old answers are dropped
	loading bool
	r       inventory.Rollout
	err     error
	offset  int
	note    string
	moving  bool // a read saw a deploy going on, so the Service screen is out of date
}

// watchMsg is the answer to reading a rollout.
type watchMsg struct {
	gen int
	r   inventory.Rollout
	err error
}

// watchTickMsg says it is time to read the rollout again.
type watchTickMsg struct{ gen int }

// WithRollout sets how the app reads a rollout for Deploy watch. main
// passes inventory.ReadRollout; demo mode and tests pass made-up ones.
// Without it, Deploy watch makes no AWS calls.
func (a App) WithRollout(f inventory.RolloutFunc) App {
	a.watch.read = f
	return a
}

// openWatch shows Deploy watch for the open service and reads it.
func (a App) openWatch() (App, tea.Cmd) {
	a.screen = screenWatch
	a.watch = watchView{read: a.watch.read, gen: a.watch.gen + 1, loading: true}
	return a, a.watchCmd()
}

// watchCmd reads the rollout in the background.
func (a App) watchCmd() tea.Cmd {
	gen, profile, target, read := a.watch.gen, a.profile.Name, a.svc.target, a.pin().rollout(a.watch.read)
	if read == nil {
		return func() tea.Msg { return watchMsg{gen: gen, err: errNoAWS} }
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		r, err := read(ctx, profile, target)
		return watchMsg{gen: gen, r: r, err: err}
	}
}

// loadedWatch keeps the rollout read, and reads again in a few seconds
// while it is going on. A failed read keeps the last answer on screen and
// tries again too.
func (a App) loadedWatch(msg watchMsg) (App, tea.Cmd) {
	v := &a.watch
	v.loading = false
	v.err = msg.err
	if msg.err == nil {
		v.r = msg.r
	}
	p, ok := inventory.RolloutProgress(v.r)
	if ok && p.State == inventory.StepWorking {
		v.moving = true
	}
	if msg.err == nil && (!ok || p.State != inventory.StepWorking) {
		return a, nil // finished, failed, or nothing to watch: stop reading
	}
	gen := v.gen
	return a, tea.Tick(watchEvery, func(time.Time) tea.Msg { return watchTickMsg{gen: gen} })
}

// watching reports whether the rollout is still being read again.
func (v watchView) watching() bool {
	if v.err != nil {
		return true
	}
	p, ok := inventory.RolloutProgress(v.r)
	return ok && p.State == inventory.StepWorking
}

func (a App) updateWatch(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	v := &a.watch
	v.note = ""
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "esc":
		a.screen = screenService
		a.watch.gen++ // stop reading
		if v.moving {
			// A deploy went on while watching: read the service again, so
			// its screen shows the new version and settings.
			return a.openService(a.svc.target, true)
		}
	case "r":
		if !v.loading {
			v.gen++ // drop the waiting tick, so reads do not double up
			v.loading = true
			return a, a.watchCmd()
		}
	case "l":
		if len(a.svc.detail.Logs) == 0 {
			v.note = "Binnacle cannot tell where this service writes its logs."
			break
		}
		a.watch.gen++
		a, cmd := a.startLogs(logView{service: a.svc.detail.Service, sources: a.svc.detail.Logs, back: screenWatch})
		return a, cmd
	case "t":
		a.watch.gen++
		a, cmd := a.openTasks()
		a.tasks.back = screenWatch
		return a, cmd
	case "c":
		if v.loading && v.r.At.IsZero() {
			break
		}
		cmds := inventory.RolloutCommands(a.watchRollout(), a.profile.Name, a.cliRegion(a.profile.Name))
		v.note = fmt.Sprintf("Copied %d commands. Some terminals block this; then select them instead.", len(cmds))
		return a, tea.SetClipboard(strings.Join(cmds, "\n"))
	case "up", "k":
		v.offset = max(0, v.offset-1)
	case "down", "j":
		v.offset++
	case "home", "g":
		v.offset = 0
	case "end", "G":
		v.offset = 1 << 30
	}
	return a, nil
}

// backToWatch goes back to Deploy watch from logs or tasks, and reads the
// rollout again.
func (a App) backToWatch() (App, tea.Cmd) {
	a.screen = screenWatch
	a.watch.gen++
	a.watch.loading = true
	return a, a.watchCmd()
}

// watchRollout is the rollout on screen, with the service filled in when
// nothing was read yet, so commands still name it.
func (a App) watchRollout() inventory.Rollout {
	r := a.watch.r
	if r.Service.Name == "" {
		r.Service = a.svc.target
	}
	return r
}

// stepMark is the colored symbol for a step.
func (a App) stepMark(s inventory.StepState) string {
	switch s {
	case inventory.StepDone:
		return a.colored("✔", colorGood)
	case inventory.StepWorking:
		return a.colored("◐", colorWarn)
	case inventory.StepFailed:
		return a.colored("✖", colorBad)
	case inventory.StepSkipped:
		return a.colored("–", colorInfo)
	}
	return hintStyle.Render("○")
}

// watchBody is Deploy watch below the top bar.
func (a App) watchBody() string {
	v := a.watch
	width := max(a.width, 20) - 4 // 4 is the body padding
	title := boldStyle.Render(a.svc.target.Name) + " › deploy watch"
	switch {
	case v.loading && v.r.At.IsZero():
		return title + "\n\nReading the deploy…\n\n" + hintStyle.Render("esc back · q quit")
	case v.err != nil && v.r.At.IsZero():
		return title + "\n\n" + errorText(v.err) + "\n\n" + hintStyle.Render("r try again · esc back · q quit")
	}

	lines := a.watchLines(width)
	var below []string
	if v.err != nil {
		below = append(below, "", a.colored(ansi.Truncate("Last read failed, trying again: "+v.err.Error(), width, "…"), colorBad))
	}
	if v.note != "" {
		below = append(below, "", v.note)
	}
	room := a.height - 1 - 2 - 2 - 1 - 1 - len(below) // top bar, padding, title and blank, blank, keys
	scroll := ""
	if len(lines) > room {
		scroll = "↑↓ scroll · "
		room = max(1, room-1)
	}
	// The longest keys line that fits; ? help lists them all.
	var keys string
	for _, k := range []string{
		"l logs · t tasks · c copy commands · r read now · esc back · ? help · q quit",
		"l logs · t tasks · c copy · r read now · esc back · ? help · q quit",
		"l logs · t tasks · c copy · r read · esc back · ? help",
	} {
		keys = scroll + k
		if ansi.StringWidth(keys) <= width {
			break
		}
	}
	room = max(1, room)
	offset := min(v.offset, max(0, len(lines)-room))
	end := min(len(lines), offset+room)

	var b strings.Builder
	b.WriteString(ansi.Truncate(title+"  "+a.watchStatus(), width, "…") + "\n\n")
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
	return b.String()
}

// watchStatus is how often the screen reads again, or that it stopped.
func (a App) watchStatus() string {
	v := a.watch
	switch {
	case v.loading:
		return hintStyle.Render("reading…")
	case v.watching():
		return hintStyle.Render(fmt.Sprintf("reads again every %ds", int(watchEvery.Seconds())))
	}
	return hintStyle.Render("not reading again; r reads now")
}

// watchLines is the rollout, one screen line each.
func (a App) watchLines(width int) []string {
	r := a.watchRollout()
	var out []string
	add := func(l ...string) { out = append(out, l...) }
	section := func(title string) { add("", boldStyle.Render(title)) }

	p, ok := inventory.RolloutProgress(r)
	switch {
	case !ok:
		add("ECS reports no deploy for this service.")
	case p.State == inventory.StepWorking:
		add(a.stepMark(p.State) + " Rolling out " + p.Version + " for " + p.Took(r.At))
	case p.State == inventory.StepFailed:
		add(a.stepMark(p.State) + " The deploy of " + p.Version + " failed " + inventory.Since(r.At, p.Finished) + " ago")
	default:
		line := a.stepMark(p.State) + " No deploy going on. The last one, " + p.Version + ", finished"
		if !p.Finished.IsZero() {
			line += " " + inventory.Since(r.At, p.Finished) + " ago"
		}
		line += "."
		for _, s := range p.Steps {
			if s.State == inventory.StepFailed {
				line = a.colored("▲", colorWarn) + strings.TrimPrefix(line, a.stepMark(p.State)) + " Something is wrong now:"
				break
			}
		}
		add(line)
	}
	if ok {
		nameW := 0
		for _, s := range p.Steps {
			nameW = max(nameW, len(s.Name))
		}
		add("")
		for _, s := range p.Steps {
			text := wrap(s.Text, width, strings.Repeat(" ", 4+nameW+2), lipgloss.NewStyle())
			text[0] = "  " + a.stepMark(s.State) + " " + pad(s.Name, nameW) + "  " + strings.TrimLeft(text[0], " ")
			add(text...)
		}
	}

	if len(r.Targets) > 0 {
		groups := map[string]bool{}
		var names []string
		for _, t := range r.Targets {
			if !groups[t.Group] {
				groups[t.Group] = true
				names = append(names, t.Group)
			}
		}
		section("Load balancer targets · " + strings.Join(names, ", "))
		rows := make([][]string, len(r.Targets))
		for i, t := range r.Targets {
			task := "–"
			if t.Task != "" {
				task = "task " + shortID(t.Task) + "  " + t.Version
			}
			rows[i] = []string{fmt.Sprintf("%s:%d", t.ID, t.Port), a.targetState(t.State), task}
		}
		// Why a target is not healthy goes on its own line, so it is not cut.
		for i, l := range columns(rows) {
			add(l)
			if t := r.Targets[i]; t.Detail != "" && t.State != "healthy" {
				add(wrap(t.Detail, width, "    ", hintStyle)...)
			}
		}
	}

	section("Recent events")
	if len(r.Service.Events) == 0 {
		add(hintStyle.Render("  No events."))
	}
	prefix := "(service " + r.Service.Name + ") "
	for _, e := range r.Service.Events {
		when := fmt.Sprintf("%-4s", inventory.Since(r.At, e.At))
		msg := wrap(strings.TrimPrefix(e.Message, prefix), width, "        ", lipgloss.NewStyle())
		msg[0] = "  " + hintStyle.Render(when) + "  " + strings.TrimLeft(msg[0], " ")
		add(msg...)
	}

	section("Command behind this")
	add(hintStyle.Render("  Run these to read the same data yourself. Binnacle never runs them."))
	for _, c := range inventory.RolloutCommands(r, a.profile.Name, a.cliRegion(a.profile.Name)) {
		cmd := wrap(c, width, "      ", lipgloss.NewStyle())
		cmd[0] = "    " + hintStyle.Render("$") + " " + strings.TrimLeft(cmd[0], " ")
		add(cmd...)
	}
	return out
}

// targetState is a target's state in a colored word.
func (a App) targetState(s string) string {
	switch s {
	case "healthy":
		return a.colored(s, colorGood)
	case "initial":
		return a.colored("checking", colorWarn)
	case "unhealthy", "unhealthy.draining":
		return a.colored(s, colorBad)
	}
	return a.colored(s, colorInfo)
}

// columns lines up rows, two spaces between columns, each line indented.
func columns(rows [][]string) []string {
	var widths []int
	for _, r := range rows {
		for i, cell := range r {
			if i >= len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], ansi.StringWidth(cell))
		}
	}
	out := make([]string, len(rows))
	for n, r := range rows {
		var parts []string
		for i, cell := range r {
			parts = append(parts, cell+strings.Repeat(" ", widths[i]-ansi.StringWidth(cell)))
		}
		out[n] = "  " + strings.TrimRight(strings.Join(parts, "  "), " ")
	}
	return out
}
