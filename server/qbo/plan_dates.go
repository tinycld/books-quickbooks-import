package qbo

import "fmt"

const (
	msgClosedF = "The books are closed through %s."
	msgAsOfF   = "The file is as of %s; the starting date is %s."
)

// closedProblem is the Error of an opening balance or an opening stock when
// its day is on or before the Books close date, or "": the starting date, or
// with Include history on the opening day (spec 10.1.4). Dates are YYYY-MM-DD
// text, so they compare as text.
func (r *run) closedProblem() string {
	closeDate := r.req.Snapshot.CloseDate
	day := r.req.Date
	if r.openingDay != "" {
		day = r.openingDay
	}
	if closeDate != "" && day <= closeDate {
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
	return r.asOfProblem(asOf)
}

// asOfProblem is the Error of every row of a report whose as-of day is asOf
// ("" for a file with no as-of title) when it is not the starting date, or "".
func (r *run) asOfProblem(asOf string) string {
	if asOf != "" && asOf != r.req.Date {
		return fmt.Sprintf(msgAsOfF, asOf, r.req.Date)
	}
	return ""
}
