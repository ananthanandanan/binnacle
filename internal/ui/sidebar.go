package ui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/groups"
	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/settings"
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
	// Databases: first those the product's services name in their
	// settings, whatever their names (a database named just "staging"
	// still belongs); then any other whose name or tags give the product.
	seen := map[string]bool{}
	dbTags := func(name string) map[string]string {
		if d, ok := a.findDB(name); ok {
			return d.Tags
		}
		return nil
	}
	addDB := func(name string, e groups.Env) {
		seen[name] = true
		p := srt.Place(name, dbTags(name))
		lbl := label(p, name)
		if p.Product == "" {
			lbl = "db" // its name is only an environment word
		}
		add(e, sideItem{label: lbl, kind: "RDS", order: 1, name: name})
	}
	for _, s := range services {
		p := srt.PlaceItem(itemOf(s))
		if p.Product != product {
			continue
		}
		for _, h := range s.DBHosts {
			name := inventory.DatabaseName(h)
			if name == "" || seen[name] {
				continue
			}
			e := srt.Place(name, dbTags(name)).Env
			if e.Name == "" {
				e = p.Env // the service that uses it says where it is
			}
			addDB(name, e)
		}
	}
	for _, list := range [][]inventory.Database{a.side.dbs, a.res.dbs} {
		for _, d := range list {
			if seen[d.ID] {
				continue
			}
			if e, ok := envOf(d.ID, d.Tags); ok {
				addDB(d.ID, e)
			}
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
		// The service's own stack: by its own name, else the service's
		// environment.
		e := srt.Place(a.svc.stack.Name, nil).Env
		if e.Name == "" {
			e = targetEnv
		}
		addStack(a.svc.stack, e)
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

// moveSide moves the highlight up (-1) or down (+1), going round. The
// right side follows it: a service opens at once; a database, stack, or
// the secrets show there, and enter opens their list.
func (a App) moveSide(step int) (App, tea.Cmd) {
	rows, cur := a.sideRows()
	if len(rows) < 2 {
		a.svc.note = "Nothing else of this product to go to."
		return a, nil
	}
	next := (cur + step + len(rows)) % len(rows)
	switch it := rows[next]; {
	case it.current:
		a.svc.sideMoved = false
	case it.svc != nil:
		return a.openService(*it.svc, false)
	default:
		a.svc.sideAt, a.svc.sideMoved, a.svc.offset = next, true, 0
	}
	return a, nil
}

// previewing is the row shown on the right instead of the service: a
// database, stack, or secrets row the highlight is on.
func (a App) previewing() (sideItem, bool) {
	if !a.svc.sideMoved {
		return sideItem{}, false
	}
	rows, cur := a.sideRows()
	if cur < 0 || rows[cur].svc != nil {
		return sideItem{}, false
	}
	return rows[cur], true
}

// openSide opens the highlighted row's list.
func (a App) openSide() (App, tea.Cmd) {
	it, ok := a.previewing()
	if !ok {
		a.svc.note = "[ ] pick a database, stack, or secrets row; enter then opens its list."
		return a, nil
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

// previewLines are the highlighted row's details, for the right side.
// They use only what was read already.
func (a App) previewLines(it sideItem, width int) []string {
	var out []string
	add := func(text string, style ...lipgloss.Style) {
		for _, l := range strings.Split(ansi.Wordwrap(text, width, ""), "\n") {
			if len(style) > 0 {
				l = style[0].Render(l)
			}
			out = append(out, l)
		}
	}
	env := a.colored(envName(it.env), envColors[it.env.Kind])
	if it.env.Name == "" {
		env = hintStyle.Render(envName(it.env))
	}
	switch it.order {
	case 1:
		d, found := a.findDB(it.name)
		kind := "instance"
		if d.Cluster {
			kind = "cluster of " + count(len(d.Members), "instance")
		}
		out = append(out, boldStyle.Render(it.name)+"  "+env, "RDS database · "+kind)
		if !found {
			out = append(out, "")
			add("Only its address is known, from a service's settings. Its details come from the database list, which was not read or could not be read.", hintStyle)
			break
		}
		section := func(title string) { out = append(out, "", boldStyle.Render(title)) }
		section("Database")
		size := d.Class
		if d.StorageGB > 0 {
			size += fmt.Sprintf(" · %d GB", d.StorageGB)
		}
		facts := [][2]string{
			{"Engine", strings.TrimSpace(d.Engine + " " + d.Version)},
			{"Status", d.Status},
			{"Size", strings.Trim(size, " ·")},
			{"Multi-AZ", yesNo(d.MultiAZ)},
			{"Encrypted", yesNo(d.Encrypted)},
			{"Public", yesNo(d.Public)},
		}
		if len(d.Hosts) > 0 {
			facts = append(facts, [2]string{"Address", fmt.Sprintf("%s:%d", d.Hosts[0], d.Port)})
		}
		out = append(out, a.pairs(facts)...)
		section("Used by")
		var users []inventory.Service
		for _, s := range a.home.snap.Services {
			if d.Uses(s) {
				users = append(users, s)
			}
		}
		if len(users) == 0 {
			add("  No service's plain settings name its address.", hintStyle)
		} else {
			add("  " + names(users))
		}
		out = append(out, "")
		add("Found by its address in plain settings. A service that reads the address from a secret (like AWS's standard database secret) does not show here.", hintStyle)
	case 2:
		st, found := a.findStack(it.name)
		out = append(out, boldStyle.Render(it.name)+"  "+env, "CloudFormation stack")
		if !found {
			break
		}
		out = append(out, "")
		facts := [][2]string{{"Status", a.healthText(st.Status)}, {"Made", ago(time.Now(), st.Created)}}
		if !st.Updated.IsZero() {
			facts = append(facts, [2]string{"Changed", ago(time.Now(), st.Updated)})
		}
		if st.Description != "" {
			facts = append(facts, [2]string{"About", st.Description})
		}
		if st.Nested {
			facts = append(facts, [2]string{"Made by", "another stack"})
		}
		out = append(out, a.pairs(facts)...)
		if st.Reason != "" {
			out = append(out, "")
			out = append(out, wrap("Why it failed: "+st.Reason, width, "  ", hintStyle)...)
		}
	case 3:
		product, _, _ := a.productParts()
		out = append(out, boldStyle.Render("Secrets read by "+product)+"  "+env, hintStyle.Render("Names and keys only, from the services' settings. No value is read."))
		out = append(out, a.secretRefLines(it, width)...)
	}
	return out
}

// secretRefLines list each secret the row's services read: its name, its
// store, and which service reads which keys. A secret from another
// environment or account is marked: that is often a mistake.
func (a App) secretRefLines(it sideItem, width int) []string {
	type use struct {
		ref   settings.Ref
		users []string
		keys  []string
	}
	var order []string
	uses := map[string]*use{}
	for _, s := range it.users {
		for _, r := range s.Secrets {
			u, ok := uses[r.ID]
			if !ok {
				u = &use{ref: r}
				uses[r.ID] = u
				order = append(order, r.ID)
			}
			u.users = appendNew(u.users, s.Name)
			if r.Key != "" {
				u.keys = appendNew(u.keys, r.Key)
			}
		}
	}
	srt := a.sorter()
	var out []string
	for _, id := range order {
		u := uses[id]
		line := "  " + u.ref.Name + hintStyle.Render(" · "+u.ref.Store)
		switch e := srt.Place(u.ref.Name, nil).Env; {
		case u.ref.Account != "" && u.ref.Account != a.ident.id.Account:
			line += " " + a.colored("from account "+u.ref.Account, colorWarn)
		case e.Name != "" && it.env.Name != "" && e != it.env:
			line += " " + a.colored(e.Name+"'s secret", envColors[e.Kind])
		}
		out = append(out, "", ansi.Truncate(line, width, "…"))
		detail := "read by " + strings.Join(u.users, ", ")
		if len(u.keys) > 0 {
			detail += " · keys " + strings.Join(u.keys, ", ")
		}
		out = append(out, wrap(detail, width, "    ", hintStyle)...)
	}
	return out
}

// findDB is the database with this name, from the lists read.
func (a App) findDB(name string) (inventory.Database, bool) {
	for _, list := range [][]inventory.Database{a.side.dbs, a.res.dbs} {
		for _, d := range list {
			if d.ID == name {
				return d, true
			}
		}
	}
	return inventory.Database{}, false
}

// findStack is the stack with this name, from the lists read.
func (a App) findStack(name string) (inventory.Stack, bool) {
	if a.svc.stackFound && a.svc.stack.Name == name {
		return a.svc.stack, true
	}
	for _, st := range a.side.stacks {
		if st.Name == name {
			return st, true
		}
	}
	return inventory.Stack{}, false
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
		if _, ok := a.previewing(); ok {
			hint += " · enter list"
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
		if _, ok := a.previewing(); ok {
			hint = "  enter list"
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
