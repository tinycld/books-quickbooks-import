package qbo

import (
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The balances with Include history on.

// testHistorySet is the real set with the Journal: the lists, the products,
// the Inventory value file and the Trial Balance.
func testHistorySet(t *testing.T) []File {
	t.Helper()
	return append(testHistoryParties(t),
		testRealFile(t, "products", "testdrive-products.csv"),
		testRealFile(t, "inventory", "testdrive-inventory-valuation.xlsx"),
		testRealFile(t, "balances", "testdrive-trial-balance.csv"),
		testRealFile(t, api.KindHistory, "testdrive-journal.csv"))
}

func TestPlanHistoryBalances_TheRealSetAgrees(t *testing.T) {
	resp := testRealPlanHistory(t, api.Snapshot{}, testHistorySet(t)...)
	k := testKind(t, resp, api.KindBalances)
	counts := testCounts(k)
	if len(counts) != 1 || counts["skipped: "+reasonHistoryBalance] != len(k.Rows) || len(k.Rows) == 0 {
		t.Fatalf("balances rows: %v, want every row Skipped", counts)
	}
	checked := 0
	for _, row := range k.Rows {
		if strings.HasPrefix(row.Detail, "The history agrees: ") {
			checked++
		}
		// The Trial Balance of the real set: Checking 1,201.00 debit.
		if row.Name == "Checking" && row.Detail != "The history agrees: 1,201.00 debit." {
			t.Errorf("Checking: detail %q", row.Detail)
		}
	}
	if checked == 0 {
		t.Error("no row was checked against the history")
	}
	for _, g := range resp.Writes {
		if g.Kind == api.KindBalances || g.Kind == api.KindIncomeExpenses {
			t.Errorf("a group of kind %s with Include history on", g.Kind)
		}
	}
	for _, note := range resp.Notes {
		if note == noteOpenBalances {
			t.Errorf("note %q", note)
		}
	}
	if resp.HasIncomeExpenses {
		t.Error("HasIncomeExpenses is true with Include history on")
	}
}

func TestPlanHistoryBalances_NoOpeningStock(t *testing.T) {
	resp := testRealPlanHistory(t, api.Snapshot{}, testHistorySet(t)...)
	inv := testKind(t, resp, "inventory")
	if counts := testCounts(inv); counts["skipped: "+reasonHistoryStock] != len(inv.Rows) || len(inv.Rows) == 0 {
		t.Errorf("inventory rows: %v, want every row Skipped", counts)
	}
	stocked := 0
	for _, w := range testWrites(resp, "products") {
		b := testBody(t, w)
		if b["type"] != "inventory" {
			continue
		}
		stocked++
		for _, key := range []string{"opening_quantity", "opening_value", "opening_date"} {
			if _, has := b[key]; has {
				t.Errorf("%s: the product has %s", w.Name, key)
			}
		}
	}
	if stocked == 0 {
		t.Fatal("the real set has no Inventory item")
	}
	if testHasNote(resp, noteNoStockHistory) != 1 {
		t.Errorf("notes = %q, want the note of the missing Inventory history", resp.Notes)
	}
	// Without the Inventory history file no stock comes in: the detail says so.
	if told := testDetailCount(t, resp, detailHistoryStock); told != 0 {
		t.Errorf("%d product rows say that the history brings the stock, want 0", told)
	}
	if told := testDetailCount(t, resp, detailNoStockHistory); told != stocked {
		t.Errorf("%d product rows say that the item comes in without stock, want %d", told, stocked)
	}
	with := testRealPlanHistory(t, api.Snapshot{}, append(testHistorySet(t), testRealFile(t, api.KindInventoryHistory, "testdrive-inventory-valuation-detail.csv"))...)
	if testHasNote(with, noteNoStockHistory) != 0 {
		t.Error("the note of the missing Inventory history, with the file")
	}
	if told := testDetailCount(t, with, detailHistoryStock); told != stocked {
		t.Errorf("with the file, %d product rows say that the history brings the stock, want %d", told, stocked)
	}
	if told := testDetailCount(t, with, detailNoStockHistory); told != 0 {
		t.Errorf("with the file, %d product rows say that the item comes in without stock, want 0", told)
	}
}

// testDetailCount is the number of product rows whose detail holds text.
func testDetailCount(t *testing.T, resp api.PlanResponse, text string) int {
	t.Helper()
	n := 0
	for _, row := range testKind(t, resp, "products").Rows {
		if strings.Contains(row.Detail, text) {
			n++
		}
	}
	return n
}

func TestPlanHistoryBalances_NoStockNoteWithoutTheJournal(t *testing.T) {
	files := append(testHistoryParties(t),
		testRealFile(t, "products", "testdrive-products.csv"),
		testRealFile(t, "inventory", "testdrive-inventory-valuation.xlsx"),
		testRealFile(t, "balances", "testdrive-trial-balance.csv"))
	resp := testRealPlanHistory(t, api.Snapshot{}, files...)
	if testHasNote(resp, noteNoJournal) != 1 {
		t.Errorf("notes = %q, want the note of the missing Journal once", resp.Notes)
	}
	if testHasNote(resp, noteNoStockHistory) != 0 {
		t.Errorf("notes = %q, want no note of the missing Inventory history", resp.Notes)
	}
	// No history comes in, so the Summary rows have the Error of the Trial
	// Balance rows: the one Error note of the missing Journal holds.
	inv := testKind(t, resp, "inventory")
	if counts := testCounts(inv); counts["error: "+msgNoJournal] != len(inv.Rows) || len(inv.Rows) == 0 {
		t.Errorf("inventory rows: %v, want every row an Error of the missing Journal", counts)
	}
	stocked := 0
	for _, w := range testWrites(resp, "products") {
		b := testBody(t, w)
		if b["type"] != "inventory" {
			continue
		}
		stocked++
		for _, key := range []string{"opening_quantity", "opening_value", "opening_date"} {
			if _, has := b[key]; has {
				t.Errorf("%s: the product has %s", w.Name, key)
			}
		}
	}
	if stocked == 0 {
		t.Fatal("the real set has no Inventory item")
	}
	// The detail does not claim a stock that no history brings: it names the
	// missing Journal, as the Error note does.
	if told := testDetailCount(t, resp, detailHistoryStock); told != 0 {
		t.Errorf("%d product rows say that the history brings the stock, want 0", told)
	}
	if told := testDetailCount(t, resp, detailNoJournalStock); told != stocked {
		t.Errorf("%d product rows say that the Journal is missing, want %d", told, stocked)
	}
}

func TestPlanHistoryBalances_ADifferenceIsAnError(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testCheckBlock("1", "02/01/2026", "100", "10.00"),
		[][9]string{
			{"2"},
			{"", "02/02/2026", "Deposit", "", "", "", "QBO case Savings", "50.00", ""},
			{"", "", "", "", "", "", "QBO case Sales", "", "50.00"},
			{"Total for 2", "", "", "", "", "", "", "50.00", "50.00"},
		})...)
	balances := testBalancesFile(t, "November 29, 2026",
		[3]string{"QBO case Checking", "", "10.00"},              // row 6: agrees
		[3]string{"QBO case Card", "", "5.00"},                   // row 7: the history has no line
		[3]string{"QBO case Sales", "", "50.00"},                 // row 8: income
		[3]string{"QBO case Opening Balance Equity", "", "1.00"}, // row 9: equity
	)
	resp := testPlanHistory(t, testBalanceSnapshot(), journal, balances)
	k := testKind(t, resp, api.KindBalances)
	testStatus(t, k, 6, api.StatusSkipped, reasonHistoryBalance)
	testStatus(t, k, 7, api.StatusError, "The history gives 0.00 and the Trial Balance gives 5.00 credit.")
	testStatus(t, k, 8, api.StatusSkipped, reasonHistoryBalance)
	testStatus(t, k, 9, api.StatusSkipped, reasonHistoryBalance)
	if got := testRow(t, k, 6).Detail; got != "The history agrees: 10.00 credit." {
		t.Errorf("row 6: detail %q", got)
	}
	if got := testRow(t, k, 8).Detail; got != "" {
		t.Errorf("row 8: detail %q", got)
	}
	// Savings has a balance in the history and no row in the file: a row
	// with no row of the file (Row 0).
	if len(k.Rows) != 5 {
		t.Fatalf("%d balances rows, want 5", len(k.Rows))
	}
	if got := testRow(t, k, 0); got.Name != "QBO case Savings" || got.Status != api.StatusError || got.Reason != "The history gives 50.00 debit and the Trial Balance gives 0.00." {
		t.Errorf("the row of Savings: %+v", got)
	}
	// The history entries come in: the check blocks no write.
	if got := testCounts(testKind(t, resp, api.KindHistory)); got["ready: "] != 2 {
		t.Errorf("history rows: %v", got)
	}
}

func TestPlanHistoryBalances_AnotherDayAndNoJournal(t *testing.T) {
	journal := testJournal(t, testCheckBlock("1", "02/01/2026", "100", "10.00")...)
	balances := testBalancesFile(t, "November 30, 2026", [3]string{"QBO case Checking", "", "10.00"})
	resp := testPlanHistory(t, testBalanceSnapshot(), journal, balances)
	if got := testRow(t, testKind(t, resp, api.KindBalances), 6); got.Status != api.StatusError || !strings.Contains(got.Reason, "2026-11-30") {
		t.Errorf("row 6 with another as-of day: %+v", got)
	}
	balances = testBalancesFile(t, "November 29, 2026", [3]string{"QBO case Checking", "", "10.00"})
	resp = testPlanHistory(t, testBalanceSnapshot(), balances)
	testStatus(t, testKind(t, resp, api.KindBalances), 6, api.StatusError, msgNoJournal)
	if len(resp.Writes) != 0 {
		t.Errorf("%d groups without the Journal", len(resp.Writes))
	}
}

func TestPlanHistoryBalances_ASecondRunAndALaterTransaction(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testCheckBlock("1", "02/01/2026", "100", "10.00"), // posted by an earlier run
		testCheckBlock("2", "02/02/2026", "101", "20.00"), // new
		testCheckBlock("3", "11/30/2026", "102", "40.00"), // after the starting date
	)...)
	balances := testBalancesFile(t, "November 29, 2026", [3]string{"QBO case Checking", "", "30.00"})
	snap := testBalanceSnapshot()
	snap.HistoryEntries = []api.HistoryEntryRef{{ID: "snapentry000001", Number: "JE-1", Memo: "QuickBooks Check 100 [QB 1]", Status: "posted"}}
	resp := testPlanHistory(t, snap, journal, balances)
	if got := testCounts(testKind(t, resp, api.KindHistory)); got["skipped: "+reasonExists] != 1 || got["ready: "] != 1 || got["skipped: "+reasonAfterStart] != 1 {
		t.Fatalf("history rows: %v", got)
	}
	k := testKind(t, resp, api.KindBalances)
	testStatus(t, k, 6, api.StatusSkipped, reasonHistoryBalance)
	if got := testRow(t, k, 6).Detail; got != "The history agrees: 30.00 credit." {
		t.Errorf("row 6: detail %q", got)
	}
	if len(k.Rows) != 1 {
		t.Errorf("%d balances rows, want 1: Van:Fuel is an expense account", len(k.Rows))
	}
}
