// Package cost reads what an AWS account costs, by AWS service, for this
// month so far and last month.
//
// Cost Explorer bills every call: ce:GetCostAndUsage costs $0.01. So the
// app reads cost only when the user asks and says yes to that price, makes
// one call, and keeps the answer until it quits.
package cost

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/aws/smithy-go"
)

// Price is what AWS bills for one ce:GetCostAndUsage call, in dollars.
const Price = 0.01

// Line is one AWS service's cost.
type Line struct {
	Service   string
	ThisMonth float64
	LastMonth float64
}

// Report is the account's cost, by AWS service, most this month first.
type Report struct {
	Lines []Line
	Unit  string // like USD
	// From is the first day of this month; To is the day the numbers run
	// to (not included), today.
	From, To time.Time
	// Partial is true when Cost Explorer had more to say than one page.
	// The rest is not read, since each page is another paid call.
	Partial bool
}

// Totals is the sum of this month and last month.
func (r Report) Totals() (this, last float64) {
	for _, l := range r.Lines {
		this += l.ThisMonth
		last += l.LastMonth
	}
	return this, last
}

// Sort puts the lines in order: most this month first, then most last
// month, then by name.
func (r Report) Sort() {
	sort.SliceStable(r.Lines, func(i, j int) bool {
		a, b := r.Lines[i], r.Lines[j]
		if a.ThisMonth != b.ThisMonth {
			return a.ThisMonth > b.ThisMonth
		}
		if a.LastMonth != b.LastMonth {
			return a.LastMonth > b.LastMonth
		}
		return a.Service < b.Service
	})
}

// ReadFunc reads a profile's cost. The real one is Read; the demo and tests
// use made-up ones.
type ReadFunc func(ctx context.Context, profile string, now time.Time) (Report, error)

// Period is the dates one call asks for: from the first day of last month
// to today (not included). It holds last month and this month so far.
func Period(now time.Time) (start, thisMonth, end time.Time) {
	y, m, d := now.UTC().Date()
	end = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	thisMonth = time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	start = thisMonth.AddDate(0, -1, 0)
	return start, thisMonth, end
}

// Why says in plain words why cost could not be read, when AWS said why.
// It is "" for other errors.
func Why(err error) string {
	var api smithy.APIError
	if !errors.As(err, &api) {
		return ""
	}
	switch api.ErrorCode() {
	case "AccessDeniedException", "AccessDenied", "UnauthorizedOperation":
		return "This login is not allowed to read cost. It needs ce:GetCostAndUsage, which is often given only to billing roles or the management account."
	case "DataUnavailableException":
		return "Cost Explorer has no data for this account yet. It must be turned on once in the Billing console, and data takes about a day to appear."
	case "OptInRequired":
		return "Cost Explorer is not turned on for this account. It is turned on once in the Billing console."
	}
	return ""
}
