package main

import (
	"os"
	"testing"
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
