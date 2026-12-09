package demo

import (
	"context"
	"errors"
	"time"

	"github.com/ananthanandanan/binnacle/internal/cost"
	"github.com/ananthanandanan/binnacle/internal/risks"
)

// Scans answers like risks.Scans would. Storefront's API has critical
// findings in every environment, Ledger's high ones; Helpdesk's image was
// never scanned. The rest are clean.
func Scans(_ context.Context, profile string, images []string) (map[string]risks.Scan, error) {
	if _, ok := accounts[profile]; !ok {
		return nil, errors.New("demo: no images for profile " + profile)
	}
	out := map[string]risks.Scan{}
	for _, image := range images {
		_, _, repo, _, _, ok := risks.ECRImage(image)
		if !ok {
			continue
		}
		switch repo {
		case "storefront-api":
			out[image] = risks.Scan{Critical: 2, High: 11, Medium: 30}
		case "ledger-api":
			out[image] = risks.Scan{High: 4, Medium: 9}
		case "helpdesk-api":
			out[image] = risks.Scan{NotScanned: true}
		default:
			out[image] = risks.Scan{Medium: 3}
		}
	}
	return out, nil
}

// demoCost is each environment's cost by AWS service: this month so far
// and last month, in dollars.
var demoCost = map[string][]cost.Line{
	"dev": {
		{Service: "Amazon Relational Database Service", ThisMonth: 18.40, LastMonth: 61.02},
		{Service: "Amazon Elastic Container Service", ThisMonth: 9.75, LastMonth: 33.10},
		{Service: "AWS App Runner", ThisMonth: 4.12, LastMonth: 15.80},
		{Service: "Amazon CloudWatch", ThisMonth: 1.90, LastMonth: 6.44},
		{Service: "AWS Secrets Manager", ThisMonth: 0.85, LastMonth: 2.40},
	},
	"staging": {
		{Service: "Amazon Relational Database Service", ThisMonth: 24.10, LastMonth: 80.55},
		{Service: "Amazon Elastic Container Service", ThisMonth: 14.30, LastMonth: 45.00},
		{Service: "AWS App Runner", ThisMonth: 11.05, LastMonth: 38.20},
		{Service: "Elastic Load Balancing", ThisMonth: 4.20, LastMonth: 16.74},
		{Service: "Amazon CloudWatch", ThisMonth: 2.60, LastMonth: 8.91},
		{Service: "AWS Secrets Manager", ThisMonth: 1.20, LastMonth: 3.60},
	},
	"prod": {
		{Service: "Amazon Relational Database Service", ThisMonth: 96.30, LastMonth: 351.80},
		{Service: "Amazon Elastic Container Service", ThisMonth: 58.75, LastMonth: 204.15},
		{Service: "AWS App Runner", ThisMonth: 31.40, LastMonth: 112.60},
		{Service: "Elastic Load Balancing", ThisMonth: 8.90, LastMonth: 33.48},
		{Service: "Amazon CloudWatch", ThisMonth: 6.10, LastMonth: 21.00},
		{Service: "Amazon Simple Storage Service", ThisMonth: 3.05, LastMonth: 11.90},
		{Service: "AWS Secrets Manager", ThisMonth: 1.60, LastMonth: 4.80},
		{Service: "AWS Key Management Service", ThisMonth: 1.00, LastMonth: 3.00},
	},
}

// Cost answers like cost.Read would, with made-up numbers.
func Cost(_ context.Context, profile string, now time.Time) (cost.Report, error) {
	if _, ok := accounts[profile]; !ok {
		return cost.Report{}, errors.New("demo: no cost for profile " + profile)
	}
	_, this, end := cost.Period(now)
	r := cost.Report{Unit: "USD", From: this, To: end}
	for _, env := range envsOf(profile) {
	lines:
		for _, l := range demoCost[env] {
			for i := range r.Lines {
				if r.Lines[i].Service == l.Service {
					r.Lines[i].ThisMonth += l.ThisMonth
					r.Lines[i].LastMonth += l.LastMonth
					continue lines
				}
			}
			r.Lines = append(r.Lines, l)
		}
	}
	r.Sort()
	return r, nil
}
