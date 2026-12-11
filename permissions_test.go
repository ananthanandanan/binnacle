package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// iamPrefix is the IAM service prefix for each AWS SDK package the code
// calls, by the name it is imported as.
var iamPrefix = map[string]string{
	"amplify":                 "amplify",
	"apprunner":               "apprunner",
	"cloudformation":          "cloudformation",
	"cloudtrail":              "cloudtrail",
	"cloudwatchlogs":          "logs",
	"cognitoidentityprovider": "cognito-idp",
	"costexplorer":            "ce",
	"ecr":                     "ecr",
	"ecs":                     "ecs",
	"elb":                     "elasticloadbalancing",
	"rds":                     "rds",
	"s3":                      "s3",
	"secretsmanager":          "secretsmanager",
	"ssm":                     "ssm",
	"sts":                     "sts",
}

// iamAction is the IAM action a call needs when its name differs from
// the call's.
var iamAction = map[string]string{
	"s3:ListBuckets": "s3:ListAllMyBuckets",
}

// noPermission are calls AWS always allows.
var noPermission = []string{"sts:GetCallerIdentity"}

// sdkCall finds an AWS SDK call by its input, like &ecs.ListTasksInput{.
var sdkCall = regexp.MustCompile(`&([a-z0-9]+)\.([A-Z][A-Za-z0-9]+)Input\{`)

// TestPermissionsPage fails when the code makes an AWS call that
// docs/permissions.md does not list, or the page's policy lacks its
// permission.
func TestPermissionsPage(t *testing.T) {
	raw, err := os.ReadFile("docs/permissions.md")
	if err != nil {
		t.Fatal(err)
	}
	page := string(raw)
	calls := map[string]string{} // call → a file it is in
	err = filepath.WalkDir("internal", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range sdkCall.FindAllStringSubmatch(string(src), -1) {
			prefix, ok := iamPrefix[m[1]]
			if !ok {
				t.Errorf("%s: AWS package %q is not in iamPrefix; add it", path, m[1])
				continue
			}
			calls[prefix+":"+m[2]] = path
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) < 20 {
		t.Fatalf("found only %d calls; is the pattern still right?", len(calls))
	}
	for call, path := range calls {
		if !strings.Contains(page, "`"+call+"`") {
			t.Errorf("%s calls %s, but docs/permissions.md does not list it", path, call)
		}
		if slices.Contains(noPermission, call) {
			continue
		}
		action := call
		if a, ok := iamAction[call]; ok {
			action = a
		}
		if !strings.Contains(page, `"`+action+`"`) {
			t.Errorf("%s needs %q, but no policy on docs/permissions.md has it", call, action)
		}
	}
}
