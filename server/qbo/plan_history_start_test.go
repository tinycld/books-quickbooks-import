package qbo

import (
	"fmt"
	"reflect"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The history start: the refusals of the request, the period of the run, and
// the records before it.

// testPlanStartError is the error of a plan of the Journal of one check with
// the history start and Include history given.
func testPlanStartError(t *testing.T, history bool, start, date string) error {
	t.Helper()
	journal := testJournal(t, testCheckBlock("1", "02/01/2026", "100", "10.00")...)
	req := api.PlanRequest{Date: date, Snapshot: testBalanceSnapshot(), History: history, HistoryStart: start}
	req.Files = []api.PlanFile{{Kind: journal.Kind, Part: journal.Name, Mapping: journal.Mapping, DateFormat: journal.DateFormat}}
	_, err := Planner{NewID: testCounter()}.Plan(req, []File{journal})
	return err
}

func TestPlan_HistoryStartRefusals(t *testing.T) {
	cases := []struct {
		name               string
		history            bool
		start, date, error string
	}{
		{"not a day", true, "2026-13-01", "2026-11-30", `The history start is not a day: "2026-13-01".`},
		{"after the starting date", true, "2026-12-01", "2026-11-30", "The history start 2026-12-01 is after the starting date 2026-11-30."},
		{"on the starting date", true, "2026-11-30", "2026-11-30", ""},
		{"history off", false, "nonsense", "2026-11-30", ""},
	}
	for _, c := range cases {
		err := testPlanStartError(t, c.history, c.start, c.date)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.error {
			t.Errorf("%s: error %q, want %q", c.name, got, c.error)
		}
	}
}

// Until Task 27b the app sends no history start: a history plan of "" starts
// on the first day of the Journal. Task 27b turns this test into the refusal
// of "".
func TestPlan_HistoryStartOldPath(t *testing.T) {
	var r *run
	testProbe(t, func(got *run) { r = got })
	journal := testJournal(t, testBlocks(
		testCheckBlock("1", "03/05/2026", "100", "10.00"), // row 7
		testCheckBlock("2", "06/01/2026", "101", "20.00"), // row 11
	)...)
	resp := testPlanHistoryFrom(t, "", "2026-11-30", testBalanceSnapshot(), journal)
	k := testKind(t, resp, api.KindHistory)
	testStatus(t, k, 7, api.StatusReady, "")
	testStatus(t, k, 11, api.StatusReady, "")
	if r.historyStart != "2026-03-05" || r.openingDay != "2026-03-04" {
		t.Errorf("history start %q, opening day %q; want 2026-03-05, 2026-03-04", r.historyStart, r.openingDay)
	}
	for _, gap := range resp.JournalGaps {
		if gap.From < "2026-03-05" {
			t.Errorf("a gap before the first transaction: %+v", gap)
		}
	}

	// Two files, the later one first: the start is the first day of the
	// earlier file.
	later := testJournalNamed(t, "later.csv", testCheckBlock("2", "06/01/2026", "101", "20.00")...)
	earlier := testJournalNamed(t, "earlier.csv", testCheckBlock("1", "03/05/2026", "100", "10.00")...)
	testPlanHistoryFrom(t, "", "2026-11-30", testBalanceSnapshot(), later, earlier)
	if r.historyStart != "2026-03-05" {
		t.Errorf("history start of two files %q, want 2026-03-05", r.historyStart)
	}

	// No Journal file: no period, and the rows are msgNoJournal as before.
	stock := testStockFile(t, [9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "1", "10.00", "", ""})
	resp = testPlanHistoryFrom(t, "", "2026-11-30", testStockSnapshot(), stock)
	testStatus(t, testKind(t, resp, api.KindInventoryHistory), 6, api.StatusError, msgNoJournal)
	if r.historyStart != "" || r.openingDay != "" {
		t.Errorf("no Journal: history start %q, opening day %q; want none", r.historyStart, r.openingDay)
	}
}

func TestRun_Period(t *testing.T) {
	var r *run
	testProbe(t, func(got *run) { r = got })
	journal := testJournal(t, testCheckBlock("1", "06/01/2026", "100", "10.00")...)
	testPlanHistoryFrom(t, "2026-03-01", "2026-11-30", testBalanceSnapshot(), journal)
	if r.openingDay != "2026-02-28" {
		t.Errorf("opening day %q, want 2026-02-28", r.openingDay)
	}
	for day, want := range map[string]bool{"2026-02-28": false, "2026-03-01": true, "2026-11-30": true, "2026-12-01": false} {
		if got := r.inPeriod(day); got != want {
			t.Errorf("inPeriod(%s) = %v, want %v", day, got, want)
		}
	}
	for start, want := range map[string]string{"2024-03-01": "2024-02-29", "2026-01-01": "2025-12-31"} {
		testPlanHistoryFrom(t, start, "2026-11-30", testBalanceSnapshot(), journal)
		if r.openingDay != want {
			t.Errorf("start %s: opening day %q, want %q", start, r.openingDay, want)
		}
	}
	testPlanOn(t, "2026-11-30", testBalanceSnapshot(), journal)
	if r.historyStart != "" || r.openingDay != "" {
		t.Errorf("history off: history start %q, opening day %q; want none", r.historyStart, r.openingDay)
	}
}

// testUnbalancedBlock is a transaction of testJournal whose debits and
// credits differ.
func testUnbalancedBlock(id, date, num string) [][9]string {
	return [][9]string{
		{id},
		{"", date, "Check", num, "", "", "QBO case Checking", "", "5.00"},
		{"", "", "", "", "", "", "QBO case Van:Fuel", "10.00", ""},
		{"Total for " + id, "", "", "", "", "", "", "10.00", "5.00"},
	}
}

func TestHistoryStart_JournalSkips(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testCheckBlock("1", "02/01/2026", "100", "10.00"), // row 7: before the start
		testCheckBlock("2", "03/02/2026", "101", "20.00"), // row 11
		testCheckBlock("3", "11/30/2026", "102", "30.00"), // row 15: after the starting date
		testUnbalancedBlock("4", "02/15/2026", "103"),     // row 19: before the start, not balanced
	)...)
	resp := testPlanHistoryFrom(t, "2026-03-01", testCaseDate, testBalanceSnapshot(), journal)
	k := testKind(t, resp, api.KindHistory)
	testStatus(t, k, 7, api.StatusSkipped, reasonBeforeStart)
	testStatus(t, k, 11, api.StatusReady, "")
	testStatus(t, k, 15, api.StatusSkipped, reasonAfterStart)
	testStatus(t, k, 19, api.StatusSkipped, reasonBeforeStart)
	entries := testHistoryEntries(t, resp)
	if len(entries) != 1 || entries[0].entry["date"] != "2026-03-02" {
		t.Errorf("entries %+v; want the one of 2026-03-02", entries)
	}

	// A first transaction of the period more than 31 days after the start:
	// the gap of case (a).
	resp = testPlanHistoryFrom(t, "2025-12-01", testCaseDate, testBalanceSnapshot(), journal)
	want := api.JournalGap{From: "2025-12-01", To: "2026-01-31", Text: testGapText("2025-12-01", "2026-01-31")}
	if len(resp.JournalGaps) == 0 || resp.JournalGaps[0] != want {
		t.Errorf("gaps %+v; want first %+v", resp.JournalGaps, want)
	}
}

func TestHistoryStart_StockRows(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testStockBlock("1", "02/01/2026", "Check", "10", "100.00"), // row 7: before the start
		testStockBlock("2", "03/02/2026", "Check", "11", "20.00"),  // row 11
		testStockBlock("3", "11/30/2026", "Check", "12", "10.00"),  // row 15: after the starting date
	)...)
	stock := testStockFile(t,
		[9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "10", "100.00", "10", "100.00"}, // row 6
		[9]string{"QBO case Widget", "03/02/2026", "Check", "11", "", "2", "20.00", "12", "120.00"},   // row 7
		[9]string{"QBO case Widget", "11/30/2026", "Check", "12", "", "1", "10.00", "13", "130.00"},   // row 8
	)
	resp := testPlanHistoryFrom(t, "2026-03-01", testCaseDate, testStockSnapshot(), journal, stock)
	k := testKind(t, resp, api.KindInventoryHistory)
	testStatus(t, k, 6, api.StatusSkipped, reasonBeforeStart)
	testStatus(t, k, 7, api.StatusReady, "")
	testStatus(t, k, 8, api.StatusSkipped, reasonAfterStart)
	h := testKind(t, resp, api.KindHistory)
	testStatus(t, h, 7, api.StatusSkipped, reasonBeforeStart)
	testStatus(t, h, 11, api.StatusReady, "")
	adjustments := 0
	for _, w := range testWrites(resp, api.KindInventoryHistory) {
		if w.Op == api.OpCreate && w.Collection == adjustmentsCollection {
			adjustments++
		}
	}
	if adjustments != 1 {
		t.Errorf("%d adjustments, want 1", adjustments)
	}

	// A row before the start whose Qty is not a number is an Error: its
	// numbers feed the running sums of the item.
	stock = testStockFile(t, [9]string{"QBO case Gadget", "02/01/2026", "Check", "10", "", "x", "100.00", "", ""})
	resp = testPlanHistoryFrom(t, "2026-03-01", testCaseDate, testStockSnapshot(), journal, stock)
	testStatus(t, testKind(t, resp, api.KindInventoryHistory), 6, api.StatusError, msgStockQuantity)
}

func TestHistoryStart_CloseDate(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testCheckBlock("1", "03/02/2026", "100", "10.00"), // row 7
		testCheckBlock("2", "06/01/2026", "101", "20.00"), // row 11
	)...)
	balances := testBalancesFile(t, "Nov 29, 2026", [3]string{"QBO case Checking", "", "30.00"})
	closed := "The books are closed through 2026-02-28."

	snap := testBalanceSnapshot()
	snap.CloseDate = "2026-02-28"
	resp := testPlanHistoryFrom(t, "2026-03-01", testCaseDate, snap, journal, balances)
	testStatus(t, testKind(t, resp, api.KindHistory), 7, api.StatusError, closed)
	testStatus(t, testKind(t, resp, api.KindHistory), 11, api.StatusError, closed)
	for _, row := range testKind(t, resp, api.KindBalances).Rows {
		if row.Status != api.StatusError || row.Reason != closed {
			t.Errorf("balances row %d: %q %q, want the close date Error", row.Row, row.Status, row.Reason)
		}
	}

	snap.CloseDate = "2026-02-27"
	resp = testPlanHistoryFrom(t, "2026-03-01", testCaseDate, snap, journal, balances)
	for _, kind := range []string{api.KindHistory, api.KindBalances} {
		for _, row := range testKind(t, resp, kind).Rows {
			if row.Reason == "The books are closed through 2026-02-27." {
				t.Errorf("%s row %d: the close date Error", kind, row.Row)
			}
		}
	}
}

// testMoveBlock is the rows of one balanced transaction of testJournal with
// no number and no name: amount from the credit account to the debit
// account.
func testMoveBlock(id, date, typ, debit, credit, amount string) [][9]string {
	return [][9]string{
		{id},
		{"", date, typ, "", "", "", debit, amount, ""},
		{"", "", "", "", "", "", credit, "", amount},
		{"Total for " + id, "", "", "", "", "", "", amount, amount},
	}
}

// testNonZero is sums without its 0 values.
func testNonZero(sums map[string]int64) map[string]int64 {
	out := map[string]int64{}
	for id, cents := range sums {
		if cents != 0 {
			out[id] = cents
		}
	}
	return out
}

func TestPeriodSums(t *testing.T) {
	var r *run
	testProbe(t, func(got *run) { r = got })
	snap := testOpenSnapshot()
	snap.HistoryEntries = []api.HistoryEntryRef{{ID: "snapentry000001", Number: "JE-1", Memo: "QuickBooks Check 102 [QB 3]", Status: "posted"}}
	journal := testJournal(t, testBlocks(
		testOpenBlock("1", "03/04/2026", "Invoice", "1002", "QBO case Marina", "100.00"),               // Ready, 30.00 of it open
		testCheckBlock("2", "03/05/2026", "101", "10.00"),                                              // Ready
		testCheckBlock("3", "03/06/2026", "102", "20.00"),                                              // Books holds it
		testCheckBlock("4", "02/01/2026", "103", "40.00"),                                              // before the start
		testCheckBlock("5", "11/30/2026", "104", "80.00"),                                              // after the Starting date
		testMoveBlock("6", "03/07/2026", "Deposit", "QBO case Checking", "QBO case Nowhere", "160.00"), // an account not found
	)...)
	invoices := testOpenInvoices(t, "November 29, 2026",
		[8]string{testBucket},
		[8]string{"", "03/04/2026", "Invoice", "1002", "QBO case Marina", "", "", "30.00"},
		[8]string{testBucketTotal},
	)
	resp := testPlanHistoryFrom(t, "2026-03-01", testCaseDate, snap, journal, invoices)
	h := testKind(t, resp, api.KindHistory)
	testStatus(t, h, 7, api.StatusReady, "")
	testStatus(t, h, 11, api.StatusReady, "")
	testStatus(t, h, 15, api.StatusSkipped, reasonExists)
	// The open invoice moved a part of the A/R line to the clearing account:
	// the written lines put less than 100.00 on Accounts receivable.
	for _, e := range r.history {
		if e.Block.ID != "1" {
			continue
		}
		var out int64
		for _, line := range e.Out {
			if line.account.id == testReceivable {
				out += line.Debit - line.Credit
			}
		}
		if out == 10000 {
			t.Errorf("the open invoice left the A/R line whole: %+v", e.Out)
		}
	}
	want := map[string]int64{"snapcheck000001": -3000, "snapfuela000001": 3000, testReceivable: 10000, "snapsales000001": -10000}
	if got := testNonZero(r.periodSums()); !reflect.DeepEqual(got, want) {
		t.Errorf("periodSums = %v, want %v", got, want)
	}
}

func TestInSums(t *testing.T) {
	var r *run
	testProbe(t, func(got *run) { r = got })
	snap := testStockSnapshot()
	snap.HistoryEntries = []api.HistoryEntryRef{{ID: "snapentry000001", Number: "JE-1", Memo: "QuickBooks Check 12 [QB 3]", Status: "posted"}}
	journal := testJournal(t, testBlocks(
		testStockBlock("1", "02/01/2026", "Check", "10", "10.00"), // before the start
		testStockBlock("2", "03/02/2026", "Check", "11", "10.00"), // Ready
		testStockBlock("3", "03/03/2026", "Check", "12", "10.00"), // Skipped as existing
		testStockBlock("4", "03/04/2026", "Check", "13", "10.00"), // an Error of its stock row
		testCheckBlock("5", "03/05/2026", "104", "10.00"),         // an account not found
		testUnbalancedBlock("6", "03/06/2026", "105"),             // a block problem
		testStockBlock("7", "11/30/2026", "Check", "15", "10.00"), // after the starting date
	)...)
	stock := testStockFile(t,
		[9]string{"QBO case Widget", "03/02/2026", "Check", "11", "", "1", "10.00", "1", "10.00"},
		[9]string{"QBO case Nothing", "03/04/2026", "Check", "13", "", "1", "10.00", "", ""},
	)
	testPlanHistoryFrom(t, "2026-03-01", testCaseDate, snap, journal, stock)
	want := map[string]struct {
		status string
		in     bool
	}{
		"1": {api.StatusSkipped, false},
		"2": {api.StatusReady, true},
		"3": {api.StatusSkipped, true},
		"4": {api.StatusError, true},
		"5": {api.StatusError, false},
		"6": {api.StatusError, false},
		"7": {api.StatusSkipped, false},
	}
	var seen []string
	for _, e := range r.history {
		w, ok := want[e.Block.ID]
		if !ok {
			continue
		}
		seen = append(seen, e.Block.ID)
		if e.status != w.status || r.inSums(e) != w.in {
			t.Errorf("transaction %s: status %q (%s), inSums %v; want %q, %v", e.Block.ID, e.status, e.reason, r.inSums(e), w.status, w.in)
		}
	}
	if len(seen) != len(want) {
		t.Errorf("transactions %v; want 7", seen)
	}
}

// The opening balances at the history start (spec 10.2): fiscal month 1, the
// history start 2026-01-01, the Starting date 2026-11-30.
const (
	testOpeningStart = "2026-01-01"
	testOpeningDate  = "2026-11-30"
	testOpeningDay   = "2025-12-31"
	testOpeningAsOf  = "November 30, 2026"
	testLoan         = "snaploan0000001"
	testOwner        = "snapowner000001"
	testUndeposited  = "snapundep000001"
	testReceivable2  = "snapar000000002"
	testChecking     = "snapcheck000001"
)

// testOpeningSnapshot is testOpenSnapshot with the accounts of the opening
// cases.
func testOpeningSnapshot() api.Snapshot {
	snap := testOpenSnapshot()
	snap.Accounts = append(snap.Accounts,
		api.SnapshotAccount{ID: testLoan, FullName: "QBO case Loan", Type: "long_term_liability", DetailType: "notes_payable"},
		api.SnapshotAccount{ID: testOwner, FullName: "QBO case Owner Equity", Type: "equity", DetailType: "owners_equity"},
		api.SnapshotAccount{ID: testUndeposited, FullName: "QBO case Undeposited", Type: "other_current_asset", DetailType: "undeposited_funds"},
		api.SnapshotAccount{ID: "snappetty000001", FullName: "QBO case Petty", Type: "other_current_asset", DetailType: "other_current_asset"},
		api.SnapshotAccount{ID: testReceivable2, FullName: "QBO case Receivable 2", Type: "accounts_receivable", DetailType: "accounts_receivable"},
	)
	return snap
}

// testPlanOpening plans a history from testOpeningStart through
// testOpeningDate.
func testPlanOpening(t *testing.T, snap api.Snapshot, files ...File) api.PlanResponse {
	t.Helper()
	return testPlanHistoryFrom(t, testOpeningStart, testOpeningDate, snap, files...)
}

// testOpeningNets checks the opening balance entry of the plan (dated the
// opening day, with the import's memo, then posted) and answers the debit
// less the credit of each line by account id.
func testOpeningNets(t *testing.T, resp api.PlanResponse) map[string]int64 {
	t.Helper()
	e := testOneEntry(t, resp, api.KindBalances)
	if e.entry["date"] != testOpeningDay || e.entry["memo"] != testOpeningMemo || e.entry["origin"] != "opening_balance" || e.entry["status"] != "draft" {
		t.Errorf("opening entry %v; want a draft of %s with the import's memo", e.entry, testOpeningDay)
	}
	if post := e.post; post.Kind != api.KindBalances || len(post.Writes) != 1 || post.Writes[0].Op != api.OpUpdate || post.Writes[0].ID != e.id || post.Writes[0].Body != testPostedBody {
		t.Errorf("the group after the entry: %+v; want its post", post)
	}
	nets := map[string]int64{}
	for account, line := range testCheckEntry(t, e) {
		nets[account] = testNet(t, line)
	}
	return nets
}

// testNoOpeningEntry fails when the plan has a group of the kind balances.
func testNoOpeningEntry(t *testing.T, resp api.PlanResponse) {
	t.Helper()
	for _, g := range resp.Writes {
		if g.Kind == api.KindBalances {
			t.Errorf("a group of the kind balances: %+v", g)
		}
	}
}

// testEveryRow fails when a row of the kind has another status or reason.
func testEveryRow(t *testing.T, k api.PlanKind, status, reason string) {
	t.Helper()
	if len(k.Rows) == 0 {
		t.Errorf("%s: no rows", k.Kind)
	}
	for _, row := range k.Rows {
		if row.Status != status || row.Reason != reason {
			t.Errorf("%s row %d (%s): %q %q; want %q %q", k.Kind, row.Row, row.Name, row.Status, row.Reason, status, reason)
		}
	}
}

func TestHistoryOpening_Derived(t *testing.T) {
	journal := testJournal(t, testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00")...)
	rows := [][3]string{
		{"QBO case Checking", "1,000.00", ""},   // row 6
		{"QBO case Loan", "", "400.00"},         // row 7
		{"QBO case Sales", "", "300.00"},        // row 8
		{"QBO case Owner Equity", "", "300.00"}, // row 9
	}
	resp := testPlanOpening(t, testOpeningSnapshot(), journal, testBalancesFile(t, testOpeningAsOf, rows...))
	want := map[string]int64{testChecking: 70000, testLoan: -40000, testOwner: -30000}
	if got := testOpeningNets(t, resp); !reflect.DeepEqual(got, want) {
		t.Errorf("opening lines %v, want %v", got, want)
	}
	k := testKind(t, resp, api.KindBalances)
	testStatus(t, k, 6, api.StatusReady, "")
	if got := testRow(t, k, 6).Detail; got != "Trial Balance 1,000.00 debit, less the period's 300.00 debit: opening balance 700.00 debit." {
		t.Errorf("row 6: detail %q", got)
	}
	testStatus(t, k, 8, api.StatusSkipped, reasonHistoryBalance)
	testStatus(t, testKind(t, resp, api.KindHistory), 7, api.StatusReady, "")

	// Without the Owner Equity row Opening Balance Equity balances the entry.
	resp = testPlanOpening(t, testOpeningSnapshot(), journal, testBalancesFile(t, testOpeningAsOf, rows[:3]...))
	want = map[string]int64{testChecking: 70000, testLoan: -40000, testOBE: -30000}
	if got := testOpeningNets(t, resp); !reflect.DeepEqual(got, want) {
		t.Errorf("without Owner Equity: opening lines %v, want %v", got, want)
	}
}

func TestHistoryOpening_Signs(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testMoveBlock("1", "03/02/2026", "Check", "QBO case Van:Fuel", "QBO case Card", "250.00"),
		testMoveBlock("2", "03/03/2026", "Deposit", "QBO case Savings", "QBO case Sales", "40.00"),
		testMoveBlock("3", "03/04/2026", "Deposit", "QBO case Receivable", "QBO case Sales", "15.00"),
		testMoveBlock("4", "03/05/2026", "Deposit", "QBO case Undeposited", "QBO case Sales", "80.00"),
		testMoveBlock("5", "03/06/2026", "Deposit", "QBO case Checking", "QBO case Sales", "50.00"),
	)...)
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Card", "", "100.00"},    // row 6: a credit account, more period credits than its balance
		[3]string{"QBO case Undeposited", "", ""},   // row 7: both cells blank, period lines
		[3]string{"QBO case Petty", "", ""},         // row 8: both cells blank, no period line
		[3]string{"QBO case Checking", "50.00", ""}, // row 9: opening 0
	)
	resp := testPlanOpening(t, testOpeningSnapshot(), journal, balances)
	want := map[string]int64{"snapcard0000001": 15000, testUndeposited: -8000, testReceivable: -1500, "snapsaving00001": -4000, testOBE: -1500}
	if got := testOpeningNets(t, resp); !reflect.DeepEqual(got, want) {
		t.Errorf("opening lines %v, want %v", got, want)
	}
	k := testKind(t, resp, api.KindBalances)
	testStatus(t, k, 6, api.StatusReady, "")
	if got := testRow(t, k, 6).Detail; got != "Trial Balance 100.00 credit, less the period's 250.00 credit: opening balance 150.00 debit." {
		t.Errorf("row 6: detail %q", got)
	}
	testStatus(t, k, 7, api.StatusReady, "")
	if got := testRow(t, k, 7).Detail; got != "Trial Balance 0.00, less the period's 80.00 debit: opening balance 80.00 credit." {
		t.Errorf("row 7: detail %q", got)
	}
	testStatus(t, k, 8, api.StatusSkipped, reasonNoBalance)
	// An opening of 0 beside rows with lines: no line, Skipped with its
	// derivation.
	testStatus(t, k, 9, api.StatusSkipped, reasonNoBalance)
	if got := testRow(t, k, 9).Detail; got != "Trial Balance 50.00 debit, less the period's 50.00 debit: opening balance 0.00." {
		t.Errorf("row 9: detail %q", got)
	}
	// The accounts with period lines and no row: rows with number 0 after the
	// rows of the file, in the order of their full names.
	if len(k.Rows) != 6 {
		t.Fatalf("%d balances rows, want 6: %+v", len(k.Rows), k.Rows)
	}
	for i, name := range []string{"QBO case Receivable", "QBO case Savings"} {
		row := k.Rows[4+i]
		if row.Row != 0 || row.Name != name || row.Status != api.StatusReady {
			t.Errorf("balances row %d: %+v; want row 0 of %s, Ready", 4+i, row, name)
		}
	}
	if got := k.Rows[5].Detail; got != "Trial Balance 0.00, less the period's 40.00 debit: opening balance 40.00 credit." {
		t.Errorf("the row of Savings: detail %q", got)
	}
}

func TestHistoryOpening_UnreadTransaction(t *testing.T) {
	read := testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00")     // row 7
	unread := testMoveBlock("2", "03/03/2026", "Deposit", "QBO case Checking", "QBO case Nowhere", "200.00") // row 11
	balances := testBalancesFile(t, testOpeningAsOf, [3]string{"QBO case Checking", "1,000.00", ""})
	journal := testJournal(t, testBlocks(read, unread)...)
	resp := testPlanOpening(t, testOpeningSnapshot(), journal, balances)
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, msgHistoryUnread)
	testNoOpeningEntry(t, resp)
	h := testKind(t, resp, api.KindHistory)
	testStatus(t, h, 7, api.StatusReady, "")
	if got := testRow(t, h, 11); got.Status != api.StatusError {
		t.Errorf("the deposit of 200.00: %+v, want an Error", got)
	}

	// The second run, after the user corrected the row: the opening balance
	// holds neither deposit.
	snap := testOpeningSnapshot()
	snap.Accounts = append(snap.Accounts, api.SnapshotAccount{ID: "snapnowhere0001", FullName: "QBO case Nowhere", Type: "income", DetailType: "service_income"})
	snap.HistoryEntries = []api.HistoryEntryRef{{ID: "snapentry000001", Number: "JE-1", Memo: "QuickBooks Deposit [QB 1]", Status: "posted"}}
	resp = testPlanOpening(t, snap, journal, balances)
	if got, want := testOpeningNets(t, resp), map[string]int64{testChecking: 50000, testOBE: -50000}; !reflect.DeepEqual(got, want) {
		t.Errorf("second run: opening lines %v, want %v", got, want)
	}
	h = testKind(t, resp, api.KindHistory)
	testStatus(t, h, 7, api.StatusSkipped, reasonExists)
	testStatus(t, h, 11, api.StatusReady, "")

	for _, c := range []struct {
		name, date string
		unread     bool
	}{
		{"before the history start", "12/15/2025", false},
		{"after the starting date", "12/01/2026", false},
		{"a date that is not read", "13/45/2026", true},
	} {
		other := testMoveBlock("2", c.date, "Deposit", "QBO case Checking", "QBO case Nowhere", "200.00")
		resp := testPlanOpening(t, testOpeningSnapshot(), testJournal(t, testBlocks(read, other)...), balances)
		got := testRow(t, testKind(t, resp, api.KindBalances), 6)
		if (got.Reason == msgHistoryUnread) != c.unread {
			t.Errorf("%s: balances row 6 %q %q; want the unread Error %v", c.name, got.Status, got.Reason, c.unread)
		}
	}

	// An open invoice row's Error spreads to a transaction whose lines are
	// read: its amount is in the sums.
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{testBucket},
		[8]string{"", "03/06/2026", "Invoice", "1004", "QBO case Marina", "", "", "25.00"},
		[8]string{testBucketTotal},
	)
	journal = testJournal(t, testBlocks(read, testOpenBlock("9", "03/06/2026", "Invoice", "1004", "QBO case Marina", "20.00"))...)
	resp = testPlanOpening(t, testOpeningSnapshot(), journal, balances, invoices)
	if got := testRow(t, testKind(t, resp, api.KindHistory), 11); got.Status != api.StatusError {
		t.Errorf("the invoice: %+v, want the Error of its open row", got)
	}
	testStatus(t, testKind(t, resp, api.KindBalances), 6, api.StatusReady, "")
}

func TestHistoryOpening_AllDatesJournalWritesNoEntry(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "1,000.00"),
		testMoveBlock("2", "03/03/2026", "Check", "QBO case Van:Fuel", "QBO case Card", "30.00"),
	)...)
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "1,000.00", ""}, // row 6
		[3]string{"QBO case Card", "", "30.00"},        // row 7
		[3]string{"QBO case Sales", "", "1,000.00"},    // row 8
		[3]string{"QBO case Van:Fuel", "30.00", ""},    // row 9
	)
	resp := testPlanHistoryFrom(t, testHistoryStart, testOpeningDate, testOpeningSnapshot(), journal, balances)
	testNoOpeningEntry(t, resp)
	k := testKind(t, resp, api.KindBalances)
	testStatus(t, k, 6, api.StatusSkipped, reasonNoBalance)
	testStatus(t, k, 7, api.StatusSkipped, reasonNoBalance)
	testStatus(t, k, 8, api.StatusSkipped, reasonHistoryBalance)
	testStatus(t, k, 9, api.StatusSkipped, reasonHistoryBalance)
	if got := testRow(t, k, 6).Detail; got != "Trial Balance 1,000.00 debit, less the period's 1,000.00 debit: opening balance 0.00." {
		t.Errorf("row 6: detail %q", got)
	}
	if got := testRow(t, k, 7).Detail; got != "Trial Balance 30.00 credit, less the period's 30.00 credit: opening balance 0.00." {
		t.Errorf("row 7: detail %q", got)
	}
	if len(k.Rows) != 4 || k.Errors != 0 {
		t.Errorf("%d balances rows, %d Errors; want 4, 0", len(k.Rows), k.Errors)
	}

	// With no Opening Balance Equity account: the entry would have no line,
	// so the account is not needed.
	snap := testOpeningSnapshot()
	snap.Accounts = testWithoutOBE(snap.Accounts)
	resp = testPlanHistoryFrom(t, testHistoryStart, testOpeningDate, snap, journal, balances)
	testNoOpeningEntry(t, resp)
	k = testKind(t, resp, api.KindBalances)
	testStatus(t, k, 6, api.StatusSkipped, reasonNoBalance)
	testStatus(t, k, 7, api.StatusSkipped, reasonNoBalance)
	if k.Errors != 0 {
		t.Errorf("no Opening Balance Equity: %d Errors, want 0: %+v", k.Errors, k.Rows)
	}
}

func TestHistoryOpening_OpeningLess(t *testing.T) {
	journal := testJournal(t, testMoveBlock("1", "03/02/2026", "Check", "QBO case Van:Fuel", "QBO case Sales", "5.00")...)
	balances := testBalancesFile(t, testOpeningAsOf, [3]string{"QBO case Receivable", "500.00", ""})
	var less map[string]int64
	testProbe(t, func(r *run) {
		for id, cents := range less {
			r.openingLess[id] = cents
		}
	})
	plan := func(set map[string]int64) api.PlanResponse {
		less = set
		return testPlanOpening(t, testOpeningSnapshot(), journal, balances)
	}
	resp := plan(map[string]int64{testReceivable: 10000})
	if got, want := testOpeningNets(t, resp), map[string]int64{testReceivable: 40000, testOBE: -40000}; !reflect.DeepEqual(got, want) {
		t.Errorf("opening lines %v, want %v", got, want)
	}

	resp = plan(map[string]int64{testReceivable: 50000})
	testNoOpeningEntry(t, resp)
	testStatus(t, testKind(t, resp, api.KindBalances), 6, api.StatusSkipped, reasonNoBalance)

	// A second Accounts receivable account with no row and no period line.
	resp = plan(map[string]int64{testReceivable: 10000, testReceivable2: 5000})
	if got, want := testOpeningNets(t, resp), map[string]int64{testReceivable: 40000, testReceivable2: -5000, testOBE: -35000}; !reflect.DeepEqual(got, want) {
		t.Errorf("two accounts: opening lines %v, want %v", got, want)
	}
	k := testKind(t, resp, api.KindBalances)
	if len(k.Rows) != 2 || k.Rows[1].Row != 0 || k.Rows[1].Name != "QBO case Receivable 2" || k.Rows[1].Status != api.StatusReady {
		t.Errorf("balances rows %+v; want a Ready row 0 of QBO case Receivable 2", k.Rows)
	}
}

func TestHistoryOpening_BalancesProblem(t *testing.T) {
	testProbe(t, func(r *run) { r.balancesProblem = "x" })
	journal := testJournal(t, testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00")...)
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "1,000.00", ""},
		[3]string{"QBO case Sales", "", "1,000.00"},
	)
	resp := testPlanOpening(t, testOpeningSnapshot(), journal, balances)
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, "x")
	testNoOpeningEntry(t, resp)
}

func TestHistoryOpening_ExistingEntries(t *testing.T) {
	journal := testJournal(t, testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00")...) // row 7
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "1,000.00", ""}, // row 6
		[3]string{"QBO case Loan", "", "400.00"},       // row 7
		[3]string{"QBO case Sales", "", "300.00"},      // row 8
	)
	const openingID = "snapopening0001"
	opening := func(memo, date, status string) api.Snapshot {
		snap := testOpeningSnapshot()
		snap.OpeningBalanceID, snap.OpeningBalanceMemo, snap.OpeningBalanceDate, snap.OpeningBalanceStatus = openingID, memo, date, status
		return snap
	}

	// The history's own entry, posted: the balance sheet rows are Skipped and
	// the transactions come in.
	resp := testPlanOpening(t, opening(testOpeningMemo, testOpeningDay, "posted"), journal, balances)
	k := testKind(t, resp, api.KindBalances)
	testStatus(t, k, 6, api.StatusSkipped, testExistsReason)
	testStatus(t, k, 7, api.StatusSkipped, testExistsReason)
	testNoOpeningEntry(t, resp)
	testStatus(t, testKind(t, resp, api.KindHistory), 7, api.StatusReady, "")

	// The history's own entry, a draft: it is posted, nothing is created.
	resp = testPlanOpening(t, opening(testOpeningMemo, testOpeningDay, "draft"), journal, balances)
	var groups []api.WriteGroup
	for _, g := range resp.Writes {
		if g.Kind == api.KindBalances {
			groups = append(groups, g)
		}
	}
	if len(groups) != 1 || len(groups[0].Writes) != 1 || groups[0].Writes[0].Op != api.OpUpdate || groups[0].Writes[0].ID != openingID || groups[0].Writes[0].Body != testPostedBody {
		t.Errorf("balances groups %+v; want one post of %s", groups, openingID)
	}
	testStatus(t, testKind(t, resp, api.KindBalances), 6, api.StatusReady, "")
	testStatus(t, testKind(t, resp, api.KindHistory), 7, api.StatusReady, "")

	// An opening entry that is not the history's own: another memo, or the
	// import's memo on the Starting date (a cutover's).
	for _, c := range []struct{ name, memo, date string }{
		{"another memo", "Opening balances", testOpeningDay},
		{"a cutover's entry", testOpeningMemo, testOpeningDate},
	} {
		resp := testPlanOpening(t, opening(c.memo, c.date, "posted"), journal, balances)
		testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, msgHistoryForeignOpening)
		testEveryRow(t, testKind(t, resp, api.KindHistory), api.StatusError, msgHistoryForeignOpening)
		testNoOpeningEntry(t, resp)
		if writes := testWrites(resp, api.KindHistory); len(writes) != 0 {
			t.Errorf("%s: %d history writes", c.name, len(writes))
		}
	}

	// A transaction that Books holds stays Skipped as existing.
	snap := opening("Opening balances", testOpeningDay, "posted")
	snap.HistoryEntries = []api.HistoryEntryRef{{ID: "snapentry000001", Number: "JE-1", Memo: "QuickBooks Deposit [QB 1]", Status: "posted"}}
	resp = testPlanOpening(t, snap, journal, balances)
	testStatus(t, testKind(t, resp, api.KindHistory), 7, api.StatusSkipped, reasonExists)
}

// Uses 4 and 5 of spec 4.1.2 for the history's entry: an account with a line
// and Opening Balance Equity come in active.
func TestHistoryOpening_HiddenAccountsAreUsed(t *testing.T) {
	// A Desktop Journal (a run of two sources is refused) whose Account cells
	// are full names with no number.
	journal := testFile(t, api.KindHistory, "case-hidden-journal.csv", testCSV(t,
		[]string{"Trans #", "Type", "Date", "Num", "Name", "Memo", "Account", "Debit", "Credit"},
		[]string{"201", "Transfer", "11/02/2026", "", "", "", "Checking", "", "10.00"},
		[]string{"", "", "", "", "", "", "Group:Live", "10.00", ""},
		[]string{"", "", "", "", "", "", "", "10.00", "10.00"},
	), nil)
	balances := testHiddenBalances(t, []string{"Old Bank", "100.00", ""}, []string{"Checking", "", "60.00"}, []string{"Old Sales", "", "40.00"})
	resp := testPlanHistoryFrom(t, testOpeningStart, testHiddenDate, api.Snapshot{}, testHiddenNoStock(t), journal, balances)
	testStatus(t, testKind(t, resp, api.KindHistory), 2, api.StatusReady, "")
	testStatus(t, testKind(t, resp, api.KindBalances), 3, api.StatusReady, "")
	// Old Bank 100.00, Checking 50.00 credit, Group:Live 10.00 credit: Opening
	// Balance Equity balances the entry with 40.00 credit.
	id := func(line int) string {
		w, _ := testWriteOf(t, resp, api.KindAccounts, line)
		return w.ID
	}
	want := map[string]int64{id(testLineOldBank): 10000, id(testLineChecking): -5000, id(testLineGroupLive): -1000, id(testLineOBE): -4000}
	if got := testOpeningNets(t, resp); !reflect.DeepEqual(got, want) {
		t.Errorf("opening lines %v, want %v", got, want)
	}
	testHidden(t, resp, api.KindAccounts, testLineOldBank, false, detailHiddenUsed)
	testHidden(t, resp, api.KindAccounts, testLineOBE, false, detailHiddenUsed)
}

// An account that is inactive in Books with a line in the entry is an Error,
// for a row of the file and for a row with number 0 alike: Books refuses a
// post to an inactive account.
func TestHistoryOpening_InactiveAccount(t *testing.T) {
	const old = "snapold00000001"
	journal := testJournal(t, testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00")...)
	var less map[string]int64
	testProbe(t, func(r *run) {
		for id, cents := range less {
			r.openingLess[id] = cents
		}
	})
	plan := func(set map[string]int64, rows ...[3]string) api.PlanResponse {
		less = set
		return testPlanOpening(t, testOpeningSnapshot(), journal, testBalancesFile(t, testOpeningAsOf, rows...))
	}
	checking := [3]string{"QBO case Checking", "1,000.00", ""} // row 6
	inactive := fmt.Sprintf(msgInactiveF, "QBO case Old")

	// A row of the file with both cells blank.
	resp := plan(map[string]int64{old: 2000}, checking, [3]string{"QBO case Old", "", ""})
	k := testKind(t, resp, api.KindBalances)
	testStatus(t, k, 6, api.StatusReady, "")
	testStatus(t, k, 7, api.StatusError, inactive)
	if got, want := testOpeningNets(t, resp), map[string]int64{testChecking: 70000, testOBE: -70000}; !reflect.DeepEqual(got, want) {
		t.Errorf("a row of the file: opening lines %v, want %v", got, want)
	}

	// No row of the file: the row with number 0.
	resp = plan(map[string]int64{old: 2000}, checking)
	k = testKind(t, resp, api.KindBalances)
	if len(k.Rows) != 2 || k.Rows[1].Row != 0 || k.Rows[1].Name != "QBO case Old" || k.Rows[1].Status != api.StatusError || k.Rows[1].Reason != inactive {
		t.Errorf("balances rows %+v; want a row 0 of QBO case Old, the Error %q", k.Rows, inactive)
	}
	if got, want := testOpeningNets(t, resp), map[string]int64{testChecking: 70000, testOBE: -70000}; !reflect.DeepEqual(got, want) {
		t.Errorf("a row 0: opening lines %v, want %v", got, want)
	}

	// No line: Skipped as before.
	resp = plan(nil, checking, [3]string{"QBO case Old", "", ""})
	testStatus(t, testKind(t, resp, api.KindBalances), 7, api.StatusSkipped, reasonNoBalance)
}

// A file row of an inactive account with a Trial Balance amount is decided by
// its derived line, as a row 0 is: a line of 0 is Skipped with the
// derivation, any other line is the Error.
func TestHistoryOpening_InactiveFileRowByDerivedLine(t *testing.T) {
	const old = "snapold00000001"
	journal := testJournal(t, testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00")...)
	var less int64
	testProbe(t, func(r *run) { r.openingLess[old] = less })
	checking := [3]string{"QBO case Checking", "1,000.00", ""} // row 6
	plan := func(openingLess int64) api.PlanResponse {
		less = openingLess
		return testPlanOpening(t, testOpeningSnapshot(), journal, testBalancesFile(t, testOpeningAsOf, checking, [3]string{"QBO case Old", "200.00", ""}))
	}

	// The period's lines bring the balance: the derived line is 0.
	resp := plan(20000)
	k := testKind(t, resp, api.KindBalances)
	testStatus(t, k, 7, api.StatusSkipped, reasonNoBalance)
	if got, want := testRow(t, k, 7).Detail, fmt.Sprintf(detailDerivedF, "200.00 debit", "0.00", "200.00 debit"); got != want {
		t.Errorf("detail %q; want %q", got, want)
	}
	if got, want := testOpeningNets(t, resp), map[string]int64{testChecking: 70000, testOBE: -70000}; !reflect.DeepEqual(got, want) {
		t.Errorf("a derived line of 0: opening lines %v, want %v", got, want)
	}

	// A line of 200.00 is refused.
	resp = plan(0)
	testStatus(t, testKind(t, resp, api.KindBalances), 7, api.StatusError, fmt.Sprintf(msgInactiveF, "QBO case Old"))
}

// The rows that historyBalanceRows keeps hold the Trial Balance amounts after
// planHistoryOpening: Tasks 15 and 17 read them.
func TestHistoryOpening_KeepsTheTrialBalanceRows(t *testing.T) {
	var r *run
	testProbe(t, func(got *run) { r = got })
	journal := testJournal(t, testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00")...)
	resp := testPlanOpening(t, testOpeningSnapshot(), journal, testBalancesFile(t, testOpeningAsOf, [3]string{"QBO case Checking", "1,000.00", ""}))
	if got, want := testOpeningNets(t, resp), map[string]int64{testChecking: 70000, testOBE: -70000}; !reflect.DeepEqual(got, want) {
		t.Errorf("opening lines %v, want %v", got, want)
	}
	rows := r.historyBalanceRows()
	if len(rows) != 1 || rows[0].amount != 100000 || rows[0].status != api.StatusReady || rows[0].detail != "" {
		t.Errorf("historyBalanceRows after the plan: %+v; want the Trial Balance row, 1,000.00 debit", rows)
	}
}

func TestHistoryOpening_NoTrialBalance(t *testing.T) {
	journal := testJournal(t, testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00")...)
	resp := testPlanOpening(t, testOpeningSnapshot(), journal)
	if got := testHasNote(resp, fmt.Sprintf(noteNoTrialBalanceF, testOpeningDate)); got != 1 {
		t.Errorf("notes %q; want the note of the missing Trial Balance", resp.Notes)
	}
	testNoOpeningEntry(t, resp)

	balances := testBalancesFile(t, "November 29, 2026", [3]string{"QBO case Checking", "1,000.00", ""})
	resp = testPlanOpening(t, testOpeningSnapshot(), journal, balances)
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, fmt.Sprintf(msgAsOfF, "2026-11-29", testOpeningDate))
	testNoOpeningEntry(t, resp)
	if got := testHasNote(resp, fmt.Sprintf(noteNoTrialBalanceF, testOpeningDate)); got != 0 {
		t.Errorf("the note of the missing Trial Balance with the file")
	}
}
