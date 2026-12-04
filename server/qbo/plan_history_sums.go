package qbo

import (
	"fmt"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The check of the open item reports against the Trial Balance (spec 5.4.2):
// a report that does not add to the Trial Balance's Accounts receivable
// (payable) is not as of the Starting date, or the Trial Balance is on cash
// basis. Its party entries and the opening balance entry would be wrong with
// no sign (spec 12.5), so neither is written.

// msgReportSumF is the Error of a side whose report does not add to the Trial
// Balance: the report, the file's sum, the Trial Balance's sum, the account
// label, the Starting date.
const msgReportSumF = "The %s report adds to %s, and the Trial Balance has %s on %s. Export both as of %s, and the Trial Balance on accrual basis."

// checkReportSums sets the sum problem of each side whose file does not add
// to the Trial Balance, and the first of them as the Error of the Trial
// Balance. It runs right after planHistory, before planPartyOpenings: a party
// entry made from a file that disagrees would be written.
func checkReportSums(r *run) {
	s, ok := r.sheets[api.KindBalances]
	if !ok || r.dateProblem(s.table.AsOf) != "" {
		return
	}
	rows := r.historyBalanceRows()
	for _, b := range rows {
		// A row with an Error of its own is in no sum: the sum Error would
		// hide its Error. An inactive account's row is the history's to
		// decide (deriveOpening).
		if b.status == api.StatusError && !b.hasInactive {
			return
		}
	}
	for _, side := range openSides {
		f, ok := r.sheets[side.kind]
		if !ok || r.asOfProblem(f.table.AsOf) != "" {
			continue
		}
		file, balances := r.openSum(side), side.balancesSum(rows)
		if file == balances {
			continue
		}
		problem := fmt.Sprintf(msgReportSumF, side.report, centsText(file), centsText(balances), side.accountLabel, r.req.Date)
		r.sumProblems[side.kind] = problem
		if r.balancesProblem == "" {
			r.balancesProblem = problem
		}
	}
}

// failBalances makes each Trial Balance row the Error r.balancesProblem, but a
// row with an Error of its own keeps it: the user corrects it in the row, and
// the balances Error would hide it. A row of an inactive account has its own
// Error only when deriveOpening would give it one (its line is not 0); the
// row's other read Error is the cutover's, so it is judged here as there.
// With incomeProblem not "", a row of the income and expenses entry gets that
// Error instead.
func (r *run) failBalances(rows []*balanceRow, incomeProblem string) {
	fiscal := r.fiscalCase()
	sums := r.periodSums()
	before, early := r.retainedLess(fiscal)
	// retained gives retainedLess to the row that deriveOpening gives it to.
	retained := false
	for _, b := range rows {
		if b.status == api.StatusError && !b.hasInactive {
			continue
		}
		var n int64
		if b.found && !b.incomeExpenses && b.account.detail == detailRetainedEarnings && !retained {
			retained, n = true, before+early
		}
		if b.hasInactive && r.inactiveError(b, sums[b.account.id], n, fiscal) {
			continue
		}
		b.status, b.reason = api.StatusError, r.balancesProblem
		if incomeProblem != "" && b.found && b.incomeExpenses {
			b.reason = incomeProblem
		}
	}
}

// inactiveError gives a row of an inactive account the Error that
// deriveOpening would give it, and answers whether there is one. The run does
// not change.
func (r *run) inactiveError(b *balanceRow, period, retained int64, fiscal int) bool {
	c := *b
	c.amount = c.inactiveAmount
	if c.incomeExpenses {
		r.judgeIncome(&c, period, fiscal)
	} else {
		r.deriveRow(&c, period, retained)
	}
	if c.status != api.StatusError {
		return false
	}
	b.status, b.reason, b.detail = c.status, c.reason, c.detail
	return true
}

// openSum is the sum of the Open balance of every row of the side's file:
// every type, any sign, any date. A cell that is no amount counts 0.
func (r *run) openSum(side *openSide) int64 {
	var sum int64
	for _, o := range r.openRowsOf(side) {
		if o.hasBalance {
			sum += o.balance
		}
	}
	return sum
}

// balancesSum is the Trial Balance's amount of the accounts of the side's
// type on the side's own sign: debit less credit for A/R, credit less debit
// for A/P.
func (side *openSide) balancesSum(rows []*balanceRow) int64 {
	var sum int64
	for _, b := range rows {
		if !b.found || b.account.typ != side.accountType {
			continue
		}
		amount := b.amount
		if b.hasInactive {
			amount = b.inactiveAmount
		}
		sum += amount
	}
	if side == unpaidBillsSide {
		return -sum
	}
	return sum
}
