package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/inventory"
)

func TestWatchGoing(t *testing.T) {
	// ledger-api in acme-staging is the deploying demo service.
	a := demoService(t, "acme-staging", "ledger-api")
	a, cmd := press(t, a, runes("w"))
	view := ansi.Strip(a.View().Content)
	for _, want := range []string{
		"ledger-api › deploy watch", "reads again every 5s",
		"Rolling out ledger-api:18 for",
		"New version", "replacing ledger-api:17", "New tasks", "Health checks", "Old version", "Finished",
		"Load balancer targets · ledger-api-tg",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("Deploy watch is missing %q:\n%s", want, view)
		}
	}
	if a.screen != screenWatch || cmd == nil || !a.watch.watching() {
		t.Fatalf("w should open Deploy watch and keep reading: screen %v", a.screen)
	}
	checkFits(t, "Deploy watch", a.View().Content)

	// The tick reads again; a tick from before is dropped.
	gen := a.watch.gen
	m, cmd := a.Update(watchTickMsg{gen: gen - 1})
	if cmd != nil {
		t.Error("an old tick should be dropped")
	}
	m, cmd = m.(App).Update(watchTickMsg{gen: gen})
	if cmd == nil || !m.(App).watch.loading {
		t.Error("a tick should read again")
	}

	// The commands name the target group.
	a, _ = press(t, a, runes("G"))
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "aws elbv2 describe-target-health") {
		t.Errorf("Command behind this should read the targets:\n%s", view)
	}

	// esc goes back and stops reading.
	a, _ = press(t, a, esc)
	if a.screen != screenService || a.watch.gen == gen {
		t.Errorf("esc should go back and stop reading: screen %v", a.screen)
	}
}

func TestWatchFinishedAndFailed(t *testing.T) {
	a := demoService(t, "acme-dev", "storefront-api")
	a, _ = press(t, a, runes("w"))
	view := ansi.Strip(a.View().Content)
	if !strings.Contains(view, "No deploy going on. The last one, storefront-api:57, finished") ||
		!strings.Contains(view, "not reading again") || a.watch.watching() {
		t.Errorf("a finished deploy should say so and stop reading:\n%s", view)
	}

	a = demoService(t, "acme-dev", "ledger-api")
	a, _ = press(t, a, runes("w"))
	view = ansi.Strip(a.View().Content)
	if !strings.Contains(view, "The deploy of ledger-api:19 failed") || !strings.Contains(view, "0 of 1 running, 3 failed") ||
		!strings.Contains(view, "tasks failed to start") {
		t.Errorf("a failed deploy should say why:\n%s", view)
	}
	checkFits(t, "failed deploy", a.View().Content)
}

func TestWatchUnhealthyTarget(t *testing.T) {
	a := demoService(t, "acme-dev", "helpdesk-api")
	a, _ = press(t, a, runes("w"))
	view := ansi.Strip(a.View().Content)
	if !strings.Contains(view, "unhealthy") || !strings.Contains(view, "Health checks failed with these codes: [502]") {
		t.Errorf("an unhealthy target should show why:\n%s", view)
	}
}

func TestWatchTasksAndLogsComeBack(t *testing.T) {
	a := demoService(t, "acme-staging", "ledger-api")
	a, _ = press(t, a, runes("w"), runes("t"))
	if a.screen != screenTasks {
		t.Fatalf("t should open the tasks: screen %v", a.screen)
	}
	a, _ = press(t, a, runes("r"), esc)
	if a.screen != screenWatch || a.watch.r.At.IsZero() {
		t.Fatalf("esc on tasks should go back to Deploy watch: screen %v", a.screen)
	}
	a, _ = press(t, a, runes("l"))
	if a.screen != screenLogs {
		t.Fatalf("l should open the logs: screen %v", a.screen)
	}
	a, _ = press(t, a, esc)
	if a.screen != screenWatch {
		t.Fatalf("esc on logs should go back to Deploy watch: screen %v", a.screen)
	}
	a, _ = press(t, a, runes("?"))
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "Keys on Deploy watch") || !strings.Contains(view, "DescribeTargetHealth") {
		t.Errorf("? should show the Deploy watch keys:\n%s", view)
	}
	checkFits(t, "Deploy watch help", a.View().Content)
}

func TestWatchNotForAppRunner(t *testing.T) {
	a := demoService(t, "acme-dev", "storefront-web")
	a, _ = press(t, a, runes("w"))
	if a.screen != screenService || !strings.Contains(ansi.Strip(a.View().Content), "Deploy watch is for ECS services only") {
		t.Errorf("w on App Runner should say why not:\n%s", ansi.Strip(a.View().Content))
	}
}

// After watching a deploy go on, the Service screen is out of date: esc
// reads it again. With nothing going on, esc reads nothing.
func TestWatchEscRereadsAfterDeploy(t *testing.T) {
	for _, c := range []struct {
		profile, name string
		want          int
	}{{"acme-staging", "ledger-api", 1}, {"acme-dev", "storefront-api", 0}} {
		a := demoService(t, c.profile, c.name)
		reads := 0
		describe := a.svc.describe
		a.svc.describe = func(ctx context.Context, profile string, s inventory.Service) (inventory.Detail, error) {
			reads++
			return describe(ctx, profile, s)
		}
		a, _ = press(t, a, runes("w"), esc)
		if a.screen != screenService || reads != c.want || a.svc.target.Name != c.name {
			t.Errorf("%s: esc from Deploy watch read the service %d times, want %d", c.name, reads, c.want)
		}
	}
}
