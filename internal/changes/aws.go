package changes

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudtrail"
	cttypes "github.com/aws/aws-sdk-go-v2/service/cloudtrail/types"

	"github.com/ananthanandanan/binnacle/internal/awscfg"
)

// Read reads one page of write actions with cloudtrail:LookupEvents. It is
// read-only and free. CloudTrail allows about 2 of these calls a second per
// account and region, so Read makes one call and the screen asks for the
// next page only when it is needed.
//
// LookupEvents takes one filter. With no Resource it asks for ReadOnly =
// false, so every event is a write. With a Resource it asks for that
// resource name instead, and drops the read-only events itself; a page may
// then hold fewer than PageSize events, or none, with more to come.
//
// Event history keeps the last 90 days of the profile's region, and new
// events take about 5 to 15 minutes to appear.
func Read(ctx context.Context, profile string, q Query) (Page, error) {
	cfg, err := awscfg.Load(ctx, profile)
	if err != nil {
		return Page{}, err
	}
	in := &cloudtrail.LookupEventsInput{MaxResults: aws.Int32(PageSize)}
	attr := cttypes.LookupAttribute{AttributeKey: cttypes.LookupAttributeKeyReadOnly, AttributeValue: aws.String("false")}
	if q.Resource != "" {
		attr = cttypes.LookupAttribute{AttributeKey: cttypes.LookupAttributeKeyResourceName, AttributeValue: aws.String(q.Resource)}
	}
	in.LookupAttributes = []cttypes.LookupAttribute{attr}
	if q.Next != "" {
		in.NextToken = aws.String(q.Next)
	}
	out, err := cloudtrail.NewFromConfig(cfg).LookupEvents(ctx, in)
	if err != nil {
		return Page{}, err
	}
	page := Page{Next: aws.ToString(out.NextToken)}
	for _, ev := range out.Events {
		if e, ok := fromAWS(ev); ok {
			page.Events = append(page.Events, e)
		}
	}
	return page, nil
}

// fromAWS turns one LookupEvents result into an Event. ok is false for a
// read-only event.
func fromAWS(ev cttypes.Event) (Event, bool) {
	if aws.ToString(ev.ReadOnly) == "true" {
		return Event{}, false
	}
	e, readOnly, err := Parse(aws.ToString(ev.CloudTrailEvent))
	if err == nil && readOnly {
		return Event{}, false
	}
	if err != nil {
		// Keep what the lookup itself says; the request is not read.
		e = Event{ID: aws.ToString(ev.EventId), Action: aws.ToString(ev.EventName), Source: aws.ToString(ev.EventSource)}
	}
	e.At = aws.ToTime(ev.EventTime)
	if e.Name == "" && aws.ToString(ev.Username) != "" {
		e.Name = aws.ToString(ev.Username)
	}
	for _, r := range ev.Resources {
		e.Resources = append(e.Resources, Resource{Type: aws.ToString(r.ResourceType), Name: aws.ToString(r.ResourceName)})
	}
	return e, true
}
