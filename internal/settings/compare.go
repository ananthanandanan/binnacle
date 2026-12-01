package settings

import (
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
}

// Compare puts the settings of two services side by side. Rows that need a
// look come first, then the rest by name.
//
// When each side has settings in at most one container, settings are
// matched by name alone, so an "app" container compares with a "web" one.
// Otherwise they are matched by container and name.
func Compare(left, right []Setting) []Row {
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

	out := make([]Row, 0, len(order))
	for _, k := range order {
		r := *rows[k]
		judge(&r)
		out = append(out, r)
	}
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
	case l.Kind == Secret && rt.Kind == Secret:
		if SameRef(l.From, rt.From) {
			r.Result, r.Note, r.Warn = Same, "same secret in both", true
		} else {
			r.Result, r.Note = Different, "different secrets. Their values are not read, so they may still match."
		}
	case l.Kind == Secret || rt.Kind == Secret:
		r.Result, r.Note, r.Warn = Different, "secret on one side, plain text on the other", true
	case l.FP == rt.FP:
		r.Result = Same
		if l.Kind == Hidden {
			r.Note, r.Warn = "same value in both", true
		}
	default:
		r.Result = Different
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
