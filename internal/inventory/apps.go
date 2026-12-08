package inventory

import (
	"slices"
	"strings"
)

// envRank orders environment words from first to last: dev before staging
// before prod.
var envRank = map[string]int{
	"dev": 1, "development": 1, "test": 2, "testing": 2, "qa": 3, "uat": 4,
	"stage": 5, "staging": 5, "stg": 5, "preprod": 6, "prod": 7, "production": 7, "prd": 7,
	"sandbox": 8, "sbx": 8,
}

// AppName splits a service name into the app and the environment words in
// it: "helpdesk-staging" is app "helpdesk", env "staging". The same app
// is often named after its environment, so this finds it in each one.
func AppName(name string) (app, env string) {
	parts := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return r == '-' || r == '_' || r == '.' })
	var a, e []string
	for _, p := range parts {
		if _, ok := envRank[p]; ok {
			e = append(e, p)
		} else {
			a = append(a, p)
		}
	}
	return strings.Join(a, "-"), strings.Join(e, "-")
}

// IsProduction reports whether a name, like a profile name, says
// production: it has the word prod, production, or prd ("acme-prod" does,
// "acme-preprod" does not).
func IsProduction(name string) bool {
	_, env := AppName(name)
	for _, e := range strings.Split(env, "-") {
		if envRank[e] == envRank["prod"] {
			return true
		}
	}
	return false
}

// SameApp reports whether two service names are the same app: the same
// name, or the same name once environment words are left out.
func SameApp(a, b string) bool {
	if strings.EqualFold(a, b) {
		return true
	}
	appA, _ := AppName(a)
	appB, _ := AppName(b)
	return appA != "" && appA == appB
}

// Rank orders services of one app by environment, dev first. Names with no
// environment word sort as 0, before dev.
func Rank(name string) int {
	_, env := AppName(name)
	r := 0
	for _, e := range strings.Split(env, "-") {
		r = max(r, envRank[e])
	}
	return r
}

// FindApp is the services in snap that are the same app as name, dev first.
func FindApp(snap Snapshot, name string) []Service {
	var out []Service
	for _, s := range snap.Services {
		if SameApp(s.Name, name) {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b Service) int { return Rank(a.Name) - Rank(b.Name) })
	return out
}
