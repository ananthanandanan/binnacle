// Package awscfg loads the AWS SDK settings for one profile, the same way
// for every AWS call Binnacle makes.
package awscfg

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/ec2/imds"
)

// DefaultRegion is used when a profile sets no region.
const DefaultRegion = "us-east-1"

// regionKey is the context key for a region picked in the app.
type regionKey struct{}

// WithRegion returns ctx with a region picked in the app (:region). Every
// AWS call made with it uses that region instead of the profile's. An
// empty region leaves ctx as it is.
func WithRegion(ctx context.Context, region string) context.Context {
	if region == "" {
		return ctx
	}
	return context.WithValue(ctx, regionKey{}, region)
}

// Region is the region set by WithRegion, or "" if none was.
func Region(ctx context.Context) string {
	r, _ := ctx.Value(regionKey{}).(string)
	return r
}

// Load reads the settings for the named profile from ~/.aws. A region set
// with WithRegion wins over the profile's own.
func Load(ctx context.Context, profile string) (aws.Config, error) {
	opts := []func(*config.LoadOptions) error{
		config.WithSharedConfigProfile(profile),
		config.WithDefaultRegion(DefaultRegion),
		// Binnacle runs on laptops, not EC2. Without this, a profile with
		// no login would wait for the EC2 metadata service before failing.
		config.WithEC2IMDSClientEnableState(imds.ClientDisabled),
	}
	if r := Region(ctx); r != "" {
		opts = append(opts, config.WithRegion(r))
	}
	return config.LoadDefaultConfig(ctx, opts...)
}
