package changes

import (
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	cttypes "github.com/aws/aws-sdk-go-v2/service/cloudtrail/types"
)

// A made-up task definition change: the request holds environment
// variables, one of which looks like a secret.
const taskDefRecord = `{
  "eventID": "ev-1", "eventName": "RegisterTaskDefinition", "eventSource": "ecs.amazonaws.com",
  "awsRegion": "eu-west-1", "readOnly": false,
  "userIdentity": {"type": "AssumedRole",
    "arn": "arn:aws:sts::123456789012:assumed-role/AWSReservedSSO_Admin_ab12/maya@example.com",
    "sessionContext": {"sessionIssuer": {"userName": "AWSReservedSSO_Admin_ab12"}}},
  "requestParameters": {"family": "ledger-api", "containerDefinitions": [
    {"name": "app", "image": "ledger-api:abc", "environment": [
      {"name": "LOG_LEVEL", "value": "debug"},
      {"name": "API_TOKEN", "value": "made-up-secret-value"}]},
    {"name": "sidecar", "image": "proxy:1", "essential": true}]}
}`

func TestParseKeepsNamesOnly(t *testing.T) {
	e, readOnly, err := Parse(taskDefRecord)
	if err != nil || readOnly {
		t.Fatalf("Parse: %v, readOnly %v", err, readOnly)
	}
	if e.Who != WhoPerson || e.Name != "maya@example.com" || e.Role != "AWSReservedSSO_Admin_ab12" {
		t.Errorf("who: %v %q role %q", e.Who, e.Name, e.Role)
	}
	want := []string{
		"containerDefinitions[]",
		"  environment[]",
		"    name",
		"    value",
		"  essential",
		"  image",
		"  name",
		"family",
	}
	if strings.Join(e.Fields, "\n") != strings.Join(want, "\n") {
		t.Errorf("fields:\n%s\nwant:\n%s", strings.Join(e.Fields, "\n"), strings.Join(want, "\n"))
	}
	// No value from the request may be kept anywhere in the event.
	all := strings.Join(e.Fields, " ") + e.Name + e.Role + e.Action
	for _, v := range []string{"made-up-secret-value", "debug", "LOG_LEVEL", "API_TOKEN", "ledger-api:abc", "proxy:1"} {
		if strings.Contains(all, v) {
			t.Errorf("a request value %q was kept", v)
		}
	}
}

func TestParseWho(t *testing.T) {
	for _, c := range []struct {
		record string
		who    Who
		name   string
	}{
		{`{"userIdentity": {"type": "IAMUser", "userName": "ci-deploy"}}`, WhoUser, "ci-deploy"},
		{`{"userIdentity": {"type": "Root", "arn": "arn:aws:iam::123456789012:root"}}`, WhoRoot, "root"},
		{`{"userIdentity": {"type": "AWSService", "invokedBy": "ecs.amazonaws.com"}}`, WhoService, "ecs.amazonaws.com"},
		{`{"userIdentity": {"type": "SAMLUser"}}`, WhoUnknown, ""},
	} {
		e, _, err := Parse(c.record)
		if err != nil || e.Who != c.who || e.Name != c.name {
			t.Errorf("%s: got %v %q (%v), want %v %q", c.record, e.Who, e.Name, err, c.who, c.name)
		}
	}
	// A role used through CloudFormation says so.
	e, _, _ := Parse(`{"userIdentity": {"type": "AssumedRole", "invokedBy": "cloudformation.amazonaws.com",
		"arn": "arn:aws:sts::123456789012:assumed-role/deploy-role/AWSCloudFormation"}}`)
	if e.Name != "AWSCloudFormation" || e.Role != "deploy-role" || e.Through != "cloudformation.amazonaws.com" {
		t.Errorf("role through a service: %+v", e)
	}
}

func TestFromAWSDropsReads(t *testing.T) {
	ev := cttypes.Event{ReadOnly: aws.String("true"), CloudTrailEvent: aws.String(`{"eventName":"DescribeServices"}`)}
	if _, ok := fromAWS(ev); ok {
		t.Error("a read-only event should be dropped")
	}
	ev = cttypes.Event{
		ReadOnly: aws.String("false"), EventName: aws.String("UpdateService"), Username: aws.String("ci-deploy"),
		CloudTrailEvent: aws.String(`not json`),
		Resources:       []cttypes.Resource{{ResourceType: aws.String("AWS::ECS::Service"), ResourceName: aws.String("ledger-api")}},
	}
	e, ok := fromAWS(ev)
	if !ok || e.Action != "UpdateService" || e.Name != "ci-deploy" || !e.About("ledger-api") || e.Fields != nil {
		t.Errorf("fromAWS with a bad record: %+v, %v", e, ok)
	}
}

func TestShortNameAndStore(t *testing.T) {
	for in, want := range map[string]string{
		"ledger-api": "ledger-api",
		"arn:aws:ecs:eu-west-1:123456789012:service/acme-dev/ledger-api":             "ledger-api",
		"arn:aws:secretsmanager:eu-west-1:123456789012:secret:storefront/dev-Ab12Cd": "storefront/dev-Ab12Cd",
		"arn:aws:ssm:eu-west-1:123456789012:parameter/acme/dev/flags":                "/acme/dev/flags",
		"arn:aws:ecs:eu-west-1:123456789012:task-definition/ledger-api:18":           "ledger-api:18",
		"arn:aws:rds:eu-west-1:123456789012:db:helpdesk-db-dev":                      "helpdesk-db-dev",
		"arn:aws:iam::123456789012:user/ci-deploy":                                   "ci-deploy",
		"arn:aws:apprunner:eu-west-1:123456789012:service/storefront-web/0a1b2c":     "storefront-web",
		"arn:aws:cloudformation:eu-west-1:123456789012:stack/helpdesk-dev/4d5e6f":    "helpdesk-dev",
	} {
		if got := ShortName(in); got != want {
			t.Errorf("ShortName(%q) = %q, want %q", in, got, want)
		}
	}
	sm := Event{Source: "secretsmanager.amazonaws.com"}
	ps := Event{Source: "ssm.amazonaws.com", Resources: []Resource{{Name: "/acme/dev/flags"}}}
	other := Event{Source: "ssm.amazonaws.com", Resources: []Resource{{Type: "AWS::SSM::Document", Name: "run-thing"}}}
	if sm.Store() != "Secrets Manager" || ps.Store() != "Parameter Store" || other.Store() != "" {
		t.Errorf("Store: %q %q %q", sm.Store(), ps.Store(), other.Store())
	}
}
