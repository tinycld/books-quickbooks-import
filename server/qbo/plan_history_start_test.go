package qbo

import (
	"fmt"
	"reflect"
	"strings"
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

func TestFiscalYearStart(t *testing.T) {
	cases := []struct {
		day   string
		month int
		want  string
	}{
		{"2026-11-30", 1, "2026-01-01"},
		{"2026-11-30", 7, "2026-07-01"},
		{"2026-03-15", 7, "2025-07-01"},
		{"2026-03-15", 12, "2025-12-01"},
		{"2026-12-01", 12, "2026-12-01"},
		{"2026-11-30", 0, "2026-01-01"},
		{"2026-11-30", 13, "2026-01-01"},
	}
	for _, c := range cases {
		if got := fiscalYearStart(c.day, c.month); got != c.want {
			t.Errorf("fiscalYearStart(%s, %d) = %s, want %s", c.day, c.month, got, c.want)
		}
	}
	// Every caller passes a validated day: another text is a bug.
	for _, day := range []string{"", "2026", "11/30/2026"} {
		func() {
			defer func() {
				got, _ := recover().(string)
				if want := fmt.Sprintf("fiscalYearStart: %q is not a YYYY-MM-DD day", day); got != want {
					t.Errorf("fiscalYearStart(%q): panic %q, want %q", day, got, want)
				}
			}()
			fiscalYearStart(day, 1)
		}()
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
	// Books holds the opening stock of Widget that the Detail gives (Task 20
	// rule 16): 10 at 100.00 before the start.
	snap := testStockSnapshot()
	snap.Products[0].OpeningValue = 10000
	snap.Products[0].OpeningQuantity = 10
	resp := testPlanHistoryFrom(t, "2026-03-01", testCaseDate, snap, journal, stock)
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
	return testOpeningNetsOn(t, resp, testOpeningDay)
}

// testOpeningNetsOn is testOpeningNets for an opening entry dated day.
func testOpeningNetsOn(t *testing.T, resp api.PlanResponse, day string) map[string]int64 {
	t.Helper()
	e := testOneEntry(t, resp, api.KindBalances)
	if e.entry["date"] != day || e.entry["memo"] != testOpeningMemo || e.entry["origin"] != "opening_balance" || e.entry["status"] != "draft" {
		t.Errorf("opening entry %v; want a draft of %s with the import's memo", e.entry, day)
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
		// The history start is the first day of the fiscal year (case a of
		// spec 10.3): the income and expense rows agree with the period.
		[3]string{"QBO case Sales", "", "185.00"},    // row 10
		[3]string{"QBO case Van:Fuel", "250.00", ""}, // row 11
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
	testStatus(t, k, 10, api.StatusSkipped, reasonHistoryBalance)
	testStatus(t, k, 11, api.StatusSkipped, reasonHistoryBalance)
	if len(k.Rows) != 8 {
		t.Fatalf("%d balances rows, want 8: %+v", len(k.Rows), k.Rows)
	}
	for i, name := range []string{"QBO case Receivable", "QBO case Savings"} {
		row := k.Rows[6+i]
		if row.Row != 0 || row.Name != name || row.Status != api.StatusReady {
			t.Errorf("balances row %d: %+v; want row 0 of %s, Ready", 6+i, row, name)
		}
	}
	if got := k.Rows[7].Detail; got != "Trial Balance 0.00, less the period's 40.00 debit: opening balance 40.00 credit." {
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
	// Accounts receivable is the A/R Aging Detail's sum (spec 5.4.2).
	balances = testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "1,000.00", ""}, // row 6
		[3]string{"QBO case Receivable", "25.00", ""})  // row 7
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
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Receivable", "500.00", ""}, // row 6
		// Case a of spec 10.3: the income and expense rows agree.
		[3]string{"QBO case Sales", "", "5.00"},    // row 7
		[3]string{"QBO case Van:Fuel", "5.00", ""}, // row 8
	)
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
	if len(k.Rows) != 4 || k.Rows[3].Row != 0 || k.Rows[3].Name != "QBO case Receivable 2" || k.Rows[3].Status != api.StatusReady {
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
	// The entry in Books has the lines that the files give (spec 10.2.7).
	lines := testOpeningLinesOf(t, testPlanOpening(t, testOpeningSnapshot(), journal, balances))
	opening := func(memo, date, status string) api.Snapshot {
		snap := testOpeningSnapshot()
		snap.OpeningBalanceID, snap.OpeningBalanceMemo, snap.OpeningBalanceDate, snap.OpeningBalanceStatus = openingID, memo, date, status
		snap.OpeningBalanceLines = lines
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
	// Case a of spec 10.3: the Sales row agrees with the period.
	sales := [3]string{"QBO case Sales", "", "300.00"}
	inactive := fmt.Sprintf(msgInactiveF, "QBO case Old")

	// A row of the file with both cells blank.
	resp := plan(map[string]int64{old: 2000}, checking, [3]string{"QBO case Old", "", ""}, sales)
	k := testKind(t, resp, api.KindBalances)
	testStatus(t, k, 6, api.StatusReady, "")
	testStatus(t, k, 7, api.StatusError, inactive)
	if got, want := testOpeningNets(t, resp), map[string]int64{testChecking: 70000, testOBE: -70000}; !reflect.DeepEqual(got, want) {
		t.Errorf("a row of the file: opening lines %v, want %v", got, want)
	}

	// No row of the file: the row with number 0.
	resp = plan(map[string]int64{old: 2000}, checking, sales)
	k = testKind(t, resp, api.KindBalances)
	if len(k.Rows) != 3 || k.Rows[2].Row != 0 || k.Rows[2].Name != "QBO case Old" || k.Rows[2].Status != api.StatusError || k.Rows[2].Reason != inactive {
		t.Errorf("balances rows %+v; want a row 0 of QBO case Old, the Error %q", k.Rows, inactive)
	}
	if got, want := testOpeningNets(t, resp), map[string]int64{testChecking: 70000, testOBE: -70000}; !reflect.DeepEqual(got, want) {
		t.Errorf("a row 0: opening lines %v, want %v", got, want)
	}

	// No line: Skipped as before.
	resp = plan(nil, checking, [3]string{"QBO case Old", "", ""}, sales)
	testStatus(t, testKind(t, resp, api.KindBalances), 7, api.StatusSkipped, reasonNoBalance)
}

// A second row of one inactive account is a duplicate, not a row derived on
// its own: the period would otherwise be taken off twice.
func TestHistoryOpening_InactiveSecondRow(t *testing.T) {
	const old = "snapold00000001"
	journal := testJournal(t, testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00")...)
	testProbe(t, func(r *run) { r.openingLess[old] = 20000 })
	resp := testPlanOpening(t, testOpeningSnapshot(), journal, testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "1,000.00", ""},
		[3]string{"QBO case Old", "200.00", ""},
		[3]string{"QBO case Old", "100.00", ""},
	))
	testStatus(t, testKind(t, resp, api.KindBalances), 8, api.StatusError, fmt.Sprintf(msgSameNameF, 7))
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

// The income and expenses at the history start by the fiscal year (spec
// 10.3): the Starting date testOpeningDate.
const (
	testFees     = "snapfees0000001"
	testRetained = "snapretain00001"
)

// testFiscalSnapshot is testOpeningSnapshot with a second income account and
// a Retained earnings account.
func testFiscalSnapshot() api.Snapshot {
	snap := testOpeningSnapshot()
	snap.Accounts = append(snap.Accounts,
		api.SnapshotAccount{ID: testFees, FullName: "QBO case Fees", Type: "income", DetailType: "service_income"},
		api.SnapshotAccount{ID: testRetained, FullName: "QBO case Retained Earnings", Type: "equity", DetailType: "retained_earnings"},
	)
	return snap
}

// testPlanFiscal plans a history from start through testOpeningDate with the
// fiscal month and the income and expenses switch given.
func testPlanFiscal(t *testing.T, start string, month int, income bool, snap api.Snapshot, files ...File) api.PlanResponse {
	t.Helper()
	return testPlanFiscalIDs(t, testCounter(), start, month, income, snap, files...)
}

// testPlanFiscalIDs is testPlanFiscal with the ids of newID: a run on the
// Books of an earlier plan needs ids other than that plan's.
func testPlanFiscalIDs(t *testing.T, newID func() string, start string, month int, income bool, snap api.Snapshot, files ...File) api.PlanResponse {
	t.Helper()
	snap.FiscalYearStartMonth = month
	req := api.PlanRequest{Date: testOpeningDate, Snapshot: snap, IncomeAndExpenses: income, History: true, HistoryStart: start}
	for _, f := range files {
		req.Files = append(req.Files, api.PlanFile{Kind: f.Kind, Part: f.Name, Mapping: f.Mapping, DateFormat: f.DateFormat})
	}
	resp, err := Planner{NewID: newID}.Plan(req, files)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	return resp
}

// testGroupsOf is the number of groups of the kind.
func testGroupsOf(resp api.PlanResponse, kind string) int {
	n := 0
	for _, g := range resp.Writes {
		if g.Kind == kind {
			n++
		}
	}
	return n
}

// testIncomeNets checks the income and expenses entry of the plan and answers
// the debit less the credit of each line by account id.
func testIncomeNets(t *testing.T, resp api.PlanResponse) map[string]int64 {
	t.Helper()
	e := testOneEntry(t, resp, api.KindIncomeExpenses)
	nets := map[string]int64{}
	for account, line := range testCheckEntry(t, e) {
		nets[account] = testNet(t, line)
	}
	return nets
}

// testRowZero is the row with number 0 of the account name, or fails.
func testRowZero(t *testing.T, k api.PlanKind, name string) api.PlanRow {
	t.Helper()
	for _, row := range k.Rows {
		if row.Row == 0 && row.Name == name {
			return row
		}
	}
	t.Fatalf("%s: no row 0 of %s: %+v", k.Kind, name, k.Rows)
	return api.PlanRow{}
}

func TestHistoryOpening_IncomeAtFiscalStart(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00"),
		testMoveBlock("2", "03/03/2026", "Deposit", "QBO case Checking", "QBO case Fees", "200.00"),
		testMoveBlock("3", "03/04/2026", "Check", "QBO case Van:Fuel", "QBO case Checking", "50.00"),
	)...)
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "450.00", ""}, // row 6: opening 0
		[3]string{"QBO case Sales", "", "300.00"},    // row 7: agrees
		[3]string{"QBO case Van:Fuel", "80.00", ""},  // row 8: differs
	)
	resp := testPlanFiscal(t, testOpeningStart, 1, true, testFiscalSnapshot(), journal, balances)
	k := testKind(t, resp, api.KindBalances)
	testStatus(t, k, 7, api.StatusSkipped, reasonHistoryBalance)
	testStatus(t, k, 8, api.StatusError, fmt.Sprintf(msgHistoryBalanceF, "50.00 debit", "80.00 debit"))
	fees := testRowZero(t, k, "QBO case Fees")
	if want := fmt.Sprintf(msgHistoryBalanceF, "200.00 credit", "0.00"); fees.Status != api.StatusError || fees.Reason != want {
		t.Errorf("the row of Fees: %q %q; want the Error %q", fees.Status, fees.Reason, want)
	}
	if n := testGroupsOf(resp, api.KindIncomeExpenses); n != 0 {
		t.Errorf("%d groups of the kind income-expenses, want 0", n)
	}
	// The switch changes nothing: case a has no income and expenses entry.
	off := testPlanFiscal(t, testOpeningStart, 1, false, testFiscalSnapshot(), journal, balances)
	if !reflect.DeepEqual(off, resp) {
		t.Errorf("IncomeAndExpenses false gives another plan:\n%+v\nwant\n%+v", off, resp)
	}
}

func TestHistoryOpening_IncomeAfterFiscalStart(t *testing.T) {
	var r *run
	testProbe(t, func(got *run) { r = got })
	journal := testJournal(t, testBlocks(
		testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00"),
		testMoveBlock("2", "03/03/2026", "Deposit", "QBO case Checking", "QBO case Fees", "300.00"),
		testMoveBlock("3", "03/04/2026", "Check", "QBO case Van:Fuel", "QBO case Checking", "50.00"),
	)...)
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "550.00", ""}, // row 6: opening 0
		[3]string{"QBO case Sales", "", "900.00"},    // row 7
		[3]string{"QBO case Van:Fuel", "50.00", ""},  // row 8: the period's whole amount
	)
	const start = "2026-03-01"
	resp := testPlanFiscal(t, start, 1, true, testFiscalSnapshot(), journal, balances)
	e := testOneEntry(t, resp, api.KindIncomeExpenses)
	if e.entry["date"] != "2026-02-28" || e.entry["memo"] != "QuickBooks import: income and expenses through 2026-02-28" || e.entry["status"] != "draft" {
		t.Errorf("income and expenses entry %v; want a draft of 2026-02-28 with the memo of that day", e.entry)
	}
	if post := e.post; post.Kind != api.KindIncomeExpenses || len(post.Writes) != 1 || post.Writes[0].ID != e.id || post.Writes[0].Body != testPostedBody {
		t.Errorf("the group after the entry: %+v; want its post", post)
	}
	// Sales 600.00 credit, Fees 300.00 debit (no row: minus the period's),
	// Opening Balance Equity balances the entry.
	if got, want := testIncomeNets(t, resp), map[string]int64{"snapsales000001": -60000, testFees: 30000, testOBE: 30000}; !reflect.DeepEqual(got, want) {
		t.Errorf("income lines %v, want %v", got, want)
	}
	if !resp.HasIncomeExpenses {
		t.Errorf("HasIncomeExpenses false, want true")
	}
	k := testKind(t, resp, api.KindBalances)
	testStatus(t, k, 7, api.StatusReady, "")
	if got := testRow(t, k, 7).Detail; got != "Trial Balance 900.00 credit, less the period's 300.00 credit: opening balance 600.00 credit." {
		t.Errorf("row 7: detail %q", got)
	}
	// A derived amount of 0: no line, Skipped with the derivation.
	testStatus(t, k, 8, api.StatusSkipped, reasonNoBalance)
	if got := testRow(t, k, 8).Detail; got != "Trial Balance 50.00 debit, less the period's 50.00 debit: opening balance 0.00." {
		t.Errorf("row 8: detail %q", got)
	}
	if fees := testRowZero(t, k, "QBO case Fees"); fees.Status != api.StatusReady {
		t.Errorf("the row of Fees: %+v; want Ready", fees)
	}
	testNoOpeningEntry(t, resp)
	// The part of the entry stays on the run, so a later planner can build
	// its lines again with more rows.
	if r.incomePart == nil || r.incomePart.entryID != e.id || len(r.incomePart.rows) != 3 {
		t.Errorf("the income part of the run: %+v; want the 3 rows of entry %s", r.incomePart, e.id)
	}

	resp = testPlanFiscal(t, start, 1, false, testFiscalSnapshot(), journal, balances)
	k = testKind(t, resp, api.KindBalances)
	testStatus(t, k, 7, api.StatusSkipped, reasonNotBrought)
	testStatus(t, k, 8, api.StatusSkipped, reasonNoBalance)
	if fees := testRowZero(t, k, "QBO case Fees"); fees.Status != api.StatusSkipped || fees.Reason != reasonNotBrought {
		t.Errorf("switch off, the row of Fees: %+v; want Skipped %q", fees, reasonNotBrought)
	}
	if n := testGroupsOf(resp, api.KindIncomeExpenses); n != 0 {
		t.Errorf("switch off: %d groups of the kind income-expenses, want 0", n)
	}
}

func TestHistoryOpening_IncomeEntryExists(t *testing.T) {
	journal := testJournal(t, testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00")...)
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "300.00", ""}, // row 6
		[3]string{"QBO case Sales", "", "900.00"},    // row 7
	)
	snap := testFiscalSnapshot()
	snap.IncomeExpensesEntry = true
	snap.IncomeExpensesID, snap.IncomeExpensesStatus = "snapincome00001", "posted"
	resp := testPlanFiscal(t, "2026-03-01", 1, true, snap, journal, balances)
	testStatus(t, testKind(t, resp, api.KindBalances), 7, api.StatusSkipped, reasonIncomeExists)
	if n := testGroupsOf(resp, api.KindIncomeExpenses); n != 0 {
		t.Errorf("%d groups of the kind income-expenses, want 0", n)
	}

	// A draft that an earlier run wrote is posted.
	snap.IncomeExpensesStatus = "draft"
	resp = testPlanFiscal(t, "2026-03-01", 1, true, snap, journal, balances)
	k := testKind(t, resp, api.KindBalances)
	testStatus(t, k, 7, api.StatusReady, "")
	if got := testRow(t, k, 7).Detail; got != testEarlierRunText {
		t.Errorf("row 7: detail %q, want %q", got, testEarlierRunText)
	}
	var groups []api.WriteGroup
	for _, g := range resp.Writes {
		if g.Kind == api.KindIncomeExpenses {
			groups = append(groups, g)
		}
	}
	if len(groups) != 1 || len(groups[0].Writes) != 1 || groups[0].Writes[0].Op != api.OpUpdate || groups[0].Writes[0].ID != "snapincome00001" || groups[0].Writes[0].Body != testPostedBody {
		t.Errorf("income-expenses groups %+v; want one post of snapincome00001", groups)
	}
}

// testRetainedRow is the row of the Retained earnings account in the Trial
// Balances of case c: 2,000.00 credit.
var testRetainedRow = [3]string{"QBO case Retained Earnings", "", "2,000.00"}

func TestHistoryOpening_BeforeFiscalStart(t *testing.T) {
	// Fiscal month 7: FY1 is 2026-07-01, after the history start.
	const start = "2026-03-01"
	journal := testJournal(t, testBlocks(
		testMoveBlock("1", "04/10/2026", "Deposit", "QBO case Checking", "QBO case Sales", "500.00"),
		testMoveBlock("2", "08/01/2026", "Deposit", "QBO case Checking", "QBO case Sales", "200.00"),
	)...)
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "700.00", ""}, // row 6: opening 0
		testRetainedRow, // row 7
		[3]string{"QBO case Sales", "", "200.00"}, // row 8
	)
	resp := testPlanFiscal(t, start, 7, true, testFiscalSnapshot(), journal, balances)
	k := testKind(t, resp, api.KindBalances)
	testStatus(t, k, 8, api.StatusSkipped, reasonHistoryBalance)
	if k.Errors != 0 {
		t.Errorf("%d Errors, want 0: %+v", k.Errors, k.Rows)
	}
	if n := testGroupsOf(resp, api.KindIncomeExpenses); n != 0 {
		t.Errorf("%d groups of the kind income-expenses, want 0", n)
	}
	// N = 500.00: the Retained earnings opening is 2,000.00 credit less N.
	if got, want := testOpeningNetsOn(t, resp, "2026-02-28"), map[string]int64{testRetained: -150000, testOBE: 150000}; !reflect.DeepEqual(got, want) {
		t.Errorf("opening lines %v, want %v", got, want)
	}
	testStatus(t, k, 7, api.StatusReady, "")
	// The derived sentence gives the opening of the Trial Balance; the Less
	// sentence gives N, which the line holds too.
	if got, want := testRow(t, k, 7).Detail, "Trial Balance 2,000.00 credit, less the period's 0.00: opening balance 2,000.00 credit. Less 500.00, the income of the period before 2026-07-01, which the history brings."; got != want {
		t.Errorf("row 7: detail %q, want %q", got, want)
	}

	// N = 0: no transaction before FY1.
	late := testJournal(t, testBlocks(
		testMoveBlock("1", "07/10/2026", "Deposit", "QBO case Checking", "QBO case Sales", "500.00"),
		testMoveBlock("2", "08/01/2026", "Deposit", "QBO case Checking", "QBO case Sales", "200.00"),
	)...)
	resp = testPlanFiscal(t, start, 7, true, testFiscalSnapshot(), late, balances)
	if got, want := testOpeningNetsOn(t, resp, "2026-02-28"), map[string]int64{testRetained: -200000, testOBE: 200000}; !reflect.DeepEqual(got, want) {
		t.Errorf("N = 0: opening lines %v, want %v", got, want)
	}
	if got := testRow(t, testKind(t, resp, api.KindBalances), 7).Detail; strings.Contains(got, "Less ") {
		t.Errorf("N = 0: row 7 detail %q has the Less sentence", got)
	}
	for _, note := range resp.Notes {
		if strings.HasPrefix(note, "No Retained earnings") {
			t.Errorf("N = 0: the note %q", note)
		}
	}

	// No Retained earnings row: N stays in Opening Balance Equity.
	noRetained := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "700.00", ""},
		[3]string{"QBO case Sales", "", "200.00"},
	)
	resp = testPlanFiscal(t, start, 7, true, testFiscalSnapshot(), journal, noRetained)
	if testHasNote(resp, "No Retained earnings account in the Trial Balance: 500.00, the income of the period before 2026-07-01, stays in Opening Balance Equity.") != 1 {
		t.Errorf("notes %q; want the note of no Retained earnings row", resp.Notes)
	}
}

func TestHistoryOpening_ExpenseBeforeFiscalStart(t *testing.T) {
	journal := testJournal(t, testMoveBlock("1", "04/10/2026", "Check", "QBO case Van:Fuel", "QBO case Checking", "300.00")...)
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "", "300.00"}, // row 6: opening 0
		testRetainedRow, // row 7
	)
	resp := testPlanFiscal(t, "2026-03-01", 7, true, testFiscalSnapshot(), journal, balances)
	// N = -300.00: the Retained earnings opening is 2,300.00 credit.
	if got, want := testOpeningNetsOn(t, resp, "2026-02-28"), map[string]int64{testRetained: -230000, testOBE: 230000}; !reflect.DeepEqual(got, want) {
		t.Errorf("opening lines %v, want %v", got, want)
	}
	if got, want := testRow(t, testKind(t, resp, api.KindBalances), 7).Detail, "Trial Balance 2,000.00 credit, less the period's 0.00: opening balance 2,000.00 credit. Less -300.00, the income of the period before 2026-07-01, which the history brings."; got != want {
		t.Errorf("row 7: detail %q, want %q", got, want)
	}
}

// An invoice before the history start dated before FY1 is income of an
// earlier year in Books, which its balance sheet adds to Retained earnings;
// the Trial Balance's Retained earnings holds it too. In case b the party
// entry, dated the opening day, is in FY1, so the opening line of Retained
// earnings is less by the invoice (spec 10.4.4). In case c the party entry is
// dated before FY1 too and takes the income back out: the line is not less
// by it.
func TestHistoryOpening_EarlyInvoiceLessRetained(t *testing.T) {
	journal := testJournal(t, testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00")...)
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "300.00", ""}, // row 6: opening 0
		testRetainedRow, // row 7
		[3]string{"QBO case Sales", "", "900.00"},      // row 8
		[3]string{"QBO case Receivable", "350.00", ""}, // row 9: the A/R Aging Detail's sum
	)
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "12/15/2025", "Invoice", "901", "A", "", "", "300.00"}, // row 6: before 2026-01-01
		[8]string{"", "02/01/2026", "Invoice", "902", "A", "", "", "50.00"},  // row 7
	)
	snap := testFiscalSnapshot()
	snap.Customers = append(snap.Customers, api.SnapshotCustomer{ID: testPartyA, DisplayName: "A"})
	const derived = "Trial Balance 2,000.00 credit, less the period's 0.00: opening balance 2,000.00 credit."
	for _, c := range []struct {
		label  string
		month  int
		lines  map[string]int64
		detail string
	}{
		// Case b, FY1 2026-01-01: invoice 901 only.
		{"case b", 1, map[string]int64{testRetained: -170000, testOBE: 170000},
			derived + " Less 300.00, the income of the invoices and bills dated before 2026-01-01, which the import brings."},
		// Case c, FY1 2026-07-01: N of the deposit only.
		{"case c", 7, map[string]int64{testRetained: -170000, testOBE: 170000},
			derived + " Less 300.00, the income of the period before 2026-07-01, which the history brings."},
	} {
		resp := testPlanFiscal(t, "2026-03-01", c.month, true, snap, journal, balances, invoices)
		if got := testOpeningNetsOn(t, resp, "2026-02-28"); !reflect.DeepEqual(got, c.lines) {
			t.Errorf("%s: opening lines %v, want %v", c.label, got, c.lines)
		}
		k := testKind(t, resp, api.KindBalances)
		testStatus(t, k, 7, api.StatusReady, "")
		if got := testRow(t, k, 7).Detail; got != c.detail {
			t.Errorf("%s: row 7 detail %q, want %q", c.label, got, c.detail)
		}
	}
}

// An invoice before the history start dated before FY1 whose row is an Error
// holds the opening balance entry, in each fiscal case. Written now, its
// Accounts receivable line would hold the invoice's balance, so the corrected
// row's party entry would be refused, and in case b its Retained earnings line
// would hold the invoice's income, which Books counts again from the invoice.
// The run after the correction writes the invoice, its party entry and the
// opening entry, and Books' equity is the Trial Balance's.
func TestHistoryOpening_EarlyDocErrorHoldsOpening(t *testing.T) {
	journal := testJournal(t, testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00")...)
	// QuickBooks closes the income of the years before FY1 into Retained
	// earnings: invoice 901's, and in case c (FY1 2026-07-01) the deposit's.
	balances := func(retained string, sales ...[3]string) File {
		rows := append([][3]string{
			{"QBO case Checking", "1,000.00", ""},        // row 6
			{"QBO case Receivable", "300.00", ""},        // row 7: the A/R Aging Detail's sum
			{"QBO case Loan", "", "700.00"},              // row 8
			{"QBO case Retained Earnings", "", retained}, // row 9
		}, sales...)
		return testBalancesFile(t, testOpeningAsOf, rows...)
	}
	sales := [3]string{"QBO case Sales", "", "300.00"} // row 10
	invoices := func(party string) File {
		return testOpenInvoices(t, testOpeningAsOf, [8]string{"", "12/15/2025", "Invoice", "901", party, "", "", "300.00"}) // row 6
	}
	base := testFiscalSnapshot()
	base.Customers = append(base.Customers, api.SnapshotCustomer{ID: testPartyB, DisplayName: "B"})
	for _, c := range []struct {
		label, start, fy1 string
		month             int
		balances          File
		retained          int64
	}{
		{"case a", "2026-01-01", "2026-01-01", 1, balances("300.00", sales), 30000},
		{"case b", "2026-03-01", "2026-01-01", 1, balances("300.00", sales), 30000},
		{"case c", "2026-03-01", "2026-07-01", 7, balances("600.00"), 60000},
	} {
		balances := c.balances
		first := testPlanFiscal(t, c.start, c.month, true, base, journal, balances, invoices("Bee"))
		testStatus(t, testKind(t, first, api.KindOpenInvoices), 6, api.StatusError, fmt.Sprintf(msgNoCustomerF, "Bee"))
		// In case b the Sales row (row 10) belongs to the income and expenses
		// entry and keeps the text of ruling 61.
		for _, row := range testKind(t, first, api.KindBalances).Rows {
			want := fmt.Sprintf(msgEarlyDocsOpeningHeldF, c.fy1)
			if c.label == "case b" && row.Row == 10 {
				want = fmt.Sprintf(msgEarlyDocsHeldF, c.fy1)
			}
			if row.Status != api.StatusError || row.Reason != want {
				t.Errorf("%s: balances row %d (%s): %q %q, want the Error %q", c.label, row.Row, row.Name, row.Status, row.Reason, want)
			}
		}
		testNoOpeningEntry(t, first)
		if n := testGroupsOf(first, api.KindIncomeExpenses); n != 0 {
			t.Errorf("%s: %d groups of the kind income-expenses, want 0", c.label, n)
		}

		// The second run, with the row corrected, on the Books of the first.
		snap := testEarlySnapshotAfter(t, base, first)
		snap.FiscalYearStartMonth = c.month
		n := 0
		newID := func() string {
			n++
			return fmt.Sprintf("nx%013d", n)
		}
		second := testPlanFiscalIDs(t, newID, c.start, c.month, true, snap, journal, balances, invoices("B"))
		for _, k := range second.Kinds {
			if k.Errors != 0 {
				t.Errorf("%s: the second run: %s has %d Error rows: %v", c.label, k.Kind, k.Errors, testCounts(k))
			}
		}
		dated := 0
		for _, inv := range testInvoices(t, second) {
			if inv.body["date"] == "2025-12-15" {
				dated++
			}
		}
		if dated != 1 {
			t.Errorf("%s: the second run: %d invoices dated 2025-12-15, want 1", c.label, dated)
		}
		if _, ok := testPartyEntries(t, second)["ar-"+testPartyB]; !ok {
			t.Errorf("%s: the second run: no party entry of B", c.label)
		}
		if got := testGroupsOf(second, api.KindBalances); got == 0 {
			t.Errorf("%s: the second run: no opening balance entry", c.label)
		}
		retained, obe := testBooksEquity(t, c.fy1, base, first, second)
		if retained != c.retained || obe != 0 {
			t.Errorf("%s: Books' Retained earnings %d, Opening Balance Equity %d (credit, cents); want %d and 0", c.label, retained, obe, c.retained)
		}
	}
}

// An invoice or bill dated before FY1 whose only Error is a stock follow-on
// (its Journal transaction has msgEntryStockF) does not hold the opening
// balance entry: the Trial Balance's opening stock already holds the item's
// stock (ruling D, 2026-12-04, spec 10.4.9). The row keeps its Error. An
// early row with an Error of its own still holds both entries.
//
// RED, measured before the change: each balances row was the Error
// msgEarlyDocsOpeningHeldF ("An invoice or bill dated before 2026-03-01 has an
// error, so the opening balance entry is not written. …") and the plan wrote
// no balances group.
func TestHistoryOpening_EarlyDocStockErrorDoesNotHold(t *testing.T) {
	// From 2025-12-01, Invoice 4001 (12/15/2025) and Item Receipt IR-3
	// (02/10/2026) are in the period; fiscal month 3 makes FY1 2026-03-01, after
	// both.
	const start, month, fy1 = "2025-12-01", 3, "2026-03-01"
	// An item that is not in the lists, with one row: IR-3 (row 12 of the
	// Detail). Its key fails, and so the Journal transaction of IR-3.
	lost := "\"Lost Item\",,,,,,,\"\",,,\"\"\n" +
		",\"Item Receipt\",\"02/10/2026\",\"Vend A\",\"IR-3\",1,80.00,1,\"ea\",80.00,80.00\n" +
		"\"Total Lost Item\",,,,,,,1.00,\"ea\",,80.00\n" +
		"\"Total Inventory\",,,,,,,16.00,\"-MIXED-\",,260.00\n" +
		"\"TOTAL\",,,,,,,16.00,\"-MIXED-\",,260.00\n"
	const irRow = 12
	plan := func(partyOf4001 string) api.PlanResponse {
		t.Helper()
		var files []File
		for _, f := range testDesktopHistoryCase(t) {
			switch f.Kind {
			case api.KindInventoryHistory:
				text := string(f.Data)
				cut := strings.Index(text, "\"Total Inventory\"")
				if cut < 0 {
					t.Fatalf("the Detail has no Total Inventory line")
				}
				f.Data = []byte(text[:cut] + lost)
			case api.KindOpenInvoices:
				f.Data = []byte(strings.Replace(string(f.Data), "\"4001\",,\"Acme:Deck\"", "\"4001\",,\""+partyOf4001+"\"", 1))
			}
			files = append(files, f)
		}
		return testPlanHistoryFrom(t, start, testDesktopDate, api.Snapshot{FiscalYearStartMonth: month}, files...)
	}
	stockError := fmt.Sprintf(msgStockBlockF, "Item Receipt IR-3 · Vend A", fmt.Sprintf(msgEntryStockF, irRow))
	held := fmt.Sprintf(msgEarlyDocsOpeningHeldF, fy1)

	// The only early Error is the stock follow-on of IR-3.
	resp := plan("Acme:Deck")
	testStatus(t, testKind(t, resp, api.KindUnpaidBills), testDHRowEarly, api.StatusError, stockError)
	for _, row := range testKind(t, resp, api.KindBalances).Rows {
		if row.Reason == held {
			t.Errorf("balances row %d (%s): %q %q, want no %q", row.Row, row.Name, row.Status, row.Reason, held)
		}
	}
	if got := testGroupsOf(resp, api.KindBalances); got == 0 {
		t.Errorf("no opening balance entry")
	}
	// The Error rows are those of the stock Error and the two Bills B-9 of the
	// case set.
	stockErrors := map[string]map[int]string{
		api.KindInventoryHistory: {irRow: fmt.Sprintf(msgNoInventoryItemF, "Lost Item")},
		api.KindHistory:          {14: fmt.Sprintf(msgEntryStockF, irRow)},
		api.KindUnpaidBills:      {testDHRowEarly: stockError},
	}
	for _, k := range resp.Kinds {
		for _, row := range k.Rows {
			if row.Status == api.StatusError && !testDHKeyError(k.Kind, row) && stockErrors[k.Kind][row.Row] != row.Reason {
				t.Errorf("%s row %d (%s): the Error %q", k.Kind, row.Row, row.Name, row.Reason)
			}
		}
	}

	// Invoice 4001 with a party that is not in the lists has an Error of its
	// own: both entries wait for the correction. Its text names FY1.
	resp = plan("Nobody Co")
	testStatus(t, testKind(t, resp, api.KindUnpaidBills), testDHRowEarly, api.StatusError, stockError)
	for _, row := range testKind(t, resp, api.KindBalances).Rows {
		if row.Status != api.StatusError || (row.Reason != held && row.Reason != fmt.Sprintf(msgEarlyDocsHeldF, fy1)) {
			t.Errorf("the party Error: balances row %d (%s): %q %q, want the Error %q", row.Row, row.Name, row.Status, row.Reason, held)
		}
	}
	testNoOpeningEntry(t, resp)
}

// A Retained earnings row that is an Error for a reason of its own blocks the
// entry itself: the plan does not say that the Trial Balance has no such
// account.
func TestHistoryOpening_RetainedRowError(t *testing.T) {
	journal := testJournal(t, testMoveBlock("1", "04/10/2026", "Deposit", "QBO case Checking", "QBO case Sales", "500.00")...)
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "500.00", ""},               // row 6: opening 0
		[3]string{"QBO case Retained Earnings", "abc", "2,000.00"}, // row 7
	)
	resp := testPlanFiscal(t, "2026-03-01", 7, true, testFiscalSnapshot(), journal, balances)
	testStatus(t, testKind(t, resp, api.KindBalances), 7, api.StatusError, msgDebitAmount)
	for _, note := range resp.Notes {
		if strings.HasPrefix(note, "No Retained earnings") {
			t.Errorf("the note %q with a Retained earnings row in the Trial Balance", note)
		}
	}
}

// An inactive income or expense row with an amount is judged by the fiscal
// case, as an inactive balance sheet row is judged by its derived line. The
// Journal reader refuses a line on an inactive account, so a plan cannot give
// the account period lines: the test builds the run's period by hand, 300.00
// credit on 2026-03-02.
func TestHistoryOpening_InactiveIncomeRow(t *testing.T) {
	old := accountRef{id: "snapoldfees0001", typ: "income", detail: "service_income", inactive: true, fullName: "QBO case Old Fees"}
	judge := func(start string, month int, tb int64) *balanceRow {
		t.Helper()
		snap := testFiscalSnapshot()
		snap.FiscalYearStartMonth = month
		r := newRun(api.PlanRequest{Date: testOpeningDate, Snapshot: snap, IncomeAndExpenses: true, History: true}, testCounter(), nil)
		r.historyStart = start
		line := historyEntryLine{historyLine: historyLine{Credit: 30000}, account: old}
		r.history = []*historyEntry{{Block: historyBlock{Day: "2026-03-02"}, Lines: []historyEntryLine{line}, Out: []historyEntryLine{line}}}
		// The row as readBalanceRow leaves it: the cutover's Error.
		b := &balanceRow{
			row: Row{Number: 7}, name: old.fullName, account: old, found: true, incomeExpenses: true,
			status: api.StatusError, reason: fmt.Sprintf(msgInactiveF, old.fullName), inactiveAmount: tb, hasInactive: true,
		}
		r.deriveOpening([]*balanceRow{b}, r.fiscalCase())
		return b
	}
	check := func(what string, b *balanceRow, status, reason string) {
		t.Helper()
		if b.status != status || b.reason != reason {
			t.Errorf("%s: %q %q; want %q %q", what, b.status, b.reason, status, reason)
		}
	}

	// Case a: the row agrees with the period, or it is the case-a Error.
	check("case a, agrees", judge(testOpeningStart, 1, -30000), api.StatusSkipped, reasonHistoryBalance)
	check("case a, differs", judge(testOpeningStart, 1, -40000), api.StatusError, fmt.Sprintf(msgHistoryBalanceF, "300.00 credit", "400.00 credit"))

	// Case b: a derived line of 0 is Skipped, any other line is refused.
	b := judge("2026-03-01", 1, -30000)
	check("case b, derived 0", b, api.StatusSkipped, reasonNoBalance)
	if want := "Trial Balance 300.00 credit, less the period's 300.00 credit: opening balance 0.00."; b.detail != want {
		t.Errorf("case b, derived 0: detail %q, want %q", b.detail, want)
	}
	check("case b, derived 600.00 credit", judge("2026-03-01", 1, -90000), api.StatusError, fmt.Sprintf(msgInactiveF, old.fullName))

	// Case c: the history brings the balance.
	check("case c", judge("2026-03-01", 7, -90000), api.StatusSkipped, reasonHistoryBalance)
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
