package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/logs"
)

const (
	// firstLimit is how many lines the first read keeps, the newest.
	firstLimit = 2000
	// pollLimit is how many new lines one poll keeps.
	pollLimit = 1000
	// maxLines is the most lines kept in memory. The oldest go first.
	maxLines = 5000
	// pollEvery is how often new lines are read while following.
	pollEvery = 3 * time.Second
	// pollOverlap is how far back each poll reads again, because CloudWatch
	// can take a few seconds to show a line. Lines already shown are
	// skipped.
	pollOverlap = 30 * time.Second
	// readTimeout is how long one read may take. Reading a day of a busy
	// service can take a while.
	readTimeout = 30 * time.Second
)

// logRanges are the time ranges [ and ] step through.
var logRanges = []struct {
	label string
	span  time.Duration
}{
	{"15m", 15 * time.Minute},
	{"1h", time.Hour},
	{"24h", 24 * time.Hour},
}

// logView is the Logs screen: one service's log lines, newest at the
// bottom. The lines live only in memory and on screen; they are never
// written to a file.
type logView struct {
	read    logs.ReadFunc
	service inventory.Service
	sources []logs.Source
	span    int // which logRanges entry

	// Set for logs other than the open service's newest ones:
	profile string    // whose logs; "" is the current profile
	label   string    // what they are, like "task 1a2b3c4d", for the title
	back    screen    // where esc goes when there is no prev
	from    time.Time // with to, a fixed time range instead of the newest lines
	to      time.Time
	anchor  time.Time   // put the cursor on the line nearest this time
	prev    *logView    // the logs t came from; esc goes back to them
	twins   []acrossCol // the app in every profile, once t has looked

	gen     int // goes up on each new read, so late answers are ignored
	loading bool
	err     error // the first read failed
	pollErr error // the last poll failed; the lines read so far stay
	lines   []logs.Line
	seen    map[string]bool
	more    bool      // older lines in the range were not read
	readTo  time.Time // where the last read ended; the next poll starts near here
	follow  bool      // read new lines every few seconds

	cursorID  string // the line the cursor is on; "" means the newest line
	filter    string // only lines containing this text
	filtering bool   // typing into the filter
	request   string // only lines of this request
	note      string

	// choose is the environments t offers, when more than one; choice is
	// the one picked, and chooseAt the time to open them at.
	choose   []acrossCol
	choice   int
	chooseAt time.Time
}

// logsMsg is the answer to a read, for one generation of the Logs screen.
type logsMsg struct {
	gen    int
	first  bool
	end    time.Time
	result logs.Result
	err    error
}

// logTickMsg says it is time to read new lines.
type logTickMsg struct{ gen int }

// WithLogs sets how the app reads log lines. main passes logs.Read; demo
// mode and tests pass made-up ones. Without it, the Logs screen makes no AWS
// calls.
func (a App) WithLogs(f logs.ReadFunc) App {
	a.logs.read = f
	return a
}

// openLogs shows the Logs screen for the service on the Service screen and
// starts reading.
func (a App) openLogs(span int) (App, tea.Cmd) {
	return a.startLogs(logView{service: a.svc.detail.Service, sources: a.svc.detail.Logs, span: span, back: screenService})
}

// startLogs shows the Logs screen for v and starts reading: the newest
// lines of v.span, following, or v.from to v.to when set.
func (a App) startLogs(v logView) (App, tea.Cmd) {
	a.screen = screenLogs
	v.read, v.gen, v.loading, v.seen = a.logs.read, a.logs.gen+1, true, map[string]bool{}
	v.follow = v.to.IsZero()
	a.logs = v
	if v.fixed() {
		return a, a.readCmd(true, v.from, v.to, firstLimit)
	}
	now := time.Now()
	return a, a.readCmd(true, now.Add(-logRanges[v.span].span), now, firstLimit)
}

// fixed reports whether the logs are a fixed time range, not the newest.
func (v logView) fixed() bool { return !v.to.IsZero() }

// rangeText is the time range shown, like "last 15m" or "14:02–14:17".
func (v logView) rangeText() string {
	if v.fixed() {
		return v.from.Local().Format("15:04") + "–" + v.to.Local().Format("15:04")
	}
	return "last " + logRanges[v.span].label
}

// logsProfile is whose logs are shown.
func (a App) logsProfile() string {
	if a.logs.profile != "" {
		return a.logs.profile
	}
	return a.profile.Name
}

// readCmd reads lines in the background. The answer comes back to Update as
// a logsMsg.
func (a App) readCmd(first bool, start, end time.Time, limit int) tea.Cmd {
	v := a.logs
	profile, gen, read := a.logsProfile(), v.gen, a.pin().logs(v.read)
	if read == nil {
		return func() tea.Msg {
			return logsMsg{gen: gen, first: first, end: end, err: errors.New("reading logs is turned off")}
		}
	}
	q := logs.Query{Sources: v.sources, Start: start, End: end, Limit: limit}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
		defer cancel()
		r, err := read(ctx, profile, q)
		return logsMsg{gen: gen, first: first, end: end, result: r, err: err}
	}
}

// tickCmd waits, then asks for new lines.
func (v logView) tickCmd() tea.Cmd {
	gen := v.gen
	return tea.Tick(pollEvery, func(time.Time) tea.Msg { return logTickMsg{gen: gen} })
}

// loadedLogs stores the lines of a read and, while following, plans the
// next one.
func (a App) loadedLogs(msg logsMsg) (App, tea.Cmd) {
	v := &a.logs
	if msg.first {
		v.loading = false
		v.err = msg.err
		if msg.err != nil {
			return a, nil
		}
		v.more = msg.result.More
	} else {
		v.pollErr = msg.err
	}
	if msg.err == nil {
		v.readTo = msg.end
		for _, l := range msg.result.Lines {
			if !v.seen[l.ID] {
				v.seen[l.ID] = true
				v.lines = append(v.lines, l)
			}
		}
		if !msg.first {
			// A late line can be older than the newest one shown.
			logs.Sort(v.lines)
		}
		if len(v.lines) > maxLines {
			v.lines = logs.Newest(v.lines, maxLines)
			v.more = true
			v.seen = make(map[string]bool, len(v.lines))
			for _, l := range v.lines {
				v.seen[l.ID] = true
			}
		}
	}
	if msg.first {
		v.cursorID = nearest(v.lines, v.anchor)
	}
	if v.follow {
		return a, v.tickCmd()
	}
	return a, nil
}

// poll reads the lines since the last read.
func (a App) poll() tea.Cmd {
	return a.readCmd(false, a.logs.readTo.Add(-pollOverlap), time.Now(), pollLimit)
}

// visibleLogs is the lines that match the filter and the request.
func (v logView) visibleLogs() []logs.Line {
	if v.filter == "" && v.request == "" {
		return v.lines
	}
	want := strings.ToLower(v.filter)
	var out []logs.Line
	for _, l := range v.lines {
		if v.request != "" && !strings.Contains(l.Message, v.request) {
			continue
		}
		if want != "" && !strings.Contains(strings.ToLower(l.Message), want) {
			continue
		}
		out = append(out, l)
	}
	return out
}

// cursorAt is the index of the cursor in lines.
func (v logView) cursorAt(lines []logs.Line) int {
	if v.cursorID != "" {
		for i, l := range lines {
			if l.ID == v.cursorID {
				return i
			}
		}
	}
	return len(lines) - 1
}

// logCommands are the AWS CLI commands that follow the same logs.
func (a App) logCommands() []string {
	profile := a.logsProfile()
	region := a.cliRegion(profile)
	var out []string
	for _, s := range a.logs.sources {
		if a.logs.fixed() {
			// aws logs tail has no end time: it reads from the start on.
			out = append(out, logs.Command(s, a.logs.from.UTC().Format(time.RFC3339), false, profile, region))
		} else {
			out = append(out, logs.Command(s, logRanges[a.logs.span].label, true, profile, region))
		}
	}
	return out
}

func (a App) updateLogs(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	v := &a.logs
	v.note = ""

	// While choosing where t goes, keys pick an environment.
	if v.choose != nil {
		switch k := msg.String(); k {
		case "up", "k":
			v.choice = max(0, v.choice-1)
		case "down", "j":
			v.choice = min(len(v.choose)-1, v.choice+1)
		case "enter":
			c, at := v.choose[v.choice], v.chooseAt
			v.choose = nil
			return a.openTwinCol(c, at)
		case "esc", "t":
			v.choose = nil
		case "q":
			return a, tea.Quit
		default:
			if n := int(k[0] - '1'); len(k) == 1 && n >= 0 && n < len(v.choose) {
				c, at := v.choose[n], v.chooseAt
				v.choose = nil
				return a.openTwinCol(c, at)
			}
		}
		return a, nil
	}

	// While typing a filter, keys go into the filter.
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
		v.cursorID = ""
		return a, nil
	}

	lines := v.visibleLogs()
	at := v.cursorAt(lines)
	moveTo := func(i int) {
		switch {
		case len(lines) == 0:
		case i >= len(lines)-1:
			v.cursorID = "" // the newest line, and stay on it as new lines come
		default:
			v.cursorID = lines[max(0, i)].ID
		}
	}
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "esc":
		switch {
		case v.request != "":
			v.request, v.cursorID = "", ""
		case v.filter != "":
			v.filter, v.cursorID = "", ""
		case v.prev != nil:
			// Back to the logs t came from, as they were.
			prev := *v.prev
			prev.gen = v.gen + 1
			a.logs = prev
			if prev.follow && !prev.loading {
				return a, a.poll()
			}
		default:
			a.screen = v.back
			a.logs = logView{read: v.read, gen: v.gen + 1} // stops the polling
			if v.back == screenWatch {
				return a.backToWatch()
			}
		}
	case "/":
		if !v.loading && v.err == nil {
			v.filtering = true
		}
	case "f":
		if v.loading || v.err != nil || v.fixed() {
			break
		}
		v.follow = !v.follow
		if v.follow {
			v.gen++ // drop a tick that is still waiting
			v.cursorID = ""
			return a, a.poll()
		}
	case "r":
		if at < 0 {
			break
		}
		id := logs.RequestID(lines[at].Message)
		if id == "" {
			v.note = "This line names no request."
			break
		}
		v.request, v.filter, v.cursorID = id, "", lines[at].ID
	case "[", "]":
		span := v.span - 1
		if msg.String() == "]" {
			span = v.span + 1
		}
		if span >= 0 && span < len(logRanges) && !v.loading && !v.fixed() && v.prev == nil {
			w := *v
			w.span, w.cursorID, w.filter, w.request, w.lines = span, "", "", "", nil
			return a.startLogs(w)
		}
	case "t":
		if v.loading || v.err != nil {
			break
		}
		return a.startTwin()
	case "y":
		if at < 0 {
			break
		}
		v.note = "Copied the line. Some terminals block this; then select it instead."
		return a, tea.SetClipboard(clean(lines[at].Message))
	case "c":
		cmds := a.logCommands()
		if len(cmds) == 0 {
			break
		}
		v.note = "Copied the command. Some terminals block this; then select it instead."
		return a, tea.SetClipboard(strings.Join(cmds, "\n"))
	case "up", "k":
		moveTo(at - 1)
	case "down", "j":
		moveTo(at + 1)
	case "pgup":
		moveTo(at - 10)
	case "pgdown":
		moveTo(at + 10)
	case "home", "g":
		moveTo(0)
	case "end", "G":
		moveTo(len(lines))
	}
	return a, nil
}

// logsBody is the Logs screen below the top bar.
func (a App) logsBody() string {
	v := a.logs
	width := max(a.width, 20) - 4 // 4 is the body padding
	keys := "esc back · q quit"
	title := boldStyle.Render(v.service.Name) + " › logs"
	if v.label != "" {
		title += " · " + v.label
	}
	switch {
	case len(v.sources) == 0:
		return title + "\n\n" +
			"Binnacle cannot tell where this service writes its logs.\n" +
			hintStyle.Render("ECS services need the awslogs log driver, or FireLens sending to CloudWatch.") +
			"\n\n" + hintStyle.Render(keys)
	case v.loading:
		return title + "\n\nReading logs, " + v.rangeText() + "…\n\n" + hintStyle.Render(keys)
	case v.err != nil:
		return title + "\n\n" + errorText(v.err) + "\n\n" + hintStyle.Render("[ ] change range · "+keys)
	}

	lines := v.visibleLogs()
	at := v.cursorAt(lines)

	// The title line says what is shown.
	facts := []string{v.rangeText()}
	switch {
	case v.follow:
		facts = append([]string{a.colored("following", colorGood)}, facts...)
	case !v.fixed():
		facts = append([]string{a.colored("paused", colorWarn)}, facts...)
	}
	count := fmt.Sprintf("%s lines", thousands(len(v.lines)))
	if v.more {
		count = "newest " + count
	}
	switch {
	case v.request != "":
		count = fmt.Sprintf("request %s (%d of %s)", v.request, len(lines), thousands(len(v.lines)))
	case v.filter != "" || v.filtering:
		cursor := ""
		if v.filtering {
			cursor = "▏"
		}
		count = fmt.Sprintf("filter: %s%s (%d of %s)", v.filter, cursor, len(lines), thousands(len(v.lines)))
	}
	facts = append(facts, count)
	head := title + " · " + strings.Join(facts, " · ")

	// The detail of the line under the cursor, then notes and keys. While
	// t asks where to go, the choice takes the detail's place.
	var below []string
	if v.choose != nil {
		below = append(below, a.chooseLines(width)...)
	} else {
		below = append(below, a.logDetail(lines, at, width)...)
	}
	if v.pollErr != nil {
		below = append(below, a.colored(ansi.Truncate("Could not read new lines: "+firstLine(v.pollErr.Error()), width, "…"), colorBad))
	}
	if v.note != "" {
		below = append(below, v.note)
	}
	keys1 := "↑↓ move · / filter · f follow on/off · r same request · [ ] range"
	if v.fixed() { // a task's run, or a moment from t: nothing to follow, no range to change
		keys1 = "↑↓ move · / filter · r same request"
	}
	keys2 := "t same time, other env · y copy line · c copy command · esc back · ? help"
	switch {
	case v.choose != nil:
		keys1, keys2 = "↑↓ or 1-9 pick · enter open its logs · esc cancel", ""
	case v.filtering:
		keys1, keys2 = "type to filter · enter keep filter · esc clear", ""
	}
	below = append(below, "", hintStyle.Render(ansi.Truncate(keys1, width, "…")))
	if keys2 != "" {
		below = append(below, hintStyle.Render(ansi.Truncate(keys2, width, "…")))
	}

	room := max(1, a.height-1-2-1-len(below)) // top bar, padding, title

	var b strings.Builder
	b.WriteString(ansi.Truncate(head, width, "…") + "\n")
	switch {
	case len(lines) == 0 && (v.filter != "" || v.request != ""):
		b.WriteString(hintStyle.Render("No lines match.") + "\n")
		room--
	case len(lines) == 0:
		if v.fixed() {
			b.WriteString(hintStyle.Render("No lines in this time range.") + "\n")
		} else {
			b.WriteString(hintStyle.Render("No lines in the last "+logRanges[v.span].label+". New lines show up here.") + "\n")
		}
		room--
	}
	top := max(0, len(lines)-room)
	if v.cursorID != "" {
		top = max(0, min(at-room/2, len(lines)-room))
	}
	end := min(len(lines), top+room)
	for i := top; i < end; i++ {
		b.WriteString(a.logRow(lines[i], i == at, width) + "\n")
	}
	for i := end - top; i < room; i++ {
		b.WriteString("\n")
	}
	b.WriteString(strings.Join(below, "\n"))
	return b.String()
}

// logRow is one line of the list: time, level, and message.
func (a App) logRow(l logs.Line, picked bool, width int) string {
	level := logs.LevelOf(l.Message)
	mark := "  "
	if picked {
		mark = a.colored("▸ ", colorAccent)
	}
	msg := clean(dropLevel(l.Message))
	row := mark + hintStyle.Render(l.At.Local().Format("15:04:05")) + "  " +
		a.levelText(level) + "  " + msg
	return ansi.Truncate(row, width, "…")
}

// logDetail is the box under the list: everything about the picked line,
// and the command that follows the same logs.
func (a App) logDetail(lines []logs.Line, at, width int) []string {
	rule := hintStyle.Render(strings.Repeat("─", width))
	if at < 0 {
		return []string{rule, "", "", "", "", ""}
	}
	l := lines[at]
	when := l.At.Local().Format("15:04:05.000")
	if l.At.Local().Format("2006-01-02") != time.Now().Format("2006-01-02") {
		when = l.At.Local().Format("Jan 2 ") + when // not today
	}
	facts := []string{when}
	if c := logs.Container(l.Stream); c != "" {
		facts = append(facts, "container "+c, "task "+logs.Task(l.Stream))
	} else if l.Stream != "" {
		facts = append(facts, "stream "+l.Stream)
	}
	// The rule carries the request, so it is never cut off.
	if id := logs.RequestID(l.Message); id != "" {
		head := "── request " + id + " · r: all lines for this request "
		rule = hintStyle.Render(head + strings.Repeat("─", max(0, width-lipgloss.Width(head))))
	}
	msg := wrap(clean(l.Message), width, "", lipgloss.NewStyle())
	if len(msg) > 2 {
		msg = msg[:2]
		msg[1] = ansi.Truncate(msg[1]+" …", width, "…")
	}
	for len(msg) < 2 {
		msg = append(msg, "")
	}
	// The command takes up to two lines, so the rest of the screen does not
	// move when another line is picked.
	cmd := []string{"", ""}
	if cmds := a.logCommands(); len(cmds) > 0 {
		text := cmds[0]
		if len(cmds) > 1 {
			text += fmt.Sprintf(" (+%d more, c copies all)", len(cmds)-1)
		}
		lines := wrap(text, width, "  ", lipgloss.NewStyle())
		lines[0] = hintStyle.Render("$") + " " + strings.TrimLeft(lines[0], " ")
		if len(lines) > 2 {
			lines[1] += " …"
		}
		copy(cmd, lines)
	}
	out := []string{rule, hintStyle.Render(strings.Join(facts, " · "))}
	out = append(out, msg...)
	out = append(out, cmd...)
	for i := range out {
		out[i] = ansi.Truncate(out[i], width, "…")
	}
	return out
}

// levelText is a line's level, five wide, in its color.
func (a App) levelText(l logs.Level) string {
	switch l {
	case logs.LevelError:
		return a.colored("ERROR", colorBad)
	case logs.LevelWarn:
		return a.colored("WARN ", colorWarn)
	case logs.LevelInfo:
		return a.colored("INFO ", colorAccent)
	case logs.LevelDebug:
		return hintStyle.Render("DEBUG")
	}
	return "     "
}

// levelWords are the words that start a plain-text line and only say its
// level, which the level column already shows.
var levelWords = map[string]bool{
	"ERROR": true, "ERR": true, "FATAL": true, "WARN": true, "WARNING": true,
	"INFO": true, "DEBUG": true, "TRACE": true,
}

// dropLevel removes a level word at the start of a line, like "INFO ".
func dropLevel(msg string) string {
	first, rest, ok := strings.Cut(strings.TrimLeft(msg, " "), " ")
	if ok && levelWords[strings.ToUpper(strings.Trim(first, "[]:"))] {
		return strings.TrimLeft(rest, " ")
	}
	return msg
}

// clean makes a log line safe to draw. Log lines can hold terminal escape
// codes, which could change the screen or the terminal, so they are
// removed. Tabs and line breaks become spaces.
func clean(msg string) string {
	msg = ansi.Strip(msg)
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, msg)
}

// firstLine is the first line of s.
func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return l
}

// thousands writes n with commas: 1204 is "1,204".
func thousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// nearest is the ID of the line closest in time to at, or "" (the newest
// line) when at is zero or there are no lines.
func nearest(lines []logs.Line, at time.Time) string {
	if at.IsZero() || len(lines) == 0 {
		return ""
	}
	best := 0
	for i, l := range lines {
		if l.At.Sub(at).Abs() < lines[best].At.Sub(at).Abs() {
			best = i
		}
	}
	if best == len(lines)-1 {
		return ""
	}
	return lines[best].ID
}
