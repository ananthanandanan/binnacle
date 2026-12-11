package main

import (
	"runtime/debug"
	"strings"
)

// Release builds set these with -ldflags "-X main.version=v0.1.0 ...".
// Left empty, versionText reads them from Go's build info instead.
var (
	version string // like v0.1.0
	commit  string // the full or short commit hash
	date    string // the commit's date, like 2026-12-11
)

// versionText is what --version prints: like "binnacle v0.1.0 (commit
// 1a2b3c4, 2026-12-11)". What release builds set wins; the rest comes from
// Go's build info: go install …@v0.1.0 knows its version, and a go build
// in a git checkout knows its commit and that commit's date.
func versionText(info *debug.BuildInfo) string {
	v, c, d := version, commit, date
	dirty := false
	if info != nil {
		if v == "" {
			v = info.Main.Version
			// "(devel)" is a build outside a module version; v0.0.0-… is
			// a version Go made up from the commit. Neither is a release.
			if v == "(devel)" || strings.HasPrefix(v, "v0.0.0-") {
				v = ""
			}
		}
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				if c == "" {
					c = s.Value
				}
			case "vcs.time":
				if d == "" {
					d = s.Value
				}
			case "vcs.modified":
				dirty = s.Value == "true" && commit == ""
			}
		}
	}
	if v == "" {
		v = "dev"
	}

	var about []string
	if c != "" {
		about = append(about, "commit "+c[:min(7, len(c))])
	}
	if d != "" {
		about = append(about, d[:min(10, len(d))])
	}
	if dirty && c != "" {
		about = append(about, "with changes not committed")
	}
	out := "binnacle " + v
	if len(about) > 0 {
		out += " (" + strings.Join(about, ", ") + ")"
	}
	return out
}
