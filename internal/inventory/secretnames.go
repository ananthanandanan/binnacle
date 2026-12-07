package inventory

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/ssm"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
	"github.com/ananthanandanan/binnacle/internal/settings"
)

// SecretName is one secret or parameter, by name only. Listing names never
// reads a value.
type SecretName struct {
	Store string // "Secrets Manager" or "Parameter Store"
	Name  string
	ARN   string
	// Type is a parameter's type: SecureString (encrypted), String, or
	// StringList. "" for Secrets Manager, which always encrypts.
	Type    string
	Changed time.Time // when its value or settings last changed
	// Accessed is the day it was last read; zero if never, or not known
	// (Parameter Store does not say).
	Accessed time.Time
	Rotates  bool // Secrets Manager changes it on a schedule
}

// SecretList is a profile's secret names, and the parts that could not be
// read.
type SecretList struct {
	Secrets  []SecretName
	Problems []string
}

// SecretNamesFunc lists a profile's secret names. The real one is
// SecretNames.
type SecretNamesFunc func(ctx context.Context, profile string) (SecretList, error)

// SecretNames lists the secrets in Secrets Manager and the parameters in
// Parameter Store, names only, sorted by store and name. Both calls are
// read-only: secretsmanager:ListSecrets and ssm:DescribeParameters. Neither
// reads a value.
//
// Secrets Manager bills API calls, about $0.05 per 10,000, ListSecrets
// included; this makes one call per 100 secrets. DescribeParameters is
// free.
func SecretNames(ctx context.Context, profile string) (SecretList, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return SecretList{}, err
	}
	var (
		wg           sync.WaitGroup
		sm, ps       []SecretName
		smErr, psErr error
	)
	wg.Go(func() {
		pages := secretsmanager.NewListSecretsPaginator(secretsmanager.NewFromConfig(cfg),
			&secretsmanager.ListSecretsInput{MaxResults: aws.Int32(100)})
		for pages.HasMorePages() {
			page, err := pages.NextPage(ctx)
			if err != nil {
				smErr = err
				return
			}
			for _, s := range page.SecretList {
				sm = append(sm, SecretName{
					Store: "Secrets Manager", Name: aws.ToString(s.Name), ARN: aws.ToString(s.ARN),
					Changed: aws.ToTime(s.LastChangedDate), Accessed: aws.ToTime(s.LastAccessedDate),
					Rotates: aws.ToBool(s.RotationEnabled),
				})
			}
		}
	})
	wg.Go(func() {
		pages := ssm.NewDescribeParametersPaginator(ssm.NewFromConfig(cfg), &ssm.DescribeParametersInput{MaxResults: aws.Int32(50)})
		for pages.HasMorePages() {
			page, err := pages.NextPage(ctx)
			if err != nil {
				psErr = err
				return
			}
			for _, p := range page.Parameters {
				ps = append(ps, SecretName{
					Store: "Parameter Store", Name: aws.ToString(p.Name), ARN: aws.ToString(p.ARN),
					Type: string(p.Type), Changed: aws.ToTime(p.LastModifiedDate),
				})
			}
		}
	})
	wg.Wait()
	if smErr != nil && psErr != nil {
		return SecretList{}, smErr
	}
	out := SecretList{Secrets: append(sm, ps...)}
	if smErr != nil {
		out.Problems = append(out.Problems, problem("Secrets Manager", smErr))
	}
	if psErr != nil {
		out.Problems = append(out.Problems, problem("Parameter Store", psErr))
	}
	SortSecretNames(out.Secrets)
	return out, nil
}

// SortSecretNames sorts by store, then name.
func SortSecretNames(list []SecretName) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Store != list[j].Store {
			return list[i].Store > list[j].Store // Secrets Manager first
		}
		return list[i].Name < list[j].Name
	})
}

// Uses reports whether a service gets a setting from secret n.
func (n SecretName) Uses(s Service) bool {
	for _, r := range s.Secrets {
		if SecretRef(r, n) {
			return true
		}
	}
	return false
}

// SecretRef reports whether a setting's reference points at n. A
// reference to another account never matches.
func SecretRef(r settings.Ref, n SecretName) bool {
	if r.Store != n.Store {
		return false
	}
	if r.Account != "" && n.ARN != "" {
		if parts := strings.Split(n.ARN, ":"); len(parts) > 4 && parts[4] != r.Account {
			return false
		}
	}
	if r.Store == "Parameter Store" {
		return strings.TrimPrefix(r.Name, "/") == strings.TrimPrefix(n.Name, "/")
	}
	return r.ShortName() == n.Name || r.Name == n.Name
}
