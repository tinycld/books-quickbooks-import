package qbo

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
