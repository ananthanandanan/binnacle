// Package awsprofile lists the AWS profiles in the shared config files
// (~/.aws/config and ~/.aws/credentials).
//
// It reads only what Binnacle shows: profile names, regions, and which kind
// of login each profile uses. Secret values in the credentials file are
// skipped as the file is read and never kept in memory.
package awsprofile

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Kind says how a profile logs in.
type Kind string

const (
	KindSSO     Kind = "SSO"     // IAM Identity Center (sso_session or sso_start_url)
	KindRole    Kind = "role"    // assumes a role (role_arn)
	KindKeys    Kind = "keys"    // long-term access keys
	KindProcess Kind = "process" // credential_process
	KindNone    Kind = ""        // no login settings found
)

// Profile is one AWS profile.
type Profile struct {
	Name   string
	Region string // empty if the profile sets none
	Kind   Kind
}

// Keys whose values we keep. For every other key we keep only the fact that
// it is set. This is how secret values stay out of memory.
var keepValue = map[string]bool{
	"region": true,
}

// section is one [section] of a file: key name -> value. A value is empty
// unless its key is in keepValue.
type section map[string]string

// Paths returns the config and credentials file paths, honoring
// AWS_CONFIG_FILE and AWS_SHARED_CREDENTIALS_FILE like the AWS CLI does.
func Paths() (configPath, credentialsPath string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	configPath = expandHome(os.Getenv("AWS_CONFIG_FILE"), home)
	if configPath == "" {
		configPath = filepath.Join(home, ".aws", "config")
	}
	credentialsPath = expandHome(os.Getenv("AWS_SHARED_CREDENTIALS_FILE"), home)
	if credentialsPath == "" {
		credentialsPath = filepath.Join(home, ".aws", "credentials")
	}
	return configPath, credentialsPath, nil
}

// Load lists the profiles from the default file paths. AWS_REGION, or else
// AWS_DEFAULT_REGION, wins over every profile's own region, as it does in
// the AWS SDK and CLI, so the region shown is the one AWS is asked.
func Load() ([]Profile, error) {
	configPath, credentialsPath, err := Paths()
	if err != nil {
		return nil, err
	}
	profiles, err := LoadFiles(configPath, credentialsPath)
	if r := EnvRegion(); r != "" {
		for i := range profiles {
			profiles[i].Region = r
		}
	}
	return profiles, err
}

// EnvRegion is the region set by AWS_REGION, or else AWS_DEFAULT_REGION,
// or "" when neither is.
func EnvRegion() string {
	for _, v := range []string{"AWS_REGION", "AWS_DEFAULT_REGION"} {
		if r := strings.TrimSpace(os.Getenv(v)); r != "" {
			return r
		}
	}
	return ""
}

// LoadFiles lists the profiles in the given files. A missing file counts as
// empty. Profiles come back sorted by name, with "default" first.
func LoadFiles(configPath, credentialsPath string) ([]Profile, error) {
	config, err := readFile(configPath)
	if err != nil {
		return nil, err
	}
	credentials, err := readFile(credentialsPath)
	if err != nil {
		return nil, err
	}

	// Merge both files into one set of keys per profile name.
	merged := map[string]section{}
	add := func(name string, s section) {
		if merged[name] == nil {
			merged[name] = section{}
		}
		for k, v := range s {
			merged[name][k] = v
		}
	}
	// The config file names profiles "[profile NAME]", except "[default]".
	// Other sections there ("[sso-session X]", "[services X]") are not profiles.
	for header, s := range config {
		if header == "default" {
			add("default", s)
		} else if name, ok := strings.CutPrefix(header, "profile "); ok {
			add(strings.TrimSpace(name), s)
		}
	}
	// The credentials file names profiles "[NAME]".
	for header, s := range credentials {
		add(header, s)
	}

	profiles := make([]Profile, 0, len(merged))
	for name, s := range merged {
		profiles = append(profiles, Profile{Name: name, Region: s["region"], Kind: kindOf(s)})
	}
	sort.Slice(profiles, func(i, j int) bool {
		a, b := profiles[i].Name, profiles[j].Name
		if a == "default" || b == "default" {
			return a == "default" && b != "default"
		}
		return a < b
	})
	return profiles, nil
}

// kindOf picks the login kind, in the order the AWS SDK checks them.
func kindOf(s section) Kind {
	has := func(k string) bool { _, ok := s[k]; return ok }
	switch {
	case has("role_arn"):
		return KindRole
	case has("sso_session"), has("sso_start_url"):
		return KindSSO
	case has("credential_process"):
		return KindProcess
	case has("aws_access_key_id"):
		return KindKeys
	}
	return KindNone
}

// readFile parses one file. A missing file gives an empty result.
func readFile(path string) (map[string]section, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]section{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parse(f)
}

// parse reads the INI format the AWS files use. Values are dropped unless
// their key is in keepValue.
func parse(r io.Reader) (map[string]section, error) {
	sections := map[string]section{}
	var current section // nil until the first [section]

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()

		// Indented lines are nested settings (for example under "s3 =").
		// Binnacle needs none of them.
		if line != "" && (line[0] == ' ' || line[0] == '\t') {
			continue
		}
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}

		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			header := strings.TrimSpace(line[1 : len(line)-1])
			if sections[header] == nil {
				sections[header] = section{}
			}
			current = sections[header]
			continue
		}

		if current == nil {
			continue // a key before any section; the AWS CLI ignores it too
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		if keepValue[key] {
			current[key] = strings.TrimSpace(value)
		} else {
			current[key] = ""
		}
	}
	return sections, scanner.Err()
}

// expandHome turns a leading "~/" into the home folder.
func expandHome(path, home string) string {
	if path == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return filepath.Join(home, rest)
	}
	return path
}
