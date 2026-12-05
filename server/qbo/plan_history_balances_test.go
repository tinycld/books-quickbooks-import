package qbo

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The balances with Include history on. The rules of the opening balance
// entry are tested in plan_history_start_test.go (TestHistoryOpening_*).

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

// The Journal of the real set is All Dates and the history starts before it:
// every balance sheet account opens at 0, so no opening entry is written
// (spec 10.2).
func TestPlanHistoryBalances_TheRealSetWritesNoEntry(t *testing.T) {
	resp := testRealPlanHistory(t, api.Snapshot{}, testHistorySet(t)...)
	k := testKind(t, resp, api.KindBalances)
	counts := testCounts(k)
	derived := counts["skipped: "+reasonNoBalance]
	if len(counts) != 2 || derived == 0 || derived+counts["skipped: "+reasonHistoryBalance] != len(k.Rows) {
		t.Fatalf("balances rows: %v, want every row Skipped: no balance or the history brings the balance", counts)
	}
	for _, row := range k.Rows {
		switch {
		case row.Reason == reasonHistoryBalance && row.Detail != "":
			t.Errorf("%s: income or expense row with detail %q", row.Name, row.Detail)
		case row.Reason == reasonNoBalance && (!strings.HasPrefix(row.Detail, "Trial Balance ") || !strings.HasSuffix(row.Detail, ": opening balance 0.00.")):
			t.Errorf("%s: detail %q, want an opening balance of 0.00", row.Name, row.Detail)
		}
		// The Trial Balance of the real set: Checking 1,201.00 debit.
		if row.Name == "Checking" && row.Detail != "Trial Balance 1,201.00 debit, less the period's 1,201.00 debit: opening balance 0.00." {
			t.Errorf("Checking: detail %q", row.Detail)
		}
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

func TestPlanHistoryBalances_OpeningStock(t *testing.T) {
	var openingDay string
	testProbe(t, func(r *run) { openingDay = r.openingDay })
	resp := testRealPlanHistory(t, api.Snapshot{}, testHistorySet(t)...)
	inv := testKind(t, resp, "inventory")
	if counts := testCounts(inv); counts["ready: "] != len(inv.Rows) || len(inv.Rows) == 0 {
		t.Errorf("inventory rows: %v, want every row Ready", counts)
	}
	// Without the Inventory history file the Summary is the opening stock at
	// the history start (spec 10.5.5).
	stocked := 0
	for _, w := range testWrites(resp, "products") {
		b := testBody(t, w)
		if b["type"] != "inventory" {
			continue
		}
		stocked++
		if b["opening_date"] != openingDay {
			t.Errorf("%s: opening date %v, want %s", w.Name, b["opening_date"], openingDay)
		}
	}
	if stocked == 0 || stocked != len(inv.Rows) {
		t.Fatalf("%d Inventory items and %d Inventory value rows, want one row for each item", stocked, len(inv.Rows))
	}
	noDetail := fmt.Sprintf(noteNoDetailF, testDate)
	if testHasNote(resp, noDetail) != 1 {
		t.Errorf("notes = %q, want %q", resp.Notes, noDetail)
	}
	with := testRealPlanHistory(t, api.Snapshot{}, append(testHistorySet(t), testRealFile(t, api.KindInventoryHistory, "testdrive-inventory-valuation-detail.csv"))...)
	if testHasNote(with, noDetail) != 0 {
		t.Error("the note of the missing Inventory history, with the file")
	}
	// With both inventory files the Summary less the period is the opening
	// stock: the real set is All Dates, so every opening is 0 and 0, and each
	// Inventory value row is Ready with its derivation.
	inv = testKind(t, with, "inventory")
	if counts := testCounts(inv); counts["ready: "] != len(inv.Rows) || len(inv.Rows) != stocked {
		t.Errorf("with the file, inventory rows: %v, want %d Ready", counts, stocked)
	}
	for _, row := range inv.Rows {
		if !strings.HasPrefix(row.Detail, "On hand ") || !strings.HasSuffix(row.Detail, ": opening stock 0 at 0.00.") {
			t.Errorf("with the file, inventory row %d: detail %q, want an opening stock of 0", row.Row, row.Detail)
		}
	}
	for _, w := range testWrites(with, "products") {
		if _, has := testBody(t, w)["opening_quantity"]; has {
			t.Errorf("with the file, %s has opening stock", w.Name)
		}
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
	for _, note := range resp.Notes {
		if strings.HasPrefix(note, formatStart(noteNoDetailF)) {
			t.Errorf("note %q, want no note of the missing Inventory history", note)
		}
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
	// The detail names the missing Journal, as the Error note does.
	if told := testDetailCount(t, resp, detailNoJournalStock); told != stocked {
		t.Errorf("%d product rows say that the Journal is missing, want %d", told, stocked)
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
	// The posted transaction counts in the period, the later one does not:
	// Checking opens at 0 and no opening entry is written.
	k := testKind(t, resp, api.KindBalances)
	testStatus(t, k, 6, api.StatusSkipped, reasonNoBalance)
	if got := testRow(t, k, 6).Detail; got != "Trial Balance 30.00 credit, less the period's 30.00 credit: opening balance 0.00." {
		t.Errorf("row 6: detail %q", got)
	}
	if len(k.Rows) != 1 {
		t.Errorf("%d balances rows, want 1: Van:Fuel is an expense account", len(k.Rows))
	}
	testNoOpeningEntry(t, resp)
}

// The files of TestHistoryOpening_Derived (part 2 Task 13), and a period
// transaction of 100.00 to Checking against Sales, dated before the deposit,
// that a later run adds. Sales is the Trial Balance's amount of the run: the
// history starts on the first day of the fiscal year (case a of spec 10.3), so
// it must agree with the period.
var (
	testGuardDeposit = testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00")
	testGuardReceipt = testMoveBlock("2", "01/15/2026", "Sales Receipt", "QBO case Checking", "QBO case Sales", "100.00")
)

func testGuardBalances(t *testing.T, sales string, more ...[3]string) File {
	t.Helper()
	return testBalancesFile(t, testOpeningAsOf, append([][3]string{
		{"QBO case Checking", "1,000.00", ""},   // row 6
		{"QBO case Loan", "", "400.00"},         // row 7
		{"QBO case Sales", "", sales},           // row 8
		{"QBO case Owner Equity", "", "300.00"}, // row 9
	}, more...)...)
}

// testGuardSnapshot is Books after the first run: the deposit posted and, with
// status not "", the history's own opening balance entry with the lines.
func testGuardSnapshot(status string, lines []api.OpeningLine) api.Snapshot {
	snap := testOpeningSnapshot()
	snap.HistoryEntries = []api.HistoryEntryRef{{ID: "snapentry000001", Number: "JE-1", Memo: "QuickBooks Deposit [QB 1]", Status: "posted"}}
	if status != "" {
		snap.OpeningBalanceID, snap.OpeningBalanceMemo, snap.OpeningBalanceDate, snap.OpeningBalanceStatus = "snapopening0001", testOpeningMemo, testOpeningDay, status
		snap.OpeningBalanceLines = lines
	}
	return snap
}

// testGuardHeld checks a run that the guard holds: each balances row and the
// new transaction are the Error, the deposit that Books holds stays Skipped,
// and nothing of the balances kind or of the history is written.
func testGuardHeld(t *testing.T, resp api.PlanResponse) {
	t.Helper()
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, msgOpeningLinesDiffer)
	testNoOpeningEntry(t, resp)
	testWantRow(t, resp, "Sales Receipt", api.StatusError, msgOpeningLinesDiffer)
	testWantRow(t, resp, "Deposit", api.StatusSkipped, reasonExists)
	if writes := testWrites(resp, api.KindHistory); len(writes) != 0 {
		t.Errorf("%d history writes, want none", len(writes))
	}
}

func TestHistoryOpening_BooksLinesDiffer(t *testing.T) {
	// Run 1: Checking 700.00 Dr, Loan 400.00 Cr, Owner Equity 300.00 Cr.
	run1 := []File{testJournal(t, testGuardDeposit...), testGuardBalances(t, "300.00")}
	first := testPlanOpening(t, testOpeningSnapshot(), run1...)
	want := map[string]int64{testChecking: 70000, testLoan: -40000, testOwner: -30000}
	if got := testOpeningNets(t, first); !reflect.DeepEqual(got, want) {
		t.Fatalf("run 1: opening lines %v, want %v", got, want)
	}
	lines := testOpeningLinesOf(t, first)
	if len(lines) != 3 {
		t.Fatalf("run 1: %d opening lines, want 3", len(lines))
	}

	// Run 2: Books has the entry with the same lines in another order, one of
	// them split in two, and a line of 0.
	same := []api.OpeningLine{
		{Account: testOwner, Credit: 30000},
		{Account: "snappetty000001"},
		{Account: testChecking, Debit: 50000},
		{Account: testLoan, Credit: 40000},
		{Account: testChecking, Debit: 20000},
	}
	resp := testPlanOpening(t, testGuardSnapshot("posted", same), run1...)
	k := testKind(t, resp, api.KindBalances)
	for _, row := range []int{6, 7, 9} {
		testStatus(t, k, row, api.StatusSkipped, testExistsReason)
	}
	testNoErrorRows(t, resp)
	testNoOpeningEntry(t, resp)
	testWantRow(t, resp, "Deposit", api.StatusSkipped, reasonExists)

	// Run 3: the files add the receipt; Books has run 1's entry.
	run3 := []File{testJournal(t, testBlocks(testGuardDeposit, testGuardReceipt)...), testGuardBalances(t, "400.00")}
	testGuardHeld(t, testPlanOpening(t, testGuardSnapshot("posted", lines), run3...))

	// The receipt as a draft that an earlier run wrote: the guard holds it, so
	// it is not posted.
	held := testGuardSnapshot("posted", lines)
	held.HistoryEntries = append(held.HistoryEntries, api.HistoryEntryRef{ID: "snapentry000002", Memo: "QuickBooks Sales Receipt [QB 2]", Status: "draft"})
	testGuardHeld(t, testPlanOpening(t, held, run3...))

	// A draft of the own entry with other lines: the same Errors, and the
	// draft is not posted.
	other := []api.OpeningLine{{Account: testChecking, Debit: 70000}, {Account: testLoan, Credit: 40000}, {Account: testOBE, Credit: 30000}}
	testGuardHeld(t, testPlanOpening(t, testGuardSnapshot("draft", other), run3...))
	resp = testPlanOpening(t, testGuardSnapshot("draft", other), run1...)
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, msgOpeningLinesDiffer)
	testNoOpeningEntry(t, resp)
	testWantRow(t, resp, "Deposit", api.StatusSkipped, reasonExists)
}

func TestHistoryOpening_HeldUntilVoid(t *testing.T) {
	first := testPlanOpening(t, testOpeningSnapshot(), testJournal(t, testGuardDeposit...), testGuardBalances(t, "300.00"))
	lines := testOpeningLinesOf(t, first)

	// Run 3, with an invoice of the period that has an open item: the open
	// item row follows its held transaction.
	invoice := testOpenBlock("9", "03/06/2026", "Invoice", "1004", "QBO case Marina", "25.00")
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{testBucket},
		[8]string{"", "03/06/2026", "Invoice", "1004", "QBO case Marina", "", "", "25.00"}, // row 7
		[8]string{testBucketTotal},
	)
	withOpen := []File{
		testJournal(t, testBlocks(testGuardDeposit, testGuardReceipt, invoice)...),
		testGuardBalances(t, "425.00", [3]string{"QBO case Receivable", "25.00", ""}),
		invoices,
	}
	resp := testPlanOpening(t, testGuardSnapshot("posted", lines), withOpen...)
	testGuardHeld(t, resp)
	invoiceRow := "Invoice 1004 · QBO case Marina"
	testWantRow(t, resp, invoiceRow, api.StatusError, msgOpeningLinesDiffer)
	testStatus(t, testKind(t, resp, api.KindOpenInvoices), 7, api.StatusError, fmt.Sprintf(msgStockBlockF, invoiceRow, msgOpeningLinesDiffer))

	// The next run after the void: a new opening entry of run 3's files, and
	// the held transaction.
	run3 := []File{testJournal(t, testBlocks(testGuardDeposit, testGuardReceipt)...), testGuardBalances(t, "400.00")}
	resp = testPlanOpening(t, testGuardSnapshot("", nil), run3...)
	want := map[string]int64{testChecking: 60000, testLoan: -40000, testOwner: -30000, testOBE: 10000}
	got := testOpeningNets(t, resp)
	t.Logf("after the void: opening lines %v", got)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("after the void: opening lines %v, want %v", got, want)
	}
	testWantRow(t, resp, "Sales Receipt", api.StatusReady, "")
	testWantRow(t, resp, "Deposit", api.StatusSkipped, reasonExists)
	testNoErrorRows(t, resp)
}

// testNoGuardError fails when a row of the plan has the guard's Error.
func testNoGuardError(t *testing.T, resp api.PlanResponse) {
	t.Helper()
	for _, k := range resp.Kinds {
		for _, row := range k.Rows {
			if strings.Contains(row.Reason, msgOpeningLinesDiffer) {
				t.Errorf("%s row %d (%s): %q", k.Kind, row.Row, row.Name, row.Reason)
			}
		}
	}
}

// Ruling 102: while the balances rows have another Error, the guard is off.
// The Trial Balance's Accounts receivable does not agree with the A/R Aging
// Detail, and Books has the own entry with other lines: the balances rows keep
// the sum Error.
func TestHistoryOpening_GuardYieldsToTheSumError(t *testing.T) {
	first := testPlanOpening(t, testOpeningSnapshot(), testJournal(t, testGuardDeposit...), testGuardBalances(t, "300.00"))
	lines := testOpeningLinesOf(t, first)
	invoice := testOpenBlock("9", "03/06/2026", "Invoice", "1004", "QBO case Marina", "25.00")
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{testBucket},
		[8]string{"", "03/06/2026", "Invoice", "1004", "QBO case Marina", "", "", "25.00"}, // row 7
		[8]string{testBucketTotal},
	)
	files := []File{
		testJournal(t, testBlocks(testGuardDeposit, testGuardReceipt, invoice)...),
		testGuardBalances(t, "425.00", [3]string{"QBO case Receivable", "30.00", ""}),
		invoices,
	}
	resp := testPlanOpening(t, testGuardSnapshot("posted", lines), files...)
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, testSumText("A/R Aging Detail", "25.00", "30.00", "Accounts receivable"))
	testNoGuardError(t, resp)
	testNoOpeningEntry(t, resp)
}

// With Books' own entry, the balances rows never get the Error of the Opening
// Balance Equity account (the part is Skipped or its draft is posted), so the
// guard holds with an inactive account too: its line is keyed by the account of
// the detail, inactive or not.
func TestHistoryOpening_GuardWithInactiveOBE(t *testing.T) {
	run3 := []File{testJournal(t, testBlocks(testGuardDeposit, testGuardReceipt)...), testGuardBalances(t, "400.00")}
	other := []api.OpeningLine{{Account: testChecking, Debit: 70000}, {Account: testLoan, Credit: 40000}, {Account: testOBE, Credit: 30000}}
	same := []api.OpeningLine{{Account: testChecking, Debit: 60000}, {Account: testLoan, Credit: 40000}, {Account: testOwner, Credit: 30000}, {Account: testOBE, Debit: 10000}}
	inactive := func(status string, lines []api.OpeningLine) api.Snapshot {
		snap := testGuardSnapshot(status, lines)
		for i := range snap.Accounts {
			if snap.Accounts[i].DetailType == "opening_balance_equity" {
				snap.Accounts[i].Inactive = true
			}
		}
		return snap
	}
	for _, status := range []string{"posted", "draft"} {
		testGuardHeld(t, testPlanOpening(t, inactive(status, other), run3...))
		testNoGuardError(t, testPlanOpening(t, inactive(status, same), run3...))
	}
}

// With no Opening Balance Equity account at all, the lines are compared
// without the equity line on both sides: both entries balance, so the other
// lines decide.
func TestHistoryOpening_GuardWithoutOBE(t *testing.T) {
	run3 := []File{testJournal(t, testBlocks(testGuardDeposit, testGuardReceipt)...), testGuardBalances(t, "400.00")}
	other := []api.OpeningLine{{Account: testChecking, Debit: 70000}, {Account: testLoan, Credit: 40000}, {Account: testOwner, Credit: 30000}}
	same := []api.OpeningLine{{Account: testChecking, Debit: 60000}, {Account: testLoan, Credit: 40000}, {Account: testOwner, Credit: 30000}}
	without := func(status string, lines []api.OpeningLine) api.Snapshot {
		snap := testGuardSnapshot(status, lines)
		snap.Accounts = testWithoutOBE(snap.Accounts)
		return snap
	}
	for _, status := range []string{"posted", "draft"} {
		testGuardHeld(t, testPlanOpening(t, without(status, other), run3...))
		testNoGuardError(t, testPlanOpening(t, without(status, same), run3...))
	}
}

// With many Opening Balance Equity accounts, a Trial Balance row on one of them
// is no line of the compare, so it does not count toward the limit of an entry:
// at exactly maxEntryLines compared lines (and the equity line that is dropped)
// the files still give an entry, and the same lines in Books are no difference.
func TestHistoryOpening_GuardCountsTheLimitWithoutEquityRows(t *testing.T) {
	snap := testOpeningSnapshot()
	snap.Accounts = append(snap.Accounts, api.SnapshotAccount{ID: "snapobe00000002", FullName: "QBO case Equity Two", Type: "equity", DetailType: "opening_balance_equity"})
	balances := [][3]string{{"QBO case Equity Two", "5.00", ""}}
	var lines []api.OpeningLine
	// maxEntryLines-3 accounts, the Owner line and the Checking line that the
	// deposit of the history derives: maxEntryLines-1 compared lines, and the
	// equity line that is dropped after is the one at the limit.
	for i := range maxEntryLines - 3 {
		id := fmt.Sprintf("snaplimit%06d", i)
		name := fmt.Sprintf("QBO case Limit %04d", i)
		snap.Accounts = append(snap.Accounts, api.SnapshotAccount{ID: id, FullName: name, Type: "other_current_asset", DetailType: "other_current_asset"})
		balances = append(balances, [3]string{name, "1.00", ""})
		lines = append(lines, api.OpeningLine{Account: id, Debit: 100})
	}
	owner := int64(maxEntryLines-3) * 100
	balances = append(balances, [3]string{"QBO case Owner Equity", "", fmt.Sprintf("%d.00", maxEntryLines-3)})
	lines = append(lines, api.OpeningLine{Account: testOwner, Credit: owner}, api.OpeningLine{Account: testChecking, Credit: 30000})

	snap.HistoryEntries = []api.HistoryEntryRef{{ID: "snapentry000001", Number: "JE-1", Memo: "QuickBooks Deposit [QB 1]", Status: "posted"}}
	snap.OpeningBalanceID, snap.OpeningBalanceMemo, snap.OpeningBalanceDate, snap.OpeningBalanceStatus = "snapopening0001", testOpeningMemo, testOpeningDay, "posted"
	snap.OpeningBalanceLines = lines
	resp := testPlanOpening(t, snap, testJournal(t, testGuardDeposit...), testBalancesFile(t, testOpeningAsOf, balances...))
	testNoGuardError(t, resp)
}

// The derived lines have the limits of the write (entryLines): files that give
// more lines than Books takes give no entry, so no entry in Books is theirs,
// not even one that claims their lines. Files that give no line hold the
// period while Books has an entry with lines.
func TestHistoryOpening_GuardHasTheEntryLimits(t *testing.T) {
	snap := testOpeningSnapshot()
	balances := [][3]string{{"QBO case Checking", "300.00", ""}, {"QBO case Sales", "", "300.00"}}
	var lines []api.OpeningLine
	for i := range maxEntryLines + 1 {
		id := fmt.Sprintf("snaplimit%06d", i)
		name := fmt.Sprintf("QBO case Limit %04d", i)
		snap.Accounts = append(snap.Accounts, api.SnapshotAccount{ID: id, FullName: name, Type: "other_current_asset", DetailType: "other_current_asset"})
		balances = append(balances, [3]string{name, "1.00", ""})
		lines = append(lines, api.OpeningLine{Account: id, Debit: 100})
	}
	balances = append(balances, [3]string{"QBO case Owner Equity", "", fmt.Sprintf("%d.00", maxEntryLines+1)})
	lines = append(lines, api.OpeningLine{Account: testOwner, Credit: int64(maxEntryLines+1) * 100})
	journal := testJournal(t, testGuardDeposit...)

	first := testPlanOpening(t, snap, journal, testBalancesFile(t, testOpeningAsOf, balances...))
	// Row 8 is the first Limit row.
	testStatus(t, testKind(t, first, api.KindBalances), 8, api.StatusError, fmt.Sprintf(msgTooManyLinesF, maxEntryLines+2))

	held := snap
	held.HistoryEntries = []api.HistoryEntryRef{{ID: "snapentry000001", Number: "JE-1", Memo: "QuickBooks Deposit [QB 1]", Status: "posted"}}
	held.OpeningBalanceID, held.OpeningBalanceMemo, held.OpeningBalanceDate, held.OpeningBalanceStatus = "snapopening0001", testOpeningMemo, testOpeningDay, "posted"
	held.OpeningBalanceLines = lines
	resp := testPlanOpening(t, held, journal, testBalancesFile(t, testOpeningAsOf, balances...))
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, msgOpeningLinesDiffer)
	testNoOpeningEntry(t, resp)

	// No line: every balance sheet account opens at 0.
	zero := testGuardSnapshot("posted", []api.OpeningLine{{Account: testChecking, Debit: 30000}, {Account: testOwner, Credit: 30000}})
	resp = testPlanOpening(t, zero, testJournal(t, testGuardDeposit...), testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "300.00", ""}, [3]string{"QBO case Sales", "", "300.00"}))
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, msgOpeningLinesDiffer)
	testNoOpeningEntry(t, resp)
}
