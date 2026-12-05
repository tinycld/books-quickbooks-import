package qbo

import (
	"fmt"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The whole plan of a full history from the real files, and the plan of a
// second run over the Books that the first one makes.

// testFullHistory is the real set of the eleven kinds. The vendor of the open
// purchase order is a row of the vendors file.
func testFullHistory(t *testing.T) []File {
	t.Helper()
	return append(testHistorySet(t),
		testRealFile(t, "purchase-orders", "testdrive-open-po.xlsx"),
		testRealFile(t, api.KindInventoryHistory, "testdrive-inventory-valuation-detail.csv"),
		testRealFile(t, api.KindOpenInvoices, "testdrive-ar-aging-detail.csv"),
		testRealFile(t, api.KindUnpaidBills, "testdrive-ap-aging-detail.csv"))
}

// The open balances of the two aging reports of round 2 add up to the A/R and
// A/P rows of its Trial Balance (5,281.52 and 1,602.67).
func TestFullHistory_RoundTwoSums(t *testing.T) {
	for _, c := range []struct {
		kind, name string
		sum        int64
		tbRow      string
		tbDebitCol int
	}{
		{api.KindOpenInvoices, "testdrive-ar-aging-detail.csv", 528152, "Accounts Receivable (A/R)", 1},
		{api.KindUnpaidBills, "testdrive-ap-aging-detail.csv", 160267, "Accounts Payable (A/P)", 2},
	} {
		tbCents := trialBalanceCents(t, c.tbRow, c.tbDebitCol)
		if tbCents != c.sum {
			t.Errorf("the Trial Balance holds %d for %s, want %d", tbCents, c.tbRow, c.sum)
		}
		var file File
		for _, f := range testFullHistory(t) {
			if f.Kind == c.kind {
				file = f
			}
		}
		if file.Name != c.name {
			t.Fatalf("the full history's %s file is %q, want %q", c.kind, file.Name, c.name)
		}
		column, ok := file.Mapping["open_balance"]
		if !ok || column < 0 {
			t.Fatalf("%s: no Open balance column in %v", c.name, file.Mapping)
		}
		got := sumColumnCents(t, c.name, readRealTable(t, c.name, c.kind).Rows, column)
		if got != tbCents {
			t.Errorf("%s: the Open balance column adds up to %d, the Trial Balance holds %d", c.name, got, tbCents)
		}
		if got != c.sum {
			t.Errorf("%s: the Open balance column adds up to %d, want %d", c.name, got, c.sum)
		}
	}
}

// trialBalanceCents is the amount in one column of a named row of the round-2
// Trial Balance file.
func trialBalanceCents(t *testing.T, rowName string, column int) int64 {
	t.Helper()
	const name = "testdrive-trial-balance.csv"
	for _, row := range readRealTable(t, name, "balances").Rows {
		if len(row.Cells) <= column || Fold(row.Cells[0]) != Fold(rowName) {
			continue
		}
		cents, ok := ParseCents(row.Cells[column])
		if !ok {
			t.Fatalf("%s row %d: %q is not an amount", name, row.Number, row.Cells[column])
		}
		return cents
	}
	t.Fatalf("%s has no row %q", name, rowName)
	return 0
}

func TestPlanFullHistory_Golden(t *testing.T) {
	testGolden(t, "full-history.plan.json", testRealPlanHistory(t, api.Snapshot{}, testFullHistory(t)...))
}

func TestPlanFullHistory_GroupKinds(t *testing.T) {
	resp := testRealPlanHistory(t, api.Snapshot{}, testFullHistory(t)...)
	for _, k := range resp.Kinds {
		if k.Errors != 0 {
			t.Errorf("%s has %d Error rows: %v", k.Kind, k.Errors, testCounts(k))
		}
	}
	var kinds []string
	for _, g := range resp.Writes {
		if len(kinds) == 0 || kinds[len(kinds)-1] != g.Kind {
			kinds = append(kinds, g.Kind)
		}
	}
	// The cutover's lists and the open order, the clearing accounts, the open
	// balance product, and then the history by day.
	want := []string{"accounts", "customers", "vendors", "products", "purchase-orders", "accounts", "products"}
	if len(kinds) <= len(want) {
		t.Fatalf("the kinds of the groups in order are %v, want %v and then the history", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("the kinds of the groups in order are %v, want %v and then the history", kinds, want)
		}
	}
	history := map[string]bool{api.KindHistory: true, api.KindInventoryHistory: true, api.KindOpenInvoices: true, api.KindUnpaidBills: true}
	seen := map[string]bool{}
	for _, kind := range kinds[len(want):] {
		if !history[kind] {
			t.Errorf("a group of kind %s after the first history group: %v", kind, kinds)
		}
		seen[kind] = true
	}
	if len(seen) != len(history) {
		t.Errorf("history kinds with groups: %v, want all four", seen)
	}
	want2 := map[string]int{api.KindHistory: 125, api.KindInventoryHistory: 16, api.KindOpenInvoices: 20, api.KindUnpaidBills: 5}
	for _, total := range resp.RunTotals {
		if rows, ok := want2[total.Kind]; ok && total.Rows != rows {
			t.Errorf("run total of %s = %d, want %d", total.Kind, total.Rows, rows)
		}
		delete(want2, total.Kind)
	}
	if len(want2) != 0 {
		t.Errorf("no run total of %v", want2)
	}
	for _, note := range resp.Notes {
		if strings.Contains(note, "has rows with an Error") {
			t.Errorf("note %q: the real set has no Error row", note)
		}
	}
}

// testFullHistorySnapshot is the Books that a plan makes: its accounts,
// products with the opening value and the asset account of their opening
// stock, customers, vendors and order, and each record of the history,
// posted.
func testFullHistorySnapshot(t *testing.T, first api.PlanResponse) api.Snapshot {
	t.Helper()
	snap := testSnapshotFrom(t, first)
	for _, w := range testWrites(first, "products") {
		b := testBody(t, w)
		asset, _ := b["asset_account"].(string)
		for i := range snap.Products {
			if snap.Products[i].ID == w.ID {
				snap.Products[i].OpeningValue = testCents(t, b, "opening_value")
				snap.Products[i].OpeningQuantity, _ = b["opening_quantity"].(float64)
				snap.Products[i].AssetAccount = asset
			}
		}
	}
	parties := testPartiesSnapshotFrom(t, first)
	snap.Customers, snap.Vendors = parties.Customers, parties.Vendors
	for _, o := range testOrders(t, first) {
		vendor, _ := o.order["vendor"].(string)
		memo, _ := o.order["memo"].(string)
		snap.PurchaseOrders = append(snap.PurchaseOrders, api.SnapshotOrder{Vendor: vendor, Memo: memo})
	}
	lists := map[string]*[]api.HistoryEntryRef{
		"books_journal_entries": &snap.HistoryEntries,
		adjustmentsCollection:   &snap.HistoryAdjustments,
		"books_invoices":        &snap.HistoryInvoices,
		"books_bills":           &snap.HistoryBills,
	}
	for _, g := range first.Writes {
		for _, w := range g.Writes {
			if w.Op == api.OpCreate && w.Collection == "books_journal_lines" {
				if line, party := testStoredPartyLine(t, w); party {
					snap.HistoryLines = append(snap.HistoryLines, line)
				}
				continue
			}
			list, ok := lists[w.Collection]
			if !ok || w.Op != api.OpCreate {
				continue
			}
			memo, _ := testBody(t, w)["memo"].(string)
			*list = append(*list, api.HistoryEntryRef{ID: w.ID, Number: fmt.Sprintf("N-%d", len(*list)+1), Memo: memo, Status: "posted"})
		}
	}
	snap.OpeningBalanceLines = testOpeningLinesOf(t, first)
	return snap
}

// testOpeningLinesOf is the lines of the opening balance entry that the plan
// writes (the line creates of the entry with the import's memo), as the
// snapshot sends them; nil when the plan writes none.
func testOpeningLinesOf(t *testing.T, first api.PlanResponse) []api.OpeningLine {
	t.Helper()
	entry := ""
	var lines []api.OpeningLine
	for _, g := range first.Writes {
		for _, w := range g.Writes {
			if w.Op != api.OpCreate {
				continue
			}
			b := testBody(t, w)
			switch w.Collection {
			case "books_journal_entries":
				if b["memo"] == memoOpening {
					entry = w.ID
				}
			case "books_journal_lines":
				if entry != "" && b["entry"] == entry {
					account, _ := b["account"].(string)
					lines = append(lines, api.OpeningLine{Account: account, Debit: testCents(t, b, "debit"), Credit: testCents(t, b, "credit")})
				}
			}
		}
	}
	return lines
}

// testStoredPartyLine is the snapshot line of a line create, and whether the
// line has a customer or a vendor.
func testStoredPartyLine(t *testing.T, w api.RecordWrite) (api.HistoryLineRef, bool) {
	t.Helper()
	b := testBody(t, w)
	text := func(key string) string {
		s, _ := b[key].(string)
		return s
	}
	position, _ := b["position"].(float64)
	line := api.HistoryLineRef{
		ID: w.ID, Entry: text("entry"), Position: int(position), Account: text("account"),
		Customer: text("customer"), Vendor: text("vendor"),
		Debit: testCents(t, b, "debit"), Credit: testCents(t, b, "credit"), Settles: text("settles"),
	}
	return line, line.Customer != "" || line.Vendor != ""
}

func TestPlanFullHistory_SecondRunImportsNothing(t *testing.T) {
	files := testFullHistory(t)
	first := testRealPlanHistory(t, api.Snapshot{}, files...)
	snap := testFullHistorySnapshot(t, first)
	if len(snap.HistoryEntries) != 125 || len(snap.HistoryAdjustments) != 6 || len(snap.HistoryInvoices) != 20 || len(snap.HistoryBills) != 5 {
		t.Fatalf("the first plan makes %d entries, %d adjustments, %d invoices and %d bills; want 125, 6, 20 and 5",
			len(snap.HistoryEntries), len(snap.HistoryAdjustments), len(snap.HistoryInvoices), len(snap.HistoryBills))
	}
	// The real set settles each party line of the history in full (what is
	// open is in the open item kinds), so every stored line offers nothing.
	settling := 0
	for _, l := range snap.HistoryLines {
		if l.Settles != "" {
			settling++
		}
	}
	if settling == 0 {
		t.Fatalf("the snapshot has %d party lines and none with settles", len(snap.HistoryLines))
	}
	resp := testRealPlanHistory(t, snap, files...)
	for _, k := range resp.Kinds {
		for _, row := range k.Rows {
			if row.Status != api.StatusSkipped {
				t.Errorf("%s row %d (%s): status %q, reason %q; want skipped", k.Kind, row.Row, row.Name, row.Status, row.Reason)
			}
		}
	}
	if resp.ReadyTotal != 0 {
		t.Errorf("ReadyTotal = %d, want 0", resp.ReadyTotal)
	}
	if len(resp.Writes) != 0 {
		t.Errorf("%d write groups, want none: first group %+v", len(resp.Writes), resp.Writes[0])
	}
}

// An entry that Books holds with the stock flag, and a row of the Inventory
// history file that is an Error: the Trial Balance check cannot see that the
// adjustment is missing, so a note says it. The note is the one of
// noteClearingBalanceF; this test pins it for the stock file.
func TestPlanFullHistory_ANoteForErrorRows(t *testing.T) {
	note := "The Inventory history file has rows with an Error. Until they come in, the account QuickBooks inventory clearing can have a balance that is not 0."
	journal := testJournal(t, testStockBlock("1", "02/01/2026", "Check", "10", "100.00")...)
	stock := testStockFile(t, [9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "10", "100.00", "", ""})
	snap := testStockSnapshot()
	if resp := testPlanHistory(t, snap, journal, stock); testHasNote(resp, note) != 0 {
		t.Errorf("notes %q: no row is an Error", resp.Notes)
	}
	snap.CloseDate = "2026-02-01"
	snap.HistoryEntries = []api.HistoryEntryRef{{ID: "snapentry000001", Number: "JE-1", Memo: "QuickBooks Check 10 [QB 1 stock]", Status: "posted"}}
	resp := testPlanHistory(t, snap, journal, stock)
	if testKind(t, resp, api.KindInventoryHistory).Errors != 1 {
		t.Fatalf("inventory history rows: %v, want one Error", testCounts(testKind(t, resp, api.KindInventoryHistory)))
	}
	if testHasNote(resp, note) != 1 {
		t.Errorf("notes %q, want the note of the Error rows once", resp.Notes)
	}
}
