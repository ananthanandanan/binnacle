package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/awsid"
	"github.com/ananthanandanan/binnacle/internal/groups"
	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/secrets"
	"github.com/ananthanandanan/binnacle/internal/settings"
)

// acrossTimeout is how long reading the app in every profile may take.
const acrossTimeout = 60 * time.Second

// acrossView is the every-environment view: one app's settings in every
// profile, one column each, with equal values given the same letter.
type acrossView struct {
	gen      int // counts loads, so an old answer is ignored
	loading  bool
	app      string // the service it was opened from
	cols     []acrossCol
	skipped  []string // profiles that could not be read, with why
	missing  []string // profiles with no service of this app
	err      error
	rows     []settings.Spread
	hideSame bool
	at       int // the picked row, counted in shownRows
	first    int // the first column shown, when they do not all fit
	note     string

	asking  []secrets.Need // the secrets v will read, while it asks y or n
	waiting bool
	found   secrets.Found // what reading gave; nil before v
	read    int
}

// acrossCol is one service of the app, in one profile.
type acrossCol struct {
	profile string
	service inventory.Service
	detail  inventory.Detail
	env     groups.Env // its environment, sorted the way Home sorts
	envFrom string     // where env came from, like "name" or "profile"
	label   string     // the column title
}

// appKey is what makes services in other profiles the same app as the
// open one: the same product and part, sorted the way Home sorts them, so
// the config file's words and products count. With no product, only the
// same name matches.
type appKey struct {
	name, product, part string
	cfg                 groups.Config
}

// appKeyOf is the app the service s belongs to.
func (a App) appKeyOf(s inventory.Service) appKey {
	p := a.sorter().PlaceItem(itemOf(s))
	return appKey{name: s.Name, product: p.Product, part: p.Part, cfg: a.cfg}
}

// matches returns the services in snap, read with profile, that are this
// app, each with where it was placed, dev first.
func (k appKey) matches(profile string, snap inventory.Snapshot) ([]inventory.Service, []groups.Place) {
	items := make([]groups.Item, len(snap.Services))
	for i, s := range snap.Services {
		items[i] = itemOf(s)
	}
	srt := groups.New(k.cfg, profile).With(items...)
	type match struct {
		s inventory.Service
		p groups.Place
	}
	var found []match
	for _, s := range snap.Services {
		p := srt.PlaceItem(itemOf(s))
		same := strings.EqualFold(s.Name, k.name)
		if k.product != "" {
			same = same || (p.Product == k.product && p.Part == k.part)
		}
		if same {
			found = append(found, match{s, p})
		}
	}
	slices.SortStableFunc(found, func(x, y match) int { return srt.Rank(x.p.Env) - srt.Rank(y.p.Env) })
	services, places := make([]inventory.Service, len(found)), make([]groups.Place, len(found))
	for i, m := range found {
		services[i], places[i] = m.s, m.p
	}
	return services, places
}

// acrossMsg is the app as found in every profile.
type acrossMsg struct {
	gen     int
	cols    []acrossCol
	skipped []string
	missing []string
	err     error
}

// acrossSecretsMsg is what reading the secrets on the view gave.
type acrossSecretsMsg struct {
	gen   int
	found secrets.Found
	read  int
}

// openAcross shows the every-environment view for the open service and
// reads it in every profile. fresh skips the cache, for r.
func (a App) openAcross(fresh bool) (App, tea.Cmd) {
	a.screen = screenAcross
	gen := a.across.gen + 1
	app, key := a.svc.target.Name, a.appKeyOf(a.svc.target)
	a.across = acrossView{gen: gen, loading: true, app: app, hideSame: true}
	list, describe, profiles := a.pin().list(a.home.list), a.pin().describe(a.svc.describe), a.profileNames()
	return a, func() tea.Msg {
		if list == nil || describe == nil {
			return acrossMsg{gen: gen, err: errNoAWS}
		}
		ctx, cancel := context.WithTimeout(context.Background(), acrossTimeout)
		defer cancel()
		cols, skipped, missing := findEverywhere(cacheContext(ctx, fresh), profiles, key, list, describe)
		return acrossMsg{gen: gen, cols: cols, skipped: skipped, missing: missing}
	}
}

// errNoAWS is for when the app was started without AWS calls, as in tests.
var errNoAWS = errors.New("reading services is turned off")

// findEverywhere reads every profile's services, at most 5 profiles at a
// time, and describes each service of the app. Columns keep the profiles'
// order, and within a profile go dev first.
func findEverywhere(ctx context.Context, profiles []string, app appKey,
	list inventory.ListFunc, describe inventory.DetailFunc) (cols []acrossCol, skipped, missing []string) {
	type found struct {
		cols    []acrossCol
		skipped []string
		none    bool
	}
	per := make([]found, len(profiles))
	slots := make(chan struct{}, 5)
	var wg sync.WaitGroup
	for i, p := range profiles {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			snap, err := list(ctx, p)
			if err != nil {
				per[i].skipped = append(per[i].skipped, p+" ("+shortError(err)+")")
				return
			}
			matches, places := app.matches(p, snap)
			per[i].none = len(matches) == 0
			for j, s := range matches {
				d, err := describe(ctx, p, s)
				if err != nil {
					per[i].skipped = append(per[i].skipped, p+" "+s.Name+" ("+shortError(err)+")")
					continue
				}
				per[i].cols = append(per[i].cols, acrossCol{profile: p, service: s, detail: d, env: places[j].Env, envFrom: places[j].EnvFrom})
			}
		})
	}
	wg.Wait()
	for i, f := range per {
		cols = append(cols, f.cols...)
		skipped = append(skipped, f.skipped...)
		if f.none {
			missing = append(missing, profiles[i])
		}
	}
	labelColumns(cols)
	return cols, skipped, missing
}

// shortError is an error in a few words.
func shortError(err error) string {
	var e *awsid.Error
	if errors.As(err, &e) {
		return strings.ToLower(e.Summary)
	}
	line, _, _ := strings.Cut(err.Error(), "\n")
	return line
}

// labelColumns names each column as briefly as tells them apart: its
// environment ("staging"), else the profile, else both. Only an
// environment the service itself states, by its name, a tag, or a config
// rule, names a column: one from the cluster, the profile, or a guess is
// left to the profile's name, which says which profile too.
func labelColumns(cols []acrossCol) {
	envOf := func(c acrossCol) string {
		for _, own := range []string{"name", "tag ", "config"} {
			if strings.HasPrefix(c.envFrom, own) && !strings.HasPrefix(c.envFrom, "config unmarked") {
				return c.env.Name
			}
		}
		return ""
	}
	envs, profs := map[string]int{}, map[string]int{}
	for _, c := range cols {
		envs[envOf(c)]++
		profs[c.profile]++
	}
	for i := range cols {
		c := &cols[i]
		env := envOf(*c)
		switch {
		case env != "" && envs[env] == 1:
			c.label = env
		case profs[c.profile] == 1:
			c.label = c.profile
		case env != "":
			c.label = c.profile + "/" + env
		default:
			c.label = c.profile + "/" + c.service.Name
		}
	}
}

func (a App) loadedAcross(msg acrossMsg) App {
	v := &a.across
	v.loading = false
	v.cols, v.skipped, v.missing, v.err = msg.cols, msg.skipped, msg.missing, msg.err
	v.rows, v.at, v.first = a.acrossRows(), 0, 0
	return a
}

// acrossRows lines up every column's settings, with what reading their
// secrets found, if they were read.
func (a App) acrossRows() []settings.Spread {
	v := a.across
	cols := make([][]settings.Setting, len(v.cols))
	envs := make([]string, len(v.cols)) // so an environment shown twice counts once
	for i, c := range v.cols {
		cols[i], envs[i] = c.detail.Settings, c.env.Name
		if v.found != nil {
			cols[i] = secrets.Apply(c.profile, cols[i], v.found)
		}
	}
	return settings.Across(cols, envs)
}

// shownRows is the rows on screen: all, or without the ones that are the
// same everywhere.
func (v acrossView) shownRows() []settings.Spread {
	if !v.hideSame {
		return v.rows
	}
	var out []settings.Spread
	for _, r := range v.rows {
		if !r.Same || r.Need {
			out = append(out, r)
		}
	}
	return out
}

// acrossNeeds is the secrets every column comes from, each once.
func (a App) acrossNeeds() []secrets.Need {
	var needs []secrets.Need
	for _, c := range a.across.cols {
		needs = append(needs, secrets.Needs(c.profile, c.detail.Settings)...)
	}
	return secrets.Unique(needs)
}

func (a App) updateAcross(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	v := &a.across
	v.note = ""
	if v.asking != nil {
		switch msg.String() {
		case "q":
			return a, tea.Quit
		case "y":
			needs := v.asking
			v.asking, v.waiting = nil, true
			read, gen := a.pin().secret(a.readSecret), v.gen
			return a, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), secretsTimeout)
				defer cancel()
				return acrossSecretsMsg{gen: gen, found: secrets.ReadAll(ctx, needs, read), read: len(needs)}
			}
		case "n", "esc":
			v.asking = nil
		}
		return a, nil
	}
	n := len(v.shownRows())
	switch msg.String() {
	case "q":
		return a, tea.Quit
	case "esc":
		a.screen = screenService
		v.gen++ // ignore a load still going
		v.loading, v.waiting = false, false
	case "r":
		if !v.loading && !v.waiting {
			return a.openAcross(true)
		}
	case "v":
		if v.loading || v.waiting || v.err != nil {
			break
		}
		needs := a.acrossNeeds()
		switch {
		case a.readSecret == nil:
			v.note = "Reading secrets is turned off."
		case len(needs) == 0:
			v.note = "No setting here comes from a secret, so there is nothing to read."
		default:
			v.asking = needs
		}
	case "h":
		v.hideSame = !v.hideSame
		v.at = 0
	case "up", "k":
		v.at = max(0, v.at-1)
	case "down", "j":
		v.at = min(max(0, n-1), v.at+1)
	case "home", "g":
		v.at = 0
	case "end", "G":
		v.at = max(0, n-1)
	case "left":
		v.first = max(0, v.first-1)
	case "right":
		v.first = min(max(0, len(v.cols)-1), v.first+1)
	}
	return a, nil
}

func (a App) loadedAcrossSecrets(msg acrossSecretsMsg) App {
	v := &a.across
	v.waiting, v.found, v.read = false, msg.found, msg.read
	v.rows, v.at = a.acrossRows(), 0
	return a
}

// acrossBody is the every-environment view below the top bar.
func (a App) acrossBody() string {
	v := a.across
	width := max(a.width, 20) - 4
	title := boldStyle.Render(ansi.Truncate(v.app+" in every environment", width, "…"))
	switch {
	case v.loading:
		return title + "\n\n" + fmt.Sprintf("Reading %s in %s…", v.app, count(len(a.profileNames()), "profile")) +
			"\n\n" + hintStyle.Render("esc back · q quit")
	case v.err != nil:
		return title + "\n\n" + errorText(v.err) + "\n\n" + hintStyle.Render("r try again · esc back · q quit")
	case len(v.cols) == 0:
		return title + "\n\n" + "No profile has a service like " + v.app + ".\n" + a.acrossGaps(width) +
			"\n\n" + hintStyle.Render("r try again · esc back · q quit")
	}

	differ := 0
	for _, r := range v.rows {
		if r.Need {
			differ++
		}
	}
	hide := "off"
	if v.hideSame {
		hide = "on"
	}
	top := []string{title, ansi.Truncate(fmt.Sprintf("%s · %d settings · %d need a look · hide same: %s",
		count(len(v.cols), "service"), len(v.rows), differ, hide), width, "…")}
	if v.found != nil {
		top = append(top, ansi.Truncate(a.acrossSummary(), width, "…"))
	}
	if gaps := a.acrossGaps(width); gaps != "" {
		top = append(top, gaps)
	}
	top = append(top, "")

	shown := v.shownRows()
	var below []string
	switch {
	case v.asking != nil:
		n := 0
		for _, c := range v.cols {
			n += secretCount(c.detail.Settings)
		}
		below = append(below, "")
		below = append(below, a.askLines(v.asking, n, width)...)
	case v.waiting:
		below = append(below, "", "Reading "+count(len(a.acrossNeeds()), "secret")+"…")
	case len(shown) > 0:
		below = append(below, "")
		below = append(below, a.spreadDetail(shown[min(v.at, len(shown)-1)], width)...)
	}
	if v.note != "" {
		below = append(below, "", ansi.Truncate(v.note, width, "…"))
	}
	keys := "←→ columns · v values · h hide same · r refresh · esc back · ? help · q quit"
	switch {
	case v.asking != nil:
		keys = "y read · n cancel · q quit"
	case v.waiting:
		keys = "esc back · q quit"
	}
	below = append(below, "", hintStyle.Render(ansi.Truncate(keys, width, "…")))

	room := max(3, a.height-1-2-len(top)-1-len(below)) // top bar, padding, header row
	var b strings.Builder
	b.WriteString(strings.Join(top, "\n") + "\n")
	switch {
	case len(v.rows) == 0:
		b.WriteString("None of these services has any settings.\n")
	case len(shown) == 0:
		b.WriteString(fmt.Sprintf("All %d settings are the same everywhere. Press h to show them.\n", len(v.rows)))
	default:
		b.WriteString(a.spreadTable(shown, width, room))
	}
	b.WriteString(strings.Join(below, "\n"))
	return b.String()
}

// acrossGaps says which profiles have no column, and why.
func (a App) acrossGaps(width int) string {
	v := a.across
	var parts []string
	if len(v.missing) > 0 {
		parts = append(parts, "not in "+strings.Join(v.missing, ", "))
	}
	if len(v.skipped) > 0 {
		parts = append(parts, "could not read "+strings.Join(v.skipped, ", "))
	}
	if len(parts) == 0 {
		return ""
	}
	return hintStyle.Render(ansi.Truncate(strings.Join(parts, " · "), width, "…"))
}

// acrossSummary is the line under the header once secrets were read.
func (a App) acrossSummary() string {
	missing, cannot := 0, 0
	for _, r := range a.across.rows {
		for _, s := range r.Cells {
			switch {
			case s == nil:
			case s.Read.Missing:
				missing++
			case s.Read.Err != "":
				cannot++
			}
		}
	}
	text := "Read " + count(a.across.read, "secret")
	if missing > 0 {
		text += " · " + a.colored(count(missing, "key")+" missing", colorBad)
	}
	if cannot > 0 {
		text += fmt.Sprintf(" · %d cannot read", cannot)
	}
	return text
}

// columnWidth is the width of each environment column.
func (a App) columnWidth() int {
	w := len("secret")
	for _, c := range a.across.cols {
		w = max(w, ansi.StringWidth(c.label))
	}
	return min(w, 14)
}

// spreadTable lays out the rows: the name, then a letter per column.
func (a App) spreadTable(rows []settings.Spread, width, room int) string {
	v := a.across
	colW := a.columnWidth()
	nameW := len("NAME")
	for _, r := range rows {
		nameW = max(nameW, ansi.StringWidth(r.Name))
	}
	nameW = min(nameW, max(12, width/3))
	fit := max(1, (width-2-nameW)/(colW+2))
	first := min(v.first, max(0, len(v.cols)-fit))
	last := min(len(v.cols), first+fit)

	var b strings.Builder
	head := pad("NAME", nameW)
	for _, c := range v.cols[first:last] {
		head += "  " + pad(ansi.Truncate(c.label, colW, "…"), colW)
	}
	cut := first > 0 || last < len(v.cols)
	if cut {
		room = max(1, room-1) // a line to say which columns show
	}
	b.WriteString("  " + hintStyle.Render(ansi.Truncate(head, width-2, "…")) + "\n")
	if len(rows) > room {
		room = max(1, room-1)
	}
	start := max(0, v.at-room+1)
	end := min(len(rows), start+room)
	for i := start; i < end; i++ {
		r := rows[i]
		name := pad(ansi.Truncate(r.Name, nameW, "…"), nameW)
		if i == v.at {
			name = boldStyle.Render(name)
		}
		line := name
		for c := first; c < last; c++ {
			line += "  " + pad(a.spreadCell(r, c), colW)
		}
		cursor := "  "
		if i == v.at {
			cursor = a.colored("› ", colorAccent)
		}
		b.WriteString(cursor + line + "\n")
	}
	if end-start < len(rows) {
		b.WriteString(hintStyle.Render(fmt.Sprintf("  rows %d–%d of %d", start+1, end, len(rows))) + "\n")
	}
	if cut {
		b.WriteString(hintStyle.Render(ansi.Truncate(fmt.Sprintf("  columns %d–%d of %d · ←→ to move", first+1, last, len(v.cols)), width, "…")) + "\n")
	}
	return b.String()
}

// spreadCell is one cell of the table: a letter, or what is known instead.
func (a App) spreadCell(r settings.Spread, c int) string {
	s, g := r.Cells[c], r.Groups[c]
	switch {
	case s == nil:
		return hintStyle.Render("–")
	case s.Read.Missing:
		return a.colored("✘ key", colorBad)
	case s.Read.Err != "":
		return a.colored("? error", colorInfo)
	case g == settings.Unknown:
		return hintStyle.Render("secret") // not read yet
	case g != r.Most:
		return a.colored(settings.Letter(g), colorWarn)
	}
	return settings.Letter(g)
}

// spreadDetail is the picked row in full: what each column holds.
func (a App) spreadDetail(r settings.Spread, width int) []string {
	v := a.across
	labelW := 0
	for _, c := range v.cols {
		labelW = max(labelW, ansi.StringWidth(c.label))
	}
	labelW = min(labelW, 20)
	out := []string{boldStyle.Render(ansi.Truncate(r.Name, width, "…"))}
	// At most 6 columns, starting from the table's first: ←→ moves both.
	const most = 6
	start, end := 0, len(v.cols)
	if len(v.cols) > most+1 {
		start = min(v.first, len(v.cols)-most)
		end = start + most
	}
	if start > 0 {
		out = append(out, hintStyle.Render(fmt.Sprintf("  …%d columns before (← to move)", start)))
	}
	for c := start; c < end; c++ {
		col := v.cols[c]
		s := r.Cells[c]
		var text string
		switch {
		case s == nil:
			text = "not set"
		case s.Kind == settings.Secret:
			text = "secret " + s.From.ShortName()
			if s.From.Key != "" {
				text += " → " + s.From.Key
			}
			switch {
			case s.Read.Missing:
				effect := "no new task will start"
				if col.service.Kind == inventory.KindAppRunner {
					effect = "the next deploy will fail"
				}
				text += " · key missing → " + effect
			case s.Read.Err != "":
				text += " · cannot read: " + s.Read.Err
			case s.Read.Done:
				text += " · fp " + settings.Short(s.Read.FP)
			}
		case s.Kind == settings.Hidden:
			text = "hidden · fp " + settings.Short(s.FP)
		default:
			text = cellValue(s)
		}
		prefix := "  " + hintStyle.Render(pad(ansi.Truncate(col.label, labelW, "…"), labelW)) + "  " +
			pad(a.spreadCell(r, c), 7) + " "
		lines := wrap(text, width, strings.Repeat(" ", ansi.StringWidth(prefix)), lipgloss.NewStyle())
		lines[0] = prefix + strings.TrimLeft(lines[0], " ")
		out = append(out, lines...)
	}
	if end < len(v.cols) {
		out = append(out, hintStyle.Render(fmt.Sprintf("  …and %d more columns (→ to move)", len(v.cols)-end)))
	}
	return out
}
