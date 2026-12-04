package qbo

import (
	"slices"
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
	slices.Sort(seen)
	if len(seen) != len(want) {
		t.Errorf("transactions %v; want 7", seen)
	}
}
