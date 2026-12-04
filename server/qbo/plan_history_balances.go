package qbo

import (
	"tinycld.org/packages/books-quickbooks-import/api"
)

// The stock and the income and expense rows with Include history on (the full
// history design, section 5): the plan writes no opening stock, and the
// history brings the balances of the income and expense accounts. The
// opening balance entry of the history start is planHistoryOpening.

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
	// msgHistoryBalanceF is the Error of an income or expense row that the
	// period does not agree with (spec 10.3, Task 14).
	msgHistoryBalanceF = "The history gives %s and the Trial Balance gives %s."
	noteNoStockHistory = "Inventory items come in without stock: add the Inventory Valuation Detail report."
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
