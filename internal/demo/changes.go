package demo

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
	"github.com/ananthanandanan/binnacle/internal/changes"
)

// changesPage is how many demo events one page holds. It is smaller than
// CloudTrail's 50, so the demo shows reading the next page.
const changesPage = 8

// demoChange is a made-up write action. request is a made-up request; only
// its field names reach the screen, as with real events.
type demoChange struct {
	age      time.Duration
	action   string
	source   string // like "ecs", for ecs.amazonaws.com
	who      changes.Who
	name     string
	role     string
	through  string
	resType  string
	resource string // a name or ARN; %e is the environment, %a the account, %p the profile
	errCode  string
	global   bool // an IAM event, logged in us-east-1
	request  string
}

// demoChanges are each profile's changes, newest first. Between them they
// show a person's SSO login, an IAM user (CI), AWS acting by itself, a
// change made through CloudFormation, a failed call, a global IAM change,
// and secrets that more than one service uses.
var demoChanges = []demoChange{
	{age: 4 * time.Minute, action: "UpdateService", source: "ecs", who: changes.WhoPerson, name: "maya.chen@acme.example", role: "AWSReservedSSO_Developer_3f2a",
		resType: "AWS::ECS::Service", resource: "arn:aws:ecs:eu-west-1:%a:service/%p/ledger-api",
		request: `{"cluster":"%p","service":"ledger-api","taskDefinition":"ledger-api:18","forceNewDeployment":false}`},
	{age: 6 * time.Minute, action: "RegisterTaskDefinition", source: "ecs", who: changes.WhoPerson, name: "maya.chen@acme.example", role: "AWSReservedSSO_Developer_3f2a",
		resType: "AWS::ECS::TaskDefinition", resource: "arn:aws:ecs:eu-west-1:%a:task-definition/ledger-api:18",
		request: `{"family":"ledger-api","cpu":"256","memory":"512","containerDefinitions":[{"name":"app","image":"ledger-api:made-up",
			"environment":[{"name":"LOG_LEVEL","value":"info"},{"name":"WEBHOOK_SECRET","value":"made-up-never-shown"}],
			"secrets":[{"name":"DB_PASSWORD","valueFrom":"made-up-arn"}],"portMappings":[{"containerPort":8080}]}]}`},
	{age: 25 * time.Minute, action: "UpdateService", source: "ecs", who: changes.WhoUser, name: "ci-deploy",
		resType: "AWS::ECS::Service", resource: "arn:aws:ecs:eu-west-1:%a:service/%p/storefront-api",
		request: `{"cluster":"%p","service":"storefront-api","taskDefinition":"storefront-api:55"}`},
	{age: 26 * time.Minute, action: "RegisterTargets", source: "elasticloadbalancing", who: changes.WhoService, name: "ecs.amazonaws.com",
		resType: "AWS::ElasticLoadBalancingV2::TargetGroup", resource: "arn:aws:elasticloadbalancing:eu-west-1:%a:targetgroup/storefront-api-%e/1a2b3c",
		request: `{"targetGroupArn":"made-up","targets":[{"id":"10.0.1.23","port":8080}]}`},
	{age: 2 * time.Hour, action: "StartDeployment", source: "apprunner", who: changes.WhoUser, name: "ci-deploy",
		resType: "AWS::AppRunner::Service", resource: "arn:aws:apprunner:eu-west-1:%a:service/storefront-web/0a1b2c",
		request: `{"serviceArn":"made-up"}`},
	{age: 3 * time.Hour, action: "PutSecretValue", source: "secretsmanager", who: changes.WhoPerson, name: "sam.okafor@acme.example", role: "AWSReservedSSO_Admin_9c1d",
		resType: "AWS::SecretsManager::Secret", resource: "arn:aws:secretsmanager:eu-west-1:%a:secret:storefront/%e-%s",
		request: `{"secretId":"storefront/%e","clientRequestToken":"made-up"}`},
	{age: 5 * time.Hour, action: "PutParameter", source: "ssm", who: changes.WhoPerson, name: "sam.okafor@acme.example", role: "AWSReservedSSO_Admin_9c1d",
		resType: "AWS::SSM::Parameter", resource: "arn:aws:ssm:eu-west-1:%a:parameter/acme/%e/feature-flags",
		request: `{"name":"/acme/%e/feature-flags","type":"String","overwrite":true}`},
	{age: 26 * time.Hour, action: "UpdateService", source: "ecs", who: changes.WhoPerson, name: "priya.n@acme.example", role: "AWSReservedSSO_ReadOnly_77e0",
		resType: "AWS::ECS::Service", resource: "arn:aws:ecs:eu-west-1:%a:service/%p/helpdesk-api", errCode: "AccessDenied",
		request: `{"cluster":"%p","service":"helpdesk-api","desiredCount":2}`},
	{age: 26*time.Hour + 5*time.Minute, action: "UpdateStack", source: "cloudformation", who: changes.WhoUser, name: "ci-deploy",
		resType: "AWS::CloudFormation::Stack", resource: "arn:aws:cloudformation:eu-west-1:%a:stack/helpdesk-%e/4d5e6f",
		request: `{"stackName":"helpdesk-%e","templateURL":"made-up","parameters":[{"parameterKey":"ImageTag","parameterValue":"made-up"}],"capabilities":["CAPABILITY_IAM"]}`},
	{age: 26*time.Hour + 9*time.Minute, action: "UpdateService", source: "apprunner", who: changes.WhoPerson, name: "AWSCloudFormation", role: "helpdesk-deploy-role",
		through: "cloudformation.amazonaws.com", resType: "AWS::AppRunner::Service", resource: "arn:aws:apprunner:eu-west-1:%a:service/helpdesk-web/7g8h9i",
		request: `{"serviceArn":"made-up","sourceConfiguration":{"imageRepository":{"imageIdentifier":"made-up","imageConfiguration":{"runtimeEnvironmentVariables":{"APP_ENV":"made-up"}}}}}`},
	{age: 2 * 24 * time.Hour, action: "AttachRolePolicy", source: "iam", who: changes.WhoPerson, name: "sam.okafor@acme.example", role: "AWSReservedSSO_Admin_9c1d",
		resType: "AWS::IAM::Role", resource: "arn:aws:iam::%a:role/ledger-task-role", global: true,
		request: `{"roleName":"ledger-task-role","policyArn":"arn:aws:iam::aws:policy/AmazonS3ReadOnlyAccess"}`},
	{age: 3 * 24 * time.Hour, action: "ModifyDBInstance", source: "rds", who: changes.WhoPerson, name: "sam.okafor@acme.example", role: "AWSReservedSSO_Admin_9c1d",
		resType: "AWS::RDS::DBInstance", resource: "arn:aws:rds:eu-west-1:%a:db:helpdesk-db-%e",
		request: `{"dBInstanceIdentifier":"helpdesk-db-%e","allocatedStorage":50,"applyImmediately":false}`},
	{age: 6 * 24 * time.Hour, action: "UpdateSecret", source: "secretsmanager", who: changes.WhoPerson, name: "maya.chen@acme.example", role: "AWSReservedSSO_Developer_3f2a",
		resType: "AWS::SecretsManager::Secret", resource: "arn:aws:secretsmanager:eu-west-1:%a:secret:ledger/%e-%s",
		request: `{"secretId":"ledger/%e","description":"made-up"}`},
	{age: 12 * 24 * time.Hour, action: "CreateAccessKey", source: "iam", who: changes.WhoRoot, name: "root",
		resType: "AWS::IAM::User", resource: "arn:aws:iam::%a:user/ci-deploy", global: true,
		request: `{"userName":"ci-deploy"}`},
}

// Changes answers like changes.Read would, with made-up events. A region
// picked with :region shows only the global IAM events, as CloudTrail's
// event history would there.
func Changes(ctx context.Context, profile string, q changes.Query) (changes.Page, error) {
	account, ok := accounts[profile]
	if !ok {
		return changes.Page{}, errors.New("demo: no changes for profile " + profile)
	}
	now := time.Now()
	otherRegion := awscfg.Region(ctx) != "" && awscfg.Region(ctx) != homeRegion(profile)
	var all []changes.Event
	for _, env := range envsOf(profile) {
		all = append(all, changesIn(env, account, profile, now, otherRegion, q)...)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].At.After(all[j].At) })
	start := 0
	if q.Next != "" {
		n, err := strconv.Atoi(q.Next)
		if err != nil {
			return changes.Page{}, errors.New("demo: bad page token")
		}
		start = min(n, len(all))
	}
	end := min(len(all), start+changesPage)
	page := changes.Page{Events: all[start:end]}
	if end < len(all) {
		page.Next = strconv.Itoa(end)
	}
	return page, nil
}

// changesIn are one environment's demo changes, newest first.
func changesIn(env, account, profile string, now time.Time, otherRegion bool, q changes.Query) []changes.Event {
	fill := strings.NewReplacer("%e", env, "%a", account, "%p", profile, "%s", suffixFor(env)).Replace
	multi := len(envsOf(profile)) > 1
	if multi {
		// In an account with several environments, events are about each
		// environment's services: storefront-api becomes
		// storefront-staging-api, as acme-main names them.
		long := map[string]string{"prod": "production"}[env]
		if long == "" {
			long = env
		}
		names := strings.NewReplacer(
			"service/%p/storefront-api", "service/%p/storefront-"+env+"-api",
			"service/storefront-web/", "service/storefront-"+env+"-web/",
			"service/%p/helpdesk-api", "service/%p/helpdesk-api-"+long,
			"service/%p/ledger-api", "service/%p/ledger-worker",
			"task-definition/ledger-api:", "task-definition/ledger-worker:").Replace
		values := fill
		fill = func(s string) string { return values(names(s)) }
	}
	var all []changes.Event
	for i, d := range demoChanges {
		// Account-wide events, and ledger (production only), happen once.
		if multi && env != "prod" && (d.global || strings.Contains(d.resource, "ledger")) {
			continue
		}
		if otherRegion && !d.global {
			continue
		}
		region := homeRegion(profile)
		if d.global {
			region = "us-east-1"
		}
		e := changes.Event{
			ID: "demo-" + env + "-" + strconv.Itoa(i), At: now.Add(-d.age), Action: d.action, Source: d.source + ".amazonaws.com",
			Region: region, Who: d.who, Name: d.name, Role: d.role, Through: d.through, Error: d.errCode,
			Resources: []changes.Resource{{Type: d.resType, Name: fill(d.resource)}},
			Fields:    changes.FieldNames([]byte(fill(d.request))),
		}
		if q.Resource == "" || e.About(q.Resource) {
			all = append(all, e)
		}
	}
	return all
}
