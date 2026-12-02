package secrets

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/smithy-go"

	"github.com/ananthanandanan/binnacle/internal/settings"
)

// All names, accounts, and values here are made up.

func arn(name, key string) string {
	return "arn:aws:secretsmanager:eu-west-1:123456789012:secret:" + name + ":" + key + "::"
}

func TestReadAllReadsEachOnce(t *testing.T) {
	left := []settings.Setting{
		settings.FromSecret("app", "DB_PASSWORD", arn("storefront/staging-St3c4D", "DB_PASSWORD")),
		settings.FromSecret("app", "MAPS_API_KEY", arn("storefront/staging-St3c4D", "MAPS_API_KEY")),
		settings.FromSecret("app", "NEW_KEY", arn("storefront/staging-St3c4D", "NEW_KEY")),
		settings.FromSecret("app", "TOKEN", arn("other/staging-St3c4D", "")),
		settings.FromPlain("app", "PORT", "8080"),
	}
	needs := Needs("acme-staging", left)
	if len(needs) != 2 {
		t.Fatalf("want 2 secrets to read, got %d", len(needs))
	}
	if len(Unique(append(needs, needs...))) != 2 {
		t.Error("Unique should drop repeats")
	}

	var calls atomic.Int32
	read := func(_ context.Context, profile string, ref settings.Ref) (Info, error) {
		calls.Add(1)
		if strings.Contains(ref.Name, "other") {
			return Info{}, errors.New("boom\nmore")
		}
		return Summarize(`{"DB_PASSWORD":"pw-made-up","MAPS_API_KEY":"maps-made-up"}`), nil
	}
	found := ReadAll(context.Background(), append(needs, needs...), read)
	if calls.Load() != 2 {
		t.Errorf("read %d times, want 2", calls.Load())
	}
	got := Apply("acme-staging", left, found)
	if got[0].Read != (settings.Read{Done: true, FP: settings.Fingerprint("pw-made-up")}) {
		t.Errorf("DB_PASSWORD: %+v", got[0].Read)
	}
	if !got[2].Read.Missing || got[3].Read.Err != "boom" || got[4].Read.Done {
		t.Errorf("missing, error, plain: %+v %+v %+v", got[2].Read, got[3].Read, got[4].Read)
	}
	if left[0].Read.Done {
		t.Error("Apply should not change the list it is given")
	}
	// Another profile's settings get nothing from this profile's reads.
	if Apply("acme-prod", left, found)[0].Read.Done {
		t.Error("reads are per profile")
	}
	for _, s := range got {
		if v := fmt.Sprintf("%+v", s); strings.Contains(v, "made-up") {
			t.Errorf("a setting holds a value: %s", v)
		}
	}
}

func TestReadAllAtMostFive(t *testing.T) {
	var needs []Need
	for i := range 12 {
		needs = append(needs, Need{Profile: "acme-dev", Ref: settings.ParseRef(arn(fmt.Sprintf("s%d-Dv1a2B", i), ""))})
	}
	var mu sync.Mutex
	now, most := 0, 0
	read := func(context.Context, string, settings.Ref) (Info, error) {
		mu.Lock()
		now++
		most = max(most, now)
		mu.Unlock()
		time.Sleep(5 * time.Millisecond)
		mu.Lock()
		now--
		mu.Unlock()
		return Summarize("x"), nil
	}
	if found := ReadAll(context.Background(), needs, read); len(found) != 12 {
		t.Errorf("found %d", len(found))
	}
	if most > maxReads {
		t.Errorf("%d reads at once", most)
	}
}

func TestReason(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&smithy.GenericAPIError{Code: "AccessDeniedException", Message: "not allowed to call kms:Decrypt"}, "no access (needs kms:Decrypt)"},
		{&smithy.GenericAPIError{Code: "AccessDeniedException", Message: "not authorized"}, "no access"},
		{fmt.Errorf("reading x: %w", &smithy.GenericAPIError{Code: "ResourceNotFoundException"}), "secret not found"},
		{context.DeadlineExceeded, "took too long"},
	} {
		if got := Reason(tc.err); got != tc.want {
			t.Errorf("%v: got %q, want %q", tc.err, got, tc.want)
		}
	}
}
