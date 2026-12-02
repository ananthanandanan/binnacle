package settings

import (
	"fmt"
	"sort"
)

// Result is how one setting compares between two services.
type Result int

const (
	Same Result = iota
	Different
	LeftOnly
	RightOnly
)

// Row is one setting, side by side.
type Row struct {
	Name        string   // the setting name; "container › NAME" when containers differ
	Left, Right *Setting // nil on the side that does not have it
	Result      Result
	Note        string // a few words, like "same secret in both"
	Warn        bool   // worth a look even when the values are the same
	// Match names a setting on the other side, under another name, with
	// the same value: "STOREFRONT_SHARED_SECRET on the right". Only for
	// secrets and hidden values, and only when the row is not the same.
	Match string
	// Linked is true when the user paired the two sides by hand. Name is
	// then "LEFT ↔ RIGHT".
	Linked bool
}

// Link pairs a setting on the left with one on the right that has another
// name, so they are compared with each other: a shared secret is often
// named after the other app on each side. Names are row names, as in
// Row.Name.
type Link struct{ Left, Right string }

// KeyMissing reports whether a side asks for a JSON key that its secret
// does not have.
func (r Row) KeyMissing() bool {
	return (r.Left != nil && r.Left.Read.Missing) || (r.Right != nil && r.Right.Read.Missing)
}

// ReadErr is why a side's secret could not be read, or "".
func (r Row) ReadErr() string {
	for _, s := range []*Setting{r.Left, r.Right} {
		if s != nil && s.Read.Err != "" {
			return s.Read.Err
		}
	}
	return ""
}

// Compare puts the settings of two services side by side. Rows that need a
// look come first, then the rest by name.
//
// links pair settings by hand. A link whose names are not both there is
// left out.
//
// When each side has settings in at most one container, settings are
// matched by name alone, so an "app" container compares with a "web" one.
// Otherwise they are matched by container and name.
func Compare(left, right []Setting, links ...Link) []Row {
	byContainer := containers(left) > 1 || containers(right) > 1
	keyOf := func(s Setting) string {
		if byContainer {
			return s.Container + " › " + s.Name
		}
		return s.Name
	}
	rows := map[string]*Row{}
	var order []string
	add := func(list []Setting, isLeft bool) {
		for i := range list {
			s := &list[i]
			k := keyOf(*s)
			r, ok := rows[k]
			if !ok {
				r = &Row{Name: k}
				rows[k] = r
				order = append(order, k)
			}
			if isLeft {
				r.Left = s
			} else {
				r.Right = s
			}
		}
	}
	add(left, true)
	add(right, false)
	for _, l := range links {
		lr, rr := rows[l.Left], rows[l.Right]
		if lr == nil || rr == nil || lr.Left == nil || rr.Right == nil || lr.Linked || rr.Linked || l.Left == l.Right {
			continue
		}
		k := l.Left + " ↔ " + l.Right
		rows[k] = &Row{Name: k, Left: lr.Left, Right: rr.Right, Linked: true}
		order = append(order, k)
		lr.Left, rr.Right = nil, nil
	}

	out := make([]Row, 0, len(order))
	for _, k := range order {
		r := *rows[k]
		if r.Left == nil && r.Right == nil {
			continue // both sides went to links
		}
		judge(&r)
		out = append(out, r)
	}
	matchAcross(out, left, right)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Warn != out[j].Warn {
			return out[i].Warn
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// containers counts the containers that have settings.
func containers(list []Setting) int {
	seen := map[string]bool{}
	for _, s := range list {
		seen[s.Container] = true
	}
	return len(seen)
}

// judge sets the result and note of a row.
func judge(r *Row) {
	l, rt := r.Left, r.Right
	switch {
	case rt == nil:
		r.Result = LeftOnly
	case l == nil:
		r.Result = RightOnly
	default:
		r.Result, r.Note, r.Warn = both(l, rt)
	}
	if r.Linked {
		// Linked by hand means they should match, so a difference needs a
		// look.
		if r.Note == "" {
			r.Note = "linked by hand"
		} else {
			r.Note = "linked by hand, " + r.Note
		}
		if _, lok := known(l); lok {
			if _, rok := known(rt); rok && r.Result == Different {
				r.Warn = true
			}
		}
	}
	// A missing key stops the service from starting, so it says so above
	// anything else.
	for _, s := range []*Setting{l, rt} {
		if s != nil && s.Read.Missing {
			r.Note, r.Warn = "key "+s.From.Key+" is not in secret "+s.From.ShortName(), true
			if r.Result == Same {
				r.Result = Different
			}
		}
	}
}

// both judges a row that has a setting on each side.
func both(l, r *Setting) (Result, string, bool) {
	lfp, lok := known(l)
	rfp, rok := known(r)
	read := lok && rok
	switch {
	case l.Kind == Secret && r.Kind == Secret:
		switch {
		case SameRef(l.From, r.From):
			return Same, "same secret in both", true
		case read && lfp == rfp:
			return Same, "different secrets, same value", false
		case read:
			return Different, "different secrets, different values", false
		case l.Read.Err != "":
			return Different, "could not read the left secret: " + l.Read.Err, false
		case r.Read.Err != "":
			return Different, "could not read the right secret: " + r.Read.Err, false
		}
		return Different, "different secrets. Their values are not read, so they may still match", false
	case l.Kind == Secret || r.Kind == Secret:
		const note = "secret on one side, plain text on the other"
		switch {
		case read && lfp == rfp:
			return Same, note + ", same value", true
		case read:
			return Different, note + ", different values", true
		}
		return Different, note, true
	case lfp == rfp:
		if l.Kind == Hidden {
			return Same, "same value in both", true
		}
		return Same, "", false
	}
	return Different, "", false
}

// matchAcross finds, for each row that is not the same, a setting on the
// other side with another name but the same value. Shared secrets often
// have a different name on each side: Storefront's LEDGER_SHARED_SECRET is
// Ledger's STOREFRONT_SHARED_SECRET. Plain values are left out: "true" or
// "8080" would match all over.
func matchAcross(rows []Row, left, right []Setting) {
	byFP := func(list []Setting) map[string][]*Setting {
		m := map[string][]*Setting{}
		for i := range list {
			s := &list[i]
			if fp, ok := known(s); ok && s.Kind != Plain {
				m[fp] = append(m[fp], s)
			}
		}
		return m
	}
	onLeft, onRight := byFP(left), byFP(right)
	find := func(s, self *Setting, other map[string][]*Setting, side string) string {
		if s == nil || s.Kind == Plain {
			return ""
		}
		fp, ok := known(s)
		if !ok {
			return ""
		}
		var names []string
		for _, o := range other[fp] {
			if o != self && o.Name != s.Name {
				names = append(names, o.Name)
			}
		}
		if len(names) == 0 {
			return ""
		}
		sort.Strings(names)
		text := names[0] + " on the " + side
		if len(names) > 1 {
			text += fmt.Sprintf(" (and %d more)", len(names)-1)
		}
		return text
	}
	for i := range rows {
		r := &rows[i]
		if r.Result == Same || r.KeyMissing() {
			continue
		}
		r.Match = find(r.Left, r.Right, onRight, "right")
		if r.Match == "" {
			r.Match = find(r.Right, r.Left, onLeft, "left")
		}
	}
}

// Counts are how many rows have each result.
type Counts struct{ Same, Different, OneSide int }

// Count counts rows by result.
func Count(rows []Row) Counts {
	var c Counts
	for _, r := range rows {
		switch r.Result {
		case Same:
			c.Same++
		case Different:
			c.Different++
		default:
			c.OneSide++
		}
	}
	return c
}
