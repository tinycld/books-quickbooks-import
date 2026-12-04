package qbo

import "tinycld.org/packages/books-quickbooks-import/api"

// The income and expense rows with Include history on (the full history
// design, section 5): the history brings the balances of the income and
// expense accounts. The opening balance entry of the history start is
// planHistoryOpening; the opening stock is planOpeningStock.

const (
	reasonHistoryBalance = "the history brings the balance"
	// detailNoJournalStock is the detail of an Inventory product row without
	// the Journal: the Journal Error note explains it. It names the missing
	// file because a product row that is Ready with no word of stock leaves
	// the reader to guess.
	detailNoJournalStock = "The Journal file is missing: the item comes in without stock."
	// msgHistoryBalanceF is the Error of an income or expense row that the
	// period does not agree with (spec 10.3, Task 14).
	msgHistoryBalanceF = "The history gives %s and the Trial Balance gives %s."
)

// openingLinesDiffer is true when Books has the history's own opening balance
// entry, posted or draft, and its lines differ from the lines that the files
// give (spec 10.2.7): by account, the debit less the credit, a sum of 0
// dropped. While they differ, the run would put the difference in Books by
// the period's transactions. With no lines that the files can give (no Trial
// Balance, a Trial Balance of another day, a transaction of the period not
// read) it is false: the balances rows have that Error.
func openingLinesDiffer(r *run) bool {
	if !r.isOwnOpening(r.openingDay) {
		return false
	}
	derived, ok := r.derivedOpeningLines()
	if !ok {
		return false
	}
	books := map[string]int64{}
	for _, line := range r.req.Snapshot.OpeningBalanceLines {
		books[line.Account] += line.Debit - line.Credit
	}
	return !sameNets(derived, books)
}

// derivedOpeningLines is the debit less the credit of each line of the
// history's opening balance entry that the files give, by account id, worked
// out with no write to the run (planHistoryOpening and planEntry write them).
// The lines are less the opening stock of the products (openingValues) and
// less the party entries that Books holds (partyLessInBooks): this runs
// before partyOpeningLess fills openingLess.
func (r *run) derivedOpeningLines() (map[string]int64, bool) {
	s, ok := r.sheets[api.KindBalances]
	if !ok || r.dateProblem(s.table.AsOf) != "" || r.unreadProblem != "" {
		return nil, false
	}
	// deriveOpening reads openingLess and adds notes and hasIncomeExpenses:
	// keep them as they are.
	savedLess, savedIncome, savedNotes := r.openingLess, r.hasIncomeExpenses, len(r.notes)
	r.openingLess = r.partyLessInBooks()
	rows := copyRows(r.historyBalanceRows())
	rows = append(rows, r.deriveOpening(rows, r.fiscalCase())...)
	r.openingLess, r.hasIncomeExpenses, r.notes = savedLess, savedIncome, r.notes[:savedNotes]
	obe, _ := r.openingBalanceEquity()
	lines := map[string]int64{}
	var sum int64
	for _, b := range rows {
		// As buildLines: the Ready balance sheet rows, the Opening Balance
		// Equity row with no line of its own.
		if !b.found || b.incomeExpenses || b.status != api.StatusReady || (obe.id != "" && b.account.id == obe.id) {
			continue
		}
		amount := b.amount - r.openingValues[b.account.id]
		lines[b.account.id] += amount
		sum += amount
	}
	if sum != 0 {
		lines[obe.id] -= sum
	}
	return lines, true
}

// sameNets is true when a and b hold the same amount for each account, an
// amount of 0 being no amount.
func sameNets(a, b map[string]int64) bool {
	for id, cents := range a {
		if b[id] != cents {
			return false
		}
	}
	for id, cents := range b {
		if a[id] != cents {
			return false
		}
	}
	return true
}
