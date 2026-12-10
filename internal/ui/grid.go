package ui

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/groups"
	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/risks"
)

// Home can show its services as a grid: a row for each product, a column
// for each environment. Each cell lists the product's parts there with their
// state, then the newest version and when it went out. It is the first view
// when the profile holds more than one environment; tab switches between
// the grid and the list.

const gridSideBySide = 120 // from this width, Needs attention goes beside the grid

// gridView is the grid's state, kept in home.
type gridView struct {
	on     bool // the grid is shown, not the list
	chosen bool // tab was pressed: keep the choice instead of picking one
	row    int  // the highlighted product
	col    int  // the highlighted environment
}

// gridCell is one product in one environment.
type gridCell struct {
	services []inventory.Service
	labels   []string
	dbs      []inventory.Database
	parts    []inventory.Part // logins, files, and websites
	gap      bool             // a service reads a database address from a secret that nothing links
}

// gridData is the products, the environments, and each cell.
type gridData struct {
	products []string
	envs     []groups.Env
	cells    map[string]map[groups.Env]*gridCell
}

// gridOf sorts Home's services, and the databases read, into the grid.
func (a App) gridOf() gridData {
	srt := a.sorter()
	w := a.wiring()
	g := gridData{cells: map[string]map[groups.Env]*gridCell{}}
	cell := func(product string, e groups.Env) *gridCell {
		if g.cells[product] == nil {
			g.cells[product] = map[groups.Env]*gridCell{}
			g.products = append(g.products, product)
		}
		c := g.cells[product][e]
		if c == nil {
			c = &gridCell{}
			g.cells[product][e] = c
			if !slices.Contains(g.envs, e) {
				g.envs = append(g.envs, e)
			}
		}
		return c
	}
	for _, s := range a.home.snap.Services {
		p := srt.PlaceItem(itemOf(s))
		product := p.Product
		if product == "" {
			product = s.Name
		}
		c := cell(product, p.Env)
		label := p.Part
		if label == "" {
			label = srt.Bare(s.Name)
			if label == product {
				label = "app"
			}
		}
		c.services = append(c.services, s)
		c.labels = append(c.labels, label)
	}
	// Databases join the cell of a product whose services name them, or
	// whose name they carry.
	for _, d := range a.side.dbs {
		placed := false
		for _, product := range g.products {
			for e, c := range g.cells[product] {
				for _, s := range c.services {
					if _, ok := w.Uses(d, s); ok && !placed {
						de := srt.Place(d.ID, d.Tags).Env
						if de.Name == "" {
							de = e
						}
						cell(product, de).dbs = append(cell(product, de).dbs, d)
						placed = true
					}
				}
			}
		}
		if !placed {
			p := srt.Place(d.ID, d.Tags)
			if _, ok := g.cells[p.Product]; ok {
				e := p.Env
				if e.Name == "" {
					if ge, _, ok := srt.GuessFor(p.Product); ok {
						e = ge
					}
				}
				cell(p.Product, e).dbs = append(cell(p.Product, e).dbs, d)
			}
		}
	}
	// A cell with no database, where a service reads a database's address
	// from a secret nothing links, says "db?".
	for _, product := range g.products {
		for _, c := range g.cells[product] {
			if len(c.dbs) > 0 {
				continue
			}
			for _, s := range c.services {
				if len(s.DBSecrets) == 0 || len(s.DBHosts) > 0 {
					continue
				}
				linked := false
				for _, d := range a.side.dbs {
					if _, ok := w.Uses(d, s); ok {
						linked = true
					}
				}
				c.gap = c.gap || !linked
			}
		}
	}
	// Logins, files, and websites join the cell of a product a stack of
	// theirs belongs to (for the stacks read so far), or whose name they
	// carry; in their own environment, else the stack's, else the guess.
	productOf := func(name string, tags map[string]string) string {
		if p := srt.Place(name, tags).Product; g.cells[p] != nil {
			return p
		}
		for _, product := range g.products {
			if groups.Mentions(name, product) {
				return product
			}
		}
		return ""
	}
	placed := map[string]bool{}
	addPart := func(pt inventory.Part, product string, e groups.Env) {
		key := string(pt.Kind) + "/" + pt.ID + "/" + pt.Branch
		if placed[key] {
			return
		}
		placed[key] = true
		if own := srt.Place(pt.PlaceName(), pt.Tags).Env; own.Name != "" {
			e = own
		}
		if e.Name == "" {
			if ge, _, ok := srt.GuessFor(product); ok {
				e = ge
			}
		}
		c := cell(product, e)
		c.parts = append(c.parts, pt)
	}
	for _, st := range slices.Sorted(maps.Keys(a.side.made)) {
		product := productOf(st, nil)
		if product == "" {
			continue
		}
		for _, made := range a.side.made[st] {
			for _, pt := range a.side.parts {
				if made.Made(pt) {
					addPart(pt, product, srt.Place(st, nil).Env)
				}
			}
		}
	}
	for _, pt := range a.side.parts {
		if product := productOf(pt.PlaceName(), pt.Tags); product != "" {
			addPart(pt, product, groups.Env{})
		}
	}
	slices.Sort(g.products)
	slices.SortStableFunc(g.envs, func(x, y groups.Env) int { return srt.Rank(x) - srt.Rank(y) })
	return g
}

// useGrid picks the grid when Home holds more than one environment, unless
// tab chose already.
func (h home) useGrid(envs int) home {
	if !h.grid.chosen {
		h.grid.on = envs > 1
	}
	return h
}

// updateGrid handles keys on the grid. ok is false for a key the list
// handles in the same way.
func (a App) updateGrid(msg tea.KeyPressMsg) (App, tea.Cmd, bool) {
	g := a.gridOf()
	v := &a.home.grid
	v.row = min(v.row, max(0, len(g.products)-1))
	v.col = min(v.col, max(0, len(g.envs)-1))
	switch msg.String() {
	case "up", "k":
		v.row = max(0, v.row-1)
	case "down", "j":
		v.row = min(max(0, len(g.products)-1), v.row+1)
	case "home", "g":
		v.row = 0
	case "end", "G":
		v.row = max(0, len(g.products)-1)
	case "left", "h":
		v.col = max(0, v.col-1)
	case "right", "l", "e":
		if len(g.envs) > 0 {
			v.col = (v.col + 1) % len(g.envs)
		}
	case "/":
		// Filtering is a list's job.
		v.on = false
		return a, nil, false
	case "enter":
		if len(g.products) == 0 || len(g.envs) == 0 {
			return a, nil, true
		}
		product, e := g.products[v.row], g.envs[v.col]
		c := g.cells[product][e]
		if c == nil || len(c.services) == 0 {
			a.home.note = "No " + product + " service in " + strings.ToLower(envName(e)) + ". ←→ pick another environment."
			return a, nil, true
		}
		app, cmd := a.openService(c.services[0], false)
		return app, cmd, true
	default:
		return a, nil, false
	}
	return a, nil, true
}

// gridScreen is Home as the grid, with Needs attention below it, or beside
// it on a wide screen.
func (a App) gridScreen() string {
	h := a.home
	g := a.gridOf()
	width := max(a.width, 20) - 4
	wide := a.width >= gridSideBySide
	gridWidth, attnWidth := width, width
	if wide {
		attnWidth = 40
		gridWidth = width - attnWidth - 2
	}

	title := boldStyle.Render(fmt.Sprintf("Products (%d)", len(g.products)))
	if !h.snap.At.IsZero() {
		title += hintStyle.Render(" · read at " + h.snap.At.Local().Format("15:04:05"))
	}
	table, all := a.gridTable(g, gridWidth)
	if wide && !all {
		// Beside the grid, not every environment fits: put Needs
		// attention below and give the grid the whole width.
		wide, gridWidth, attnWidth = false, width, width
		table, _ = a.gridTable(g, gridWidth)
	}

	attention := a.attentionLines(attnWidth)
	var keys string
	for _, k := range []string{
		"↑↓ product · ←→ environment · enter open · tab list · / filter · r refresh · esc profiles · ? help · q quit",
		"↑↓ product · ←→ env · enter open · tab list · / filter · r refresh · ? help · q quit",
		"↑↓ ←→ move · enter open · tab list · / filter · r refresh · ? help",
	} {
		keys = k
		if ansi.StringWidth(k) <= width {
			break
		}
	}
	var below []string
	if h.note != "" {
		below = append(below, "", ansi.Wordwrap(h.note, width, ""))
	}
	below = append(below, "", hintStyle.Render(ansi.Truncate(keys, width, "…")))

	if wide {
		left := title + "\n\n" + table
		right := strings.Join(attention, "\n")
		body := lipgloss.JoinHorizontal(lipgloss.Top,
			lipgloss.NewStyle().Width(gridWidth+2).Render(left),
			lipgloss.NewStyle().Width(attnWidth).Render(right))
		return body + "\n" + strings.Join(below, "\n")
	}
	room := a.height - 1 - 2 - lipglossHeight(attention) - lipglossHeight(below) - 2
	tableLines := strings.Split(strings.TrimRight(table, "\n"), "\n")
	if len(tableLines) > room {
		tableLines = append(tableLines[:max(1, room-1)], hintStyle.Render("  … more products: tab shows the list"))
	}
	return title + "\n\n" + strings.Join(tableLines, "\n") + "\n\n" + strings.Join(attention, "\n") + "\n" + strings.Join(below, "\n")
}

// gridTable is the grid's rows. When every environment does not fit, it
// shows as many as fit around the highlighted one, says so, and all is
// false.
func (a App) gridTable(g gridData, width int) (out string, all bool) {
	if len(g.products) == 0 {
		return hintStyle.Render("  No ECS or App Runner services here.") + "\n", true
	}
	v := a.home.grid
	col := min(v.col, len(g.envs)-1)
	now := a.home.snap.At
	if now.IsZero() {
		now = time.Now()
	}
	brief := false // logins, files, and websites as a count, to fit
	build := func(envs []groups.Env) ([]string, [][]string) {
		header := []string{"PRODUCT"}
		for _, e := range envs {
			name := gridEnvName(e)
			if e == g.envs[col] {
				name = "▸ " + name
			}
			header = append(header, name, "")
		}
		var rows [][]string
		for i, product := range g.products {
			row := []string{product}
			for _, e := range envs {
				parts, version := a.cellText(g.cells[product][e], now, brief)
				// The highlighted cell gets a mark, so it is clear that
				// ↑↓ moves in this column and ←→ changes the column.
				if e == g.envs[col] {
					mark := "  "
					if i == v.row {
						mark = a.colored("▸ ", colorAccent)
					}
					parts = mark + parts
				}
				row = append(row, parts, version)
			}
			rows = append(rows, row)
		}
		return header, rows
	}
	fits := func(header []string, rows [][]string) bool {
		total := 2
		for c := range header {
			w := ansi.StringWidth(header[c])
			for _, r := range rows {
				w = max(w, ansi.StringWidth(r[c]))
			}
			total += w + 2
		}
		return total <= width
	}
	// Every environment if it fits, else with logins, files, and websites
	// counted; else as many environments as fit, around the highlighted one.
	header, rows := build(g.envs)
	if !fits(header, rows) {
		brief = true
		header, rows = build(g.envs)
	}
	note := ""
	if !fits(header, rows) {
		for n := len(g.envs) - 1; n >= 1; n-- {
			start := min(max(0, col-n+1), len(g.envs)-n)
			header, rows = build(g.envs[start : start+n])
			if fits(header, rows) || n == 1 {
				note = hintStyle.Render(fmt.Sprintf("  %d of %d environments shown: ←→ for the others.", n, len(g.envs))) + "\n"
				break
			}
		}
	}
	// Color the environment names in the header after measuring.
	out = table(header, rows, v.row, len(rows), width, a.colored("› ", colorAccent))
	for _, e := range g.envs {
		name := gridEnvName(e)
		if e.Name != "" {
			out = strings.Replace(out, name, a.colored(name, envColors[e.Kind]), 1)
		}
	}
	return out + note, note == ""
}

// gridEnvName is an environment for the grid's header.
func gridEnvName(e groups.Env) string {
	if e.Name == "" {
		return "NO ENV"
	}
	return e.Label()
}

// cellText is one cell: its parts with their state, and its newest
// version with when it went out. brief counts the logins, files, and
// websites instead of naming them.
func (a App) cellText(c *gridCell, now time.Time, brief bool) (parts, version string) {
	if c == nil {
		return hintStyle.Render("–"), ""
	}
	var out []string
	for i, s := range c.services {
		text := a.stateMark(s.State) + " " + c.labels[i]
		if s.Desired >= 0 && s.Kind == inventory.KindECS {
			text += fmt.Sprintf(" %d/%d", s.Running, s.Desired)
		}
		out = append(out, text)
	}
	for _, d := range c.dbs {
		mark := a.colored("●", colorGood)
		switch d.Status {
		case "available":
		case "stopped":
			mark = hintStyle.Render("○")
		default:
			mark = a.colored("◐", colorWarn)
		}
		out = append(out, mark+" db")
	}
	if c.gap {
		out = append(out, hintStyle.Render("db?"))
	}
	// Logins, files, and websites have no state to show: their kind, and
	// how many when more than one; or, brief, only how many there are.
	if brief && len(c.parts) > 0 {
		out = append(out, hintStyle.Render(fmt.Sprintf("+%d", len(c.parts))))
		c = &gridCell{services: c.services, labels: c.labels, dbs: c.dbs}
	}
	var kinds []string
	n := map[inventory.PartKind]int{}
	for _, pt := range c.parts {
		if n[pt.Kind] == 0 {
			kinds = append(kinds, string(pt.Kind))
		}
		n[pt.Kind]++
	}
	slices.Sort(kinds)
	for _, k := range kinds {
		text := k
		if m := n[inventory.PartKind(k)]; m > 1 {
			text += fmt.Sprintf("×%d", m)
		}
		out = append(out, hintStyle.Render(text))
	}
	// The newest deploy, or the one going on.
	var newest *inventory.Service
	for i := range c.services {
		s := &c.services[i]
		if s.State == inventory.StateDeploying {
			return strings.Join(out, " "), a.colored(shortVersion(versionText(*s))+" deploying", colorWarn)
		}
		if newest == nil || s.LastDeploy.After(newest.LastDeploy) {
			newest = s
		}
	}
	if newest != nil && !newest.LastDeploy.IsZero() {
		version = hintStyle.Render(shortVersion(versionText(*newest)) + " " + short(now, newest.LastDeploy))
	}
	return strings.Join(out, " "), version
}

// shortVersion is a version cut to fit a cell: a digest's or commit's
// first 7 characters.
func shortVersion(v string) string {
	v = strings.TrimPrefix(v, "sha256:")
	if len(v) > 7 && !strings.Contains(v, ":") {
		return v[:7]
	}
	return shorten(v, 14)
}

// attentionLines are Needs attention: services in trouble, then the risks
// found in the databases and stacks read, then cost if it was read.
func (a App) attentionLines(width int) []string {
	h := a.home
	var out []string
	add := func(mark, text string) {
		out = append(out, mark+" "+ansi.Truncate(text, width-2, "…"))
	}
	for _, al := range inventory.Attention(h.snap.Services, h.snap.At) {
		mark := a.colored("●", colorInfo)
		if al.Urgent {
			mark = a.colored("▲", colorBad)
		}
		add(mark, al.Service+": "+al.Text)
	}
	if a.side.key == a.profile.Name+"@"+a.profile.Region && !a.side.loading {
		found := risks.Find(risks.Input{Account: a.ident.id.Account, Prod: a.isProd, Services: h.snap.Services,
			Databases: a.side.dbs, Stacks: a.side.stacks, Wiring: a.wiring()})
		shown := 0
		for _, r := range found {
			if r.Level == risks.Low || shown == 3 {
				continue
			}
			mark := a.colored("▲", colorWarn)
			if r.Level == risks.High {
				mark = a.colored("▲", colorBad)
			}
			add(mark, r.What+": "+r.Text)
			shown++
		}
		if more := len(found) - shown; more > 0 {
			out = append(out, hintStyle.Render(fmt.Sprintf("  %d more on :risks", more)))
		}
	}
	if c, ok := a.costs[a.profile.Name]; ok && !c.loading && c.err == nil {
		this, _ := c.report.Totals()
		add(hintStyle.Render("●"), "this month so far "+money(this, c.report.Unit)+hintStyle.Render(" (read "+c.at.Local().Format("15:04")+")"))
	}
	for _, p := range h.snap.Problems {
		out = append(out, hintStyle.Render(ansi.Truncate("Could not read "+p, width, "…")))
	}
	if len(out) == 0 {
		out = append(out, hintStyle.Render("Nothing needs attention."))
	}
	return append([]string{boldStyle.Render("Needs attention")}, out...)
}
