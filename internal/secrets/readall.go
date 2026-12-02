package secrets

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/aws/smithy-go"

	"github.com/ananthanandanan/binnacle/internal/settings"
)

// Need is one secret to read, and the profile to read it with.
type Need struct {
	Profile string
	Ref     settings.Ref
}

// key is what makes two needs the same secret: the JSON key is left out,
// since one read gives every key.
func (n Need) key() string {
	return n.Profile + "\x00" + n.Ref.Store + "\x00" + n.Ref.ID + "\x00" + n.Ref.Stage + "\x00" + n.Ref.Version
}

// Needs is the secrets the settings of one side come from, each once.
func Needs(profile string, list []settings.Setting) []Need {
	var out []Need
	seen := map[string]bool{}
	for _, s := range list {
		if s.Kind != settings.Secret {
			continue
		}
		n := Need{Profile: profile, Ref: s.From}
		if !seen[n.key()] {
			seen[n.key()] = true
			out = append(out, n)
		}
	}
	return out
}

// Unique drops needs that repeat, as when both sides are in one profile
// and use the same secret.
func Unique(needs []Need) []Need {
	var out []Need
	seen := map[string]bool{}
	for _, n := range needs {
		if !seen[n.key()] {
			seen[n.key()] = true
			out = append(out, n)
		}
	}
	return out
}

// Found is what reading each secret gave.
type Found map[string]answer

type answer struct {
	info Info
	err  error
}

// maxReads is how many secrets are read at the same time.
const maxReads = 5

// ReadAll reads each secret once, at most maxReads at a time. A secret
// that cannot be read is kept with its error; the others are still read.
func ReadAll(ctx context.Context, needs []Need, read ReadFunc) Found {
	needs = Unique(needs)
	found := make(Found, len(needs))
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, maxReads)
	for _, n := range needs {
		wg.Go(func() {
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				mu.Lock()
				found[n.key()] = answer{err: ctx.Err()}
				mu.Unlock()
				return
			}
			info, err := read(ctx, n.Profile, n.Ref)
			mu.Lock()
			found[n.key()] = answer{info: info, err: err}
			mu.Unlock()
		})
	}
	wg.Wait()
	return found
}

// Apply gives a copy of one side's settings with what reading found: each
// secret setting gets its value's fingerprint, or "key missing", or why
// it could not be read. Settings whose secret was not read stay as they
// were.
func Apply(profile string, list []settings.Setting, found Found) []settings.Setting {
	out := make([]settings.Setting, len(list))
	copy(out, list)
	for i := range out {
		s := &out[i]
		if s.Kind != settings.Secret {
			continue
		}
		a, ok := found[Need{Profile: profile, Ref: s.From}.key()]
		if !ok {
			continue
		}
		switch fp, has := a.info.FP(s.From.Key); {
		case a.err != nil:
			s.Read = settings.Read{Done: true, Err: Reason(a.err)}
		case !has:
			s.Read = settings.Read{Done: true, Missing: true}
		default:
			s.Read = settings.Read{Done: true, FP: fp}
		}
	}
	return out
}

// Reason says in a few words why a secret could not be read.
func Reason(err error) string {
	var api smithy.APIError
	if errors.As(err, &api) {
		msg := strings.ToLower(api.ErrorMessage())
		switch code := api.ErrorCode(); {
		case strings.Contains(msg, "kms") || code == "DecryptionFailure":
			return "no access (needs kms:Decrypt)"
		case code == "AccessDeniedException" || code == "AccessDenied":
			return "no access"
		case code == "ResourceNotFoundException" || code == "ParameterNotFound":
			return "secret not found"
		}
		return api.ErrorCode()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "took too long"
	}
	line, _, _ := strings.Cut(err.Error(), "\n")
	return line
}
