package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// tasksView is the Tasks screen: the running and recently stopped tasks
// of one ECS service, and why each stopped.
type tasksView struct {
	read    inventory.TasksFunc
	loading bool
	tasks   []inventory.Task
	err     error
	at      time.Time // when the tasks were read
	cursor  int
	note    string
	back    screen // where esc goes: the Service screen, or Deploy watch
}

// tasksMsg is the answer to reading the tasks of one service.
type tasksMsg struct {
	profile string
	target  inventory.Service
	tasks   []inventory.Task
	err     error
}

// WithTasks sets how the app reads a service's tasks. main passes
// inventory.Tasks; demo mode and tests pass made-up ones. Without it, the
// Tasks screen makes no AWS calls.
func (a App) WithTasks(f inventory.TasksFunc) App {
	a.tasks.read = f
	return a
}

// openTasks shows the Tasks screen for the open service and reads them.
func (a App) openTasks() (App, tea.Cmd) {
	read := a.pin().tasks(a.tasks.read)
	back := screenService
	if a.screen == screenTasks && a.tasks.back != 0 {
		back = a.tasks.back // r keeps where esc goes
	}
	a.screen = screenTasks
	a.tasks = tasksView{read: a.tasks.read, loading: true, back: back}
	profile, target := a.profile.Name, a.svc.target
	if read == nil {
		return a, func() tea.Msg { return tasksMsg{profile: profile, target: target, err: errNoAWS} }
	}
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		tasks, err := read(ctx, profile, target)
		return tasksMsg{profile: profile, target: target, tasks: tasks, err: err}
	}
}

// loadedTasks stores the tasks read.
func (a App) loadedTasks(msg tasksMsg) App {
	v := &a.tasks
	v.loading, v.tasks, v.err, v.at = false, msg.tasks, msg.err, time.Now()
	v.cursor = min(v.cursor, max(0, len(v.tasks)-1))
	return a
}

func (a App) updateTasks(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	v := &a.tasks
	v.note = ""
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "esc":
		if v.back == screenWatch {
			return a.backToWatch()
		}
		a.screen = screenService
	case "r":
		if !v.loading {
			cursor := v.cursor
			a, cmd := a.openTasks()
			a.tasks.cursor = cursor
			return a, cmd
		}
	case "up", "k":
		v.cursor = max(0, v.cursor-1)
	case "down", "j":
		v.cursor = min(max(0, len(v.tasks)-1), v.cursor+1)
	case "home", "g":
		v.cursor = 0
	case "end", "G":
		v.cursor = max(0, len(v.tasks)-1)
	case "l":
		if len(v.tasks) == 0 {
			break
		}
		return a.openTaskLogs(v.tasks[v.cursor])
	}
	return a, nil
}

// openTaskLogs shows the logs of one task. A stopped task's logs are read
// from a minute before it started to a minute after it stopped.
func (a App) openTaskLogs(t inventory.Task) (tea.Model, tea.Cmd) {
	sources := inventory.TaskLogs(a.svc.detail.Logs, t.ID)
	if len(sources) == 0 {
		a.tasks.note = "This service's log streams are not named by task, so one task's logs cannot be picked out."
		return a, nil
	}
	v := logView{service: a.svc.detail.Service, sources: sources, back: screenTasks, label: "task " + shortID(t.ID)}
	if t.Status == "STOPPED" && !t.Started.IsZero() && !t.Stopped.IsZero() {
		v.from, v.to = t.Started.Add(-time.Minute), t.Stopped.Add(time.Minute)
	} else {
		v.span = 1 // the last hour
	}
	return a.startLogs(v)
}

// shortID is the first 8 characters of a task ID, as the ECS console shows.
func shortID(id string) string { return id[:min(8, len(id))] }

// taskStatus is a task's status in a few colored words.
func (a App) taskStatus(t inventory.Task) string {
	text := strings.ToLower(t.Status)
	switch {
	case t.Status == "RUNNING" && t.Desired == "STOPPED":
		return a.colored("stopping", colorWarn)
	case t.Status == "RUNNING":
		return a.colored(text, colorGood)
	case t.Status == "STOPPED" && taskFailed(t):
		return a.colored(text, colorBad)
	case t.Status == "STOPPED":
		return a.colored(text, colorInfo)
	}
	return a.colored(text, colorWarn) // starting: provisioning, pending, activating
}

// taskFailed reports whether a stopped task stopped because of a problem,
// not because a deploy or scale-in replaced it.
func taskFailed(t inventory.Task) bool {
	if t.StopCode == "TaskFailedToStart" || t.StopCode == "EssentialContainerExited" {
		return true
	}
	if strings.Contains(strings.ToLower(t.StopReason), "health check") {
		return true
	}
	for _, c := range t.Containers {
		if c.HasExit && c.ExitCode != 0 {
			return true
		}
	}
	return false
}

// tasksBody is the Tasks screen below the top bar.
func (a App) tasksBody() string {
	v := a.tasks
	width := max(a.width, 20) - 4 // 4 is the body padding
	title := boldStyle.Render(a.svc.target.Name) + " › tasks"
	keys := "↑↓ move · l logs of this task · r refresh · esc back · ? help · q quit"
	switch {
	case v.loading:
		return title + "\n\nReading tasks…\n\n" + hintStyle.Render("esc back · q quit")
	case v.err != nil:
		return title + "\n\n" + errorText(v.err) + "\n\n" + hintStyle.Render("r try again · esc back · q quit")
	case len(v.tasks) == 0:
		return title + "\n\nNo running tasks, and none stopped in the last hour or so.\n\n" + hintStyle.Render("r refresh · esc back · q quit")
	}

	live := 0
	for _, t := range v.tasks {
		if t.Status != "STOPPED" {
			live++
		}
	}
	head := fmt.Sprintf("%s · %d running or starting · %d stopped recently", title, live, len(v.tasks)-live)

	// The picked task in full, below the list.
	below := a.taskDetail(v.tasks[v.cursor], width)
	if v.note != "" {
		below = append(below, "", ansi.Wordwrap(v.note, width, ""))
	}
	below = append(below, "", hintStyle.Render(ansi.Truncate(keys, width, "…")))
	room := max(2, a.height-1-2-2-1-lipglossHeight(below)) // top bar, padding, title and blank, header

	header := []string{"TASK", "STATUS", "HEALTH", "WHEN", "VERSION"}
	rows := make([][]string, len(v.tasks))
	for i, t := range v.tasks {
		when := "–"
		switch {
		case t.Status == "STOPPED" && !t.Stopped.IsZero():
			when = "stopped " + inventory.Since(v.at, t.Stopped) + " ago"
		case !t.Started.IsZero():
			when = "started " + inventory.Since(v.at, t.Started) + " ago"
		}
		health := strings.ToLower(t.Health)
		if health == "" {
			health = "–"
		}
		rows[i] = []string{shortID(t.ID), a.taskStatus(t), health, when, t.Version}
	}
	var b strings.Builder
	b.WriteString(ansi.Truncate(head, width, "…") + "\n\n")
	b.WriteString(table(header, rows, v.cursor, room, width, a.colored("› ", colorAccent)))
	b.WriteString("\n" + strings.Join(below, "\n"))
	return b.String()
}

// taskDetail is the picked task: why it stopped and how each container is.
func (a App) taskDetail(t inventory.Task, width int) []string {
	out := []string{"", boldStyle.Render("Task " + t.ID)}
	if t.Status == "STOPPED" {
		why := t.StopReason
		if why == "" {
			why = "no reason given"
		}
		if t.StopCode != "" {
			why += " (" + t.StopCode + ")"
		}
		color := colorInfo
		if taskFailed(t) {
			color = colorBad
		}
		for _, l := range strings.Split(ansi.Wordwrap("Stopped: "+why, width, ""), "\n") {
			out = append(out, a.colored(l, color))
		}
	}
	for _, c := range t.Containers {
		line := "  " + c.Name + ": " + strings.ToLower(c.Status)
		if c.HasExit {
			line += fmt.Sprintf(", exit code %d", c.ExitCode)
		}
		if h := strings.ToLower(c.Health); h != "" && h != "unknown" {
			line += ", " + h
		}
		if c.Reason != "" {
			line += " · " + c.Reason
		}
		out = append(out, ansi.Truncate(line, width, "…"))
	}
	return out
}

// lipglossHeight counts lines, each of which may hold wrapped text.
func lipglossHeight(lines []string) int {
	n := 0
	for _, l := range lines {
		n += strings.Count(l, "\n") + 1
	}
	return n
}

// table draws rows under a header with columns lined up, the cursor row
// marked, scrolling to keep it in view. Long cells are cut at the end of
// the line.
func table(header []string, rows [][]string, cursor, room, width int, mark string) string {
	widths := make([]int, len(header))
	for c := range header {
		widths[c] = ansi.StringWidth(header[c])
		for _, r := range rows {
			widths[c] = max(widths[c], ansi.StringWidth(r[c]))
		}
	}
	line := func(cells []string) string {
		var parts []string
		for c, cell := range cells {
			parts = append(parts, cell+strings.Repeat(" ", widths[c]-ansi.StringWidth(cell)))
		}
		return ansi.Truncate(strings.TrimRight(strings.Join(parts, "  "), " "), width-2, "…")
	}
	var b strings.Builder
	b.WriteString("  " + hintStyle.Render(line(header)) + "\n")
	if len(rows) > room {
		room = max(1, room-1) // keep a line for "rows x–y of n"
	}
	start := max(0, cursor-room+1)
	end := min(len(rows), start+room)
	for i := start; i < end; i++ {
		if i == cursor {
			b.WriteString(mark + boldStyle.Render(line(rows[i])) + "\n")
		} else {
			b.WriteString("  " + line(rows[i]) + "\n")
		}
	}
	if end-start < len(rows) {
		b.WriteString(hintStyle.Render(fmt.Sprintf("  rows %d–%d of %d", start+1, end, len(rows))) + "\n")
	}
	return b.String()
}
