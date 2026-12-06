package demo

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// watched keeps when each demo service was first watched, so a deploying
// one moves along while you look at it.
var watched sync.Map // "profile/service" → time.Time

// stepEvery is how long each step of a demo rollout takes.
const stepEvery = 8 * time.Second

// Rollout answers like inventory.ReadRollout would. A deploying service
// goes through every step, one every few seconds from when it is first
// watched: the new task starts, passes its health checks, the old one
// drains, and the deploy finishes. Other services show how their last
// deploy ended.
func Rollout(ctx context.Context, profile string, s inventory.Service) (inventory.Rollout, error) {
	if s.Kind != inventory.KindECS {
		return inventory.Rollout{}, errors.New("Deploy watch is for ECS services only, for now")
	}
	d, err := Detail(ctx, profile, s)
	if err != nil {
		return inventory.Rollout{}, err
	}
	account := accounts[profile]
	now := time.Now()
	r := inventory.Rollout{
		Service:      d.Service,
		Images:       map[string]string{},
		TargetGroups: []string{"arn:aws:elasticloadbalancing:eu-west-1:" + account + ":targetgroup/" + s.Name + "-tg/0a1b2c3d4e5f6a7b"},
		At:           now,
	}
	for _, dep := range r.Service.Deployments {
		r.Images[dep.Version] = image(account, inventory.Service{Name: s.Name, Version: dep.Version})
	}
	task := func(i int, version string, status string) inventory.Task {
		return inventory.Task{
			ID: fmt.Sprintf("%08x%024x", 0x3f2a1b9c+i*0x1111, i), Version: version, Status: status, Desired: "RUNNING",
			IP: fmt.Sprintf("10.0.%d.%d", 1+i%2, 20+i),
		}
	}
	target := func(t inventory.Task, state, reason, detail string) inventory.Target {
		return inventory.Target{Group: s.Name + "-tg", ID: t.IP, Port: 8080, State: state, Reason: reason, Detail: detail}
	}
	deps := r.Service.Deployments
	cur := &deps[0]
	cur.Updated = cur.Started.Add(3 * time.Minute)

	switch s.State {
	case inventory.StateDeploying:
		first, _ := watched.LoadOrStore(profile+"/"+s.Name, now)
		step := int(now.Sub(first.(time.Time)) / stepEvery)
		old := task(0, deps[1].Version, "RUNNING")
		r.Tasks = []inventory.Task{old}
		prefix := "(service " + s.Name + ") "
		news := task(1, cur.Version, "PENDING")
		event := func(text string) {
			r.Service.Events = append([]inventory.Event{{At: now, Message: prefix + text}}, r.Service.Events...)
		}
		cur.Updated = now
		switch {
		case step == 0:
			cur.Pending = 1
			r.Tasks = append(r.Tasks, news)
			r.Targets = []inventory.Target{target(old, "healthy", "", "")}
		case step == 1:
			news.Status, cur.Running = "RUNNING", 1
			r.Tasks = append(r.Tasks, news)
			r.Targets = []inventory.Target{target(old, "healthy", "", ""),
				target(news, "initial", "Elb.RegistrationInProgress", "Target registration is in progress")}
			event("registered 1 targets in (target-group " + s.Name + "-tg)")
		case step == 2:
			news.Status, cur.Running = "RUNNING", 1
			r.Tasks = append(r.Tasks, news)
			r.Targets = []inventory.Target{target(old, "draining", "Target.DeregistrationInProgress", "Target deregistration is in progress"),
				target(news, "healthy", "", "")}
			event("has begun draining connections on 1 tasks.")
		case step == 3:
			news.Status, cur.Running = "RUNNING", 1
			r.Tasks = []inventory.Task{news}
			deps[1].Running = 0
			r.Targets = []inventory.Target{target(news, "healthy", "", "")}
			event("has stopped 1 running tasks: (task " + old.ID[:8] + ").")
		default:
			news.Status, cur.Running = "RUNNING", 1
			r.Tasks = []inventory.Task{news}
			cur.Rollout, cur.Reason = "COMPLETED", "ECS deployment completed."
			cur.Updated = first.(time.Time).Add(4 * stepEvery)
			r.Service.Deployments = deps[:1]
			r.Targets = []inventory.Target{target(news, "healthy", "", "")}
			event("has reached a steady state.")
		}
	case inventory.StateFailed:
		cur.Failed = 3
		cur.Updated = now.Add(-30 * time.Minute)
	case inventory.StateDegraded:
		ok, bad := task(0, cur.Version, "RUNNING"), task(1, cur.Version, "RUNNING")
		r.Tasks = []inventory.Task{ok, bad}
		r.Targets = []inventory.Target{target(ok, "healthy", "", ""),
			target(bad, "unhealthy", "Target.ResponseCodeMismatch", "Health checks failed with these codes: [502]")}
	default:
		for i := range max(0, s.Running) {
			t := task(i, cur.Version, "RUNNING")
			r.Tasks = append(r.Tasks, t)
			r.Targets = append(r.Targets, target(t, "healthy", "", ""))
		}
	}
	r.Service.Running = 0
	for _, dep := range r.Service.Deployments {
		r.Service.Running += dep.Running
	}
	inventory.MatchTargets(r.Targets, r.Tasks)
	return r, nil
}
