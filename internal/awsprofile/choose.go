package awsprofile

import (
	"fmt"
	"strings"
)

// Choose decides which profile to use before the app starts:
//
//  1. the --profile flag, if given
//  2. otherwise the AWS_PROFILE environment variable, if set
//  3. otherwise none, and the app shows the picker (ok is false)
//
// A name that is not in profiles is an error that lists the profiles found,
// so a typo is easy to spot.
func Choose(profiles []Profile, flagName, envName string) (p Profile, ok bool, err error) {
	name, from := strings.TrimSpace(flagName), "--profile"
	if name == "" {
		name, from = strings.TrimSpace(envName), "AWS_PROFILE"
	}
	if name == "" {
		return Profile{}, false, nil
	}
	for _, p := range profiles {
		if p.Name == name {
			return p, true, nil
		}
	}
	names := make([]string, len(profiles))
	for i, p := range profiles {
		names[i] = p.Name
	}
	return Profile{}, false, fmt.Errorf("profile %q (from %s) was not found.\nProfiles found: %s",
		name, from, strings.Join(names, ", "))
}
