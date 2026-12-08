package cost

import (
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/costexplorer"
	cetypes "github.com/aws/aws-sdk-go-v2/service/costexplorer/types"
	"github.com/aws/smithy-go"
)

func TestPeriod(t *testing.T) {
	start, this, end := Period(time.Date(2026, 3, 15, 18, 0, 0, 0, time.UTC))
	if start.Format(time.DateOnly) != "2026-02-01" || this.Format(time.DateOnly) != "2026-03-01" || end.Format(time.DateOnly) != "2026-03-15" {
		t.Errorf("mid-month: %s %s %s", start, this, end)
	}
	// January reaches back into last year; on the 1st this month has no
	// days yet, and the call still has a valid range.
	start, this, end = Period(time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC))
	if start.Format(time.DateOnly) != "2025-12-01" || !this.Equal(end) || !start.Before(end) {
		t.Errorf("1 January: %s %s %s", start, this, end)
	}
}

func TestFromAWS(t *testing.T) {
	group := func(service, amount string) cetypes.Group {
		return cetypes.Group{Keys: []string{service}, Metrics: map[string]cetypes.MetricValue{
			"UnblendedCost": {Amount: aws.String(amount), Unit: aws.String("USD")}}}
	}
	res := &costexplorer.GetCostAndUsageOutput{ResultsByTime: []cetypes.ResultByTime{
		{TimePeriod: &cetypes.DateInterval{Start: aws.String("2026-02-01")}, Groups: []cetypes.Group{
			group("Amazon RDS", "40.5"), group("AWS Fargate", "30"), group("Amazon S3", "1.25")}},
		{TimePeriod: &cetypes.DateInterval{Start: aws.String("2026-03-01")}, Groups: []cetypes.Group{
			group("AWS Fargate", "22.10"), group("Amazon RDS", "18"), group("AWS App Runner", "3")}},
	}, NextPageToken: aws.String("more")}
	_, this, end := Period(time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC))
	r := fromAWS(res, this, end)
	want := []Line{{"AWS Fargate", 22.10, 30}, {"Amazon RDS", 18, 40.5}, {"AWS App Runner", 3, 0}, {"Amazon S3", 0, 1.25}}
	if len(r.Lines) != len(want) || r.Unit != "USD" || !r.Partial {
		t.Fatalf("report: %+v", r)
	}
	for i := range want {
		if r.Lines[i] != want[i] {
			t.Errorf("line %d = %+v, want %+v", i, r.Lines[i], want[i])
		}
	}
	if th, la := r.Totals(); th < 43.09 || th > 43.11 || la != 71.75 {
		t.Errorf("totals %v %v", th, la)
	}
}

func TestWhy(t *testing.T) {
	denied := &smithy.GenericAPIError{Code: "AccessDeniedException", Message: "no"}
	if Why(denied) == "" || Why(&smithy.GenericAPIError{Code: "DataUnavailableException"}) == "" {
		t.Error("known errors should be explained")
	}
	if Why(errors.New("network down")) != "" {
		t.Error("other errors have no explanation")
	}
}
