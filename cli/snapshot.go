package cli

import (
	"context"
	"time"

	"tinycld.org/cli/client"
	"tinycld.org/packages/books-quickbooks-import/api"
)

// The filters of the snapshot reads are constant text: no value of the input
// is put into a filter. The memo prefixes are api's, which the planner writes
// and hooks/useBooksSnapshot.ts reads too.
const (
	openingEntriesFilter = "origin = 'opening_balance' && status != 'void'"
	// The lines of the opening entry: found by the entry's origin, and Go keeps
	// the lines of the entry the snapshot names.
	openingLinesFilter   = "entry.origin = 'opening_balance' && entry.status != 'void'"
	incomeEntriesFilter  = "memo ~ '" + api.MemoIncomeExpensesPrefix + "%' && status != 'void'"
	importedOrdersFilter = "memo ~ '" + api.MemoOrderPrefix + "%'"
	// The records of an earlier full history: not void, and the memo holds
	// the marker of the tail ("[QB "). The journal entries are manual ones.
	historyRecordsFilter = "status != 'void' && memo ~ '" + api.MemoHistoryMarker + "'"
	historyEntriesFilter = "origin = 'manual' && " + historyRecordsFilter
	// The lines with a party of the history entries: the import puts a party
	// only on A/R and A/P lines, and a line that settles needs one.
	historyLinesFilter = "(customer != '' || vendor != '') && entry.origin = 'manual' && entry.status != 'void' && entry.memo ~ '" + api.MemoHistoryMarker + "'"
	// The posted entries that reverse a history entry.
	historyReversedFilter = "status = 'posted' && reverses != '' && reverses.origin = 'manual' && reverses.status != 'void' && reverses.memo ~ '" + api.MemoHistoryMarker + "'"
)

type snapshotReversal struct {
	Reverses string `json:"reverses"`
}

type snapshotSettings struct {
	CloseDate     string `json:"close_date"`
	CostingMethod string `json:"costing_method"`
	CostingLocked bool   `json:"costing_locked"`
	// 0 when the row has none; the server reads 0 as January.
	FiscalYearStartMonth int `json:"fiscal_year_start_month"`
}

// openingDay is the day before historyStart, YYYY-MM-DD; "" for a text that
// is not a real day. The planner dates the opening entries of a history on it.
// A real day follows the TypeScript isRealDay (lib/days.ts): YYYY-MM-DD, the
// month has the day, and the year is 1900 or later.
func openingDay(historyStart string) string {
	day, err := time.Parse("2006-01-02", historyStart)
	if err != nil || day.Year() < 1900 {
		return ""
	}
	return day.AddDate(0, 0, -1).Format("2006-01-02")
}

type snapshotOpeningLine struct {
	Entry   string `json:"entry"`
	Account string `json:"account"`
	Debit   int64  `json:"debit"`
	Credit  int64  `json:"credit"`
}

type snapshotEntry struct {
	ID     string `json:"id"`
	Date   string `json:"date"`
	Status string `json:"status"`
	Memo   string `json:"memo"`
}

// loadSnapshot reads the Books data the plan needs, under the caller's access:
// the same records and fields as the app's snapshot (hooks/useBooksSnapshot.ts).
// The income and expenses entry is the one whose memo names date exactly: an
// entry of another starting date is not this run's. With history, the
// snapshot holds the entries, adjustments, invoices and bills of an earlier
// full history too, with the party lines of its entries and the ids of its
// entries that a posted entry reverses; a cutover does not read them.
func loadSnapshot(ctx context.Context, c *client.Client, date, historyStart string, history bool) (api.Snapshot, error) {
	snap := api.Snapshot{}
	var err error
	if snap.Accounts, err = client.ListAll[api.SnapshotAccount](ctx, c, "books_accounts", "", ""); err != nil {
		return snap, err
	}
	if snap.Customers, err = client.ListAll[api.SnapshotCustomer](ctx, c, "books_customers", "", ""); err != nil {
		return snap, err
	}
	if snap.Vendors, err = client.ListAll[api.SnapshotVendor](ctx, c, "books_vendors", "", ""); err != nil {
		return snap, err
	}
	if snap.Products, err = client.ListAll[api.SnapshotProduct](ctx, c, "books_products", "", ""); err != nil {
		return snap, err
	}
	settings, err := client.ListAll[snapshotSettings](ctx, c, "books_settings", "", "")
	if err != nil {
		return snap, err
	}
	opening, err := client.ListAll[snapshotEntry](ctx, c, "books_journal_entries", openingEntriesFilter, "")
	if err != nil {
		return snap, err
	}
	income, err := client.ListAll[snapshotEntry](ctx, c, "books_journal_entries", incomeEntriesFilter, "")
	if err != nil {
		return snap, err
	}
	if snap.PurchaseOrders, err = client.ListAll[api.SnapshotOrder](ctx, c, "books_purchase_orders", importedOrdersFilter, ""); err != nil {
		return snap, err
	}
	if len(settings) > 0 {
		snap.CloseDate = settings[0].CloseDate
		snap.CostingMethod = settings[0].CostingMethod
		snap.CostingLocked = settings[0].CostingLocked
		snap.FiscalYearStartMonth = settings[0].FiscalYearStartMonth
	}
	if len(opening) > 0 {
		snap.OpeningBalanceDate = opening[0].Date
		snap.OpeningBalanceID = opening[0].ID
		snap.OpeningBalanceStatus = opening[0].Status
		snap.OpeningBalanceMemo = opening[0].Memo
	}
	// Empty, not nil, so the request holds [] and not null.
	snap.OpeningBalanceLines = []api.OpeningLine{}
	if snap.OpeningBalanceID != "" {
		lines, err := client.ListAll[snapshotOpeningLine](ctx, c, "books_journal_lines", openingLinesFilter, "")
		if err != nil {
			return snap, err
		}
		for _, line := range lines {
			if line.Entry == snap.OpeningBalanceID {
				snap.OpeningBalanceLines = append(snap.OpeningBalanceLines, api.OpeningLine{Account: line.Account, Debit: line.Debit, Credit: line.Credit})
			}
		}
	}
	// A history dates its entry on the opening day; a start that is not a day
	// names no entry (the plan refuses the request).
	incomeDay := date
	if history {
		incomeDay = openingDay(historyStart)
	}
	for _, entry := range income {
		if incomeDay != "" && entry.Memo == api.MemoIncomeExpensesPrefix+incomeDay {
			snap.IncomeExpensesID = entry.ID
			snap.IncomeExpensesStatus = entry.Status
			snap.IncomeExpensesEntry = true
			break
		}
	}
	// Empty, not nil, so the request holds [] and not null, as the screen's.
	snap.HistoryEntries = []api.HistoryEntryRef{}
	snap.HistoryAdjustments = []api.HistoryEntryRef{}
	snap.HistoryInvoices = []api.HistoryEntryRef{}
	snap.HistoryBills = []api.HistoryEntryRef{}
	snap.HistoryLines = []api.HistoryLineRef{}
	snap.HistoryReversed = []string{}
	if !history {
		return snap, nil
	}
	if snap.HistoryEntries, err = client.ListAll[api.HistoryEntryRef](ctx, c, "books_journal_entries", historyEntriesFilter, ""); err != nil {
		return snap, err
	}
	if snap.HistoryAdjustments, err = client.ListAll[api.HistoryEntryRef](ctx, c, "books_inventory_adjustments", historyRecordsFilter, ""); err != nil {
		return snap, err
	}
	if snap.HistoryInvoices, err = client.ListAll[api.HistoryEntryRef](ctx, c, "books_invoices", historyRecordsFilter, ""); err != nil {
		return snap, err
	}
	if snap.HistoryBills, err = client.ListAll[api.HistoryEntryRef](ctx, c, "books_bills", historyRecordsFilter, ""); err != nil {
		return snap, err
	}
	// A read that finds no rows gives nil: the request still holds [].
	for _, list := range []*[]api.HistoryEntryRef{&snap.HistoryEntries, &snap.HistoryAdjustments, &snap.HistoryInvoices, &snap.HistoryBills} {
		if *list == nil {
			*list = []api.HistoryEntryRef{}
		}
	}
	if snap.HistoryLines, err = client.ListAll[api.HistoryLineRef](ctx, c, "books_journal_lines", historyLinesFilter, ""); err != nil {
		return snap, err
	}
	if snap.HistoryLines == nil {
		snap.HistoryLines = []api.HistoryLineRef{}
	}
	reversals, err := client.ListAll[snapshotReversal](ctx, c, "books_journal_entries", historyReversedFilter, "")
	if err != nil {
		return snap, err
	}
	snap.HistoryReversed = reversedIDs(reversals)
	return snap, nil
}

// reversedIDs are the reversed entries of the reversals, each one time, in
// the order of the rows. Two reversals of one entry give its id once.
func reversedIDs(reversals []snapshotReversal) []string {
	ids := []string{}
	seen := map[string]bool{}
	for _, reversal := range reversals {
		if reversal.Reverses == "" || seen[reversal.Reverses] {
			continue
		}
		seen[reversal.Reverses] = true
		ids = append(ids, reversal.Reverses)
	}
	return ids
}
