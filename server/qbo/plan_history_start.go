package qbo

import (
	"fmt"
	"sort"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The history start (spec 10.1): with Include history on, the period of the
// history is from the history start through the Starting date. A record
// before it is Skipped; the opening entries are dated the opening day, the
// day before it.

const (
	reasonBeforeStart        = "before the history start"
	msgHistoryStartDayF      = "The history start is not a day: %q."
	msgHistoryStartLateF     = "The history start %s is after the starting date %s."
	msgHistoryUnread         = "A transaction of the period has an error in the Journal, so the balances at the history start are not known. Correct the Journal rows that have errors, then import again."
	msgHistoryForeignOpening = "Books has opening balances already. A history import needs a book with no opening balances."
	noteNoTrialBalanceF      = "No Trial Balance: Books gets no balances at the history start. Add the Trial Balance report as of %s."
	detailDerivedF           = "Trial Balance %s, less the period's %s: opening balance %s."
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

// periodSums is the debits less the credits of each account over the
// transactions of the sums, in cents, by account id. It reads the lines as
// the Journal gives them: a line that an open invoice or a stock row moved to
// a clearing account still counts on its own account, whose balance the
// Trial Balance holds.
func (r *run) periodSums() map[string]int64 {
	sums := map[string]int64{}
	for _, e := range r.history {
		if !r.inSums(e) {
			continue
		}
		for _, line := range e.Lines {
			sums[line.account.id] += line.Debit - line.Credit
		}
	}
	return sums
}

// checkUnread sets unreadProblem when a transaction of the period, or one
// whose date is not read, is an Error of its own reading (spec 10.2.8): its
// lines are not in periodSums, so an opening balance would hold its amount,
// and the run that writes it after the user corrects the row would bring the
// amount a second time. It runs right after planHistory, when every Error is
// one of reading.
func (r *run) checkUnread() {
	for _, e := range r.history {
		if e.status == api.StatusError && len(e.Out) == 0 && (e.Block.Day == "" || r.inPeriod(e.Block.Day)) {
			r.unreadProblem = msgHistoryUnread
			return
		}
	}
}

// foreignOpening is true when Books has an opening balance entry that is not
// the history's own (spec 10.2.7): the period would bring its balances a
// second time.
func (r *run) foreignOpening() bool {
	return r.booksHasOpeningEntry() && !r.isOwnOpening(r.openingDay)
}

// historyBalanceRows is the rows of the Trial Balance of a history, read once
// and kept; nil without the file. The rows bring no income and expenses
// entry, so the read leaves hasIncomeExpenses as it was.
func (r *run) historyBalanceRows() []*balanceRow {
	if r.balanceRows != nil {
		return r.balanceRows
	}
	s, ok := r.sheets[api.KindBalances]
	if !ok {
		return nil
	}
	saved := r.hasIncomeExpenses
	r.balanceRows = readBalanceRows(r, s)
	r.hasIncomeExpenses = saved
	return r.balanceRows
}

// planHistoryOpening plans the opening balance entry of a history (spec
// 10.2), dated the opening day: each balance sheet account opens at its Trial
// Balance amount less the lines of the period. It adds the rows of the
// Trial Balance.
func planHistoryOpening(r *run) {
	s, ok := r.sheets[api.KindBalances]
	if !ok {
		r.note(fmt.Sprintf(noteNoTrialBalanceF, r.req.Date))
		return
	}
	// The kept rows hold the Trial Balance amounts for the other planners;
	// the entry gets copies with the lines.
	rows := copyRows(r.historyBalanceRows())
	defer func() {
		for _, b := range rows {
			r.addRow(api.KindBalances, rowOf(b.row, b.name, detailOf(b), b.status, b.reason))
		}
	}()
	for _, problem := range []string{r.dateProblem(s.table.AsOf), r.unreadProblem, r.balancesProblem} {
		if problem != "" {
			setRows(rows, api.StatusError, problem, "")
			return
		}
	}
	if r.foreignOpening() {
		setRows(rows, api.StatusError, msgHistoryForeignOpening, "")
		return
	}
	rows = append(append([]*balanceRow{}, rows...), r.deriveOpening(rows)...)
	// Spec 10.3 is Task 14: until then the history brings no income and
	// expenses entry.
	r.planOpeningEntries(rows, r.openingDay, false)
}

// deriveOpening sets the amount of each balance sheet row to its line in the
// opening balance entry, and makes each income and expense row Skipped: the
// history brings those. It answers a row with number 0 for each balance sheet
// account that the period or openingLess moves and the file does not list
// (QuickBooks leaves an account with no balance out of the Trial Balance), in
// the order of their full names.
func (r *run) deriveOpening(rows []*balanceRow) []*balanceRow {
	sums := r.periodSums()
	inFile := map[string]bool{}
	for _, b := range rows {
		if !b.found {
			continue
		}
		inFile[b.account.id] = true
		switch {
		case b.hasInactive && !b.incomeExpenses:
			// The cutover's Error; here the derived line decides.
			b.amount = b.inactiveAmount
			r.deriveRow(b, sums[b.account.id])
		case b.status == api.StatusError:
		case b.incomeExpenses:
			b.status, b.reason = api.StatusSkipped, reasonHistoryBalance
		default:
			r.deriveRow(b, sums[b.account.id])
		}
	}
	moved := map[string]bool{}
	for id, cents := range sums {
		moved[id] = moved[id] || cents != 0
	}
	for id, cents := range r.openingLess {
		moved[id] = moved[id] || cents != 0
	}
	var missing []*balanceRow
	for id, isMoved := range moved {
		if !isMoved || inFile[id] {
			continue
		}
		account, ok := r.accountsByID[id]
		if !ok || !balanceSheetTypes[account.typ] {
			continue
		}
		b := &balanceRow{name: account.fullName, account: account, found: true}
		r.deriveRow(b, sums[id])
		missing = append(missing, b)
	}
	sort.Slice(missing, func(i, j int) bool { return missing[i].name < missing[j].name })
	return missing
}

// deriveRow sets the detail of a balance sheet row to its opening balance,
// the row's amount (debit less credit; 0 for a row with both cells blank)
// less the period's, and its amount to the line of the entry: that opening
// balance less openingLess. A row with no line is Skipped (spec 10.2.2), and
// a line on an account that is inactive in Books is an Error: Books refuses
// the post (../books/server/posting.go:219).
func (r *run) deriveRow(b *balanceRow, period int64) {
	opening := b.amount - period
	b.detail = fmt.Sprintf(detailDerivedF, amountText(b.amount), amountText(period), amountText(opening))
	b.amount = opening - r.openingLess[b.account.id]
	switch {
	case b.amount == 0:
		b.status, b.reason = api.StatusSkipped, reasonNoBalance
	case b.account.inactive:
		b.status, b.reason = api.StatusError, fmt.Sprintf(msgInactiveF, b.name)
	default:
		b.status, b.reason = api.StatusReady, ""
	}
}

// copyRows is a copy of each row, so a change leaves rows as they are.
func copyRows(rows []*balanceRow) []*balanceRow {
	out := make([]*balanceRow, len(rows))
	for i, b := range rows {
		c := *b
		out[i] = &c
	}
	return out
}
