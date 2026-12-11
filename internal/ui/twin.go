package ui

import (
	"context"
	"fmt"
	"time"

	"github.com/charmbracelet/x/ansi"

	tea "charm.land/bubbletea/v2"

	"github.com/ananthanandanan/binnacle/internal/logs"
)

// twinWindow is how far before and after the picked line t reads the
// other environment's logs.
const twinWindow = 10 * time.Minute

// twinMsg is the app found in every profile, for t on the Logs screen.
type twinMsg struct {
	gen    int
	cols   []acrossCol
	anchor time.Time
}

// startTwin is t on the Logs screen: the same time in the next environment
// of the same app. The first t finds the app in every profile (the same
// way e on the Service screen does); later ones go round what it found.
func (a App) startTwin() (App, tea.Cmd) {
	v := &a.logs
	lines := v.visibleLogs()
	anchor := time.Now()
	if at := v.cursorAt(lines); at >= 0 {
		anchor = lines[at].At
	}
	if v.prev != nil {
		// Already in another environment: go to the next one.
		return a.openTwin(v.twins, anchor)
	}
	if v.twins != nil {
		return a.openTwin(v.twins, anchor)
	}
	list, describe := a.pin().list(a.home.list), a.pin().describe(a.svc.describe)
	if list == nil || describe == nil {
		v.note = "Reading services is turned off."
		return a, nil
	}
	v.note = "Looking for " + a.svc.target.Name + " in every profile…"
	gen, profiles, app := v.gen, a.profileNames(), a.appKeyOf(a.svc.target)
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), acrossTimeout)
		defer cancel()
		cols, _, _ := findEverywhere(ctx, profiles, app, list, describe)
		return twinMsg{gen: gen, cols: cols, anchor: anchor}
	}
}

// loadedTwin keeps what was found and opens the next environment.
func (a App) loadedTwin(msg twinMsg) (App, tea.Cmd) {
	a.logs.note = ""
	if msg.cols == nil {
		msg.cols = []acrossCol{} // found nothing; do not look again
	}
	a.logs.twins = msg.cols
	return a.openTwin(msg.cols, msg.anchor)
}

// openTwin offers the environments other than the ones showing now and
// the one t started from: with one, it opens it; with more, the user picks
// (chooseLines). esc from the opened logs goes back to the logs t was first
// pressed on.
func (a App) openTwin(cols []acrossCol, anchor time.Time) (App, tea.Cmd) {
	v := a.logs
	root := v
	if v.prev != nil {
		root = *v.prev
	}
	var others []acrossCol
	for _, c := range cols {
		if c.profile == root.profileOr(a.profile.Name) && sameService(c.service, root.service) {
			continue // where t started: esc goes back there
		}
		if v.prev != nil && c.profile == v.profile && sameService(c.service, v.service) {
			continue // showing now
		}
		others = append(others, c)
	}
	if len(others) == 0 {
		a.logs.note = "No other environment has " + root.service.Name + "."
		return a, nil
	}
	if len(others) == 1 {
		return a.openTwinCol(others[0], anchor)
	}
	a.logs.choose, a.logs.choice, a.logs.chooseAt = others, 0, anchor
	return a, nil
}

// chooseLines ask which environment t opens.
func (a App) chooseLines(width int) []string {
	v := a.logs
	out := []string{boldStyle.Render("Same time (" + v.chooseAt.Local().Format("15:04:05") + ") in which environment?")}
	for i, c := range v.choose {
		mark := "  "
		if i == v.choice {
			mark = a.colored("› ", colorAccent)
		}
		line := fmt.Sprintf("%s%d  %s", mark, i+1, c.label)
		line += hintStyle.Render("  profile " + c.profile + " · " + c.service.Name)
		out = append(out, ansi.Truncate(line, width, "…"))
	}
	return out
}

// openTwinCol opens c's logs from twinWindow before anchor to twinWindow
// after (but not past now).
func (a App) openTwinCol(c acrossCol, anchor time.Time) (App, tea.Cmd) {
	v := a.logs
	root := v
	if v.prev != nil {
		root = *v.prev
	}
	cols := v.twins
	if len(c.detail.Logs) == 0 {
		a.logs.note = "Binnacle cannot tell where " + c.service.Name + " in " + c.label + " writes its logs."
		return a, nil
	}
	end := anchor.Add(twinWindow)
	if now := time.Now(); end.After(now) {
		end = now
	}
	root.twins = cols
	w := logView{
		service: c.service, sources: logs.Sources(c.detail.Logs), profile: c.profile, back: root.back,
		label: c.label + " at " + anchor.Local().Format("15:04:05"),
		from:  anchor.Add(-twinWindow), to: end, anchor: anchor, prev: &root, twins: cols,
	}
	return a.startLogs(w)
}

// profileOr is the logs' profile, or def when they are the current one's.
func (v logView) profileOr(def string) string {
	if v.profile != "" {
		return v.profile
	}
	return def
}
