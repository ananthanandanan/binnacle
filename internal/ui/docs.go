package ui

import "strings"

// This file hands the app's own key tables and marks to the docs site
// (go run ./internal/docgen), so the docs say what the app does.

// DocKey is one key and what it does.
type DocKey struct{ Keys, Does string }

// DocScreen is one screen's keys, as the help (?) shows them.
type DocScreen struct {
	Title string   // like "Home"
	Keys  []DocKey // in the help's order
	Note  string   // the help's few words under the keys; may be ""
}

// DocMark is one mark, as the legend (m in help) and the glossary show it.
type DocMark struct {
	Mark, Color, Means, Where, Do string
}

// docOrder is the order screens appear in the docs, and their titles.
var docOrder = []struct {
	s     screen
	title string
}{
	{screenHome, "Home"},
	{screenService, "Service"},
	{screenLogs, "Logs"},
	{screenTasks, "Tasks"},
	{screenWatch, "Deploy watch"},
	{screenPick, "Settings diff: pick a service"},
	{screenDiff, "Settings diff"},
	{screenAcross, "Every environment"},
	{screenResources, "Stacks, databases, and secrets"},
	{screenChanges, "Who changed what"},
	{screenRisks, "Risks and cost"},
	{screenGroups, "How services are sorted"},
}

// docExtra are the keys of screens whose help is not in helpFor: the
// picker uses a list widget with its own help, and the palette and the
// help itself say their keys on screen.
var docExtra = []DocScreen{
	{Title: "Profile picker", Keys: []DocKey{
		{"↑ ↓  k j", "move"},
		{"/", "filter: show only profiles with this text"},
		{"enter", "pick this profile"},
		{"?", "more keys of the list"},
		{"q", "quit"},
	}},
	{Title: "Palette (:)", Keys: []DocKey{
		{"text", "find a service, a list, profile NAME, or region NAME"},
		{"↑ ↓", "move"},
		{"tab", "fill in the picked line"},
		{"enter", "go"},
		{"esc", "close"},
	}, Note: "Open it with : on any screen but the picker, when no filter is being typed."},
	{Title: "Help (?)", Keys: []DocKey{
		{"m", "what the marks mean; m again: back to the keys"},
		{"esc  ?  q", "close the help"},
		{":", "close the help and open the palette"},
	}},
}

// DocScreens is every screen's keys, in the docs' order: the picker
// first, then the screens, then the palette and help.
func DocScreens() []DocScreen {
	out := []DocScreen{docExtra[0]}
	for _, d := range docOrder {
		var keys []DocKey
		for _, k := range helpFor[d.s] {
			keys = append(keys, DocKey{k.key, k.does})
		}
		out = append(out, DocScreen{Title: d.title, Keys: keys, Note: helpNotes[d.s]})
	}
	return append(out, docExtra[1:]...)
}

// DocMarks is every mark, in the legend's order.
func DocMarks() []DocMark {
	out := make([]DocMark, len(marks))
	for i, m := range marks {
		color := strings.Replace(m.color, "faint", "grey", 1)
		out[i] = DocMark{m.mark, color, m.means, m.where, m.do}
	}
	return out
}
