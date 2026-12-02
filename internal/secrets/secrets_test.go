package secrets

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ananthanandanan/binnacle/internal/settings"
)

// All values here are made up.

func TestSummarizeJSON(t *testing.T) {
	info := Summarize(`{"API_KEY":"abc123","PORT":8080,"EMPTY":""}`)
	if !slices.Equal(info.Keys, []string{"API_KEY", "EMPTY", "PORT"}) {
		t.Errorf("keys %v", info.Keys)
	}
	if fp, ok := info.FP("API_KEY"); !ok || fp != settings.Fingerprint("abc123") {
		t.Error("a key's fingerprint should match the same plain value")
	}
	if fp, _ := info.FP("PORT"); fp != settings.Fingerprint("8080") {
		t.Error("a number should be fingerprinted as its text")
	}
	if _, ok := info.FP("MISSING"); ok || info.Has("MISSING") || !info.Has("EMPTY") {
		t.Error("Has and FP should tell which keys are there")
	}
	// Nothing kept may hold the value.
	if s := fmt.Sprintf("%+v", info); strings.Contains(s, "abc123") {
		t.Errorf("Info holds a value: %s", s)
	}
}

func TestSummarizePlain(t *testing.T) {
	for _, v := range []string{"hunter2", `["a"]`, `{"a":1} {"b":2}`, "null", ""} {
		info := Summarize(v)
		if info.Keys != nil {
			t.Errorf("%q: keys %v", v, info.Keys)
		}
		if fp, ok := info.FP(""); !ok || fp != settings.Fingerprint(v) {
			t.Errorf("%q: whole fingerprint wrong", v)
		}
	}
}
