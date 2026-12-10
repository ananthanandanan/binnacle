// Package risks finds what in an AWS account should be fixed: databases
// open to the internet or not encrypted, failed stacks, services that use
// another account's secret, and images with known vulnerabilities.
//
// Find only looks at data the app already reads (services, databases,
// stacks) and at image scan results (Scans, in aws.go). Every call behind
// it is read-only and free.
package risks

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ananthanandanan/binnacle/internal/inventory"
)

// Level is how much a risk matters, worst first.
type Level int

const (
	High Level = iota
	Medium
	Low
)

func (l Level) String() string {
	return [...]string{"HIGH", "MED", "LOW"}[l]
}

// Risk is one thing to fix.
type Risk struct {
	Level Level
	Kind  string // what it is about: "database", "stack", "service", or "image"
	What  string // its name
	Text  string // the risk, in a few words, short enough for a column
	// Detail says more, like which secret and account; "" if Text says
	// it all.
	Detail string
	Fix    string // how to fix it, in plain words
	// Services are the services on Home it is about, to open from the
	// screen; empty when none.
	Services []string
}

// Input is everything Find looks at. Any part may be empty when it could
// not be read.
type Input struct {
	Account string // the account of the profile, to spot another account's secret
	// Prod reports whether a thing with this name and these tags is in
	// production; nil means nothing is.
	Prod      func(name string, tags map[string]string) bool
	Services  []inventory.Service
	Databases []inventory.Database
	Stacks    []inventory.Stack
	Scans     map[string]Scan // by image, as in Service.Image
	// Wiring links services to databases beyond their settings; the zero
	// value links by settings and the database's own secret.
	Wiring inventory.Wiring
}

// Scan is an image's scan result: how many findings of each severity.
type Scan struct {
	Critical, High, Medium int
	// NotScanned is true when the image has no scan, so nothing is known.
	NotScanned bool
}

// Find lists the risks in in, worst first, then by kind and name.
func Find(in Input) []Risk {
	var out []Risk
	add := func(r Risk) { out = append(out, r) }
	prod := func(name string, tags map[string]string) bool { return in.Prod != nil && in.Prod(name, tags) }

	for _, d := range in.Databases {
		users := dbUsers(d, in.Services, in.Wiring)
		dbProd := prod(d.ID, d.Tags)
		if d.Public {
			add(Risk{Level: High, Kind: "database", What: d.ID, Services: users,
				Text: "open to the internet",
				Fix:  "Turn off \"Publicly accessible\" on the database, so only apps inside its network can reach it. Check its security group too: it should not allow 0.0.0.0/0."})
		}
		if !d.Encrypted {
			lvl := Medium
			if dbProd {
				lvl = High
			}
			add(Risk{Level: lvl, Kind: "database", What: d.ID, Services: users,
				Text: "not encrypted at rest",
				Fix:  "Encryption cannot be turned on in place. Take a snapshot, copy it with encryption on, and make a new database from the copy."})
		}
		if dbProd && !d.MultiAZ && d.Status != "stopped" {
			add(Risk{Level: Low, Kind: "database", What: d.ID, Services: users,
				Text: "production database in one zone",
				Fix:  "Turn on Multi-AZ, so a standby in another zone takes over if this one fails. It costs about twice as much."})
		}
		if d.Status == "stopped" {
			r := Risk{Level: Low, Kind: "database", What: d.ID, Services: users, Text: "stopped",
				Fix: "AWS starts a stopped database again after 7 days, and its storage is billed while stopped. If nothing needs it, take a final snapshot and delete it."}
			if len(users) == 0 {
				r.Detail = "No service here uses it by its settings, its secret, or its stack, so it may be unused."
			}
			add(r)
		}
	}

	for _, s := range in.Stacks {
		switch {
		case s.Status == "ROLLBACK_COMPLETE":
			add(Risk{Level: Low, Kind: "stack", What: s.Name, Text: "failed to create", Detail: s.Reason,
				Fix: "Nothing in it runs. Read why it failed (: stacks), then delete it; it cannot be updated."})
		case inventory.StackHealth(s.Status) == inventory.HealthBad:
			add(Risk{Level: Medium, Kind: "stack", What: s.Name, Text: strings.ToLower(strings.ReplaceAll(s.Status, "_", " ")), Detail: s.Reason,
				Fix: "The next deploy through this stack will fail until it is fixed. Read why (: stacks); an update rollback that failed can often be continued from the CloudFormation console, skipping the resource that failed."})
		}
	}

	for _, s := range in.Services {
		seen := map[string]bool{}
		for _, r := range s.Secrets {
			if in.Account == "" || r.Account == "" || r.Account == in.Account || seen[r.Account] {
				continue
			}
			seen[r.Account] = true
			add(Risk{Level: Medium, Kind: "service", What: s.Name, Services: []string{s.Name},
				Text:   "secret from another account",
				Detail: "Reads " + r.ShortName() + " from account " + r.Account + ".",
				Fix:    "A service should read secrets from its own account. If this is staging reading production's secret, give staging its own secret and point the setting at it (d on the Service screen compares settings)."})
		}
	}

	for image, sc := range in.Scans {
		users := imageUsers(image, in.Services)
		switch {
		case sc.Critical > 0:
			add(Risk{Level: High, Kind: "image", What: imageName(image), Services: users, Text: shortScan(sc), Detail: scanText(sc) + ".",
				Fix: "Rebuild the image on a newer base image and update its packages, then deploy it. Run the scan again to check."})
		case sc.High > 0:
			add(Risk{Level: Medium, Kind: "image", What: imageName(image), Services: users, Text: shortScan(sc), Detail: scanText(sc) + ".",
				Fix: "Rebuild the image on a newer base image and update its packages, then deploy it. Run the scan again to check."})
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Level != b.Level {
			return a.Level < b.Level
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.What+a.Text < b.What+b.Text
	})
	return out
}

// scanText is a scan's findings in words: "image scan: 2 critical, 5 high".
func scanText(sc Scan) string {
	var parts []string
	for _, p := range []struct {
		n    int
		word string
	}{{sc.Critical, "critical"}, {sc.High, "high"}, {sc.Medium, "medium"}} {
		if p.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", p.n, p.word))
		}
	}
	return "Image scan found " + strings.Join(parts, ", ")
}

// shortScan is a scan's worst findings, for a column: "2 critical, 11 high".
func shortScan(sc Scan) string {
	if sc.Critical > 0 {
		return fmt.Sprintf("%d critical, %d high", sc.Critical, sc.High)
	}
	return fmt.Sprintf("%d high", sc.High)
}

// imageName is an image without its registry: "ledger-api:abc1234".
func imageName(image string) string {
	if i := strings.LastIndex(image, "/"); i >= 0 {
		return image[i+1:]
	}
	return image
}

// dbUsers is the names of the services that use d: by their settings,
// its secret, or their stacks.
func dbUsers(d inventory.Database, services []inventory.Service, w inventory.Wiring) []string {
	var out []string
	for _, l := range w.Users(d, services) {
		out = append(out, l.Service.Name)
	}
	return out
}

// imageUsers is the names of the services that run image.
func imageUsers(image string, services []inventory.Service) []string {
	var out []string
	for _, s := range services {
		if s.Image == image {
			out = append(out, s.Name)
		}
	}
	return out
}

// ECRImage splits an image in an ECR registry into its account, region,
// repository, and tag or digest. ok is false for any other image.
// "123456789012.dkr.ecr.eu-west-1.amazonaws.com/ledger-api:abc1234" gives
// account 123456789012, region eu-west-1, repo ledger-api, tag abc1234.
func ECRImage(image string) (account, region, repo, tag, digest string, ok bool) {
	host, path, found := strings.Cut(image, "/")
	if !found {
		return "", "", "", "", "", false
	}
	parts := strings.Split(host, ".")
	if len(parts) < 6 || parts[1] != "dkr" || parts[2] != "ecr" {
		return "", "", "", "", "", false
	}
	account, region = parts[0], parts[3]
	if r, d, ok := strings.Cut(path, "@"); ok {
		return account, region, r, "", d, true
	}
	repo, tag = path, "latest"
	if i := strings.LastIndex(path, ":"); i >= 0 {
		repo, tag = path[:i], path[i+1:]
	}
	return account, region, repo, tag, "", true
}
