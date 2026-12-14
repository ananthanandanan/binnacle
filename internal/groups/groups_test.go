package groups

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// placed is a Place in one line, for tables.
func placed(p Place) string {
	return p.Product + "|" + p.Env.Name + "|" + p.Part + " (" + p.ProductFrom + "/" + p.EnvFrom + "/" + p.PartFrom + ")"
}

func TestPlaceByName(t *testing.T) {
	s := New(Config{}, "acme-main")
	for name, want := range map[string]string{
		"storefront-staging-api":  "storefront|staging|api (name/name/name)",
		"storefront-api-prod":     "storefront|production|api (name/name/name)",
		"staging-storefront-web":  "storefront|staging|web (name/name/name)",
		"helpdesk_production_web": "helpdesk|production|web (name/name/name)",
		"customer-portal-staging": "customer-portal|staging| (name/name/)",
		"ledger-preprod-api":      "ledger|preprod|api (name/name/name)",
		"ledger-pre-prod-api":     "ledger|preprod|api (name/name/name)",
		"reports":                 "reports|| (name//)",
		"api":                     "api|| (name//)",
		"product-catalog-dev":     "product-catalog|dev| (name/name/)",
	} {
		if got := placed(s.Place(name, nil)); got != want {
			t.Errorf("%s: got %s, want %s", name, got, want)
		}
	}
}

func TestPlaceByTagsAndProfile(t *testing.T) {
	s := New(Config{}, "acme-main")
	tags := map[string]string{"Environment": "Production", "Application": "Ledger", "Component": "worker"}
	if got := placed(s.Place("ledger-jobs-7f3a", tags)); got != "ledger|production|worker (tag Application/tag Environment/tag Component)" {
		t.Errorf("tags: %s", got)
	}
	// A tag value no list knows is kept, with an unknown kind.
	p := s.Place("x", map[string]string{"env": "blue"})
	if p.Env.Name != "blue" || p.Env.Kind != KindUnknown {
		t.Errorf("unknown tag value: %+v", p.Env)
	}
	// A profile named for one environment puts everything in it.
	p = New(Config{}, "acme-staging").Place("storefront-api", nil)
	if p.Env.Name != "staging" || p.EnvFrom != "profile" {
		t.Errorf("profile env: %s", placed(p))
	}
}

func TestProductionAlwaysWins(t *testing.T) {
	// The name says staging, but the tag says production: production.
	p := New(Config{}, "acme-main").Place("storefront-staging-api", map[string]string{"Environment": "prod"})
	if !p.Env.Prod() || p.EnvFrom != "tag Environment" {
		t.Errorf("a production tag must win: %s", placed(p))
	}
	// The name says staging first, then production: production.
	p = New(Config{}, "x").Place("storefront-staging-prod-api", nil)
	if !p.Env.Prod() || p.EnvFrom != "name (says production)" {
		t.Errorf("a second, production word must win: %s", placed(p))
	}
	// The profile is production, the name says staging: production.
	p = New(Config{}, "acme-prod").Place("storefront-staging-api", nil)
	if !p.Env.Prod() {
		t.Errorf("a production profile must win: %s", placed(p))
	}
	// The config says staging, the name says prod: production.
	cfg := Config{Environments: []EnvRule{{Name: "staging", Words: []string{"blue"}}}}
	p = New(cfg, "x").Place("shop-blue-prod", nil)
	if !p.Env.Prod() {
		t.Errorf("a production word must win over config: %s", placed(p))
	}
}

func TestConfig(t *testing.T) {
	cfg, err := Parse([]byte(`
environments:
  - name: live
    production: true
    words: [live, main]
  - name: preview
    words: [pr, preview]
  - name: sandbox
    profiles: [acme-play]
products:
  - name: storefront
    words: [shop, store-front]
parts:
  - name: web
    words: [frontend, site]
  - name: api
    words: [backend]
tags:
  environment: [Stage-Name]
`))
	if err != nil {
		t.Fatal(err)
	}
	s := New(cfg, "acme-x")
	for name, want := range map[string]string{
		"shop-live-frontend":  "storefront|live|web (config/config/config)",
		"store-front-backend": "storefront||api (config//config)",
		"shop-pr-123-site":    "storefront|preview|web (config/config/config)",
	} {
		if got := placed(s.Place(name, nil)); got != want {
			t.Errorf("%s: got %s, want %s", name, got, want)
		}
	}
	// A profile whose name has a config word ("main" means live) is in
	// that environment, and live is production.
	if e := New(cfg, "acme-main").Place("x", nil).Env; !e.Prod() || e.Label() != "LIVE" {
		t.Errorf("live is production: %+v", e)
	}
	if e := s.Place("shop-preview", nil).Env; e.Kind != KindOther {
		t.Errorf("a named environment that is not production is other: %+v", e)
	}
	if e := New(cfg, "acme-play").Place("anything", nil).Env; e.Name != "sandbox" || e.Kind != KindDev {
		t.Errorf("a profile listed in the config: %+v", e)
	}
	if p := New(cfg, "y").Place("z", map[string]string{"stage-name": "live"}); !p.Env.Prod() || p.EnvFrom != "tag stage-name" {
		t.Errorf("an extra tag key: %s", placed(p))
	}
	// Order: the config's first, then the usual.
	if !(s.Rank(Env{Name: "live"}) < s.Rank(Env{Name: "preview"}) && s.Rank(Env{Name: "preview"}) < s.Rank(Env{Name: "dev"}) &&
		s.Rank(Env{Name: "dev"}) < s.Rank(Env{Name: "production"}) && s.Rank(Env{Name: "production"}) < s.Rank(Env{})) {
		t.Error("environments are in the wrong order")
	}
}

func TestConfigMistakes(t *testing.T) {
	for _, bad := range []string{
		"environment:\n  - name: live\n",            // a typo in a key
		"environments:\n  - production: true\n",     // no name
		"environments:\n  - name: a\n  - name: A\n", // twice
		"products:\n  - words: [x]\n",               // no name
		"environments: [\n",                         // not YAML
	} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("should be an error:\n%s", bad)
		}
	}
	if cfg, err := Parse(nil); err != nil || len(cfg.Environments) != 0 {
		t.Errorf("an empty file is fine: %v", err)
	}
}

func TestUnknownKeyIsPlain(t *testing.T) {
	_, err := Parse([]byte("environments:\n  - nme: x\n"))
	if err == nil || err.Error() != `line 2: unknown key "nme" (see docs/config.md for the keys)` {
		t.Errorf("want a plain message, got %v", err)
	}
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", filepath.Join(dir, "home"))
	if cfg, err := Find(""); err != nil || cfg.Path != "" {
		t.Errorf("no file: %+v %v", cfg, err)
	}
	if err := os.WriteFile(FileName, []byte("environments:\n  - name: live\n    production: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Find("")
	if err != nil || len(cfg.Environments) != 1 || !strings.HasSuffix(cfg.Path, FileName) {
		t.Errorf("file in the current folder: %+v %v", cfg, err)
	}
	if _, err := Find(filepath.Join(dir, "missing.yaml")); err == nil {
		t.Error("a --config path that is missing is an error")
	}
}

func TestGuessFromStagingTwin(t *testing.T) {
	// Staging names say staging; production's are plain.
	s := New(Config{}, "acme-main").With(
		Item{Name: "storefront-staging"}, Item{Name: "storefront"},
		Item{Name: "ledger-api", Tags: map[string]string{"Environment": "staging"}},
		Item{Name: "reports"},
	)
	for name, want := range map[string]string{
		"storefront":       "production guess (storefront-staging is staging)",
		"storefront-web":   "production guess (storefront-staging is staging)", // same product, other part
		"ledger":           "production guess (ledger-api is staging)",
		"storefront-stage": "staging name",
		"reports":          " ", // no twin: no guess
	} {
		p := s.Place(name, nil)
		if got := p.Env.Name + " " + p.EnvFrom; got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	if !s.Place("storefront", nil).Guessed() || s.Place("storefront-staging", nil).Guessed() {
		t.Error("Guessed should mark only the guess")
	}
	// The profile comes before the guess: in a staging profile, plain is staging.
	s = New(Config{}, "acme-staging").With(Item{Name: "storefront-dev"})
	if p := s.Place("storefront", nil); p.Env.Name != "staging" || p.EnvFrom != "profile" {
		t.Errorf("the profile should win over a guess: %+v", p)
	}
	// With adds; it does not change the Sorter it was called on.
	base := New(Config{}, "acme-main")
	_ = base.With(Item{Name: "storefront-staging"})
	if p := base.Place("storefront", nil); p.Env.Name != "" {
		t.Errorf("With should not change its Sorter: %+v", p)
	}
}

func TestUnmarked(t *testing.T) {
	cfg, err := Parse([]byte("unmarked: production\n"))
	if err != nil {
		t.Fatal(err)
	}
	s := New(cfg, "acme-main").With(Item{Name: "storefront-staging"})
	for name, want := range map[string]string{
		"mailer":             "production config unmarked",
		"storefront":         "production config unmarked", // the setting comes before a guess
		"storefront-staging": "staging name",
	} {
		p := s.Place(name, nil)
		if got := p.Env.Name + " " + p.EnvFrom; got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	// A config's own name works, and production's own word in it too.
	cfg, err = Parse([]byte("unmarked: live\nenvironments:\n  - name: live\n    production: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p := New(cfg, "x").Place("reports", nil); p.Env.Name != "live" || !p.Env.Prod() {
		t.Errorf("unmarked live: %+v", p)
	}
	if _, err := Parse([]byte("unmarked: prodd\n")); err == nil || !strings.Contains(err.Error(), `unmarked: "prodd" is not an environment`) {
		t.Errorf("a wrong unmarked should be an error: %v", err)
	}
}

func TestGuessOff(t *testing.T) {
	cfg, err := Parse([]byte("guess: false\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Guessing() {
		t.Fatal("guess: false should turn the guess off")
	}
	s := New(cfg, "acme-main").With(Item{Name: "ledger-web-staging"}, Item{Name: "ledger-web"})
	if p := s.Place("ledger-web", nil); p.Env.Name != "" || p.Guessed() {
		t.Errorf("with the guess off, a plain name has no environment: %+v", p)
	}
	if _, _, ok := s.GuessFor("ledger"); ok {
		t.Error("GuessFor should give nothing with the guess off")
	}
	// Everything else still works: names, tags, and unmarked.
	if p := s.Place("ledger-web-staging", nil); p.Env.Name != "staging" {
		t.Errorf("a staging name is still staging: %+v", p)
	}
	if p := s.Place("ledger-web", map[string]string{"Environment": "production"}); !p.Env.Prod() {
		t.Errorf("a tag still says production: %+v", p)
	}
	cfg, _ = Parse([]byte("guess: false\nunmarked: dev\n"))
	if p := New(cfg, "x").With(Item{Name: "ledger-web-staging"}).Place("ledger-web", nil); p.Env.Name != "dev" {
		t.Errorf("unmarked still applies with the guess off: %+v", p)
	}
	// Left out, or true, it is on.
	for _, text := range []string{"", "guess: true\n"} {
		cfg, _ := Parse([]byte(text))
		if !cfg.Guessing() {
			t.Errorf("%q should leave the guess on", text)
		}
	}
	if _, err := Parse([]byte("guess: maybe\n")); err == nil || !strings.Contains(err.Error(), `"maybe" should be true or false`) {
		t.Errorf("guess takes true or false: %v", err)
	}
}

func TestClusterBareMentions(t *testing.T) {
	s := New(Config{}, "acme-main")
	// The cluster's name counts after the service's own.
	p := s.PlaceItem(Item{Name: "storefront", In: "storefront-production"})
	if p.Env.Name != "production" || p.EnvFrom != "cluster" {
		t.Errorf("the cluster should give production: %+v", p)
	}
	p = s.PlaceItem(Item{Name: "storefront-staging", In: "shared-prod"})
	if !p.Env.Prod() || p.EnvFrom != "cluster (says production)" {
		t.Errorf("a production cluster always wins: %+v", p)
	}
	// It comes before a guess.
	g := s.With(Item{Name: "storefront-dev"})
	if p := g.PlaceItem(Item{Name: "storefront", In: "acme-staging"}); p.Env.Name != "staging" {
		t.Errorf("the cluster should win over a guess: %+v", p)
	}
	for in, want := range map[string]string{
		"storefront-staging-api": "storefront-api", "helpdesk-api-production": "helpdesk-api", "prod": "prod",
	} {
		if got := s.Bare(in); got != want {
			t.Errorf("Bare(%q) = %q, want %q", in, got, want)
		}
	}
	if !Mentions("storefront-ecs-service", "storefront") || Mentions("storefronts", "storefront") ||
		!Mentions("customer-portal-db", "customer-portal") || Mentions("x", "") {
		t.Error("Mentions is wrong")
	}
}

func TestBucketsOff(t *testing.T) {
	if cfg, _ := Parse([]byte("tags:\n  environment: [env]\n")); !cfg.ListsBuckets() {
		t.Error("buckets should be listed when the file says nothing")
	}
	cfg, err := Parse([]byte("buckets: false\n"))
	if err != nil || cfg.ListsBuckets() {
		t.Errorf("buckets: false should stop the bucket list: %v", err)
	}
	if _, err := Parse([]byte("buckets: maybe\n")); err == nil || !strings.Contains(err.Error(), `"maybe" should be true or false`) {
		t.Errorf("a word that is not true or false should say so: %v", err)
	}
}

// Amplify sets Stage PRODUCTION on every app's production branch, so the
// stage counts only when the name, tags, and config say nothing.
func TestAmplifyStageIsWeakerThanTheName(t *testing.T) {
	s := New(Config{}, "acme-dev")
	stage := map[string]string{StageTag: "production"}
	if p := s.Place("storefront-staging-dev", stage); p.Env.Name != "staging" || p.EnvFrom != "name" {
		t.Errorf("a staging name should win over the stage: %s from %q", p.Env.Name, p.EnvFrom)
	}
	if p := s.Place("helpdesk-portal-main", stage); !p.Env.Prod() || p.EnvFrom != "amplify stage" {
		t.Errorf("with nothing else, the stage should say production: %s from %q", p.Env.Name, p.EnvFrom)
	}
	tagged := map[string]string{StageTag: "production", "Environment": "production"}
	if p := s.Place("storefront-staging-dev", tagged); !p.Env.Prod() {
		t.Errorf("a real production tag still wins over the name: %s from %q", p.Env.Name, p.EnvFrom)
	}
}
