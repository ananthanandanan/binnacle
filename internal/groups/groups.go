// Package groups sorts what an AWS profile holds into products,
// environments, and parts: "storefront-staging-api" is part api of product
// storefront, in staging.
//
// For each thing it uses the first answer it finds:
//
//  1. the config file (.binnacle.yaml), when a rule there matches
//  2. AWS tags, like Environment, Application, and Component
//  3. the words of the name
//  4. the words of what holds it, like the ECS cluster, for the environment
//  5. the words of the profile name, for the environment only
//
// One rule comes before all of them: if any of these says production, the
// environment is production. A production service shown as staging is the
// one mistake this must never make.
//
// When none of them gives an environment, two defaults follow, in order:
//
//  6. the config file's "unmarked" environment
//  7. a guess: production, when another thing of the same product is in
//     staging or dev. Many teams add -staging to staging names and leave
//     production's plain, and guessing production is the safe mistake.
//     "guess: false" in the config file turns it off, for teams whose plain
//     names are not production.
//
// It only reads names and tags. Nothing in it is about one company's setup.
package groups

import (
	"slices"
	"strings"
)

// Kind is how careful to be with an environment, least first.
type Kind int

const (
	KindUnknown Kind = iota // no environment word found
	KindDev                 // dev, test, sandbox: green
	KindStaging             // staging, uat, preprod: amber
	KindProd                // production: red
	KindOther               // named in the config file, not production: blue
)

// Env is an environment, like staging.
type Env struct {
	Name string // like "staging"; "" when unknown
	Kind Kind
}

// Prod reports whether e is production.
func (e Env) Prod() bool { return e.Kind == KindProd }

// Label is the environment for a badge, like "STAGING", or "" when unknown.
func (e Env) Label() string { return strings.ToUpper(e.Name) }

// word is one environment word: the name it stands for, its kind, and its
// order (dev first).
type word struct {
	name string
	kind Kind
	rank int
}

// envWords are the environment words used everywhere. They are AWS's and
// the industry's common ones, not anyone's setup. "preprod" is not
// production.
var envWords = map[string]word{
	"dev": {"dev", KindDev, 1}, "development": {"dev", KindDev, 1}, "develop": {"dev", KindDev, 1},
	"sandbox": {"sandbox", KindDev, 1}, "sbx": {"sandbox", KindDev, 1},
	"test": {"test", KindDev, 2}, "testing": {"test", KindDev, 2}, "qa": {"qa", KindDev, 3},
	"uat":   {"uat", KindStaging, 4},
	"stage": {"staging", KindStaging, 5}, "staging": {"staging", KindStaging, 5}, "stg": {"staging", KindStaging, 5},
	"preprod": {"preprod", KindStaging, 6},
	"prod":    {"production", KindProd, 7}, "production": {"production", KindProd, 7}, "prd": {"production", KindProd, 7},
}

// partWords are common words for the part of a product a service is.
var partWords = []string{
	"api", "web", "worker", "workers", "frontend", "backend", "server", "site", "ui", "app",
	"admin", "jobs", "job", "cron", "scheduler", "queue", "consumer", "gateway", "auth", "proxy", "db", "database",
}

// tagKeys are the tag keys read for each thing, case ignored. AWS's
// tagging guide uses Environment and Application; the others are common.
var (
	envTags     = []string{"environment", "env", "stage"}
	productTags = []string{"application", "app", "project", "product"}
	partTags    = []string{"component", "role", "tier"}
)

// Place is where one thing goes, and why.
type Place struct {
	Product string // "" when no product could be found
	Env     Env
	Part    string // like api; "" when the name has no part word
	// EnvFrom, ProductFrom, and PartFrom say where each answer came from:
	// "config", "tag Environment", "name", "profile", or "".
	EnvFrom, ProductFrom, PartFrom string
}

// Sorter places things using a config file (which may be empty) and the
// profile they were read with.
type Sorter struct {
	cfg     Config
	profile string
	// twins are, by product, a thing of that product in a non-production
	// environment: the reason to guess that a plain name is production.
	twins map[string]twin
}

// twin is a thing found in a non-production environment.
type twin struct {
	name string
	env  Env
}

// StageTag is the tag an Amplify branch carries when its Stage is set to
// PRODUCTION (see inventory). It is weaker than a real tag or the name.
const StageTag = "binnacle:amplify-stage"

// Item is one thing the profile holds.
type Item struct {
	Name string
	Tags map[string]string
	// In is what holds it, like an ECS service's cluster. Its environment
	// words count after the name's.
	In string
}

// With is s knowing the profile's other things, so a plain name can be
// guessed to be production when the same product is also in staging.
func (s Sorter) With(items ...Item) Sorter {
	twins := make(map[string]twin, len(s.twins))
	for k, v := range s.twins {
		twins[k] = v
	}
	for _, it := range items {
		p := s.place(it)
		if p.Product == "" || p.Env.Name == "" || p.Env.Prod() {
			continue
		}
		if _, ok := twins[p.Product]; !ok {
			twins[p.Product] = twin{it.Name, p.Env}
		}
	}
	s.twins = twins
	return s
}

// New makes a Sorter for things read with profile.
func New(cfg Config, profile string) Sorter { return Sorter{cfg: cfg, profile: profile} }

// Words splits a name into lowercase words at - _ . / : and spaces.
// "pre" then "prod" is one word, preprod, so pre-prod is not production.
func Words(name string) []string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return r == '-' || r == '_' || r == '.' || r == '/' || r == ' ' || r == ':'
	})
	for i := 0; i+1 < len(words); i++ {
		if words[i] == "pre" && (words[i+1] == "prod" || words[i+1] == "production") {
			words = slices.Delete(words, i+1, i+2)
			words[i] = "preprod"
		}
	}
	return words
}

// Place says where a thing with this name and these tags goes.
func (s Sorter) Place(name string, tags map[string]string) Place {
	return s.PlaceItem(Item{Name: name, Tags: tags})
}

// PlaceItem says where it goes.
func (s Sorter) PlaceItem(it Item) Place {
	p := s.place(it)
	if p.Env.Name != "" {
		return p
	}
	if s.cfg.Unmarked != "" {
		if e, ok := s.envWord(strings.ToLower(s.cfg.Unmarked)); ok {
			p.Env, p.EnvFrom = e, "config unmarked"
			return p
		}
	}
	if e, from, ok := s.GuessFor(p.Product); ok {
		p.Env, p.EnvFrom = e, from
	}
	return p
}

// GuessFor is the guess for a thing of product that says no environment:
// production, when another thing of the product is in staging or dev.
func (s Sorter) GuessFor(product string) (Env, string, bool) {
	t, ok := s.twins[product]
	if !ok || product == "" || !s.cfg.Guessing() {
		return Env{}, "", false
	}
	e := Env{Name: "production", Kind: KindProd}
	if ce, ok := s.envWord("production"); ok {
		e = ce // the config's own name for it, like live
	}
	return e, "guess (" + t.name + " is " + t.env.Name + ")", true
}

// Bare is a name without its environment words: storefront-staging-api
// is storefront-api.
func (s Sorter) Bare(name string) string {
	var out []string
	for _, w := range Words(name) {
		if _, ok := s.envWord(w); !ok {
			out = append(out, w)
		}
	}
	if len(out) == 0 {
		return name
	}
	return strings.Join(out, "-")
}

// Mentions reports whether a name has the product's words in it, in
// order: storefront-ecs-service mentions storefront.
func Mentions(name, product string) bool {
	return product != "" && indexRun(Words(name), Words(product)) >= 0
}

// Guessed reports whether p's environment is a guess.
func (p Place) Guessed() bool { return strings.HasPrefix(p.EnvFrom, "guess") }

// place is PlaceItem without the defaults.
func (s Sorter) place(it Item) Place {
	name, tags := it.Name, it.Tags
	var p Place
	words := Words(name)
	// The words left once environment words are taken out.
	rest := make([]string, 0, len(words))
	for _, w := range words {
		if _, ok := s.envWord(w); !ok {
			rest = append(rest, w)
		}
	}

	// Environment: config, tags, name, then profile. Production from any
	// of them wins.
	var found []struct {
		env  Env
		from string
	}
	if e, ok := s.cfg.envForName(words); ok {
		found = append(found, struct {
			env  Env
			from string
		}{e, "config"})
	}
	if key, v, ok := tag(tags, envTags, s.cfg.Tags.Environment); ok {
		found = append(found, struct {
			env  Env
			from string
		}{s.envForValue(v), "tag " + key})
	}
	// Every environment word of the name counts, so a production word
	// is never missed behind another one.
	for _, w := range words {
		if e, ok := s.envWord(w); ok {
			found = append(found, struct {
				env  Env
				from string
			}{e, "name"})
		}
	}
	for _, w := range Words(it.In) {
		if e, ok := s.envWord(w); ok {
			found = append(found, struct {
				env  Env
				from string
			}{e, "cluster"})
		}
	}
	// An Amplify branch's Stage counts only when nothing above gives an
	// environment: Amplify sets PRODUCTION on every app's production
	// branch, so on an app named like storefront-staging it is a default,
	// not a statement.
	if len(found) == 0 && strings.EqualFold(tags[StageTag], "production") {
		found = append(found, struct {
			env  Env
			from string
		}{s.envForValue("production"), "amplify stage"})
	}
	if e, ok := s.ProfileEnv(); ok {
		found = append(found, struct {
			env  Env
			from string
		}{e, "profile"})
	}
	for _, f := range found {
		if f.env.Name != "" {
			p.Env, p.EnvFrom = f.env, f.from
			break
		}
	}
	for _, f := range found {
		if f.env.Prod() && !p.Env.Prod() {
			p.Env, p.EnvFrom = f.env, f.from+" (says production)"
			break
		}
	}

	// Product: config, tag, then the name without its environment and
	// part words.
	if name, used, ok := s.cfg.productForName(rest); ok {
		p.Product, p.ProductFrom = name, "config"
		rest = without(rest, used)
	} else if key, v, ok := tag(tags, productTags, s.cfg.Tags.Product); ok {
		p.Product, p.ProductFrom = strings.ToLower(v), "tag "+key
		rest = without(rest, Words(v))
	}

	// Part: config, tag, then the last part word of the name.
	if key, v, ok := tag(tags, partTags, s.cfg.Tags.Part); ok {
		p.Part, p.PartFrom = s.cfg.partFor(strings.ToLower(v)), "tag "+key
	} else {
		for i := len(rest) - 1; i >= 0; i-- {
			if part, ok := s.partWord(rest[i]); ok && (p.Product != "" || len(rest) > 1) {
				p.Part, p.PartFrom = part, "name"
				if part != rest[i] {
					p.PartFrom = "config"
				}
				rest = slices.Delete(slices.Clone(rest), i, i+1)
				break
			}
		}
	}
	if p.Product == "" && len(rest) > 0 {
		p.Product, p.ProductFrom = strings.Join(rest, "-"), "name"
	}
	return p
}

// ProfileEnv is the environment the profile's name says, or the config
// gives it. It is what every thing in the profile is in, unless its own
// name or tags say otherwise.
func (s Sorter) ProfileEnv() (Env, bool) {
	if e, ok := s.cfg.envForProfile(s.profile); ok {
		return e, true
	}
	for _, w := range Words(s.profile) {
		if e, ok := s.envWord(w); ok {
			return e, true
		}
	}
	return Env{}, false
}

// envWord is the environment a word names, from the config file first.
func (s Sorter) envWord(w string) (Env, bool) {
	if e, ok := s.cfg.envForWord(w); ok {
		return e, true
	}
	if ew, ok := envWords[w]; ok {
		return Env{Name: ew.name, Kind: ew.kind}, true
	}
	return Env{}, false
}

// envForValue is the environment a tag value names. A value no list
// knows is kept as it is, with an unknown kind.
func (s Sorter) envForValue(v string) Env {
	for _, w := range append([]string{strings.ToLower(v)}, Words(v)...) {
		if e, ok := s.envWord(w); ok {
			return e
		}
	}
	return Env{Name: strings.ToLower(v), Kind: KindUnknown}
}

// partWord is the part a word names: from the config file, or one of the
// common part words.
func (s Sorter) partWord(w string) (string, bool) {
	if p, ok := s.cfg.partForWord(w); ok {
		return p, true
	}
	if slices.Contains(partWords, w) {
		return w, true
	}
	return "", false
}

// Rank orders environments: the config file's order, then dev before
// staging before production, then by name. Unknown comes last.
func (s Sorter) Rank(e Env) int {
	for i, ce := range s.cfg.Environments {
		if strings.EqualFold(ce.Name, e.Name) {
			return i
		}
	}
	base := len(s.cfg.Environments)
	if e.Name == "" {
		return base + 100
	}
	for _, w := range envWords {
		if w.name == e.Name {
			return base + w.rank
		}
	}
	return base + 50
}

// tag finds the first of keys (then extra) in tags, case ignored, and
// returns the key as written and its value.
func tag(tags map[string]string, keys, extra []string) (key, value string, ok bool) {
	for _, want := range append(slices.Clone(extra), keys...) {
		for k, v := range tags {
			if strings.EqualFold(k, want) && strings.TrimSpace(v) != "" {
				return k, strings.TrimSpace(v), true
			}
		}
	}
	return "", "", false
}

// without is words with the first run of drop taken out.
func without(words, drop []string) []string {
	if i := indexRun(words, drop); i >= 0 {
		return append(slices.Clone(words[:i]), words[i+len(drop):]...)
	}
	return words
}

// indexRun is where run starts in words, or -1.
func indexRun(words, run []string) int {
	if len(run) == 0 {
		return -1
	}
	for i := 0; i+len(run) <= len(words); i++ {
		if slices.Equal(words[i:i+len(run)], run) {
			return i
		}
	}
	return -1
}
