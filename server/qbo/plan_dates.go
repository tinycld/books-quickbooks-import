package qbo

import "fmt"

const (
	msgClosedF = "The books are closed through %s."
	msgAsOfF   = "The file is as of %s; the starting date is %s."
)

// closedProblem is the Error of an opening balance or an opening stock when
// the starting date is on or before the Books close date, or "". Dates are
// YYYY-MM-DD text, so they compare as text.
func (r *run) closedProblem() string {
	closeDate := r.req.Snapshot.CloseDate
	if closeDate != "" && r.req.Date <= closeDate {
		return fmt.Sprintf(msgClosedF, closeDate)
	}
	return ""
}

// dateProblem is the Error of every row of a Trial Balance or an Inventory
// Valuation Summary whose as-of day is asOf ("" for a file with no as-of
// title), or "" when the file may be imported on the starting date.
func (r *run) dateProblem(asOf string) string {
	if closed := r.closedProblem(); closed != "" {
		return closed
	}
	if asOf != "" && asOf != r.req.Date {
		return fmt.Sprintf(msgAsOfF, asOf, r.req.Date)
	}
	return ""
}
