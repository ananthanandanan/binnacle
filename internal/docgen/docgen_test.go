package main

import (
	"os"
	"testing"

	"github.com/ananthanandanan/binnacle/internal/ui"
)

// The committed docs are what docgen writes. After changing a key, a help
// note, or a mark, run go run ./internal/docgen from the repo root.
func TestDocsAreGenerated(t *testing.T) {
	files, err := generate("../..")
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range files {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("%s is out of date: run go run ./internal/docgen from the repo root", path)
		}
	}
}

// A keys block on a screen page gets that screen's table, and a title
// that names no screen is an error, not a silent gap.
func TestFillKeys(t *testing.T) {
	byTitle := map[string]ui.DocScreen{"Tasks": {Title: "Tasks", Keys: []ui.DocKey{{Keys: "g  G", Does: "first, last task"}}}}
	got, err := fillKeys("before\n<!-- keys: Tasks -->\nold\n<!-- end of keys -->\nafter\n", byTitle)
	want := "before\n<!-- keys: Tasks -->\n\n| Key | Does |\n| --- | --- |\n| `g` `G` | first, last task |\n\n<!-- end of keys -->\nafter\n"
	if err != nil || got != want {
		t.Errorf("got %q, %v\nwant %q", got, err, want)
	}
	if _, err := fillKeys("<!-- keys: Nope -->\n<!-- end of keys -->", byTitle); err == nil {
		t.Error("an unknown screen title should be an error")
	}
}

// Every docs page the help links to exists, so the link never 404s.
func TestHelpLinksExist(t *testing.T) {
	for _, s := range ui.DocScreens() {
		if s.Page == "" {
			continue
		}
		if _, err := os.Stat("../../docs/" + s.Page + ".md"); err != nil {
			t.Errorf("%s links docs/%s.md, which does not exist", s.Title, s.Page)
		}
	}
}
