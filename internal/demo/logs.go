package demo

import (
	"context"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"github.com/ananthanandanan/binnacle/internal/logs"
)

// tick is how often a demo service gets a request. The lines for a tick are
// always the same, so reading the same time twice gives the same lines, like
// real logs.
const tick = 4 * time.Second

// Logs answers like logs.Read would, with made-up lines. It reads newest
// first and stops at the limit, so even 24 hours is quick.
func Logs(_ context.Context, profile string, q logs.Query) (logs.Result, error) {
	if _, ok := accounts[profile]; !ok {
		return logs.Result{}, fmt.Errorf("demo: no logs for profile %s", profile)
	}
	var out logs.Result
	for _, s := range q.Sources {
		var got []logs.Line
		for t := q.End.Truncate(tick); !t.Before(q.Start.Truncate(tick)); t = t.Add(-tick) {
			for _, l := range demoRequest(s, t) {
				if !l.At.Before(q.Start) && l.At.Before(q.End) {
					got = append(got, l)
				}
			}
			if q.Limit > 0 && len(got) >= q.Limit {
				out.More = true
				break
			}
		}
		out.Lines = append(out.Lines, got...)
	}
	logs.Sort(out.Lines)
	if q.Limit > 0 && len(out.Lines) > q.Limit {
		out.Lines = logs.Newest(out.Lines, q.Limit)
		out.More = true
	}
	return out, nil
}

// paths are the made-up endpoints each request may call.
var paths = []string{"GET /api/cart", "GET /api/products", "POST /api/orders", "GET /api/orders/{id}", "POST /api/tickets", "GET /api/invoices"}

// demoRequest is the lines one request writes at time t, newest last.
func demoRequest(s logs.Source, t time.Time) []logs.Line {
	h := fnv.New32a()
	fmt.Fprint(h, s.Group, s.StreamPrefix, t.Unix())
	n := h.Sum32()

	stream := "instance/0a1b2c3d4e5f"
	switch {
	case strings.HasSuffix(s.StreamPrefix, "/"):
		stream = s.StreamPrefix + []string{"9f3e1c2a5b7d", "4b8d0e7f1a2c"}[n%2]
	case s.StreamPrefix != "":
		stream = s.StreamPrefix // one task's stream
	}
	rid := fmt.Sprintf("r-%08x", n)
	path := paths[(n/7)%uint32(len(paths))]
	errorsEvery := uint32(25)
	if strings.Contains(s.Group, "ledger-api") {
		errorsEvery = 4 // the failed demo service
	}

	var msgs []string
	switch {
	case n%5 == 2:
		msgs = []string{"INFO GET /health 200 1ms"}
	case n%errorsEvery == 1:
		msgs = []string{
			"INFO request_id=" + rid + " " + path + " started",
			"ERROR request_id=" + rid + " payment provider did not answer after 5000ms",
			"ERROR request_id=" + rid + " " + path + " 502 5012ms",
		}
	case n%11 == 3:
		msgs = []string{
			"INFO request_id=" + rid + " " + path + " started",
			"WARN request_id=" + rid + " database query took 1840ms (slow)",
			"INFO request_id=" + rid + " " + path + " 200 1903ms",
		}
	default:
		ms := 8 + n%40
		msgs = []string{
			"INFO request_id=" + rid + " " + path + " started",
			fmt.Sprintf("INFO request_id=%s %s 200 %dms", rid, path, ms),
		}
	}
	var out []logs.Line
	for i, m := range msgs {
		out = append(out, logs.Line{
			ID:      fmt.Sprintf("%s-%d-%d", rid, t.Unix(), i),
			At:      t.Add(time.Duration(i*150+int(n%90)) * time.Millisecond),
			Stream:  stream,
			Message: m,
		})
	}
	return out
}
