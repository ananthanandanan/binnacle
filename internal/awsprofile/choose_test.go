package awsprofile

import (
	"strings"
	"testing"
)

// Made-up profiles. Not a real setup.
var chooseProfiles = []Profile{
	{Name: "default", Region: "us-east-1", Kind: KindKeys},
	{Name: "acme-dev", Region: "eu-west-1", Kind: KindSSO},
	{Name: "acme-prod", Kind: KindRole},
}

func TestChoose(t *testing.T) {
	tests := []struct {
		name       string
		flag, env  string
		wantName   string // "" means the picker
		wantErrHas []string
	}{
		{name: "nothing given shows the picker"},
		{name: "flag", flag: "acme-dev", wantName: "acme-dev"},
		{name: "env var", env: "acme-prod", wantName: "acme-prod"},
		{name: "flag wins over env var", flag: "acme-dev", env: "acme-prod", wantName: "acme-dev"},
		{name: "spaces are ignored", flag: "  acme-dev ", wantName: "acme-dev"},
		{name: "blank flag falls back to env var", flag: " ", env: "default", wantName: "default"},
		{name: "unknown flag", flag: "acme-stage",
			wantErrHas: []string{`"acme-stage"`, "--profile", "default, acme-dev, acme-prod"}},
		{name: "unknown env var", env: "nope",
			wantErrHas: []string{`"nope"`, "AWS_PROFILE"}},
		{name: "unknown flag is an error even if env var is fine", flag: "nope", env: "acme-dev",
			wantErrHas: []string{"--profile"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, ok, err := Choose(chooseProfiles, tt.flag, tt.env)
			if len(tt.wantErrHas) > 0 {
				if err == nil {
					t.Fatalf("want an error, got profile %q", p.Name)
				}
				for _, s := range tt.wantErrHas {
					if !strings.Contains(err.Error(), s) {
						t.Errorf("error %q is missing %q", err, s)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ok != (tt.wantName != "") || p.Name != tt.wantName {
				t.Errorf("got %q (ok=%v), want %q", p.Name, ok, tt.wantName)
			}
		})
	}
}
