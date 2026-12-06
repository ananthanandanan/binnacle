package inventory

import (
	"strings"
	"testing"
	"time"
)

func TestTargetGroupName(t *testing.T) {
	arn := "arn:aws:elasticloadbalancing:eu-west-1:123456789012:targetgroup/ledger-api-tg/0a1b2c3d4e5f6a7b"
	if got := TargetGroupName(arn); got != "ledger-api-tg" {
		t.Errorf("TargetGroupName = %q", got)
	}
	if got := TargetGroupName("not-an-arn"); got != "not-an-arn" {
		t.Errorf("TargetGroupName of a plain name = %q", got)
	}
}

func TestMatchTargets(t *testing.T) {
	targets := []Target{{ID: "10.0.1.5"}, {ID: "i-0abc"}}
	MatchTargets(targets, []Task{{ID: "aaa", Version: "ledger-api:19", IP: "10.0.1.5"}, {ID: "bbb"}})
	if targets[0].Task != "aaa" || targets[0].Version != "ledger-api:19" {
		t.Errorf("first target not matched: %+v", targets[0])
	}
	if targets[1].Task != "" {
		t.Errorf("a server target was matched: %+v", targets[1])
	}
}

// rollout is a two-version rollout with one target group.
func rollout(now, old Deployment, targets ...Target) Rollout {
	deps := []Deployment{now}
	if old.Version != "" {
		deps = append(deps, old)
	}
	return Rollout{
		Service:      Service{Deployments: deps},
		Images:       map[string]string{"ledger-api:19": "x/ledger-api:b58d1e7", "ledger-api:18": "x/ledger-api:a1c2d3e"},
		TargetGroups: []string{"arn:aws:elasticloadbalancing:eu-west-1:123456789012:targetgroup/ledger-api-tg/1"},
		Targets:      targets,
		At:           time.Date(2026, 5, 4, 12, 5, 0, 0, time.UTC),
	}
}

func steps(t *testing.T, r Rollout) (Progress, string) {
	t.Helper()
	p, ok := RolloutProgress(r)
	if !ok {
		t.Fatal("no progress")
	}
	var b strings.Builder
	for _, s := range p.Steps {
		b.WriteString(s.Name + "=" + []string{"waiting", "working", "done", "failed", "skipped"}[s.State] + ": " + s.Text + "\n")
	}
	return p, b.String()
}

func TestRolloutProgressGoing(t *testing.T) {
	start := time.Date(2026, 5, 4, 12, 2, 0, 0, time.UTC)
	r := rollout(
		Deployment{Status: "PRIMARY", Rollout: "IN_PROGRESS", Version: "ledger-api:19", Started: start, Running: 1, Desired: 2, Pending: 1},
		Deployment{Status: "ACTIVE", Rollout: "COMPLETED", Version: "ledger-api:18", Running: 2, Desired: 2},
		Target{ID: "10.0.0.1", State: "healthy", Version: "ledger-api:18"},
		Target{ID: "10.0.0.2", State: "healthy", Version: "ledger-api:18"},
		Target{ID: "10.0.0.3", State: "initial", Version: "ledger-api:19"},
	)
	p, got := steps(t, r)
	want := "New version=done: ledger-api:19 · image b58d1e7 · replacing ledger-api:18 (a1c2d3e)\n" +
		"New tasks=working: 1 of 2 running, 1 starting\n" +
		"Health checks=working: 1 checking\n" +
		"Old version=waiting: ledger-api:18 still runs 2 tasks\n" +
		"Finished=working: going for 3m\n"
	if got != want || p.State != StepWorking {
		t.Errorf("steps:\n%s\nwant:\n%s", got, want)
	}
}

func TestRolloutProgressDone(t *testing.T) {
	start := time.Date(2026, 5, 4, 11, 0, 0, 0, time.UTC)
	r := rollout(
		Deployment{Status: "PRIMARY", Rollout: "COMPLETED", Version: "ledger-api:19", Started: start,
			Updated: start.Add(4 * time.Minute), Running: 1, Desired: 1},
		Deployment{},
		Target{ID: "10.0.0.3", State: "healthy", Version: "ledger-api:19"},
	)
	p, got := steps(t, r)
	if p.State != StepDone || !strings.Contains(got, "Finished=done: took 4m") ||
		!strings.Contains(got, "Health checks=done: 1 healthy") || !strings.Contains(got, "Old version=done") {
		t.Errorf("steps:\n%s", got)
	}
}

func TestRolloutProgressFailed(t *testing.T) {
	r := rollout(
		Deployment{Status: "PRIMARY", Rollout: "FAILED", Version: "ledger-api:19", Running: 0, Desired: 1, Failed: 3,
			Reason: "ECS deployment circuit breaker: tasks failed to start."},
		Deployment{},
	)
	r.TargetGroups = nil
	p, got := steps(t, r)
	if p.State != StepFailed || !strings.Contains(got, "New tasks=failed: 0 of 1 running, 3 failed") ||
		!strings.Contains(got, "Health checks=skipped: no load balancer") ||
		!strings.Contains(got, "tasks failed to start") {
		t.Errorf("steps:\n%s", got)
	}
}

func TestRolloutProgressUnreadableTargets(t *testing.T) {
	r := rollout(Deployment{Status: "PRIMARY", Rollout: "IN_PROGRESS", Version: "ledger-api:19", Desired: 1}, Deployment{})
	r.TargetErr = "Load balancer targets: AccessDenied (no permission)"
	_, got := steps(t, r)
	if !strings.Contains(got, "Health checks=skipped: cannot read: Load balancer targets: AccessDenied") {
		t.Errorf("steps:\n%s", got)
	}
}

func TestRolloutProgressNone(t *testing.T) {
	if _, ok := RolloutProgress(Rollout{}); ok {
		t.Error("no deploys should give no progress")
	}
}

func TestRolloutCommands(t *testing.T) {
	r := rollout(Deployment{Status: "PRIMARY"}, Deployment{})
	r.Service.Cluster, r.Service.Name = "acme", "ledger-api"
	got := strings.Join(RolloutCommands(r, "acme-dev", ""), "\n")
	if !strings.Contains(got, "aws elbv2 describe-target-health --target-group-arn arn:aws:elasticloadbalancing:eu-west-1:123456789012:targetgroup/ledger-api-tg/1 --profile acme-dev") ||
		!strings.Contains(got, "aws ecs describe-services --cluster acme --services ledger-api --profile acme-dev") {
		t.Errorf("commands:\n%s", got)
	}
}
