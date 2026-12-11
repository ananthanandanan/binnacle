// Command docgen writes the parts of the docs site that come from the
// app's own tables, so the docs cannot drift from what the app does:
//
//   - docs/reference/keys.md, every screen's keys, from the help (?);
//   - the marks table in docs/reference/glossary.md, from the legend (m
//     in help), between its begin and end comments;
//   - each screen page's keys table (docs/screens/*.md), between
//     "<!-- keys: TITLE -->" and "<!-- end of keys -->", TITLE being the
//     screen's title in internal/ui/docs.go.
//
// Run it from the repo root after changing a key, a help note, or a mark:
//
//	go run ./internal/docgen
//
// A test in this package fails when the committed docs differ from what
// it would write.
package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/ananthanandanan/binnacle/internal/ui"
)

const (
	keysPath     = "docs/reference/keys.md"
	glossaryPath = "docs/reference/glossary.md"
	marksBegin   = "<!-- marks: made by go run ./internal/docgen from internal/ui/marks.go; do not edit by hand -->"
	marksEnd     = "<!-- end of marks -->"
	screensGlob  = "docs/screens/*.md"
)

func main() {
	files, err := generate(".")
	if err == nil {
		for path, body := range files {
			if err = os.WriteFile(path, body, 0o644); err != nil {
				break
			}
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "docgen:", err)
		os.Exit(1)
	}
}

// generate returns each generated file's path, under root, and what it
// should hold.
func generate(root string) (map[string][]byte, error) {
	files := map[string][]byte{filepath.Join(root, keysPath): []byte(keysPage())}

	glossary := filepath.Join(root, glossaryPath)
	old, err := os.ReadFile(glossary)
	if err != nil {
		return nil, err
	}
	begin, end := bytes.Index(old, []byte(marksBegin)), bytes.Index(old, []byte(marksEnd))
	if begin < 0 || end < begin {
		return nil, fmt.Errorf("%s: the marks table needs the comments %q and %q around it", glossaryPath, marksBegin, marksEnd)
	}
	var g bytes.Buffer
	g.Write(old[:begin+len(marksBegin)])
	g.WriteString("\n\n" + marksTable() + "\n")
	g.Write(old[end:])
	files[glossary] = g.Bytes()

	// Screen pages: each "<!-- keys: TITLE -->" block gets that screen's
	// keys table, up to "<!-- end of keys -->".
	pages, err := filepath.Glob(filepath.Join(root, screensGlob))
	if err != nil {
		return nil, err
	}
	byTitle := map[string]ui.DocScreen{}
	for _, s := range ui.DocScreens() {
		byTitle[s.Title] = s
	}
	for _, page := range pages {
		old, err := os.ReadFile(page)
		if err != nil {
			return nil, err
		}
		body, err := fillKeys(string(old), byTitle)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", page, err)
		}
		files[page] = []byte(body)
	}
	return files, nil
}

// keysBlock finds a screen page's keys blocks: the begin comment names
// the screen, as titled in internal/ui/docs.go.
var keysBlock = regexp.MustCompile(`(?s)(<!-- keys: ([^>]+?) -->).*?(<!-- end of keys -->)`)

// fillKeys puts each named screen's keys table in its block.
func fillKeys(page string, byTitle map[string]ui.DocScreen) (string, error) {
	var err error
	out := keysBlock.ReplaceAllStringFunc(page, func(block string) string {
		m := keysBlock.FindStringSubmatch(block)
		s, ok := byTitle[m[2]]
		if !ok {
			err = fmt.Errorf("no screen titled %q (see docOrder in internal/ui/docs.go)", m[2])
			return block
		}
		return m[1] + "\n\n" + keysTable(s) + "\n" + m[3]
	})
	return out, err
}

// keysPage is the whole keys page.
func keysPage() string {
	var b strings.Builder
	b.WriteString(`<!-- Made by go run ./internal/docgen from the help in internal/ui/help.go and docs.go. Do not edit by hand. -->

# All keys

Every key on every screen, as the help (` + "`?`" + `) shows it. On any screen, ` + "`?`" + ` lists that
screen's keys, and ` + "`m`" + ` there explains every mark (see the [glossary](glossary.md)).

## Everywhere

| Key | Does |
| --- | --- |
| ` + "`?`" + ` | show or hide this screen's keys |
| ` + "`:`" + ` | the palette: jump to a service, list, profile, or region |
| ` + "`esc`" + ` | back, or clear what you typed first |
| ` + "`q`" + ` | quit (` + "`ctrl+c`" + ` always quits) |

While you type a filter or in the palette, keys are text: ` + "`?`, `:`, and `q`" + ` type themselves.
`)
	for _, s := range ui.DocScreens() {
		b.WriteString("\n## " + s.Title + "\n\n" + keysTable(s))
		if s.Note != "" {
			b.WriteString("\n" + escape(s.Note) + "\n")
		}
	}
	return b.String()
}

// keysTable is one screen's keys as a Markdown table.
func keysTable(s ui.DocScreen) string {
	var b strings.Builder
	b.WriteString("| Key | Does |\n| --- | --- |\n")
	for _, k := range s.Keys {
		b.WriteString("| " + keyCells(k.Keys) + " | " + cell(k.Does) + " |\n")
	}
	return b.String()
}

// marksTable is the glossary's table of marks.
func marksTable() string {
	var b strings.Builder
	b.WriteString("| Mark | Colour | Means | Shows on | What to do |\n| --- | --- | --- | --- | --- |\n")
	for _, m := range ui.DocMarks() {
		color := m.Color
		if color == "" {
			color = "plain"
		}
		b.WriteString("| " + markCells(m.Mark) + " | " + color + " | " + cell(upper(m.Means)) + " | " +
			cell(upper(m.Where)) + " | " + cell(m.Do) + " |\n")
	}
	return b.String()
}

// keyCells puts each key in its own code span: "g  G" is `g` `G`.
func keyCells(keys string) string {
	var out []string
	for _, k := range strings.Fields(keys) {
		out = append(out, code(k))
	}
	return strings.Join(out, " ")
}

// markCells puts each mark in its own code span, keeping words whole:
// "NO ENV  ?" is `NO ENV` `?`, and "◀ ▶" is `◀` `▶`.
func markCells(marks string) string {
	var out []string
	for _, part := range strings.Split(marks, "  ") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		if strings.IndexFunc(part, unicode.IsLetter) >= 0 {
			out = append(out, code(part))
			continue
		}
		for _, m := range strings.Fields(part) {
			out = append(out, code(m))
		}
	}
	return strings.Join(out, " ")
}

// code is s as a Markdown code span, safe in a table.
func code(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	if strings.Contains(s, "`") {
		return "`` " + s + " ``"
	}
	return "`" + s + "`"
}

// cell is text made safe for a Markdown table cell.
func cell(s string) string { return strings.ReplaceAll(escape(s), "|", `\|`) }

// escape keeps text from being read as HTML. The texts use no * or _
// for emphasis, and Markdown leaves _ inside words alone.
func escape(s string) string {
	return strings.NewReplacer("<", "&lt;", ">", "&gt;").Replace(s)
}

// upper starts s with a capital letter.
func upper(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}
