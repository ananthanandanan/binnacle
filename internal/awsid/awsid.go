// Package awsid finds out which AWS account a profile logs in to.
//
// It makes one read-only AWS call, sts:GetCallerIdentity. That call needs no
// permissions and changes nothing. It answers "who am I?": the account
// number and the user or role ARN.
package awsid

import (
	"context"
	"errors"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/ssocreds"
	"github.com/aws/aws-sdk-go-v2/feature/ec2/imds"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go"
)

// Identity is who a profile logs in as.
type Identity struct {
	Account string // the 12-digit account number
	ARN     string // the user or role, like arn:aws:sts::123456789012:assumed-role/ReadOnly/jo
}

// Error is a failed lookup, in plain words, with the command that fixes it
// when there is one.
type Error struct {
	Summary string // what went wrong, in one short sentence
	Fix     string // a command to run, or "" if there is none
	Err     error  // the error from the AWS SDK
}

func (e *Error) Error() string { return e.Summary + ": " + e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// Lookup calls sts:GetCallerIdentity with the named profile. Errors are
// always an *Error.
func Lookup(ctx context.Context, profile string) (Identity, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithSharedConfigProfile(profile),
		// STS answers in every region, so any region works when the
		// profile has none.
		config.WithDefaultRegion("us-east-1"),
		// Binnacle runs on laptops, not EC2. Without this, a profile with
		// no login would wait for the EC2 metadata service before failing.
		config.WithEC2IMDSClientEnableState(imds.ClientDisabled),
	)
	if err != nil {
		return Identity{}, explain(err, profile)
	}
	out, err := sts.NewFromConfig(cfg).GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return Identity{}, explain(err, profile)
	}
	return Identity{Account: aws.ToString(out.Account), ARN: aws.ToString(out.Arn)}, nil
}

// explain turns an SDK error into an *Error a person can act on.
func explain(err error, profile string) *Error {
	e := &Error{Err: err}
	var apiErr smithy.APIError
	code := ""
	if errors.As(err, &apiErr) {
		code = apiErr.ErrorCode()
	}
	msg := err.Error()
	var ssoErr *ssocreds.InvalidTokenError
	switch {
	case errors.As(err, &ssoErr), code == "UnauthorizedException",
		strings.Contains(msg, "SSO token"), strings.Contains(msg, "SSO session"):
		e.Summary = "Your SSO login has expired or is missing"
		e.Fix = "aws sso login --profile " + profile
	case code == "ExpiredToken", code == "ExpiredTokenException", code == "RequestExpired":
		e.Summary = "The session token for this profile has expired"
	case code == "InvalidClientTokenId", code == "SignatureDoesNotMatch", code == "AccessDenied":
		e.Summary = "AWS did not accept this profile's login"
	case errors.Is(err, context.DeadlineExceeded):
		e.Summary = "AWS did not answer in time. Check your network"
	case strings.Contains(msg, "failed to refresh cached credentials"),
		strings.Contains(msg, "failed to retrieve credentials"),
		strings.Contains(msg, "no EC2 IMDS role found"):
		e.Summary = "This profile has no working login"
		e.Fix = "aws configure sso --profile " + profile
	default:
		e.Summary = "Could not look up the account"
	}
	return e
}
