package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/inventory"
)

func TestHomeShowsImageTag(t *testing.T) {
	a := demoHome(t, "acme-staging")
	view := ansi.Strip(a.View().Content)
	for _, s := range a.home.snap.Services {
		tag := inventory.ImageTag(s.Image)
		if tag == "" || !strings.Contains(view, tag) {
			t.Errorf("Home should show %s's image tag %q:\n%s", s.Name, tag, view)
		}
	}
}

func TestVersionText(t *testing.T) {
	tests := []struct {
		s    inventory.Service
		want string
	}{
		{inventory.Service{Version: "app:3", Image: "repo/app:b58d1e7"}, "b58d1e7"},
		{inventory.Service{Version: "app:3", Image: "repo/app"}, "latest"},
		{inventory.Service{Version: "app:3"}, "app:3"},
	}
	for _, tt := range tests {
		if got := versionText(tt.s); got != tt.want {
			t.Errorf("versionText(%+v) = %q, want %q", tt.s, got, tt.want)
		}
	}
}

func TestTasksFlow(t *testing.T) {
	// ledger-api in acme-dev is the failed demo service.
	a := demoService(t, "acme-dev", "ledger-api")
	a, _ = press(t, a, runes("t"))
	view := ansi.Strip(a.View().Content)
	if a.screen != screenTasks || len(a.tasks.tasks) != 3 ||
		!strings.Contains(view, "3 stopped recently") ||
		!strings.Contains(view, "Stopped: Essential container in task exited (EssentialContainerExited)") ||
		!strings.Contains(view, "app: stopped, exit code 1") {
		t.Fatalf("t should list the stopped tasks and why:\n%s", view)
	}
	checkFits(t, "tasks", a.View().Content)

	// l reads the logs of that task only, from its start to its stop.
	id := a.tasks.tasks[0].ID
	a, _ = press(t, a, runes("l"))
	v := a.logs
	if a.screen != screenLogs || !v.fixed() || v.follow || len(v.sources) != 1 ||
		v.sources[0].StreamPrefix != "ecs/app/"+id || !strings.Contains(ansi.Strip(a.View().Content), "task "+id[:8]) {
		t.Fatalf("l should open the task's logs: %+v", v.sources)
	}
	if view := ansi.Strip(a.View().Content); strings.Contains(view, "f follow") || strings.Contains(view, "[ ] range") {
		t.Errorf("a task's logs have nothing to follow and no range to change, so the keys line should not offer f or [ ]:\n%s", view)
	}
	cmds := a.logCommands()
	if len(cmds) != 1 || strings.Contains(cmds[0], "--follow") || !strings.Contains(cmds[0], "--since 20") {
		t.Errorf("a fixed range's command should read from a time, not follow: %q", cmds)
	}
	checkFits(t, "task logs", a.View().Content)

	// esc goes back to the tasks, then to the service.
	a, _ = press(t, a, esc)
	if a.screen != screenTasks {
		t.Fatalf("esc from task logs should go to the tasks: screen %v", a.screen)
	}
	a, _ = press(t, a, esc)
	if a.screen != screenService {
		t.Errorf("esc from the tasks should go to the service: screen %v", a.screen)
	}
}

func TestTasksHealthAndStarting(t *testing.T) {
	a := demoService(t, "acme-dev", "helpdesk-api") // degraded: 1 of 2
	a, _ = press(t, a, runes("t"))
	view := ansi.Strip(a.View().Content)
	if !strings.Contains(view, "1 running or starting · 2 stopped recently") || !strings.Contains(view, "running") {
		t.Errorf("should show the running task and the two that failed health checks:\n%s", view)
	}
	a, _ = press(t, a, runes("j"))
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "failed ELB health checks") {
		t.Errorf("the stopped task should say why:\n%s", view)
	}

	a = demoService(t, "acme-staging", "ledger-api") // deploying
	a, _ = press(t, a, runes("t"))
	if view := ansi.Strip(a.View().Content); !strings.Contains(view, "pending") {
		t.Errorf("a deploying service should show its starting task:\n%s", view)
	}
}

func TestTasksNotForAppRunner(t *testing.T) {
	a := demoService(t, "acme-staging", "storefront-web")
	a, cmd := press(t, a, runes("t"))
	if a.screen != screenService || cmd != nil || !strings.Contains(a.svc.note, "App Runner") {
		t.Errorf("t on App Runner should only explain: screen %v, note %q", a.screen, a.svc.note)
	}
}

func TestTwinLogs(t *testing.T) {
	a := demoService(t, "acme-staging", "storefront-api")
	a, _ = press(t, a, runes("l"))
	a, _ = press(t, a, runes("k"), runes("k"))
	lines := a.logs.visibleLogs()
	anchor := lines[a.logs.cursorAt(lines)].At
	at := anchor.Local().Format("15:04:05")

	// t finds the app in four other places, so it asks which: it does not
	// go to the first profile in the list on its own.
	a, _ = press(t, a, runes("t"))
	view := ansi.Strip(a.View().Content)
	if len(a.logs.choose) != 4 || a.logs.profile != "" || !strings.Contains(view, "Same time ("+at+") in which environment?") {
		t.Fatalf("t should ask where to go:\n%s", view)
	}
	for _, want := range []string{"1  acme-dev", "2  acme-prod", "profile acme-main", "1-9 pick"} {
		if !strings.Contains(view, want) {
			t.Errorf("the choice should show %q:\n%s", want, view)
		}
	}
	checkFits(t, "choosing", a.View().Content)
	// esc cancels, and nothing opens.
	if a, _ = press(t, a, esc); a.logs.choose != nil || a.logs.prev != nil {
		t.Fatal("esc should cancel the choice")
	}

	// ↓ and enter open the second: acme-prod, at the same time.
	a, _ = press(t, a, runes("t"), runes("j"), enter)
	v := a.logs
	view = ansi.Strip(a.View().Content)
	if v.profile != "acme-prod" || v.prev == nil || !v.fixed() || !v.anchor.Equal(anchor) ||
		!strings.Contains(view, "at "+at) {
		t.Fatalf("enter should open acme-prod at the same time:\n%s", view)
	}
	if cmds := a.logCommands(); !strings.Contains(cmds[0], "--profile acme-prod") {
		t.Errorf("the command should use acme-prod: %q", cmds)
	}
	// The top bar says whose logs these are, and their environment.
	if bar := topLine(a); !strings.Contains(bar, "logs from acme-prod · eu-west-1") ||
		!strings.Contains(bar, "PRODUCTION") || strings.Contains(bar, "STAGING") {
		t.Errorf("the top bar should name acme-prod and production: %q", bar)
	}
	m, _ := a.Update(tea.WindowSizeMsg{Width: 140, Height: 24})
	if bar := topLine(m.(App)); !strings.Contains(bar, "logs from profile acme-prod · region eu-west-1 · Home is on acme-staging") {
		t.Errorf("a wide top bar should say it all: %q", bar)
	}
	checkFits(t, "twin logs", a.View().Content)

	// t from there offers the others (not staging, where t started, nor
	// prod, showing now); a number opens one at once.
	a, _ = press(t, a, runes("t"))
	if len(a.logs.choose) != 3 {
		t.Fatalf("t again should offer 3, got %d", len(a.logs.choose))
	}
	a, _ = press(t, a, runes("1"))
	if a.logs.profile != "acme-dev" || a.logs.choose != nil {
		t.Errorf("1 should open acme-dev, got %q", a.logs.profile)
	}

	// esc goes back to staging's logs, following again, and the top bar
	// is acme-staging's again.
	a, cmd := press(t, a, esc)
	if a.screen != screenLogs || a.logs.profile != "" || a.logs.prev != nil || !a.logs.follow || cmd == nil {
		t.Errorf("esc should go back to the first logs, following: %+v", a.logs.profile)
	}
	if bar := topLine(a); !strings.Contains(bar, "profile acme-staging") || strings.Contains(bar, "logs from") {
		t.Errorf("back on staging's logs, the bar should be acme-staging's: %q", bar)
	}
}

func TestTwinNone(t *testing.T) {
	// ledger-reports runs only in acme-staging.
	a := demoService(t, "acme-staging", "ledger-reports")
	a, _ = press(t, a, runes("l"), runes("t"))
	if a.logs.prev != nil || !strings.Contains(a.logs.note, "No other environment has ledger-reports") {
		t.Errorf("t should say no other environment has it: %q", a.logs.note)
	}
}

func TestCLIRegion(t *testing.T) {
	a := demoHome(t, "acme-staging")
	if r := a.cliRegion("acme-staging"); r != "" {
		t.Errorf("the profile's own region needs no flag, got %q", r)
	}
	a = typePalette(t, a, "region us-west-2")
	if r := a.cliRegion("acme-staging"); r != "us-west-2" {
		t.Errorf("a picked region needs --region, got %q", r)
	}
	if r := a.cliRegion("acme-prod"); r != "" {
		t.Errorf("other profiles keep their own region, got %q", r)
	}
}
