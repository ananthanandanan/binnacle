// Package logs reads a service's log lines from CloudWatch Logs, and finds
// things in them, like the request a line belongs to.
//
// Log lines can hold secrets that an app printed by mistake. Binnacle only
// shows them on screen: it never writes them to a file or sends them
// anywhere else.
package logs

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Source is where one service's logs go: a CloudWatch log group, and
// optionally the start of the stream names inside it.
type Source struct {
	Group        string
	StreamPrefix string // like "ecs/app/" for ECS; "" reads every stream
	Region       string // set when the logs go to another region; "" means the profile's
	Container    string // the ECS container that writes here; "" for App Runner
}

// Sources keeps one of each source, in order, dropping empty ones.
func Sources(in []Source) []Source {
	var out []Source
	seen := map[Source]bool{}
	for _, s := range in {
		if s.Group == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// Line is one log line.
type Line struct {
	ID      string // the event ID, used to skip lines already read
	At      time.Time
	Stream  string
	Message string
}

// Query says which lines to read.
type Query struct {
	Sources    []Source
	Start, End time.Time
	Limit      int // keep at most this many, the newest; 0 means no limit
}

// Result is the lines read, oldest first.
type Result struct {
	Lines []Line
	// More is true when there were more lines than the limit, or than
	// Binnacle was willing to read, so older lines are missing.
	More bool
}

// ReadFunc reads log lines. The real one is Read; the demo and tests use
// made-up ones.
type ReadFunc func(ctx context.Context, profile string, q Query) (Result, error)

// Sort puts lines oldest first, keeping the order of lines with the same
// time.
func Sort(lines []Line) {
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].At.Before(lines[j].At) })
}

// Newest keeps the newest n lines of lines, which must be oldest first.
func Newest(lines []Line, n int) []Line {
	if n <= 0 || len(lines) <= n {
		return lines
	}
	return lines[len(lines)-n:]
}

// Level is how serious a line is, read from its text.
type Level int

const (
	LevelNone Level = iota
	LevelDebug
	LevelInfo
	LevelWarn
	LevelError
)

// levelWords are the words that give a line's level, as whole words, in
// any case. They match plain text ("ERROR ...") and JSON ("level":"error").
var levelWords = []struct {
	re    *regexp.Regexp
	level Level
}{
	{regexp.MustCompile(`(?i)\b(error|err|fatal|panic|critical|exception)\b`), LevelError},
	{regexp.MustCompile(`(?i)\b(warn|warning)\b`), LevelWarn},
	{regexp.MustCompile(`(?i)\binfo\b`), LevelInfo},
	{regexp.MustCompile(`(?i)\b(debug|trace)\b`), LevelDebug},
}

// LevelOf guesses the level of a line from the first 200 characters, where
// loggers put it.
func LevelOf(message string) Level {
	head := message[:min(len(message), 200)]
	for _, w := range levelWords {
		if w.re.MatchString(head) {
			return w.level
		}
	}
	return LevelNone
}

// requestKey finds a request ID written as a key and value, like
// request_id=abc, "requestId":"abc", or x-request-id: abc.
var requestKey = regexp.MustCompile(`(?i)\b(?:x[-_])?(?:request|req|trace|correlation)[-_]?id["']?\s*[:=]\s*["']?([A-Za-z0-9._:-]{4,})`)

// uuid finds a UUID, which many frameworks use as the request ID.
var uuid = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)

// RequestID finds the request a line belongs to: a value named like a
// request ID, or else the first UUID. It is "" if there is none.
func RequestID(message string) string {
	if m := requestKey.FindStringSubmatch(message); m != nil {
		return m[1]
	}
	return uuid.FindString(message)
}

// Container is the container a line came from. ECS names streams
// "prefix/container/task-id"; for other streams it is "".
func Container(stream string) string {
	parts := strings.Split(stream, "/")
	if len(parts) == 3 {
		return parts[1]
	}
	return ""
}

// Task is the short task ID a line came from, from an ECS stream name, or
// "".
func Task(stream string) string {
	parts := strings.Split(stream, "/")
	if len(parts) == 3 {
		return parts[2]
	}
	return ""
}

// Command is the AWS CLI command that reads the same logs, for the
// "Command behind this" line. Binnacle shows it and never runs it. since is
// a span like "15m" or a time like "2026-05-04T12:00:00Z"; follow adds
// --follow, to keep printing new lines.
func Command(s Source, since string, follow bool, profile, region string) string {
	cmd := "aws logs tail " + s.Group
	if follow {
		cmd += " --follow"
	}
	cmd += " --since " + since
	if s.StreamPrefix != "" {
		cmd += " --log-stream-name-prefix " + s.StreamPrefix
	}
	cmd += " --profile " + profile
	if s.Region != "" {
		region = s.Region
	}
	if region != "" {
		cmd += " --region " + region
	}
	return cmd
}
