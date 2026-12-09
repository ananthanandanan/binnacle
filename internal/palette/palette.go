// Package palette finds the commands that match what the user typed after
// pressing : (go to Home, open a service, list stacks, databases, or
// secret names, see who changed what, risks, or cost, switch profile or region, quit).
// It only ranks text. The ui package runs the command that is picked.
package palette

import (
	"regexp"
	"sort"
	"strings"
)

// Kind says what an item does when it is picked.
type Kind int

const (
	Home      Kind = iota // go to Home
	Service               // open a service on Home's list
	Profile               // switch to another profile
	Region                // look at another region with the same profile
	Quit                  // leave binnacle
	Stacks                // list the CloudFormation stacks
	Databases             // list the RDS databases
	Secrets               // list the secret names
	Changes               // who changed what: CloudTrail's write actions
	Risks                 // what to fix
	Cost                  // what the account costs
	Groups                // how services are sorted into products and environments
)

// Item is one command. Name is what it acts on (a service, a profile, a
// region); it is empty for Home and Quit. Hint is grey text shown after it.
type Item struct {
	Kind  Kind
	Name  string
	Hint  string
	Index int // set by the caller, to find what the item was made from
}

// Text is the item as the user sees it and types it, like
// "profile acme-dev" or "home".
func (i Item) Text() string {
	word := [...]string{"home", "service", "profile", "region", "quit", "stacks", "databases", "secrets", "changes", "risks", "cost", "groups"}[i.Kind]
	if i.Name == "" {
		return word
	}
	return word + " " + i.Name
}

// Regions are the AWS regions offered by :region. Others can be typed in
// full. This is AWS's public list, not anyone's setup.
var Regions = []string{
	"us-east-1", "us-east-2", "us-west-1", "us-west-2",
	"ca-central-1", "sa-east-1",
	"eu-west-1", "eu-west-2", "eu-west-3", "eu-central-1", "eu-central-2",
	"eu-north-1", "eu-south-1", "eu-south-2",
	"ap-south-1", "ap-south-2", "ap-southeast-1", "ap-southeast-2",
	"ap-northeast-1", "ap-northeast-2", "ap-northeast-3", "ap-east-1",
	"me-south-1", "me-central-1", "af-south-1", "il-central-1",
}

// regionShape is what a region name looks like, like eu-west-1 or
// us-gov-west-1.
var regionShape = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]+$`)

// Match returns the items that match query, best first. Every word of the
// query must be found in the item's text. A text that starts with the word
// comes first, then a word inside the text that starts with it, then the
// word anywhere. Items that score the same keep their order. An empty
// query returns every item.
//
// If the query is "region X" and X looks like a region that is not in the
// list, an item for X is added, so any region can be reached.
func Match(items []Item, query string) []Item {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 2 && "region" == words[0] && regionShape.MatchString(words[1]) {
		known := false
		for _, it := range items {
			known = known || (it.Kind == Region && it.Name == words[1])
		}
		if !known {
			items = append(items, Item{Kind: Region, Name: words[1], Hint: "typed in"})
		}
	}
	type scored struct {
		it    Item
		score int
	}
	var out []scored
	for _, it := range items {
		if s, ok := score(strings.ToLower(it.Text()), words); ok {
			out = append(out, scored{it, s})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score < out[j].score })
	res := make([]Item, len(out))
	for i, s := range out {
		res[i] = s.it
	}
	return res
}

// score is how well text matches words: lower is better. ok is false when
// a word is not in text at all.
func score(text string, words []string) (int, bool) {
	// The start of the name counts as a start too, so "acme" ranks
	// "profile acme-dev" as high as "prof" does.
	name := text
	if i := strings.IndexByte(text, ' '); i >= 0 {
		name = text[i+1:]
	}
	total := 0
	for _, w := range words {
		switch {
		case strings.HasPrefix(text, w), strings.HasPrefix(name, w):
			// best
		case atWordStart(text, w):
			total++
		case strings.Contains(text, w):
			total += 2
		default:
			return 0, false
		}
	}
	return total, true
}

// atWordStart reports whether w is in text right after a space, a dash, an
// underscore, or a slash.
func atWordStart(text, w string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], w)
		if j < 0 {
			return false
		}
		at := i + j
		if at == 0 || strings.ContainsRune(" -_/.", rune(text[at-1])) {
			return true
		}
		i = at + 1
	}
}
