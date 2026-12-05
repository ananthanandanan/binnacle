package palette

import (
	"reflect"
	"testing"
)

func texts(items []Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Text())
	}
	return out
}

var sample = []Item{
	{Kind: Home},
	{Kind: Service, Name: "storefront-api"},
	{Kind: Service, Name: "ledger-dev-worker"},
	{Kind: Profile, Name: "acme-dev"},
	{Kind: Profile, Name: "acme-prod"},
	{Kind: Region, Name: "eu-west-1"},
	{Kind: Region, Name: "us-west-2"},
	{Kind: Quit},
}

func TestMatch(t *testing.T) {
	tests := []struct {
		query string
		want  []string
	}{
		{"", texts(sample)},
		{"ho", []string{"home"}},
		{"prof", []string{"profile acme-dev", "profile acme-prod"}},
		{"PROD", []string{"profile acme-prod"}},
		// A word start ("dev" after "acme-") beats the middle of a word.
		{"dev", []string{"service ledger-dev-worker", "profile acme-dev"}},
		{"profile dev", []string{"profile acme-dev"}},
		{"west", []string{"region eu-west-1", "region us-west-2"}},
		{"region us", []string{"region us-west-2"}},
		{"store", []string{"service storefront-api"}},
		{"nothing", nil},
		// A full region not in the list can be typed.
		{"region ap-east-2", []string{"region ap-east-2"}},
		// Not a region shape: nothing is added.
		{"region bogus", nil},
	}
	for _, tt := range tests {
		got := texts(Match(sample, tt.query))
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Match(%q) = %q, want %q", tt.query, got, tt.want)
		}
	}
}

func TestMatchKnownRegionNotDoubled(t *testing.T) {
	got := Match(sample, "region eu-west-1")
	if len(got) != 1 || got[0].Hint != "" {
		t.Errorf("got %+v, want only the listed eu-west-1", got)
	}
}

func TestRegionsHaveRegionShape(t *testing.T) {
	for _, r := range Regions {
		if !regionShape.MatchString(r) {
			t.Errorf("%q does not look like a region", r)
		}
	}
}
