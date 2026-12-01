package logs

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
)

const (
	// firstWindow is how far back the first read looks. Each next read looks
	// twice as far, until there are enough lines or the range is covered.
	// A busy service fills the limit in the first minutes and stops there,
	// instead of reading every line of the last day.
	firstWindow = time.Minute

	// maxPages is the most pages one Read asks AWS for, for each source. A
	// page holds up to 10,000 lines or 1 MB.
	maxPages = 20
)

// filterer is the one CloudWatch Logs call Read uses, so tests can answer it
// without AWS.
type filterer interface {
	FilterLogEvents(ctx context.Context, in *cloudwatchlogs.FilterLogEventsInput,
		opts ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.FilterLogEventsOutput, error)
}

// Read reads the newest lines of each source between q.Start and q.End. The
// only call is logs:FilterLogEvents, which is read-only. It never asks AWS to
// unmask data that a data protection policy hides.
func Read(ctx context.Context, profile string, q Query) (Result, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return Result{}, err
	}
	clients := map[string]filterer{}
	client := func(region string) filterer {
		if c, ok := clients[region]; ok {
			return c
		}
		c := cloudwatchlogs.NewFromConfig(cfg, func(o *cloudwatchlogs.Options) {
			if region != "" {
				o.Region = region
			}
		})
		clients[region] = c
		return c
	}
	var out Result
	for _, s := range q.Sources {
		r, err := readSource(ctx, client(s.Region), s, q)
		if err != nil {
			return Result{}, err
		}
		out.Lines = append(out.Lines, r.Lines...)
		out.More = out.More || r.More
	}
	Sort(out.Lines)
	if q.Limit > 0 && len(out.Lines) > q.Limit {
		out.Lines = Newest(out.Lines, q.Limit)
		out.More = true
	}
	return out, nil
}

// readSource reads one source, newest windows first, until it has q.Limit
// lines, reaches q.Start, or has read maxPages pages.
func readSource(ctx context.Context, c filterer, s Source, q Query) (Result, error) {
	var (
		out   Result
		pages int
	)
	end, window := q.End, firstWindow
	for end.After(q.Start) {
		start := end.Add(-window)
		if start.Before(q.Start) {
			start = q.Start
		}
		// Lines come oldest first within a window; the window's lines are
		// all older than what was read so far, so they go in front.
		var got []Line
		var token *string
		for {
			if pages == maxPages {
				out.More = true
				out.Lines = append(got, out.Lines...)
				return out, nil
			}
			pages++
			in := &cloudwatchlogs.FilterLogEventsInput{
				LogGroupName: aws.String(s.Group),
				StartTime:    aws.Int64(start.UnixMilli()),
				EndTime:      aws.Int64(end.UnixMilli() - 1), // the end is not part of the window
				NextToken:    token,
			}
			if s.StreamPrefix != "" {
				in.LogStreamNamePrefix = aws.String(s.StreamPrefix)
			}
			res, err := c.FilterLogEvents(ctx, in)
			if err != nil {
				return Result{}, err
			}
			for _, e := range res.Events {
				got = append(got, Line{
					ID:      aws.ToString(e.EventId),
					At:      time.UnixMilli(aws.ToInt64(e.Timestamp)),
					Stream:  aws.ToString(e.LogStreamName),
					Message: aws.ToString(e.Message),
				})
			}
			if res.NextToken == nil || *res.NextToken == "" || (token != nil && *res.NextToken == *token) {
				break
			}
			token = res.NextToken
		}
		out.Lines = append(got, out.Lines...)
		if q.Limit > 0 && len(out.Lines) >= q.Limit {
			out.More = start.After(q.Start) || len(out.Lines) > q.Limit
			out.Lines = Newest(out.Lines, q.Limit)
			return out, nil
		}
		end, window = start, window*2
	}
	return out, nil
}
