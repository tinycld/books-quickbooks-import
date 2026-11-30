package cli

import (
	"context"

	"tinycld.org/cli/client"
	"tinycld.org/packages/books-quickbooks-import/api"
)

// The filters of the snapshot reads are constant text: no value of the input
// is put into a filter. The memo prefixes are api's, which the planner writes
// and hooks/useBooksSnapshot.ts reads too.
const (
	openingEntriesFilter = "origin = 'opening_balance' && status != 'void'"
	incomeEntriesFilter  = "memo ~ '" + api.MemoIncomeExpensesPrefix + "%' && status != 'void'"
	importedOrdersFilter = "memo ~ '" + api.MemoOrderPrefix + "%'"
	// The records of an earlier full history: not void, and the memo holds
	// the marker of the tail ("[QB "). The journal entries are manual ones.
	historyRecordsFilter = "status != 'void' && memo ~ '" + api.MemoHistoryMarker + "'"
	historyEntriesFilter = "origin = 'manual' && " + historyRecordsFilter
)

type snapshotSettings struct {
	CloseDate     string `json:"close_date"`
	CostingMethod string `json:"costing_method"`
	CostingLocked bool   `json:"costing_locked"`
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
// full history too; a cutover does not read them.
func loadSnapshot(ctx context.Context, c *client.Client, date string, history bool) (api.Snapshot, error) {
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
	}
	if len(opening) > 0 {
		snap.OpeningBalanceDate = opening[0].Date
		snap.OpeningBalanceID = opening[0].ID
		snap.OpeningBalanceStatus = opening[0].Status
		snap.OpeningBalanceMemo = opening[0].Memo
	}
	for _, entry := range income {
		if entry.Memo == api.MemoIncomeExpensesPrefix+date {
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
	return snap, nil
}
