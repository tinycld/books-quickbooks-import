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
	balances := testBalancesFile(t, testOpeningAsOf, [3]string{"AR Other", "150.00", ""})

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
