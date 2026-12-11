package inventory

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	artypes "github.com/aws/aws-sdk-go-v2/service/apprunner/types"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/aws/smithy-go"
)

var now = time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)

func deployment(status string, rollout ecstypes.DeploymentRolloutState) ecstypes.Deployment {
	return ecstypes.Deployment{Status: aws.String(status), RolloutState: rollout, CreatedAt: aws.Time(now.Add(-time.Hour))}
}

func TestFromECS(t *testing.T) {
	done := deployment("PRIMARY", ecstypes.DeploymentRolloutStateCompleted)
	tests := []struct {
		name             string
		running, desired int32
		deployments      []ecstypes.Deployment
		want             State
	}{
		{"all running", 2, 2, []ecstypes.Deployment{done}, StateOK},
		{"fewer running", 1, 2, []ecstypes.Deployment{done}, StateDegraded},
		{"scaled to 0", 0, 0, []ecstypes.Deployment{done}, StatePaused},
		{"rolling out", 0, 1, []ecstypes.Deployment{deployment("PRIMARY", ecstypes.DeploymentRolloutStateInProgress)}, StateDeploying},
		{"old and new running", 2, 2, []ecstypes.Deployment{done, deployment("ACTIVE", ecstypes.DeploymentRolloutStateCompleted)}, StateDeploying},
		{"rollout failed", 0, 1, []ecstypes.Deployment{deployment("PRIMARY", ecstypes.DeploymentRolloutStateFailed)}, StateFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := fromECS(ecstypes.Service{
				ServiceName:    aws.String("storefront-api"),
				RunningCount:   tt.running,
				DesiredCount:   tt.desired,
				Deployments:    tt.deployments,
				TaskDefinition: aws.String("arn:aws:ecs:eu-west-1:123456789012:task-definition/storefront-api:42"),
			}, "acme-staging")
			if s.State != tt.want {
				t.Errorf("state %v, want %v", s.State, tt.want)
			}
			if s.Version != "storefront-api:42" || s.Cluster != "acme-staging" || !s.LastDeploy.Equal(now.Add(-time.Hour)) {
				t.Errorf("got %+v", s)
			}
		})
	}
}

func TestFromECSVersionFallback(t *testing.T) {
	td := aws.String("arn:aws:ecs:eu-west-1:123456789012:task-definition/ledger-api:7")
	// The service has no task definition of its own: use the deployment's.
	d := deployment("PRIMARY", ecstypes.DeploymentRolloutStateCompleted)
	d.TaskDefinition = td
	if v := fromECS(ecstypes.Service{Deployments: []ecstypes.Deployment{d}}, "c").Version; v != "ledger-api:7" {
		t.Errorf("from deployment: got %q", v)
	}
	// Blue/green: only the task set has it.
	ts := ecstypes.TaskSet{Status: aws.String("PRIMARY"), TaskDefinition: td, CreatedAt: aws.Time(now)}
	s := fromECS(ecstypes.Service{TaskSets: []ecstypes.TaskSet{ts}}, "c")
	if s.Version != "ledger-api:7" || !s.LastDeploy.Equal(now) {
		t.Errorf("from task set: got %+v", s)
	}
}

func TestFromAppRunner(t *testing.T) {
	for status, want := range map[artypes.ServiceStatus]State{
		artypes.ServiceStatusRunning:             StateOK,
		artypes.ServiceStatusOperationInProgress: StateDeploying,
		artypes.ServiceStatusCreateFailed:        StateFailed,
		artypes.ServiceStatusPaused:              StatePaused,
	} {
		s := fromAppRunner(artypes.ServiceSummary{ServiceName: aws.String("helpdesk-web"), Status: status})
		if s.State != want || s.Desired != -1 {
			t.Errorf("%s: got %+v, want state %v", status, s, want)
		}
	}
}

func TestAttention(t *testing.T) {
	got := Attention([]Service{
		{Name: "a", State: StateOK},
		{Name: "b", State: StatePaused},
		{Name: "c", State: StateDeploying, LastDeploy: now.Add(-3 * time.Minute)},
		{Name: "d", State: StateDegraded, Running: 1, Desired: 2},
		{Name: "e", State: StateFailed},
	}, now)
	want := []Alert{
		{StateDeploying, "c", "deploy running (3m)"},
		{StateDegraded, "d", "1 of 2 tasks running"},
		{StateFailed, "e", "last deploy failed"},
		{StatePaused, "b", "paused"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestSince(t *testing.T) {
	for d, want := range map[time.Duration]string{
		40 * time.Second: "40s", 3 * time.Minute: "3m", 26 * time.Hour: "26h", 11 * 24 * time.Hour: "11d",
	} {
		if got := Since(now, now.Add(-d)); got != want {
			t.Errorf("Since %v = %q, want %q", d, got, want)
		}
	}
}

func TestSort(t *testing.T) {
	s := []Service{
		{Kind: KindAppRunner, Name: "web"},
		{Kind: KindECS, Cluster: "b", Name: "api"},
		{Kind: KindECS, Cluster: "a", Name: "worker"},
		{Kind: KindECS, Cluster: "a", Name: "api"},
	}
	Sort(s)
	var got []string
	for _, x := range s {
		got = append(got, x.Cluster+"/"+x.Name)
	}
	if want := []string{"a/api", "a/worker", "b/api", "/web"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestProblem(t *testing.T) {
	if got := problem("ECS", &smithy.GenericAPIError{Code: "AccessDeniedException", Message: "not allowed"}); got != "ECS: AccessDeniedException (not allowed)" {
		t.Errorf("got %q", got)
	}
	if got := problem("App Runner", errors.New("dial tcp: lookup apprunner.xx: no such host")); got != "App Runner: not available in this region" {
		t.Errorf("got %q", got)
	}
}

func TestIsProduction(t *testing.T) {
	for name, want := range map[string]bool{
		"acme-prod": true, "acme-production": true, "prd-eu": true,
		"acme-preprod": false, "acme-staging": false, "acme-dev": false, "product-team": false,
	} {
		if got := IsProduction(name); got != want {
			t.Errorf("IsProduction(%q) = %v, want %v", name, got, want)
		}
	}
}
