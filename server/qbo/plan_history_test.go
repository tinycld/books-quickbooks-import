package qbo

import (
	"fmt"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The history entries of the plan. The helpers of this file serve the other
// history tests of the package too.

// testHistoryStart is the history start of the history tests: before every
// date of their files and before the first day of every fiscal year they
// touch, so their transactions are in the period.
const testHistoryStart = "2000-01-01"

// testPlanHistoryOn is testPlanOn with Include history on, from
// testHistoryStart.
func testPlanHistoryOn(t *testing.T, date string, snapshot api.Snapshot, files ...File) api.PlanResponse {
	t.Helper()
	return testPlanHistoryFrom(t, testHistoryStart, date, snapshot, files...)
}

// testPlanHistoryFrom is testPlanOn with Include history on and the history
// start given.
func testPlanHistoryFrom(t *testing.T, start, date string, snapshot api.Snapshot, files ...File) api.PlanResponse {
	t.Helper()
	req := api.PlanRequest{Date: date, Snapshot: snapshot, IncomeAndExpenses: true, History: true, HistoryStart: start}
	for _, f := range files {
		req.Files = append(req.Files, api.PlanFile{Kind: f.Kind, Part: f.Name, Mapping: f.Mapping, DateFormat: f.DateFormat})
	}
	resp, err := Planner{NewID: testCounter()}.Plan(req, files)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	return resp
}

// testPlanHistory plans the case files on their Starting date.
func testPlanHistory(t *testing.T, snapshot api.Snapshot, files ...File) api.PlanResponse {
	t.Helper()
	return testPlanHistoryOn(t, testCaseDate, snapshot, files...)
}

// testRealPlanHistory plans files of the real set on its Starting date.
func testRealPlanHistory(t *testing.T, snapshot api.Snapshot, files ...File) api.PlanResponse {
	t.Helper()
	return testPlanHistoryOn(t, testDate, snapshot, files...)
}

// testHistoryParties are the lists of the real set that the history names.
func testHistoryParties(t *testing.T) []File {
	t.Helper()
	return []File{
		testRealFile(t, "accounts", "testdrive-accounts.csv"),
		testRealFile(t, "customers", "testdrive-customers.xls"),
		testRealFile(t, "vendors", "testdrive-vendors.xls"),
	}
}

// testJournal is a Journal in the layout of testdrive-journal.csv. Each row
// is: transaction id, date, type, num, name, description, account, debit,
// credit. Data row i is file row i+6; the row of a transaction is the row
// of its first line, the row after its id row.
func testJournal(t *testing.T, rows ...[9]string) File {
	t.Helper()
	all := [][]string{
		{"QBO case Pool Company"}, {"Journal"}, {"All Dates"}, {""},
		{"", "Transaction date", "Transaction type", "Num", "Name", "Description", "Account Name", "Debit", "Credit"},
	}
	for _, r := range rows {
		all = append(all, r[:])
	}
	return testFile(t, api.KindHistory, "case-journal.csv", testCSV(t, all...), nil)
}

// testCheckBlock is the rows of one balanced transaction of testJournal: a
// check of amount from QBO case Checking to QBO case Van:Fuel.
func testCheckBlock(id, date, num, amount string) [][9]string {
	return [][9]string{
		{id},
		{"", date, "Check", num, "QBO case Shell", "Fuel for the van", "QBO case Checking", "", amount},
		{"", "", "", "", "", "Fuel", "QBO case Van:Fuel", amount, ""},
		{"Total for " + id, "", "", "", "", "", "", amount, amount},
	}
}

func testBlocks(blocks ...[][9]string) [][9]string {
	var out [][9]string
	for _, b := range blocks {
		out = append(out, b...)
	}
	return out
}

// testHistoryEntries are the journal entries that the history groups create,
// each with its lines. A group holds the creates of many entries.
func testHistoryEntries(t *testing.T, resp api.PlanResponse) []testEntry {
	t.Helper()
	var out []testEntry
	for _, w := range testWrites(resp, api.KindHistory) {
		switch {
		case w.Op != api.OpCreate:
		case w.Collection == "books_journal_entries":
			out = append(out, testEntry{id: w.ID, entry: testBody(t, w)})
		case w.Collection == "books_journal_lines" && len(out) > 0:
			line := testBody(t, w)
			if line["entry"] != out[len(out)-1].id {
				t.Fatalf("line %s is not of the entry before it", w.ID)
			}
			out[len(out)-1].lines = append(out[len(out)-1].lines, line)
		default:
			t.Fatalf("a history create of %s", w.Collection)
		}
	}
	return out
}

func testCounts(k api.PlanKind) map[string]int {
	counts := map[string]int{}
	for _, row := range k.Rows {
		counts[row.Status+": "+row.Reason]++
	}
	return counts
}

func TestPlanHistory_OffSkipsEveryHistoryRow(t *testing.T) {
	resp := testRealPlan(t, api.Snapshot{},
		append(testHistoryParties(t),
			testRealFile(t, api.KindHistory, "testdrive-journal.csv"),
			testRealFile(t, api.KindInventoryHistory, "testdrive-inventory-valuation-detail.csv"),
			testRealFile(t, api.KindOpenInvoices, "testdrive-ar-aging-detail.csv"),
			testRealFile(t, api.KindUnpaidBills, "testdrive-ap-aging-detail.csv"))...)
	want := map[string]int{api.KindHistory: 127, api.KindInventoryHistory: 16, api.KindOpenInvoices: 20, api.KindUnpaidBills: 5}
	for kind, rows := range want {
		k := testKind(t, resp, kind)
		if got := testCounts(k); len(k.Rows) != rows || got["skipped: Include history is off"] != rows {
			t.Errorf("%s: %d rows, %v; want %d rows, all skipped", kind, len(k.Rows), got, rows)
		}
		if writes := testWrites(resp, kind); len(writes) != 0 {
			t.Errorf("%s: %d writes with Include history off", kind, len(writes))
		}
	}
	if got := testRow(t, testKind(t, resp, api.KindHistory), 15).Name; got != "Invoice 1002 · Hank's Kayak Rentals" {
		t.Errorf("name of the transaction of row 15 = %q", got)
	}
}

func TestPlanHistory_OnWithoutTheJournalWritesNoHistory(t *testing.T) {
	resp := testRealPlanHistory(t, api.Snapshot{},
		append(testHistoryParties(t),
			testRealFile(t, api.KindOpenInvoices, "testdrive-ar-aging-detail.csv"),
			testRealFile(t, api.KindUnpaidBills, "testdrive-ap-aging-detail.csv"))...)
	if testHasNote(resp, noteNoJournal) != 1 {
		t.Errorf("notes = %q, want the note of the missing Journal", resp.Notes)
	}
	for kind, rows := range map[string]int{api.KindOpenInvoices: 20, api.KindUnpaidBills: 5} {
		k := testKind(t, resp, kind)
		if got := testCounts(k); got["error: "+msgNoJournal] != rows {
			t.Errorf("%s: %v, want %d Error rows", kind, got, rows)
		}
	}
	for _, g := range resp.Writes {
		if g.Kind != "accounts" && g.Kind != "customers" && g.Kind != "vendors" {
			t.Errorf("a group of kind %s without the Journal", g.Kind)
		}
	}
}

func TestPlanHistory_TheRealJournal(t *testing.T) {
	resp := testRealPlanHistory(t, api.Snapshot{}, append(testHistoryParties(t), testRealFile(t, api.KindHistory, "testdrive-journal.csv"))...)
	k := testKind(t, resp, api.KindHistory)
	// Transaction 74 links a credit to a charge and has no amounts; the Credit
	// Card Expense of 12/03/2026 is after the Starting date.
	if got := testCounts(k); len(k.Rows) != 127 || got["ready: "] != 125 || got["skipped: "+reasonNoAmounts] != 1 || got["skipped: "+reasonAfterStart] != 1 {
		t.Fatalf("%d rows: %v; want 125 Ready and 2 Skipped", len(k.Rows), got)
	}
	entries := testHistoryEntries(t, resp)
	if len(entries) != 125 {
		t.Fatalf("%d entries, want 125", len(entries))
	}
	posts, done, lastDay := 0, 0, ""
	// createdIn is the group of the create of each entry: Books posts only a
	// draft that an earlier transaction made.
	createdIn := map[string]int{}
	for i, g := range resp.Writes {
		if g.Kind != api.KindHistory {
			continue
		}
		creates, updates := 0, 0
		for _, w := range g.Writes {
			if w.Op == api.OpUpdate {
				updates++
			} else {
				creates++
			}
		}
		if creates > 0 && updates > 0 {
			t.Errorf("group %d holds %d creates and %d posts", i, creates, updates)
		}
		for _, w := range g.Writes {
			switch {
			case w.Op == api.OpUpdate:
				if group, created := createdIn[w.ID]; w.Body != postedBody || !created || group >= i {
					t.Errorf("post of %s in group %d: body %s, created = %v in group %d", w.ID, i, w.Body, created, group)
				}
				posts++
			case w.Collection == "books_journal_entries":
				b := testBody(t, w)
				day, _ := b["date"].(string)
				if day < lastDay {
					t.Errorf("entry %s of %s comes after an entry of %s", w.ID, day, lastDay)
				}
				lastDay = day
				createdIn[w.ID] = i
			}
		}
		for _, d := range g.Done {
			if d.Kind == api.KindHistory {
				done += d.Rows
			}
		}
	}
	if posts != 125 || done != 125 {
		t.Errorf("%d posts and %d rows done, want 125 and 125", posts, done)
	}
	for _, e := range entries {
		var debit, credit float64
		for _, line := range e.lines {
			d, _ := line["debit"].(float64)
			c, _ := line["credit"].(float64)
			debit, credit = debit+d, credit+c
		}
		memo, _ := e.entry["memo"].(string)
		if _, _, _, ok := historyTail(memo); !ok || debit != credit || debit == 0 {
			t.Errorf("entry %q: debits %v, credits %v", memo, debit, credit)
		}
		if e.entry["origin"] != "manual" || e.entry["doc_type"] != "journal" || e.entry["status"] != "draft" {
			t.Errorf("entry %q: %v", memo, e.entry)
		}
	}
	// Invoice 1002 of row 15: the customer is on its Accounts Receivable line.
	customer := ""
	for _, w := range testWrites(resp, "customers") {
		if testBody(t, w)["display_name"] == "Hank's Kayak Rentals" {
			customer = w.ID
		}
	}
	found := false
	for _, e := range entries {
		if e.entry["memo"] != "QuickBooks Invoice 1002 · Hank's Kayak Rentals [QB 10]" {
			continue
		}
		found = true
		if customer == "" || e.lines[0]["customer"] != customer || e.entry["date"] != "2026-07-24" {
			t.Errorf("transaction 10: customer %q, entry %v, first line %v", customer, e.entry, e.lines[0])
		}
	}
	if !found {
		t.Error("no entry of Invoice 1002")
	}
}

func TestPlanHistory_Memo(t *testing.T) {
	b := historyBlock{ID: "131", Type: "Invoice", Number: "1035", Name: "Hank's Kayak Rentals", Lines: []historyLine{{Description: "Pool service"}}}
	cases := []struct {
		name  string
		block historyBlock
		flags []string
		want  string
	}{
		{"all parts", b, nil, "QuickBooks Invoice 1035 · Hank's Kayak Rentals · Pool service [QB 131]"},
		{"both flags", b, []string{"open", "stock"}, "QuickBooks Invoice 1035 · Hank's Kayak Rentals · Pool service [QB 131 open stock]"},
		{"no number, no name", historyBlock{ID: "9", Type: "Deposit", Lines: []historyLine{{}}}, []string{"stock"}, "QuickBooks Deposit [QB 9 stock]"},
	}
	for _, c := range cases {
		got := historyMemo(c.block, c.flags...)
		if got != c.want {
			t.Errorf("%s: memo = %q, want %q", c.name, got, c.want)
		}
		id, open, stock, ok := historyTail(got)
		if !ok || id != c.block.ID || open != strings.Contains(got, " open") || stock != strings.Contains(got, " stock") {
			t.Errorf("%s: tail of %q = %q, %v, %v, %v", c.name, got, id, open, stock, ok)
		}
	}
	long := b
	long.Lines = []historyLine{{Description: strings.Repeat("é", 5000)}}
	got := historyMemo(long, "open")
	if n := len([]rune(got)); n > maxMemoLength || !strings.HasSuffix(got, " [QB 131 open]") {
		t.Errorf("a long memo has %d characters and ends %q", n, got[len(got)-20:])
	}
	for _, memo := range []string{"QuickBooks import", "[QB 131] and more", "[QB 13 1]", "[QB ]"} {
		if _, _, _, ok := historyTail(memo); ok {
			t.Errorf("historyTail(%q) is ok", memo)
		}
	}
}

func TestPlanHistory_RulesOfABlock(t *testing.T) {
	// The close date is before the opening day (spec 10.1.4): a close date on
	// or after it closes the whole period (TestHistoryStart_CloseDate).
	snap := testBalanceSnapshot()
	snap.CloseDate = "2026-01-30"
	snap.Accounts = append(snap.Accounts,
		api.SnapshotAccount{ID: "snapar000000001", FullName: "QBO case Receivable", Type: "accounts_receivable", DetailType: "accounts_receivable"},
		api.SnapshotAccount{ID: "snapap000000001", FullName: "QBO case Payable", Type: "accounts_payable", DetailType: "accounts_payable"})
	snap.Customers = []api.SnapshotCustomer{
		{ID: "snapcust0000001", DisplayName: "QBO case Marina"},
		{ID: "snapcust0000002", DisplayName: "Dock 4", Parent: "snapcust0000001"},
		{ID: "snapcust0000003", DisplayName: "QBO case Gone", Inactive: true},
	}
	snap.Vendors = []api.SnapshotVendor{{ID: "snapvend0000001", DisplayName: "QBO case Shell"}}
	rows := testBlocks(
		testCheckBlock("1", "01/31/2026", "100", "10.00"), // row 7: before the history start
		testCheckBlock("2", "02/01/2026", "101", "20.00"), // row 11
		testCheckBlock("3", "11/30/2026", "102", "30.00"), // row 15: after the starting date
		[][9]string{ // row 19: an account Books does not have
			{"4"},
			{"", "03/01/2026", "Check", "103", "", "", "QBO case Checking", "", "5.00"},
			{"", "", "", "", "", "", "QBO case Nowhere", "5.00", ""},
			{"Total for 4", "", "", "", "", "", "", "5.00", "5.00"},
		},
		[][9]string{ // row 23: an invoice of a sub-customer
			{"5"},
			{"", "03/02/2026", "Invoice", "1001", "QBO case Marina:Dock 4", "Opening", "QBO case Receivable", "75.00", ""},
			{"", "", "", "", "", "Pool service", "QBO case Sales", "", "75.00"},
			{"Total for 5", "", "", "", "", "", "", "75.00", "75.00"},
		},
		[][9]string{ // row 27: a bill of a vendor
			{"6"},
			{"", "03/03/2026", "Bill", "", "QBO case Shell", "", "QBO case Payable", "", "40.00"},
			{"", "", "", "", "", "", "QBO case Van:Fuel", "40.00", ""},
			{"Total for 6", "", "", "", "", "", "", "40.00", "40.00"},
		},
		[][9]string{ // row 31: an invoice of an inactive customer
			{"7"},
			{"", "03/04/2026", "Invoice", "1002", "QBO case Gone", "", "QBO case Receivable", "15.00", ""},
			{"", "", "", "", "", "", "QBO case Sales", "", "15.00"},
			{"Total for 7", "", "", "", "", "", "", "15.00", "15.00"},
		},
		[][9]string{ // row 35: a customer Books does not have
			{"8"},
			{"", "03/05/2026", "Invoice", "1003", "QBO case Stranger", "", "QBO case Receivable", "25.00", ""},
			{"", "", "", "", "", "", "QBO case Sales", "", "25.00"},
			{"Total for 8", "", "", "", "", "", "", "25.00", "25.00"},
		},
	)
	resp := testPlanHistoryFrom(t, "2026-02-01", testCaseDate, snap, testJournal(t, rows...))
	k := testKind(t, resp, api.KindHistory)
	testStatus(t, k, 7, api.StatusSkipped, reasonBeforeStart)
	testStatus(t, k, 11, api.StatusReady, "")
	testStatus(t, k, 15, api.StatusSkipped, reasonAfterStart)
	testStatus(t, k, 19, api.StatusError, "No account named QBO case Nowhere.")
	testStatus(t, k, 23, api.StatusReady, "")
	testStatus(t, k, 27, api.StatusReady, "")
	testStatus(t, k, 31, api.StatusReady, "")
	testStatus(t, k, 35, api.StatusReady, "")
	// The close date is the day before the opening day: no row is closed.
	closed := fmt.Sprintf(msgClosedF, snap.CloseDate)
	for _, row := range k.Rows {
		if strings.Contains(row.Detail, closed) {
			t.Errorf("row %d: detail %q has the closed Error", row.Row, row.Detail)
		}
	}
	if got := testRow(t, k, 11); got.Name != "Check 101 · QBO case Shell" || got.Detail != "2026-02-01, 20.00." {
		t.Errorf("row 11: name %q, detail %q", got.Name, got.Detail)
	}
	if got := testRow(t, k, 31).Detail; !strings.Contains(got, "QBO case Gone is inactive in Books: the line has no name.") {
		t.Errorf("row 31: detail %q", got)
	}
	if got := testRow(t, k, 35).Detail; !strings.Contains(got, "The name QBO case Stranger is not a customer in Books.") {
		t.Errorf("row 35: detail %q", got)
	}
	entries := testHistoryEntries(t, resp)
	if len(entries) != 5 {
		t.Fatalf("%d entries, want 5", len(entries))
	}
	byMemo := map[string]testEntry{}
	for _, e := range entries {
		id, _, _, _ := historyTail(e.entry["memo"].(string))
		byMemo[id] = e
	}
	check := byMemo["2"]
	if check.entry["memo"] != "QuickBooks Check 101 · QBO case Shell · Fuel for the van [QB 2]" || check.entry["date"] != "2026-02-01" {
		t.Errorf("entry of transaction 2: %v", check.entry)
	}
	if l := check.lines[0]; l["account"] != "snapcheck000001" || l["credit"] != float64(2000) || l["debit"] != float64(0) || l["memo"] != "Fuel for the van" || l["position"] != float64(1) {
		t.Errorf("line 1 of transaction 2: %v", l)
	}
	if l := check.lines[1]; l["account"] != "snapfuela000001" || l["debit"] != float64(2000) || l["memo"] != "Fuel" {
		t.Errorf("line 2 of transaction 2: %v", l)
	}
	if l := byMemo["5"].lines[0]; l["customer"] != "snapcust0000002" || l["vendor"] != nil {
		t.Errorf("the A/R line of transaction 5: %v", l)
	}
	if l := byMemo["5"].lines[1]; l["customer"] != nil {
		t.Errorf("the income line of transaction 5 names a customer: %v", l)
	}
	if l := byMemo["6"].lines[0]; l["vendor"] != "snapvend0000001" || l["customer"] != nil {
		t.Errorf("the A/P line of transaction 6: %v", l)
	}
	for _, id := range []string{"7", "8"} {
		if l := byMemo[id].lines[0]; l["customer"] != nil {
			t.Errorf("the A/R line of transaction %s names a customer: %v", id, l)
		}
	}
}

func TestPlanHistory_BooksHasOpeningBalances(t *testing.T) {
	snap := testBalanceSnapshot()
	snap.OpeningBalanceID, snap.OpeningBalanceDate, snap.OpeningBalanceStatus = "snapopening0001", "2026-01-01", "posted"
	resp := testPlanHistory(t, snap, testJournal(t, testCheckBlock("1", "02/01/2026", "100", "10.00")...))
	testStatus(t, testKind(t, resp, api.KindHistory), 7, api.StatusError, msgHistoryForeignOpening)
	if writes := testWrites(resp, api.KindHistory); len(writes) != 0 {
		t.Errorf("%d history writes on top of opening balances", len(writes))
	}
}

// The snapshot has no defined order: a draft that comes before a posted entry
// of the same id must not make the plan post a second copy.
func TestPlanHistory_PostedEntryWinsOverDraftOfSameID(t *testing.T) {
	rows := testBlocks(testCheckBlock("1", "02/01/2026", "100", "10.00"))
	snap := testBalanceSnapshot()
	snap.HistoryEntries = []api.HistoryEntryRef{
		{ID: "snapentry000001", Memo: "QuickBooks Check 100 · QBO case Shell [QB 1]", Status: "draft"},
		{ID: "snapentry000002", Number: "JE-1", Memo: "QuickBooks Check 100 · QBO case Shell [QB 1]", Status: "posted"},
	}
	resp := testPlanHistory(t, snap, testJournal(t, rows...))
	testStatus(t, testKind(t, resp, api.KindHistory), 7, api.StatusSkipped, reasonExists)
	if writes := testWrites(resp, api.KindHistory); len(writes) != 0 {
		t.Errorf("%d history writes for an entry that is posted", len(writes))
	}
}

func TestEmitDocs_BoundsAGroupOfPosts(t *testing.T) {
	r := &run{created: map[string][2]int{}}
	for i := 0; i < docGroupSize+1; i++ {
		r.docs = append(r.docs, plannedDoc{
			day: "2026-02-01", rank: docRankEntry, order: i, kind: api.KindHistory,
			post: api.RecordWrite{Op: api.OpUpdate, Name: "p"},
			done: []api.KindCount{{Kind: api.KindHistory, Rows: 1}},
		})
	}
	r.emitDocs()
	var got []int
	for _, g := range r.groups {
		got = append(got, len(g.Writes))
	}
	if fmt.Sprint(got) != fmt.Sprint([]int{docGroupSize, 1}) {
		t.Errorf("post groups: got %v, want [%d 1]", got, docGroupSize)
	}
}

func TestPlanHistory_AnEarlierRun(t *testing.T) {
	rows := testBlocks(
		testCheckBlock("1", "02/01/2026", "100", "10.00"), // row 7: posted
		testCheckBlock("2", "02/02/2026", "101", "20.00"), // row 11: a draft
		testCheckBlock("3", "02/03/2026", "102", "30.00"), // row 15: new
	)
	snap := testBalanceSnapshot()
	snap.HistoryEntries = []api.HistoryEntryRef{
		{ID: "snapentry000001", Number: "JE-1", Memo: "QuickBooks Check 100 · QBO case Shell [QB 1]", Status: "posted"},
		{ID: "snapentry000002", Memo: "QuickBooks Check 101 · QBO case Shell [QB 2]", Status: "draft"},
		{ID: "snapentry000009", Number: "JE-9", Memo: "A note that names [QB 3] in its text", Status: "posted"},
	}
	resp := testPlanHistory(t, snap, testJournal(t, rows...))
	k := testKind(t, resp, api.KindHistory)
	testStatus(t, k, 7, api.StatusSkipped, reasonExists)
	testStatus(t, k, 11, api.StatusReady, "")
	testStatus(t, k, 15, api.StatusReady, "")
	if got := testRow(t, k, 11).Detail; !strings.Contains(got, detailEarlierRun) {
		t.Errorf("row 11: detail %q", got)
	}
	entries := testHistoryEntries(t, resp)
	if len(entries) != 1 || entries[0].entry["date"] != "2026-02-03" {
		t.Fatalf("created entries: %+v, want the one of transaction 3", entries)
	}
	var posts []string
	for _, w := range testWrites(resp, api.KindHistory) {
		if w.Op == api.OpUpdate {
			posts = append(posts, w.ID)
		}
	}
	if len(posts) != 2 || posts[0] != "snapentry000002" || posts[1] != entries[0].id {
		t.Errorf("posts = %v, want the draft of the earlier run and then the new entry", posts)
	}
}

func TestPlanHistory_Totals(t *testing.T) {
	resp := testPlanHistory(t, testBalanceSnapshot(), testJournal(t, testCheckBlock("1", "02/01/2026", "100", "10.00")...))
	found := false
	for _, total := range resp.RunTotals {
		if total.Kind == api.KindHistory {
			found = total.Rows == 1
		}
	}
	if !found {
		t.Errorf("run totals = %+v, want 1 row of the history", resp.RunTotals)
	}
}

func TestPlanHistory_BlocksTheFileCannotBring(t *testing.T) {
	r := &run{req: api.PlanRequest{Date: testCaseDate}}
	cases := []struct {
		name           string
		block          historyBlock
		status, reason string
	}{
		{"an id with a space", historyBlock{ID: "13 1", Day: "2026-02-01", Lines: []historyLine{{}}}, api.StatusError, `The transaction id "13 1" has a space or a bracket.`},
		{"an id with a bracket", historyBlock{ID: "13]", Day: "2026-02-01", Lines: []historyLine{{}}}, api.StatusError, `The transaction id "13]" has a space or a bracket.`},
		{"too many lines", historyBlock{ID: "1", Day: "2026-02-01", Lines: make([]historyLine, 1001)}, api.StatusError, "Books takes at most 1,000 lines in one entry; the transaction has 1001."},
		{"a problem of the block", historyBlock{ID: "1", Day: "2026-02-01", Problem: "Debits and credits differ."}, api.StatusError, "Debits and credits differ."},
		{"no amounts", historyBlock{ID: "1", Day: "2026-02-01", Empty: true}, api.StatusSkipped, reasonNoAmounts},
		{"a problem after the starting date", historyBlock{ID: "1", Day: "2026-11-30", Problem: "Debits and credits differ."}, api.StatusSkipped, reasonAfterStart},
	}
	for _, c := range cases {
		e := &historyEntry{Block: c.block}
		readHistoryEntry(r, e)
		if e.status != c.status || e.reason != c.reason {
			t.Errorf("%s: status %q, reason %q; want %q, %q", c.name, e.status, e.reason, c.status, c.reason)
		}
	}
}

func TestPlanHistory_AFlagTheStoredEntryLacks(t *testing.T) {
	block := func(id string) historyBlock { return historyBlock{ID: id, Day: "2026-02-01"} }
	r := &run{req: api.PlanRequest{Date: testCaseDate, Snapshot: api.Snapshot{HistoryEntries: []api.HistoryEntryRef{
		{ID: "snapentry000001", Number: "JE-7", Memo: "QuickBooks Invoice 1 [QB 1]", Status: "posted"},
		{ID: "snapentry000002", Memo: "QuickBooks Invoice 2 [QB 2 open]", Status: "draft"},
		{ID: "snapentry000003", Number: "JE-8", Memo: "QuickBooks Invoice 3 [QB 3 open stock]", Status: "posted"},
		{ID: "snapentry000004", Number: "JE-9", Memo: "QuickBooks Invoice 4 [QB 4 open]", Status: "posted"},
		{ID: "snapentry000005", Memo: "QuickBooks Invoice 5 [QB 5 open]", Status: "draft"},
		{ID: "snapentry000006", Memo: "QuickBooks Invoice 6 [QB 6 stock]", Status: "draft"},
		{ID: "snapentry000007", Memo: "QuickBooks Invoice 7 [QB 7 open stock]", Status: "draft"},
		{ID: "snapentry000008", Memo: "QuickBooks Invoice 8 [QB 8 open stock]", Status: "draft"},
	}}}}
	r.history = []*historyEntry{
		{Block: block("1"), stock: true},
		{Block: block("2"), open: true, stock: true},
		{Block: block("3"), open: true, stock: true},
		{Block: block("4")},
		{Block: block("5")},
		{Block: block("6")},
		{Block: block("7"), open: true, stock: true},
		{Block: block("8"), stock: true},
	}
	settleHistory(r)
	want := [][2]string{
		{api.StatusError, "Void the entry JE-7 in Books, then import again."},
		{api.StatusError, msgDeleteDraft},
		{api.StatusSkipped, reasonExists},
		// A flag that the stored entry has and the file no longer asks for
		// changes nothing: the entry is in Books.
		{api.StatusSkipped, reasonExists},
		// A draft keeps the split of its flags, so a flag the file no longer
		// asks for leaves a clearing account unbalanced when it is posted.
		{api.StatusError, msgDeleteDraft},
		{api.StatusError, msgDeleteDraft},
		{"", ""},
		{api.StatusError, msgDeleteDraft},
	}
	for i, e := range r.history {
		if e.status != want[i][0] || e.reason != want[i][1] {
			t.Errorf("transaction %s: status %q, reason %q; want %q", e.Block.ID, e.status, e.reason, want[i])
		}
	}
}

func TestPlanHistory_ALongLineDescriptionIsCut(t *testing.T) {
	long := strings.Repeat("é", 1200)
	resp := testPlanHistory(t, testBalanceSnapshot(), testJournal(t,
		[9]string{"1"},
		[9]string{"", "02/01/2026", "Check", "100", "", "Fuel", "QBO case Checking", "", "10.00"},
		[9]string{"", "", "", "", "", long, "QBO case Van:Fuel", "10.00", ""},
		[9]string{"Total for 1", "", "", "", "", "", "", "10.00", "10.00"}))
	entries := testHistoryEntries(t, resp)
	if len(entries) != 1 || len(entries[0].lines) != 2 {
		t.Fatalf("entries: %+v", entries)
	}
	if memo, _ := entries[0].lines[1]["memo"].(string); memo != strings.Repeat("é", maxLineMemoLength) {
		t.Errorf("the line memo has %d characters, want %d", len([]rune(memo)), maxLineMemoLength)
	}
}

func TestEmitDocs_GroupsOfCreatesAndPosts(t *testing.T) {
	doc := func(day string, rank, order, creates int, kind string) plannedDoc {
		d := plannedDoc{day: day, rank: rank, order: order, kind: kind, done: []api.KindCount{{Kind: kind, Rows: 1}}}
		for i := 0; i < creates; i++ {
			d.creates = append(d.creates, api.RecordWrite{Op: api.OpCreate, Name: day})
		}
		d.post = api.RecordWrite{Op: api.OpUpdate, Name: day}
		return d
	}
	r := &run{created: map[string][2]int{}}
	r.docs = []plannedDoc{
		doc("2026-02-03", docRankEntry, 0, 10, api.KindHistory),
		doc("2026-02-01", docRankEntry, 1, 300, api.KindHistory),
		doc("2026-02-01", docRankEntry, 2, 100, api.KindHistory),
		doc("2026-02-02", docRankEntry, 3, 1001, api.KindHistory), // more than a group: alone
		doc("2026-02-03", docRankAdjustment, 0, 2, api.KindInventoryHistory),
		doc("2026-02-01", docRankEntry, 4, 1, api.KindHistory), // over 400 with the two before it
		doc("2026-02-04", docRankEntry, 5, 0, api.KindHistory), // a draft of an earlier run
	}
	r.emitDocs()
	var got []string
	for _, g := range r.groups {
		creates, posts, rows := 0, 0, 0
		for _, w := range g.Writes {
			if w.Op == api.OpCreate {
				creates++
			} else {
				posts++
			}
		}
		for _, d := range g.Done {
			rows += d.Rows
		}
		got = append(got, fmt.Sprintf("%s %s c%d p%d d%d", g.Kind, g.Writes[0].Name, creates, posts, rows))
	}
	want := []string{
		"history 2026-02-01 c400 p0 d0", "history 2026-02-01 c0 p2 d2",
		"history 2026-02-01 c1 p0 d0", "history 2026-02-01 c0 p1 d1",
		"history 2026-02-02 c1001 p0 d0", "history 2026-02-02 c0 p1 d1",
		"history 2026-02-03 c10 p0 d0", "history 2026-02-03 c0 p1 d1",
		"inventory-history 2026-02-03 c2 p0 d0", "inventory-history 2026-02-03 c0 p1 d1",
		"history 2026-02-04 c0 p1 d1",
	}
	if strings.Join(got, "; ") != strings.Join(want, "; ") {
		t.Errorf("groups: got %s; want %s", strings.Join(got, " | "), strings.Join(want, " | "))
	}
}
