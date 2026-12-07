package demo

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/logs"
)

// Detail answers like inventory.Describe would, with made-up details. The
// deploys and events follow the service's state, so each state's screen can
// be seen.
func Detail(_ context.Context, profile string, s inventory.Service) (inventory.Detail, error) {
	account, ok := accounts[profile]
	if !ok {
		return inventory.Detail{}, errors.New("demo: no details for profile " + profile)
	}
	now := time.Now()
	d := inventory.Detail{Service: s, At: now}
	d.Settings, d.EnvFiles = demoSettings(profile, account, s)
	link(&d.Service, d.Settings)
	if s.Kind == inventory.KindAppRunner {
		d.Service.ARN = "arn:aws:apprunner:eu-west-1:" + account + ":service/" + s.Name + "/0a1b2c3d4e5f"
		d.Service.URL = "x7k2p9m4qd.eu-west-1.awsapprunner.com"
		d.CPU, d.Memory = "1 vCPU", "2 GB"
		d.HealthCheck = "HTTP /health"
		d.Source = image(account, s)
		d.Service.Image = d.Source
		d.InstanceRole = s.Name + "-instance"
		d.Logs = []logs.Source{{Group: "/aws/apprunner/" + s.Name + "/0a1b2c3d4e5f/application"}}
		return d, nil
	}

	d.Service.ARN = "arn:aws:ecs:eu-west-1:" + account + ":service/" + s.Cluster + "/" + s.Name
	d.CPU, d.Memory = "0.5 vCPU", "1 GB"
	d.TaskRole = s.Name + "-task"
	d.ExecutionRole = s.Name + "-execution"
	d.Containers = []inventory.Container{{
		Name:      "app",
		Image:     image(account, s),
		Essential: true,
		Ports:     []int{8080},
	}}
	d.Service.Image = d.Containers[0].Image
	d.Logs = []logs.Source{{Group: "/ecs/" + s.Name, StreamPrefix: "ecs/app/", Container: "app"}}
	// storefront-api has a sidecar that sends its logs on.
	if s.Name == "storefront-api" {
		d.Containers = append(d.Containers, inventory.Container{
			Name:  "log-router",
			Image: "public.ecr.aws/aws-observability/aws-for-fluent-bit:stable",
		})
	}

	prefix := "(service " + s.Name + ") "
	ago := func(m time.Duration) time.Time { return s.LastDeploy.Add(-m) }
	current := inventory.Deployment{
		Status: "PRIMARY", Rollout: "COMPLETED", Reason: "ECS deployment completed.",
		Version: s.Version, Started: s.LastDeploy, Running: s.Running, Desired: s.Desired,
	}
	switch s.State {
	case inventory.StateDeploying:
		current.Rollout, current.Reason = "IN_PROGRESS", "ECS deployment in progress."
		d.Service.Deployments = []inventory.Deployment{current, {
			Status: "ACTIVE", Rollout: "COMPLETED", Reason: "ECS deployment completed.",
			Version: previous(s.Version), Started: ago(26 * time.Hour), Running: 1, Desired: 1,
		}}
		d.Service.Events = []inventory.Event{
			{At: now.Add(-time.Minute), Message: prefix + "has started 1 tasks: (task 9f3e1c2a)."},
			{At: s.LastDeploy, Message: prefix + "has begun a deployment."},
		}
	case inventory.StateFailed:
		current.Rollout = "FAILED"
		current.Reason = "ECS deployment circuit breaker: tasks failed to start."
		d.Service.Deployments = []inventory.Deployment{current}
		d.Service.Events = []inventory.Event{
			{At: now.Add(-30 * time.Minute), Message: prefix + "deployment failed: tasks failed to start."},
			{At: now.Add(-33 * time.Minute), Message: prefix + "has stopped 1 running tasks: (task 4b8d0e7f). Essential container in task exited."},
			{At: now.Add(-36 * time.Minute), Message: prefix + "has started 1 tasks: (task 4b8d0e7f)."},
		}
	case inventory.StateDegraded:
		d.Service.Deployments = []inventory.Deployment{current}
		d.Service.Events = []inventory.Event{
			{At: now.Add(-12 * time.Minute), Message: prefix + "has stopped 1 running tasks: (task 7c2a5d1e). Task failed container health checks."},
			{At: now.Add(-2 * time.Hour), Message: prefix + "has reached a steady state."},
		}
	default:
		d.Service.Deployments = []inventory.Deployment{current}
		d.Service.Events = []inventory.Event{
			{At: now.Add(-15 * time.Minute), Message: prefix + "has reached a steady state."},
			{At: s.LastDeploy, Message: prefix + "has reached a steady state."},
		}
	}
	return d, nil
}

// previous is the version before v: "ledger-api:18" gives "ledger-api:17".
func previous(v string) string {
	family, rev, _ := strings.Cut(v, ":")
	n, err := strconv.Atoi(rev)
	if err != nil || n <= 1 {
		return v
	}
	return family + ":" + strconv.Itoa(n-1)
}

// image is the made-up image a demo service runs. Its tag looks like a
// commit, made from the name and version, so each version has its own.
func image(account string, s inventory.Service) string {
	sum := sha1.Sum([]byte(s.Name + "@" + s.Version))
	return account + ".dkr.ecr.eu-west-1.amazonaws.com/" + s.Name + ":" + hex.EncodeToString(sum[:])[:7]
}
