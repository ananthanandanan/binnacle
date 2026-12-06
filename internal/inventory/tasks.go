package inventory

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
	"github.com/ananthanandanan/binnacle/internal/logs"
)

// Task is one running or recently stopped copy of an ECS service.
type Task struct {
	ID      string // the last part of the task ARN
	Version string // the task definition, like ledger-api:18
	// Status is ECS's last status: PROVISIONING, PENDING, RUNNING,
	// DEPROVISIONING, STOPPED, and a few more.
	Status   string
	Desired  string // RUNNING, or STOPPED when ECS is stopping it
	Health   string // HEALTHY, UNHEALTHY, or UNKNOWN (no health check)
	Started  time.Time
	Stopped  time.Time
	StopCode string // like EssentialContainerExited or TaskFailedToStart
	// StopReason is why it stopped, in AWS's words, like "Essential
	// container in task exited".
	StopReason string
	Containers []TaskContainer
	// IP is the task's private address, which a load balancer uses as the
	// target ID; "" when the task has no network card of its own.
	IP string
}

// TaskContainer is one container of a task.
type TaskContainer struct {
	Name     string
	Status   string
	ExitCode int  // set when HasExit is true
	HasExit  bool // the container stopped with an exit code
	Reason   string
	Health   string
}

// TasksFunc reads the tasks of one ECS service. The real one is Tasks; the
// demo and tests use made-up ones.
type TasksFunc func(ctx context.Context, profile string, s Service) ([]Task, error)

// maxStopped is how many stopped tasks are kept, the newest. ECS keeps
// stopped tasks for about an hour.
const maxStopped = 10

// Tasks reads the running and recently stopped tasks of an ECS service.
// All calls are read-only: ecs:ListTasks (once for running, once for
// stopped) and ecs:DescribeTasks. Running tasks come first, then stopped
// ones, newest first.
func Tasks(ctx context.Context, profile string, s Service) ([]Task, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return nil, err
	}
	out, err := listTasks(ctx, ecs.NewFromConfig(cfg), s,
		ecstypes.DesiredStatusRunning, ecstypes.DesiredStatusStopped)
	if err != nil {
		return nil, err
	}
	return SortTasks(out), nil
}

// listTasks reads the tasks of s that ECS wants in each of the given
// states, with ecs:ListTasks once per state and ecs:DescribeTasks.
func listTasks(ctx context.Context, client *ecs.Client, s Service, want ...ecstypes.DesiredStatus) ([]Task, error) {
	var arns []string
	for _, w := range want {
		pages := ecs.NewListTasksPaginator(client, &ecs.ListTasksInput{
			Cluster: aws.String(s.Cluster), ServiceName: aws.String(s.Name), DesiredStatus: w,
		})
		for pages.HasMorePages() {
			page, err := pages.NextPage(ctx)
			if err != nil {
				return nil, err
			}
			arns = append(arns, page.TaskArns...)
		}
	}
	var out []Task
	// DescribeTasks takes at most 100 tasks per call.
	for start := 0; start < len(arns); start += 100 {
		res, err := client.DescribeTasks(ctx, &ecs.DescribeTasksInput{
			Cluster: aws.String(s.Cluster),
			Tasks:   arns[start:min(start+100, len(arns))],
		})
		if err != nil {
			return nil, err
		}
		for _, t := range res.Tasks {
			out = append(out, fromECSTask(t))
		}
	}
	return out, nil
}

// fromECSTask turns an ECS task into a Task.
func fromECSTask(t ecstypes.Task) Task {
	task := Task{
		ID:         lastPart(aws.ToString(t.TaskArn)),
		Version:    lastPart(aws.ToString(t.TaskDefinitionArn)),
		Status:     aws.ToString(t.LastStatus),
		Desired:    aws.ToString(t.DesiredStatus),
		Health:     string(t.HealthStatus),
		Started:    aws.ToTime(t.StartedAt),
		Stopped:    aws.ToTime(t.StoppedAt),
		StopCode:   string(t.StopCode),
		StopReason: aws.ToString(t.StoppedReason),
	}
	if task.Started.IsZero() {
		task.Started = aws.ToTime(t.CreatedAt)
	}
	for _, c := range t.Containers {
		tc := TaskContainer{
			Name:   aws.ToString(c.Name),
			Status: aws.ToString(c.LastStatus),
			Reason: aws.ToString(c.Reason),
			Health: string(c.HealthStatus),
		}
		if c.ExitCode != nil {
			tc.ExitCode, tc.HasExit = int(*c.ExitCode), true
		}
		task.Containers = append(task.Containers, tc)
		for _, n := range c.NetworkInterfaces {
			if task.IP == "" {
				task.IP = aws.ToString(n.PrivateIpv4Address)
			}
		}
	}
	return task
}

// SortTasks puts tasks that are not stopped first, newest first, then at
// most maxStopped stopped ones, the newest first.
func SortTasks(tasks []Task) []Task {
	var live, stopped []Task
	for _, t := range tasks {
		if t.Status == "STOPPED" {
			stopped = append(stopped, t)
		} else {
			live = append(live, t)
		}
	}
	sort.SliceStable(live, func(i, j int) bool { return live[i].Started.After(live[j].Started) })
	sort.SliceStable(stopped, func(i, j int) bool { return stopped[i].Stopped.After(stopped[j].Stopped) })
	return append(live, stopped[:min(len(stopped), maxStopped)]...)
}

// TaskLogs narrows a service's log sources to one task. The awslogs driver
// names each stream "prefix/container/task-id", so the stream prefix of
// each source gets the task ID. Sources named some other way cannot be
// narrowed and are left out.
func TaskLogs(sources []logs.Source, taskID string) []logs.Source {
	var out []logs.Source
	for _, s := range sources {
		if s.Container == "" || !strings.HasSuffix(s.StreamPrefix, "/"+s.Container+"/") {
			continue
		}
		s.StreamPrefix += taskID
		out = append(out, s)
	}
	return out
}
