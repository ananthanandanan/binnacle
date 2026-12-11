package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// markInfo is one mark: how it looks, what it means, and, for the docs
// site's glossary, where it shows and what to do about it. The legend (m
// in help) and the glossary are both made from marks, so they never
// disagree.
type markInfo struct {
	mark  string
	color string // "green", "amber", "red", "grey", "faint" (also grey), or "" for plain text
	means string // the legend's words: short, to fit 80 columns
	where string // docs only: the screens it shows on
	do    string // docs only: what to do about it
}

// marks is every mark Binnacle draws, in the legend's order.
var marks = []markInfo{
	{"●", "green", "running, healthy, or done",
		"a service, deploy, or stack that is fine; a database that is available",
		"Nothing."},
	{"◐", "amber", "in progress: a deploy, a rollout step, a health check",
		"a service deploying; a database starting or changing; a stack being updated; a Deploy watch step",
		"Wait, or press `w` on the service to watch the deploy."},
	{"▲", "amber", "needs a look: degraded, a risk, a warning",
		"a service running fewer tasks than it wants; a stack whose update rolled back; a risk in Needs attention (red for a high risk)",
		"Open it. `t` on a service shows why tasks stopped; `:risks` says how to fix a risk."},
	{"✘", "red", "failed, or missing",
		"a failed deploy or Deploy watch step; a stack that failed, or whose creation rolled back; a failed call on Who changed what; a key missing from a secret in the Wiring check",
		"Open it: the Service screen gives AWS's reason; `t` and `l` show the tasks and logs."},
	{"○", "grey", "paused, or not started yet",
		"an App Runner service paused or an ECS service scaled to 0; a stopped database; a Deploy watch step not reached yet",
		"Nothing, unless it should be running."},
	{"✔", "green", "checked, and fine",
		"the Wiring check finding every key; a Deploy watch step done; Risks finding nothing to fix",
		"Nothing."},
	{"–", "faint", "none, or nothing to show",
		"a grid cell where a product has nothing in that environment; a setting on one side only; TASKS for App Runner",
		"Nothing: it is there so an empty space is never mistaken for a missing read."},
	{"⚑", "amber", "a secret more than one service reads",
		"Who changed what, next to a changed secret",
		"A change to it reaches every service that reads it. `:secrets` shows which ones."},
	{"db?", "", "a database address in a secret that nothing links",
		"the Home grid and the product column",
		"It is not an error. A service reads a database address from a secret, but Binnacle could not prove which database. Open the row: it names the secret, and any database named like the product."},
	{"+2", "faint", "two more of this kind, not named to save room",
		"grid cells, counting logins, files, and sites when the window is narrow; the top bar, past four environment badges",
		"Widen the window, or open the product's service to see them all."},
	{"NO ENV  ?", "", "no environment: nothing says where it runs",
		"the grid's NO ENV column; a grey `?` badge in the top bar",
		"`:groups` shows why. Tag it, rename it, or add a rule to the config file."},
	{"◀ ▶ ≠ !", "", "diff: left only, right only, different, same secret",
		"the Settings diff's RESULT column",
		"See [Settings diff results](#settings-diff-results) below."},
}

// marksBody is the legend: what each mark and colour means, on every
// screen. m in help shows it.
func (a App) marksBody() string {
	width := max(a.width, 20) - 4 // 4 is the body padding
	lines := []string{boldStyle.Render("What the marks mean"), ""}
	for _, m := range marks {
		mark := a.markText(m)
		pad := strings.Repeat(" ", max(1, 11-ansi.StringWidth(mark)))
		lines = append(lines, mark+pad+m.means)
	}
	lines = append(lines, "")
	colours := a.colored("red", colorBad) + " production, failed, or a high risk · " + a.colored("amber", colorWarn) +
		" take care · " + a.colored("green", colorGood) + " fine"
	lines = append(lines, colours, "", hintStyle.Render("m or esc back to the keys · ? close this help"))
	var b strings.Builder
	for i, l := range lines {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(ansi.Truncate(l, width, "…"))
	}
	return b.String()
}

// markText is a mark in its colour.
func (a App) markText(m markInfo) string {
	switch m.color {
	case "green":
		return a.colored(m.mark, colorGood)
	case "amber":
		return a.colored(m.mark, colorWarn)
	case "red":
		return a.colored(m.mark, colorBad)
	case "grey":
		return a.colored(m.mark, colorInfo)
	case "faint":
		return hintStyle.Render(m.mark)
	}
	return m.mark
}
