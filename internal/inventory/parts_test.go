package inventory

import (
	"testing"

	"github.com/ananthanandanan/binnacle/internal/groups"
)

func TestStackPartOf(t *testing.T) {
	cases := []struct {
		typ, id string
		want    StackPart
		ok      bool
	}{
		{"AWS::Cognito::UserPool", "eu-west-1_AbC123", StackPart{Kind: PartLogin, ID: "eu-west-1_AbC123"}, true},
		{"AWS::S3::Bucket", "helpdesk-attachments-dev", StackPart{Kind: PartFiles, ID: "helpdesk-attachments-dev"}, true},
		{"AWS::Amplify::App", "arn:aws:amplify:eu-west-1:123456789012:apps/d1a2b3", StackPart{Kind: PartSite, ID: "d1a2b3"}, true},
		{"AWS::Amplify::Branch", "arn:aws:amplify:eu-west-1:123456789012:apps/d1a2b3/branches/staging", StackPart{Kind: PartSite, ID: "d1a2b3", Branch: "staging"}, true},
		{"AWS::Amplify::App", "d1a2b3", StackPart{Kind: PartSite, ID: "d1a2b3"}, true},
		{"AWS::ECS::Service", "arn:aws:ecs:eu-west-1:123456789012:service/c/s", StackPart{Kind: PartService, ID: "arn:aws:ecs:eu-west-1:123456789012:service/c/s"}, true},
		{"AWS::RDS::DBCluster", "ledger-db-dev", StackPart{Kind: PartDB, ID: "ledger-db-dev"}, true},
		{"AWS::Lambda::Function", "ledger-cron", StackPart{}, false},
		{"AWS::S3::Bucket", "", StackPart{}, false},
	}
	for _, c := range cases {
		got, ok := StackPartOf(c.typ, c.id)
		if got != c.want || ok != c.ok {
			t.Errorf("StackPartOf(%q, %q) = %+v, %v; want %+v, %v", c.typ, c.id, got, ok, c.want, c.ok)
		}
	}
}

func TestStackPartMade(t *testing.T) {
	main := Part{Kind: PartSite, ID: "d1a2b3", Branch: "main"}
	staging := Part{Kind: PartSite, ID: "d1a2b3", Branch: "staging"}
	app := StackPart{Kind: PartSite, ID: "d1a2b3"}
	if !app.Made(main) || !app.Made(staging) {
		t.Error("a stack that made the app made each of its branches")
	}
	branch := StackPart{Kind: PartSite, ID: "d1a2b3", Branch: "staging"}
	if branch.Made(main) || !branch.Made(staging) {
		t.Error("a stack that made one branch made only that branch")
	}
	if (StackPart{Kind: PartFiles, ID: "d1a2b3"}).Made(main) {
		t.Error("a bucket is not an app, even with the same ID")
	}
}

func TestBranchTags(t *testing.T) {
	got := branchTags(map[string]string{"Application": "helpdesk"}, nil, "PRODUCTION")
	if got[groups.StageTag] != "production" || got["Application"] != "helpdesk" {
		t.Errorf("a PRODUCTION branch should carry the stage tag, keeping the app's tags: %v", got)
	}
	got = branchTags(nil, map[string]string{"Environment": "staging"}, "PRODUCTION")
	if _, ok := got[groups.StageTag]; ok {
		t.Errorf("a branch's own environment tag wins over its stage: %v", got)
	}
	if got := branchTags(nil, nil, "BETA"); len(got) != 0 {
		t.Errorf("only PRODUCTION is read from the stage: %v", got)
	}
}
