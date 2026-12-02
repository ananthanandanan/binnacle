package settings

import "sort"

// Spread is one setting across many services, one cell per column: the
// same app in each environment. Equal values share a group, shown as a
// letter (A, B, …), so the odd one out stands out.
type Spread struct {
	Name  string
	Cells []*Setting // nil where the setting is not set
	// Groups gives each cell's group: 0 for the first value seen, 1 for
	// the next other value, and so on. It is NotSet where the cell is nil,
	// and Unknown where the value is not known: a secret not read yet, a
	// secret that cannot be read, or a key missing from its secret.
	Groups  []int
	Most    int  // the group most cells are in; Unknown when none
	Same    bool // every column has it, every value is known, and all are equal
	Missing bool // a key is missing from its secret
	// Need is true when the row is worth a look: a key is missing, or one
	// value differs from a value that two or more others share (A B B).
	// Values that differ everywhere (A B C) are normal, one per
	// environment.
	Need bool
}

// Group values for cells that have none.
const (
	NotSet  = -1
	Unknown = -2
)

// Across lines up the settings of many services by name. A service with
// the name in more than one container gives its first. Rows that need a
// look come first, then the rest by name.
func Across(columns [][]Setting) []Spread {
	byName := map[string]*Spread{}
	var order []string
	for c, list := range columns {
		for i := range list {
			s := &list[i]
			sp, ok := byName[s.Name]
			if !ok {
				sp = &Spread{Name: s.Name, Cells: make([]*Setting, len(columns))}
				byName[s.Name] = sp
				order = append(order, s.Name)
			}
			if sp.Cells[c] == nil {
				sp.Cells[c] = s
			}
		}
	}
	out := make([]Spread, 0, len(order))
	for _, name := range order {
		sp := *byName[name]
		group(&sp)
		out = append(out, sp)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Missing != out[j].Missing {
			return out[i].Missing
		}
		if out[i].Need != out[j].Need {
			return out[i].Need
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// group sets a spread's groups and whether it needs a look.
func group(sp *Spread) {
	sp.Groups = make([]int, len(sp.Cells))
	ids := map[string]int{}
	sizes := map[int]int{}
	sp.Same = true
	for c, s := range sp.Cells {
		switch fp, ok := "", false; {
		case s == nil:
			sp.Groups[c], sp.Same = NotSet, false
		default:
			if s.Read.Missing {
				sp.Missing, sp.Need = true, true
			}
			if fp, ok = known(s); !ok {
				sp.Groups[c], sp.Same = Unknown, false
				continue
			}
			g, seen := ids[fp]
			if !seen {
				g = len(ids)
				ids[fp] = g
			}
			sp.Groups[c] = g
			sizes[g]++
		}
	}
	sp.Most = Unknown
	for g := range len(ids) {
		if sp.Most == Unknown || sizes[g] > sizes[sp.Most] {
			sp.Most = g
		}
	}
	if len(ids) > 1 {
		sp.Same = false
		if sizes[sp.Most] >= 2 {
			sp.Need = true
		}
	}
}

// Letter is a group as shown: "A" for group 0, "B" for 1, and so on.
func Letter(g int) string {
	switch {
	case g == NotSet:
		return "–"
	case g == Unknown:
		return "?"
	case g < 26:
		return string(rune('A' + g))
	}
	return "*"
}
