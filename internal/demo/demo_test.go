package demo

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/ananthanandanan/binnacle/internal/awsid"
	"github.com/ananthanandanan/binnacle/internal/changes"
	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/logs"
	"github.com/ananthanandanan/binnacle/internal/settings"
)

func TestEveryProfileAnswers(t *testing.T) {
	for _, p := range Profiles() {
		id, err := Lookup(context.Background(), p.Name)
		if p.Name == ExpiredProfile {
			var e *awsid.Error
			if !errors.As(err, &e) || e.Fix != "aws sso login --profile "+p.Name {
				t.Errorf("%s: want an expired-login error with a fix, got %v", p.Name, err)
			}
			continue
		}
		if err != nil || len(id.Account) != 12 {
			t.Errorf("%s: got %+v, %v; want a 12-digit account", p.Name, id, err)
		}
	}
}

func TestUnknownProfile(t *testing.T) {
	if _, err := Lookup(context.Background(), "nope"); err == nil {
		t.Error("want an error for a profile that is not in the demo")
	}
}

func TestEveryWorkingProfileHasServices(t *testing.T) {
	for _, p := range Profiles() {
		snap, err := List(context.Background(), p.Name)
		if p.Name == ExpiredProfile {
			if err == nil {
				t.Errorf("%s: want an error, its login has run out", p.Name)
			}
			continue
		}
		if err != nil || len(snap.Services) == 0 {
			t.Errorf("%s: got %d services, %v", p.Name, len(snap.Services), err)
		}
	}
}

func TestDetailForEveryService(t *testing.T) {
	for profile := range services {
		snap, err := List(context.Background(), profile)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range snap.Services {
			d, err := Detail(context.Background(), profile, s)
			if err != nil {
				t.Fatalf("%s/%s: %v", profile, s.Name, err)
			}
			if d.Service.Name != s.Name || d.Service.ARN == "" || d.CPU == "" {
				t.Errorf("%s/%s: %+v", profile, s.Name, d)
			}
			if s.Kind == inventory.KindECS && (len(d.Containers) == 0 || len(d.Service.Deployments) == 0 || len(d.Service.Events) == 0) {
				t.Errorf("%s/%s: no containers, deploys, or events", profile, s.Name)
			}
		}
	}
}

func TestPrevious(t *testing.T) {
	for in, want := range map[string]string{"ledger-api:18": "ledger-api:17", "ledger-api:1": "ledger-api:1", "": ""} {
		if got := previous(in); got != want {
			t.Errorf("previous(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLogs(t *testing.T) {
	src := []logs.Source{{Group: "/ecs/ledger-api", StreamPrefix: "ecs/app/"}}
	end := time.Date(2026, 3, 4, 10, 0, 0, 0, time.UTC)
	q := logs.Query{Sources: src, Start: end.Add(-15 * time.Minute), End: end, Limit: 50}
	a, err := Logs(context.Background(), "acme-dev", q)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Lines) != 50 || !a.More {
		t.Fatalf("got %d lines, more=%v", len(a.Lines), a.More)
	}
	b, _ := Logs(context.Background(), "acme-dev", q)
	if fmt.Sprint(a) != fmt.Sprint(b) {
		t.Error("the same query gave different lines")
	}
	levels := map[logs.Level]bool{}
	for i, l := range a.Lines {
		levels[logs.LevelOf(l.Message)] = true
		if l.At.Before(q.Start) || !l.At.Before(q.End) {
			t.Errorf("line outside the range: %v", l.At)
		}
		if i > 0 && l.At.Before(a.Lines[i-1].At) {
			t.Error("lines are not oldest first")
		}
	}
	if !levels[logs.LevelError] || !levels[logs.LevelInfo] {
		t.Errorf("want errors and info lines, got %v", levels)
	}
	if _, err := Logs(context.Background(), "nobody", q); err == nil {
		t.Error("want an error for an unknown profile")
	}
}

// TestDemoSettingsShowEachCase checks that the demo has each case the
// Settings diff points out.
func TestDemoSettingsShowEachCase(t *testing.T) {
	ctx := context.Background()
	detail := func(profile, name string) inventory.Detail {
		t.Helper()
		snap, _ := List(ctx, profile)
		for _, s := range snap.Services {
			if s.Name == name {
				d, err := Detail(ctx, profile, s)
				if err != nil {
					t.Fatal(err)
				}
				return d
			}
		}
		t.Fatalf("no %s in %s", name, profile)
		return inventory.Detail{}
	}
	rows := func(left, right inventory.Detail) map[string]settings.Row {
		out := map[string]settings.Row{}
		for _, r := range settings.Compare(left.Settings, right.Settings) {
			out[r.Name] = r
		}
		return out
	}

	prod := detail("acme-prod", "storefront-api")
	got := rows(detail("acme-staging", "storefront-api"), prod)
	if r := got["MAPS_API_KEY"]; r.Note != "same secret in both" {
		t.Errorf("MAPS_API_KEY: %+v", r)
	}
	if r := got["WEBHOOK_SECRET"]; r.Note != "same value in both" {
		t.Errorf("WEBHOOK_SECRET: %+v", r)
	}
	if r := got["DEBUG_TOOLBAR"]; r.Result != settings.LeftOnly {
		t.Errorf("DEBUG_TOOLBAR: %+v", r)
	}

	ledgerProd := detail("acme-prod", "ledger-api")
	got = rows(detail("acme-dev", "ledger-api"), ledgerProd)
	if r := got["LEDGER_SIGNING_KEY"]; !r.Warn || r.Result != settings.Different {
		t.Errorf("LEDGER_SIGNING_KEY: %+v", r)
	}
	if ledgerProd.EnvFiles != 1 {
		t.Errorf("prod ledger-api should have an env file, has %d", ledgerProd.EnvFiles)
	}
}

func TestRolloutMovesAlong(t *testing.T) {
	snap, _ := List(context.Background(), "acme-staging")
	var s inventory.Service
	for _, x := range snap.Services {
		if x.State == inventory.StateDeploying {
			s = x
		}
	}
	key := "acme-staging/" + s.Name
	defer watched.Delete(key)
	var last inventory.StepState = -1
	for step := range 5 {
		watched.Store(key, time.Now().Add(-time.Duration(step)*stepEvery-time.Second))
		r, err := Rollout(context.Background(), "acme-staging", s)
		if err != nil {
			t.Fatal(err)
		}
		p, ok := inventory.RolloutProgress(r)
		if !ok {
			t.Fatalf("step %d: no progress", step)
		}
		if step < 4 && p.State != inventory.StepWorking {
			t.Errorf("step %d: want working, got %v", step, p.State)
		}
		last = p.State
	}
	if last != inventory.StepDone {
		t.Errorf("the demo rollout should finish, got %v", last)
	}
}

func TestResourcesAnswerAndLink(t *testing.T) {
	ctx := context.Background()
	for _, p := range []string{"acme-dev", "acme-staging", "acme-prod"} {
		stacks, err1 := Stacks(ctx, p)
		dbs, err2 := Databases(ctx, p)
		secrets, err3 := SecretNames(ctx, p)
		if err1 != nil || err2 != nil || err3 != nil || len(stacks) == 0 || len(dbs.Databases) == 0 || len(secrets.Secrets) == 0 {
			t.Fatalf("%s: %v %v %v", p, err1, err2, err3)
		}
		snap, _ := List(ctx, p)
		// What the stacks say links services to databases too.
		w := inventory.Wiring{Made: map[string][]inventory.StackPart{}, Imports: map[string][]string{}}
		for _, st := range stacks {
			w.Made[st.Name], _ = StackParts(ctx, p, st.Name)
		}
		w.Exports, _ = Exports(ctx, p)
		for _, e := range w.Exports {
			w.Imports[e.Name], _ = Imports(ctx, p, e.Name)
		}
		for _, s := range snap.Services {
			if s.Name == "ledger-reports" {
				continue
			}
			used := false
			for _, d := range dbs.Databases {
				_, ok := w.Uses(d, s)
				used = used || ok
			}
			if !used {
				t.Errorf("%s/%s should use a database", p, s.Name)
			}
			if _, found, _ := StackOf(ctx, p, s); !found {
				t.Errorf("%s/%s should be in a stack", p, s.Name)
			}
		}
	}
}

func TestChangesPagesAndFilter(t *testing.T) {
	ctx := context.Background()
	first, err := Changes(ctx, "acme-dev", changes.Query{})
	if err != nil || len(first.Events) != changesPage || first.Next == "" {
		t.Fatalf("first page: %d events, next %q, %v", len(first.Events), first.Next, err)
	}
	rest, err := Changes(ctx, "acme-dev", changes.Query{Next: first.Next})
	if err != nil || len(rest.Events) != len(demoChanges)-changesPage || rest.Next != "" {
		t.Fatalf("last page: %d events, next %q, %v", len(rest.Events), rest.Next, err)
	}
	all := append(first.Events, rest.Events...)
	for i := 1; i < len(all); i++ {
		if all[i].At.After(all[i-1].At) {
			t.Errorf("events should be newest first: %s after %s", all[i].Action, all[i-1].Action)
		}
	}
	one, _ := Changes(ctx, "acme-dev", changes.Query{Resource: "storefront-api"})
	if len(one.Events) != 1 || !one.Events[0].About("storefront-api") {
		t.Errorf("the resource filter should leave storefront-api's change: %+v", one.Events)
	}
	if _, err := Changes(ctx, "nope", changes.Query{}); err == nil {
		t.Error("an unknown profile should be an error")
	}
}

func TestScansAndCost(t *testing.T) {
	ctx := context.Background()
	snap, _ := List(ctx, "acme-prod")
	var images []string
	for _, s := range snap.Services {
		if s.Image != "" {
			images = append(images, s.Image)
		}
	}
	scans, err := Scans(ctx, "acme-prod", images)
	if err != nil || len(scans) == 0 {
		t.Fatalf("Scans: %v, %d", err, len(scans))
	}
	critical := 0
	for _, s := range scans {
		critical += s.Critical
	}
	if critical == 0 {
		t.Error("the demo should show an image with critical findings")
	}
	r, err := Cost(ctx, "acme-dev", time.Now())
	if err != nil || len(r.Lines) == 0 || r.Lines[0].Service != "Amazon Relational Database Service" {
		t.Errorf("Cost: %v %+v", err, r)
	}
	if _, err := Cost(ctx, "nope", time.Now()); err == nil {
		t.Error("an unknown profile should be an error")
	}
}
