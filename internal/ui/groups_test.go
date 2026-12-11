package ui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/demo"
	"github.com/ananthanandanan/binnacle/internal/groups"
	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// demoHomeOf is Home for any demo profile, including ones without
// storefront-api.
func demoHomeOf(t *testing.T, profile string) App {
	t.Helper()
	var p int
	for i, q := range demo.Profiles() {
		if q.Name == profile {
			p = i
		}
	}
	m, _ := NewApp(demo.Profiles()).WithLookup(demo.Lookup).WithList(demo.List).WithDetail(demo.Detail).WithSecrets(demo.Secret).WithLogs(demo.Logs).WithTasks(demo.Tasks).WithRollout(demo.Rollout).WithStacks(demo.Stacks, demo.StackOf).WithDatabases(demo.Databases).WithParts(demo.Parts, demo.StackParts).WithExports(demo.Exports, demo.Imports).WithSecretNames(demo.SecretNames).WithChanges(demo.Changes).WithScans(demo.Scans).WithCost(demo.Cost).
		Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	a := m.(App)
	for range p {
		a, _ = press(t, a, down)
	}
	a, _ = press(t, a, enter)
	if a.screen != screenHome || len(a.home.snap.Services) == 0 {
		t.Fatalf("not on %s's Home: screen %v", profile, a.screen)
	}
	return a
}

// openNamed opens a service from Home by filtering for its name.
func openNamed(t *testing.T, a App, name string) App {
	t.Helper()
	a, _ = press(t, a, runes("/"))
	for _, r := range name {
		a, _ = press(t, a, runes(string(r)))
	}
	a, _ = press(t, a, enter, enter)
	if a.screen != screenService || a.svc.target.Name != name || a.svc.loading {
		t.Fatalf("not on %s: screen %v, %s", name, a.screen, a.svc.target.Name)
	}
	return a
}

// topLine is the top bar, without colors.
func topLine(a App) string {
	return ansi.Strip(strings.SplitN(a.View().Content, "\n", 2)[0])
}

func TestBadgesOneEnvPerProfile(t *testing.T) {
	for profile, want := range map[string]string{"acme-dev": "DEV", "acme-staging": "STAGING", "acme-prod": "PRODUCTION"} {
		a := demoHome(t, profile)
		if bar := topLine(a); !strings.HasSuffix(strings.TrimSpace(bar), want) {
			t.Errorf("%s: the top bar should end with %s: %q", profile, want, bar)
		}
	}
	// Production is red.
	a := demoHome(t, "acme-prod")
	if !strings.Contains(a.View().Content, a.badge(groups.Env{Name: "production", Kind: groups.KindProd}, false)) {
		t.Error("the production badge should be red")
	}
}

func TestBadgesOneAccountManyEnvs(t *testing.T) {
	// acme-main holds staging and production: Home shows both, in order.
	a := demoHomeOf(t, "acme-main")
	bar := topLine(a)
	if i, j := strings.Index(bar, "STAGING"), strings.Index(bar, "PRODUCTION"); i < 0 || j < i {
		t.Errorf("Home should show both environments: %q", bar)
	}
	checkFits(t, "Home with two badges", a.View().Content)

	// A service shows only its own.
	for name, want := range map[string]string{
		"storefront-staging-api":  "STAGING",
		"helpdesk-api-production": "PRODUCTION",
		"ledger-worker":           "PRODUCTION", // only its tags say so
	} {
		s := openNamed(t, demoHomeOf(t, "acme-main"), name)
		bar := topLine(s)
		if !strings.HasSuffix(strings.TrimSpace(bar), want) || strings.Count(bar, "STAGING")+strings.Count(bar, "PRODUCTION") != 1 {
			t.Errorf("%s: want only %s: %q", name, want, bar)
		}
	}
	// reports says no environment: no badge.
	s := openNamed(t, demoHomeOf(t, "acme-main"), "reports")
	if bar := topLine(s); strings.Contains(bar, "STAGING") || strings.Contains(bar, "PRODUCTION") {
		t.Errorf("reports has no environment: %q", bar)
	}
}

func TestBadgesFitNarrow(t *testing.T) {
	a := demoHomeOf(t, "acme-main")
	for _, w := range []int{80, 60, 40} {
		a.width = w
		bar := strings.SplitN(a.View().Content, "\n", 2)[0]
		if lw := ansi.StringWidth(bar); lw > w {
			t.Errorf("at %d columns the top bar is %d wide: %q", w, lw, ansi.Strip(bar))
		}
		// Production is never left out, only shortened.
		if plain := ansi.Strip(bar); !strings.Contains(plain, "PROD") {
			t.Errorf("at %d columns production is missing: %q", w, plain)
		}
	}
}

func TestGroupsScreen(t *testing.T) {
	a := typePalette(t, demoHomeOf(t, "acme-main"), "groups")
	if a.screen != screenGroups {
		t.Fatalf(":groups should open: screen %v", a.screen)
	}
	view := ansi.Strip(a.View().Content)
	for _, want := range []string{
		"No .binnacle.yaml: sorted by AWS tags, then names.",
		"helpdesk-api-production  helpdesk    production  api",
		"ledger-worker            ledger      production  worker  tag Environment",
		"reports                  reports     –",
	} {
		if !strings.Contains(view, want) {
			t.Errorf(":groups should show %q:\n%s", want, view)
		}
	}
	checkFits(t, "groups", a.View().Content)
	// The picked row says why, and shows its tags.
	a, _ = press(t, a, down, down) // ledger-worker
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "Tags: Application=ledger, Component=worker, Environment=production") {
		t.Errorf("the picked service's tags should show:\n%s", view)
	}
	a, _ = press(t, a, enter)
	if a.screen != screenService || a.svc.target.Name != "ledger-worker" {
		t.Errorf("enter should open the service: screen %v, %s", a.screen, a.svc.target.Name)
	}
}

func TestConfigChangesSorting(t *testing.T) {
	cfg, err := groups.Parse([]byte("environments:\n  - name: live\n    production: true\n    words: [prod, production]\n  - name: staging\n"))
	if err != nil {
		t.Fatal(err)
	}
	a := demoHomeOf(t, "acme-main").WithConfig(cfg)
	if bar := topLine(a); !strings.Contains(bar, "LIVE") {
		t.Errorf("the config's name for production should show: %q", bar)
	}
}

func TestProductionByNameInOneAccount(t *testing.T) {
	// In acme-main, only the production service's changes are red.
	a := typePalette(t, demoHomeOf(t, "acme-main"), "changes")
	view := a.View().Content
	if strings.Contains(ansi.Strip(view), "Who changed what · production") {
		t.Error("acme-main as a whole is not production")
	}
	var prodRow, stagingRow string
	for _, l := range strings.Split(view, "\n") {
		switch plain := ansi.Strip(l); {
		case strings.Contains(plain, "storefront-prod-api"):
			prodRow = l
		case strings.Contains(plain, "storefront-staging-api"):
			stagingRow = l
		}
	}
	red := a.colored("UpdateService", colorBad)
	if !strings.Contains(prodRow, red) || strings.Contains(stagingRow, red) {
		t.Errorf("only production's change should be red:\nprod: %q\nstaging: %q", prodRow, stagingRow)
	}
}

func TestGuessAndUnknownBadge(t *testing.T) {
	// reports says no environment, so Home's bar ends with "?": the
	// badges never look complete when they are not.
	a := demoHomeOf(t, "acme-main")
	if bar := strings.TrimSpace(topLine(a)); !strings.HasSuffix(bar, "PRODUCTION   ?") {
		t.Errorf("Home should end with a ? badge: %q", bar)
	}
	// ledger-web is plain, next to ledger-web-staging: guessed production.
	s := openNamed(t, demoHomeOf(t, "acme-main"), "ledger-web")
	if bar := strings.TrimSpace(topLine(s)); !strings.HasSuffix(bar, "PRODUCTION") {
		t.Errorf("ledger-web should be guessed production: %q", bar)
	}
	// :groups says it is a guess, and how to be sure.
	g := typePalette(t, demoHomeOf(t, "acme-main"), "groups")
	view := ansi.Strip(g.View().Content)
	if !strings.Contains(view, "ledger-web               ledger      production  web     guess, see below") {
		t.Errorf(":groups should mark the guess:\n%s", view)
	}
	for g.home.snap.Services[g.grp.cursor].Name != "ledger-web" {
		g, _ = press(t, g, down)
	}
	view = strings.Join(strings.Fields(ansi.Strip(g.View().Content)), " ")
	for _, want := range []string{"environment from guess (ledger-web-staging is staging)", "unmarked: production"} {
		if !strings.Contains(view, want) {
			t.Errorf(":groups should say %q:\n%s", want, view)
		}
	}
	checkFits(t, "groups with a guess", g.View().Content)

	// With "unmarked: production", reports is production and the ? goes.
	cfg, err := groups.Parse([]byte("unmarked: production\n"))
	if err != nil {
		t.Fatal(err)
	}
	a = demoHomeOf(t, "acme-main").WithConfig(cfg)
	if bar := topLine(a); strings.Contains(bar, "?") {
		t.Errorf("with unmarked, no ? badge: %q", bar)
	}
}

// buckets: false: the background read asks for parts without the billed
// S3 list, and the demo then has no buckets but the stacks' own.
func TestBucketsOffSkipsS3(t *testing.T) {
	for _, on := range []bool{true, false} {
		cfg, err := groups.Parse(fmt.Appendf(nil, "buckets: %v\n", on))
		if err != nil {
			t.Fatal(err)
		}
		a := demoHomeOf(t, "acme-main").WithConfig(cfg)
		var off bool
		read := a.rf.parts
		a.rf.parts = func(ctx context.Context, profile string) (inventory.PartList, error) {
			off = inventory.BucketsOff(ctx)
			return read(ctx, profile)
		}
		_, cmd := a.sideCmd(true)
		msg := cmd().(sideMsg)
		if off == on {
			t.Errorf("buckets: %v, but the read skipped S3: %v", on, off)
		}
		files := 0
		for _, p := range msg.parts {
			if p.Kind == inventory.PartFiles {
				files++
			}
		}
		if (files > 0) != on {
			t.Errorf("buckets: %v gave %d buckets", on, files)
		}
	}
}
