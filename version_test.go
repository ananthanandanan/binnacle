package main

import (
	"runtime/debug"
	"testing"
)

func TestVersionText(t *testing.T) {
	vcs := func(rev, at, modified string) []debug.BuildSetting {
		return []debug.BuildSetting{{Key: "vcs.revision", Value: rev}, {Key: "vcs.time", Value: at}, {Key: "vcs.modified", Value: modified}}
	}
	info := func(v string, s []debug.BuildSetting) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: v}, Settings: s}
	}
	for _, c := range []struct {
		name            string
		version, commit string
		date            string
		info            *debug.BuildInfo
		want            string
	}{
		{"release build", "v0.1.0", "1a2b3c4d5e6f", "2026-12-11T10:07:40Z", info("(devel)", vcs("ffff", "2020-01-01T00:00:00Z", "true")),
			"binnacle v0.1.0 (commit 1a2b3c4, 2026-12-11)"},
		{"go install @v0.1.0", "", "", "", info("v0.1.0", nil), "binnacle v0.1.0"},
		{"go build in a checkout", "", "", "", info("v0.0.0-20261211100740-1a2b3c4d5e6f", vcs("1a2b3c4d5e6f", "2026-12-11T10:07:40Z", "false")),
			"binnacle dev (commit 1a2b3c4, 2026-12-11)"},
		{"with changes", "", "", "", info("v0.0.0-20261211100740-1a2b3c4d5e6f+dirty", vcs("1a2b3c4d5e6f", "2026-12-11T10:07:40Z", "true")),
			"binnacle dev (commit 1a2b3c4, 2026-12-11, with changes not committed)"},
		{"stamped v0.0.0", "v0.0.0-ci", "1a2b3c4d5e6f", "", nil, "binnacle v0.0.0-ci (commit 1a2b3c4)"},
		{"nothing known", "", "", "", nil, "binnacle dev"},
		{"outside git", "", "", "", info("(devel)", nil), "binnacle dev"},
	} {
		version, commit, date = c.version, c.commit, c.date
		if got := versionText(c.info); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	version, commit, date = "", "", ""
}
