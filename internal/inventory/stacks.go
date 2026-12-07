package inventory

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation"
	"github.com/aws/smithy-go"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
)

// Stack is one CloudFormation stack: a group of resources made together,
// often with CDK, SAM, or a template.
type Stack struct {
	Name   string
	Status string // like UPDATE_COMPLETE or UPDATE_ROLLBACK_FAILED
	Reason string // why it is in that state, in AWS's words; often ""
	// Nested is true for a stack made by another stack.
	Nested           bool
	Created, Updated time.Time // Updated is zero if it was never updated
	Description      string
}

// Health is how a stack's status reads at a glance.
type Health int

const (
	HealthOK      Health = iota
	HealthWorking        // a change is going on
	HealthWarn           // the last change failed and was rolled back; the stack still works
	HealthBad            // failed, or stuck
)

// StackHealth reads a stack status. A rollback after a failed update leaves
// the stack working on the old version, so it is only a warning. A failed
// create, or a failed rollback, is bad.
func StackHealth(status string) Health {
	switch {
	case strings.HasSuffix(status, "_FAILED"), status == "ROLLBACK_COMPLETE":
		return HealthBad
	case strings.HasSuffix(status, "_IN_PROGRESS"):
		return HealthWorking
	case strings.Contains(status, "ROLLBACK"), strings.HasPrefix(status, "IMPORT_ROLLBACK"):
		return HealthWarn
	}
	return HealthOK
}

// LastChange is when the stack last changed: its update, or its creation.
func (s Stack) LastChange() time.Time {
	if !s.Updated.IsZero() {
		return s.Updated
	}
	return s.Created
}

// StacksFunc reads a profile's stacks. The real one is Stacks; the demo and
// tests use made-up ones.
type StacksFunc func(ctx context.Context, profile string) ([]Stack, error)

// Stacks reads every stack that is not deleted, worst first, then by name.
// The call is read-only and free: cloudformation:DescribeStacks.
func Stacks(ctx context.Context, profile string) ([]Stack, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return nil, err
	}
	var out []Stack
	pages := cloudformation.NewDescribeStacksPaginator(cloudformation.NewFromConfig(cfg), &cloudformation.DescribeStacksInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, s := range page.Stacks {
			out = append(out, Stack{
				Name:        aws.ToString(s.StackName),
				Status:      string(s.StackStatus),
				Reason:      aws.ToString(s.StackStatusReason),
				Nested:      aws.ToString(s.ParentId) != "",
				Created:     aws.ToTime(s.CreationTime),
				Updated:     aws.ToTime(s.LastUpdatedTime),
				Description: aws.ToString(s.Description),
			})
		}
	}
	SortStacks(out)
	return out, nil
}

// SortStacks puts the worst first, then sorts by name.
func SortStacks(stacks []Stack) {
	sort.SliceStable(stacks, func(i, j int) bool {
		a, b := StackHealth(stacks[i].Status), StackHealth(stacks[j].Status)
		if a != b {
			return a > b
		}
		return stacks[i].Name < stacks[j].Name
	})
}

// StackOfFunc finds the stack that made a service. found is false when no
// stack made it. The real one is StackOf.
type StackOfFunc func(ctx context.Context, profile string, s Service) (st Stack, found bool, err error)

// StackOf finds the stack that made a service, from its ARN. Both calls
// are read-only and free: cloudformation:DescribeStackResources and
// cloudformation:DescribeStacks.
func StackOf(ctx context.Context, profile string, s Service) (Stack, bool, error) {
	if s.ARN == "" {
		return Stack{}, false, nil
	}
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return Stack{}, false, err
	}
	client := cloudformation.NewFromConfig(cfg)
	res, err := client.DescribeStackResources(ctx, &cloudformation.DescribeStackResourcesInput{PhysicalResourceId: aws.String(s.ARN)})
	if err != nil {
		// AWS says so with a ValidationError when no stack holds it.
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) && apiErr.ErrorCode() == "ValidationError" && strings.Contains(apiErr.ErrorMessage(), "does not exist") {
			return Stack{}, false, nil
		}
		return Stack{}, false, err
	}
	if len(res.StackResources) == 0 {
		return Stack{}, false, nil
	}
	name := aws.ToString(res.StackResources[0].StackName)
	st, err := client.DescribeStacks(ctx, &cloudformation.DescribeStacksInput{StackName: aws.String(name)})
	if err != nil {
		return Stack{}, false, err
	}
	out := Stack{Name: name}
	if len(st.Stacks) > 0 {
		s := st.Stacks[0]
		out.Status, out.Reason = string(s.StackStatus), aws.ToString(s.StackStatusReason)
		out.Created, out.Updated = aws.ToTime(s.CreationTime), aws.ToTime(s.LastUpdatedTime)
		out.Nested, out.Description = aws.ToString(s.ParentId) != "", aws.ToString(s.Description)
	}
	return out, true, nil
}

// StatusText says a status in plain words: "UPDATE_ROLLBACK_COMPLETE" is
// "update rollback complete".
func StatusText(status string) string {
	if status == "" {
		return "unknown"
	}
	return strings.ToLower(strings.ReplaceAll(status, "_", " "))
}
