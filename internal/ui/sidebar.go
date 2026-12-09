package ui

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/groups"
	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// The Service screen shows the open service's product: its other services,
// its databases, stacks, and secrets, by environment. On a wide screen it is
// a column on the left; on a narrow one, a line at the top. [ and ] move a
// highlight through its rows, and enter opens the highlighted one: a
// service on its Service screen, a database, stack, or secrets on their
// list with it picked, from where esc comes back. It uses Home's list (each
// service's settings name its secrets and database hosts), and reads the
// databases and stacks once per profile and region, in the background,
// with free calls.

// sideData are the databases and stacks read for the product column.
type sideData struct {
	key     string // profile and region they were read for
	loading bool
	dbs     []inventory.Database
	stacks  []inventory.Stack
}

// sideMsg is the answer to reading them.
type sideMsg struct {
	key    string
	dbs    []inventory.Database
	stacks []inventory.Stack
}

// sideCmd reads the databases and stacks, unless they were read for this
// profile and region already. fresh reads them again. An error leaves the
// lists empty: they only add rows.
func (a App) sideCmd(fresh bool) (App, tea.Cmd) {
	key := a.profile.Name + "@" + a.profile.Region
	if (a.side.key == key && !fresh) || (a.rf.dbs == nil && a.rf.stacks == nil) {
		return a, nil
	}
	a.side = sideData{key: key, loading: true}
	profile, pin, rf := a.profile.Name, a.pin(), a.rf
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		ctx = pin.ctx(cacheContext(ctx, fresh), profile)
		msg := sideMsg{key: key}
		var wg sync.WaitGroup
		if rf.dbs != nil {
			wg.Go(func() {
				if l, err := rf.dbs(ctx, profile); err == nil {
					msg.dbs = l.Databases
				}
			})
		}
		if rf.stacks != nil {
			wg.Go(func() {
				if st, err := rf.stacks(ctx, profile); err == nil {
					msg.stacks = st
				}
			})
		}
		wg.Wait()
		return msg
	}
}

const (
	sideWide  = 100 // from this width, the product shows as a column
	sideWidth = 26  // the column's width
)

// sideItem is one thing of the product.
type sideItem struct {
	label   string             // its part, like api, or its name without environment words
	kind    string             // like ECS or RDS, or the count of secrets
	svc     *inventory.Service // nil for anything but a service
	order   int                // services, databases, stacks, then secrets
	mark    string             // a status mark, for a stack
	current bool               // the open service
	name    string             // a database's or stack's full name
	env     groups.Env
	users   []inventory.Service // for secrets: the services that read them
}

// sideGroup is one environment's things.
type sideGroup struct {
	env   groups.Env
	items []sideItem
}

// productParts are the open service's product and its things, by
// environment, in order. ok is false when the product has nothing but the
// open service.
func (a App) productParts() (product string, out []sideGroup, ok bool) {
	srt := a.sorter()
	target := a.svc.target
	product = srt.PlaceItem(itemOf(target)).Product
	if product == "" {
		return "", nil, false
	}
	byEnv := map[groups.Env][]sideItem{}
	n := 0
	add := func(e groups.Env, it sideItem) {
		it.env = e
		byEnv[e] = append(byEnv[e], it)
		n++
	}
	label := func(p groups.Place, name string) string {
		if p.Part != "" {
			return p.Part
		}
		return srt.Bare(name)
	}
	// envOf is where a database or stack of the product goes: by its own
	// name and tags, else the guess for the product, else the open
	// service's environment when it is the open service's own.
	envOf := func(name string, tags map[string]string) (groups.Env, bool) {
		p := srt.Place(name, tags)
		if p.Product != product && !groups.Mentions(name, product) {
			return groups.Env{}, false
		}
		if p.Env.Name == "" {
			if e, _, ok := srt.GuessFor(product); ok {
				p.Env = e
			}
		}
		return p.Env, true
	}
	services := a.home.snap.Services
	secretsBy := map[groups.Env][]string{}
	usersBy := map[groups.Env][]inventory.Service{}
	for i := range services {
		s := &services[i]
		p := srt.PlaceItem(itemOf(*s))
		if p.Product != product {
			continue
		}
		kind := "ECS"
		if s.Kind == inventory.KindAppRunner {
			kind = "App Runner"
		}
		add(p.Env, sideItem{label: label(p, s.Name), kind: kind, svc: s, current: sameService(*s, target)})
		for _, ref := range s.Secrets {
			secretsBy[p.Env] = appendNew(secretsBy[p.Env], ref.ID)
		}
		if len(s.Secrets) > 0 {
			usersBy[p.Env] = append(usersBy[p.Env], *s)
		}
	}
	// Databases: the list, if read, then those named in settings.
	seen := map[string]bool{}
	addDB := func(name string, tags map[string]string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		if e, ok := envOf(name, tags); ok {
			add(e, sideItem{label: label(srt.Place(name, tags), name), kind: "RDS", order: 1, name: name})
		}
	}
	for _, d := range a.side.dbs {
		addDB(d.ID, d.Tags)
	}
	for _, d := range a.res.dbs {
		addDB(d.ID, d.Tags)
	}
	for _, s := range services {
		for _, h := range s.DBHosts {
			addDB(inventory.DatabaseName(h), nil)
		}
	}
	// Stacks: the open service's own, then any other naming the product.
	targetEnv := srt.PlaceItem(itemOf(target)).Env
	seenStack := map[string]bool{}
	addStack := func(st inventory.Stack, e groups.Env) {
		if seenStack[st.Name] {
			return
		}
		seenStack[st.Name] = true
		label := srt.Bare(st.Name)
		if rest, ok := strings.CutPrefix(label, product+"-"); ok {
			label = rest // in the product's column, its name adds nothing
		}
		add(e, sideItem{label: label, kind: "stack", order: 2, mark: a.stackMark(st.Status), name: st.Name})
	}
	if a.svc.stackFound {
		addStack(a.svc.stack, targetEnv)
	}
	for _, st := range a.side.stacks {
		if e, ok := envOf(st.Name, nil); ok {
			addStack(st, e)
		}
	}
	// Secrets: how many the product's services read, in each environment.
	for e, ids := range secretsBy {
		if len(ids) > 0 {
			byEnv[e] = append(byEnv[e], sideItem{label: "secrets", kind: strconv.Itoa(len(ids)), order: 3, env: e, users: usersBy[e]})
		}
	}
	if n < 2 {
		return product, nil, false
	}
	for e, items := range byEnv {
		// Services first, then databases, stacks, secrets; each by label.
		slices.SortStableFunc(items, func(x, y sideItem) int {
			if x.order != y.order {
				return x.order - y.order
			}
			return strings.Compare(x.label, y.label)
		})
		out = append(out, sideGroup{env: e, items: items})
	}
	slices.SortFunc(out, func(x, y sideGroup) int { return srt.Rank(x.env) - srt.Rank(y.env) })
	return product, out, true
}

// sideRows are the rows [ and ] move through, in the order shown: every
// row of the column, or on a narrow screen the services and databases the
// line shows. cur is the highlighted row.
func (a App) sideRows() (rows []sideItem, cur int) {
	_, gs, ok := a.productParts()
	if !ok {
		return nil, -1
	}
	wide := a.width >= sideWide
	open := 0
	for _, g := range gs {
		for _, it := range g.items {
			if !wide && it.order > 1 {
				continue
			}
			if it.current {
				open = len(rows)
			}
			rows = append(rows, it)
		}
	}
	cur = open
	if a.svc.sideMoved {
		cur = min(a.svc.sideAt, len(rows)-1)
	}
	return rows, cur
}

// moveSide moves the highlight up (-1) or down (+1), going round.
func (a App) moveSide(step int) App {
	rows, cur := a.sideRows()
	if len(rows) < 2 {
		a.svc.note = "Nothing else of this product to go to."
		return a
	}
	a.svc.sideAt, a.svc.sideMoved = (cur+step+len(rows))%len(rows), true
	return a
}

// openSide opens the highlighted row.
func (a App) openSide() (App, tea.Cmd) {
	rows, cur := a.sideRows()
	if cur < 0 {
		return a, nil
	}
	it := rows[cur]
	switch {
	case it.current:
		a.svc.note = "That is the service open now. [ ] move to another row."
		return a, nil
	case it.svc != nil:
		return a.openService(*it.svc, false)
	}
	kind := map[int]resKind{1: resDatabases, 2: resStacks, 3: resSecrets}[it.order]
	product, _, _ := a.productParts()
	a, cmd := a.openResources(kind)
	a.res.back, a.res.pick = true, it.name
	if kind == resSecrets {
		a.res.only = it.users
		if a.res.only == nil {
			a.res.only = []inventory.Service{}
		}
		a.res.scope = "read by " + product + " in " + strings.ToLower(envName(it.env))
	}
	return a, cmd
}

// envName is an environment for a heading, or "NO ENVIRONMENT".
func envName(e groups.Env) string {
	if e.Name == "" {
		return "NO ENVIRONMENT"
	}
	return e.Label()
}

// sideColumn is the product as a column of lines, sideWidth wide.
func (a App) sideColumn() []string {
	product, gs, ok := a.productParts()
	if !ok {
		return nil
	}
	out := []string{boldStyle.Render(ansi.Truncate("/ "+product, sideWidth, "…"))}
	rows, cur := a.sideRows()
	at := 0 // the row's place in rows
	for _, g := range gs {
		head := hintStyle.Render(envName(g.env))
		if g.env.Name != "" {
			head = a.colored(envName(g.env), envColors[g.env.Kind])
		}
		out = append(out, "", head)
		for _, it := range g.items {
			kind := hintStyle.Render(strings.ToLower(it.kind))
			room := sideWidth - 4 - lipgloss.Width(kind)
			text := ansi.Truncate(it.label, max(4, room), "…")
			line := text + strings.Repeat(" ", max(1, room-lipgloss.Width(text)+1)) + kind
			mark := "  "
			switch {
			case it.svc != nil:
				mark = a.stateMark(it.svc.State) + " "
			case it.mark != "":
				mark = it.mark + " "
			}
			pointer := " "
			if at == cur {
				pointer = a.colored("›", colorAccent)
			}
			if it.current {
				line = boldStyle.Render(text) + strings.Repeat(" ", max(1, room-lipgloss.Width(text)+1)) + kind
			}
			out = append(out, pointer+mark+line)
			at++
		}
	}
	if len(rows) > 1 {
		hint := "[ ] move"
		if cur >= 0 && !rows[cur].current {
			hint += " · enter open"
		}
		out = append(out, "", hintStyle.Render(hint))
	}
	return out
}

// sideStrip is the product on one line, for a narrow screen:
// "storefront · STAGING [api] web · PRODUCTION api web".
func (a App) sideStrip(width int) string {
	product, gs, ok := a.productParts()
	if !ok {
		return ""
	}
	parts := []string{boldStyle.Render(product)}
	rows, cur := a.sideRows()
	at := 0
	for _, g := range gs {
		var names []string
		for _, it := range g.items {
			if it.order > 1 {
				continue // stacks and secrets: the column only
			}
			name := it.label
			if it.current {
				name = "[" + name + "]"
			}
			switch {
			case at == cur:
				names = append(names, a.colored("›"+name, colorAccent))
			case it.current:
				names = append(names, boldStyle.Render(name))
			case it.svc == nil:
				names = append(names, hintStyle.Render(name))
			default:
				names = append(names, name)
			}
			at++
		}
		head := hintStyle.Render(envName(g.env))
		if g.env.Name != "" {
			head = a.colored(envName(g.env), envColors[g.env.Kind])
		}
		parts = append(parts, head+" "+strings.Join(names, " "))
	}
	line := strings.Join(parts, hintStyle.Render(" · "))
	hint := ""
	if len(rows) > 1 {
		hint = "  [ ] move"
		if cur >= 0 && !rows[cur].current {
			hint = "  enter open"
		}
		hint = hintStyle.Render(hint)
	}
	if lipgloss.Width(line)+lipgloss.Width(hint) <= width {
		return line + hint
	}
	return ansi.Truncate(line, width, "…")
}

// besideColumn puts the column left of the body's lines. A column taller
// than the body is cut, with "…" last.
func besideColumn(side []string, body string, height int) string {
	lines := strings.Split(body, "\n")
	n := max(len(lines), min(len(side), height))
	if len(side) > n {
		side = append(slices.Clone(side[:n-1]), hintStyle.Render("…"))
	}
	var b strings.Builder
	for i := range n {
		left := ""
		if i < len(side) {
			left = side[i]
		}
		right := ""
		if i < len(lines) {
			right = lines[i]
		}
		pad := strings.Repeat(" ", max(0, sideWidth-lipgloss.Width(left)))
		b.WriteString(left + pad + hintStyle.Render(" │ ") + right)
		if i < n-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

// appendNew appends s unless list has it.
func appendNew(list []string, s string) []string {
	if slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

// stackMark is a stack's health as a colored dot.
func (a App) stackMark(status string) string {
	switch inventory.StackHealth(status) {
	case inventory.HealthOK:
		return a.colored("●", colorGood)
	case inventory.HealthWorking:
		return a.colored("◐", colorInfo)
	case inventory.HealthWarn:
		return a.colored("▲", colorWarn)
	default:
		return a.colored("✘", colorBad)
	}
}
