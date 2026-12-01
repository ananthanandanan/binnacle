package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ananthanandanan/binnacle/internal/inventory"
	"github.com/ananthanandanan/binnacle/internal/logs"
)

// fakeLines are the made-up lines fakeLogs returns, oldest first. The
// request r-0003 has three lines; one line hides an escape code.
func fakeLines() []logs.Line {
	at := func(s int) time.Time { return testNow.Add(time.Duration(s-60) * time.Second) }
	msgs := []string{
		"INFO request_id=r-0001 GET /api/cart started",
		"INFO request_id=r-0001 GET /api/cart 200 12ms",
		"INFO GET /health 200 1ms",
		"INFO request_id=r-0003 POST /api/orders started",
		"WARN request_id=r-0003 database query took 1840ms (slow)",
		"INFO request_id=r-0002 GET /api/products 200 9ms",
		"ERROR request_id=r-0003 POST /api/orders 502 5012ms",
		"INFO \x1b]0;evil title\x07plain text\x1b[2J after",
	}
	var out []logs.Line
	for i, m := range msgs {
		out = append(out, logs.Line{ID: fmt.Sprint("e", i), At: at(i), Stream: "ecs/app/9f3e1c2a", Message: m})
	}
	return out
}

// fakeLogs answers like logs.Read would, with fakeLines. It never calls
// AWS.
func fakeLogs(_ context.Context, _ string, q logs.Query) (logs.Result, error) {
	return logs.Result{Lines: fakeLines()}, nil
}

// onLogs opens the Logs screen of storefront-api.
func onLogs(t *testing.T, a App) App {
	t.Helper()
	a, _ = press(t, a, enter, runes("l"))
	if a.screen != screenLogs {
		t.Fatalf("not on the Logs screen:\n%s", a.View().Content)
	}
	return a
}

func TestLogsShowsLines(t *testing.T) {
	a := onLogs(t, onHome(t))
	view := a.View().Content
	for _, want := range []string{
		"storefront-api › logs", "following", "last 15m", "8 lines",
		"/api/orders 502 5012ms", "ERROR", "WARN",
		"container app", "task 9f3e1c2a",
		"$ aws logs tail /ecs/storefront-api --follow --since 15m",
	} {
		if !strings.Contains(ansiStrip(view), want) {
			t.Errorf("Logs screen is missing %q:\n%s", want, view)
		}
	}
	want := "aws logs tail /ecs/storefront-api --follow --since 15m --log-stream-name-prefix ecs/app/ --profile acme-dev"
	if got := a.logCommands(); len(got) != 1 || got[0] != want {
		t.Errorf("commands: got %q", got)
	}
	// The level word is not shown twice.
	if strings.Contains(view, "INFO  INFO") {
		t.Error("the level is shown twice")
	}
}

func TestLogsCleansEscapeCodes(t *testing.T) {
	a := onLogs(t, onHome(t))
	view := a.View().Content
	if strings.Contains(view, "evil title") || strings.Contains(view, "\x1b]0;") || strings.Contains(view, "\x1b[2J") {
		t.Errorf("an escape code from a log line reached the screen: %q", view)
	}
	if !strings.Contains(view, "plain text after") {
		t.Errorf("the rest of the line is gone:\n%s", view)
	}
}

func TestLogsFitScreen(t *testing.T) {
	a := onLogs(t, onHome(t))
	for _, key := range []string{"", "k", "r", "/"} {
		if key != "" {
			a, _ = press(t, a, runes(key))
		}
		view := a.View().Content
		if h := lipgloss.Height(view); h > 24 {
			t.Errorf("after %q: view is %d lines, more than 24:\n%s", key, h, view)
		}
		for _, l := range strings.Split(view, "\n") {
			if w := lipgloss.Width(l); w > 80 {
				t.Errorf("after %q: line is %d wide, more than 80: %q", key, w, l)
			}
		}
	}
}

func TestLogsFilter(t *testing.T) {
	a := onLogs(t, onHome(t))
	a, _ = press(t, a, runes("/"), runes("5"), runes("0"), runes("2"), enter)
	view := ansiStrip(a.View().Content)
	if !strings.Contains(view, "filter: 502 (1 of 8)") || strings.Contains(view, "/api/cart") {
		t.Errorf("filter did not work:\n%s", view)
	}
	a, _ = press(t, a, esc)
	if strings.Contains(ansiStrip(a.View().Content), "filter:") || a.screen != screenLogs {
		t.Error("esc should clear the filter first")
	}
}

func TestLogsSameRequest(t *testing.T) {
	a := onLogs(t, onHome(t))
	// Up one line from the newest is the 502 line of r-0003.
	a, _ = press(t, a, up, runes("r"))
	view := ansiStrip(a.View().Content)
	if !strings.Contains(view, "request r-0003 (3 of 8)") {
		t.Fatalf("r did not show the request:\n%s", view)
	}
	if strings.Contains(view, "r-0001") || !strings.Contains(view, "database query took") {
		t.Errorf("wrong lines for the request:\n%s", view)
	}
	a, _ = press(t, a, esc)
	if a.screen != screenLogs || strings.Contains(ansiStrip(a.View().Content), "request r-0003 (") {
		t.Error("esc should clear the request first")
	}
	a, _ = press(t, a, esc)
	if a.screen != screenService {
		t.Error("second esc should go back to the Service screen")
	}
}

func TestLogsNoRequest(t *testing.T) {
	a := onLogs(t, onHome(t))
	a, _ = press(t, a, up, up, up, up, up, runes("r")) // the /health line
	if !strings.Contains(a.View().Content, "This line names no request.") {
		t.Errorf("want a note:\n%s", a.View().Content)
	}
}

func TestLogsRange(t *testing.T) {
	var spans []time.Duration
	reading := func(ctx context.Context, p string, q logs.Query) (logs.Result, error) {
		spans = append(spans, q.End.Sub(q.Start).Round(time.Minute))
		return fakeLogs(ctx, p, q)
	}
	a := onLogs(t, onHome(t).WithLogs(reading))
	a, _ = press(t, a, runes("]"), runes("]"), runes("]"), runes("["))
	want := []time.Duration{15 * time.Minute, time.Hour, 24 * time.Hour, time.Hour}
	if fmt.Sprint(spans) != fmt.Sprint(want) {
		t.Errorf("read %v, want %v", spans, want)
	}
	if !strings.Contains(a.View().Content, "last 1h") {
		t.Errorf("range not shown:\n%s", a.View().Content)
	}
}

func TestLogsFollow(t *testing.T) {
	calls := 0
	reading := func(ctx context.Context, p string, q logs.Query) (logs.Result, error) {
		calls++
		r, _ := fakeLogs(ctx, p, q)
		if calls > 1 {
			// A poll reads some lines again, plus one new one.
			r.Lines = append(r.Lines[6:], logs.Line{ID: "new", At: testNow, Message: "INFO a new line"})
		}
		return r, nil
	}
	a := onLogs(t, onHome(t).WithLogs(reading))
	m, cmd := a.Update(logTickMsg{gen: a.logs.gen})
	a = settle(m.(App), cmd)
	if calls != 2 || len(a.logs.lines) != 9 {
		t.Fatalf("calls %d, lines %d; want 2 and 9", calls, len(a.logs.lines))
	}
	if !strings.Contains(a.View().Content, "a new line") {
		t.Errorf("the new line is not shown:\n%s", a.View().Content)
	}
	// A tick from an older screen is ignored.
	m, cmd = a.Update(logTickMsg{gen: a.logs.gen - 1})
	if cmd != nil {
		t.Error("an old tick started a read")
	}
	// f pauses: ticks do nothing.
	a, _ = press(t, m.(App), runes("f"))
	if !strings.Contains(a.View().Content, "paused") {
		t.Error("f did not pause")
	}
	if _, cmd := a.Update(logTickMsg{gen: a.logs.gen}); cmd != nil {
		t.Error("a tick read while paused")
	}
	// esc stops everything.
	a, _ = press(t, a, esc)
	if _, cmd := a.Update(logTickMsg{gen: a.logs.gen}); cmd != nil {
		t.Error("a tick read after leaving the Logs screen")
	}
}

func TestLogsCursorStaysOnLine(t *testing.T) {
	a := onLogs(t, onHome(t))
	a, _ = press(t, a, up, up)
	picked := a.logs.cursorID
	m, _ := a.Update(logsMsg{gen: a.logs.gen, end: testNow, result: logs.Result{Lines: []logs.Line{{ID: "new", At: testNow, Message: "x"}}}})
	if got := m.(App).logs.cursorID; got != picked {
		t.Errorf("cursor moved from %q to %q when a line came in", picked, got)
	}
}

func TestLogsCopy(t *testing.T) {
	a := onLogs(t, onHome(t))
	for _, key := range []string{"y", "c"} {
		a2, cmd := press(t, a, runes(key))
		if cmd == nil || !strings.Contains(a2.View().Content, "Copied the") {
			t.Errorf("%s did not copy:\n%s", key, a2.View().Content)
		}
	}
}

func TestLogsError(t *testing.T) {
	failing := func(context.Context, string, logs.Query) (logs.Result, error) {
		return logs.Result{}, errors.New("AccessDeniedException: logs:FilterLogEvents not allowed")
	}
	a := onLogs(t, onHome(t).WithLogs(failing))
	for _, want := range []string{"Something went wrong", "AccessDeniedException", "esc back"} {
		if !strings.Contains(a.View().Content, want) {
			t.Errorf("error view is missing %q:\n%s", want, a.View().Content)
		}
	}
}

func TestLogsNoSource(t *testing.T) {
	noLogs := func(ctx context.Context, p string, s inventory.Service) (inventory.Detail, error) {
		d, err := fakeDetail(ctx, p, s)
		d.Logs = nil
		return d, err
	}
	a, _ := press(t, onHome(t).WithDetail(noLogs), enter, runes("l"))
	if a.screen != screenService || !strings.Contains(a.View().Content, "cannot tell where this service writes its logs") {
		t.Errorf("want a note on the Service screen:\n%s", a.View().Content)
	}
}

func TestNoLogsMeansNoAWSCall(t *testing.T) {
	a := onHome(t)
	a.logs.read = nil
	a = onLogs(t, a)
	if !strings.Contains(a.View().Content, "reading logs is turned off") {
		t.Errorf("want logs turned off:\n%s", a.View().Content)
	}
}

func TestThousands(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1204: "1,204", 1234567: "1,234,567"} {
		if got := thousands(n); got != want {
			t.Errorf("thousands(%d) = %q, want %q", n, got, want)
		}
	}
}

// ansiStrip removes colors, so tests can look for plain text.
func ansiStrip(s string) string { return ansi.Strip(s) }
