package qbo

import (
	"fmt"
	"sort"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The balances with Include history on (the full history design, section 5):
// the plan writes no opening balance entry and no opening stock, and the Trial
// Balance is a check of the history.

const (
	reasonHistoryBalance = "the history brings the balance"
	reasonHistoryStock   = "the history brings the stock"
	detailHistoryStock   = "The history brings the stock."
	// The details of an Inventory product row when no stock history comes in:
	// the Journal Error note explains the first, the note noteNoStockHistory
	// the second. The first names the missing file because a product row that
	// is Ready with no word of stock leaves the reader to guess.
	detailNoJournalStock = "The Journal file is missing: the item comes in without stock."
	detailNoStockHistory = "The item comes in without stock: add the Inventory Valuation Detail report."
	detailHistoryAgreesF = "The history agrees: %s."
	msgHistoryBalanceF   = "The history gives %s and the Trial Balance gives %s."
	noteNoStockHistory   = "Inventory items come in without stock: add the Inventory Valuation Detail report."
)

// historyStockRule is inventoryDateRule with Include history on: no Inventory
// item gets opening stock, and each Inventory value row is Skipped (an Error
// without the Journal). It answers
// the detail of an Inventory item. Without the Journal it writes no note of the
// missing Inventory history: the plan then answers the one Error note of the
// missing Journal and nothing else of the history (spec section 3).
func historyStockRule(r *run, products []*productRow, invRows []*inventoryRow) string {
	_, hasJournal := r.sheets[api.KindHistory]
	stock := len(invRows) > 0
	for _, inv := range invRows {
		// Without the Journal no history brings the stock: the row has the
		// Error of the Trial Balance rows in that case.
		if hasJournal {
			inv.status, inv.reason = api.StatusSkipped, reasonHistoryStock
		} else {
			inv.status, inv.reason = api.StatusError, msgNoJournal
		}
	}
	for _, p := range products {
		stock = stock || (p.typ == "inventory" && p.status == api.StatusReady)
	}
	_, hasStockHistory := r.sheets[api.KindInventoryHistory]
	switch {
	case !hasJournal:
		return detailNoJournalStock
	case !hasStockHistory:
		if stock {
			r.note(noteNoStockHistory)
		}
		return detailNoStockHistory
	}
	return detailHistoryStock
}

// historySums is the debits less the credits of each account over the
// transactions that Books holds after the run, in cents, by account id, with
// the names of the accounts.
func historySums(r *run) (sums map[string]int64, accounts map[string]accountRef) {
	sums, accounts = map[string]int64{}, map[string]accountRef{}
	for _, e := range r.history {
		if !e.inBooks() {
			continue
		}
		for _, line := range e.Lines {
			sums[line.account.id] += line.Debit - line.Credit
			accounts[line.account.id] = line.account
		}
	}
	return sums, accounts
}

// planHistoryBalances checks the Trial Balance against the history: the lines
// of each asset and liability account must add up to the row's amount. It
// runs after the history entries have their final status.
func planHistoryBalances(r *run) {
	s, ok := r.sheets[api.KindBalances]
	if !ok {
		return
	}
	// The rows are a check here: they are no income and expenses to bring.
	saved := r.hasIncomeExpenses
	rows := readBalanceRows(r, s)
	r.hasIncomeExpenses = saved
	defer func() {
		for _, b := range rows {
			r.addRow(api.KindBalances, rowOf(b.row, b.name, detailOf(b), b.status, b.reason))
		}
	}()
	if problem := r.dateProblem(s.table.AsOf); problem != "" {
		setRows(rows, api.StatusError, problem, "")
		return
	}
	sums, accounts := historySums(r)
	inFile := map[string]bool{}
	for _, b := range rows {
		if !b.found {
			continue
		}
		inFile[b.account.id] = true
		if b.status == api.StatusError {
			continue
		}
		got := sums[b.account.id]
		switch {
		case b.incomeExpenses || b.account.typ == typeEquity:
			b.status, b.reason = api.StatusSkipped, reasonHistoryBalance
		case got != b.amount:
			b.status, b.reason = api.StatusError, fmt.Sprintf(msgHistoryBalanceF, amountText(got), amountText(b.amount))
		default:
			b.status, b.reason, b.detail = api.StatusSkipped, reasonHistoryBalance, fmt.Sprintf(detailHistoryAgreesF, amountText(got))
		}
	}
	// QuickBooks leaves an account with no balance out of the Trial Balance,
	// so an asset or liability account that the history leaves with a balance
	// and the file does not list is a difference. Its row has no row of the
	// file: Row is 0.
	var missing []accountRef
	for id, sum := range sums {
		account := accounts[id]
		if sum != 0 && !inFile[id] && balanceSheetTypes[account.typ] && account.typ != typeEquity {
			missing = append(missing, account)
		}
	}
	sort.Slice(missing, func(i, j int) bool { return missing[i].fullName < missing[j].fullName })
	for _, account := range missing {
		rows = append(rows, &balanceRow{
			name: account.fullName, status: api.StatusError,
			reason: fmt.Sprintf(msgHistoryBalanceF, amountText(sums[account.id]), amountText(0)),
		})
	}
}
