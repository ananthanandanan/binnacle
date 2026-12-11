package ui

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/groups"
	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// WithConfig sets the .binnacle.yaml read at start. Without it, things are
// sorted by their tags and names alone.
func (a App) WithConfig(cfg groups.Config) App {
	a.cfg = cfg
	return a
}

// sortCache keeps the last Sorter made, since the screens sort every row on
// every redraw.
type sortCache struct {
	key string
	s   groups.Sorter
}

// sorter sorts the current profile's things into products and
// environments. It knows Home's services and any databases read, so a
// plain name can be guessed to be production when the same product is in
// staging.
func (a App) sorter() groups.Sorter {
	var items []groups.Item
	for _, s := range a.home.snap.Services {
		items = append(items, itemOf(s))
	}
	for _, d := range a.res.dbs {
		items = append(items, groups.Item{Name: d.ID, Tags: d.Tags})
	}
	var key strings.Builder
	key.WriteString(a.profile.Name + "\x00" + fmt.Sprintf("%+v guess=%v", a.cfg, a.cfg.Guessing()))
	for _, it := range items {
		key.WriteString("\x00" + it.Name + "@" + it.In)
		for _, k := range slices.Sorted(maps.Keys(it.Tags)) {
			key.WriteString("\x01" + k + "=" + it.Tags[k])
		}
	}
	if a.sorted != nil && a.sorted.key == key.String() && a.sorted.key != "" {
		return a.sorted.s
	}
	s := groups.New(a.cfg, a.profile.Name).With(items...)
	if a.sorted != nil {
		a.sorted.key, a.sorted.s = key.String(), s
	}
	return s
}

// placeOf is where a service goes.
func (a App) placeOf(s inventory.Service) groups.Place {
	return a.sorter().PlaceItem(itemOf(s))
}

// isProd reports whether a thing with this name and these tags is in
// production. It is true for everything in a production profile.
func (a App) isProd(name string, tags map[string]string) bool {
	return a.sorter().Place(name, tags).Env.Prod()
}

// profileProd reports whether the whole profile is production.
func (a App) profileProd() bool {
	e, ok := a.sorter().ProfileEnv()
	return ok && e.Prod()
}

// homeEnvs are the environments of the services on Home, in order, then
// the profile's own when none says one.
func (a App) homeEnvs() []groups.Env {
	s := a.sorter()
	var out []groups.Env
	unknown := false
	for _, svc := range a.home.snap.Services {
		e := s.PlaceItem(itemOf(svc)).Env
		if e.Name == "" {
			unknown = true
		} else if !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		if e, ok := s.ProfileEnv(); ok {
			out = append(out, e)
		}
		return out
	}
	slices.SortStableFunc(out, func(x, y groups.Env) int { return s.Rank(x) - s.Rank(y) })
	// Some services say no environment: never let the bar look complete.
	if unknown {
		out = append(out, unknownEnv)
	}
	return out
}

// unknownEnv is the badge for services whose environment is not known.
var unknownEnv = groups.Env{Name: "?", Kind: groups.KindUnknown}

// screenEnvs are the environments the top bar shows: the open service's on
// the screens about one service, else every one on Home.
func (a App) screenEnvs() []groups.Env {
	switch a.screen {
	case screenPicker:
		return nil
	case screenService, screenLogs, screenTasks, screenWatch:
		if p, ok := a.logsElsewhere(); ok {
			// Placed as that profile places it.
			if e := groups.New(a.cfg, p.Name).PlaceItem(itemOf(a.logs.service)).Env; e.Name != "" {
				return []groups.Env{e}
			}
			return nil
		}
		if e := a.placeOf(a.svc.target).Env; e.Name != "" {
			return []groups.Env{e}
		}
		return nil
	case screenChanges:
		if a.chg.service != "" {
			if e := a.placeOf(a.svc.target).Env; e.Name != "" {
				return []groups.Env{e}
			}
			return nil
		}
	}
	return a.homeEnvs()
}

// envColors are each kind's badge colors, light then dark background.
var envColors = map[groups.Kind][2]string{
	groups.KindProd:    {"#C92A2A", "#E03131"},
	groups.KindStaging: {"#E67700", "#F08C00"},
	groups.KindDev:     {"#2B8A3E", "#2F9E44"},
	groups.KindOther:   {"#1864AB", "#1971C2"},
	groups.KindUnknown: {"#495057", "#495057"},
}

// badge is an environment as a colored label. short cuts it to 4 letters,
// for a narrow screen.
func (a App) badge(e groups.Env, short bool) string {
	text := e.Label()
	if short && len(text) > 4 {
		text = text[:4]
	}
	c := envColors[e.Kind]
	bg := c[0]
	if a.isDark {
		bg = c[1]
	}
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(lipgloss.Color(bg)).Padding(0, 1).Render(text)
}

// badges are the screen's environments as labels, joined by a space; at
// most 4, then "+N".
func (a App) badges(short bool) string {
	envs := a.screenEnvs()
	var parts []string
	for i, e := range envs {
		if i == 4 {
			parts = append(parts, fmt.Sprintf("+%d", len(envs)-4))
			break
		}
		parts = append(parts, a.badge(e, short))
	}
	return strings.Join(parts, " ")
}

// groupsView is :groups: how each service on Home was sorted, and why.
type groupsView struct {
	cursor int
	note   string
	from   screen // where esc goes: the screen it was opened on
}

// openGroups shows :groups. It reads nothing: it sorts Home's list.
func (a App) openGroups() (App, tea.Cmd) {
	from := backTo(a.screen)
	if a.screen == screenGroups {
		from = a.grp.from // opened again from itself: the same way back
	}
	a.screen = screenGroups
	a.grp = groupsView{from: from}
	return a, nil
}

func (a App) updateGroups(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	v := &a.grp
	v.note = ""
	n := len(a.home.snap.Services)
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "esc":
		a.screen = v.from
	case "up", "k":
		v.cursor = max(0, v.cursor-1)
	case "down", "j":
		v.cursor = min(max(0, n-1), v.cursor+1)
	case "home", "g":
		v.cursor = 0
	case "end", "G":
		v.cursor = max(0, n-1)
	case "enter":
		if n > 0 {
			return a.openService(a.home.snap.Services[v.cursor], false)
		}
	}
	return a, nil
}

// envText is an environment in its badge color, or "–".
func (a App) envText(e groups.Env) string {
	if e.Name == "" {
		return hintStyle.Render("–")
	}
	c := envColors[e.Kind]
	if e.Kind == groups.KindUnknown {
		return e.Name
	}
	return a.colored(e.Name, c)
}

// groupsBody is :groups below the top bar.
func (a App) groupsBody() string {
	v := a.grp
	width := max(a.width, 20) - 4 // 4 is the body padding
	head := boldStyle.Render("How services are sorted")
	from := "No " + groups.FileName + ": sorted by AWS tags, then names."
	if a.cfg.Path != "" {
		from = "Config " + a.cfg.Path + ", then AWS tags, then names."
	}
	var below []string
	services := a.home.snap.Services
	if len(services) > 0 {
		s := services[min(v.cursor, len(services)-1)]
		p := a.placeOf(s)
		why := []string{"product from " + orDash(p.ProductFrom), "environment from " + orDash(p.EnvFrom)}
		if p.Part != "" {
			why = append(why, "part from "+p.PartFrom)
		}
		wrapped := strings.Split(ansi.Wordwrap(s.Name+" · "+strings.Join(why, " · "), width, ""), "\n")
		below = append(below, "")
		for i, l := range wrapped {
			if i == 0 && strings.HasPrefix(l, s.Name) {
				l = boldStyle.Render(s.Name) + hintStyle.Render(l[len(s.Name):])
			} else {
				l = hintStyle.Render(l)
			}
			below = append(below, l)
		}
		if len(s.Tags) > 0 {
			var keys []string
			for k := range s.Tags {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			var tags []string
			for _, k := range keys {
				tags = append(tags, k+"="+s.Tags[k])
			}
			below = append(below, hintStyle.Render(ansi.Truncate("Tags: "+strings.Join(tags, ", "), width, "…")))
		}
	}
	fix := "Wrong? Tag it in AWS (Environment, Application, Component) or add a rule to " + groups.FileName + ": see docs/config.md."
	if len(services) > 0 {
		switch p := a.placeOf(services[min(v.cursor, len(services)-1)]); {
		case p.Guessed():
			fix = "A guess: the same product is in staging, and production names are often plain. To be sure, tag it Environment=production, or set unmarked: production in " + groups.FileName + ". If plain names are not production for you, set guess: false."
		case p.Env.Name == "" && !a.cfg.Guessing():
			fix = "No environment: its name, tags, and profile say none, and guess: false in " + groups.FileName + " turns off the guess. Tag it in AWS, or set unmarked: in " + groups.FileName + "."
		}
	}
	below = append(below, strings.Split(hintStyle.Render(ansi.Wordwrap(fix, width, "")), "\n")...)
	below = append(below, "", hintStyle.Render(ansi.Truncate("enter open service · esc back · ? help · q quit", width, "…")))

	var b strings.Builder
	b.WriteString(ansi.Truncate(head, width, "…") + "\n")
	b.WriteString(hintStyle.Render(ansi.Truncate(from, width, "…")) + "\n\n")
	if len(services) == 0 {
		b.WriteString(hintStyle.Render("  No services on Home to sort.") + "\n")
	} else {
		var rows [][]string
		for _, s := range services {
			p := a.placeOf(s)
			from := p.EnvFrom
			from, _, _ = strings.Cut(from, " (")
			if p.Guessed() {
				from = "guess, see below"
			}
			rows = append(rows, []string{s.Name, orDash(p.Product), a.envText(p.Env), orDash(p.Part), orDash(from)})
		}
		room := max(2, a.height-1-2-3-1-lipglossHeight(below)) // top bar, padding, title lines, header
		b.WriteString(table([]string{"SERVICE", "PRODUCT", "ENV", "PART", "ENV FROM"}, rows, min(v.cursor, len(rows)-1), room, width, a.colored("› ", colorAccent)))
	}
	b.WriteString(strings.Join(below, "\n"))
	return b.String()
}

// itemOf is a service for the sorter: its name, tags, and cluster.
func itemOf(s inventory.Service) groups.Item {
	return groups.Item{Name: s.Name, Tags: s.Tags, In: s.Cluster}
}
