package ui

import (
	"context"
	"fmt"
	"maps"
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
// its databases, logins, files, websites, stacks, and secrets, by
// environment. On a wide screen it is
// a column on the left; on a narrow one, a line at the top. [ and ] move a
// highlight through its rows, and enter opens the highlighted one: a
// service on its Service screen, a database, stack, or secrets on their
// list with it picked, from where esc comes back. It uses Home's list (each
// service's settings name its secrets and database hosts), and reads the
// databases, stacks, logins, files, and websites once per profile and
// region, in the background (all free but S3's list of buckets, which costs
// a fraction of a cent), and which of those the product's stacks made.

// sideData are the databases, stacks, and parts read for the product
// column and the Home grid.
type sideData struct {
	key     string // profile and region they were read for
	loading bool
	dbs     []inventory.Database
	stacks  []inventory.Stack
	parts   []inventory.Part
	// exports are the CloudFormation exports; imports, for each export
	// that names a database, the stacks importing it.
	exports []inventory.Export
	imports map[string][]string
	// made are the parts each stack made, for the stacks read so far;
	// asked are the stacks asked about.
	made  map[string][]inventory.StackPart
	asked map[string]bool
}

// sideMsg is the answer to reading them.
type sideMsg struct {
	key     string
	dbs     []inventory.Database
	stacks  []inventory.Stack
	parts   []inventory.Part
	exports []inventory.Export
	imports map[string][]string
}

// madeMsg is the answer to which parts some stacks made.
type madeMsg struct {
	key  string
	made map[string][]inventory.StackPart
}

// sideCmd reads the databases and stacks, unless they were read for this
// profile and region already. fresh reads them again. An error leaves the
// lists empty: they only add rows.
func (a App) sideCmd(fresh bool) (App, tea.Cmd) {
	key := a.profile.Name + "@" + a.profile.Region
	if (a.side.key == key && !fresh) || (a.rf.dbs == nil && a.rf.stacks == nil && a.rf.parts == nil && a.rf.exports == nil) {
		return a, nil
	}
	a.side = sideData{key: key, loading: true}
	profile, pin, rf, buckets := a.profile.Name, a.pin(), a.rf, a.cfg.ListsBuckets()
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		ctx = pin.ctx(cacheContext(ctx, fresh), profile)
		if !buckets {
			ctx = inventory.WithoutBuckets(ctx) // buckets: false: no billed S3 list
		}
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
		if rf.parts != nil {
			wg.Go(func() {
				if l, err := rf.parts(ctx, profile); err == nil {
					msg.parts = l.Parts
				}
			})
		}
		if rf.exports != nil {
			wg.Go(func() {
				if l, err := rf.exports(ctx, profile); err == nil {
					msg.exports = l
				}
			})
		}
		wg.Wait()
		// Who imports each export that names a database: one free call
		// each, for those only (most exports are networks and roles).
		if rf.imports != nil {
			var mu sync.Mutex
			slots := make(chan struct{}, 4)
			msg.imports = map[string][]string{}
			for _, e := range msg.exports {
				if !slices.ContainsFunc(msg.dbs, e.Names) {
					continue
				}
				wg.Go(func() {
					slots <- struct{}{}
					defer func() { <-slots }()
					if stacks, err := rf.imports(ctx, profile, e.Name); err == nil {
						mu.Lock()
						msg.imports[e.Name] = stacks
						mu.Unlock()
					}
				})
			}
			wg.Wait()
		}
		return msg
	}
}

// madeCmd reads which parts some stacks made, for the stacks not asked
// about yet: on the Service screen, the open product's stacks; on Home,
// the stacks whose names give a product on it. Each stack is one free
// call.
func (a App) madeCmd() (App, tea.Cmd) {
	if a.rf.stackPt == nil || a.side.key == "" {
		return a, nil
	}
	var names []string
	// The stacks importing a database's export: they link it to the
	// services they made.
	for _, export := range slices.Sorted(maps.Keys(a.side.imports)) {
		for _, st := range a.side.imports[export] {
			if !a.side.asked[st] && !slices.Contains(names, st) {
				names = append(names, st)
			}
		}
	}
	switch a.screen {
	case screenService:
		_, gs, _ := a.productParts()
		for _, g := range gs {
			for _, it := range g.items {
				if it.order == rowStack && !a.side.asked[it.name] {
					names = append(names, it.name)
				}
			}
		}
	case screenHome:
		srt := a.sorter()
		products := map[string]bool{}
		for _, s := range a.home.snap.Services {
			if p := srt.PlaceItem(itemOf(s)).Product; p != "" {
				products[p] = true
			}
		}
		for _, st := range a.side.stacks {
			if st.Nested || a.side.asked[st.Name] {
				continue
			}
			p := srt.Place(st.Name, nil).Product
			if !products[p] {
				for product := range products {
					if groups.Mentions(st.Name, product) {
						p = product
					}
				}
			}
			if products[p] {
				names = append(names, st.Name)
			}
		}
	}
	if len(names) == 0 {
		return a, nil
	}
	asked := maps.Clone(a.side.asked)
	if asked == nil {
		asked = map[string]bool{}
	}
	for _, n := range names {
		asked[n] = true
	}
	a.side.asked = asked
	key, profile, pin, of := a.side.key, a.profile.Name, a.pin(), a.rf.stackPt
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		ctx = pin.ctx(ctx, profile)
		msg := madeMsg{key: key, made: map[string][]inventory.StackPart{}}
		var mu sync.Mutex
		var wg sync.WaitGroup
		slots := make(chan struct{}, 4) // CloudFormation allows a few calls a second
		for _, n := range names {
			wg.Go(func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				made, err := of(ctx, profile, n)
				if err != nil {
					return // the stack still shows; only its parts are unknown
				}
				mu.Lock()
				msg.made[n] = made
				mu.Unlock()
			})
		}
		wg.Wait()
		return msg
	}
}

// loadedMade keeps the answer to madeCmd.
func (a App) loadedMade(msg madeMsg) App {
	if msg.key != a.side.key {
		return a
	}
	made := maps.Clone(a.side.made)
	if made == nil {
		made = map[string][]inventory.StackPart{}
	}
	maps.Copy(made, msg.made)
	a.side.made = made
	return a
}

const (
	sideWide  = 100 // from this width, the product shows as a column
	sideWidth = 26  // the column's width
)

// The kinds of row, in the order they show in an environment.
const (
	rowService = iota
	rowDB
	rowPart // a login, files, or website
	rowStack
	rowSecrets
)

// sideItem is one thing of the product.
type sideItem struct {
	label   string             // its part, like api, or its name without environment words
	kind    string             // like ECS or RDS, or the count of secrets
	svc     *inventory.Service // nil for anything but a service
	order   int                // rowService, rowDB, and so on
	mark    string             // a status mark, for a stack
	current bool               // the open service
	name    string             // a database's or stack's full name
	env     groups.Env
	users   []inventory.Service // for secrets: the services that read them
	part    inventory.Part      // for a login, files, or website
	gap     bool                // a db? row: users read a database address from a secret nothing links
	maybe   []string            // a db? row: databases named like the product that nothing links
	via     string              // for one: the stack that made it, if that is how it was found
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
		add(e, sideItem{label: lbl, kind: "RDS", order: rowDB, name: name})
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
	// Then those linked another way: by their own secret, the same stack,
	// a stack export, or the stack that made their secret.
	w := a.wiring()
	for _, d := range a.allDBs() {
		for _, s := range services {
			if seen[d.ID] {
				break
			}
			p := srt.PlaceItem(itemOf(s))
			if p.Product != product {
				continue
			}
			if _, ok := w.Uses(d, s); ok {
				e := srt.Place(d.ID, d.Tags).Env
				if e.Name == "" {
					e = p.Env
				}
				addDB(d.ID, e)
			}
		}
	}
	// A service that reads a database's address from a secret, with no
	// database linked: a "db?" row says so, instead of showing nothing.
	gapUsers := map[groups.Env][]inventory.Service{}
	for _, s := range services {
		p := srt.PlaceItem(itemOf(s))
		if p.Product != product || len(s.DBSecrets) == 0 || len(s.DBHosts) > 0 {
			continue
		}
		linked := false
		for _, d := range a.allDBs() {
			if _, ok := w.Uses(d, s); ok {
				linked = true
				break
			}
		}
		if !linked {
			gapUsers[p.Env] = append(gapUsers[p.Env], s)
		}
	}
	// Databases only named like the product: a row of their own, or, when
	// the product has a db?, named there as maybe the one, since nothing
	// links them either.
	var maybe []string
	for _, d := range a.allDBs() {
		if seen[d.ID] {
			continue
		}
		if e, ok := envOf(d.ID, d.Tags); ok {
			if len(gapUsers) > 0 {
				maybe = append(maybe, d.ID)
				continue
			}
			addDB(d.ID, e)
		}
	}
	for e, users := range gapUsers {
		add(e, sideItem{label: "db?", kind: "secret", order: rowDB, gap: true, users: users, maybe: maybe})
	}

	// Stacks: the open service's own, then any other naming the product.
	targetEnv := srt.PlaceItem(itemOf(target)).Env
	stackEnv := map[string]groups.Env{}
	var stackNames []string
	addStack := func(st inventory.Stack, e groups.Env) {
		if _, ok := stackEnv[st.Name]; ok {
			return
		}
		stackEnv[st.Name] = e
		stackNames = append(stackNames, st.Name)
		label := srt.Bare(st.Name)
		if rest, ok := strings.CutPrefix(label, product+"-"); ok {
			label = rest // in the product's column, its name adds nothing
		}
		add(e, sideItem{label: label, kind: "stack", order: rowStack, mark: a.stackMark(st.Status), name: st.Name})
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
	// Logins, files, and websites: first those the product's stacks made,
	// in the stack's environment unless their own name or tags say one;
	// then any other whose name or tags give the product.
	seenPart := map[string]bool{}
	addPart := func(pt inventory.Part, e groups.Env, via string) {
		key := string(pt.Kind) + "/" + pt.ID + "/" + pt.Branch
		if seenPart[key] {
			return
		}
		seenPart[key] = true
		add(e, sideItem{label: partLabel(srt, pt, product), kind: pt.Kind.Service(), order: rowPart, name: pt.Name, part: pt, via: via})
	}
	for _, st := range stackNames {
		for _, made := range a.side.made[st] {
			for _, pt := range a.side.parts {
				if !made.Made(pt) {
					continue
				}
				e := srt.Place(pt.PlaceName(), pt.Tags).Env
				if e.Name == "" {
					e = stackEnv[st]
				}
				addPart(pt, e, st)
			}
		}
	}
	for _, pt := range a.side.parts {
		if e, ok := envOf(pt.PlaceName(), pt.Tags); ok {
			addPart(pt, e, "")
		}
	}
	// Secrets: how many the product's services read, in each environment.
	for e, ids := range secretsBy {
		if len(ids) > 0 {
			byEnv[e] = append(byEnv[e], sideItem{label: "secrets", kind: strconv.Itoa(len(ids)), order: rowSecrets, env: e, users: usersBy[e]})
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
			if !wide && it.order > rowDB {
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
		// Moving through the column is not going somewhere new: the
		// service it opens takes this one's place, and its way back.
		from, prev := a.svc.from, a.svc.prev
		a, cmd := a.openService(*it.svc, false)
		a.svc.from, a.svc.prev = from, prev
		return a, cmd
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
	if it.order == rowPart {
		a.svc.note = "Logins, files, and websites have no list of their own yet: the right side shows what was read."
		return a, nil
	}
	if it.gap {
		a.svc.note = "No database is linked yet: the right side says why."
		return a, nil
	}
	kind := map[int]resKind{rowDB: resDatabases, rowStack: resStacks, rowSecrets: resSecrets}[it.order]
	product, _, _ := a.productParts()
	a, cmd := a.openResources(kind)
	a.res.pick = it.name
	if kind == resSecrets {
		a.res.only = it.users
		if a.res.only == nil {
			a.res.only = []inventory.Service{}
		}
		a.res.scope = "read by " + product + " in " + envWords(it.env)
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
	case rowDB:
		if it.gap {
			out = append(out, a.gapLines(it, env, width)...)
			break
		}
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
		links := a.wiring().Users(d, a.home.snap.Services)
		if len(links) == 0 {
			add("  No service found using it.", hintStyle)
		}
		for _, l := range links {
			out = append(out, ansi.Truncate("  "+l.Service.Name+hintStyle.Render(" · "+l.Text()), width, "…"))
		}
		out = append(out, "")
		add("Found by its address in plain settings, its RDS secret, the same CloudFormation stack, a stack export, or the stack that made a secret the service reads. No secret value is read, so a service that reads the address from another secret, outside CloudFormation, does not show here.", hintStyle)
	case rowPart:
		out = append(out, a.partLines(it, env, width)...)
	case rowStack:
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
	case rowSecrets:
		product, _, _ := a.productParts()
		out = append(out, boldStyle.Render("Secrets read by "+product)+"  "+env, hintStyle.Render("Names and keys only, from the services' settings. No value is read."))
		out = append(out, a.secretRefLines(it, width)...)
	}
	return out
}

// gapLines explain a db? row: which services read a database address
// from which secret, and why no database could be linked.
func (a App) gapLines(it sideItem, env string, width int) []string {
	out := []string{boldStyle.Render("Database not found") + "  " + env,
		"These read a database's address from a secret:", ""}
	for _, s := range it.users {
		for _, ds := range s.DBSecrets {
			from := ds.From.ShortName()
			if ds.From.Key != "" {
				from += ", key " + ds.From.Key
			}
			out = append(out, ansi.Truncate("  "+s.Name+hintStyle.Render(" · "+ds.Setting+" from "+from), width, "…"))
		}
	}
	out = append(out, "")
	out = append(out, wrap("Binnacle does not read secret values on its own, and nothing else links these services to a database: not a plain setting, the database's RDS secret, a stack that made both, or a stack export (imported by the service's stack, or by the stack that made the secret).", width, "", hintStyle)...)
	out = append(out, "")
	out = append(out, wrap("Any of those would link it. A database made by hand, or a secret filled in by hand, leaves no trail to follow.", width, "", hintStyle)...)
	if len(it.maybe) > 0 {
		out = append(out, "", "Named like this product, but nothing links it:")
		for _, id := range it.maybe {
			out = append(out, ansi.Truncate("  "+id, width, "…"))
		}
		out = append(out, wrap("It may be the one. :databases shows it.", width, "", hintStyle)...)
	}
	return out
}

// partLabel is a login's, files', or website's label in its product: its
// name without the product and environment words, or its kind ("login")
// when that leaves nothing, or when its name does not say the product
// (like a name a stack made up).
func partLabel(srt groups.Sorter, pt inventory.Part, product string) string {
	if !groups.Mentions(pt.Name, product) && srt.Place(pt.Name, pt.Tags).Product != product {
		return string(pt.Kind)
	}
	// The product's name, wherever it is in the name: in its own column
	// it adds nothing ("acme-storefront-images" is "acme-images").
	label := "-" + srt.Bare(pt.Name) + "-"
	label = strings.Trim(strings.ReplaceAll(label, "-"+product+"-", "-"), "-")
	if label == "" {
		return string(pt.Kind)
	}
	return label
}

// partLines are a login's, files', or website's details: what was read
// with the list, and how it was found to be the product's.
func (a App) partLines(it sideItem, env string, width int) []string {
	pt := it.part
	what := map[inventory.PartKind]string{
		inventory.PartLogin: "Cognito user pool · sign-in for the product's users",
		inventory.PartFiles: "S3 bucket · files",
		inventory.PartSite:  "Amplify app · website",
	}[pt.Kind]
	out := []string{boldStyle.Render(pt.Name) + "  " + env, what, ""}
	now := time.Now()
	var facts [][2]string
	switch pt.Kind {
	case inventory.PartLogin:
		facts = append(facts, [2]string{"Pool ID", pt.ID})
	case inventory.PartSite:
		if pt.Branch != "" {
			b := pt.Branch
			if pt.Stage != "" {
				b += " (stage " + strings.ToLower(pt.Stage) + ")"
			}
			facts = append(facts, [2]string{"Branch", b})
		}
		if pt.URL != "" {
			facts = append(facts, [2]string{"Address", pt.URL})
		}
		if pt.Repo != "" {
			facts = append(facts, [2]string{"Source", pt.Repo})
		}
		facts = append(facts, [2]string{"App ID", pt.ID})
	}
	if !pt.Created.IsZero() {
		facts = append(facts, [2]string{"Made", ago(now, pt.Created)})
	}
	if !pt.Updated.IsZero() && pt.Updated.After(pt.Created.Add(time.Minute)) {
		facts = append(facts, [2]string{"Changed", ago(now, pt.Updated)})
	}
	out = append(out, a.pairs(facts)...)
	out = append(out, "")
	found := "Its name or tags give the product."
	if it.via != "" {
		found = "Made by the stack " + it.via + ", which is the product's."
	}
	out = append(out, wrap(found+" Read from the list only: its settings and contents are not read.", width, "", hintStyle)...)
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

// allDBs are the databases read, by Home and by :databases, each once.
func (a App) allDBs() []inventory.Database {
	var out []inventory.Database
	seen := map[string]bool{}
	for _, list := range [][]inventory.Database{a.side.dbs, a.res.dbs} {
		for _, d := range list {
			if !seen[d.ID] {
				seen[d.ID] = true
				out = append(out, d)
			}
		}
	}
	return out
}

// wiring is what the stacks read say about which service uses which
// database. The open service's own stack counts too: it was found from
// the service.
func (a App) wiring() inventory.Wiring {
	made := a.side.made
	if a.screen == screenService && a.svc.stackFound && a.svc.target.ARN != "" {
		made = maps.Clone(made)
		if made == nil {
			made = map[string][]inventory.StackPart{}
		}
		st := a.svc.stack.Name
		made[st] = append(slices.Clone(made[st]), inventory.StackPart{Kind: inventory.PartService, ID: a.svc.target.ARN})
	}
	return inventory.Wiring{Made: made, Exports: a.side.exports, Imports: a.side.imports}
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

// envName is an environment for a heading, or "NO ENV": the one way the
// screens say it (the top bar's badge is "?").
func envName(e groups.Env) string {
	if e.Name == "" {
		return "NO ENV"
	}
	return e.Label()
}

// envWords is an environment in a sentence: "staging", or "no
// environment".
func envWords(e groups.Env) string {
	if e.Name == "" {
		return "no environment"
	}
	return strings.ToLower(e.Label())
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
		if it, ok := a.previewing(); ok && it.order != rowPart && !it.gap {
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
			if it.order > rowDB {
				continue // the rest: the column only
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
		if len(names) == 0 {
			continue // only stacks or secrets here: the column shows them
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
		if it, ok := a.previewing(); ok && it.order != rowPart && !it.gap {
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
		return a.colored("◐", colorWarn)
	case inventory.HealthWarn:
		return a.colored("▲", colorWarn)
	default:
		return a.colored("✘", colorBad)
	}
}
