package inventory

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apprunner"
	artypes "github.com/aws/aws-sdk-go-v2/service/apprunner/types"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/aws/smithy-go"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
)

// List reads the services the profile can see, in its region. All calls
// are read-only:
//
//   - ecs:ListClusters, ecs:ListServices, ecs:DescribeServices, and
//     ecs:DescribeTaskDefinition once per version, for the image
//   - apprunner:ListServices, apprunner:DescribeService for the image, and
//     apprunner:ListTagsForResource for its tags
//
// ECS services come with their tags (ecs:DescribeServices with TAGS), when
// the login may read them. Tags sort services into products and
// environments.
//
// If ECS or App Runner cannot be read, that goes in Problems and the rest
// is still returned. The error is only for when nothing could be read.
//
// ECS and App Runner, and the ECS clusters, are read at the same time, with
// at most maxCalls calls running at once.
func List(ctx context.Context, profile string) (Snapshot, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{At: time.Now()}
	lim := newLimiter(maxCalls)

	var (
		wg                      sync.WaitGroup
		ecsServices, arServices []Service
		ecsErr, arErr           error
		ecsImgErr, arImgErr     error
	)
	ecsClient, arClient := ecs.NewFromConfig(cfg), apprunner.NewFromConfig(cfg)
	wg.Go(func() {
		if ecsServices, ecsErr = listECS(ctx, lim, ecsClient); ecsErr == nil {
			ecsImgErr = addECSImages(ctx, lim, ecsClient, ecsServices)
		}
	})
	wg.Go(func() {
		if arServices, arErr = listAppRunner(ctx, lim, arClient); arErr == nil {
			arImgErr = addAppRunnerImages(ctx, lim, arClient, arServices)
			addAppRunnerTags(ctx, lim, arClient, arServices)
		}
	})
	wg.Wait()
	if ecsErr != nil && arErr != nil {
		return Snapshot{}, ecsErr
	}
	if ecsErr != nil {
		snap.Problems = append(snap.Problems, problem("ECS", ecsErr))
	}
	if arErr != nil {
		snap.Problems = append(snap.Problems, problem("App Runner", arErr))
	}
	// A missing image is not worth an alarm: Home shows the version instead.
	if ecsImgErr != nil {
		snap.Problems = append(snap.Problems, problem("ECS images", ecsImgErr))
	}
	if arImgErr != nil {
		snap.Problems = append(snap.Problems, problem("App Runner images", arImgErr))
	}
	snap.Services = append(ecsServices, arServices...)
	Sort(snap.Services)
	return snap, nil
}

// denied reports whether AWS refused a call for lack of permission.
func denied(err error) bool {
	var apiErr smithy.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	switch apiErr.ErrorCode() {
	case "AccessDeniedException", "AccessDenied", "UnauthorizedOperation":
		return true
	}
	return false
}

// problem says in one line why a part could not be read.
func problem(what string, err error) string {
	var apiErr smithy.APIError
	switch {
	case errors.As(err, &apiErr):
		return what + ": " + apiErr.ErrorCode() + " (" + apiErr.ErrorMessage() + ")"
	case strings.Contains(err.Error(), "no such host"):
		return what + ": not available in this region"
	}
	return what + ": " + err.Error()
}

func listECS(ctx context.Context, lim limiter, client *ecs.Client) ([]Service, error) {
	var clusters []string
	pages := ecs.NewListClustersPaginator(client, &ecs.ListClustersInput{})
	for pages.HasMorePages() {
		var page *ecs.ListClustersOutput
		err := lim.do(ctx, func() (err error) {
			page, err = pages.NextPage(ctx)
			return err
		})
		if err != nil {
			return nil, err
		}
		clusters = append(clusters, page.ClusterArns...)
	}
	// Read the clusters at the same time. Each keeps its own result, so no
	// two goroutines write to the same place.
	results := make([][]Service, len(clusters))
	err := forEach(ctx, len(clusters), func(ctx context.Context, i int) error {
		var err error
		results[i], err = listECSCluster(ctx, lim, client, clusters[i])
		return err
	})
	if err != nil {
		return nil, err
	}
	var out []Service
	for _, r := range results {
		out = append(out, r...)
	}
	return out, nil
}

func listECSCluster(ctx context.Context, lim limiter, client *ecs.Client, cluster string) ([]Service, error) {
	var arns []string
	pages := ecs.NewListServicesPaginator(client, &ecs.ListServicesInput{Cluster: aws.String(cluster)})
	for pages.HasMorePages() {
		var page *ecs.ListServicesOutput
		err := lim.do(ctx, func() (err error) {
			page, err = pages.NextPage(ctx)
			return err
		})
		if err != nil {
			return nil, err
		}
		arns = append(arns, page.ServiceArns...)
	}
	var out []Service
	// DescribeServices takes at most 10 services per call. It also gives
	// the tags; a login that may not read tags gets the services without
	// them.
	tags := true
	for start := 0; start < len(arns); start += 10 {
		var res *ecs.DescribeServicesOutput
		err := lim.do(ctx, func() (err error) {
			in := &ecs.DescribeServicesInput{Cluster: aws.String(cluster), Services: arns[start:min(start+10, len(arns))]}
			if tags {
				in.Include = []ecstypes.ServiceField{ecstypes.ServiceFieldTags}
			}
			res, err = client.DescribeServices(ctx, in)
			if err != nil && tags && denied(err) {
				tags = false
				in.Include = nil
				res, err = client.DescribeServices(ctx, in)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
		for _, s := range res.Services {
			out = append(out, fromECS(s, lastPart(cluster)))
		}
	}
	return out, nil
}

// maxEvents is how many ECS service events are kept.
const maxEvents = 5

// fromECS turns an ECS service into a Service.
func fromECS(s ecstypes.Service, cluster string) Service {
	svc := Service{
		Kind:    KindECS,
		Name:    aws.ToString(s.ServiceName),
		Cluster: cluster,
		Running: int(s.RunningCount),
		Desired: int(s.DesiredCount),
		Version: lastPart(aws.ToString(s.TaskDefinition)),
		ARN:     aws.ToString(s.ServiceArn),
	}
	for _, t := range s.Tags {
		if svc.Tags == nil {
			svc.Tags = map[string]string{}
		}
		svc.Tags[aws.ToString(t.Key)] = aws.ToString(t.Value)
	}
	for _, d := range s.Deployments {
		dep := Deployment{
			Status:  aws.ToString(d.Status),
			Rollout: string(d.RolloutState),
			Reason:  aws.ToString(d.RolloutStateReason),
			Version: lastPart(aws.ToString(d.TaskDefinition)),
			Started: aws.ToTime(d.CreatedAt),
			Updated: aws.ToTime(d.UpdatedAt),
			Running: int(d.RunningCount),
			Desired: int(d.DesiredCount),
			Pending: int(d.PendingCount),
			Failed:  int(d.FailedTasks),
		}
		// The current deploy goes first.
		if dep.Status == "PRIMARY" {
			svc.Deployments = append([]Deployment{dep}, svc.Deployments...)
		} else {
			svc.Deployments = append(svc.Deployments, dep)
		}
	}
	// AWS keeps up to 100 events, newest first. The screen needs a few.
	for _, e := range s.Events[:min(len(s.Events), maxEvents)] {
		svc.Events = append(svc.Events, Event{At: aws.ToTime(e.CreatedAt), Message: aws.ToString(e.Message)})
	}
	var primary *ecstypes.Deployment
	for i, d := range s.Deployments {
		if aws.ToString(d.Status) == "PRIMARY" {
			primary = &s.Deployments[i]
		}
	}
	if primary != nil {
		svc.LastDeploy = aws.ToTime(primary.CreatedAt)
		if svc.Version == "" {
			svc.Version = lastPart(aws.ToString(primary.TaskDefinition))
		}
	}
	// Blue/green (CodeDeploy) services keep the task definition on their
	// task sets instead.
	for _, ts := range s.TaskSets {
		if svc.Version == "" && aws.ToString(ts.Status) == "PRIMARY" {
			svc.Version = lastPart(aws.ToString(ts.TaskDefinition))
			if svc.LastDeploy.IsZero() {
				svc.LastDeploy = aws.ToTime(ts.CreatedAt)
			}
		}
	}
	switch {
	case primary != nil && primary.RolloutState == ecstypes.DeploymentRolloutStateFailed:
		svc.State = StateFailed
	case len(s.Deployments) > 1 ||
		(primary != nil && primary.RolloutState == ecstypes.DeploymentRolloutStateInProgress):
		svc.State = StateDeploying
	case svc.Desired == 0:
		svc.State = StatePaused
	case svc.Running < svc.Desired:
		svc.State = StateDegraded
	}
	return svc
}

func listAppRunner(ctx context.Context, lim limiter, client *apprunner.Client) ([]Service, error) {
	var out []Service
	pages := apprunner.NewListServicesPaginator(client, &apprunner.ListServicesInput{})
	for pages.HasMorePages() {
		var page *apprunner.ListServicesOutput
		err := lim.do(ctx, func() (err error) {
			page, err = pages.NextPage(ctx)
			return err
		})
		if err != nil {
			return nil, err
		}
		for _, s := range page.ServiceSummaryList {
			out = append(out, fromAppRunner(s))
		}
	}
	return out, nil
}

// fromAppRunner turns an App Runner service into a Service.
func fromAppRunner(s artypes.ServiceSummary) Service {
	svc := Service{
		Kind:       KindAppRunner,
		Name:       aws.ToString(s.ServiceName),
		Running:    -1,
		Desired:    -1,
		LastDeploy: aws.ToTime(s.UpdatedAt),
		ARN:        aws.ToString(s.ServiceArn),
		URL:        aws.ToString(s.ServiceUrl),
	}
	switch s.Status {
	case artypes.ServiceStatusCreateFailed, artypes.ServiceStatusDeleteFailed:
		svc.State = StateFailed
	case artypes.ServiceStatusOperationInProgress:
		svc.State = StateDeploying
	case artypes.ServiceStatusPaused:
		svc.State = StatePaused
	}
	return svc
}

// lastPart returns what follows the last "/" of an ARN, like the cluster
// name or "storefront-api:42" for a task definition.
func lastPart(arn string) string {
	return arn[strings.LastIndex(arn, "/")+1:]
}
