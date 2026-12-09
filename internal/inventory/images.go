package inventory

import (
	"context"
	"strings"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apprunner"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
)

// ImageTag is the short name of the version in an image, for Home: the tag
// ("b58d1e7" from "…/ledger-api:b58d1e7"), or the start of the digest
// ("sha256:1a2b3c4" from "…@sha256:1a2b…"). It is "" when the image names
// neither, which means "latest".
func ImageTag(image string) string {
	if i := strings.LastIndex(image, "@"); i >= 0 {
		d := image[i+1:]
		if algo, hex, ok := strings.Cut(d, ":"); ok {
			return algo + ":" + hex[:min(7, len(hex))]
		}
		return d
	}
	// A colon before the last slash is a registry port, not a tag.
	name := image[strings.LastIndex(image, "/")+1:]
	if _, tag, ok := strings.Cut(name, ":"); ok {
		return tag
	}
	return ""
}

// MainImage is the image of the container that runs the app: the
// essential one named like the service, else the first essential one, else
// the first. Sidecars like a log router are skipped that way.
func MainImage(service string, cs []Container) string {
	for _, c := range cs {
		if c.Essential && c.Name == service {
			return c.Image
		}
	}
	for _, c := range cs {
		if c.Essential {
			return c.Image
		}
	}
	if len(cs) > 0 {
		return cs[0].Image
	}
	return ""
}

// addECSImages sets Image, Secrets, and DBHosts on each ECS service, with one
// ecs:DescribeTaskDefinition per version (services sharing a version share
// the call). If a call fails, those services keep no image and the error is
// returned; the others still get theirs.
func addECSImages(ctx context.Context, lim limiter, client *ecs.Client, services []Service) error {
	byVersion := map[string][]int{}
	var versions []string
	for i, s := range services {
		if s.Kind != KindECS || s.Version == "" {
			continue
		}
		if _, ok := byVersion[s.Version]; !ok {
			versions = append(versions, s.Version)
		}
		byVersion[s.Version] = append(byVersion[s.Version], i)
	}
	var (
		mu       sync.Mutex
		firstErr error
	)
	_ = forEach(ctx, len(versions), func(ctx context.Context, i int) error {
		var res *ecs.DescribeTaskDefinitionOutput
		err := lim.do(ctx, func() (err error) {
			res, err = client.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{
				TaskDefinition: aws.String(versions[i]),
			})
			return err
		})
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return nil // keep going: the other versions may work
		}
		var d Detail
		if res.TaskDefinition != nil {
			fromTaskDefinition(&d, *res.TaskDefinition)
		}
		for _, j := range byVersion[versions[i]] {
			services[j].Image = MainImage(services[j].Name, d.Containers)
			services[j].Secrets, services[j].DBHosts = d.Service.Secrets, d.Service.DBHosts
		}
		return nil
	})
	return firstErr
}

// addAppRunnerImages sets Image on each App Runner service that runs an
// image, with one apprunner:DescribeService each. Services built from code
// keep no image. It also links each to its secrets and databases.
func addAppRunnerImages(ctx context.Context, lim limiter, client *apprunner.Client, services []Service) error {
	var (
		mu       sync.Mutex
		firstErr error
	)
	_ = forEach(ctx, len(services), func(ctx context.Context, i int) error {
		if services[i].Kind != KindAppRunner || services[i].ARN == "" {
			return nil
		}
		var res *apprunner.DescribeServiceOutput
		err := lim.do(ctx, func() (err error) {
			res, err = client.DescribeService(ctx, &apprunner.DescribeServiceInput{ServiceArn: aws.String(services[i].ARN)})
			return err
		})
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return nil
		}
		if res.Service != nil {
			d := fromAppRunnerService(*res.Service)
			services[i].Image, services[i].Secrets, services[i].DBHosts = d.Service.Image, d.Service.Secrets, d.Service.DBHosts
		}
		return nil
	})
	return firstErr
}

// addAppRunnerTags reads each App Runner service's tags with
// apprunner:ListTagsForResource, which is free. Tags only help sorting, so
// a service whose tags cannot be read is left without them.
func addAppRunnerTags(ctx context.Context, lim limiter, client *apprunner.Client, services []Service) {
	_ = forEach(ctx, len(services), func(ctx context.Context, i int) error {
		if services[i].Kind != KindAppRunner || services[i].ARN == "" {
			return nil
		}
		var res *apprunner.ListTagsForResourceOutput
		err := lim.do(ctx, func() (err error) {
			res, err = client.ListTagsForResource(ctx, &apprunner.ListTagsForResourceInput{ResourceArn: aws.String(services[i].ARN)})
			return err
		})
		if err != nil || len(res.Tags) == 0 {
			return nil
		}
		tags := make(map[string]string, len(res.Tags))
		for _, t := range res.Tags {
			tags[aws.ToString(t.Key)] = aws.ToString(t.Value)
		}
		services[i].Tags = tags // each goroutine writes its own service
		return nil
	})
}
