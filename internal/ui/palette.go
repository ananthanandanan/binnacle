package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/awsprofile"
	"github.com/ananthanandanan/binnacle/internal/palette"
)

// paletteView is the command palette, opened with : on any screen after a
// profile is picked. It shows over the screen; esc goes back to it.
type paletteView struct {
	open   bool
	query  string
	cursor int // the highlighted match
}

// canPalette reports whether : should open the palette now: on any screen
// with ? help, but not while typing a filter, where : is text.
func (a App) canPalette() bool {
	return a.screen != screenPicker && a.canHelp()
}

// paletteItems is everything the palette can do from here.
func (a App) paletteItems() []palette.Item {
	items := []palette.Item{
		{Kind: palette.Home, Hint: "the service list"},
		{Kind: palette.Stacks, Hint: "CloudFormation stacks and their status"},
		{Kind: palette.Databases, Hint: "RDS databases and who uses them"},
		{Kind: palette.Secrets, Hint: "secret names and who uses them; never values"},
		{Kind: palette.Changes, Hint: "who changed what: CloudTrail's write actions"},
		{Kind: palette.Risks, Hint: "what to fix: open databases, failed stacks, scans"},
		{Kind: palette.Cost, Hint: "cost by AWS service; $0.01 a read, asks first"},
		{Kind: palette.Groups, Hint: "how services are sorted into products and environments"},
	}
	for i, s := range a.home.snap.Services {
		hint := string(s.Kind)
		if s.Cluster != "" {
			hint += " · " + s.Cluster
		}
		items = append(items, palette.Item{Kind: palette.Service, Name: s.Name, Hint: hint, Index: i})
	}
	for i, p := range a.profiles() {
		hint := profileItem{p}.Description()
		if p.Name == a.profile.Name {
			hint = "current"
		}
		items = append(items, palette.Item{Kind: palette.Profile, Name: p.Name, Hint: hint, Index: i})
	}
	for _, r := range palette.Regions {
		hint := ""
		if r == a.profile.Region {
			hint = "current"
		}
		items = append(items, palette.Item{Kind: palette.Region, Name: r, Hint: hint})
	}
	return append(items, palette.Item{Kind: palette.Quit})
}

// profiles is every profile in the picker.
func (a App) profiles() []awsprofile.Profile {
	var out []awsprofile.Profile
	for _, it := range a.picker.Items() {
		if p, ok := it.(profileItem); ok {
			out = append(out, p.profile)
		}
	}
	return out
}

// matches is the palette items that match what was typed.
func (a App) matches() []palette.Item {
	return palette.Match(a.paletteItems(), a.pal.query)
}

func (a App) updatePalette(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := &a.pal
	found := a.matches()
	switch msg.String() {
	case "esc":
		a.pal = paletteView{}
	case "enter":
		if len(found) > 0 {
			it := found[min(p.cursor, len(found)-1)]
			a.pal = paletteView{}
			return a.runPalette(it)
		}
	case "up", "ctrl+p":
		p.cursor = max(0, p.cursor-1)
	case "down", "ctrl+n":
		p.cursor = min(max(0, len(found)-1), p.cursor+1)
	case "tab":
		// Fill in the highlighted item, to type more after it.
		if len(found) > 0 {
			p.query, p.cursor = found[min(p.cursor, len(found)-1)].Text(), 0
		}
	case "backspace":
		if r := []rune(p.query); len(r) > 0 {
			p.query, p.cursor = string(r[:len(r)-1]), 0
		}
	default:
		if msg.Text != "" {
			p.query, p.cursor = p.query+msg.Text, 0
		}
	}
	return a, nil
}

// runPalette does what the picked item says.
func (a App) runPalette(it palette.Item) (tea.Model, tea.Cmd) {
	switch it.Kind {
	case palette.Home:
		a.screen = screenHome
	case palette.Service:
		if it.Index < len(a.home.snap.Services) {
			return a.openService(a.home.snap.Services[it.Index], false)
		}
	case palette.Profile:
		ps := a.profiles()
		if it.Index < len(ps) {
			a.picker.Select(it.Index)
			a.region = ""
			return a.startLookup(ps[it.Index], false)
		}
	case palette.Region:
		return a.switchRegion(it.Name)
	case palette.Quit:
		return a, tea.Quit
	case palette.Stacks:
		return a.openResources(resStacks)
	case palette.Databases:
		return a.openResources(resDatabases)
	case palette.Secrets:
		return a.openResources(resSecrets)
	case palette.Changes:
		return a.openChanges("")
	case palette.Risks:
		return a.openRisks(tabRisks)
	case palette.Cost:
		return a.openRisks(tabCost)
	case palette.Groups:
		return a.openGroups()
	}
	return a, nil
}

// switchRegion looks at the same profile in another region. Picking the
// profile's own region goes back to normal.
func (a App) switchRegion(region string) (App, tea.Cmd) {
	p := a.profile
	p.Region, a.region = region, region
	for _, q := range a.profiles() {
		if q.Name == p.Name && q.Region == region {
			a.region = ""
		}
	}
	return a.startLookup(p, false)
}

// paletteBody draws the palette below the top bar.
func (a App) paletteBody() string {
	width := max(a.width, 20) - 4 // 4 is the body padding
	found := a.matches()
	// Lines: the input, a blank, the matches, a blank, the keys; plus the
	// top bar and the body padding.
	room := max(3, a.height-7)
	var b strings.Builder
	b.WriteString(a.colored(":", colorAccent) + " " + a.pal.query + "▌\n\n")
	if len(found) == 0 {
		b.WriteString(hintStyle.Render("  Nothing matches. Try home, a service, stacks, profile NAME, or region NAME.") + "\n")
	}
	cursor := min(a.pal.cursor, max(0, len(found)-1))
	if len(found) > room {
		room = max(1, room-1) // keep a line for "x of n"
	}
	start := max(0, cursor-room+1)
	end := min(len(found), start+room)
	textW := 0
	for _, it := range found[start:end] {
		textW = max(textW, ansi.StringWidth(it.Text()))
	}
	for i := start; i < end; i++ {
		it := found[i]
		line := it.Text() + strings.Repeat(" ", textW-ansi.StringWidth(it.Text()))
		if it.Hint != "" {
			line += "   " + hintStyle.Render(it.Hint)
		}
		if i == cursor {
			b.WriteString(a.colored("› ", colorAccent) + boldStyle.Render(ansi.Truncate(line, width-2, "…")) + "\n")
		} else {
			b.WriteString("  " + ansi.Truncate(line, width-2, "…") + "\n")
		}
	}
	if end-start < len(found) {
		b.WriteString(hintStyle.Render(ansi.Truncate(fmt.Sprintf("  %d of %d", cursor+1, len(found)), width, "…")) + "\n")
	}
	b.WriteString("\n" + hintStyle.Render(ansi.Truncate("enter go · ↑↓ move · tab fill in · esc close", width, "…")))
	return b.String()
}
