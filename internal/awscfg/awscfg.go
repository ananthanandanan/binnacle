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

// Load reads the settings for the named profile from ~/.aws.
func Load(ctx context.Context, profile string) (aws.Config, error) {
	return config.LoadDefaultConfig(ctx,
		config.WithSharedConfigProfile(profile),
		config.WithDefaultRegion(DefaultRegion),
		// Binnacle runs on laptops, not EC2. Without this, a profile with
		// no login would wait for the EC2 metadata service before failing.
		config.WithEC2IMDSClientEnableState(imds.ClientDisabled),
	)
}
