package ui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/groups"
	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// The Service screen shows the open service's product: its other services
// and its databases, by environment. On a wide screen it is a column on the
// left; on a narrow one, a line at the top. [ and ] go to the product's
// previous and next service. It reads nothing new: it uses Home's list,
// service settings, and the database list if :databases was read.

const (
	sideWide  = 100 // from this width, the product shows as a column
	sideWidth = 26  // the column's width
)

// sideItem is one thing of the product.
type sideItem struct {
	label   string             // its part, like api, or its name
	kind    string             // like ECS or RDS
	svc     *inventory.Service // nil for a database
	current bool               // the open service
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
	product = srt.Place(target.Name, target.Tags).Product
	if product == "" {
		return "", nil, false
	}
	byEnv := map[groups.Env][]sideItem{}
	n := 0
	add := func(e groups.Env, it sideItem) {
		byEnv[e] = append(byEnv[e], it)
		n++
	}
	label := func(p groups.Place, name string) string {
		if p.Part != "" {
			return p.Part
		}
		return name
	}
	services := a.home.snap.Services
	for i := range services {
		s := &services[i]
		p := srt.Place(s.Name, s.Tags)
		if p.Product != product {
			continue
		}
		kind := "ECS"
		if s.Kind == inventory.KindAppRunner {
			kind = "App Runner"
		}
		add(p.Env, sideItem{label: label(p, s.Name), kind: kind, svc: s, current: sameService(*s, target)})
	}
	// Databases: the list, if read, then those named in settings.
	seen := map[string]bool{}
	addDB := func(name string, tags map[string]string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		if p := srt.Place(name, tags); p.Product == product {
			add(p.Env, sideItem{label: label(p, name), kind: "RDS"})
		}
	}
	for _, d := range a.res.dbs {
		addDB(d.ID, d.Tags)
	}
	for _, s := range services {
		for _, h := range s.DBHosts {
			addDB(inventory.DatabaseName(h), nil)
		}
	}
	if n < 2 {
		return product, nil, false
	}
	for e, items := range byEnv {
		// Services first, then databases; each by label.
		slices.SortStableFunc(items, func(x, y sideItem) int {
			if (x.svc == nil) != (y.svc == nil) {
				if x.svc == nil {
					return 1
				}
				return -1
			}
			return strings.Compare(x.label, y.label)
		})
		out = append(out, sideGroup{env: e, items: items})
	}
	slices.SortFunc(out, func(x, y sideGroup) int { return srt.Rank(x.env) - srt.Rank(y.env) })
	return product, out, true
}

// productServices are the product's services in the order shown, and the
// open one's index (-1 when it is not among them).
func (a App) productServices() ([]inventory.Service, int) {
	_, gs, ok := a.productParts()
	if !ok {
		return nil, -1
	}
	var out []inventory.Service
	cur := -1
	for _, g := range gs {
		for _, it := range g.items {
			if it.svc == nil {
				continue
			}
			if it.current {
				cur = len(out)
			}
			out = append(out, *it.svc)
		}
	}
	return out, cur
}

// stepProduct opens the product's previous (-1) or next (+1) service,
// going round.
func (a App) stepProduct(step int) (App, tea.Cmd) {
	list, cur := a.productServices()
	if len(list) < 2 {
		a.svc.note = "No other service of this product on Home."
		return a, nil
	}
	if cur < 0 {
		cur = 0
	}
	next := (cur + step + len(list)) % len(list)
	return a.openService(list[next], false)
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
			if it.svc != nil {
				mark = a.stateMark(it.svc.State) + " "
			}
			if it.current {
				out = append(out, a.colored("›", colorAccent)+mark+boldStyle.Render(text)+strings.Repeat(" ", max(1, room-lipgloss.Width(text)+1))+kind)
			} else {
				out = append(out, " "+mark+line)
			}
		}
	}
	if list, _ := a.productServices(); len(list) > 1 {
		out = append(out, "", hintStyle.Render("[ ] previous, next"))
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
	for _, g := range gs {
		var names []string
		for _, it := range g.items {
			switch {
			case it.current:
				names = append(names, a.colored("["+it.label+"]", colorAccent))
			case it.svc == nil:
				names = append(names, hintStyle.Render(it.label))
			default:
				names = append(names, it.label)
			}
		}
		head := hintStyle.Render(envName(g.env))
		if g.env.Name != "" {
			head = a.colored(envName(g.env), envColors[g.env.Kind])
		}
		parts = append(parts, head+" "+strings.Join(names, " "))
	}
	line := strings.Join(parts, hintStyle.Render(" · "))
	hint := ""
	if list, _ := a.productServices(); len(list) > 1 {
		hint = hintStyle.Render("  [ ] switch")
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
