package inventory

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apprunner"
	artypes "github.com/aws/aws-sdk-go-v2/service/apprunner/types"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
	"github.com/ananthanandanan/binnacle/internal/logs"
	"github.com/ananthanandanan/binnacle/internal/settings"
)

// Detail is everything the Service screen shows about one service.
//
// It never holds a value that may be secret. Settings keep plain values
// that do not look secret, a fingerprint of the ones that do, and only where
// each secret comes from (see package settings).
type Detail struct {
	Service Service // read again, so the state, deploys, and events are fresh

	CPU, Memory string // like "0.5 vCPU" and "1 GB"; "" if not set

	// ECS
	Containers    []Container
	TaskRole      string // the role the app uses while it runs; "" if none
	ExecutionRole string // the role ECS uses to start the task; "" if none

	// App Runner
	HealthCheck  string // like "HTTP /health"
	Source       string // the image, or the code repository
	InstanceRole string // the role the app uses while it runs; "" if none

	// Logs are where the service writes its logs; empty if Binnacle cannot
	// tell.
	Logs []logs.Source

	// Settings are the environment variables and secrets of each container.
	Settings []settings.Setting
	// EnvFiles counts env files loaded from S3. Binnacle does not read
	// them, so their settings are not in Settings.
	EnvFiles int

	At time.Time // when the data was read
}

// Container is one container in an ECS task. A task can run several: the
// app, plus sidecars like a log router.
type Container struct {
	Name      string
	Image     string
	Essential bool // if it stops, the whole task stops
	Ports     []int
}

// DetailFunc reads the Detail of one service. The real one is Describe; the
// demo and tests use made-up ones.
type DetailFunc func(ctx context.Context, profile string, s Service) (Detail, error)

// Describe reads one service in full. All calls are read-only:
//
//   - ECS: ecs:DescribeServices, then ecs:DescribeTaskDefinition
//   - App Runner: apprunner:DescribeService
func Describe(ctx context.Context, profile string, s Service) (Detail, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return Detail{}, err
	}
	if s.Kind == KindAppRunner {
		return describeAppRunner(ctx, apprunner.NewFromConfig(cfg), s)
	}
	return describeECS(ctx, ecs.NewFromConfig(cfg), s)
}

func describeECS(ctx context.Context, client *ecs.Client, s Service) (Detail, error) {
	res, err := client.DescribeServices(ctx, &ecs.DescribeServicesInput{
		Cluster:  aws.String(s.Cluster),
		Services: []string{s.Name},
	})
	if err != nil {
		return Detail{}, err
	}
	if len(res.Services) == 0 {
		return Detail{}, errors.New("the service was not found; it may have been deleted")
	}
	d := Detail{Service: fromECS(res.Services[0], s.Cluster), At: time.Now()}
	if d.Service.Version == "" {
		return d, nil
	}
	td, err := client.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{
		TaskDefinition: aws.String(d.Service.Version),
	})
	if err != nil {
		return Detail{}, err
	}
	if td.TaskDefinition != nil {
		fromTaskDefinition(&d, *td.TaskDefinition)
		d.Service.Image = MainImage(d.Service.Name, d.Containers)
	}
	return d, nil
}

// fromTaskDefinition copies the size, roles, containers, and settings into
// d. Secret values are not in a task definition, only where they come from.
func fromTaskDefinition(d *Detail, td ecstypes.TaskDefinition) {
	d.CPU = cpuText(aws.ToString(td.Cpu))
	d.Memory = memoryText(aws.ToString(td.Memory))
	d.TaskRole = lastPart(aws.ToString(td.TaskRoleArn))
	d.ExecutionRole = lastPart(aws.ToString(td.ExecutionRoleArn))
	var values []string // plain values, only to find database addresses in
	for _, c := range td.ContainerDefinitions {
		// A container is essential unless it says it is not.
		ctr := Container{
			Name:      aws.ToString(c.Name),
			Image:     aws.ToString(c.Image),
			Essential: c.Essential == nil || *c.Essential,
		}
		for _, p := range c.PortMappings {
			if p.ContainerPort != nil {
				ctr.Ports = append(ctr.Ports, int(*p.ContainerPort))
			}
		}
		d.Containers = append(d.Containers, ctr)
		for _, e := range c.Environment {
			d.Settings = append(d.Settings, settings.FromPlain(ctr.Name, aws.ToString(e.Name), aws.ToString(e.Value)))
		}
		for _, e := range c.Secrets {
			d.Settings = append(d.Settings, settings.FromSecret(ctr.Name, aws.ToString(e.Name), aws.ToString(e.ValueFrom)))
		}
		d.EnvFiles += len(c.EnvironmentFiles)
		if lc := c.LogConfiguration; lc != nil {
			d.Logs = append(d.Logs, logSource(ctr.Name, string(lc.LogDriver), lc.Options))
		}
		for _, e := range c.Environment {
			values = append(values, aws.ToString(e.Value))
		}
	}
	d.Logs = logs.Sources(d.Logs)
	d.Service.Link(d.Settings, values)
}

// logSource reads where a container sends its logs from its log settings.
// The awslogs driver names streams "prefix/container/task-id". FireLens
// (Fluent Bit) to CloudWatch uses its own option names. Other drivers send
// logs outside CloudWatch, so they give an empty Source.
func logSource(container, driver string, opts map[string]string) logs.Source {
	switch driver {
	case "awslogs":
		s := logs.Source{Group: opts["awslogs-group"], Region: opts["awslogs-region"], Container: container}
		if p := opts["awslogs-stream-prefix"]; p != "" {
			s.StreamPrefix = p + "/" + container + "/"
		}
		return s
	case "awsfirelens":
		if !strings.Contains(opts["Name"], "cloudwatch") {
			return logs.Source{}
		}
		return logs.Source{Group: opts["log_group_name"], StreamPrefix: opts["log_stream_prefix"],
			Region: opts["region"], Container: container}
	}
	return logs.Source{}
}

func describeAppRunner(ctx context.Context, client *apprunner.Client, s Service) (Detail, error) {
	if s.ARN == "" {
		return Detail{}, errors.New("the service has no ARN, so it cannot be described")
	}
	res, err := client.DescribeService(ctx, &apprunner.DescribeServiceInput{ServiceArn: aws.String(s.ARN)})
	if err != nil {
		return Detail{}, err
	}
	if res.Service == nil {
		return Detail{}, errors.New("the service was not found; it may have been deleted")
	}
	return fromAppRunnerService(*res.Service), nil
}

// fromAppRunnerService turns a described App Runner service into a Detail.
// Secret values are not in the answer, only where they come from.
func fromAppRunnerService(s artypes.Service) Detail {
	d := Detail{
		Service: fromAppRunner(artypes.ServiceSummary{
			ServiceName: s.ServiceName,
			ServiceArn:  s.ServiceArn,
			ServiceUrl:  s.ServiceUrl,
			Status:      s.Status,
			UpdatedAt:   s.UpdatedAt,
		}),
		At: time.Now(),
	}
	if ic := s.InstanceConfiguration; ic != nil {
		d.CPU = cpuText(aws.ToString(ic.Cpu))
		d.Memory = memoryText(aws.ToString(ic.Memory))
		d.InstanceRole = lastPart(aws.ToString(ic.InstanceRoleArn))
	}
	if hc := s.HealthCheckConfiguration; hc != nil {
		d.HealthCheck = string(hc.Protocol)
		if hc.Protocol == artypes.HealthCheckProtocolHttp {
			d.HealthCheck += " " + aws.ToString(hc.Path)
		}
	}
	if sc := s.SourceConfiguration; sc != nil {
		switch {
		case sc.ImageRepository != nil:
			d.Source = aws.ToString(sc.ImageRepository.ImageIdentifier)
			d.Service.Image = d.Source
			if ic := sc.ImageRepository.ImageConfiguration; ic != nil {
				d.Settings = appRunnerSettings(ic.RuntimeEnvironmentVariables, ic.RuntimeEnvironmentSecrets)
				d.Service.Link(d.Settings, slices.Collect(maps.Values(ic.RuntimeEnvironmentVariables)))
			}
		case sc.CodeRepository != nil:
			d.Source = aws.ToString(sc.CodeRepository.RepositoryUrl)
			if v := sc.CodeRepository.SourceCodeVersion; v != nil {
				d.Source += " (" + aws.ToString(v.Value) + ")"
			}
			if cc := sc.CodeRepository.CodeConfiguration; cc != nil && cc.CodeConfigurationValues != nil {
				v := cc.CodeConfigurationValues
				d.Settings = appRunnerSettings(v.RuntimeEnvironmentVariables, v.RuntimeEnvironmentSecrets)
				d.Service.Link(d.Settings, slices.Collect(maps.Values(v.RuntimeEnvironmentVariables)))
			}
		}
	}
	return d
}

// appRunnerSettings turns App Runner's variables and secrets into
// settings, sorted by name since maps have no order.
func appRunnerSettings(vars, secrets map[string]string) []settings.Setting {
	var out []settings.Setting
	for _, name := range slices.Sorted(maps.Keys(vars)) {
		out = append(out, settings.FromPlain("", name, vars[name]))
	}
	for _, name := range slices.Sorted(maps.Keys(secrets)) {
		out = append(out, settings.FromSecret("", name, secrets[name]))
	}
	return out
}

// appRunnerLogGroup is the log group App Runner writes the app's own lines
// to: /aws/apprunner/<name>/<service-id>/application, from the service ARN
// arn:aws:apprunner:<region>:<account>:service/<name>/<service-id>.
func appRunnerLogGroup(arn string) string {
	_, path, ok := strings.Cut(arn, ":service/")
	name, id, ok2 := strings.Cut(path, "/")
	if !ok || !ok2 || name == "" || id == "" {
		return ""
	}
	return "/aws/apprunner/" + name + "/" + id + "/application"
}

// cpuText says CPU units in vCPU: "512" is "0.5 vCPU". AWS sometimes
// already says "1 vCPU"; that is kept as it is.
func cpuText(units string) string {
	n, err := strconv.Atoi(units)
	if err != nil {
		return units
	}
	return strconv.FormatFloat(float64(n)/1024, 'f', -1, 64) + " vCPU"
}

// memoryText says memory in MB or GB: "512" is "512 MB", "2048" is "2 GB".
// AWS sometimes already says "2 GB"; that is kept as it is.
func memoryText(mb string) string {
	n, err := strconv.Atoi(mb)
	if err != nil {
		return mb
	}
	if n < 1024 {
		return mb + " MB"
	}
	return strconv.FormatFloat(float64(n)/1024, 'f', -1, 64) + " GB"
}

// ShortImage makes an image name shorter to show, by replacing a private
// ECR address with "ecr:". The full name is in the commands.
func ShortImage(image string) string {
	host, rest, ok := strings.Cut(image, "/")
	if ok && strings.Contains(host, ".dkr.ecr.") {
		return "ecr:" + rest
	}
	return image
}

// Commands are the AWS CLI commands that read what the Service screen
// shows, so people can run them and learn how. Binnacle shows them and
// never runs them. region is added only when it is not "", for profiles
// that set no region.
func Commands(s Service, profile, region string) []string {
	end := " --profile " + profile
	if region != "" {
		end += " --region " + region
	}
	if s.Kind == KindAppRunner {
		return []string{"aws apprunner describe-service --service-arn " + s.ARN + end}
	}
	out := []string{"aws ecs describe-services --cluster " + s.Cluster + " --services " + s.Name + end}
	if s.Version != "" {
		out = append(out, "aws ecs describe-task-definition --task-definition "+s.Version+end)
	}
	return out
}
