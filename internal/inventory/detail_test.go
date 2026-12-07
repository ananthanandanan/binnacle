package inventory

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	artypes "github.com/aws/aws-sdk-go-v2/service/apprunner/types"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"github.com/ananthanandanan/binnacle/internal/logs"
	"github.com/ananthanandanan/binnacle/internal/settings"
)

// secretValue stands in for an environment variable or secret value. It
// must never end up in a Detail.
const secretValue = "do-not-keep-this-value"

// secretARN is where a made-up secret comes from.
const secretARN = "arn:aws:secretsmanager:eu-west-1:123456789012:secret:storefront/prod-AbC123:API_KEY::"

// checkSettings checks the settings made from DB_PASSWORD (hidden),
// LOG_LEVEL (plain), and API_KEY (a secret).
func checkSettings(t *testing.T, got []settings.Setting, container string) {
	t.Helper()
	byName := map[string]settings.Setting{}
	for _, s := range got {
		if s.Container != container {
			t.Errorf("%s: container %q, want %q", s.Name, s.Container, container)
		}
		byName[s.Name] = s
	}
	if len(got) != 3 {
		t.Fatalf("got %d settings, want 3: %+v", len(got), got)
	}
	if s := byName["DB_PASSWORD"]; s.Kind != settings.Hidden || s.Value != "" {
		t.Errorf("DB_PASSWORD: %+v", s)
	}
	if s := byName["LOG_LEVEL"]; s.Kind != settings.Plain || s.Value != "info" {
		t.Errorf("LOG_LEVEL: %+v", s)
	}
	if s := byName["API_KEY"]; s.Kind != settings.Secret || s.From.Name != "storefront/prod-AbC123" || s.From.Key != "API_KEY" {
		t.Errorf("API_KEY: %+v", s)
	}
}

func TestFromECSDeploysAndEvents(t *testing.T) {
	newer := now.Add(-time.Minute)
	var events []ecstypes.ServiceEvent
	for i := range 8 {
		events = append(events, ecstypes.ServiceEvent{
			CreatedAt: aws.Time(newer.Add(-time.Duration(i) * time.Minute)),
			Message:   aws.String(fmt.Sprintf("event %d", i)),
		})
	}
	s := fromECS(ecstypes.Service{
		ServiceName: aws.String("ledger-api"),
		ServiceArn:  aws.String("arn:aws:ecs:eu-west-1:123456789012:service/acme-dev/ledger-api"),
		Deployments: []ecstypes.Deployment{
			{Status: aws.String("ACTIVE"), RolloutState: ecstypes.DeploymentRolloutStateCompleted,
				TaskDefinition: aws.String("arn:aws:ecs:eu-west-1:123456789012:task-definition/ledger-api:18"),
				RunningCount:   1, DesiredCount: 1, CreatedAt: aws.Time(now.Add(-time.Hour))},
			{Status: aws.String("PRIMARY"), RolloutState: ecstypes.DeploymentRolloutStateInProgress,
				RolloutStateReason: aws.String("ECS deployment in progress."),
				TaskDefinition:     aws.String("arn:aws:ecs:eu-west-1:123456789012:task-definition/ledger-api:19"),
				DesiredCount:       1, CreatedAt: aws.Time(newer)},
		},
		Events: events,
	}, "acme-dev")

	if s.ARN == "" {
		t.Error("ARN not kept")
	}
	if len(s.Deployments) != 2 || s.Deployments[0].Status != "PRIMARY" || s.Deployments[0].Version != "ledger-api:19" ||
		s.Deployments[0].Rollout != "IN_PROGRESS" || s.Deployments[0].Reason != "ECS deployment in progress." ||
		s.Deployments[1].Version != "ledger-api:18" || s.Deployments[1].Running != 1 {
		t.Errorf("deployments: %+v", s.Deployments)
	}
	if len(s.Events) != maxEvents || s.Events[0].Message != "event 0" || !s.Events[0].At.Equal(newer) {
		t.Errorf("events: %+v", s.Events)
	}
}

func TestFromTaskDefinition(t *testing.T) {
	var d Detail
	fromTaskDefinition(&d, ecstypes.TaskDefinition{
		Cpu:              aws.String("512"),
		Memory:           aws.String("1024"),
		TaskRoleArn:      aws.String("arn:aws:iam::123456789012:role/storefront-api-task"),
		ExecutionRoleArn: aws.String("arn:aws:iam::123456789012:role/service-role/storefront-api-exec"),
		ContainerDefinitions: []ecstypes.ContainerDefinition{
			{
				Name:         aws.String("app"),
				Image:        aws.String("123456789012.dkr.ecr.eu-west-1.amazonaws.com/storefront-api:1.4.2"),
				PortMappings: []ecstypes.PortMapping{{ContainerPort: aws.Int32(8080)}},
				Environment: []ecstypes.KeyValuePair{
					{Name: aws.String("DB_PASSWORD"), Value: aws.String(secretValue)},
					{Name: aws.String("LOG_LEVEL"), Value: aws.String("info")},
				},
				Secrets:          []ecstypes.Secret{{Name: aws.String("API_KEY"), ValueFrom: aws.String(secretARN)}},
				EnvironmentFiles: []ecstypes.EnvironmentFile{{Type: ecstypes.EnvironmentFileTypeS3, Value: aws.String("arn:aws:s3:::acme-config/storefront.env")}},
			},
			{
				Name:      aws.String("log-router"),
				Image:     aws.String("public.ecr.aws/aws-observability/aws-for-fluent-bit:stable"),
				Essential: aws.Bool(false),
			},
		},
	})
	want := Detail{
		CPU: "0.5 vCPU", Memory: "1 GB",
		TaskRole: "storefront-api-task", ExecutionRole: "storefront-api-exec",
		Containers: []Container{
			{Name: "app", Image: "123456789012.dkr.ecr.eu-west-1.amazonaws.com/storefront-api:1.4.2", Essential: true, Ports: []int{8080}},
			{Name: "log-router", Image: "public.ecr.aws/aws-observability/aws-for-fluent-bit:stable"},
		},
		EnvFiles: 1,
	}
	want.Service.Secrets = []settings.Ref{settings.ParseRef(secretARN)}
	checkSettings(t, d.Settings, "app")
	d.Settings = nil
	if !reflect.DeepEqual(d, want) {
		t.Errorf("got  %+v\nwant %+v", d, want)
	}
	if strings.Contains(fmt.Sprintf("%#v", d), secretValue) {
		t.Error("an environment or secret value was kept")
	}
}

func TestFromAppRunnerService(t *testing.T) {
	d := fromAppRunnerService(artypes.Service{
		ServiceName: aws.String("storefront-web"),
		ServiceArn:  aws.String("arn:aws:apprunner:eu-west-1:123456789012:service/storefront-web/abc"),
		ServiceUrl:  aws.String("abc123.eu-west-1.awsapprunner.com"),
		Status:      artypes.ServiceStatusRunning,
		InstanceConfiguration: &artypes.InstanceConfiguration{
			Cpu: aws.String("1024"), Memory: aws.String("2048"),
			InstanceRoleArn: aws.String("arn:aws:iam::123456789012:role/storefront-web-instance"),
		},
		HealthCheckConfiguration: &artypes.HealthCheckConfiguration{
			Protocol: artypes.HealthCheckProtocolHttp, Path: aws.String("/health"),
		},
		SourceConfiguration: &artypes.SourceConfiguration{ImageRepository: &artypes.ImageRepository{
			ImageIdentifier: aws.String("123456789012.dkr.ecr.eu-west-1.amazonaws.com/storefront-web:2.0.1"),
			ImageConfiguration: &artypes.ImageConfiguration{
				RuntimeEnvironmentVariables: map[string]string{"LOG_LEVEL": "info", "DB_PASSWORD": secretValue},
				RuntimeEnvironmentSecrets:   map[string]string{"API_KEY": secretARN},
			},
		}},
	})
	if d.Service.Name != "storefront-web" || d.Service.URL != "abc123.eu-west-1.awsapprunner.com" || d.Service.ARN == "" {
		t.Errorf("service: %+v", d.Service)
	}
	if d.CPU != "1 vCPU" || d.Memory != "2 GB" || d.InstanceRole != "storefront-web-instance" ||
		d.HealthCheck != "HTTP /health" || !strings.HasSuffix(d.Source, "storefront-web:2.0.1") {
		t.Errorf("detail: %+v", d)
	}
	checkSettings(t, d.Settings, "")
	if strings.Contains(fmt.Sprintf("%#v", d), secretValue) {
		t.Error("an environment or secret value was kept")
	}
}

func TestSizeText(t *testing.T) {
	for in, want := range map[string]string{"256": "0.25 vCPU", "1024": "1 vCPU", "4096": "4 vCPU", "1 vCPU": "1 vCPU"} {
		if got := cpuText(in); got != want {
			t.Errorf("cpuText(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"512": "512 MB", "1024": "1 GB", "3072": "3 GB", "2 GB": "2 GB"} {
		if got := memoryText(in); got != want {
			t.Errorf("memoryText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestShortImage(t *testing.T) {
	for in, want := range map[string]string{
		"123456789012.dkr.ecr.eu-west-1.amazonaws.com/storefront-api:1.4.2": "ecr:storefront-api:1.4.2",
		"public.ecr.aws/aws-observability/aws-for-fluent-bit:stable":        "public.ecr.aws/aws-observability/aws-for-fluent-bit:stable",
		"nginx:1.27": "nginx:1.27",
	} {
		if got := ShortImage(in); got != want {
			t.Errorf("ShortImage(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCommands(t *testing.T) {
	ecsSvc := Service{Kind: KindECS, Name: "storefront-api", Cluster: "acme-dev", Version: "storefront-api:57"}
	got := Commands(ecsSvc, "acme-dev", "")
	want := []string{
		"aws ecs describe-services --cluster acme-dev --services storefront-api --profile acme-dev",
		"aws ecs describe-task-definition --task-definition storefront-api:57 --profile acme-dev",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ECS: got %q", got)
	}
	ar := Service{Kind: KindAppRunner, Name: "storefront-web", ARN: "arn:aws:apprunner:us-east-1:123456789012:service/storefront-web/abc"}
	got = Commands(ar, "acme-dev", "us-east-1")
	want = []string{"aws apprunner describe-service --service-arn " + ar.ARN + " --profile acme-dev --region us-east-1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("App Runner: got %q", got)
	}
}

func TestLogSources(t *testing.T) {
	var d Detail
	fromTaskDefinition(&d, ecstypes.TaskDefinition{ContainerDefinitions: []ecstypes.ContainerDefinition{
		{Name: aws.String("app"), LogConfiguration: &ecstypes.LogConfiguration{
			LogDriver: ecstypes.LogDriverAwslogs,
			Options:   map[string]string{"awslogs-group": "/ecs/storefront-api", "awslogs-stream-prefix": "ecs", "awslogs-region": "eu-west-1"},
		}},
		{Name: aws.String("worker"), LogConfiguration: &ecstypes.LogConfiguration{
			LogDriver: ecstypes.LogDriverAwsfirelens,
			Options:   map[string]string{"Name": "cloudwatch_logs", "log_group_name": "/ecs/storefront-worker", "log_stream_prefix": "worker-"},
		}},
		{Name: aws.String("sidecar"), LogConfiguration: &ecstypes.LogConfiguration{
			LogDriver: ecstypes.LogDriverAwsfirelens,
			Options:   map[string]string{"Name": "datadog"},
		}},
		{Name: aws.String("no-logs")},
	}})
	want := []logs.Source{
		{Group: "/ecs/storefront-api", StreamPrefix: "ecs/app/", Region: "eu-west-1", Container: "app"},
		{Group: "/ecs/storefront-worker", StreamPrefix: "worker-", Container: "worker"},
	}
	if !reflect.DeepEqual(d.Logs, want) {
		t.Errorf("got  %+v\nwant %+v", d.Logs, want)
	}
}

func TestAppRunnerLogGroup(t *testing.T) {
	for in, want := range map[string]string{
		"arn:aws:apprunner:eu-west-1:123456789012:service/storefront-web/abc123": "/aws/apprunner/storefront-web/abc123/application",
		"arn:aws:apprunner:eu-west-1:123456789012:service/storefront-web":        "",
		"": "",
	} {
		if got := appRunnerLogGroup(in); got != want {
			t.Errorf("appRunnerLogGroup(%q) = %q, want %q", in, got, want)
		}
	}
}
