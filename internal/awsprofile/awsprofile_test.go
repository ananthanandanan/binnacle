package awsprofile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadTestdata(t *testing.T) []Profile {
	t.Helper()
	profiles, err := LoadFiles(
		filepath.Join("testdata", "config"),
		filepath.Join("testdata", "credentials"),
	)
	if err != nil {
		t.Fatalf("LoadFiles: %v", err)
	}
	return profiles
}

func TestLoadFiles(t *testing.T) {
	got := loadTestdata(t)
	want := []Profile{
		{Name: "default", Region: "us-east-1", Kind: KindKeys},
		{Name: "acme-audit", Region: "", Kind: KindRole},
		{Name: "acme-dev", Region: "eu-west-1", Kind: KindSSO},
		{Name: "acme-keys", Region: "", Kind: KindKeys},
		{Name: "acme-prod", Region: "eu-west-1", Kind: KindSSO},
		{Name: "acme-tool", Region: "ap-south-1", Kind: KindProcess},
		{Name: "region-only", Region: "us-west-2", Kind: KindNone},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d profiles, want %d:\n%+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("profile %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

// The fake secrets in testdata/credentials must not appear anywhere in what
// LoadFiles returns.
func TestNoSecretValues(t *testing.T) {
	dump := fmt.Sprintf("%#v", loadTestdata(t))
	for _, secret := range []string{"FAKE-KEY-ID", "FAKE-SECRET", "FAKE-TOKEN", "example-helper", "arn:aws"} {
		if strings.Contains(dump, secret) {
			t.Errorf("result contains %q, which should never be kept:\n%s", secret, dump)
		}
	}
}

// Parsing must drop every value except the ones in keepValue, even before
// profiles are built.
func TestParseDropsValues(t *testing.T) {
	sections, err := parse(strings.NewReader("[x]\naws_secret_access_key = FAKE-SECRET\nregion = eu-west-1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if v := sections["x"]["aws_secret_access_key"]; v != "" {
		t.Errorf("secret value kept: %q", v)
	}
	if _, ok := sections["x"]["aws_secret_access_key"]; !ok {
		t.Error("secret key name should still be recorded")
	}
	if v := sections["x"]["region"]; v != "eu-west-1" {
		t.Errorf("region = %q, want eu-west-1", v)
	}
}

func TestMissingFiles(t *testing.T) {
	dir := t.TempDir()
	profiles, err := LoadFiles(filepath.Join(dir, "nope"), filepath.Join(dir, "nope2"))
	if err != nil {
		t.Fatalf("missing files should not be an error: %v", err)
	}
	if len(profiles) != 0 {
		t.Errorf("got %d profiles, want 0", len(profiles))
	}
}

func TestPathsFromEnv(t *testing.T) {
	t.Setenv("HOME", "/home/tester")
	t.Setenv("AWS_CONFIG_FILE", "~/custom/config")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", "/elsewhere/creds")

	config, creds, err := Paths()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("/home/tester", "custom", "config"); config != want {
		t.Errorf("config = %q, want %q", config, want)
	}
	if creds != "/elsewhere/creds" {
		t.Errorf("credentials = %q, want /elsewhere/creds", creds)
	}
}

func TestPathsDefault(t *testing.T) {
	t.Setenv("HOME", "/home/tester")
	t.Setenv("AWS_CONFIG_FILE", "")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", "")

	config, creds, err := Paths()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("/home/tester", ".aws", "config"); config != want {
		t.Errorf("config = %q, want %q", config, want)
	}
	if want := filepath.Join("/home/tester", ".aws", "credentials"); creds != want {
		t.Errorf("credentials = %q, want %q", creds, want)
	}
}

// AWS_REGION, or else AWS_DEFAULT_REGION, is the region the AWS SDK uses
// over the profile's own, so it is the one to show.
func TestEnvRegionWins(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "config")
	if err := os.WriteFile(config, []byte("[profile acme-dev]\nregion = eu-west-1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_CONFIG_FILE", config)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(dir, "none"))
	for _, c := range []struct{ region, defaultRegion, want string }{
		{"", "", "eu-west-1"},
		{"", "ap-south-1", "ap-south-1"},
		{"us-west-2", "ap-south-1", "us-west-2"},
	} {
		t.Setenv("AWS_REGION", c.region)
		t.Setenv("AWS_DEFAULT_REGION", c.defaultRegion)
		profiles, err := Load()
		if err != nil || len(profiles) != 1 || profiles[0].Region != c.want {
			t.Errorf("AWS_REGION=%q AWS_DEFAULT_REGION=%q: got %+v, %v; want region %s", c.region, c.defaultRegion, profiles, err, c.want)
		}
	}
}
