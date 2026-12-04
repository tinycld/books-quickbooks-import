package qbo

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The open balance at the history start of each customer and vendor (spec
// 10.4): one manual journal entry for each party whose A/R (A/P) Aging Detail
// sum differs from its lines of the period.

const (
	testPartiesStart = "2026-03-01"
	testPartiesDay   = "2026-02-28"
	testPartyA       = "snappartya00001"
	testPartyB       = "snappartyb00001"
	testPartyC       = "snappartyc00001"
	testPartyD       = "snappartyd00001"
	testPartyV       = "snappartyv00001"
)

// testPartySnapshot is testOpeningSnapshot with the customers A, B, C, D and
// the vendor V.
func testPartySnapshot() api.Snapshot {
	snap := testOpeningSnapshot()
	snap.Customers = append(snap.Customers,
		api.SnapshotCustomer{ID: testPartyA, DisplayName: "A"},
		api.SnapshotCustomer{ID: testPartyB, DisplayName: "B"},
		api.SnapshotCustomer{ID: testPartyC, DisplayName: "C"},
		api.SnapshotCustomer{ID: testPartyD, DisplayName: "D"})
	snap.Vendors = append(snap.Vendors, api.SnapshotVendor{ID: testPartyV, DisplayName: "V"})
	return snap
}

// testPlanParties plans a history from testPartiesStart through
// testOpeningDate.
func testPlanParties(t *testing.T, snap api.Snapshot, files ...File) api.PlanResponse {
	t.Helper()
	return testPlanHistoryFrom(t, testPartiesStart, testOpeningDate, snap, files...)
}

// testDerivedInvoices is the A/R Aging Detail of TestPartyOpening_Derived,
// with the extra rows after its two.
func testDerivedInvoices(t *testing.T, extra ...[8]string) File {
	t.Helper()
	rows := append([][8]string{
		{"", "02/10/2026", "Payment", "", "A", "", "", "-50.00"},     // row 6
		{"", "04/01/2026", "Invoice", "1001", "A", "", "", "200.00"}, // row 7
	}, extra...)
	return testOpenInvoices(t, testOpeningAsOf, rows...)
}

// testDerivedJournal is the period of TestPartyOpening_Derived: an invoice of
// 200.00 and a payment of 120.00 of A, then the blocks given.
func testDerivedJournal(t *testing.T, extra ...[][9]string) File {
	t.Helper()
	blocks := append([][][9]string{
		testInvoiceTxn("1", "04/01/2026", "1001", "A", "200.00"),
		testPaymentTxn("2", "05/01/2026", "", "A", "120.00"),
	}, extra...)
	return testJournal(t, testBlocks(blocks...)...)
}

// testPartyEntries are the planned party entries, by the id of their tail.
func testPartyEntries(t *testing.T, resp api.PlanResponse) map[string]testEntry {
	t.Helper()
	out := map[string]testEntry{}
	for id, e := range testEntriesByID(t, resp) {
		if strings.HasPrefix(id, "ar-") || strings.HasPrefix(id, "ap-") {
			out[id] = e
		}
	}
	return out
}

// testPartyLine checks one line of a party entry.
func testPartyLine(t *testing.T, line map[string]any, account string, net int64, partyKey, party string) {
	t.Helper()
	if line["account"] != account || testNet(t, line) != net {
		t.Errorf("line %v: want account %s, debit less credit %d", line, account, net)
	}
	for _, key := range []string{"customer", "vendor"} {
		want := any(nil)
		if key == partyKey {
			want = party
		}
		if line[key] != want {
			t.Errorf("line %v: %s %v, want %v", line, key, line[key], want)
		}
	}
}

// testPartyRows are the names of the rows of the party entries, in order.
func testPartyRows(t *testing.T, resp api.PlanResponse) []string {
	t.Helper()
	var out []string
	for _, row := range testKind(t, resp, api.KindHistory).Rows {
		if strings.HasPrefix(row.Name, rowPartyOpening+" · ") {
			out = append(out, row.Name)
		}
	}
	return out
}

func TestPartyOpening_TailIsParsed(t *testing.T) {
	id, open, stock, ok := historyTail("QuickBooks open balance at history start · A [QB ar-abc123def456ghi open]")
	if !ok || id != "ar-abc123def456ghi" || !open || stock {
		t.Errorf("historyTail: %q open %v stock %v ok %v", id, open, stock, ok)
	}
	refs := historyRefs([]api.HistoryEntryRef{{ID: "snapinvoice0001", Memo: "QuickBooks Invoice 1 [QB ar-abc123def456ghi/2]", Status: "posted"}})
	if ref, ok := refs["ar-abc123def456ghi/2"]; !ok || ref.ID != "snapinvoice0001" {
		t.Errorf("historyRefs: %v", refs)
	}
}

func TestPartyOpening_Derived(t *testing.T) {
	// The probe runs before planFullHistory; the run it keeps holds the sums
	// once Plan has answered.
	var planned *run
	testProbe(t, func(r *run) { planned = r })
	resp := testPlanParties(t, testPartySnapshot(), testDerivedJournal(t), testDerivedInvoices(t))
	p := planned.partyOpenings[api.KindOpenInvoices+"\x00"+testPartyA]
	if p == nil || p.open != 15000 || p.period != 8000 || p.opening != 7000 {
		t.Errorf("the opening of A %+v, want open 15000, period 8000, opening 7000", p)
	}
	entries := testPartyEntries(t, resp)
	e, ok := entries["ar-"+testPartyA]
	if !ok || len(entries) != 1 {
		t.Fatalf("party entries %v, want one of A", entries)
	}
	if e.entry["date"] != testPartiesDay || e.entry["memo"] != "QuickBooks open balance at history start · A [QB ar-"+testPartyA+"]" ||
		e.entry["origin"] != "manual" || e.entry["doc_type"] != "journal" || e.entry["status"] != "draft" {
		t.Errorf("the entry of A: %v", e.entry)
	}
	if len(e.lines) != 2 {
		t.Fatalf("the entry of A has %d lines, want 2: %v", len(e.lines), e.lines)
	}
	testPartyLine(t, e.lines[0], testReceivable, 7000, "customer", testPartyA)
	testPartyLine(t, e.lines[1], testOBE, -7000, "", "")
	row := testRowNamed(t, testKind(t, resp, api.KindHistory), "Open balance at history start · A")
	if row.Row != 0 || row.Status != api.StatusReady || row.File != "" {
		t.Errorf("the row of A: %+v, want row 0, Ready, no file", row)
	}
	if got := row.Detail; got != testPartiesDay+", 70.00." {
		t.Errorf("the row of A: detail %q", got)
	}
}

func TestPartyOpening_Sides(t *testing.T) {
	journal := testJournal(t, testInvoiceTxn("1", "04/01/2026", "1002", "C", "40.00")...)
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "02/01/2026", "Journal Entry", "", "B", "", "", "-30.00"}, // row 6
		[8]string{"", "04/01/2026", "Invoice", "1002", "C", "", "", "40.00"},    // row 7: opening 0
	)
	bills := testUnpaidBills(t, testOpeningAsOf,
		[9]string{"", "02/01/2026", "Journal Entry", "", "V", "", "", "90.00", "90.00"}, // row 6
	)
	resp := testPlanParties(t, testPartySnapshot(), journal, invoices, bills)
	entries := testPartyEntries(t, resp)
	if len(entries) != 2 {
		t.Fatalf("party entries %v, want those of B and V", entries)
	}
	v := entries["ap-"+testPartyV]
	if len(v.lines) != 2 || !strings.HasSuffix(v.entry["memo"].(string), "· V [QB ap-"+testPartyV+"]") {
		t.Fatalf("the entry of V: %v %v", v.entry, v.lines)
	}
	testPartyLine(t, v.lines[0], testPayable, -9000, "vendor", testPartyV)
	testPartyLine(t, v.lines[1], testOBE, 9000, "", "")
	b := entries["ar-"+testPartyB]
	if len(b.lines) != 2 {
		t.Fatalf("the entry of B: %v", b.lines)
	}
	testPartyLine(t, b.lines[0], testReceivable, -3000, "customer", testPartyB)
	testPartyLine(t, b.lines[1], testOBE, 3000, "", "")
}

func TestPartyOpening_Account(t *testing.T) {
	const arMain, arOther = "snaparmain00001", "snaparother0001"
	snapshot := func(obeInactive bool) api.Snapshot {
		snap := testPartySnapshot()
		var accounts []api.SnapshotAccount
		for _, a := range snap.Accounts {
			if a.Type == "accounts_receivable" {
				continue
			}
			if a.ID == testOBE {
				a.Inactive = obeInactive
			}
			accounts = append(accounts, a)
		}
		snap.Accounts = append(accounts,
			api.SnapshotAccount{ID: arOther, FullName: "AR Other", Type: "accounts_receivable", DetailType: "accounts_receivable"},
			api.SnapshotAccount{ID: arMain, FullName: "AR Main", Type: "accounts_receivable", DetailType: "accounts_receivable"})
		return snap
	}
	// A has only a period line, on AR Other; B has only a row of the file.
	journal := testJournal(t, testTxn("1", "04/01/2026", "Invoice", "1001", "A",
		[3]string{"AR Other", "100.00", ""}, [3]string{"QBO case Sales", "", "100.00"})...)
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "02/01/2026", "Journal Entry", "", "B", "", "", "50.00"}) // row 6
	// The A/R Aging Detail adds to 50.00 (spec 5.4.2).
	balances := testBalancesFile(t, testOpeningAsOf, [3]string{"AR Other", "50.00", ""})

	resp := testPlanParties(t, snapshot(false), journal, invoices, balances)
	entries := testPartyEntries(t, resp)
	if len(entries) != 2 {
		t.Fatalf("party entries %v, want those of A and B", entries)
	}
	testPartyLine(t, entries["ar-"+testPartyA].lines[0], arOther, -10000, "customer", testPartyA)
	testPartyLine(t, entries["ar-"+testPartyB].lines[0], arOther, 5000, "customer", testPartyB)

	// With no Trial Balance: the first by full name.
	resp = testPlanParties(t, snapshot(false), journal, invoices)
	testPartyLine(t, testPartyEntries(t, resp)["ar-"+testPartyB].lines[0], arMain, 5000, "customer", testPartyB)

	// An inactive Opening Balance Equity account: the entries are Errors.
	resp = testPlanParties(t, snapshot(true), journal, invoices)
	if entries := testPartyEntries(t, resp); len(entries) != 0 {
		t.Errorf("party entries %v, want none", entries)
	}
	_, want := (&run{accounts: map[string]accountRef{"obe": {id: testOBE, detail: "opening_balance_equity", inactive: true, fullName: "QBO case Opening Balance Equity"}}}).openingBalanceEquity()
	h := testKind(t, resp, api.KindHistory)
	for _, name := range []string{"A", "B"} {
		row := testRowNamed(t, h, rowPartyOpening+" · "+name)
		if row.Status != api.StatusError || row.Reason != want || want == "" {
			t.Errorf("the row of %s: %+v, want the Error %q", name, row, want)
		}
	}
}

func TestPartyOpening_PaymentsSettleItFirst(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testInvoiceTxn("1", "04/01/2026", "1001", "A", "100.00"),
		testPaymentTxn("2", "05/01/2026", "", "A", "100.00"),
	)...)
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "02/01/2026", "Journal Entry", "", "A", "", "", "100.00"}) // row 6
	resp := testPlanParties(t, testPartySnapshot(), journal, invoices)
	byID := testEntriesByID(t, resp)
	party, payment := byID["ar-"+testPartyA].lines, byID["2"].lines
	if len(party) != 2 || len(payment) != 2 {
		t.Fatalf("lines: party %v, payment %v", party, payment)
	}
	testPartyLine(t, party[0], testReceivable, 10000, "customer", testPartyA)
	if payment[1]["settles"] == nil || payment[1]["settles"] != party[0]["id"] {
		t.Errorf("the payment's A/R line settles %v, want the party line %v", payment[1]["settles"], party[0]["id"])
	}
}

func TestPartyOpening_RowAfterStartingDate(t *testing.T) {
	invoices := testDerivedInvoices(t, [8]string{"", "12/05/2026", "Payment", "", "A", "", "", "-40.00"})
	resp := testPlanParties(t, testPartySnapshot(), testDerivedJournal(t), invoices)
	e, ok := testPartyEntries(t, resp)["ar-"+testPartyA]
	if !ok || len(e.lines) != 2 {
		t.Fatalf("the entry of A: %v", e)
	}
	testPartyLine(t, e.lines[0], testReceivable, 7000, "customer", testPartyA)

	invoices = testDerivedInvoices(t, [8]string{"", "02/12/2026", "Journal Entry", "", "A", "", "", "abc"}) // row 8
	resp = testPlanParties(t, testPartySnapshot(), testDerivedJournal(t), invoices)
	if entries := testPartyEntries(t, resp); len(entries) != 0 {
		t.Errorf("party entries %v, want none", entries)
	}
	partyRow := rowPartyOpening + " · A"
	row := testRowNamed(t, testKind(t, resp, api.KindHistory), partyRow)
	if row.Status != api.StatusError || row.Reason != "Row 8 of the A/R Aging Detail file has an error." {
		t.Errorf("the row of A: %+v", row)
	}
	// The row of the cell shows the cell's problem, not only the party entry.
	testStatus(t, testKind(t, resp, api.KindOpenInvoices), 8, api.StatusError, msgOpenAmount)
	// The payment of A would settle the party line first once the cell is
	// corrected (history spec 13): it waits for it.
	testWantRow(t, resp, "Payment · A", api.StatusError, fmt.Sprintf(msgSettleTargetF, partyRow))
	if _, has := testEntriesByID(t, resp)["2"]; has {
		t.Error("the payment of A has a write")
	}
}

// The name of a party entry is the name of the customer (vendor) record, not
// the file's text, which may differ from it only by fold.
func TestPartyOpening_RecordName(t *testing.T) {
	journal := testJournal(t, testInvoiceTxn("1", "04/01/2026", "1001", "d", "40.00")...)
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "02/01/2026", "Journal Entry", "", "a", "", "", "20.00"}) // row 6
	resp := testPlanParties(t, testPartySnapshot(), journal, invoices)
	want := []string{rowPartyOpening + " · A", rowPartyOpening + " · D"}
	if got := testPartyRows(t, resp); !reflect.DeepEqual(got, want) {
		t.Errorf("party rows %v, want %v", got, want)
	}
	entries := testPartyEntries(t, resp)
	for name, id := range map[string]string{"A": testPartyA, "D": testPartyD} {
		memo := memoPartyOpening + " · " + name + " [QB ar-" + id + "]"
		if got := entries["ar-"+id].entry["memo"]; got != memo {
			t.Errorf("the memo of %s %v, want %q", name, got, memo)
		}
	}
}

// Steps 2 and 3 of rule 4 skip an account that is inactive in Books.
func TestPartyOpening_InactiveSideAccount(t *testing.T) {
	const arMain, arOther = "snaparmain00001", "snaparother0001"
	snapshot := func(inactive ...string) api.Snapshot {
		snap := testPartySnapshot()
		var accounts []api.SnapshotAccount
		for _, a := range snap.Accounts {
			if a.Type != "accounts_receivable" {
				accounts = append(accounts, a)
			}
		}
		snap.Accounts = append(accounts,
			api.SnapshotAccount{ID: arOther, FullName: "AR Other", Type: "accounts_receivable", DetailType: "accounts_receivable"},
			api.SnapshotAccount{ID: arMain, FullName: "AR Main", Type: "accounts_receivable", DetailType: "accounts_receivable"})
		for i := range snap.Accounts {
			if slices.Contains(inactive, snap.Accounts[i].ID) {
				snap.Accounts[i].Inactive = true
			}
		}
		return snap
	}
	journal := testJournal(t, testMoveBlock("1", "04/01/2026", "Deposit", "QBO case Checking", "QBO case Sales", "10.00")...)
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "02/01/2026", "Journal Entry", "", "B", "", "", "50.00"}) // row 6
	balances := testBalancesFile(t, testOpeningAsOf, [3]string{"AR Main", "50.00", ""})

	// AR Main is the Trial Balance row and the first by name: inactive, it is
	// skipped twice.
	resp := testPlanParties(t, snapshot(arMain), journal, invoices, balances)
	b, ok := testPartyEntries(t, resp)["ar-"+testPartyB]
	if !ok || len(b.lines) != 2 {
		t.Fatalf("the entry of B: %v", b)
	}
	testPartyLine(t, b.lines[0], arOther, 5000, "customer", testPartyB)

	resp = testPlanParties(t, snapshot(arMain, arOther), journal, invoices, balances)
	row := testRowNamed(t, testKind(t, resp, api.KindHistory), rowPartyOpening+" · B")
	if want := fmt.Sprintf(msgNoSideAccountF, "Accounts receivable"); row.Status != api.StatusError || row.Reason != want {
		t.Errorf("the row of B: %+v, want the Error %q", row, want)
	}
}

func TestPartyOpening_Unread(t *testing.T) {
	journal := testDerivedJournal(t, testMoveBlock("3", "06/01/2026", "Deposit", "QBO case Checking", "QBO case Nowhere", "10.00"))
	balances := testBalancesFile(t, testOpeningAsOf, [3]string{"QBO case Checking", "100.00", ""})
	resp := testPlanParties(t, testPartySnapshot(), journal, testDerivedInvoices(t), balances)
	if entries := testPartyEntries(t, resp); len(entries) != 0 {
		t.Errorf("party entries %v, want none", entries)
	}
	if rows := testPartyRows(t, resp); len(rows) != 0 {
		t.Errorf("party rows %v, want none", rows)
	}
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, msgHistoryUnread)
}

func TestPartyOpening_Order(t *testing.T) {
	journal := testJournal(t, testInvoiceTxn("1", "04/01/2026", "1001", "D", "40.00")...)
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "02/01/2026", "Journal Entry", "", "C", "", "", "10.00"},
		[8]string{"", "02/01/2026", "Journal Entry", "", "A", "", "", "20.00"},
		[8]string{"", "02/01/2026", "Journal Entry", "", "B", "", "", "30.00"},
	)
	bills := testUnpaidBills(t, testOpeningAsOf,
		[9]string{"", "02/01/2026", "Journal Entry", "", "V", "", "", "90.00", "90.00"})
	plan := func() api.PlanResponse {
		// The bills file first: the order of the files is not the order of the
		// sides.
		return testPlanParties(t, testPartySnapshot(), journal, bills, invoices)
	}
	resp := plan()
	want := []string{"C", "A", "B", "D", "V"}
	var wantRows, wantTails []string
	for _, name := range want {
		wantRows = append(wantRows, rowPartyOpening+" · "+name)
	}
	if got := testPartyRows(t, resp); !reflect.DeepEqual(got, wantRows) {
		t.Errorf("party rows %v, want %v", got, wantRows)
	}
	ids := map[string]string{"A": testPartyA, "B": testPartyB, "C": testPartyC, "D": testPartyD}
	for _, name := range want[:4] {
		wantTails = append(wantTails, "ar-"+ids[name])
	}
	wantTails = append(wantTails, "ap-"+testPartyV)
	var tails []string
	for _, e := range testHistoryEntries(t, resp) {
		if id, _, _, _ := historyTail(e.entry["memo"].(string)); strings.Contains(id, "-") {
			tails = append(tails, id)
		}
	}
	if !reflect.DeepEqual(tails, wantTails) {
		t.Errorf("party entries %v, want %v", tails, wantTails)
	}
	if again := plan(); !reflect.DeepEqual(again.Writes, resp.Writes) {
		t.Error("two plans of one input have other writes")
	}
}

func TestPartyOpening_PartyNotFound(t *testing.T) {
	journal := testJournal(t, testInvoiceTxn("1", "04/01/2026", "1001", "Nobody", "100.00")...)
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "04/01/2026", "Invoice", "1001", "Nobody", "", "", "100.00"}) // row 6
	resp := testPlanParties(t, testPartySnapshot(), journal, invoices)
	testStatus(t, testKind(t, resp, api.KindOpenInvoices), 6, api.StatusError, fmt.Sprintf(msgNoCustomerF, "Nobody"))
	if entries := testPartyEntries(t, resp); len(entries) != 0 {
		t.Errorf("party entries %v, want none", entries)
	}
	if rows := testPartyRows(t, resp); len(rows) != 0 {
		t.Errorf("party rows %v, want none", rows)
	}
}

// testEarlyInvoices is the A/R Aging Detail of
// TestPartyOpening_EarlyInvoiceIsADocument: two invoices of A dated before
// the history start (rows 6 and 7), then the rows given.
func testEarlyInvoices(t *testing.T, extra ...[8]string) File {
	t.Helper()
	rows := append([][8]string{
		{"", "01/15/2026", "Invoice", "901", "A", "", "", "300.00"}, // row 6
		{"", "02/01/2026", "Invoice", "902", "A", "", "", "50.00"},  // row 7
	}, extra...)
	return testOpenInvoices(t, testOpeningAsOf, rows...)
}

// testEarlyJournal is a period with no line of a party, then the blocks
// given.
func testEarlyJournal(t *testing.T, extra ...[][9]string) File {
	t.Helper()
	blocks := append([][][9]string{
		testMoveBlock("1", "04/01/2026", "Deposit", "QBO case Checking", "QBO case Sales", "10.00"),
	}, extra...)
	return testJournal(t, testBlocks(blocks...)...)
}

// testEarlyDoc is a Books invoice or bill of a row before the history start.
type testEarlyDoc struct {
	date, memo string
	amount     int64
}

// testEarlyDocs checks the documents: their date, memo, and the amount of
// their one line (amountKey: "rate" of an invoice, "amount" of a bill).
func testEarlyDocs(t *testing.T, docs []testAdjustment, amountKey string, want ...testEarlyDoc) {
	t.Helper()
	if len(docs) != len(want) {
		t.Fatalf("%d documents, want %d: %v", len(docs), len(want), docs)
	}
	for i, d := range docs {
		if d.body["date"] != want[i].date || d.body["memo"] != want[i].memo || len(d.lines) != 1 {
			t.Errorf("document %d: %v with %d lines, want date %s, memo %q, one line", i+1, d.body, len(d.lines), want[i].date, want[i].memo)
			continue
		}
		if got := testCents(t, d.lines[0], amountKey); got != want[i].amount {
			t.Errorf("document %d: %s %d, want %d", i+1, amountKey, got, want[i].amount)
		}
	}
}

func TestPartyOpening_EarlyInvoiceIsADocument(t *testing.T) {
	resp := testPlanParties(t, testPartySnapshot(), testEarlyJournal(t), testEarlyInvoices(t))
	clearing := testClearingID(t, resp, api.ClearingInvoicesName)
	if clearing == "" {
		t.Fatal("the plan makes no open invoices clearing account")
	}
	tail := "ar-" + testPartyA
	e, ok := testPartyEntries(t, resp)[tail]
	if !ok || len(e.lines) != 3 {
		t.Fatalf("the entry of A: %v, want 3 lines", e)
	}
	if e.entry["date"] != testPartiesDay || e.entry["memo"] != memoPartyOpening+" · A [QB "+tail+" open]" {
		t.Errorf("the entry of A: %v", e.entry)
	}
	// No party line: 350.00 - 350.00 = 0.
	testPartyLine(t, e.lines[0], clearing, 30000, "", "")
	testPartyLine(t, e.lines[1], clearing, 5000, "", "")
	testPartyLine(t, e.lines[2], testOBE, -35000, "", "")
	testEarlyDocs(t, testInvoices(t, resp), "rate",
		testEarlyDoc{"2026-01-15", "QuickBooks Invoice 901 [QB " + tail + "/1]", 30000},
		testEarlyDoc{"2026-02-01", "QuickBooks Invoice 902 [QB " + tail + "/2]", 5000})
	k := testKind(t, resp, api.KindOpenInvoices)
	for row, detail := range map[int]string{6: "2026-01-15, open 300.00.", 7: "2026-02-01, open 50.00."} {
		testStatus(t, k, row, api.StatusReady, "")
		if got := testRow(t, k, row).Detail; got != detail {
			t.Errorf("row %d: detail %q, want %q", row, got, detail)
		}
	}

	// A payment before the history start: opening 270.00, so the party line
	// is 80.00 credit (270.00 - 350.00).
	resp = testPlanParties(t, testPartySnapshot(), testEarlyJournal(t),
		testEarlyInvoices(t, [8]string{"", "02/20/2026", "Payment", "", "A", "", "", "-80.00"}))
	e, ok = testPartyEntries(t, resp)[tail]
	if !ok || len(e.lines) != 4 {
		t.Fatalf("with the payment, the entry of A: %v, want 4 lines", e)
	}
	testPartyLine(t, e.lines[0], testReceivable, -8000, "customer", testPartyA)
	testPartyLine(t, e.lines[1], clearing, 30000, "", "")
	testPartyLine(t, e.lines[2], clearing, 5000, "", "")
	testPartyLine(t, e.lines[3], testOBE, -27000, "", "")
}

func TestPartyOpening_EarlyBill(t *testing.T) {
	bills := testUnpaidBills(t, testOpeningAsOf,
		[9]string{"", "01/10/2026", "Bill", "B-1", "V", "", "", "120.00", "120.00"}) // row 6
	resp := testPlanParties(t, testPartySnapshot(), testEarlyJournal(t), bills)
	clearing := testClearingID(t, resp, api.ClearingBillsName)
	tail := "ap-" + testPartyV
	e, ok := testPartyEntries(t, resp)[tail]
	if !ok || len(e.lines) != 2 || clearing == "" {
		t.Fatalf("the entry of V: %v, clearing %q", e, clearing)
	}
	if e.entry["memo"] != memoPartyOpening+" · V [QB "+tail+" open]" {
		t.Errorf("the entry of V: %v", e.entry)
	}
	testPartyLine(t, e.lines[0], clearing, -12000, "", "")
	testPartyLine(t, e.lines[1], testOBE, 12000, "", "")
	testEarlyDocs(t, testBills(t, resp), "amount", testEarlyDoc{"2026-01-10", "QuickBooks Bill B-1 [QB " + tail + "/1]", 12000})
	testStatus(t, testKind(t, resp, api.KindUnpaidBills), 6, api.StatusReady, "")
}

func TestPartyOpening_ZeroOpeningWithEarlyInvoice(t *testing.T) {
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "01/15/2026", "Invoice", "901", "A", "", "", "100.00"}, // row 6
		[8]string{"", "02/01/2026", "Payment", "", "A", "", "", "-100.00"})   // row 7
	resp := testPlanParties(t, testPartySnapshot(), testEarlyJournal(t), invoices)
	clearing := testClearingID(t, resp, api.ClearingInvoicesName)
	e, ok := testPartyEntries(t, resp)["ar-"+testPartyA]
	if !ok || len(e.lines) != 2 {
		t.Fatalf("the entry of A: %v, want 2 lines", e)
	}
	testPartyLine(t, e.lines[0], testReceivable, -10000, "customer", testPartyA)
	testPartyLine(t, e.lines[1], clearing, 10000, "", "")
}

func TestPartyOpening_RowInThePeriodKeepsItsBlock(t *testing.T) {
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "04/02/2026", "Invoice", "903", "A", "", "", "60.00"}) // row 6
	resp := testPlanParties(t, testPartySnapshot(), testEarlyJournal(t), invoices)
	testStatus(t, testKind(t, resp, api.KindOpenInvoices), 6, api.StatusError, fmt.Sprintf(msgStockNoBlockF, "Invoice 903", "2026-04-02"))
}

func TestPartyOpening_ErrorSpreads(t *testing.T) {
	var planned *run
	testProbe(t, func(r *run) { planned = r })
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "01/15/2026", "Invoice", "901", "A", "", "", "300.00"}, // row 6
		[8]string{"", "02/01/2026", "Invoice", "902", "A", "", "", "abc"})    // row 7
	resp := testPlanParties(t, testPartySnapshot(), testEarlyJournal(t), invoices)
	partyRow := rowPartyOpening + " · A"
	entryError := "Row 7 of the A/R Aging Detail file has an error."
	testWantRow(t, resp, partyRow, api.StatusError, entryError)
	k := testKind(t, resp, api.KindOpenInvoices)
	testStatus(t, k, 7, api.StatusError, msgOpenAmount)
	testStatus(t, k, 6, api.StatusError, fmt.Sprintf(msgStockBlockF, partyRow, entryError))
	if got := len(testInvoices(t, resp)); got != 0 {
		t.Errorf("%d invoices, want none", got)
	}
	rows := planned.openRows[api.KindOpenInvoices]
	if len(rows) != 2 || rows[1].tail != "ar-"+testPartyA+"/2" {
		t.Errorf("the rows %v: want the tail of row 7 ar-%s/2", rows, testPartyA)
	}
	// The party entry is an Error too, so no clearing amount is one-sided.
	if got := testHasNote(resp, fmt.Sprintf(noteClearingBalanceF, api.KindOpenInvoicesName, api.ClearingInvoicesName)); got != 0 {
		t.Errorf("%d notes of the open invoices clearing balance, want 0", got)
	}
}

func TestPartyOpening_EarlyDocsLineBound(t *testing.T) {
	invoices := func(n int) File {
		rows := make([][8]string, n)
		for i := range rows {
			rows[i] = [8]string{"", "01/15/2026", "Invoice", fmt.Sprint(901 + i), "A", "", "", "1.00"}
		}
		return testOpenInvoices(t, testOpeningAsOf, rows...)
	}
	partyRow := rowPartyOpening + " · A"
	// 999 clearing lines and the Opening Balance Equity line: 1,000 lines.
	resp := testPlanParties(t, testPartySnapshot(), testEarlyJournal(t), invoices(999))
	if e, ok := testPartyEntries(t, resp)["ar-"+testPartyA]; !ok || len(e.lines) != 1000 {
		t.Fatalf("999 invoices: the entry of A has %d lines (found %v), want 1000", len(e.lines), ok)
	}
	testWantRow(t, resp, partyRow, api.StatusReady, "")

	// One more is above the bound of spec 4.3.
	resp = testPlanParties(t, testPartySnapshot(), testEarlyJournal(t), invoices(1000))
	entryError := fmt.Sprintf(msgHistoryLinesF, 1001)
	testWantRow(t, resp, partyRow, api.StatusError, entryError)
	if _, ok := testPartyEntries(t, resp)["ar-"+testPartyA]; ok {
		t.Error("1000 invoices: the entry of A is written")
	}
	k := testKind(t, resp, api.KindOpenInvoices)
	testStatus(t, k, 6, api.StatusError, fmt.Sprintf(msgStockBlockF, partyRow, entryError))
	testStatus(t, k, 1005, api.StatusError, fmt.Sprintf(msgStockBlockF, partyRow, entryError))
	if got := len(testInvoices(t, resp)); got != 0 {
		t.Errorf("1000 invoices: %d invoices written, want none", got)
	}
}

func TestPartyOpening_EarlyInvoiceClearingProblem(t *testing.T) {
	snap := testPartySnapshot()
	snap.Accounts = append(snap.Accounts, api.SnapshotAccount{
		ID: "snapclear000002", FullName: api.ClearingInvoicesName, Type: "income", DetailType: "other_primary_income", Inactive: true,
	})
	resp := testPlanParties(t, snap, testEarlyJournal(t), testEarlyInvoices(t))
	k := testKind(t, resp, api.KindOpenInvoices)
	testStatus(t, k, 6, api.StatusError, fmt.Sprintf(msgInactiveF, api.ClearingInvoicesName))
	testStatus(t, k, 7, api.StatusError, fmt.Sprintf(msgInactiveF, api.ClearingInvoicesName))
	testWantRow(t, resp, rowPartyOpening+" · A", api.StatusError, "Row 6 of the A/R Aging Detail file has an error.")
	if got := len(testInvoices(t, resp)); got != 0 {
		t.Errorf("%d invoices written, want none", got)
	}
}

func TestPartyOpening_EarlyRowWithNoEntryIsAnError(t *testing.T) {
	// A row before the history start with no party entry while every
	// transaction of the period is read: no path of the plan reaches it.
	o := &openRow{side: openInvoicesSide, row: Row{Number: 6}, document: true}
	(&historyOpen{}).matchEarly(&run{}, o)
	if o.status != api.StatusError || o.reason != msgNoPartyEntry {
		t.Errorf("the row: %q %q, want the Error %q", o.status, o.reason, msgNoPartyEntry)
	}
}

func TestPartyOpening_EarlyInvoiceProductProblem(t *testing.T) {
	snap := testPartySnapshot()
	snap.Products = []api.SnapshotProduct{{ID: "snapopenprod001", Name: api.OpenBalanceProductName, Type: typeService, Inactive: true}}
	resp := testPlanParties(t, snap, testEarlyJournal(t), testEarlyInvoices(t))
	testStatus(t, testKind(t, resp, api.KindOpenInvoices), 6, api.StatusError, fmt.Sprintf(msgInactiveF, api.OpenBalanceProductName))
	testWantRow(t, resp, rowPartyOpening+" · A", api.StatusError, "Row 6 of the A/R Aging Detail file has an error.")
}

func TestPartyOpening_EarlyRowWithoutEntry(t *testing.T) {
	journal := testEarlyJournal(t, testMoveBlock("3", "06/01/2026", "Deposit", "QBO case Checking", "QBO case Nowhere", "10.00"))
	resp := testPlanParties(t, testPartySnapshot(), journal, testEarlyInvoices(t))
	k := testKind(t, resp, api.KindOpenInvoices)
	testStatus(t, k, 6, api.StatusError, msgHistoryUnread)
	testStatus(t, k, 7, api.StatusError, msgHistoryUnread)
	if got := len(testInvoices(t, resp)); got != 0 {
		t.Errorf("%d invoices, want none", got)
	}
}

func TestPartyOpening_EarlyDocsInIncomeEntry(t *testing.T) {
	const start, fy1 = "2026-03-01", "2026-01-01"
	journal := testJournal(t, testMoveBlock("1", "03/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "300.00")...)
	// Each case gives Accounts receivable at the sum of its A/R Aging Detail
	// (spec 5.4.2): 350.00 for the two rows, and with an extra row its Open
	// balance when that is an amount.
	balances := func(sales, receivable string) File {
		return testBalancesFile(t, testOpeningAsOf,
			[3]string{"QBO case Checking", "300.00", ""},     // row 6
			[3]string{"QBO case Sales", "", sales},           // row 7
			[3]string{"QBO case Receivable", receivable, ""}, // row 8
			[3]string{"QBO case Payable", "", "120.00"},      // row 9
		)
	}
	invoices := func(extra ...[8]string) File {
		rows := append([][8]string{
			{"", "12/15/2025", "Invoice", "901", "A", "", "", "300.00"}, // row 6: before FY1
			{"", "02/01/2026", "Invoice", "902", "A", "", "", "50.00"},  // row 7
		}, extra...)
		return testOpenInvoices(t, testOpeningAsOf, rows...)
	}
	bills := testUnpaidBills(t, testOpeningAsOf,
		[9]string{"", "11/01/2025", "Bill", "B-1", "V", "", "", "120.00", "120.00"}) // row 6: before FY1
	plan := func(start string, month int, income bool, snap api.Snapshot, sales, receivable string, extra ...[8]string) api.PlanResponse {
		t.Helper()
		return testPlanFiscal(t, start, month, income, snap, journal, balances(sales, receivable), invoices(extra...), bills)
	}
	// planAfter plans with the switch on, on the Books of the plan first, with
	// ids of its own.
	planAfter := func(first api.PlanResponse, receivable string, extra ...[8]string) api.PlanResponse {
		t.Helper()
		n := 0
		newID := func() string {
			n++
			return fmt.Sprintf("nx%013d", n)
		}
		snap := testEarlySnapshotAfter(t, testPartySnapshot(), first)
		return testPlanFiscalIDs(t, newID, start, 1, true, snap, journal, balances("900.00", receivable), invoices(extra...), bills)
	}
	detail := "1 invoices and bills dated before " + fy1 + ", the first day of the fiscal year."
	clearingNames := []string{api.ClearingInvoicesName, api.ClearingBillsName}
	rowZero := func(resp api.PlanResponse, name string) (api.PlanRow, bool) {
		for _, row := range testKind(t, resp, api.KindBalances).Rows {
			if row.Row == 0 && row.Name == name {
				return row, true
			}
		}
		return api.PlanRow{}, false
	}
	wantRowsZero := func(label string, resp api.PlanResponse, status, reason string) {
		t.Helper()
		for _, name := range clearingNames {
			row, ok := rowZero(resp, name)
			if !ok || row.Status != status || row.Reason != reason || row.Detail != detail {
				t.Errorf("%s: the row 0 of %s: %+v (found %v), want %q %q with the detail %q", label, name, row, ok, status, reason, detail)
			}
		}
	}

	resp := plan(start, 1, true, testPartySnapshot(), "900.00", "350.00")
	resp0 := resp
	invClear, billClear := testClearingID(t, resp, api.ClearingInvoicesName), testClearingID(t, resp, api.ClearingBillsName)
	if invClear == "" || billClear == "" {
		t.Fatalf("clearing accounts %q %q", invClear, billClear)
	}
	e := testOneEntry(t, resp, api.KindIncomeExpenses)
	if e.entry["date"] != "2026-02-28" {
		t.Errorf("income and expenses entry %v, want one of 2026-02-28", e.entry)
	}
	// testIncomeNets checks that the entry balances.
	if got, want := testIncomeNets(t, resp), map[string]int64{"snapsales000001": -60000, invClear: -30000, billClear: 12000, testOBE: 78000}; !reflect.DeepEqual(got, want) {
		t.Errorf("income lines %v, want %v", got, want)
	}
	wantRowsZero("the switch on", resp, api.StatusReady, "")
	entries := testPartyEntries(t, resp)
	a, v := entries["ar-"+testPartyA], entries["ap-"+testPartyV]
	if len(a.lines) != 3 || len(v.lines) != 2 {
		t.Fatalf("party entries: A %v, V %v", a.lines, v.lines)
	}
	testPartyLine(t, a.lines[0], invClear, 30000, "", "")
	testPartyLine(t, a.lines[1], invClear, 5000, "", "")
	testPartyLine(t, v.lines[0], billClear, -12000, "", "")
	for _, note := range resp.Notes {
		if strings.Contains(note, "fiscal year") || strings.Contains(note, fy1) {
			t.Errorf("a note names the fiscal year: %q", note)
		}
	}
	// The open invoices clearing account holds 0 in the fiscal year.
	var sum int64
	entriesFrom := append(testHistoryEntries(t, resp), e)
	for _, entry := range entriesFrom {
		if entry.entry["date"].(string) < fy1 {
			continue
		}
		for _, line := range entry.lines {
			if line["account"] == invClear {
				sum += testNet(t, line)
			}
		}
	}
	for _, inv := range testInvoices(t, resp) {
		if inv.body["date"].(string) >= fy1 {
			for _, line := range inv.lines {
				sum -= testCents(t, line, "rate")
			}
		}
	}
	if sum != 0 {
		t.Errorf("the open invoices clearing account from %s: %d, want 0", fy1, sum)
	}

	// (1) No income or expense amount: the entry still is written.
	resp = plan(start, 1, true, testPartySnapshot(), "300.00", "350.00")
	if got, want := testIncomeNets(t, resp), map[string]int64{invClear: -30000, billClear: 12000, testOBE: 18000}; !reflect.DeepEqual(got, want) {
		t.Errorf("(1) income lines %v, want %v", got, want)
	}
	if !resp.HasIncomeExpenses {
		t.Error("(1) HasIncomeExpenses false, want true")
	}

	// (2) The switch off.
	resp = plan(start, 1, false, testPartySnapshot(), "900.00", "350.00")
	if n := testGroupsOf(resp, api.KindIncomeExpenses); n != 0 {
		t.Errorf("(2) %d groups of the kind income-expenses, want 0", n)
	}
	wantRowsZero("(2) the switch off", resp, api.StatusSkipped, reasonNotBrought)

	// (3) The entry is in Books.
	snap := testPartySnapshot()
	snap.IncomeExpensesEntry = true
	snap.IncomeExpensesID, snap.IncomeExpensesStatus = "snapincome00001", "posted"
	resp = plan(start, 1, true, snap, "900.00", "350.00")
	if n := testGroupsOf(resp, api.KindIncomeExpenses); n != 0 {
		t.Errorf("(3) %d groups of the kind income-expenses, want 0", n)
	}
	wantRowsZero("(3) an entry in Books", resp, api.StatusSkipped, reasonIncomeExists)

	// (4) Cases a and c.
	for _, c := range []struct {
		start string
		month int
	}{{"2026-01-01", 1}, {start, 7}} {
		resp = plan(c.start, c.month, true, testPartySnapshot(), "900.00", "350.00")
		if n := testGroupsOf(resp, api.KindIncomeExpenses); n != 0 {
			t.Errorf("(4) %s, month %d: %d groups of the kind income-expenses, want 0", c.start, c.month, n)
		}
		for _, name := range clearingNames {
			if row, ok := rowZero(resp, name); ok {
				t.Errorf("(4) %s, month %d: a row 0 of %s: %+v", c.start, c.month, name, row)
			}
		}
		clearing := map[string]bool{testClearingID(t, resp, api.ClearingInvoicesName): true, testClearingID(t, resp, api.ClearingBillsName): true}
		for _, g := range resp.Writes {
			for _, w := range g.Writes {
				if g.Kind != api.KindHistory && w.Collection == "books_journal_lines" && clearing[testBody(t, w)["account"].(string)] {
					t.Errorf("(4) %s, month %d: a clearing line in a group of %s", c.start, c.month, g.Kind)
				}
			}
		}
	}

	// (5) A third invoice of A whose Open balance is not an amount: A's entry
	// and its rows are Errors, row 6 (before FY1) too, so neither the opening
	// balance entry nor the income and expenses entry is written: written now,
	// the opening entry's Retained earnings line would hold row 6's income,
	// and the income entry would never get its clearing line, once the user
	// corrects the file.
	bad := [8]string{"", "01/20/2026", "Invoice", "903", "A", "", "", "abc"}
	// The cell abc counts 0 in the report's sum.
	first := plan(start, 1, true, testPartySnapshot(), "900.00", "350.00", bad)
	if n := testGroupsOf(first, api.KindIncomeExpenses); n != 0 {
		t.Errorf("(5) %d groups of the kind income-expenses, want 0", n)
	}
	testNoOpeningEntry(t, first)
	// The rows whose amounts belong to the income and expenses entry, the
	// Sales row and the clearing rows of rule 8, keep the text of ruling 61;
	// the other rows show the hold of the opening balance entry.
	held, openingHeld := fmt.Sprintf(msgEarlyDocsHeldF, fy1), fmt.Sprintf(msgEarlyDocsOpeningHeldF, fy1)
	wantHeld := func(label string, resp api.PlanResponse) {
		t.Helper()
		k := testKind(t, resp, api.KindBalances)
		for _, row := range k.Rows {
			want := openingHeld
			if row.Row == 0 || row.Row == 7 {
				want = held
			}
			if row.Status != api.StatusError || row.Reason != want {
				t.Errorf("%s: balances row %d (%s): %q %q, want the Error %q", label, row.Row, row.Name, row.Status, row.Reason, want)
			}
		}
		if row := testRowZero(t, k, api.ClearingBillsName); row.Detail != detail {
			t.Errorf("%s: the row 0 of %s: detail %q, want %q", label, api.ClearingBillsName, row.Detail, detail)
		}
	}
	wantHeld("(5)", first)
	// Row 6, the invoice before FY1, is an Error: no clearing row of it.
	if row, ok := rowZero(first, api.ClearingInvoicesName); ok {
		t.Errorf("(5) a row 0 of %s: %+v", api.ClearingInvoicesName, row)
	}
	// With the switch off the income entry is not part of the run: every row
	// shows the hold of the opening balance entry.
	heldOff := plan(start, 1, false, testPartySnapshot(), "900.00", "350.00", bad)
	testEveryRow(t, testKind(t, heldOff, api.KindBalances), api.StatusError, openingHeld)
	if _, ok := testPartyEntries(t, first)["ar-"+testPartyA]; ok {
		t.Error("(5) the entry of A is written")
	}
	if _, ok := testPartyEntries(t, first)["ap-"+testPartyV]; !ok {
		t.Error("(5) the entry of V is not written")
	}
	k := testKind(t, first, api.KindOpenInvoices)
	for _, row := range []int{6, 7, 8} {
		if got := testRow(t, k, row).Status; got != api.StatusError {
			t.Errorf("(5) row %d: %q, want an Error", row, got)
		}
	}
	// The second run, with the row corrected: the first run wrote no opening
	// balance entry, so A's entry, its invoices, the opening balance entry
	// and the income and expenses entry come in. The bill and V's entry are
	// Skipped `already exists`.
	fixed := bad
	fixed[7] = "40.00"
	second := planAfter(first, "390.00", fixed)
	if _, ok := testPartyEntries(t, second)["ar-"+testPartyA]; !ok {
		t.Error("(5) the second run: the entry of A is not written")
	}
	testWantRow(t, second, rowPartyOpening+" · V", api.StatusSkipped, reasonExists)
	k = testKind(t, second, api.KindOpenInvoices)
	for _, row := range []int{6, 7, 8} {
		testStatus(t, k, row, api.StatusReady, "")
	}
	// The opening balance entry has no line: Checking opens at 0, and the
	// party entries hold Accounts receivable and payable.
	if k := testKind(t, second, api.KindBalances); k.Errors != 0 {
		t.Errorf("(5) the second run: %d Error rows of the Trial Balance", k.Errors)
	}
	// The first run made the unpaid bills clearing account, the second the
	// open invoices one.
	secondInv, firstBill := testClearingID(t, second, api.ClearingInvoicesName), testClearingID(t, first, api.ClearingBillsName)
	if got, want := testIncomeNets(t, second), map[string]int64{"snapsales000001": -60000, secondInv: -30000, firstBill: 12000, testOBE: 78000}; !reflect.DeepEqual(got, want) {
		t.Errorf("(5) the second run: income lines %v, want %v", got, want)
	}
	wantRowsZero("(5) the second run", second, api.StatusReady, "")
	testStatus(t, testKind(t, second, api.KindUnpaidBills), 6, api.StatusSkipped, reasonExists)

	// (6) The run after a run that wrote the entry writes nothing again.
	again := planAfter(resp0, "350.00")
	if again.ReadyTotal != 0 || len(again.Writes) != 0 {
		t.Errorf("(6) ReadyTotal %d, %d write groups; want 0 and none: %+v", again.ReadyTotal, len(again.Writes), again.Writes)
	}
	wantRowsZero("(6) the run after", again, api.StatusSkipped, reasonIncomeExists)

	// (7) The switch off, then on: the documents of the first run are Skipped
	// `already exists` and still count in the lines of the entry.
	off := plan(start, 1, false, testPartySnapshot(), "900.00", "350.00")
	invClear, billClear = testClearingID(t, off, api.ClearingInvoicesName), testClearingID(t, off, api.ClearingBillsName)
	on := planAfter(off, "350.00")
	if got, want := testIncomeNets(t, on), map[string]int64{"snapsales000001": -60000, invClear: -30000, billClear: 12000, testOBE: 78000}; !reflect.DeepEqual(got, want) {
		t.Errorf("(7) income lines %v, want %v", got, want)
	}
	wantRowsZero("(7) the switch on", on, api.StatusReady, "")
	testStatus(t, testKind(t, on, api.KindOpenInvoices), 6, api.StatusSkipped, reasonExists)
	testStatus(t, testKind(t, on, api.KindUnpaidBills), 6, api.StatusSkipped, reasonExists)

	// (8) An invoice row that is an Error and is no row before the history
	// start yet: once the user corrects it, it is one. Its party is not found
	// and it is dated before FY1, or its date is not read: both entries are
	// held.
	for _, c := range []struct {
		label      string
		row        [8]string
		reason     string
		receivable string
	}{
		{"party not found", [8]string{"", "12/20/2025", "Invoice", "904", "Nobody", "", "", "10.00"}, fmt.Sprintf(msgNoCustomerF, "Nobody"), "360.00"},
		{"date not read", [8]string{"", "13/45/2025", "Invoice", "905", "A", "", "", "10.00"}, fmt.Sprintf(msgStockDateF, "13/45/2025", "M/D/YYYY"), "360.00"},
	} {
		resp = plan(start, 1, true, testPartySnapshot(), "900.00", c.receivable, c.row)
		testStatus(t, testKind(t, resp, api.KindOpenInvoices), 8, api.StatusError, c.reason)
		if n := testGroupsOf(resp, api.KindIncomeExpenses); n != 0 {
			t.Errorf("(8) %s: %d groups of the kind income-expenses, want 0", c.label, n)
		}
		testNoOpeningEntry(t, resp)
		wantHeld("(8) "+c.label, resp)
		if _, ok := rowZero(resp, api.ClearingInvoicesName); !ok {
			t.Errorf("(8) %s: no row 0 of %s", c.label, api.ClearingInvoicesName)
		}
	}
}

// testEarlySnapshotAfter is base with the Books that the plan first makes:
// its accounts and products, each history entry, party line, invoice and bill
// posted, its opening balance entry and its income and expenses entry posted.
func testEarlySnapshotAfter(t *testing.T, base api.Snapshot, first api.PlanResponse) api.Snapshot {
	t.Helper()
	snap := base
	made := testSnapshotFrom(t, first)
	snap.Accounts = append(slices.Clone(snap.Accounts), made.Accounts...)
	snap.Products = append(slices.Clone(snap.Products), made.Products...)
	lists := map[string]*[]api.HistoryEntryRef{
		"books_journal_entries": &snap.HistoryEntries,
		"books_invoices":        &snap.HistoryInvoices,
		"books_bills":           &snap.HistoryBills,
	}
	for _, g := range first.Writes {
		for _, w := range g.Writes {
			if w.Op != api.OpCreate {
				continue
			}
			b := testBody(t, w)
			memo, _ := b["memo"].(string)
			switch {
			case g.Kind == "balances" && w.Collection == "books_journal_entries":
				date, _ := b["date"].(string)
				snap.OpeningBalanceID, snap.OpeningBalanceStatus, snap.OpeningBalanceMemo, snap.OpeningBalanceDate = w.ID, "posted", memo, date
			case g.Kind == api.KindIncomeExpenses && w.Collection == "books_journal_entries":
				snap.IncomeExpensesID, snap.IncomeExpensesStatus, snap.IncomeExpensesEntry = w.ID, "posted", true
			case g.Kind == "balances" || g.Kind == api.KindIncomeExpenses:
			case w.Collection == "books_journal_lines":
				if line, party := testStoredPartyLine(t, w); party {
					snap.HistoryLines = append(snap.HistoryLines, line)
				}
			default:
				if list, ok := lists[w.Collection]; ok {
					*list = append(*list, api.HistoryEntryRef{ID: w.ID, Number: fmt.Sprintf("N-%d", len(*list)+1), Memo: memo, Status: "posted"})
				}
			}
		}
	}
	snap.OpeningBalanceLines = testOpeningLinesOf(t, first)
	return snap
}

func TestPartyOpening_EarlyDocsSecondRun(t *testing.T) {
	files := []File{testEarlyJournal(t), testEarlyInvoices(t)}
	first := testPlanParties(t, testPartySnapshot(), files...)
	if len(testInvoices(t, first)) != 2 {
		t.Fatal("the first plan writes no two invoices")
	}
	resp := testPlanParties(t, testEarlySnapshotAfter(t, testPartySnapshot(), first), files...)
	testWantRow(t, resp, rowPartyOpening+" · A", api.StatusSkipped, reasonExists)
	k := testKind(t, resp, api.KindOpenInvoices)
	testStatus(t, k, 6, api.StatusSkipped, reasonExists)
	testStatus(t, k, 7, api.StatusSkipped, reasonExists)
	if resp.ReadyTotal != 0 || len(resp.Writes) != 0 {
		t.Errorf("ReadyTotal %d, %d write groups; want 0 and none: %+v", resp.ReadyTotal, len(resp.Writes), resp.Writes)
	}
}

func TestPartyOpening_NoFile(t *testing.T) {
	notes := func(resp api.PlanResponse) [2]int {
		return [2]int{testHasNote(resp, noteNoOpenInvoices), testHasNote(resp, noteNoUnpaidBills)}
	}
	journal := testJournal(t, testTxn("1", "04/01/2026", "Journal Entry", "", "A",
		[3]string{"QBO case Receivable", "100.00", ""}, [3]string{"QBO case Checking", "", "100.00"})...)
	balances := testBalancesFile(t, testOpeningAsOf, [3]string{"QBO case Receivable", "300.00", ""})
	resp := testPlanParties(t, testPartySnapshot(), journal, balances)
	if entries := testPartyEntries(t, resp); len(entries) != 0 {
		t.Errorf("party entries %v, want none", entries)
	}
	if got := notes(resp); got != [2]int{1, 0} {
		t.Errorf("notes %v, want the A/R one", got)
	}
	if got := testOpeningNetsOn(t, resp, testPartiesDay)[testReceivable]; got != 20000 {
		t.Errorf("the opening line of Accounts receivable %d, want 20000", got)
	}

	bill := testJournal(t, testTxn("1", "04/01/2026", "Bill", "", "V",
		[3]string{"QBO case Van:Fuel", "100.00", ""}, [3]string{"QBO case Payable", "", "100.00"})...)
	resp = testPlanParties(t, testPartySnapshot(), bill)
	if entries := testPartyEntries(t, resp); len(entries) != 0 {
		t.Errorf("bills: party entries %v, want none", entries)
	}
	if got := notes(resp); got != [2]int{0, 1} {
		t.Errorf("bills: notes %v, want the A/P one", got)
	}

	deposit := testJournal(t, testMoveBlock("1", "04/01/2026", "Deposit", "QBO case Checking", "QBO case Sales", "100.00")...)
	resp = testPlanParties(t, testPartySnapshot(), deposit, balances)
	if got := notes(resp); got != [2]int{1, 0} {
		t.Errorf("a Trial Balance row of A/R: notes %v, want the A/R one", got)
	}
	resp = testPlanParties(t, testPartySnapshot(), deposit)
	if got := notes(resp); got != [2]int{0, 0} {
		t.Errorf("no line and no row: notes %v, want none", got)
	}
}

// testOwnOpeningSnapshot is testPartySnapshot with the import's own posted
// opening balance entry, dated day.
func testOwnOpeningSnapshot(day string) api.Snapshot {
	snap := testPartySnapshot()
	snap.OpeningBalanceID, snap.OpeningBalanceStatus, snap.OpeningBalanceMemo, snap.OpeningBalanceDate = "snapopening0001", "posted", memoOpening, day
	return snap
}

// testDerivedDetail is the detail of a balance sheet row of the Trial
// Balance: its amount, the period's, and the opening balance, in cents.
func testDerivedDetail(amount, period int64) string {
	return fmt.Sprintf(detailDerivedF, amountText(amount), amountText(period), amountText(amount-period))
}

func TestPartyOpening_OpeningEntryIsLess(t *testing.T) {
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "02/01/2026", "Journal Entry", "", "A", "", "", "70.00"}, // row 6
		[8]string{"", "02/01/2026", "Journal Entry", "", "B", "", "", "30.00"}, // row 7
	)
	balances := testBalancesFile(t, testOpeningAsOf, [3]string{"QBO case Receivable", "100.00", ""}) // row 6
	resp := testPlanParties(t, testPartySnapshot(), testEarlyJournal(t), invoices, balances)
	if n := len(testPartyEntries(t, resp)); n != 2 {
		t.Fatalf("%d party entries, want those of A and B", n)
	}
	if line, ok := testOpeningNetsOn(t, resp, testPartiesDay)[testReceivable]; ok {
		t.Errorf("the opening balance entry has an Accounts receivable line of %d, want none", line)
	}
	row := testRow(t, testKind(t, resp, api.KindBalances), 6)
	if want := testDerivedDetail(10000, 0); row.Detail != want || row.Status != api.StatusSkipped {
		t.Errorf("the row of Accounts receivable: %+v, want Skipped with the detail %q", row, want)
	}

	// A period line of 50.00 credit with no party: the account opens at
	// 150.00, and the parties hold 100.00 of it.
	journal := testEarlyJournal(t, testTxn("2", "05/01/2026", "Journal Entry", "", "",
		[3]string{"QBO case Checking", "50.00", ""}, [3]string{"QBO case Receivable", "", "50.00"}))
	resp = testPlanParties(t, testPartySnapshot(), journal, invoices, balances)
	if got := testOpeningNetsOn(t, resp, testPartiesDay)[testReceivable]; got != 5000 {
		t.Errorf("with a period line: the Accounts receivable line %d, want 5000", got)
	}
	row = testRow(t, testKind(t, resp, api.KindBalances), 6)
	if want := testDerivedDetail(10000, -5000); row.Detail != want {
		t.Errorf("with a period line: the detail %q, want %q", row.Detail, want)
	}

	// A vendor: the Accounts payable line is less its 90.00 credit.
	bills := testUnpaidBills(t, testOpeningAsOf,
		[9]string{"", "02/01/2026", "Journal Entry", "", "V", "", "", "90.00", "90.00"}) // row 6
	balances = testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Receivable", "100.00", ""}, [3]string{"QBO case Payable", "", "90.00"})
	resp = testPlanParties(t, testPartySnapshot(), testEarlyJournal(t), invoices, bills, balances)
	nets := testOpeningNetsOn(t, resp, testPartiesDay)
	for _, account := range []string{testReceivable, testPayable} {
		if line, ok := nets[account]; ok {
			t.Errorf("with a vendor: a line of %d on %s, want none", line, account)
		}
	}
}

func TestPartyOpening_OpeningLessWithEarlyInvoice(t *testing.T) {
	var planned *run
	testProbe(t, func(r *run) { planned = r })
	balances := testBalancesFile(t, testOpeningAsOf, [3]string{"QBO case Receivable", "350.00", ""})
	resp := testPlanParties(t, testPartySnapshot(), testEarlyJournal(t), testEarlyInvoices(t), balances)
	if e := testPartyEntries(t, resp)["ar-"+testPartyA]; len(e.lines) != 3 {
		t.Fatalf("the entry of A: %v, want two clearing lines and the equity line", e.lines)
	}
	if got := planned.openingLess[testReceivable]; got != 35000 {
		t.Errorf("openingLess of Accounts receivable %d, want 35000", got)
	}
	if line, ok := testOpeningNetsOn(t, resp, testPartiesDay)[testReceivable]; ok {
		t.Errorf("the opening balance entry has an Accounts receivable line of %d, want none", line)
	}
}

func TestPartyOpening_OpeningLessByAccount(t *testing.T) {
	// Two Accounts receivable accounts. The party line of A lands on AR Other,
	// the first Trial Balance row of the type; Books posts the early invoice
	// to AR Main, the first in chart order (number 1100 before 1200).
	const arMain, arOther = "snaparmain00001", "snaparother0001"
	snap := testPartySnapshot()
	var accounts []api.SnapshotAccount
	for _, a := range snap.Accounts {
		if a.Type != "accounts_receivable" {
			accounts = append(accounts, a)
		}
	}
	snap.Accounts = append(accounts,
		api.SnapshotAccount{ID: arOther, Number: "1200", FullName: "AR Other", Type: "accounts_receivable", DetailType: "accounts_receivable"},
		api.SnapshotAccount{ID: arMain, Number: "1100", FullName: "AR Main", Type: "accounts_receivable", DetailType: "accounts_receivable"})
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "01/15/2026", "Invoice", "901", "A", "", "", "300.00"},   // row 6
		[8]string{"", "02/01/2026", "Journal Entry", "", "A", "", "", "70.00"}) // row 7
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"AR Other", "70.00", ""}, [3]string{"AR Main", "300.00", ""})
	var planned *run
	testProbe(t, func(r *run) { planned = r })
	resp := testPlanParties(t, snap, testEarlyJournal(t), invoices, balances)
	e, ok := testPartyEntries(t, resp)["ar-"+testPartyA]
	if !ok || len(e.lines) != 3 {
		t.Fatalf("the entry of A: %v, want the party line, a clearing line and the equity line", e)
	}
	testPartyLine(t, e.lines[0], arOther, 7000, "customer", testPartyA)
	if len(testInvoices(t, resp)) != 1 {
		t.Fatalf("invoices %v, want the early invoice", testInvoices(t, resp))
	}
	for account, want := range map[string]int64{arOther: 7000, arMain: 30000} {
		if got := planned.openingLess[account]; got != want {
			t.Errorf("openingLess of %s %d, want %d", account, got, want)
		}
	}
	nets := testOpeningNetsOn(t, resp, testPartiesDay)
	for _, account := range []string{arOther, arMain} {
		if line, ok := nets[account]; ok {
			t.Errorf("the opening balance entry has a line of %d on %s, want none", line, account)
		}
	}
}

func TestPartyOpening_ErrorEntryIsNotLess(t *testing.T) {
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "02/01/2026", "Journal Entry", "", "A", "", "", "60.00"}) // row 6
	journal := testEarlyJournal(t, testPaymentTxn("2", "05/01/2026", "", "A", "40.00"))
	balances := testBalancesFile(t, testOpeningAsOf, [3]string{"QBO case Receivable", "60.00", ""})
	tail := "ar-" + testPartyA
	partyRow := rowPartyOpening + " · A"
	// A draft of the party entry with the flag open, which the plan's entry
	// does not have.
	snap := testPartySnapshot()
	snap.HistoryEntries = []api.HistoryEntryRef{{ID: "snappartydraft1", Memo: memoPartyOpening + " · A [QB " + tail + " open]", Status: "draft"}}
	first := testPlanParties(t, snap, journal, invoices, balances)
	testWantRow(t, first, partyRow, api.StatusError, msgDeleteDraft)
	// Ruling 59, not rule C: while the party entry is this Error, the payment
	// is held with the settle-target Error, so it settles no wrong line.
	testWantRow(t, first, "Payment · A", api.StatusError, fmt.Sprintf(msgSettleTargetF, partyRow))
	if got := testOpeningNetsOn(t, first, testPartiesDay)[testReceivable]; got != 10000 {
		t.Errorf("the Accounts receivable line %d, want 10000", got)
	}

	// The user deleted the draft; Books holds the opening balance entry of the
	// first run, not the payment that it held. Rule C: the payment comes in,
	// unsettled, and it is the one history entry written.
	second := testPlanParties(t, testEarlySnapshotAfter(t, testPartySnapshot(), first), journal, invoices, balances)
	testWantRow(t, second, partyRow, api.StatusError, msgPartyAfterOpening)
	testWantRow(t, second, "Payment · A", api.StatusReady, "")
	entries := testEntriesByID(t, second)
	if len(entries) != 1 || len(entries["2"].lines) != 2 {
		t.Fatalf("history entries %v, want only the payment of A", entries)
	}
	for _, line := range entries["2"].lines {
		if line["settles"] != nil {
			t.Errorf("the payment's line %v settles, want no settles", line)
		}
	}
}

func TestPartyOpening_AfterOpeningEntry(t *testing.T) {
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "01/15/2026", "Invoice", "901", "A", "", "", "300.00"}) // row 6
	journal := testEarlyJournal(t, testPaymentTxn("2", "05/01/2026", "", "A", "100.00"))
	partyRow := rowPartyOpening + " · A"
	tail := "ar-" + testPartyA

	resp := testPlanParties(t, testOwnOpeningSnapshot(testPartiesDay), journal, invoices)
	testWantRow(t, resp, partyRow, api.StatusError, msgPartyAfterOpening)
	testStatus(t, testKind(t, resp, api.KindOpenInvoices), 6, api.StatusError, fmt.Sprintf(msgStockBlockF, partyRow, msgPartyAfterOpening))
	if got := len(testInvoices(t, resp)); got != 0 {
		t.Errorf("%d invoices, want none", got)
	}
	testWantRow(t, resp, "Payment · A", api.StatusReady, "")
	payment, ok := testEntriesByID(t, resp)["2"]
	if !ok || len(payment.lines) != 2 {
		t.Fatalf("the payment of A: %v", payment)
	}
	for _, line := range payment.lines {
		if line["settles"] != nil {
			t.Errorf("the payment's line %v settles, want no settles", line)
		}
	}

	// Books holds the party entry.
	snap := testOwnOpeningSnapshot(testPartiesDay)
	snap.HistoryEntries = []api.HistoryEntryRef{{ID: "snappartyentry1", Number: "N-1", Memo: memoPartyOpening + " · A [QB " + tail + " open]", Status: "posted"}}
	resp = testPlanParties(t, snap, journal, invoices)
	testWantRow(t, resp, partyRow, api.StatusSkipped, reasonExists)

	// An opening entry with the import's memo and another date is not the
	// history's own.
	resp = testPlanParties(t, testOwnOpeningSnapshot("2026-01-31"), journal, invoices)
	testWantRow(t, resp, partyRow, api.StatusError, msgHistoryForeignOpening)
}

func TestPartyOpening_SecondRun(t *testing.T) {
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Receivable", "150.00", ""}, [3]string{"QBO case Checking", "620.00", ""},
		[3]string{"QBO case Loan", "", "500.00"})
	files := []File{testDerivedJournal(t), testDerivedInvoices(t), balances}
	first := testPlanParties(t, testPartySnapshot(), files...)
	if testGroupsOf(first, api.KindBalances) == 0 {
		t.Fatal("the first plan writes no opening balance entry")
	}
	snap := testEarlySnapshotAfter(t, testPartySnapshot(), first)
	if snap.OpeningBalanceID == "" {
		t.Fatal("the snapshot has no opening balance entry")
	}
	if len(snap.OpeningBalanceLines) == 0 {
		t.Fatal("the snapshot has no line of the opening balance entry")
	}
	resp := testPlanParties(t, snap, files...)
	testWantRow(t, resp, rowPartyOpening+" · A", api.StatusSkipped, reasonExists)
	testNoReason(t, resp, msgOpeningLinesDiffer)
	if resp.ReadyTotal != 0 || len(resp.Writes) != 0 {
		t.Errorf("ReadyTotal %d, %d write groups; want 0 and none: %+v", resp.ReadyTotal, len(resp.Writes), resp.Writes)
	}
}

// testNoReason fails when a row of the plan has the reason.
func testNoReason(t *testing.T, resp api.PlanResponse, reason string) {
	t.Helper()
	for _, k := range resp.Kinds {
		for _, row := range k.Rows {
			if row.Reason == reason {
				t.Errorf("%s row %d (%s) has the reason %q", k.Kind, row.Row, row.Name, reason)
			}
		}
	}
}

// The party entries that Books holds bring their part of Accounts receivable:
// the guard takes them off the derived lines before it compares them with the
// lines of the entry in Books (spec 10.2.7).
func TestHistoryOpening_GuardWithPartyEntries(t *testing.T) {
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Receivable", "150.00", ""}, [3]string{"QBO case Checking", "620.00", ""},
		[3]string{"QBO case Loan", "", "500.00"})
	files := []File{testDerivedJournal(t), testDerivedInvoices(t), balances}
	first := testPlanParties(t, testPartySnapshot(), files...)
	if len(testPartyEntries(t, first)) == 0 {
		t.Fatal("the first plan writes no party entry")
	}
	snap := testEarlySnapshotAfter(t, testPartySnapshot(), first)
	held := 0
	for _, ref := range snap.HistoryEntries {
		if strings.HasPrefix(ref.Memo, memoPartyOpening) {
			held++
		}
	}
	if held == 0 || len(snap.OpeningBalanceLines) == 0 {
		t.Fatalf("the snapshot holds %d party entries and %d opening lines; want both", held, len(snap.OpeningBalanceLines))
	}
	resp := testPlanParties(t, snap, files...)
	testNoReason(t, resp, msgOpeningLinesDiffer)
	testNoErrorRows(t, resp)

	// The comparison is of the signed sum: a debit and a credit of 1.00 more
	// on one line leave it the same.
	snap.OpeningBalanceLines = slices.Clone(snap.OpeningBalanceLines)
	snap.OpeningBalanceLines[0].Debit += 100
	snap.OpeningBalanceLines[0].Credit += 100
	resp = testPlanParties(t, snap, files...)
	testNoReason(t, resp, msgOpeningLinesDiffer)

	// One line of the entry in Books is another amount.
	snap.OpeningBalanceLines[0].Debit += 100
	resp = testPlanParties(t, snap, files...)
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, msgOpeningLinesDiffer)
	testNoOpeningEntry(t, resp)
	testWantRow(t, resp, rowPartyOpening+" · A", api.StatusSkipped, reasonExists)
}
