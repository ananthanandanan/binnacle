package awsid

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/credentials/ssocreds"
	"github.com/aws/smithy-go"
)

func TestExplain(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		summary string
		fix     string
	}{
		{"expired SSO", fmt.Errorf("failed to refresh cached credentials, %w", &ssocreds.InvalidTokenError{}),
			"SSO login", "aws sso login --profile acme-dev"},
		{"SSO token missing", errors.New("cached SSO token is expired, or not present, and cannot be refreshed"),
			"SSO login", "aws sso login --profile acme-dev"},
		{"SSO token revoked", &smithy.GenericAPIError{Code: "UnauthorizedException"},
			"SSO login", "aws sso login --profile acme-dev"},
		{"expired keys", &smithy.GenericAPIError{Code: "ExpiredToken"}, "expired", ""},
		{"bad keys", &smithy.GenericAPIError{Code: "InvalidClientTokenId"}, "did not accept", ""},
		{"slow network", fmt.Errorf("send request: %w", context.DeadlineExceeded), "in time", ""},
		{"no login", errors.New("failed to retrieve credentials: no EC2 IMDS role found"),
			"no working login", "aws configure sso --profile acme-dev"},
		{"anything else", errors.New("boom"), "Could not look up", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := Explain(tt.err, "acme-dev")
			if !strings.Contains(e.Summary, tt.summary) || e.Fix != tt.fix {
				t.Errorf("got %q / %q, want summary with %q and fix %q", e.Summary, e.Fix, tt.summary, tt.fix)
			}
			if !errors.Is(e, tt.err) {
				t.Error("the SDK error is lost")
			}
		})
	}
}

// useTestConfig points the SDK at the made-up config in ../awsprofile/testdata
// and at an empty home folder, so no real login or SSO cache is used.
func useTestConfig(t *testing.T) {
	dir, _ := filepath.Abs("../awsprofile/testdata")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(dir, "config"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(dir, "credentials"))
	for _, k := range []string{"AWS_PROFILE", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_REGION"} {
		t.Setenv(k, "")
	}
}

// These profiles fail before any network call: one has no SSO token cached,
// the other has no login at all.
func TestLookupWithoutLogin(t *testing.T) {
	useTestConfig(t)
	tests := []struct{ profile, summary, fix string }{
		{"acme-dev", "SSO login", "aws sso login --profile acme-dev"},
		{"region-only", "no working login", "aws configure sso --profile region-only"},
	}
	for _, tt := range tests {
		t.Run(tt.profile, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, err := Lookup(ctx, tt.profile)
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("got %v, want an *Error", err)
			}
			if !strings.Contains(e.Summary, tt.summary) || e.Fix != tt.fix {
				t.Errorf("got %q / %q (%v), want %q / %q", e.Summary, e.Fix, e.Err, tt.summary, tt.fix)
			}
		})
	}
}
