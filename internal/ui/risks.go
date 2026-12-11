package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/cost"
	"github.com/ananthanandanan/binnacle/internal/groups"
	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/risks"
)

// WithScans sets how the app reads image scan results. main passes
// risks.Scans; demo mode and tests pass made-up ones.
func (a App) WithScans(f risks.ScansFunc) App {
	a.readScans = f
	return a
}

// WithCost sets how the app reads cost. main passes cost.Read; demo mode
// and tests pass made-up ones. Each real read is billed, so it only runs
// after the user says yes.
func (a App) WithCost(f cost.ReadFunc) App {
	a.readCost = f
	return a
}

// Tabs of the Risks and cost screen.
const (
	tabRisks = iota
	tabCost
)

// risksView is the Risks and cost screen: risks on one tab, cost on the
// other.
type risksView struct {
	from     screen // where esc goes: the screen it was opened on
	gen      int
	tab      int
	loading  bool
	err      error
	list     []risks.Risk
	problems []string
	// unscanned counts the images with no scan, whose risks are unknown.
	unscanned int
	images    []string // the images checked, for the commands
	at        time.Time
	cursor    int // the picked risk
	costRow   int // the first cost row shown
	asking    bool
	note      string
}

// costState is the cost read for one profile. It is kept until the app
// quits: each read is billed.
type costState struct {
	loading bool
	report  cost.Report
	err     error
	at      time.Time
}

// risksMsg is the answer to reading the risks.
type risksMsg struct {
	gen       int
	list      []risks.Risk
	problems  []string
	unscanned int
	images    []string
	err       error
}

// costMsg is the answer to reading cost, for one profile.
type costMsg struct {
	profile string
	report  cost.Report
	err     error
	at      time.Time
}

// openRisks shows the screen on tab and reads the risks. Cost is not read:
// it waits for $ and a yes.
func (a App) openRisks(tab int) (App, tea.Cmd) {
	from := backTo(a.screen)
	if a.screen == screenRisks {
		from = a.rk.from // r: the same way back
	}
	a.screen = screenRisks
	a.rk = risksView{from: from, gen: a.rk.gen + 1, tab: tab, loading: true}
	gen, profile, pin, rf, scans := a.rk.gen, a.profile.Name, a.pin(), a.rf, a.readScans
	in := risks.Input{Account: a.ident.id.Account, Services: a.home.snap.Services, Wiring: a.wiring()}
	srt := a.sorter()
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		ctx = pin.ctx(ctx, profile)
		var images []string
		for _, s := range in.Services {
			if s.Image != "" && !slices.Contains(images, s.Image) {
				images = append(images, s.Image)
			}
		}
		var (
			wg                  sync.WaitGroup
			dbErr, stErr, scErr error
			dbProblems          []string
		)
		if rf.dbs != nil {
			wg.Go(func() {
				var l inventory.DatabaseList
				l, dbErr = rf.dbs(ctx, profile)
				in.Databases, dbProblems = l.Databases, l.Problems
			})
		}
		if rf.stacks != nil {
			wg.Go(func() { in.Stacks, stErr = rf.stacks(ctx, profile) })
		}
		if scans != nil && len(images) > 0 {
			wg.Go(func() { in.Scans, scErr = scans(ctx, profile, images) })
		}
		wg.Wait()
		// The databases read here help guess which plain names are
		// production.
		for _, d := range in.Databases {
			srt = srt.With(groups.Item{Name: d.ID, Tags: d.Tags})
		}
		in.Prod = func(name string, tags map[string]string) bool { return srt.Place(name, tags).Env.Prod() }
		msg := risksMsg{gen: gen, images: images, problems: dbProblems}
		if rf.dbs == nil && rf.stacks == nil && scans == nil {
			msg.err = errNoAWS
			return msg
		}
		for _, p := range []struct {
			what string
			err  error
		}{{"databases", dbErr}, {"stacks", stErr}, {"image scans", scErr}} {
			if p.err != nil {
				msg.problems = append(msg.problems, p.what+": "+oneLine(p.err))
			}
		}
		for _, sc := range in.Scans {
			if sc.NotScanned {
				msg.unscanned++
			}
		}
		msg.list = risks.Find(in)
		return msg
	}
}

// loadedRisks keeps the risks found.
func (a App) loadedRisks(msg risksMsg) App {
	v := &a.rk
	v.loading, v.err, v.at = false, msg.err, time.Now()
	v.list, v.problems, v.unscanned, v.images = msg.list, msg.problems, msg.unscanned, msg.images
	v.cursor = min(v.cursor, max(0, len(v.list)-1))
	return a
}

// costCmd reads cost for the current profile: one paid call.
func (a App) costCmd() tea.Cmd {
	profile, read := a.profile.Name, a.readCost
	return func() tea.Msg {
		if read == nil {
			return costMsg{profile: profile, err: errNoAWS}
		}
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		now := time.Now()
		r, err := read(ctx, profile, now)
		return costMsg{profile: profile, report: r, err: err, at: now}
	}
}

// loadedCost keeps the cost read, whatever screen is showing: it was paid
// for.
func (a App) loadedCost(msg costMsg) App {
	costs := make(map[string]costState, len(a.costs)+1)
	for k, v := range a.costs {
		costs[k] = v
	}
	costs[msg.profile] = costState{report: msg.report, err: msg.err, at: msg.at}
	a.costs = costs
	return a
}

// setCost sets the cost state of the current profile.
func (a App) setCost(c costState) App {
	costs := make(map[string]costState, len(a.costs)+1)
	for k, v := range a.costs {
		costs[k] = v
	}
	costs[a.profile.Name] = c
	a.costs = costs
	return a
}

func (a App) updateRisks(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	v := &a.rk
	v.note = ""
	if v.asking {
		switch msg.String() {
		case "q":
			return a, tea.Quit
		case "y":
			v.asking = false
			a = a.setCost(costState{loading: true})
			return a, a.costCmd()
		case "n", "esc":
			v.asking = false
		}
		return a, nil
	}
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "esc":
		a.screen = v.from
		a.rk.gen++
	case "tab", "shift+tab":
		v.tab = 1 - v.tab
	case "$":
		v.tab = tabCost
		if !a.costs[a.profile.Name].loading {
			v.asking = true
		}
	case "r":
		if v.tab == tabRisks && !v.loading {
			a, cmd := a.openRisks(tabRisks)
			return a, cmd
		}
	case "up", "k":
		if v.tab == tabRisks {
			v.cursor = max(0, v.cursor-1)
		} else {
			v.costRow = max(0, v.costRow-1)
		}
	case "down", "j":
		if v.tab == tabRisks {
			v.cursor = min(max(0, len(v.list)-1), v.cursor+1)
		} else {
			v.costRow++ // costLines stops it at the end
		}
	case "home", "g":
		v.cursor, v.costRow = 0, 0
	case "end", "G":
		if v.tab == tabRisks {
			v.cursor = max(0, len(v.list)-1)
		} else {
			v.costRow = 1 << 30
		}
	case "enter":
		if v.tab == tabCost {
			if !a.costs[a.profile.Name].loading {
				v.asking = true
			}
			break
		}
		if v.loading || len(v.list) == 0 {
			break
		}
		r := v.list[v.cursor]
		for _, s := range a.home.snap.Services {
			if len(r.Services) > 0 && s.Name == r.Services[0] {
				return a.openService(s, false)
			}
		}
		kind, ok := map[string]resKind{"database": resDatabases, "stack": resStacks}[r.Kind]
		if ok {
			a, cmd := a.openResources(kind)
			a.res.pick = r.What // the list opens on it
			return a, cmd
		}
		v.note = "No service on Home runs it, so there is nothing to open."
	case "c":
		cmds := a.risksCommands()
		v.note = fmt.Sprintf("Copied %s. Some terminals block this; then select them instead.", count(len(cmds), "command"))
		return a, tea.SetClipboard(strings.Join(cmds, "\n"))
	}
	return a, nil
}

// risksCommands are the AWS CLI commands behind the tab on screen.
func (a App) risksCommands() []string {
	end := a.cliEnd()
	if a.rk.tab == tabCost {
		start, _, stop := cost.Period(time.Now())
		return []string{fmt.Sprintf("aws ce get-cost-and-usage --time-period Start=%s,End=%s --granularity MONTHLY --metrics UnblendedCost --group-by Type=DIMENSION,Key=SERVICE --profile %s",
			start.Format(time.DateOnly), stop.Format(time.DateOnly), a.profile.Name)}
	}
	cmds := []string{"aws rds describe-db-instances" + end, "aws rds describe-db-clusters" + end, "aws cloudformation describe-stacks" + end}
	for _, image := range a.rk.images {
		account, region, repo, tag, digest, ok := risks.ECRImage(image)
		if !ok {
			continue
		}
		id := "imageTag=" + tag
		if digest != "" {
			id = "imageDigest=" + digest
		}
		cmds = append(cmds, fmt.Sprintf("aws ecr describe-image-scan-findings --registry-id %s --repository-name %s --image-id %s --region %s --profile %s",
			account, repo, id, region, a.profile.Name))
	}
	return cmds
}

// riskLevel is a risk level in a colored word.
func (a App) riskLevel(l risks.Level) string {
	switch l {
	case risks.High:
		return a.colored("HIGH", colorBad)
	case risks.Medium:
		return a.colored("MED", colorWarn)
	}
	return hintStyle.Render("LOW")
}

// money is an amount in a unit, like "$12.30".
func money(amount float64, unit string) string {
	if unit == "" || unit == "USD" {
		return fmt.Sprintf("$%.2f", amount)
	}
	return fmt.Sprintf("%.2f %s", amount, unit)
}

// risksBody is the Risks and cost screen below the top bar.
func (a App) risksBody() string {
	v := a.rk
	width := max(a.width, 20) - 4 // 4 is the body padding
	tabs := []string{fmt.Sprintf("Risks · %d", len(v.list)), "Cost"}
	if v.loading {
		tabs[0] = "Risks"
	}
	for i := range tabs {
		if i == v.tab {
			tabs[i] = a.colored("▸ ", colorAccent) + boldStyle.Render(tabs[i])
		} else {
			tabs[i] = hintStyle.Render("  " + tabs[i])
		}
	}
	head := strings.Join(tabs, "   ")
	if a.profileProd() {
		head += "   " + a.colored("production", colorBad)
	}
	head += hintStyle.Render("   tab switch")

	var body, below []string
	if v.tab == tabRisks {
		body, below = a.risksLines(width)
	} else {
		body, below = a.costLines(width)
	}
	if v.note != "" {
		below = append(below, "", ansi.Wordwrap(v.note, width, ""))
	}
	var keys string
	switch {
	case v.asking:
		keys = "y read cost ($0.01) · n cancel · q quit"
	case v.tab == tabRisks:
		for _, k := range []string{
			"enter open · $ cost · c copy commands · r refresh · esc back · ? help · q quit",
			"enter open · $ cost · c copy · r refresh · esc back · ? help · q quit",
			"enter open · $ cost · c copy · esc back · ? help",
		} {
			keys = k
			if ansi.StringWidth(k) <= width {
				break
			}
		}
	default:
		keys = "$ read cost (asks first) · c copy command · esc back · ? help · q quit"
		if ansi.StringWidth(keys) > width {
			keys = "$ read cost · c copy · esc back · ? help"
		}
	}
	below = append(below, "", hintStyle.Render(ansi.Truncate(keys, width, "…")))

	var b strings.Builder
	b.WriteString(ansi.Truncate(head, width, "…") + "\n\n")
	for _, l := range body {
		b.WriteString(ansi.Truncate(l, width, "…") + "\n")
	}
	b.WriteString(strings.Join(below, "\n"))
	return b.String()
}

// room is how many lines the list on the screen has, with below under it.
func (a App) room(below []string) int {
	return max(2, a.height-1-2-2-lipglossHeight(below)) // top bar, padding, tabs and blank
}

// risksLines are the risks tab: the list, then the picked risk's fix.
func (a App) risksLines(width int) (body, below []string) {
	v := a.rk
	switch {
	case v.loading:
		return []string{"Looking for risks…"}, nil
	case v.err != nil:
		return []string{errorText(v.err)}, nil
	}
	if len(v.list) > 0 {
		r := v.list[min(v.cursor, len(v.list)-1)]
		below = append(below, "")
		if r.Detail != "" {
			below = append(below, ansi.Truncate(r.Detail, width, "…"))
		}
		fix := strings.Split(ansi.Wordwrap("Fix: "+r.Fix, width, ""), "\n")
		if len(fix) > 3 {
			fix = append(fix[:3:3], "…")
		}
		below = append(below, fix...)
		if len(r.Services) > 0 {
			below = append(below, hintStyle.Render(ansi.Truncate("Used by "+strings.Join(r.Services, ", ")+" · enter opens "+r.Services[0], width, "…")))
		}
	}
	for _, p := range v.problems {
		below = append(below, a.colored(ansi.Truncate("Could not read "+p, width, "…"), colorWarn))
	}
	if v.unscanned > 0 {
		text := "No scan for 1 image, so its risks are unknown."
		if v.unscanned > 1 {
			text = fmt.Sprintf("No scan for %d images, so their risks are unknown.", v.unscanned)
		}
		below = append(below, hintStyle.Render(ansi.Truncate(text, width, "…")))
	}
	below = append(below, hintStyle.Render(ansi.Truncate("$ "+a.risksCommands()[0]+" (c copies all)", width, "…")))
	if len(v.list) == 0 {
		checked := "Checked: databases open to the internet, not encrypted, stopped, or in one zone in production; failed stacks; secrets from another account; and image scans."
		if len(v.problems) > 0 {
			// Some reads failed: what they would have found is unknown,
			// so this is no all-clear.
			return []string{
				a.colored("▲", colorWarn) + " Nothing found in what could be read, but some reads failed (below), so their risks are unknown.",
				"",
				hintStyle.Render(ansi.Wordwrap(checked, width, "")),
			}, below
		}
		return []string{
			a.colored("✔", colorGood) + " Nothing to fix found.",
			"",
			hintStyle.Render(ansi.Wordwrap(checked, width, "")),
		}, below
	}
	room := a.room(below) - 1 // the table header
	var rows [][]string
	for _, r := range v.list {
		rows = append(rows, []string{a.riskLevel(r.Level), r.Kind, r.What, r.Text})
	}
	return strings.Split(strings.TrimRight(table([]string{"LEVEL", "KIND", "WHAT", "RISK"}, rows, v.cursor, room, width, a.colored("› ", colorAccent)), "\n"), "\n"), below
}

// costLines are the cost tab.
func (a App) costLines(width int) (body, below []string) {
	v := a.rk
	c, read := a.costs[a.profile.Name]
	wrapped := func(text string) []string { return strings.Split(ansi.Wordwrap(text, width, ""), "\n") }
	below = append(below, "", hintStyle.Render(ansi.Truncate("$ "+a.risksCommands()[0], width, "…")))
	switch {
	case v.asking:
		body = wrapped("Read cost? This makes one ce:GetCostAndUsage call, which AWS bills at $0.01. It reads this month so far and last month, by AWS service, for the whole account. The answer is kept until you quit.")
		return body, below
	case c.loading:
		return []string{"Reading cost…"}, below
	case !read:
		body = wrapped("Cost is read only when you ask: Cost Explorer bills $0.01 for each call.")
		body = append(body, "")
		body = append(body, wrapped("Press $ to read this month so far and last month, by AWS service. Binnacle asks first, makes one call, and keeps the answer until you quit.")...)
		return body, below
	case c.err != nil:
		if why := cost.Why(c.err); why != "" {
			return append(wrapped(why), "", hintStyle.Render(ansi.Truncate(oneLine(c.err), width, "…"))), below
		}
		return wrapped(errorText(c.err)), below
	}
	r := c.report
	this, last := r.Totals()
	days := r.From.Format("Jan 2")
	if r.To.After(r.From) {
		days += "–" + r.To.AddDate(0, 0, -1).Format("Jan 2")
	}
	body = append(body, boldStyle.Render("This month so far "+money(this, r.Unit))+hintStyle.Render(" ("+days+")")+" · last month "+money(last, r.Unit))
	note := "Whole account, all regions · read " + ago(time.Now(), c.at) + " · kept until you quit · $ again: $0.01"
	if r.Partial {
		note = "Only the first page of services was read: more pages cost more · " + note
	}
	below = append(append([]string{""}, strings.Split(hintStyle.Render(ansi.Wordwrap(note, width, "")), "\n")...), below...)
	if len(r.Lines) == 0 {
		return append(body, "", hintStyle.Render("No cost yet.")), below
	}
	body = append(body, "")
	room := a.room(below) - len(body) - 1 // the table header
	nameW := 0
	for _, l := range r.Lines {
		nameW = max(nameW, ansi.StringWidth(l.Service))
	}
	nameW = min(nameW, width-24)
	body = append(body, "  "+hintStyle.Render(pad("AWS SERVICE", nameW)+"  "+fmt.Sprintf("%10s  %10s", "THIS MONTH", "LAST MONTH")))
	start := min(v.costRow, max(0, len(r.Lines)-room))
	end := min(len(r.Lines), start+room)
	if end-start < len(r.Lines) {
		end = min(len(r.Lines), start+max(1, room-1)) // keep a line for "rows x–y of n"
	}
	for _, l := range r.Lines[start:end] {
		body = append(body, "  "+pad(ansi.Truncate(l.Service, nameW, "…"), nameW)+"  "+fmt.Sprintf("%10s  %10s", money(l.ThisMonth, r.Unit), money(l.LastMonth, r.Unit)))
	}
	if end-start < len(r.Lines) {
		body = append(body, hintStyle.Render(fmt.Sprintf("  rows %d–%d of %d", start+1, end, len(r.Lines))))
	}
	return body, below
}
