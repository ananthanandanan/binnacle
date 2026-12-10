package inventory

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation"
	"github.com/aws/smithy-go"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
)

// A service often reaches its database through a secret: AWS's own RDS
// secret, or one a stack made. Binnacle reads no secret value, so it links
// a service to a database in other ways, none of which read a value:
//
//   - settings: a plain setting holds the database's address;
//   - its secret: a setting reads the secret RDS keeps for the database;
//   - same stack: one CloudFormation stack made both;
//   - stack export: the database's address, name, or secret is exported
//     by one stack and imported by the stack that made the service;
//   - secret's stack: the service reads a secret that a stack made, and
//     that stack imports the database's export (a common layout: a shared
//     stack makes the database, a product's stack sets up its access and
//     secret, and another stack runs the service).

// LinkKind is how a service was found to use a database.
type LinkKind string

const (
	LinkSettings LinkKind = "settings"
	LinkSecret   LinkKind = "its secret"
	LinkStack    LinkKind = "same stack"
	LinkExport   LinkKind = "stack export"
	LinkVia      LinkKind = "secret's stack"
)

// Link is one service using one database, and how that is known.
type Link struct {
	Service Service
	Kind    LinkKind
	Via     string // the stack, or the export's name; "" for settings and its secret
	// Export is, for a secret's stack link, the export that stack
	// imports; Secret is the secret's name.
	Export, Secret string
}

// Text says how the link was found, for a screen: "same stack ledger-staging".
func (l Link) Text() string {
	switch {
	case l.Kind == LinkVia:
		return "secret " + l.Secret + ", made by stack " + l.Via + ", which imports " + l.Export
	case l.Via == "":
		return string(l.Kind)
	}
	return string(l.Kind) + " " + l.Via
}

// Wiring is what CloudFormation says about how things connect: the parts
// each stack made (as far as read), the exports, and the stacks importing
// each. The zero Wiring still links by settings and by the database's own
// secret.
type Wiring struct {
	Made    map[string][]StackPart // by stack name
	Exports []Export
	Imports map[string][]string // export name → stacks that import it
}

// Uses says whether s uses d, and how. The plainest reason wins: settings,
// then its secret, then the same stack, then a stack export.
func (w Wiring) Uses(d Database, s Service) (Link, bool) {
	if d.Uses(s) {
		return Link{Service: s, Kind: LinkSettings}, true
	}
	if d.SecretARN != "" {
		own := SecretName{Store: "Secrets Manager", Name: secretNameOf(d.SecretARN), ARN: d.SecretARN}
		for _, r := range s.Secrets {
			if SecretRef(r, own) {
				return Link{Service: s, Kind: LinkSecret}, true
			}
		}
	}
	if s.ARN == "" {
		return Link{}, false
	}
	for _, stack := range sortedKeys(w.Made) {
		if w.made(stack, s) && w.madeDB(stack, d) {
			return Link{Service: s, Kind: LinkStack, Via: stack}, true
		}
	}
	for _, e := range w.Exports {
		if !e.Names(d) {
			continue
		}
		for _, stack := range w.Imports[e.Name] {
			if w.made(stack, s) {
				return Link{Service: s, Kind: LinkExport, Via: e.Name}, true
			}
		}
	}
	// The secret's stack: a stack made a secret the service reads, and
	// imports the database's export.
	for _, e := range w.Exports {
		if !e.Names(d) {
			continue
		}
		for _, stack := range w.Imports[e.Name] {
			if name, ok := w.madeSecretOf(stack, s); ok {
				return Link{Service: s, Kind: LinkVia, Via: stack, Export: e.Name, Secret: name}, true
			}
		}
	}
	return Link{}, false
}

// madeSecretOf gives the name of a secret the stack made that s reads.
func (w Wiring) madeSecretOf(stack string, s Service) (string, bool) {
	for _, p := range w.Made[stack] {
		if p.Kind != PartSecret {
			continue
		}
		made := SecretName{Store: "Secrets Manager", Name: secretNameOf(p.ID), ARN: p.ID}
		for _, r := range s.Secrets {
			if SecretRef(r, made) {
				return made.Name, true
			}
		}
	}
	return "", false
}

// Users are the services that use d, with how.
func (w Wiring) Users(d Database, services []Service) []Link {
	var out []Link
	for _, s := range services {
		if l, ok := w.Uses(d, s); ok {
			out = append(out, l)
		}
	}
	return out
}

// made says whether stack made the service.
func (w Wiring) made(stack string, s Service) bool {
	for _, p := range w.Made[stack] {
		if p.Kind == PartService && sameServiceARN(p.ID, s.ARN) {
			return true
		}
	}
	return false
}

// sameServiceARN compares two service ARNs. ECS has an old form without
// the cluster (service/NAME) and a new one with it (service/CLUSTER/NAME);
// a stack may hold either.
func sameServiceARN(a, b string) bool {
	if a == b {
		return true
	}
	pa, na, okA := strings.Cut(a, ":service/")
	pb, nb, okB := strings.Cut(b, ":service/")
	if !okA || !okB || pa != pb || !strings.Contains(pa, ":ecs:") {
		return false
	}
	return na[strings.LastIndex(na, "/")+1:] == nb[strings.LastIndex(nb, "/")+1:]
}

// madeDB says whether stack made the database, or one of its instances.
func (w Wiring) madeDB(stack string, d Database) bool {
	for _, p := range w.Made[stack] {
		if p.Kind == PartDB && (p.ID == d.ID || containsFold(d.Members, p.ID)) {
			return true
		}
	}
	return false
}

// secretNameOf is a Secrets Manager secret's name from its ARN, without the
// six characters AWS adds: ...:secret:rds!db-1234-AbCdEf is "rds!db-1234".
func secretNameOf(arn string) string {
	_, name, ok := strings.Cut(arn, ":secret:")
	if !ok {
		return arn
	}
	if i := strings.LastIndex(name, "-"); i > 0 && len(name)-i == 7 {
		name = name[:i]
	}
	return name
}

// Export is one CloudFormation export: a value one stack shares with
// others by name.
type Export struct {
	Name  string
	Value string
	Stack string // the stack that exports it
}

// Names says whether the export's value is the database: one of its
// addresses, its name, or its RDS secret.
func (e Export) Names(d Database) bool {
	v := strings.TrimSpace(e.Value)
	if v == "" {
		return false
	}
	if strings.EqualFold(v, d.ID) || containsFold(d.Hosts, v) {
		return true
	}
	if d.SecretARN != "" && (v == d.SecretARN || strings.HasPrefix(d.SecretARN, v+"-")) {
		return true
	}
	return false
}

// ExportsFunc reads a profile's exports. The real one is Exports.
type ExportsFunc func(ctx context.Context, profile string) ([]Export, error)

// Exports reads the profile's CloudFormation exports in its region. The
// call is read-only and free: cloudformation:ListExports.
func Exports(ctx context.Context, profile string) ([]Export, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return nil, err
	}
	var out []Export
	pages := cloudformation.NewListExportsPaginator(cloudformation.NewFromConfig(cfg), &cloudformation.ListExportsInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return out, err
		}
		for _, e := range page.Exports {
			out = append(out, Export{Name: aws.ToString(e.Name), Value: aws.ToString(e.Value), Stack: StackName(aws.ToString(e.ExportingStackId))})
		}
	}
	return out, nil
}

// ImportsFunc reads which stacks import an export. The real one is
// Imports.
type ImportsFunc func(ctx context.Context, profile, export string) ([]string, error)

// Imports reads the stacks that import an export. The call is read-only
// and free: cloudformation:ListImports. An export no stack imports gives
// none, not an error.
func Imports(ctx context.Context, profile, export string) ([]string, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return nil, err
	}
	var out []string
	pages := cloudformation.NewListImportsPaginator(cloudformation.NewFromConfig(cfg), &cloudformation.ListImportsInput{ExportName: aws.String(export)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			// AWS answers "is not imported by any stack" with a
			// ValidationError.
			var apiErr smithy.APIError
			if errors.As(err, &apiErr) && apiErr.ErrorCode() == "ValidationError" && strings.Contains(apiErr.ErrorMessage(), "not imported") {
				return out, nil
			}
			return out, err
		}
		out = append(out, page.Imports...)
	}
	return out, nil
}

// StackName is a stack's name from its ID (an ARN like
// arn:aws:cloudformation:REGION:ACCOUNT:stack/NAME/UUID), or the name as
// given.
func StackName(id string) string {
	if _, rest, ok := strings.Cut(id, ":stack/"); ok {
		name, _, _ := strings.Cut(rest, "/")
		return name
	}
	return id
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
