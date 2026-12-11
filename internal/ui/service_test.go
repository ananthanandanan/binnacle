package ui

import (
	"context"
	"errors"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"testing"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/logs"
)

// fakeDetail answers like inventory.Describe would, with made-up details.
// It never calls AWS.
func fakeDetail(_ context.Context, _ string, s inventory.Service) (inventory.Detail, error) {
	d := inventory.Detail{Service: s, At: testNow, CPU: "0.5 vCPU", Memory: "1 GB"}
	if s.Kind == inventory.KindAppRunner {
		d.Service.ARN = "arn:aws:apprunner:eu-west-1:123456789012:service/" + s.Name + "/abc"
		d.Service.URL = "abc123.eu-west-1.awsapprunner.com"
		d.HealthCheck = "HTTP /health"
		d.Source = "123456789012.dkr.ecr.eu-west-1.amazonaws.com/" + s.Name + ":2.0.1"
		d.InstanceRole = s.Name + "-instance"
		d.Logs = []logs.Source{{Group: "/aws/apprunner/" + s.Name + "/abc/application"}}
		return d, nil
	}
	d.TaskRole, d.ExecutionRole = s.Name+"-task", s.Name+"-execution"
	d.Logs = []logs.Source{{Group: "/ecs/" + s.Name, StreamPrefix: "ecs/app/", Container: "app"}}
	d.Containers = []inventory.Container{
		{Name: "app", Image: "123456789012.dkr.ecr.eu-west-1.amazonaws.com/" + s.Name + ":1.4.2", Essential: true, Ports: []int{8080}},
		{Name: "log-router", Image: "public.ecr.aws/aws-observability/aws-for-fluent-bit:stable"},
	}
	d.Service.Deployments = []inventory.Deployment{{Status: "PRIMARY", Rollout: "IN_PROGRESS",
		Reason: "ECS deployment in progress.", Version: s.Version, Started: s.LastDeploy, Running: 0, Desired: 1}}
	d.Service.Events = []inventory.Event{
		{At: testNow.Add(-time.Minute), Message: "(service " + s.Name + ") has stopped 1 running tasks: (task 4b8d0e7f). " +
			"Essential container in task exited, and this message is long so that it has to wrap."},
		{At: testNow.Add(-2 * time.Hour), Message: "(service " + s.Name + ") has reached a steady state."},
	}
	return d, nil
}

// openOn goes to Home with acme-dev, moves down n rows, and opens that
// service.
func openOn(t *testing.T, n int) App {
	t.Helper()
	a := onHome(t)
	for range n {
		a, _ = press(t, a, down)
	}
	a, _ = press(t, a, enter)
	if a.screen != screenService {
		t.Fatalf("not on the Service screen:\n%s", a.View().Content)
	}
	return a
}

// allLines is every line of the Service screen, as if the screen were tall
// and wide enough to need no scrolling or wrapping.
func allLines(a App) string {
	return strings.Join(a.serviceLines(500), "\n")
}

func TestServiceShowsECS(t *testing.T) {
	a := openOn(t, 0) // storefront-api
	text := allLines(a)
	for _, want := range []string{
		"storefront-api", "ECS · cluster acme-dev · 1/1 tasks running · 0.5 vCPU · 1 GB",
		"in progress", "ECS deployment in progress.",
		"log-router", "no (sidecar)", "ecr:storefront-api:1.4.2", "8080",
		"storefront-api-task", "storefront-api-execution",
		"has stopped 1 running tasks", "has reached a steady state.",
		"Logs", "/ecs/storefront-api", "(container app)", "Press l to read them.",
		"Command behind this",
		"aws ecs describe-services --cluster acme-dev --services storefront-api --profile acme-dev",
		"aws ecs describe-task-definition --task-definition storefront-api:55 --profile acme-dev",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("Service screen is missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "(service storefront-api)") {
		t.Error("events should not repeat the service name")
	}
}

func TestServiceShowsAppRunner(t *testing.T) {
	a := openOn(t, 2) // helpdesk-web
	text := allLines(a)
	for _, want := range []string{
		"helpdesk-web", "App Runner · 0.5 vCPU · 1 GB",
		"https://abc123.eu-west-1.awsapprunner.com", "HTTP /health",
		"ecr:helpdesk-web:2.0.1", "helpdesk-web-instance",
		"aws apprunner describe-service --service-arn arn:aws:apprunner:eu-west-1:123456789012:service/helpdesk-web/abc",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("Service screen is missing %q:\n%s", want, text)
		}
	}
}

func TestServiceFitsScreen(t *testing.T) {
	for n, name := range []string{"storefront-api", "helpdesk-web"} {
		a := openOn(t, []int{0, 2}[n])
		for _, key := range []string{"", "G"} {
			if key != "" {
				a, _ = press(t, a, runes(key))
			}
			view := a.View().Content
			if h := lipgloss.Height(view); h > 24 {
				t.Errorf("%s: view is %d lines, more than 24:\n%s", name, h, view)
			}
			for _, l := range strings.Split(view, "\n") {
				if w := lipgloss.Width(l); w > 80 {
					t.Errorf("%s: line is %d wide, more than 80: %q", name, w, l)
				}
			}
		}
	}
}

func TestServiceScrolls(t *testing.T) {
	a := openOn(t, 0)
	if strings.Contains(a.View().Content, "describe-task-definition") {
		t.Fatal("the screen should be too short for the commands at first")
	}
	if !strings.Contains(a.View().Content, "↑↓ scroll") {
		t.Error("no scroll hint")
	}
	a, _ = press(t, a, runes("G"))
	if !strings.Contains(a.View().Content, "describe-task-definition") {
		t.Errorf("G did not scroll to the end:\n%s", a.View().Content)
	}
	a, _ = press(t, a, runes("g"))
	if !strings.Contains(a.View().Content, "cluster acme-dev") {
		t.Errorf("g did not scroll to the top:\n%s", a.View().Content)
	}
}

func TestServiceNoRegionAddsRegion(t *testing.T) {
	// acme-prod sets no region, so the commands name the one Binnacle uses.
	a, _ := press(t, newTestApp(), down, down, enter, enter)
	if !strings.Contains(allLines(a), "--profile acme-prod --region us-east-1") {
		t.Errorf("commands do not add --region:\n%s", allLines(a))
	}
}

func TestServiceEscGoesBackToSameRow(t *testing.T) {
	a := openOn(t, 1) // ledger-api
	a, _ = press(t, a, esc)
	if a.screen != screenHome {
		t.Fatal("esc did not go back to Home")
	}
	if got := highlighted(a); got != "ledger-api" {
		t.Errorf("Home highlights %q, want ledger-api", got)
	}
}

func TestServiceCopy(t *testing.T) {
	a := openOn(t, 0)
	a, cmd := press(t, a, runes("c"))
	if cmd == nil {
		t.Fatal("c did not set the clipboard")
	}
	if !strings.Contains(a.View().Content, "Copied 2 commands") {
		t.Errorf("c says nothing:\n%s", a.View().Content)
	}
}

func TestServiceRefresh(t *testing.T) {
	calls := 0
	counting := func(ctx context.Context, p string, s inventory.Service) (inventory.Detail, error) {
		calls++
		return fakeDetail(ctx, p, s)
	}
	a := onHome(t).WithDetail(counting)
	a, _ = press(t, a, enter, runes("r"))
	if calls != 2 {
		t.Errorf("read the service %d times, want 2 (open, then r)", calls)
	}
}

func TestServiceError(t *testing.T) {
	failing := func(context.Context, string, inventory.Service) (inventory.Detail, error) {
		return inventory.Detail{}, errors.New("AccessDeniedException: not allowed")
	}
	a := onHome(t).WithDetail(failing)
	a, _ = press(t, a, enter)
	for _, want := range []string{"Something went wrong", "AccessDeniedException", "r try again", "esc back"} {
		if !strings.Contains(a.View().Content, want) {
			t.Errorf("error view is missing %q:\n%s", want, a.View().Content)
		}
	}
}

func TestServiceLateAnswerIsIgnored(t *testing.T) {
	a := openOn(t, 0)
	other := detailMsg{profile: "acme-dev", target: inventory.Service{Kind: inventory.KindECS, Name: "ledger-api", Cluster: "acme-dev"},
		detail: inventory.Detail{Service: inventory.Service{Name: "ledger-api"}}}
	m, _ := a.Update(other)
	if strings.Contains(allLines(m.(App)), "ledger-api") {
		t.Error("showed the details of a service that is not open")
	}
}

func TestWrap(t *testing.T) {
	plain := lipgloss.NewStyle()
	got := wrap("aws ecs describe-services --cluster acme-dev --profile acme-dev", 30, "  ", plain)
	want := []string{"  aws ecs describe-services", "  --cluster acme-dev --profile", "  acme-dev"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
	// A word longer than a line is cut into pieces.
	got = wrap("go "+strings.Repeat("x", 25), 12, "", plain)
	want = []string{"go", "xxxxxxxxxxxx", "xxxxxxxxxxxx", "x"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNoDetailMeansNoAWSCall(t *testing.T) {
	// Without WithDetail the Service screen makes no AWS calls.
	a := onHome(t)
	a.svc.describe = nil
	a, _ = press(t, a, enter)
	if !strings.Contains(a.View().Content, "service details are turned off") {
		t.Errorf("want details turned off:\n%s", a.View().Content)
	}
}

func TestServiceAnswerLandsWhileAway(t *testing.T) {
	// Open a service, and press h before its details come back. The
	// details must still land: esc from Who changed what comes back to a
	// loaded Service screen, not "Reading…" for good.
	a := demoHome(t, "acme-staging")
	m, load := a.Update(enter) // the details are read by load, not run yet
	a = m.(App)
	if a.screen != screenService || !a.svc.loading {
		t.Fatalf("should be loading the service: %v %v", a.screen, a.svc.loading)
	}
	m, _ = a.Update(runes("h"))
	a = m.(App)
	if a.screen != screenChanges {
		t.Fatalf("h should open Who changed what, on %v", a.screen)
	}
	a = settle(a, load)
	a, _ = press(t, a, esc)
	if a.screen != screenService || a.svc.loading {
		t.Fatalf("back on the Service screen it should be loaded: %v loading=%v", a.screen, a.svc.loading)
	}
	if view := a.View().Content; strings.Contains(view, "Reading ") {
		t.Errorf("still reading:\n%s", view)
	}
}

// Why: is CloudFormation's reason for a failure or a rollback. A stack
// that is only being updated has a reason too ("User Initiated"), which
// says nothing wrong, so it does not show.
func TestStackWhyOnlyWhenWrong(t *testing.T) {
	rolled := ansi.Strip(demoService(t, "acme-dev", "ledger-api").View().Content)
	if !strings.Contains(rolled, "Why: The following resource(s) failed to update") {
		t.Errorf("a rolled back stack should say why:\n%s", rolled)
	}
	working := ansi.Strip(demoService(t, "acme-staging", "ledger-api").View().Content)
	if strings.Contains(working, "User Initiated") {
		t.Errorf("a stack being updated should not show a Why line:\n%s", working)
	}
}
