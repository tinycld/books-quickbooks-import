package qbo

import (
	"fmt"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The history start (spec 10.1): with Include history on, the period of the
// history is from the history start through the Starting date. A record
// before it is Skipped; the opening entries are dated the opening day, the
// day before it.

const (
	reasonBeforeStart    = "before the history start"
	msgHistoryStartDayF  = "The history start is not a day: %q."
	msgHistoryStartLateF = "The history start %s is after the starting date %s."
)

// historyStartOf is the history start of a request: "" with Include history
// off, else the day of the field. An error refuses the request.
func historyStartOf(req api.PlanRequest) (string, error) {
	if !req.History || req.HistoryStart == "" {
		return "", nil
	}
	start, ok := ParseDay(req.HistoryStart, api.FormatISO)
	if !ok {
		return "", fmt.Errorf(msgHistoryStartDayF, req.HistoryStart)
	}
	if start > req.Date {
		return "", fmt.Errorf(msgHistoryStartLateF, start, req.Date)
	}
	return start, nil
}

// setPeriod gives the run its history start and opening day. Until part 5
// Task 27b the app sends no history start: a history request with none
// starts on the first day of the Journal (the earliest transaction), so the
// whole Journal through the Starting date is the period, as before. Task 27b
// removes this branch and refuses "".
func (r *run) setPeriod(start string) {
	if !r.req.History {
		return
	}
	if start == "" && len(r.journals) > 0 {
		start = r.journals[0].first
	}
	if start == "" {
		return
	}
	r.historyStart, r.openingDay = start, addDays(start, -1)
}

// inPeriod is true for a day from the history start through the Starting
// date.
func (r *run) inPeriod(day string) bool {
	return day != "" && r.historyStart <= day && day <= r.req.Date
}

// inSums is true for a transaction whose lines count in the sums of the
// period (spec 10.2.1, history spec 13.3.4): it is in the period and the plan
// read its lines, so it is Ready, Skipped as existing, or an Error other than
// one of reading it. An entry dated the opening day is never in the sums.
func (r *run) inSums(e *historyEntry) bool {
	return r.inPeriod(e.Block.Day) && len(e.Out) > 0
}
