// Package inventory is the list of services a profile can see, and what in
// that list needs attention. It is what the Home screen shows.
//
// The data comes from AWS (List, in aws.go) or from the demo package. Both
// give a Snapshot, so the screen does not care which.
package inventory

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ananthanandanan/binnacle/internal/settings"
)

// Kind is the AWS service that runs an app.
type Kind string

const (
	KindECS       Kind = "ECS"
	KindAppRunner Kind = "App Runner"
)

// State is how a service is doing, worst last.
type State int

const (
	StateOK        State = iota
	StatePaused          // stopped on purpose (App Runner pause, or ECS scaled to 0)
	StateDeploying       // a deploy is rolling out
	StateDegraded        // fewer tasks running than wanted
	StateFailed          // the last deploy or create failed
)

func (s State) String() string {
	switch s {
	case StatePaused:
		return "paused"
	case StateDeploying:
		return "deploying"
	case StateDegraded:
		return "degraded"
	case StateFailed:
		return "failed"
	}
	return "ok"
}

// Service is one app: an ECS service or an App Runner service.
type Service struct {
	Kind    Kind
	Name    string
	Cluster string // the ECS cluster; "" for App Runner
	State   State
	// Running and Desired are task counts. App Runner does not report them,
	// so they are -1 there.
	Running, Desired int
	LastDeploy       time.Time // when the current version started rolling out; zero if not known
	Version          string    // the ECS task definition, like storefront-api:42
	// Image is the image the app runs, like "…/ledger-api:b58d1e7"; "" if
	// not known (App Runner built from code, or no permission to read it).
	Image string

	ARN string // the service's ARN; App Runner needs it to describe the service
	URL string // the App Runner web address; "" for ECS

	// Deployments are the ECS deploys going on now, the current one
	// (PRIMARY) first. Events are the newest ECS service events, newest
	// first. Both are empty for App Runner.
	Deployments []Deployment
	Events      []Event

	// Secrets are where its secret settings come from, and DBHosts the RDS
	// addresses in its other settings. They link it to the secret names and
	// databases lists. Both are empty when its settings could not be read.
	Secrets []settings.Ref
	DBHosts []string
	// DBSecrets are its secret settings whose name says they hold a
	// database's address (like DATABASE_URL, or DB_HOST, or key "host" of
	// a database secret). Only the name and where it comes from: never a
	// value.
	DBSecrets []DBSecret

	// Tags are the service's AWS tags, used to sort it into a product and
	// environment; nil when it has none or they could not be read.
	Tags map[string]string
}

// Deployment is one ECS deploy: the version it rolls out and how far it is.
type Deployment struct {
	Status  string // PRIMARY (the newest) or ACTIVE (an older one still running)
	Rollout string // COMPLETED, IN_PROGRESS, or FAILED
	Reason  string // why the rollout is in that state, in AWS's words
	Version string // the task definition, like storefront-api:42
	Started time.Time
	Updated time.Time // when ECS last changed it; for a finished deploy, about when it finished
	// Running, Desired, and Pending are this deploy's task counts. Failed
	// counts tasks that failed to start or stay up during the deploy.
	Running, Desired, Pending, Failed int
}

// Event is one line from an ECS service's event log.
type Event struct {
	At      time.Time
	Message string
}

// Snapshot is everything Home shows for one profile, at one time.
type Snapshot struct {
	Services []Service
	// Problems are parts that could not be read, like "App Runner: not
	// available in this region". The rest of the list is still good.
	Problems []string
	At       time.Time // when the data was read
}

// ListFunc reads a Snapshot for a profile. The real one is List; the demo
// and tests use made-up ones.
type ListFunc func(ctx context.Context, profile string) (Snapshot, error)

// Sort puts services in a steady order: by cluster (App Runner last), then
// by name.
func Sort(services []Service) {
	sort.SliceStable(services, func(i, j int) bool {
		a, b := services[i], services[j]
		if a.Kind != b.Kind {
			return a.Kind == KindECS
		}
		if a.Cluster != b.Cluster {
			return a.Cluster < b.Cluster
		}
		return a.Name < b.Name
	})
}

// Alert is one line in "Needs attention".
type Alert struct {
	State   State  // the service's state, which gives the line its mark
	Service string // the service it is about
	Text    string
}

// Attention lists what needs a look, most urgent first. now is used to say
// how long a deploy has been running.
func Attention(services []Service, now time.Time) []Alert {
	var urgent, info []Alert
	for _, s := range services {
		switch s.State {
		case StateFailed:
			urgent = append(urgent, Alert{s.State, s.Name, "last deploy failed"})
		case StateDegraded:
			urgent = append(urgent, Alert{s.State, s.Name, fmt.Sprintf("%d of %d tasks running", s.Running, s.Desired)})
		case StateDeploying:
			text := "deploy running"
			if !s.LastDeploy.IsZero() {
				text += " (" + Since(now, s.LastDeploy) + ")"
			}
			urgent = append(urgent, Alert{s.State, s.Name, text})
		case StatePaused:
			info = append(info, Alert{s.State, s.Name, "paused"})
		}
	}
	return append(urgent, info...)
}

// Since says how long ago t was, in short words: "40s", "3m", "2h", "11d".
func Since(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", max(0, int(d.Seconds())))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// DBSecret is a secret setting that holds a database's address.
type DBSecret struct {
	Setting string // the setting's name, like DATABASE_URL
	From    settings.Ref
}

// DBAddressSetting says whether a setting, by its name and the JSON key it
// takes from its secret, holds a database's address: DATABASE_URL, DB_HOST,
// PGHOST, or a database setting reading key "host". It goes by common
// names only, so it is a hint, never a link.
func DBAddressSetting(name, key string) bool {
	n := strings.ToUpper(name)
	k := strings.ToLower(key)
	db := false
	for _, w := range []string{"DATABASE", "DB", "POSTGRES", "MYSQL", "MARIADB", "RDS", "AURORA"} {
		db = db || strings.Contains(n, w)
	}
	if n == "PGHOST" || n == "PGURL" {
		return true
	}
	if !db {
		return false
	}
	for _, w := range []string{"HOST", "URL", "URI", "ENDPOINT", "DSN", "ADDRESS", "CONNECTION"} {
		if strings.Contains(n, w) {
			return true
		}
	}
	switch k {
	case "host", "hostname", "endpoint", "url", "uri", "dsn", "address":
		return true
	}
	return false
}

// Link sets s.Secrets and s.DBHosts from settings, and from the plain values
// they came from. Only addresses are kept from a value, never the value.
func (s *Service) Link(list []settings.Setting, values []string) {
	s.Secrets, s.DBHosts, s.DBSecrets = nil, nil, nil
	for _, st := range list {
		if st.Kind == settings.Secret {
			s.Secrets = append(s.Secrets, st.From)
			if DBAddressSetting(st.Name, st.From.Key) {
				s.DBSecrets = append(s.DBSecrets, DBSecret{Setting: st.Name, From: st.From})
			}
		}
	}
	for _, v := range values {
		for _, h := range RDSHosts(v) {
			if !slices.Contains(s.DBHosts, h) {
				s.DBHosts = append(s.DBHosts, h)
			}
		}
	}
}
