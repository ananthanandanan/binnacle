package cost

import (
	"context"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/costexplorer"
	cetypes "github.com/aws/aws-sdk-go-v2/service/costexplorer/types"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
)

// ceRegion is where Cost Explorer answers, whatever the profile's region.
const ceRegion = "us-east-1"

// Read makes one ce:GetCostAndUsage call, which AWS bills at $0.01: the
// unblended cost of last month and this month so far, by AWS service. It
// is read-only. Cost is for the whole account, every region.
func Read(ctx context.Context, profile string, now time.Time) (Report, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return Report{}, err
	}
	cfg.Region = ceRegion
	start, thisMonth, end := Period(now)
	res, err := costexplorer.NewFromConfig(cfg).GetCostAndUsage(ctx, &costexplorer.GetCostAndUsageInput{
		TimePeriod: &cetypes.DateInterval{
			Start: aws.String(start.Format(time.DateOnly)),
			End:   aws.String(end.Format(time.DateOnly)),
		},
		Granularity: cetypes.GranularityMonthly,
		Metrics:     []string{"UnblendedCost"},
		GroupBy:     []cetypes.GroupDefinition{{Type: cetypes.GroupDefinitionTypeDimension, Key: aws.String("SERVICE")}},
	})
	if err != nil {
		return Report{}, err
	}
	return fromAWS(res, thisMonth, end), nil
}

// fromAWS turns the answer into a Report. Each result is one month.
func fromAWS(res *costexplorer.GetCostAndUsageOutput, thisMonth, end time.Time) Report {
	r := Report{From: thisMonth, To: end, Partial: aws.ToString(res.NextPageToken) != ""}
	lines := map[string]*Line{}
	for _, month := range res.ResultsByTime {
		current := month.TimePeriod != nil && aws.ToString(month.TimePeriod.Start) >= thisMonth.Format(time.DateOnly)
		for _, g := range month.Groups {
			if len(g.Keys) == 0 {
				continue
			}
			m, ok := g.Metrics["UnblendedCost"]
			if !ok {
				continue
			}
			amount, err := strconv.ParseFloat(aws.ToString(m.Amount), 64)
			if err != nil {
				continue
			}
			if r.Unit == "" {
				r.Unit = aws.ToString(m.Unit)
			}
			l := lines[g.Keys[0]]
			if l == nil {
				l = &Line{Service: g.Keys[0]}
				lines[g.Keys[0]] = l
			}
			if current {
				l.ThisMonth += amount
			} else {
				l.LastMonth += amount
			}
		}
	}
	for _, l := range lines {
		r.Lines = append(r.Lines, *l)
	}
	r.Sort()
	return r
}
