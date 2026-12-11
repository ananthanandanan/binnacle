package groups

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// FileName is the config file's name.
const FileName = ".binnacle.yaml"

// Config is the optional .binnacle.yaml. Every part may be left out. See
// docs/config.md for examples.
type Config struct {
	// Environments name environments in your own words, in the order to
	// show them. Production ones show red.
	Environments []EnvRule `yaml:"environments"`
	// Products name products, and other words that mean the same product.
	Products []Rule `yaml:"products"`
	// Parts name parts, like web, and other words for them.
	Parts []Rule `yaml:"parts"`
	// Tags are more tag keys to read, before the usual ones.
	Tags TagKeys `yaml:"tags"`
	// Unmarked is the environment of a thing whose config, tags, name, and
	// profile say none, like "production" when only staging names say so.
	Unmarked string `yaml:"unmarked"`
	// Guess, when false, turns off the guess that a plain name is
	// production when the same product is also in staging or dev. Left
	// out, it is on.
	Guess *bool `yaml:"guess"`
	// Buckets, when false, stops Binnacle listing S3 buckets, a call S3
	// bills. Buckets then come only from a product's stacks. Left out, it
	// lists them.
	Buckets *bool `yaml:"buckets"`

	// Path is where the config was read from; "" when there is none.
	Path string `yaml:"-"`
}

// Guessing reports whether the guess is on: it is unless the file says
// guess: false.
func (c Config) Guessing() bool { return c.Guess == nil || *c.Guess }

// ListsBuckets reports whether Binnacle lists S3 buckets: it does unless
// the file says buckets: false.
func (c Config) ListsBuckets() bool { return c.Buckets == nil || *c.Buckets }

// EnvRule is one environment.
type EnvRule struct {
	Name       string   `yaml:"name"`
	Production bool     `yaml:"production"`
	Words      []string `yaml:"words"`    // words in names that mean it
	Profiles   []string `yaml:"profiles"` // profiles that are wholly in it
}

// Rule is one product or part, and the words that mean it.
type Rule struct {
	Name  string   `yaml:"name"`
	Words []string `yaml:"words"`
}

// TagKeys are more tag keys to read for each thing.
type TagKeys struct {
	Environment []string `yaml:"environment"`
	Product     []string `yaml:"product"`
	Part        []string `yaml:"part"`
}

// Find looks for the config file: the path given, else .binnacle.yaml in
// the current folder, else in the home folder. No file is fine: it gives
// an empty Config.
func Find(path string) (Config, error) {
	if path != "" {
		return Load(path)
	}
	var dirs []string
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, home)
	}
	for _, d := range dirs {
		p := filepath.Join(d, FileName)
		cfg, err := Load(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		return cfg, err
	}
	return Config{}, nil
}

// Load reads a config file. A key it does not know is an error, so a typo
// is not silently ignored.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	cfg, err := Parse(data)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	cfg.Path = path
	return cfg, nil
}

// Parse reads a config from YAML and checks it.
func Parse(data []byte) (Config, error) {
	var cfg Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	// An empty file is fine: io.EOF.
	if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, plainYAML(err)
	}
	return cfg, cfg.check()
}

// check finds mistakes that YAML itself allows.
func (c Config) check() error {
	if u := strings.ToLower(strings.TrimSpace(c.Unmarked)); u != "" {
		if _, ok := c.envForWord(u); !ok {
			if _, ok := envWords[u]; !ok {
				return fmt.Errorf("unmarked: %q is not an environment: use one listed under environments, or a usual word like production, staging, or dev", c.Unmarked)
			}
		}
	}
	seen := map[string]bool{}
	for i, e := range c.Environments {
		if strings.TrimSpace(e.Name) == "" {
			return fmt.Errorf("environments: entry %d has no name", i+1)
		}
		if seen[strings.ToLower(e.Name)] {
			return fmt.Errorf("environments: %q is listed twice", e.Name)
		}
		seen[strings.ToLower(e.Name)] = true
	}
	for _, list := range []struct {
		what  string
		rules []Rule
	}{{"products", c.Products}, {"parts", c.Parts}} {
		for i, r := range list.rules {
			if strings.TrimSpace(r.Name) == "" {
				return fmt.Errorf("%s: entry %d has no name", list.what, i+1)
			}
		}
	}
	return nil
}

// env turns a rule into an Env.
func (r EnvRule) env() Env {
	kind := KindOther
	if r.Production {
		kind = KindProd
	} else if w, ok := envWords[strings.ToLower(r.Name)]; ok {
		// A known word keeps its kind: one named "prod" is production
		// even when not marked.
		kind = w.kind
	}
	return Env{Name: strings.ToLower(r.Name), Kind: kind}
}

// envForWord is the environment a word names in the config.
func (c Config) envForWord(w string) (Env, bool) {
	for _, r := range c.Environments {
		if strings.EqualFold(r.Name, w) {
			return r.env(), true
		}
		for _, rw := range r.Words {
			if strings.EqualFold(rw, w) {
				return r.env(), true
			}
		}
	}
	return Env{}, false
}

// envForName is the environment a name's words name in the config.
func (c Config) envForName(words []string) (Env, bool) {
	for _, w := range words {
		if e, ok := c.envForWord(w); ok {
			return e, true
		}
	}
	return Env{}, false
}

// envForProfile is the environment the config gives a whole profile.
func (c Config) envForProfile(profile string) (Env, bool) {
	for _, r := range c.Environments {
		for _, p := range r.Profiles {
			if p == profile {
				return r.env(), true
			}
		}
	}
	return Env{}, false
}

// productForName is the config product whose name or words are in the
// name's words, and the words that matched.
func (c Config) productForName(words []string) (string, []string, bool) {
	for _, r := range c.Products {
		for _, w := range append([]string{r.Name}, r.Words...) {
			run := Words(w)
			if indexRun(words, run) >= 0 {
				return strings.ToLower(r.Name), run, true
			}
		}
	}
	return "", nil, false
}

// partForWord is the config part a word means.
func (c Config) partForWord(w string) (string, bool) {
	for _, r := range c.Parts {
		if strings.EqualFold(r.Name, w) {
			return strings.ToLower(r.Name), true
		}
		for _, rw := range r.Words {
			if strings.EqualFold(rw, w) {
				return strings.ToLower(r.Name), true
			}
		}
	}
	return "", false
}

// partFor is the part a tag value means: the config's name for it, or the
// value itself.
func (c Config) partFor(v string) string {
	if p, ok := c.partForWord(v); ok {
		return p
	}
	return v
}

// unknownField matches yaml's "field X not found in type T".
var unknownField = regexp.MustCompile(`field (\S+) not found in type \S+`)

// notBool is yaml's message for a word where true or false belongs.
var notBool = regexp.MustCompile("cannot unmarshal !!\\w+ `([^`]*)` into bool")

// plainYAML says a yaml error in plain words: "line 2: unknown key "nme"".
func plainYAML(err error) error {
	var te *yaml.TypeError
	if !errors.As(err, &te) {
		return err
	}
	lines := make([]string, len(te.Errors))
	for i, e := range te.Errors {
		e = unknownField.ReplaceAllString(e, `unknown key "$1" (see docs/config.md for the keys)`)
		lines[i] = notBool.ReplaceAllString(e, `"$1" should be true or false`)
	}
	return errors.New(strings.Join(lines, "\n"))
}
