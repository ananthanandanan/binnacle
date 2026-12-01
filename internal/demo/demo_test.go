package demo

import (
	"context"
	"errors"
	"testing"

	"github.com/ananthanandanan/binnacle/internal/awsid"
	"github.com/ananthanandanan/binnacle/internal/inventory"
)

func TestEveryProfileAnswers(t *testing.T) {
	for _, p := range Profiles() {
		id, err := Lookup(context.Background(), p.Name)
		if p.Name == ExpiredProfile {
			var e *awsid.Error
			if !errors.As(err, &e) || e.Fix != "aws sso login --profile "+p.Name {
				t.Errorf("%s: want an expired-login error with a fix, got %v", p.Name, err)
			}
			continue
		}
		if err != nil || len(id.Account) != 12 {
			t.Errorf("%s: got %+v, %v; want a 12-digit account", p.Name, id, err)
		}
	}
}

func TestUnknownProfile(t *testing.T) {
	if _, err := Lookup(context.Background(), "nope"); err == nil {
		t.Error("want an error for a profile that is not in the demo")
	}
}

func TestEveryWorkingProfileHasServices(t *testing.T) {
	for _, p := range Profiles() {
		snap, err := List(context.Background(), p.Name)
		if p.Name == ExpiredProfile {
			if err == nil {
				t.Errorf("%s: want an error, its login has run out", p.Name)
			}
			continue
		}
		if err != nil || len(snap.Services) == 0 {
			t.Errorf("%s: got %d services, %v", p.Name, len(snap.Services), err)
		}
	}
}

func TestDetailForEveryService(t *testing.T) {
	for profile := range services {
		snap, err := List(context.Background(), profile)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range snap.Services {
			d, err := Detail(context.Background(), profile, s)
			if err != nil {
				t.Fatalf("%s/%s: %v", profile, s.Name, err)
			}
			if d.Service.Name != s.Name || d.Service.ARN == "" || d.CPU == "" {
				t.Errorf("%s/%s: %+v", profile, s.Name, d)
			}
			if s.Kind == inventory.KindECS && (len(d.Containers) == 0 || len(d.Service.Deployments) == 0 || len(d.Service.Events) == 0) {
				t.Errorf("%s/%s: no containers, deploys, or events", profile, s.Name)
			}
		}
	}
}

func TestPrevious(t *testing.T) {
	for in, want := range map[string]string{"ledger-api:18": "ledger-api:17", "ledger-api:1": "ledger-api:1", "": ""} {
		if got := previous(in); got != want {
			t.Errorf("previous(%q) = %q, want %q", in, got, want)
		}
	}
}
