// Package secrets reads secrets for the Wiring check and keeps only what
// the check needs: the key names inside each and a fingerprint of each
// value.
//
// This is the one place Binnacle reads a secret's value. It does so only
// when the user asks (v on the Settings diff) and says yes to the list of
// secrets it will read. The value is turned into fingerprints at once and
// dropped: it is never shown, logged, kept, or exported. The fingerprints use the same per-run key as the rest of
// Binnacle (settings.Fingerprint), so a secret can be compared with a plain
// setting, and they mean nothing after Binnacle quits.
package secrets

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"

	"github.com/ananthanandanan/binnacle/internal/settings"
)

// Info is what is kept of a secret. It never holds the value.
type Info struct {
	// Keys are the names inside a secret that holds a JSON object, sorted.
	// They are nil for any other secret.
	Keys  []string
	keyFP map[string]string
	fp    string // the whole value's fingerprint
}

// ReadFunc reads the secret a reference points at, for a profile. The real
// one is Read; demo mode and tests pass made-up ones.
type ReadFunc func(ctx context.Context, profile string, ref settings.Ref) (Info, error)

// Summarize makes the Info of a value. Callers drop the value right after.
func Summarize(value string) Info {
	info := Info{fp: settings.Fingerprint(value)}
	var obj map[string]json.RawMessage
	d := json.NewDecoder(bytes.NewReader([]byte(value)))
	if d.Decode(&obj) != nil || obj == nil || d.More() {
		return info
	}
	info.keyFP = make(map[string]string, len(obj))
	for k, raw := range obj {
		// ECS gives a string as its text, and anything else as JSON.
		var s string
		if json.Unmarshal(raw, &s) != nil {
			s = string(raw)
		}
		info.keyFP[k] = settings.Fingerprint(s)
		info.Keys = append(info.Keys, k)
	}
	slices.Sort(info.Keys)
	return info
}

// FP is the fingerprint of the value a reference gets: one key's value
// when key is set, else the whole value. ok is false when the key is not in
// the secret.
func (i Info) FP(key string) (fp string, ok bool) {
	if key == "" {
		return i.fp, true
	}
	fp, ok = i.keyFP[key]
	return fp, ok
}

// Has reports whether the secret holds a JSON key.
func (i Info) Has(key string) bool {
	_, ok := i.keyFP[key]
	return ok
}
