package logs

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	cwtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
)

var now = time.Date(2026, 3, 4, 10, 0, 0, 0, time.UTC)

// fakeLogs answers FilterLogEvents from a list of lines, one line per
// second, page lines per page (100 if 0). It never calls AWS.
type fakeLogs struct {
	lines []Line
	page  int
	calls []*cloudwatchlogs.FilterLogEventsInput
}

func (f *fakeLogs) FilterLogEvents(_ context.Context, in *cloudwatchlogs.FilterLogEventsInput,
	_ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.FilterLogEventsOutput, error) {
	f.calls = append(f.calls, in)
	var match []cwtypes.FilteredLogEvent
	for _, l := range f.lines {
		ms := l.At.UnixMilli()
		if ms < *in.StartTime || ms > *in.EndTime {
			continue
		}
		if in.LogStreamNamePrefix != nil && !strings.HasPrefix(l.Stream, *in.LogStreamNamePrefix) {
			continue
		}
		match = append(match, cwtypes.FilteredLogEvent{EventId: aws.String(l.ID), Timestamp: aws.Int64(ms),
			LogStreamName: aws.String(l.Stream), Message: aws.String(l.Message)})
	}
	size := f.page
	if size == 0 {
		size = 100
	}
	from := 0
	if in.NextToken != nil {
		fmt.Sscan(*in.NextToken, &from)
	}
	out := &cloudwatchlogs.FilterLogEventsOutput{Events: match[from:min(from+size, len(match))]}
	if from+size < len(match) {
		out.NextToken = aws.String(fmt.Sprint(from + size))
	}
	return out, nil
}

// lastMinutes makes one line a second for the last n minutes.
func lastMinutes(n int) []Line {
	var out []Line
	for i := n * 60; i > 0; i-- {
		out = append(out, Line{ID: fmt.Sprint(i), At: now.Add(-time.Duration(i) * time.Second),
			Stream: "ecs/app/task1", Message: fmt.Sprint("line ", i)})
	}
	return out
}

func TestReadSourceStopsAtLimit(t *testing.T) {
	f := &fakeLogs{lines: lastMinutes(60)}
	r, err := readSource(context.Background(), f, Source{Group: "/ecs/a", StreamPrefix: "ecs/app/"},
		Query{Start: now.Add(-time.Hour), End: now, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Lines) != 10 || !r.More {
		t.Fatalf("got %d lines, more=%v; want 10 and more", len(r.Lines), r.More)
	}
	if r.Lines[9].Message != "line 1" || r.Lines[0].Message != "line 10" {
		t.Errorf("want the newest 10 lines oldest first, got %q ... %q", r.Lines[0].Message, r.Lines[9].Message)
	}
	// The first window (1 minute) held enough, so older minutes were not read.
	for _, in := range f.calls {
		if *in.StartTime < now.Add(-time.Minute).UnixMilli() {
			t.Errorf("read older than needed: %v", time.UnixMilli(*in.StartTime))
		}
		if *in.LogStreamNamePrefix != "ecs/app/" {
			t.Error("stream prefix not sent")
		}
		if in.Unmask {
			t.Error("asked AWS to unmask data")
		}
	}
}

func TestReadSourceWidensWindow(t *testing.T) {
	// Only 3 lines, 20 minutes back: the window grows until it finds them,
	// and stops at the start of the range.
	lines := []Line{
		{ID: "a", At: now.Add(-20 * time.Minute), Message: "a"},
		{ID: "b", At: now.Add(-19 * time.Minute), Message: "b"},
		{ID: "c", At: now.Add(-90 * time.Second), Message: "c"},
	}
	f := &fakeLogs{lines: lines}
	r, err := readSource(context.Background(), f, Source{Group: "/g"}, Query{Start: now.Add(-15 * time.Minute), End: now, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Lines) != 1 || r.Lines[0].ID != "c" || r.More {
		t.Errorf("got %+v, more=%v", r.Lines, r.More)
	}
	// 1m, 2m, 4m, 8m: the last one is cut to the start of the range.
	if len(f.calls) != 4 || *f.calls[3].StartTime != now.Add(-15*time.Minute).UnixMilli() {
		t.Errorf("made %d calls", len(f.calls))
	}
	for _, in := range f.calls {
		if in.LogStreamNamePrefix != nil {
			t.Error("sent a stream prefix that was not asked for")
		}
	}
}

func TestReadSourcePageCap(t *testing.T) {
	f := &fakeLogs{lines: lastMinutes(1), page: 2}
	r, err := readSource(context.Background(), f, Source{Group: "/g"}, Query{Start: now.Add(-time.Hour), End: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != maxPages || !r.More {
		t.Errorf("made %d calls, more=%v; want %d and more", len(f.calls), r.More, maxPages)
	}
}

func TestLevelOf(t *testing.T) {
	for in, want := range map[string]Level{
		"ERROR payment failed":                LevelError,
		`{"level":"error","msg":"boom"}`:      LevelError,
		"WARN slow query 1200ms":              LevelWarn,
		"2026-03-04 INFO GET /health 200":     LevelInfo,
		`{"level":"debug"}`:                   LevelDebug,
		"GET /orders 200 12ms":                LevelNone,
		"errors_total=0 is not an error word": LevelError, // "error" as a word
		"terror":                              LevelNone,
	} {
		if got := LevelOf(in); got != want {
			t.Errorf("LevelOf(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestRequestID(t *testing.T) {
	for in, want := range map[string]string{
		"INFO request_id=r-7f3a9c GET /cart":                                     "r-7f3a9c",
		`{"requestId":"abc-1234","msg":"x"}`:                                     "abc-1234",
		"x-request-id: 9d1e44aa done":                                            "9d1e44aa",
		"START RequestId: 3f2a1b4c-1d2e-4f5a-8b9c-0d1e2f3a4b5c Version: $LATEST": "3f2a1b4c-1d2e-4f5a-8b9c-0d1e2f3a4b5c",
		"user 3f2a1b4c-1d2e-4f5a-8b9c-0d1e2f3a4b5c logged in":                    "3f2a1b4c-1d2e-4f5a-8b9c-0d1e2f3a4b5c",
		"GET /health 200": "",
	} {
		if got := RequestID(in); got != want {
			t.Errorf("RequestID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStreamParts(t *testing.T) {
	if c, k := Container("ecs/app/4b8d0e7f"), Task("ecs/app/4b8d0e7f"); c != "app" || k != "4b8d0e7f" {
		t.Errorf("got %q %q", c, k)
	}
	if c := Container("instance/abc"); c != "" {
		t.Errorf("got %q", c)
	}
}

func TestSources(t *testing.T) {
	in := []Source{{Group: "/a"}, {}, {Group: "/a"}, {Group: "/b"}}
	if got := Sources(in); len(got) != 2 || got[0].Group != "/a" || got[1].Group != "/b" {
		t.Errorf("got %+v", got)
	}
}

func TestCommand(t *testing.T) {
	got := Command(Source{Group: "/ecs/a", StreamPrefix: "ecs/app/"}, "15m", true, "acme-dev", "")
	want := "aws logs tail /ecs/a --follow --since 15m --log-stream-name-prefix ecs/app/ --profile acme-dev"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	got = Command(Source{Group: "/g", Region: "eu-west-1"}, "1h", true, "acme-dev", "us-east-1")
	if !strings.HasSuffix(got, "--profile acme-dev --region eu-west-1") {
		t.Errorf("the source's region should win: %q", got)
	}
}

func TestCommandFromTime(t *testing.T) {
	got := Command(Source{Group: "/g"}, "2026-05-04T12:00:00Z", false, "acme-prod", "")
	want := "aws logs tail /g --since 2026-05-04T12:00:00Z --profile acme-prod"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
