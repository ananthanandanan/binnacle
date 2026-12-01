package demo

import (
	"context"
	"errors"
	"testing"

	"github.com/ananthanandanan/binnacle/internal/awsid"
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
