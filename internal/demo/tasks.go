package demo

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// Tasks answers like inventory.Tasks would, with made-up tasks that follow
// the service's state: a failed service has tasks that stopped with an
// exit code, a degraded one has tasks that failed health checks, and a
// deploying one has a task still starting.
func Tasks(_ context.Context, profile string, s inventory.Service) ([]inventory.Task, error) {
	if _, ok := accounts[profile]; !ok {
		return nil, errors.New("demo: no tasks for profile " + profile)
	}
	if s.Kind != inventory.KindECS {
		return nil, errors.New("demo: only ECS services have tasks")
	}
	id := func(i int) string {
		sum := sha1.Sum(fmt.Appendf(nil, "%s/%s/%d", profile, s.Name, i))
		return hex.EncodeToString(sum[:16])
	}
	running := func(i int, started time.Time) inventory.Task {
		return inventory.Task{
			ID: id(i), Version: s.Version, Status: "RUNNING", Desired: "RUNNING", Health: "HEALTHY", Started: started,
			Containers: []inventory.TaskContainer{{Name: "app", Status: "RUNNING", Health: "HEALTHY"}},
		}
	}
	stopped := func(i int, at time.Time, code, reason string, exit int, ctrReason string) inventory.Task {
		return inventory.Task{
			ID: id(i), Version: s.Version, Status: "STOPPED", Desired: "STOPPED", Health: "UNKNOWN",
			Started: at.Add(-90 * time.Second), Stopped: at, StopCode: code, StopReason: reason,
			Containers: []inventory.TaskContainer{{Name: "app", Status: "STOPPED", ExitCode: exit, HasExit: exit >= 0, Reason: ctrReason}},
		}
	}

	var out []inventory.Task
	for i := range max(0, s.Running) {
		out = append(out, running(i, s.LastDeploy.Add(time.Duration(i+1)*time.Minute)))
	}
	now := time.Now()
	switch s.State {
	case inventory.StateFailed:
		for i := range 3 {
			out = append(out, stopped(10+i, now.Add(-time.Duration(4+12*i)*time.Minute),
				"EssentialContainerExited", "Essential container in task exited", 1, ""))
		}
	case inventory.StateDegraded:
		for i := range 2 {
			out = append(out, stopped(10+i, now.Add(-time.Duration(7+20*i)*time.Minute),
				"ServiceSchedulerInitiated", "Task failed ELB health checks in (target-group "+s.Name+"-tg)", 143,
				"Container stopped after failing health checks"))
		}
	case inventory.StateDeploying:
		out = append(out, inventory.Task{
			ID: id(20), Version: s.Version, Status: "PENDING", Desired: "RUNNING", Health: "UNKNOWN",
			Started:    now.Add(-40 * time.Second),
			Containers: []inventory.TaskContainer{{Name: "app", Status: "PENDING"}},
		})
	}
	return inventory.SortTasks(out), nil
}
