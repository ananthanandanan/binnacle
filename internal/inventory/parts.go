package inventory

import (
	"context"
	"errors"
	"github.com/ananthanandanan/binnacle/internal/groups"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/amplify"
	amplifytypes "github.com/aws/aws-sdk-go-v2/service/amplify/types"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
)

// A product is often more than its services: a login (a Cognito user pool),
// files (an S3 bucket), and a website (an Amplify app). Parts reads them;
// StackParts reads which of them a stack made, which links one to a product
// even when its name does not say the product.

// PartKind is what a part does for its product.
type PartKind string

const (
	PartLogin PartKind = "login" // a Cognito user pool
	PartFiles PartKind = "files" // an S3 bucket
	PartSite  PartKind = "site"  // an Amplify app's branch

	// Only in StackParts, to link services and databases: a service
	// (its ARN) and an RDS instance or cluster (its name).
	PartService PartKind = "service"
	PartDB      PartKind = "db"
	PartSecret  PartKind = "secret" // a Secrets Manager secret (its ARN)
)

// Service is the AWS service behind a part kind.
func (k PartKind) Service() string {
	switch k {
	case PartLogin:
		return "Cognito"
	case PartFiles:
		return "S3"
	case PartSite:
		return "Amplify"
	}
	return string(k)
}

// Part is one login, files, or website part. An Amplify app gives one part
// for each branch, since its branches are often its environments.
type Part struct {
	Kind PartKind
	Name string // the user pool's, bucket's, or app's name
	ID   string // the user pool's ID, the bucket's name, or the app's ID
	// Branch, Stage, and URL are an Amplify branch's: its name, the stage
	// set on it (like PRODUCTION or BETA), and its address.
	Branch, Stage, URL string
	Repo               string // an Amplify app's source repository
	// Tags are its AWS tags (an Amplify app's and branch's; user pools and
	// buckets are read without theirs).
	Tags             map[string]string
	Created, Updated time.Time // Updated is zero when not known
}

// PlaceName is the name to sort the part by: an Amplify branch's app name
// and branch name, so a "staging" branch goes to staging.
func (p Part) PlaceName() string {
	if p.Branch != "" {
		return p.Name + "-" + p.Branch
	}
	return p.Name
}

// PartList is a profile's parts, and the kinds that could not be read.
type PartList struct {
	Parts    []Part
	Problems []string
}

// noBucketsKey marks a context in which Parts lists no S3 buckets.
type noBucketsKey struct{}

// WithoutBuckets returns a context in which Parts skips s3:ListBuckets,
// the one billed call it makes (buckets: false in the config).
func WithoutBuckets(ctx context.Context) context.Context {
	return context.WithValue(ctx, noBucketsKey{}, true)
}

// BucketsOff reports whether ctx came from WithoutBuckets.
func BucketsOff(ctx context.Context) bool { return ctx.Value(noBucketsKey{}) != nil }

// PartsFunc reads a profile's parts. The real one is Parts.
type PartsFunc func(ctx context.Context, profile string) (PartList, error)

// Parts reads the user pools, the buckets in the profile's region, and the
// Amplify apps with their branches, sorted by kind and name. All calls are
// read-only: cognito-idp:ListUserPools, amplify:ListApps and
// amplify:ListBranches are free; s3:ListBuckets is billed by S3 as a list
// request (about $0.005 for 1,000; Binnacle makes one each time it reads),
// and is skipped in a context from WithoutBuckets.
// A kind that cannot be read is left out and named in Problems; err is
// set only when none could be read.
func Parts(ctx context.Context, profile string) (PartList, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return PartList{}, err
	}
	var (
		mu   sync.Mutex
		out  PartList
		errs []error
		wg   sync.WaitGroup
	)
	read := func(what string, f func() ([]Part, error)) {
		wg.Go(func() {
			parts, err := f()
			mu.Lock()
			defer mu.Unlock()
			out.Parts = append(out.Parts, parts...)
			if err != nil {
				errs = append(errs, err)
				out.Problems = append(out.Problems, problem(what, err))
			}
		})
	}
	read("Cognito user pools", func() ([]Part, error) { return userPools(ctx, cognitoidentityprovider.NewFromConfig(cfg)) })
	kinds := 2
	if !BucketsOff(ctx) {
		kinds++
		read("S3 buckets", func() ([]Part, error) { return buckets(ctx, s3.NewFromConfig(cfg), cfg.Region) })
	}
	read("Amplify apps", func() ([]Part, error) { return amplifyApps(ctx, amplify.NewFromConfig(cfg)) })
	wg.Wait()
	if len(errs) == kinds {
		return PartList{Problems: out.Problems}, errors.Join(errs...)
	}
	SortParts(out.Parts)
	return out, nil
}

// SortParts sorts by kind, then name, then branch.
func SortParts(parts []Part) {
	sort.SliceStable(parts, func(i, j int) bool {
		a, b := parts[i], parts[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Branch < b.Branch
	})
}

func userPools(ctx context.Context, client *cognitoidentityprovider.Client) ([]Part, error) {
	var out []Part
	pages := cognitoidentityprovider.NewListUserPoolsPaginator(client, &cognitoidentityprovider.ListUserPoolsInput{MaxResults: aws.Int32(60)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return out, err
		}
		for _, p := range page.UserPools {
			out = append(out, Part{Kind: PartLogin, Name: aws.ToString(p.Name), ID: aws.ToString(p.Id),
				Created: aws.ToTime(p.CreationDate), Updated: aws.ToTime(p.LastModifiedDate)})
		}
	}
	return out, nil
}

// buckets lists the buckets in one region: the others belong to the
// profile's other regions, like the rest of what Binnacle shows.
func buckets(ctx context.Context, client *s3.Client, region string) ([]Part, error) {
	var out []Part
	pages := s3.NewListBucketsPaginator(client, &s3.ListBucketsInput{BucketRegion: aws.String(region), MaxBuckets: aws.Int32(1000)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return out, err
		}
		for _, b := range page.Buckets {
			out = append(out, Part{Kind: PartFiles, Name: aws.ToString(b.Name), ID: aws.ToString(b.Name), Created: aws.ToTime(b.CreationDate)})
		}
	}
	return out, nil
}

func amplifyApps(ctx context.Context, client *amplify.Client) ([]Part, error) {
	var apps []amplifytypes.App
	var token *string
	for {
		page, err := client.ListApps(ctx, &amplify.ListAppsInput{NextToken: token})
		if err != nil {
			return nil, err
		}
		apps = append(apps, page.Apps...)
		if token = page.NextToken; token == nil {
			break
		}
	}
	var out []Part
	for _, app := range apps {
		base := Part{Kind: PartSite, Name: aws.ToString(app.Name), ID: aws.ToString(app.AppId),
			Repo: aws.ToString(app.Repository), Tags: app.Tags,
			Created: aws.ToTime(app.CreateTime), Updated: aws.ToTime(app.UpdateTime)}
		var branches []amplifytypes.Branch
		var token *string
		for {
			page, err := client.ListBranches(ctx, &amplify.ListBranchesInput{AppId: app.AppId, NextToken: token})
			if err != nil {
				break // the app still shows, without its branches
			}
			branches = append(branches, page.Branches...)
			if token = page.NextToken; token == nil {
				break
			}
		}
		if len(branches) == 0 {
			out = append(out, base)
			continue
		}
		for _, b := range branches {
			p := base
			p.Branch, p.Stage = aws.ToString(b.BranchName), string(b.Stage)
			p.Tags = branchTags(app.Tags, b.Tags, p.Stage)
			if d := aws.ToString(app.DefaultDomain); d != "" {
				p.URL = "https://" + strings.ReplaceAll(p.Branch, "/", "-") + "." + d
			}
			if t := aws.ToTime(b.UpdateTime); !t.IsZero() {
				p.Updated = t
			}
			out = append(out, p)
		}
	}
	return out, nil
}

// branchTags are an Amplify branch's tags over its app's. A branch whose
// stage is set to PRODUCTION, with no environment tag of its own, carries
// groups.StageTag: AWS's own field says production, but Amplify sets it on
// every app's production branch, so the name wins over it.
func branchTags(app, branch map[string]string, stage string) map[string]string {
	tags := map[string]string{}
	for k, v := range app {
		tags[k] = v
	}
	for k, v := range branch {
		tags[k] = v
	}
	if stage == string(amplifytypes.StageProduction) {
		has := false
		for k := range tags {
			switch strings.ToLower(k) {
			case "environment", "env", "stage":
				has = true
			}
		}
		if !has {
			tags[groups.StageTag] = "production"
		}
	}
	return tags
}

// StackPart is a part a stack made: its kind, and its ID as the stack
// knows it (a user pool's ID, a bucket's name, an Amplify app's ID, a
// service's ARN, a database's name).
// Branch is set for an Amplify branch.
type StackPart struct {
	Kind   PartKind
	ID     string
	Branch string
}

// StackPartsFunc reads the parts one stack made. The real one is
// StackParts.
type StackPartsFunc func(ctx context.Context, profile, stack string) ([]StackPart, error)

// StackParts reads the parts a stack made. The call is read-only and free:
// cloudformation:ListStackResources.
func StackParts(ctx context.Context, profile, stack string) ([]StackPart, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return nil, err
	}
	var out []StackPart
	pages := cloudformation.NewListStackResourcesPaginator(cloudformation.NewFromConfig(cfg), &cloudformation.ListStackResourcesInput{StackName: aws.String(stack)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return out, err
		}
		for _, r := range page.StackResourceSummaries {
			if sp, ok := StackPartOf(aws.ToString(r.ResourceType), aws.ToString(r.PhysicalResourceId)); ok {
				out = append(out, sp)
			}
		}
	}
	return out, nil
}

// StackPartOf reads a stack resource as a part, from its type and its
// physical ID. ok is false for any other kind of resource.
func StackPartOf(typ, id string) (StackPart, bool) {
	if id == "" {
		return StackPart{}, false
	}
	switch typ {
	case "AWS::ECS::Service", "AWS::AppRunner::Service":
		return StackPart{Kind: PartService, ID: id}, true
	case "AWS::RDS::DBInstance", "AWS::RDS::DBCluster":
		return StackPart{Kind: PartDB, ID: id}, true
	case "AWS::SecretsManager::Secret":
		return StackPart{Kind: PartSecret, ID: id}, true
	case "AWS::Cognito::UserPool":
		return StackPart{Kind: PartLogin, ID: id}, true
	case "AWS::S3::Bucket":
		return StackPart{Kind: PartFiles, ID: id}, true
	case "AWS::Amplify::App", "AWS::Amplify::Branch":
		// An ARN, like arn:aws:amplify:REGION:ACCOUNT:apps/APP_ID or
		// .../apps/APP_ID/branches/NAME; or the plain app ID.
		rest := id
		if i := strings.Index(id, ":apps/"); i >= 0 {
			rest = id[i+len(":apps/"):]
		}
		app, branch, _ := strings.Cut(rest, "/branches/")
		return StackPart{Kind: PartSite, ID: app, Branch: branch}, true
	}
	return StackPart{}, false
}

// Made says if a stack part is this part. An Amplify app made by a stack
// holds every branch, unless the stack names the branch.
func (sp StackPart) Made(p Part) bool {
	if sp.Kind != p.Kind || sp.ID != p.ID {
		return false
	}
	return sp.Branch == "" || sp.Branch == p.Branch
}
