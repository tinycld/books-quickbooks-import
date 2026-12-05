package qbo

import (
	"fmt"
	"sort"
	"time"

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
	// detailRetainedF and noteNoRetainedF give N of spec 10.3 case c and
	// FY1. The spec gives no text for the note: it is the plan's.
	detailRetainedF = "Less %s, the income of the period before %s, which the history brings."
	noteNoRetainedF = "No Retained earnings account in the Trial Balance: %s, the income of the period before %s, stays in Opening Balance Equity."
	// detailRetainedEarlyF gives earlyIncome and FY1 on the Retained earnings
	// row (controller ruling, Task 22 fix round 1). The spec gives no text:
	// it is the plan's.
	detailRetainedEarlyF = "Less %s, the income of the invoices and bills dated before %s, which the import brings."
	// detailEarlyDocsF is the detail of a clearing line of spec 10.4.4 in
	// the income and expenses entry: the count of the documents and FY1.
	detailEarlyDocsF = "%d invoices and bills dated before %s, the first day of the fiscal year."
	// msgEarlyDocsOpeningHeldF holds the opening balance entry, and with it the
	// income and expenses entry, while a document row dated before FY1 is an
	// Error (earlyDocsFailed), in each fiscal case (controller rulings, Task
	// 16 fix round 1 and Task 22 fix round 2). %s is FY1.
	msgEarlyDocsOpeningHeldF = "An invoice or bill dated before %s has an error, so the opening balance entry is not written. Correct the rows of the A/R Aging Detail and A/P Aging Detail files that have errors, then import again."
	// msgEarlyDocsHeldF is the Error, in the same hold, of the rows whose
	// amounts belong to the income and expenses entry when the run plans that
	// entry: its income and expense rows and the clearing rows of rule 8
	// (controller rulings 61 and 63, Task 16 fix round 1; Task 22 fix round
	// 3). %s is FY1.
	msgEarlyDocsHeldF = "An invoice or bill dated before %s has an error, so the income and expenses entry is not written. Correct the rows of the A/R Aging Detail and A/P Aging Detail files that have errors, then import again."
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

// fiscalYearStart is the first day of the fiscal year that holds day, a
// YYYY-MM-DD text, for a fiscal year that starts on the first day of month;
// a month that is not 1 to 12 reads as 1. Every caller passes a day that the
// request check validated, so another text is a bug and panics.
func fiscalYearStart(day string, month int) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(fmt.Sprintf("fiscalYearStart: %q is not a YYYY-MM-DD day", day))
	}
	if month < 1 || month > 12 {
		month = 1
	}
	year := t.Year()
	if int(t.Month()) < month {
		year--
	}
	return fmt.Sprintf("%04d-%02d-01", year, month)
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
// and kept; nil without the file. The read leaves hasIncomeExpenses as it
// was: only case b of spec 10.3 brings an income and expenses entry, and
// deriveIncome sets it from the derived amounts.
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
	for _, problem := range []string{r.dateProblem(s.table.AsOf), r.unreadProblem} {
		if problem != "" {
			setRows(rows, api.StatusError, problem, "")
			return
		}
	}
	// The guard was set only with no other balances Error (openingLinesDiffer).
	// An early document that is an Error now can have it from a transaction
	// that the guard holds, so the guard's Error comes first: after the void,
	// the next run shows any Error that remains.
	if r.openingLinesDiffer {
		setRows(rows, api.StatusError, msgOpeningLinesDiffer, "")
		return
	}
	// planHistoryOpening runs after the open rows are final.
	fy1 := r.fiscalYearOne()
	incomeHeld := ""
	if r.balancesProblem == "" && r.earlyDocsFailed(fy1) {
		r.balancesProblem = fmt.Sprintf(msgEarlyDocsOpeningHeldF, fy1)
		if r.incomeInRun() {
			// The rows of the held income and expenses entry, the clearing
			// rows of rule 8 too, keep the text of ruling 61.
			incomeHeld = fmt.Sprintf(msgEarlyDocsHeldF, fy1)
			rows = append(append([]*balanceRow{}, rows...), r.earlyDocRows(fy1)...)
		}
	}
	if r.balancesProblem != "" {
		r.failBalances(rows, incomeHeld)
		return
	}
	if r.foreignOpening() {
		setRows(rows, api.StatusError, msgHistoryForeignOpening, "")
		return
	}
	fiscal := r.fiscalCase()
	rows = append(append([]*balanceRow{}, rows...), r.deriveOpening(rows, fiscal)...)
	if fiscal == incomeAfterFiscalStart {
		// The lines go in with the other rows, so no entry is built twice.
		rows = append(rows, r.earlyDocRows(fy1)...)
	}
	// Only in case b does the history bring an income and expenses entry.
	income := r.planOpeningEntries(rows, r.openingDay, fiscal == incomeAfterFiscalStart)
	if fiscal == incomeAfterFiscalStart {
		r.incomePart = income
	}
}

// The cases of spec 10.3, by the history start and FY1, the first day of the
// fiscal year that holds the Starting date.
const (
	// incomeAtFiscalStart: the history start is FY1. The Trial Balance's
	// income and expenses are those of the period: each row is checked.
	incomeAtFiscalStart = iota
	// incomeAfterFiscalStart: the fiscal year started before the period; the
	// part before the period comes in the income and expenses entry.
	incomeAfterFiscalStart
	// incomeBeforeFiscalStart: the period holds the whole fiscal year; the
	// history brings the income and expenses.
	incomeBeforeFiscalStart
)

// fiscalYearOne is FY1: the first day of the fiscal year that holds the
// Starting date.
func (r *run) fiscalYearOne() string {
	return fiscalYearStart(r.req.Date, r.req.Snapshot.FiscalYearStartMonth)
}

// incomeInRun is true when the run would plan the income and expenses entry
// (planOpeningEntries): case b of spec 10.3, with the switch on, and neither
// a posted entry of its own nor opening balances that are not the history's
// in Books.
func (r *run) incomeInRun() bool {
	snap := r.req.Snapshot
	if r.fiscalCase() != incomeAfterFiscalStart || !r.req.IncomeAndExpenses || r.foreignOpening() {
		return false
	}
	incomeDraft := snap.IncomeExpensesID != "" && snap.IncomeExpensesStatus == "draft"
	return incomeDraft || !snap.IncomeExpensesEntry
}

// fiscalCase is the case of spec 10.3 of the run.
func (r *run) fiscalCase() int {
	fy1 := r.fiscalYearOne()
	switch {
	case r.historyStart == fy1:
		return incomeAtFiscalStart
	case r.historyStart > fy1:
		return incomeAfterFiscalStart
	}
	return incomeBeforeFiscalStart
}

// deriveOpening sets the amount of each balance sheet row to its line in the
// opening balance entry, and treats each income and expense row by the
// fiscal case (deriveIncome). It answers a row with number 0 for each balance
// sheet account that the period or openingLess moves and the file does not
// list (QuickBooks leaves an account with no balance out of the Trial
// Balance), and in cases a and b for each income and expense account that
// the period moves and the file does not list, in the order of their full
// names.
func (r *run) deriveOpening(rows []*balanceRow, fiscal int) []*balanceRow {
	sums := r.periodSums()
	// In case c the history brings income before FY1 that QuickBooks holds in
	// Retained earnings, and in case b the documents before the history start
	// dated before FY1 do: that account's opening is less by it.
	fy1 := r.fiscalYearOne()
	before, early := r.retainedLess(fiscal)
	// retained is true once a Retained earnings row has N; retainedInFile is
	// true when the file lists the account at all, an Error row too, whose
	// Error blocks the entry.
	retained, retainedInFile := false, false
	inFile := map[string]bool{}
	for _, b := range rows {
		if !b.found {
			continue
		}
		inFile[b.account.id] = true
		isRetained := b.account.detail == detailRetainedEarnings
		retainedInFile = retainedInFile || isRetained
		if b.status == api.StatusError && !b.hasInactive {
			continue
		}
		if b.hasInactive {
			// The cutover's Error; here the fiscal case and the derived line
			// decide.
			b.amount = b.inactiveAmount
		}
		if b.incomeExpenses {
			r.deriveIncome(b, sums[b.account.id], fiscal)
			continue
		}
		if !isRetained || retained {
			r.deriveRow(b, sums[b.account.id], 0)
			continue
		}
		retained = true
		r.deriveRow(b, sums[b.account.id], before+early)
		if before != 0 {
			b.detail += " " + fmt.Sprintf(detailRetainedF, centsText(before), fy1)
		}
		if early != 0 {
			b.detail += " " + fmt.Sprintf(detailRetainedEarlyF, centsText(early), fy1)
		}
	}
	if before != 0 && !retainedInFile {
		r.note(fmt.Sprintf(noteNoRetainedF, centsText(before), fy1))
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
		if !ok {
			continue
		}
		b := &balanceRow{name: account.fullName, account: account, found: true}
		switch {
		case balanceSheetTypes[account.typ]:
			r.deriveRow(b, sums[id], 0)
		case sums[id] != 0 && fiscal != incomeBeforeFiscalStart:
			b.incomeExpenses = true
			r.deriveIncome(b, sums[id], fiscal)
		default:
			continue
		}
		missing = append(missing, b)
	}
	sort.Slice(missing, func(i, j int) bool { return missing[i].name < missing[j].name })
	return missing
}

// earlyDocRows answers, in case b of spec 10.3, a row with number 0 for each
// side that has documents before the history start (spec 10.4.4) dated
// before fy1 that are not an Error: the line of the income and expenses entry
// on the side's clearing account, the reverse of their clearing lines in the
// party entries. The party entry is dated the opening day, in the fiscal
// year, but the document its own day, before it: without this line the
// fiscal year shows a clearing balance that QuickBooks does not.
func (r *run) earlyDocRows(fy1 string) []*balanceRow {
	var out []*balanceRow
	for _, side := range openSides {
		sum, count := r.earlyDocs(side, fy1)
		if sum == 0 {
			continue
		}
		// A problem of the clearing account is the Error of each row before
		// the history start (matchEarly), and such rows do not count here, so
		// the problem is already shown on them.
		clearing, _ := r.clearingAccount(side.clearing)
		line := side.signedLine(clearing, -sum)
		out = append(out, &balanceRow{
			name: clearing.fullName, account: clearing, found: true, incomeExpenses: true,
			amount: line.Debit - line.Credit, status: api.StatusReady,
			detail: fmt.Sprintf(detailEarlyDocsF, count, fy1),
		})
		r.hasIncomeExpenses = true
	}
	return out
}

// earlyDocs is the sum of the Open balance and the count of the side's
// documents before the history start (spec 10.4.4) dated before fy1 that are
// not an Error.
func (r *run) earlyDocs(side *openSide, fy1 string) (sum int64, count int) {
	for _, o := range r.openRowsOf(side) {
		if o.early && o.status != api.StatusError && o.day < fy1 {
			sum += o.open
			count++
		}
	}
	return sum, count
}

// earlyIncome is the income, credits less debits in cents, that the
// documents of earlyDocs post in Books on their own days, before fy1: each
// invoice's amount is a credit on the open invoices clearing account, each
// bill's a debit on the unpaid bills one. Books' balance sheet adds the
// income of the years before the as-of day's fiscal year to Retained
// earnings (../books/server/report_balance_sheet.go balanceSheetSpec), and
// the Trial Balance's Retained earnings holds it already, so in case b, where
// the party entries are in FY1, the opening line of that account is less by
// it (retainedLess).
func (r *run) earlyIncome(fy1 string) int64 {
	var n int64
	for _, side := range openSides {
		sum, _ := r.earlyDocs(side, fy1)
		line := side.signedLine(accountRef{}, -sum)
		n += line.Credit - line.Debit
	}
	return n
}

// retainedLess is what the opening line of the Retained earnings account is
// less by: N of spec 10.3 case c (before) and, in case b, earlyIncome
// (early). In cases a and c the opening day is before fy1: the party entries,
// dated that day, take the documents' clearing amounts back out in the same
// years before fy1, so Books' Retained earnings gets none of their income.
func (r *run) retainedLess(fiscal int) (before, early int64) {
	fy1 := r.fiscalYearOne()
	switch fiscal {
	case incomeBeforeFiscalStart:
		before = r.incomeBefore(fy1)
	case incomeAfterFiscalStart:
		early = r.earlyIncome(fy1)
	}
	return before, early
}

// earlyDocsFailed is true while a document row dated before fy1, or whose
// date is not read, is an Error, on either side, whatever its party. Such a
// row is (or, once corrected, becomes) a row before the history start (spec
// 10.4.4) whose clearing line is not in the income and expenses entry, and
// once the user corrects the row the entry is in Books: the next run would
// never write the line, and the fiscal year would keep a clearing balance
// that QuickBooks does not show. In each case the opening balance entry
// would hold the document's balance in Accounts receivable or payable, so the
// corrected row's party entry would be refused (msgPartyAfterOpening), and
// in case b its Retained earnings line would hold the document's income,
// which Books counts again from the document. So both entries wait for the
// correction. A row whose only Error is a stock follow-on (stockFollow) does
// not count: the Trial Balance's opening stock holds the item's stock, and the
// row keeps its Error and its transaction stays held (spec 10.4.9).
func (r *run) earlyDocsFailed(fy1 string) bool {
	for _, side := range openSides {
		for _, o := range r.openRowsOf(side) {
			if o.document && (o.day == "" || o.day < fy1) && o.status == api.StatusError && !o.stockFollow {
				return true
			}
		}
	}
	return false
}

// deriveIncome treats an income or expense row by the fiscal case (spec
// 10.3), its amount being the Trial Balance's (0 for a row with number 0) and
// period the period's. In case a the two must agree. In case b the row's
// amount becomes its line in the income and expenses entry, the Trial Balance
// less the period, as deriveRow sets a balance sheet row. In case c the
// history brings the balance.
func (r *run) deriveIncome(b *balanceRow, period int64, fiscal int) {
	r.judgeIncome(b, period, fiscal)
	if fiscal == incomeAfterFiscalStart && b.amount != 0 {
		r.hasIncomeExpenses = true
	}
}

// judgeIncome is deriveIncome with no effect on the run.
func (r *run) judgeIncome(b *balanceRow, period int64, fiscal int) {
	switch fiscal {
	case incomeAtFiscalStart:
		if period != b.amount {
			b.status, b.reason = api.StatusError, fmt.Sprintf(msgHistoryBalanceF, amountText(period), amountText(b.amount))
			return
		}
		b.status, b.reason = api.StatusSkipped, reasonHistoryBalance
	case incomeAfterFiscalStart:
		r.deriveRow(b, period, 0)
	default:
		b.status, b.reason = api.StatusSkipped, reasonHistoryBalance
	}
}

// incomeBefore is N of spec 10.3 case c: the credits less the debits of the
// lines on income and expense accounts of the transactions of the sums dated
// before fy1, in cents.
func (r *run) incomeBefore(fy1 string) int64 {
	var n int64
	for _, e := range r.history {
		if !r.inSums(e) || e.Block.Day >= fy1 {
			continue
		}
		for _, line := range e.Lines {
			if !balanceSheetTypes[line.account.typ] {
				n += line.Credit - line.Debit
			}
		}
	}
	return n
}

// deriveRow sets the detail of a balance sheet row to its opening balance,
// the row's amount (debit less credit; 0 for a row with both cells blank)
// less the period's, and its amount to the line of the entry: that opening
// balance plus retained (N of spec 10.3 case c on the Retained earnings row,
// else 0; the caller adds its sentence to the detail) less openingLess. A row
// with no line is Skipped (spec 10.2.2), and a line on an account that is
// inactive in Books is an Error: Books refuses the post
// (../books/server/posting.go:219).
func (r *run) deriveRow(b *balanceRow, period, retained int64) {
	opening := b.amount - period
	b.detail = fmt.Sprintf(detailDerivedF, amountText(b.amount), amountText(period), amountText(opening))
	b.amount = opening + retained - r.openingLess[b.account.id]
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
