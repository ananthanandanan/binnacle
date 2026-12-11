package ui

import "testing"

// Every screen with help is in the docs, so a new screen cannot be left
// out of the keys page.
func TestDocsListEveryScreen(t *testing.T) {
	in := map[screen]bool{}
	for _, d := range docOrder {
		in[d.s] = true
	}
	for s := range helpFor {
		if !in[s] {
			t.Errorf("screen %d has help keys but is not in docOrder, so the docs leave it out", s)
		}
	}
	if got := len(DocScreens()); got != len(docOrder)+len(docExtra) {
		t.Errorf("DocScreens has %d screens, want %d", got, len(docOrder)+len(docExtra))
	}
	if got := len(DocMarks()); got != len(marks) {
		t.Errorf("DocMarks has %d marks, want %d", got, len(marks))
	}
}
