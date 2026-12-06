package inventory

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
	elb "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
)

// Rollout is what Deploy watch shows: an ECS service's deploys, the tasks
// ECS wants running, and how its load balancer sees them.
type Rollout struct {
	Service Service // with its deploys and newest events
	// Images is the image of each version in Deployments, like
	// "ledger-api:19" → "…/ledger-api:b58d1e7". A version whose image
	// cannot be read is left out.
	Images map[string]string
	Tasks  []Task // the tasks ECS wants running, with their addresses
	// TargetGroups are the ARNs of the load balancer target groups the
	// service is in; empty when it has no load balancer.
	TargetGroups []string
	Targets      []Target
	// TargetErr says why the targets could not be read, like a missing
	// permission; "" when they were read.
	TargetErr string
	At        time.Time // when it was read
}

// Target is one task (or server) as a load balancer target group sees it.
type Target struct {
	Group string // the target group's name
	ID    string // an IP address, or a server's instance ID
	Port  int
	// State is healthy, initial (checks still running), unhealthy,
	// draining, unused, or unavailable.
	State  string
	Reason string // like Target.ResponseCodeMismatch; "" when healthy
	Detail string // the reason in AWS's words
	// Task and Version are the task behind the target, when its address
	// matches one; "" otherwise.
	Task, Version string
}

// RolloutFunc reads a Rollout. The real one is ReadRollout; the demo and
// tests use made-up ones.
type RolloutFunc func(ctx context.Context, profile string, s Service) (Rollout, error)

// images keeps the image of each task definition read. A task definition
// never changes, so watching a deploy reads each one once.
var images sync.Map // "profile region version" → image

// ReadRollout reads how a deploy of an ECS service is going. All calls are
// read-only and free:
//
//   - ecs:DescribeServices for the deploys and events
//   - ecs:DescribeTaskDefinition once per version, for its image
//   - ecs:ListTasks and ecs:DescribeTasks for the tasks ECS wants running
//   - elasticloadbalancing:DescribeTargetHealth once per target group
//
// If the targets cannot be read, TargetErr says why and the rest is still
// returned.
func ReadRollout(ctx context.Context, profile string, s Service) (Rollout, error) {
	if s.Kind != KindECS {
		return Rollout{}, errors.New("Deploy watch is for ECS services only, for now")
	}
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return Rollout{}, err
	}
	client := ecs.NewFromConfig(cfg)
	res, err := client.DescribeServices(ctx, &ecs.DescribeServicesInput{
		Cluster:  aws.String(s.Cluster),
		Services: []string{s.Name},
	})
	if err != nil {
		return Rollout{}, err
	}
	if len(res.Services) == 0 {
		return Rollout{}, errors.New("the service was not found; it may have been deleted")
	}
	raw := res.Services[0]
	r := Rollout{Service: fromECS(raw, s.Cluster), Images: map[string]string{}, At: time.Now()}
	for _, lb := range raw.LoadBalancers {
		if arn := aws.ToString(lb.TargetGroupArn); arn != "" && !contains(r.TargetGroups, arn) {
			r.TargetGroups = append(r.TargetGroups, arn)
		}
	}

	// The image of each version. A failure here only hides the image.
	for _, d := range r.Service.Deployments {
		key := profile + " " + cfg.Region + " " + d.Version
		if img, ok := images.Load(key); ok {
			r.Images[d.Version] = img.(string)
			continue
		}
		td, err := client.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{TaskDefinition: aws.String(d.Version)})
		if err != nil || td.TaskDefinition == nil {
			continue
		}
		var d2 Detail
		fromTaskDefinition(&d2, *td.TaskDefinition)
		if img := MainImage(r.Service.Name, d2.Containers); img != "" {
			images.Store(key, img)
			r.Images[d.Version] = img
		}
	}
	r.Service.Image = r.Images[r.Service.Version]

	if r.Tasks, err = listTasks(ctx, client, s, ecstypes.DesiredStatusRunning); err != nil {
		return Rollout{}, err
	}
	r.Tasks = SortTasks(r.Tasks)

	lb := elb.NewFromConfig(cfg)
	for _, arn := range r.TargetGroups {
		out, err := lb.DescribeTargetHealth(ctx, &elb.DescribeTargetHealthInput{TargetGroupArn: aws.String(arn)})
		if err != nil {
			r.TargetErr = problem("Load balancer targets", err)
			r.Targets = nil
			break
		}
		for _, t := range out.TargetHealthDescriptions {
			target := Target{Group: TargetGroupName(arn)}
			if t.Target != nil {
				target.ID = aws.ToString(t.Target.Id)
				target.Port = int(aws.ToInt32(t.Target.Port))
			}
			if h := t.TargetHealth; h != nil {
				target.State, target.Reason, target.Detail = string(h.State), string(h.Reason), aws.ToString(h.Description)
			}
			r.Targets = append(r.Targets, target)
		}
	}
	MatchTargets(r.Targets, r.Tasks)
	return r, nil
}

// contains reports whether list holds s.
func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// TargetGroupName is the name in a target group ARN,
// arn:aws:elasticloadbalancing:<region>:<account>:targetgroup/<name>/<id>.
func TargetGroupName(arn string) string {
	_, rest, ok := strings.Cut(arn, ":targetgroup/")
	if !ok {
		return arn
	}
	name, _, _ := strings.Cut(rest, "/")
	return name
}

// MatchTargets fills in the task and version behind each target whose ID is
// a task's address. Targets that are servers, not tasks, stay as they are.
func MatchTargets(targets []Target, tasks []Task) {
	byIP := map[string]Task{}
	for _, t := range tasks {
		if t.IP != "" {
			byIP[t.IP] = t
		}
	}
	for i, tg := range targets {
		if t, ok := byIP[tg.ID]; ok {
			targets[i].Task, targets[i].Version = t.ID, t.Version
		}
	}
}

// StepState is how far one step of a rollout is.
type StepState int

const (
	StepWaiting StepState = iota // not started, waiting for an earlier step
	StepWorking                  // going on now
	StepDone
	StepFailed
	StepSkipped // does not apply to this service, or cannot be read
)

// Step is one step of a rollout, in a few words.
type Step struct {
	Name  string
	State StepState
	Text  string
}

// Progress is a rollout in a few words: one line for the whole, and its
// steps in order.
type Progress struct {
	State    StepState // StepWorking, StepDone, or StepFailed
	Version  string    // the version being rolled out, or the last one
	Started  time.Time
	Finished time.Time // about when it finished or failed; zero while it goes on
	Reason   string    // why it failed, in AWS's words
	Steps    []Step
}

// Took says how long the rollout ran, or has run so far at now.
func (p Progress) Took(now time.Time) string {
	end := p.Finished
	if end.IsZero() {
		end = now
	}
	if p.Started.IsZero() {
		return "?"
	}
	return Since(end, p.Started)
}

// RolloutProgress works out the steps of a rollout. ok is false when ECS
// reports no deploy at all.
func RolloutProgress(r Rollout) (p Progress, ok bool) {
	deps := r.Service.Deployments
	if len(deps) == 0 || deps[0].Status != "PRIMARY" {
		return Progress{}, false
	}
	now, old := deps[0], deps[1:]
	p = Progress{Version: now.Version, Started: now.Started, Reason: now.Reason}
	oldRunning := 0
	for _, d := range old {
		oldRunning += d.Running
	}
	failed := now.Rollout == "FAILED"
	// Services without the deployment circuit breaker report no rollout
	// state; then the deploy is done when only it is left, at full size.
	done := now.Rollout == "COMPLETED" ||
		(now.Rollout == "" && len(old) == 0 && now.Running >= now.Desired)
	switch {
	case failed:
		p.State, p.Finished = StepFailed, now.Updated
	case done:
		p.State, p.Finished = StepDone, now.Updated
	default:
		p.State = StepWorking
	}

	// 1. The new version.
	text := now.Version
	if tag := ImageTag(r.Images[now.Version]); tag != "" {
		text += " · image " + tag
	}
	if len(old) > 0 {
		text += " · replacing " + old[0].Version
		if tag := ImageTag(r.Images[old[0].Version]); tag != "" {
			text += " (" + tag + ")"
		}
	}
	p.Steps = append(p.Steps, Step{"New version", StepDone, text})

	// 2. Its tasks start.
	tasks := Step{Name: "New tasks"}
	tasks.Text = fmt.Sprintf("%d of %d running", now.Running, now.Desired)
	if now.Pending > 0 {
		tasks.Text += fmt.Sprintf(", %d starting", now.Pending)
	}
	if now.Failed > 0 {
		tasks.Text += fmt.Sprintf(", %d failed", now.Failed)
	}
	switch {
	case now.Running >= now.Desired:
		tasks.State = StepDone
	case failed || done:
		// Too few running after the deploy ended: tasks keep stopping.
		tasks.State = StepFailed
	default:
		tasks.State = StepWorking
	}
	p.Steps = append(p.Steps, tasks)

	// 3. The load balancer finds them healthy.
	p.Steps = append(p.Steps, healthStep(r, now, tasks.State, failed || done))

	// 4. The old version stops.
	drain := Step{Name: "Old version"}
	switch {
	case len(old) == 0:
		drain.State, drain.Text = StepDone, "none left running"
	case oldRunning == 0:
		drain.State, drain.Text = StepWorking, old[0].Version+" is stopping"
	default:
		drain.State = StepWaiting
		if tasks.State == StepDone {
			drain.State = StepWorking
		}
		drain.Text = old[0].Version + " still runs " + plural(oldRunning, "task")
	}
	if n := countState(r.Targets, "draining"); n > 0 && len(old) > 0 {
		drain.Text += fmt.Sprintf(" · %d draining", n)
	}
	p.Steps = append(p.Steps, drain)

	// 5. ECS calls it done.
	end := Step{Name: "Finished"}
	switch p.State {
	case StepDone:
		end.State, end.Text = StepDone, "took "+p.Took(r.At)
	case StepFailed:
		end.State, end.Text = StepFailed, "failed after "+p.Took(r.At)
		if now.Reason != "" {
			end.Text += ": " + now.Reason
		}
	default:
		end.State, end.Text = StepWorking, "going for "+p.Took(r.At)
	}
	p.Steps = append(p.Steps, end)
	return p, true
}

// healthStep is how the load balancer sees the new version's tasks. over
// is true once the deploy finished or failed.
func healthStep(r Rollout, now Deployment, tasks StepState, over bool) Step {
	step := Step{Name: "Health checks"}
	switch {
	case r.TargetErr != "":
		step.State, step.Text = StepSkipped, "cannot read: "+r.TargetErr
		return step
	case len(r.TargetGroups) == 0:
		step.State, step.Text = StepSkipped, "no load balancer; ECS checks the containers only"
		return step
	}
	// Count the new version's targets when tasks could be matched, and
	// every target when not (servers, not tasks, behind the load balancer).
	matched := false
	for _, t := range r.Targets {
		matched = matched || t.Version != ""
	}
	counts := map[string]int{}
	for _, t := range r.Targets {
		if !matched || t.Version == now.Version {
			counts[t.State]++
		}
	}
	var parts []string
	for _, s := range []string{"healthy", "initial", "unhealthy", "draining", "unavailable", "unused"} {
		if counts[s] > 0 {
			word := s
			if s == "initial" {
				word = "checking"
			}
			parts = append(parts, fmt.Sprintf("%d %s", counts[s], word))
		}
	}
	step.Text = strings.Join(parts, ", ")
	switch {
	case step.Text != "":
	case matched:
		step.Text = "no new task is a target yet"
	default:
		step.Text = "no targets yet"
	}
	if !matched && len(r.Targets) > 0 {
		step.Text += " (all versions)"
	}
	switch {
	case counts["healthy"] >= now.Desired && counts["initial"] == 0 && counts["unhealthy"] == 0:
		step.State = StepDone
	case over || counts["unhealthy"] > 0 && tasks != StepWorking:
		step.State = StepFailed
	case tasks == StepWaiting || counts["initial"]+counts["healthy"]+counts["unhealthy"] == 0:
		step.State = StepWaiting
	default:
		step.State = StepWorking
	}
	return step
}

// countState counts the targets in state.
func countState(targets []Target, state string) int {
	n := 0
	for _, t := range targets {
		if t.State == state {
			n++
		}
	}
	return n
}

// plural is "1 task" or "3 tasks".
func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// RolloutCommands are the AWS CLI commands that read what Deploy watch
// shows. Binnacle shows them and never runs them.
func RolloutCommands(r Rollout, profile, region string) []string {
	end := " --profile " + profile
	if region != "" {
		end += " --region " + region
	}
	s := r.Service
	out := []string{
		"aws ecs describe-services --cluster " + s.Cluster + " --services " + s.Name + end,
		"aws ecs list-tasks --cluster " + s.Cluster + " --service-name " + s.Name + " --desired-status RUNNING" + end,
	}
	for _, arn := range r.TargetGroups {
		out = append(out, "aws elbv2 describe-target-health --target-group-arn "+arn+end)
	}
	return out
}
