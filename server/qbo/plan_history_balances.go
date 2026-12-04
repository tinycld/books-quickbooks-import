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
// the period's transactions. It is false while the balances rows have another
// Error (ruling 102, as amended): no Trial Balance, a Trial Balance of another
// day, a transaction of the period not read, a report sum or an early document
// (balancesProblem, earlyDocsFailed). Those Errors hold the period's
// transactions already, and with them the derived lines are no fair compare.
// It runs before settleHistory, so the report sums are known; an early
// document is read as matchHistoryOpen left it.
//
// A problem of the Opening Balance Equity account does not turn it off: with
// Books' own entry the balances rows never get that Error (the part is Skipped
// or its draft is posted), so nothing else would hold the period.
func openingLinesDiffer(r *run) bool {
	if !r.isOwnOpening(r.openingDay) || r.balancesProblem != "" || r.earlyDocsFailed(r.fiscalYearOne()) {
		return false
	}
	obe, equity := r.guardEquity()
	// With no one account to key the equity line by, the rows on an equity
	// account are no line of the compare, and they must not count toward the
	// limit of an entry.
	var skip map[string]accountRef
	if obe.id == "" {
		skip = equity
	}
	derived, ok := r.derivedOpeningLines(obe, skip)
	if !ok {
		return false
	}
	books := map[string]int64{}
	for _, line := range r.req.Snapshot.OpeningBalanceLines {
		books[line.Account] += line.Debit - line.Credit
	}
	if obe.id == "" {
		// Both entries balance, so the other lines decide.
		delete(derived, "")
		for id := range equity {
			delete(books, id)
		}
	}
	return !sameNets(derived, books)
}

// guardEquity is the Opening Balance Equity account of the guard's compare:
// the one account of the detail opening_balance_equity, inactive too (an
// inactive account still holds the line that Books has). With none or many it
// is no account, and equity holds the ids of the accounts of the detail.
func (r *run) guardEquity() (accountRef, map[string]accountRef) {
	equity := map[string]accountRef{}
	for _, a := range r.accounts {
		if a.detail == "opening_balance_equity" {
			equity[a.id] = a
		}
	}
	if len(equity) != 1 {
		return accountRef{}, equity
	}
	for _, a := range equity {
		return a, equity
	}
	return accountRef{}, equity
}

// derivedOpeningLines is the debit less the credit of each line of the
// history's opening balance entry that the files give, by account id, worked
// out with no write to the run (planHistoryOpening and planEntry write them).
// The lines are those of entryLines, so they are less the opening stock of
// the products (openingValues), and the rows are less the party entries that
// Books holds (partyLessInBooks): this runs before partyOpeningLess fills
// openingLess.
//
// The compare takes the snapshot's view on purpose: it runs before settle and
// spread, so a party entry that Books holds counts even when a later rule
// makes it an Error. Books holds its lines either way.
func (r *run) derivedOpeningLines(obe accountRef, skip map[string]accountRef) (map[string]int64, bool) {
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
	// The rows of the opening entry, as planOpeningEntries parts them.
	part := &entryPart{kind: "balances"}
	for _, b := range rows {
		if _, skipped := skip[b.account.id]; b.found && !b.incomeExpenses && !skipped {
			part.rows = append(part.rows, b)
		}
	}
	// The lines that the write would give (entryLines, with its limits): with
	// more lines than Books takes, or fewer than an entry needs, the files give
	// no entry. entryLines changes only the copied rows; its notes are for a
	// written entry only.
	_, built, _ := r.entryLines(part, obe)
	lines := map[string]int64{}
	for _, line := range built {
		lines[line.account] += line.amount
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
