// Package settings reads a service's environment variables and secrets,
// and compares two services.
//
// It never keeps a value that may be secret:
//
//   - A secret from Secrets Manager or Parameter Store is known by where
//     it comes from. Its value is read only when the user asks (v on the
//     Settings diff), and then only its fingerprint is kept (see package
//     secrets).
//   - A plain value whose name or text looks like a secret (API_KEY, a
//     private key, an AWS key) keeps only a fingerprint.
//   - A password inside a URL is replaced with "•••".
//
// A fingerprint is an HMAC of the value with a random key made when
// Binnacle starts. It tells "same" from "different" on this screen, but it
// cannot be used to guess a value, and it changes on every run.
package settings

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"regexp"
	"strings"
)

// Kind is how a setting gets its value.
type Kind int

const (
	// Plain is plain text in the service's settings. The value is shown.
	Plain Kind = iota
	// Hidden is plain text that looks like a secret. Only a fingerprint is
	// kept.
	Hidden
	// Secret comes from Secrets Manager or Parameter Store. Only where it
	// comes from is kept.
	Secret
)

// Setting is one environment variable of one container.
type Setting struct {
	Container string // the ECS container; "" for App Runner
	Name      string
	Kind      Kind
	Value     string // Plain only: the value, with any URL password hidden
	FP        string // Plain and Hidden: the fingerprint of the value, to compare
	From      Ref    // Secret only: where the value comes from
	Read      Read   // Secret only: what reading the secret found
}

// Read is what reading a Secret setting's secret found. The zero Read
// means it was not read.
type Read struct {
	Done    bool
	FP      string // the fingerprint of the value the setting gets
	Missing bool   // the JSON key the setting asks for is not in the secret
	Err     string // why the secret could not be read, in a few words
}

// known is the fingerprint of the value s gets, if Binnacle knows it.
func known(s *Setting) (string, bool) {
	if s.Kind != Secret {
		return s.FP, true
	}
	if !s.Read.Done || s.Read.Missing || s.Read.Err != "" {
		return "", false
	}
	return s.Read.FP, true
}

// Ref is where a secret's value comes from.
type Ref struct {
	Store   string // "Secrets Manager" or "Parameter Store"
	Region  string // "" when not in the reference
	Account string // "" when not in the reference
	Name    string // the secret or parameter name
	Key     string // Secrets Manager only: the JSON key inside the secret; "" for all of it

	// ID is what to ask AWS for: the secret's ARN without the JSON key, the
	// parameter's ARN, or the parameter's name.
	ID string
	// Stage and Version pin a Secrets Manager version; "" for the current
	// one.
	Stage, Version string
}

// String is the reference in short: "Secrets Manager storefront/prod →
// MAPS_API_KEY".
func (r Ref) String() string {
	s := r.Store + " " + r.Name
	if r.Key != "" {
		s += " → " + r.Key
	}
	return s
}

// key is made once per run, so fingerprints cannot be compared between
// runs or machines.
var key = func() []byte {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("settings: no random key: " + err.Error())
	}
	return b
}()

// Fingerprint is the full fingerprint of a value. Show only Short(fp).
func Fingerprint(value string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(value))
	return hex.EncodeToString(m.Sum(nil))
}

// Short is the first 4 characters of a fingerprint, for the screen.
func Short(fp string) string {
	return fp[:min(4, len(fp))]
}

// secretName finds names that usually hold a secret: API_KEY, apiKey,
// DB_PASSWORD, authToken, PRIVATE_KEY_PEM, SENTRY_DSN, and so on. It errs on
// the safe side, so CACHE_KEY_PREFIX is hidden too.
var secretName = regexp.MustCompile(`(?i)(secret|passw|pwd|token|credential|private|signing|salt|key($|[_.-])|dsn|cert)`)

// secretValue finds values that are secrets whatever their name: AWS keys,
// private keys, well-known token forms, and JWTs.
var secretValue = regexp.MustCompile(`(A[KS]IA[0-9A-Z]{16}|-----BEGIN|\bsk_(live|test)_|\bgh[pousr]_[A-Za-z0-9]{20,}|\bxox[abprs]-|\beyJ[A-Za-z0-9_-]{8,}\.eyJ)`)

// LooksSecret reports whether a plain setting should keep only its
// fingerprint.
func LooksSecret(name, value string) bool {
	return secretName.MatchString(name) || secretValue.MatchString(value)
}

// FromPlain makes a setting from a plain value. The value is kept only if
// it does not look secret.
func FromPlain(container, name, value string) Setting {
	s := Setting{Container: container, Name: name, FP: Fingerprint(value)}
	if LooksSecret(name, value) {
		s.Kind = Hidden
		return s
	}
	s.Value = hideURLPassword(value)
	return s
}

// FromSecret makes a setting from a secret reference: an ECS valueFrom or
// an App Runner secret, which is a Secrets Manager or Parameter Store ARN,
// or a parameter name.
func FromSecret(container, name, valueFrom string) Setting {
	return Setting{Container: container, Name: name, Kind: Secret, From: ParseRef(valueFrom)}
}

// hideURLPassword replaces the password in a URL like
// postgres://app:hunter2@db:5432/app with "•••".
func hideURLPassword(value string) string {
	if !strings.Contains(value, "://") || !strings.Contains(value, "@") {
		return value
	}
	u, err := url.Parse(value)
	if err != nil {
		// Can't tell where the password is, so hide everything after the
		// scheme.
		scheme, _, _ := strings.Cut(value, "://")
		return scheme + "://•••"
	}
	if u.User == nil {
		return value
	}
	if _, has := u.User.Password(); !has {
		return value
	}
	user := u.User.Username()
	u.User = nil
	rest := strings.TrimPrefix(u.String(), u.Scheme+"://")
	return u.Scheme + "://" + user + ":•••@" + rest
}

// ParseRef reads a secret reference:
//
//	arn:aws:secretsmanager:REGION:ACCOUNT:secret:NAME[:JSON-KEY[:STAGE[:VERSION]]]
//	arn:aws:ssm:REGION:ACCOUNT:parameter/NAME
//	NAME (a Parameter Store name in the same account and region)
func ParseRef(valueFrom string) Ref {
	if !strings.HasPrefix(valueFrom, "arn:") {
		return Ref{Store: "Parameter Store", Name: valueFrom, ID: valueFrom}
	}
	parts := strings.Split(valueFrom, ":")
	if len(parts) < 6 {
		return Ref{Store: "unknown", Name: valueFrom, ID: valueFrom}
	}
	r := Ref{Region: parts[3], Account: parts[4], ID: valueFrom}
	switch parts[2] {
	case "secretsmanager":
		r.Store = "Secrets Manager"
		r.ID = strings.Join(parts[:min(7, len(parts))], ":")
		if len(parts) > 6 {
			r.Name = parts[6]
		}
		if len(parts) > 7 {
			r.Key = parts[7]
		}
		if len(parts) > 8 {
			r.Stage = parts[8]
		}
		if len(parts) > 9 {
			r.Version = parts[9]
		}
	case "ssm":
		r.Store = "Parameter Store"
		r.Name = strings.TrimPrefix(strings.Join(parts[5:], ":"), "parameter")
	default:
		r.Store, r.Name = parts[2], strings.Join(parts[5:], ":")
	}
	return r
}

// ShortName is the secret's name without the 6 random characters Secrets
// Manager adds in a full ARN, for a narrow column: "storefront/prod".
func (r Ref) ShortName() string {
	if r.Store == "Secrets Manager" && len(r.Name) > 7 && suffix.MatchString(r.Name[len(r.Name)-7:]) {
		return r.Name[:len(r.Name)-7]
	}
	return r.Name
}

// suffix is the 6 random characters Secrets Manager adds to a secret's
// name in its full ARN: name-AbC123.
var suffix = regexp.MustCompile(`^-[A-Za-z0-9]{6}$`)

// SameRef reports whether a and b point at the same secret. A region or
// account that is not in a reference matches any. A full ARN ends the name
// with 6 random characters that a partial ARN leaves out; both name the
// same secret.
func SameRef(a, b Ref) bool {
	if a.Store != b.Store || a.Key != b.Key {
		return false
	}
	if a.Region != "" && b.Region != "" && a.Region != b.Region {
		return false
	}
	if a.Account != "" && b.Account != "" && a.Account != b.Account {
		return false
	}
	if a.Name == b.Name {
		return true
	}
	if a.Store != "Secrets Manager" {
		return false
	}
	long, short := a.Name, b.Name
	if len(long) < len(short) {
		long, short = short, long
	}
	return strings.HasPrefix(long, short) && suffix.MatchString(long[len(short):])
}
