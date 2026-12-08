// Package changes reads who changed what in an AWS account: CloudTrail's
// write actions, newest first.
//
// The data comes from AWS (Read, in aws.go) or from the demo package. Both
// give a Page of Events, so the screen does not care which.
//
// An event's request can hold settings and secrets: registering a task
// definition records every environment variable. So an Event keeps only the
// names of the request's fields (Fields), never a value. The raw event is
// read once, in Parse, and dropped.
package changes

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"time"
)

// Who is the kind of caller that made a change.
type Who int

const (
	WhoUnknown Who = iota
	WhoPerson      // an SSO login or an assumed role: Name is the session name
	WhoUser        // an IAM user: Name is the user name
	WhoRoot        // the account's root user
	WhoService     // AWS itself, like ecs.amazonaws.com
)

func (w Who) String() string {
	return [...]string{"unknown", "login", "IAM user", "root", "AWS service"}[w]
}

// Resource is one thing an event touched.
type Resource struct {
	Type string // like AWS::ECS::Service; "" if CloudTrail does not say
	Name string // a name or an ARN, as CloudTrail gives it
}

// Event is one write action.
type Event struct {
	ID     string
	At     time.Time
	Action string // the API call, like UpdateService
	Source string // the AWS service called, like ecs.amazonaws.com
	Region string

	Who     Who
	Name    string // who did it, in the words that fit Who: a login name, a user name, "root", or a service
	Role    string // the role a person used, like AWSReservedSSO_Admin_ab12; "" if none
	Through string // a service that made the call on their behalf, like cloudformation.amazonaws.com

	Resources []Resource
	// Error is AWS's error code when the call failed, like AccessDenied;
	// "" when it worked. The error message is not kept: it can quote the
	// request.
	Error string
	// Fields are the names of the request's fields, as an outline: one
	// line per field, two spaces of indent per level, and a list's fields
	// once, under its name with "[]". No value is ever kept.
	Fields []string
}

// Query says which events to read.
type Query struct {
	// Resource reads only the events about this resource name. "" reads
	// every write action.
	Resource string
	// Next continues from where the last page ended; "" starts from the
	// newest.
	Next string
}

// Page is one page of events, newest first. Next is "" on the last page.
type Page struct {
	Events []Event
	Next   string
}

// ReadFunc reads one page of a profile's write actions. The real one is
// Read; the demo and tests use made-up ones.
type ReadFunc func(ctx context.Context, profile string, q Query) (Page, error)

// PageSize is how many events one call asks for: CloudTrail's most.
const PageSize = 50

// raw is the part of a CloudTrail event record Parse reads. Values in
// requestParameters are walked for their field names only.
type raw struct {
	EventID      string `json:"eventID"`
	EventName    string `json:"eventName"`
	EventSource  string `json:"eventSource"`
	AWSRegion    string `json:"awsRegion"`
	ErrorCode    string `json:"errorCode"`
	ReadOnly     *bool  `json:"readOnly"`
	UserIdentity struct {
		Type           string `json:"type"`
		ARN            string `json:"arn"`
		UserName       string `json:"userName"`
		InvokedBy      string `json:"invokedBy"`
		SessionContext struct {
			SessionIssuer struct {
				UserName string `json:"userName"`
			} `json:"sessionIssuer"`
		} `json:"sessionContext"`
	} `json:"userIdentity"`
	RequestParameters json.RawMessage `json:"requestParameters"`
}

// Parse turns one CloudTrail event record (the JSON in CloudTrailEvent)
// into an Event. readOnly is true when the record says the call only read.
// Only field names are kept from the request.
func Parse(record string) (e Event, readOnly bool, err error) {
	var r raw
	if err := json.Unmarshal([]byte(record), &r); err != nil {
		return Event{}, false, err
	}
	e = Event{ID: r.EventID, Action: r.EventName, Source: r.EventSource, Region: r.AWSRegion, Error: r.ErrorCode}
	u := r.UserIdentity
	e.Through = u.InvokedBy
	switch u.Type {
	case "AssumedRole":
		// arn:aws:sts::123456789012:assumed-role/ROLE/SESSION. With SSO
		// the session is the person's login name.
		e.Who, e.Role = WhoPerson, u.SessionContext.SessionIssuer.UserName
		if _, after, ok := strings.Cut(u.ARN, ":assumed-role/"); ok {
			role, session, _ := strings.Cut(after, "/")
			e.Name = session
			if e.Role == "" {
				e.Role = role
			}
		}
	case "IAMUser":
		e.Who, e.Name = WhoUser, u.UserName
	case "Root":
		e.Who, e.Name = WhoRoot, "root"
	case "AWSService":
		e.Who, e.Name, e.Through = WhoService, u.InvokedBy, ""
	}
	if e.Name == "" && e.Who != WhoService {
		e.Who = WhoUnknown
	}
	e.Fields = FieldNames(r.RequestParameters)
	return e, r.ReadOnly != nil && *r.ReadOnly, nil
}

// FieldNames is the outline of a JSON value's field names, with every value
// left out. See Event.Fields.
func FieldNames(data json.RawMessage) []string {
	var v any
	if len(data) == 0 || json.Unmarshal(data, &v) != nil {
		return nil
	}
	var out []string
	outline(v, 0, &out)
	return out
}

// outline adds the field names of v, indented by depth.
func outline(v any, depth int, out *[]string) {
	switch v := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			child := v[k]
			name := k
			if list, ok := child.([]any); ok {
				name += "[]"
				child = merged(list)
			}
			*out = append(*out, strings.Repeat("  ", depth)+name)
			outline(child, depth+1, out)
		}
	case []any:
		outline(merged(v), depth, out)
	}
}

// merged is every field found in a list's objects, so a list shows its
// fields once. A list of plain values gives nil: there is nothing to name.
func merged(list []any) any {
	all := map[string]any{}
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		for k, v := range m {
			if old, ok := all[k]; ok {
				// Keep the richer one, so nested fields are not lost.
				if _, isMap := old.(map[string]any); isMap {
					continue
				}
				if _, isList := old.([]any); isList {
					continue
				}
			}
			all[k] = v
		}
	}
	if len(all) == 0 {
		return nil
	}
	return all
}

// ShortName is a resource name for a narrow column: the last part of an
// ARN ("arn:aws:ecs:…:service/acme-dev/ledger-api" gives "ledger-api"),
// and a Secrets Manager or Parameter Store ARN gives the secret's name.
func ShortName(name string) string {
	if !strings.HasPrefix(name, "arn:") {
		return name
	}
	parts := strings.SplitN(name, ":", 6)
	if len(parts) < 6 {
		return name
	}
	rest := parts[5]
	switch {
	case strings.HasPrefix(rest, "secret:"):
		return strings.TrimPrefix(rest, "secret:")
	case strings.HasPrefix(rest, "parameter/"):
		return strings.TrimPrefix(rest, "parameter")
	}
	// These end in an ID after the name, like service/NAME/ID.
	switch parts[2] {
	case "apprunner", "elasticloadbalancing", "cloudformation":
		if p := strings.Split(rest, "/"); len(p) >= 3 {
			return p[1]
		}
	}
	// After the last /, or after the last : when there is no /. A
	// task definition keeps its revision: task-definition/NAME:7.
	sep := "/"
	if !strings.Contains(rest, "/") {
		sep = ":"
	}
	if i := strings.LastIndex(rest, sep); i >= 0 && i < len(rest)-1 {
		return rest[i+1:]
	}
	return rest
}

// Main is the resource to show in a list: the first one with a name.
func (e Event) Main() (Resource, bool) {
	for _, r := range e.Resources {
		if r.Name != "" {
			return r, true
		}
	}
	return Resource{}, false
}

// About reports whether the event touched a resource with this name or
// ARN. The name also matches the last part of an ARN.
func (e Event) About(name string) bool {
	return slices.ContainsFunc(e.Resources, func(r Resource) bool {
		return r.Name == name || ShortName(r.Name) == name
	})
}

// Store is where a secret the event changed is kept: "Secrets Manager",
// "Parameter Store", or "" when the event is not about a secret.
func (e Event) Store() string {
	switch e.Source {
	case "secretsmanager.amazonaws.com":
		return "Secrets Manager"
	case "ssm.amazonaws.com":
		for _, r := range e.Resources {
			if strings.Contains(r.Type, "Parameter") || strings.Contains(r.Name, ":parameter/") || strings.HasPrefix(r.Name, "/") {
				return "Parameter Store"
			}
		}
	}
	return ""
}

// ServiceName is the short name of the AWS service called, like "ecs" for
// ecs.amazonaws.com.
func (e Event) ServiceName() string {
	return strings.TrimSuffix(e.Source, ".amazonaws.com")
}
