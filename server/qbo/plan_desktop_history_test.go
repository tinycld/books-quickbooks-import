package qbo

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The readings of a Desktop history (spec 7.1 to 7.4, 7.6, 7.7, 3.3.7): the
// party of a line is the Name of its own row, an account cell has the number
// of its last level, an aging row's party is its Name cell, and an Item
// Receipt is a bill.

// The case files of a Desktop history (tests/fixtures/qbd-cases).
const (
	testDHListsFile = "case-dh-lists.iif"
	testDHJournal   = "case-dh-journal.csv"
	testDHInvoices  = "case-dh-open-invoices.csv"
	testDHBills     = "case-dh-unpaid-bills.csv"
	testDHStart     = "2026-03-01"
)

// The lines of case-dh-lists.iif.
const (
	testDHLineChecking    = 4
	testDHLineCashAdvance = 6
	testDHLineAcme        = 19
	testDHLineAcmeRoof    = 20
	testDHLineBolt        = 22
	testDHLineBob         = 23
	testDHLineVendA       = 26
	testDHLineVendB       = 27
	testDHLineOBE         = 12
	testDHLineOldSales    = 15
	testDHLineGoneCo      = 24
	testDHLineOldVend     = 28
	testDHLineOpenVend    = 29
	testDHLineOldPart     = 31
	testDHLinePoly        = 32
)

// The other case files of a Desktop history: with testDHCase's four, the
// seven of the golden case.
const (
	testDHBalances  = "case-dh-trial-balance.csv"
	testDHInventory = "case-dh-inventory.csv"
	testDHDetail    = "case-dh-valuation-detail.csv"
)

// The rows of the case files: the first row of a Journal transaction, and
// the rows of the two aging reports.
const (
	testDHRowDeposit  = 76
	testDHRowStranger = 35
	testDHRowNoName   = 43
	testDHRowAdvance  = 46
	testDHRowQuote    = 52
	testDHRowRoof     = 3
	testDHRowBob      = 4
	testDHRowAcme     = 7
	testDHRowPayment  = 8
	testDHRowCheck    = 9
	testDHRowBill1    = 3
	testDHRowBill2    = 4
	testDHRowReceipt  = 7
	testDHRowCredit   = 8
	testDHRowEarly    = 11
)

// testDHKeyErrors are the Error rows of the case set, by their row of the
// A/P Aging Detail: the two Bills B-9 of Vend B have no Num of their own, and
// their open balances (part paid) are the A/P amount of neither transaction of
// the key (spec 7.7).
func testDHKeyErrors() map[int]string {
	return map[int]string{
		testDHRowBill1: fmt.Sprintf(msgOpenKeyNoneF, "Bill B-9 · Vend B", "2026-11-10", "Accounts payable", "60.00"),
		testDHRowBill2: fmt.Sprintf(msgOpenKeyNoneF, "Bill B-9 · Vend B", "2026-11-10", "Accounts payable", "70.00"),
	}
}

// testDHKeyError is true for a row of testDHKeyErrors with its Error.
func testDHKeyError(kind string, row api.PlanRow) bool {
	return kind == api.KindUnpaidBills && row.Status == api.StatusError && testDHKeyErrors()[row.Row] == row.Reason
}

// testDHCase is the four case files of a Desktop history.
func testDHCase(t *testing.T) []File {
	t.Helper()
	return []File{
		testDHLists(t),
		testDHReport(t, api.KindHistory, testDHJournal),
		testDHReport(t, api.KindOpenInvoices, testDHInvoices),
		testDHReport(t, api.KindUnpaidBills, testDHBills),
	}
}

func testDHLists(t *testing.T) File {
	t.Helper()
	return testListsFile(testDHListsFile, fileBytes(t, testDesktopCasesDir, testDHListsFile))
}

func testDHReport(t *testing.T, kind, name string) File {
	t.Helper()
	return testFile(t, kind, name, fileBytes(t, testDesktopCasesDir, name), nil)
}

// testPlanDH plans the files with Include history on from testDHStart.
func testPlanDH(t *testing.T, snapshot api.Snapshot, files ...File) api.PlanResponse {
	t.Helper()
	return testPlanHistoryFrom(t, testDHStart, testDesktopDate, snapshot, files...)
}

// testEntriesByTail are the history entries by the id of their memo tail.
func testEntriesByTail(t *testing.T, resp api.PlanResponse) map[string]testEntry {
	t.Helper()
	out := map[string]testEntry{}
	for _, e := range testHistoryEntries(t, resp) {
		id, _, _, ok := historyTail(testText(e.entry["memo"]))
		if !ok {
			t.Fatalf("entry %s has no tail: %v", e.id, e.entry)
		}
		out[id] = e
	}
	return out
}

// testEntryOf is the entry of the tail id, with at least lines lines.
func testEntryOf(t *testing.T, entries map[string]testEntry, id string, lines int) testEntry {
	t.Helper()
	e, ok := entries[id]
	if !ok || len(e.lines) < lines {
		t.Fatalf("entry %s: %+v, want %d lines or more", id, e, lines)
	}
	return e
}

// testDocCreate is the body of the create of the collection for the row.
func testDocCreate(t *testing.T, resp api.PlanResponse, kind, collection string, row int) map[string]any {
	t.Helper()
	for _, w := range testWrites(resp, kind) {
		if w.Op == api.OpCreate && w.Collection == collection && w.Row == row {
			return testBody(t, w)
		}
	}
	t.Fatalf("%s: no create of %s for row %d", kind, collection, row)
	return nil
}

func testText(v any) string {
	s, _ := v.(string)
	return s
}

func TestDesktopHistory_LineParty(t *testing.T) {
	resp := testPlanDH(t, api.Snapshot{}, testDHCase(t)...)
	k := testKind(t, resp, api.KindHistory)
	roof := testWriteID(t, resp, api.KindCustomers, testDHLineAcmeRoof)
	bolt := testWriteID(t, resp, api.KindCustomers, testDHLineBolt)
	entries := testEntriesByTail(t, resp)
	// The case set has no Error row but the two Bills B-9 (testDHKeyErrors):
	// Task 22 builds on it.
	for _, kind := range historyKinds {
		for _, k := range resp.Kinds {
			for _, row := range k.Rows {
				if k.Kind == kind && row.Status == api.StatusError && !testDHKeyError(kind, row) {
					t.Errorf("%s row %d (%s): Error %q", kind, row.Row, row.Name, row.Reason)
				}
			}
		}
	}

	testStatus(t, k, testDHRowDeposit, api.StatusReady, "")
	deposit := testEntryOf(t, entries, "203", 3)
	if got, want := deposit.entry["memo"], "QuickBooks Deposit D-1 · Acme:Roof · Deposit batch [QB 203]"; got != want {
		t.Errorf("Deposit memo %q, want %q", got, want)
	}
	for i, want := range []struct{ customer, memo string }{{"", "Deposit batch"}, {roof, "Roof pay"}, {bolt, "Bolt pay"}} {
		l := deposit.lines[i]
		if testText(l["customer"]) != want.customer || l["memo"] != want.memo {
			t.Errorf("Deposit line %d: customer %v, memo %v; want %q, %q", i+1, l["customer"], l["memo"], want.customer, want.memo)
		}
	}

	testStatus(t, k, testDHRowStranger, api.StatusReady, "")
	if got := testRow(t, k, testDHRowStranger).Detail; !strings.Contains(got, fmt.Sprintf(detailNoCustomerF, "Pat Worker")) {
		t.Errorf("row %d: detail %q", testDHRowStranger, got)
	}
	if l := testEntryOf(t, entries, "204", 1).lines[0]; testText(l["customer"]) != "" {
		t.Errorf("the A/R line of Pat Worker names a customer: %v", l)
	}

	testStatus(t, k, testDHRowNoName, api.StatusReady, "")
	if got := testRow(t, k, testDHRowNoName).Detail; strings.Contains(got, "is not a customer") {
		t.Errorf("row %d: detail %q names a party", testDHRowNoName, got)
	}
	if l := testEntryOf(t, entries, "205", 2).lines[1]; testText(l["customer"]) != "" {
		t.Errorf("the A/R line with a blank Name has a customer: %v", l)
	}

	// Online: the block's Name is the party of every line of the block.
	snap := testBalanceSnapshot()
	snap.Accounts = append(snap.Accounts,
		api.SnapshotAccount{ID: "snapar000000001", FullName: "QBO case Receivable", Type: "accounts_receivable", DetailType: "accounts_receivable"})
	snap.Customers = []api.SnapshotCustomer{
		{ID: "snapcust0000001", DisplayName: "QBO case Marina"},
		{ID: "snapcust0000002", DisplayName: "Dock 4", Parent: "snapcust0000001"},
	}
	online := testPlanHistoryFrom(t, "2026-02-01", testCaseDate, snap, testJournal(t,
		[9]string{"9"},
		[9]string{"", "03/02/2026", "Invoice", "1001", "QBO case Marina:Dock 4", "Pool", "QBO case Receivable", "40.00", ""},
		[9]string{"", "", "", "", "", "Spa", "QBO case Receivable", "35.00", ""},
		[9]string{"", "", "", "", "", "Service", "QBO case Sales", "", "75.00"},
		[9]string{"Total for 9", "", "", "", "", "", "", "75.00", "75.00"},
	))
	block := testEntryOf(t, testEntriesByTail(t, online), "9", 3)
	for i := range 2 {
		if l := block.lines[i]; l["customer"] != "snapcust0000002" {
			t.Errorf("Online A/R line %d: %v, want the block's customer", i+1, l)
		}
	}
}

func TestDesktopHistory_Accounts(t *testing.T) {
	resp := testPlanDH(t, api.Snapshot{}, testDHCase(t)...)
	testStatus(t, testKind(t, resp, api.KindHistory), testDHRowAdvance, api.StatusReady, "")
	// Payroll:Cash advance (1044) shares the leaf: only the number 1033 finds
	// the account of the cell.
	advance := testEntryOf(t, testEntriesByTail(t, resp), "206", 2)
	if got, want := advance.lines[0]["account"], testWriteID(t, resp, api.KindAccounts, testDHLineCashAdvance); got != want {
		t.Errorf("1033 · Cash advance posts to %v, want Repayment:Cash advance %s", got, want)
	}
	if got, want := advance.lines[1]["account"], testWriteID(t, resp, api.KindAccounts, testDHLineChecking); got != want {
		t.Errorf("1000 · Checking posts to %v, want Checking %s", got, want)
	}

	// Two Error transactions, beside the case lists only: a period transaction
	// that is not read would hold back the party entries of the case set.
	snap := api.Snapshot{Accounts: []api.SnapshotAccount{
		{ID: "snapoldloan0001", FullName: "Old Loan", Type: "expense", DetailType: "utilities", Inactive: true},
	}}
	journal := testDesktopJournal(t,
		[][9]string{
			{"1", "Check", "07/01/2026", "1", "", "", "1000 · Checking", "", "5.00"},
			{"", "", "", "", "", "", "9999 · Nope", "5.00", ""},
		},
		[][9]string{
			{"2", "Check", "07/02/2026", "2", "", "", "1000 · Checking", "", "6.00"},
			{"", "", "", "", "", "", "Old Loan", "6.00", ""},
		},
	)
	failed := testPlanDH(t, snap, testDHLists(t), journal)
	k := testKind(t, failed, api.KindHistory)
	testStatus(t, k, 2, api.StatusError, fmt.Sprintf(msgNoAccountF, "9999 · Nope"))
	testStatus(t, k, 5, api.StatusError, fmt.Sprintf(msgInactiveF, "Old Loan"))
	// A cell with no number and a leaf that two accounts share names no one
	// account.
	shared := testPlanDH(t, api.Snapshot{}, testDHLists(t), testDesktopJournal(t, [][9]string{
		{"3", "Check", "07/03/2026", "3", "", "", "1000 · Checking", "", "7.00"},
		{"", "", "", "", "", "", "Cash advance", "7.00", ""},
	}))
	testStatus(t, testKind(t, shared, api.KindHistory), 2, api.StatusError, fmt.Sprintf(msgManyAccountsF, "Cash advance"))

	// Online (controller ruling on concern 1): a line whose leaf two accounts
	// share is the Online Trial Balance's Error, not "No account named".
	online := testPlanHistoryFrom(t, "2026-02-01", testCaseDate, testBalanceSnapshot(), testJournal(t,
		[9]string{"9"},
		[9]string{"", "03/02/2026", "Check", "77", "", "Gas", "QBO case Checking", "", "12.00"},
		[9]string{"", "", "", "", "", "Gas", "Fuel", "12.00", ""},
		[9]string{"Total for 9", "", "", "", "", "", "", "12.00", "12.00"},
	))
	testStatus(t, testKind(t, online, api.KindHistory), 7, api.StatusError, fmt.Sprintf(msgManyAccountsF, "Fuel"))
}

func TestDesktopHistory_OpenItems(t *testing.T) {
	resp := testPlanDH(t, api.Snapshot{}, testDHCase(t)...)
	invoices := testKind(t, resp, api.KindOpenInvoices)
	for _, c := range []struct {
		row          int
		customer     int
		name, memo   string
		transactions string
	}{
		{testDHRowRoof, testDHLineAcmeRoof, "Invoice 5001 · Acme:Roof", "QuickBooks Invoice 5001 [QB 201]", "201"},
		{testDHRowAcme, testDHLineAcme, "Invoice 5002 · Acme", "QuickBooks Invoice 5002 [QB 202]", "202"},
	} {
		testStatus(t, invoices, c.row, api.StatusReady, "")
		if got := testRow(t, invoices, c.row).Name; got != c.name {
			t.Errorf("open invoices row %d: name %q, want %q (no bucket is a party)", c.row, got, c.name)
		}
		invoice := testDocCreate(t, resp, api.KindOpenInvoices, "books_invoices", c.row)
		if want := testWriteID(t, resp, api.KindCustomers, c.customer); invoice["customer"] != want || invoice["memo"] != c.memo {
			t.Errorf("invoice of row %d: customer %v, memo %v; want %s, %q", c.row, invoice["customer"], invoice["memo"], want, c.memo)
		}
	}
	for _, row := range []int{testDHRowPayment, testDHRowCheck} {
		testStatus(t, invoices, row, api.StatusSkipped, reasonNotDocument)
	}

	bills := testKind(t, resp, api.KindUnpaidBills)
	testStatus(t, bills, testDHRowReceipt, api.StatusReady, "")
	if got := testRow(t, bills, testDHRowReceipt).Detail; !strings.Contains(got, detailItemReceipt) {
		t.Errorf("Item Receipt row: detail %q, want %q", got, detailItemReceipt)
	}
	receipt := testDocCreate(t, resp, api.KindUnpaidBills, "books_bills", testDHRowReceipt)
	if want := testWriteID(t, resp, api.KindVendors, testDHLineVendA); receipt["vendor"] != want || receipt["memo"] != "QuickBooks Item Receipt IR-7 [QB 207]" {
		t.Errorf("bill of the Item Receipt: %v", receipt)
	}
	// No Amount column: a Bill of a key with two Journal transactions takes
	// the one whose A/P amount is its open balance. Neither fits a part-paid
	// Bill B-9, so each row is an Error and both transactions stay Journal
	// transactions (spec 7.7).
	for row, reason := range testDHKeyErrors() {
		testStatus(t, bills, row, api.StatusError, reason)
	}
	entries := testEntriesByTail(t, resp)
	for _, tail := range []string{"208", "209"} {
		if _, open, _, _ := historyTail(testText(testEntryOf(t, entries, tail, 2).entry["memo"])); open {
			t.Errorf("entry %s has the open flag", tail)
		}
	}
	testStatus(t, bills, testDHRowCredit, api.StatusSkipped, reasonNotDocument)
}

func TestDesktopHistory_EarlyItemReceipt(t *testing.T) {
	resp := testPlanDH(t, api.Snapshot{}, testDHCase(t)...)
	bills := testKind(t, resp, api.KindUnpaidBills)
	testStatus(t, bills, testDHRowEarly, api.StatusReady, "")
	if got := testRow(t, bills, testDHRowEarly).Detail; !strings.Contains(got, detailItemReceipt) {
		t.Errorf("early Item Receipt row: detail %q, want %q", got, detailItemReceipt)
	}
	vendA := testWriteID(t, resp, api.KindVendors, testDHLineVendA)
	bill := testDocCreate(t, resp, api.KindUnpaidBills, "books_bills", testDHRowEarly)
	if want := "QuickBooks Item Receipt IR-3 [QB ap-" + vendA + "/1]"; bill["memo"] != want || bill["date"] != "2026-02-10" || bill["vendor"] != vendA {
		t.Errorf("bill of the early Item Receipt: %v, want the memo %q", bill, want)
	}
	line := testDocCreate(t, resp, api.KindUnpaidBills, "books_bill_lines", testDHRowEarly)
	if testCents(t, line, "amount") != 8000 {
		t.Errorf("bill line of the early Item Receipt: %v, want 80.00", line)
	}
	clearing := testText(line["account"])

	party := testEntryOf(t, testEntriesByTail(t, resp), "ap-"+vendA, 1)
	if memo := testText(party.entry["memo"]); !strings.HasSuffix(memo, "[QB ap-"+vendA+" open]") {
		t.Errorf("party entry of Vend A: memo %q", memo)
	}
	found := false
	for _, l := range party.lines {
		if l["account"] == clearing && testCents(t, l, "credit") == 8000 && testCents(t, l, "debit") == 0 {
			found = true
		}
	}
	if !found {
		t.Errorf("party entry of Vend A: lines %v, want 80.00 credit on the clearing account %s", party.lines, clearing)
	}
}

func TestDesktopHistory_QuoteFold(t *testing.T) {
	resp := testPlanDH(t, api.Snapshot{}, testDHCase(t)...)
	bob := testWriteID(t, resp, api.KindCustomers, testDHLineBob)
	testStatus(t, testKind(t, resp, api.KindHistory), testDHRowQuote, api.StatusReady, "")
	// The invoice is part paid: the paid 30.00 stays on the A/R line, with
	// the customer, and the open 60.00 moves to the clearing account.
	if l := testEntryOf(t, testEntriesByTail(t, resp), "210", 1).lines[0]; l["customer"] != bob || testCents(t, l, "debit") != 3000 {
		t.Errorf("the A/R line of Bob's 4\" Co: %v, want 30.00 with the customer %s", l, bob)
	}
	testStatus(t, testKind(t, resp, api.KindOpenInvoices), testDHRowBob, api.StatusReady, "")
	invoice := testDocCreate(t, resp, api.KindOpenInvoices, "books_invoices", testDHRowBob)
	if invoice["customer"] != bob || invoice["memo"] != "QuickBooks Invoice 5003 [QB 210]" {
		t.Errorf("invoice of Bob's 4\" Co: %v", invoice)
	}
}

// testDesktopHistoryCase is the seven case files of a Desktop history, each
// with its kind, the Desktop mapping and the date format M/D/YYYY.
func testDesktopHistoryCase(t *testing.T) []File {
	t.Helper()
	files := []File{testDHLists(t)}
	for _, c := range []struct{ kind, name string }{
		{api.KindHistory, testDHJournal},
		{api.KindOpenInvoices, testDHInvoices},
		{api.KindUnpaidBills, testDHBills},
		{api.KindBalances, testDHBalances},
		{api.KindInventory, testDHInventory},
		{api.KindInventoryHistory, testDHDetail},
	} {
		f := testDHReport(t, c.kind, c.name)
		f.DateFormat = api.FormatMDY
		files = append(files, f)
	}
	return files
}

// testDHWithout is the files less those of the kinds, with the lists file in
// place of the case lists when lists is not "".
func testDHWithout(files []File, lists string, kinds ...string) []File {
	var out []File
	for _, f := range files {
		switch {
		case slices.Contains(kinds, f.Kind):
		case lists != "" && f.Name == testDHListsFile:
			out = append(out, testListsFile(testDHListsFile, []byte(lists)))
		default:
			out = append(out, f)
		}
	}
	return out
}

// testCreateRow is the row of the create write of the kind named name.
func testCreateRow(t *testing.T, resp api.PlanResponse, kind, name string) int {
	t.Helper()
	for _, w := range testWrites(resp, kind) {
		if w.Op == api.OpCreate && w.Name == name {
			return w.Row
		}
	}
	t.Fatalf("%s: no create of %s", kind, name)
	return 0
}

// testHiddenUse fails unless the hidden record of the row comes in active
// with detailHiddenUsed (used), or inactive with detailHidden.
func testHiddenUse(t *testing.T, resp api.PlanResponse, kind string, row int, used bool) {
	t.Helper()
	w, b := testWriteOf(t, resp, kind, row)
	inactive, has := b["inactive"]
	detail := testRow(t, testKind(t, resp, kind), row).Detail
	switch {
	case used && (has || !strings.Contains(detail, detailHiddenUsed)):
		t.Errorf("%s row %d (%s): inactive %v, detail %q; want active with %q", kind, row, w.Name, inactive, detail, detailHiddenUsed)
	case !used && (inactive != true || !strings.Contains(detail, detailHidden)):
		t.Errorf("%s row %d (%s): inactive %v, detail %q; want inactive with %q", kind, row, w.Name, inactive, detail, detailHidden)
	}
}

func TestDesktopHistory_UsesMakeHiddenRecordsActive(t *testing.T) {
	resp := testPlanDH(t, api.Snapshot{FiscalYearStartMonth: 1}, testDesktopHistoryCase(t)...)
	for _, c := range []struct {
		kind string
		row  int
		used bool
	}{
		{api.KindVendors, testDHLineOldVend, true},   // use 1: a bill of the period, paid in it
		{api.KindAccounts, testDHLineOldSales, true}, // use 1: its Trial Balance amount is the period's
		{api.KindProducts, testDHLineOldPart, true},  // use 4: a stock row of the period, no opening stock
		{api.KindVendors, testDHLineOpenVend, true},  // use 2: its open balance at history start
		{api.KindCustomers, testDHLineGoneCo, false}, // only a transaction before the history start
	} {
		testHiddenUse(t, resp, c.kind, c.row, c.used)
	}

	// Use 1b: a transaction of the period that is not read still names the
	// customer of its Accounts receivable line; before the history start it is
	// no use. A name on a line whose account is not found, or on a line of
	// another account (Sales), is no use: readHistoryEntry would put no party
	// on such a line.
	text := string(fileBytes(t, testDesktopCasesDir, testDHListsFile))
	lists := strings.Replace(text, "!VEND\t", "CUST\tLate Co\t7\tY\nCUST\tLost Co\t8\tY\nCUST\tSide Co\t9\tY\nCUST\tDoc Co\t10\tY\nCUST\tAfter Co\t11\tY\n!VEND\t", 1)
	lists = strings.Replace(lists, "!INVITEM\t", "VEND\tIdle Vend\t5\tY\n!INVITEM\t", 1)
	// Use 3: Doc Co's only use is its invoice row, dated on or before the
	// Starting date; After Co's row is dated after it. The transaction that is
	// not read stops the party entries (spec 10.2.8), so use 2 marks neither.
	invoices := testFile(t, api.KindOpenInvoices, testDHInvoices, testCSV(t,
		[]string{"", "Type", "Date", "Num", "P. O. #", "Name", "Terms", "Due Date", "Class", "Aging", "Open Balance"},
		[]string{"", "Invoice", "07/02/2026", "77", "", "Doc Co", "", "", "", "", "10.00"},
		[]string{"", "Invoice", "12/05/2026", "78", "", "After Co", "", "", "", "", "15.00"},
		[]string{"TOTAL", "", "", "", "", "", "", "", "", "", "25.00"},
	), nil)
	late := func(date string) api.PlanResponse {
		return testPlanDH(t, api.Snapshot{}, testListsFile(testDHListsFile, []byte(lists)), testDesktopJournal(t, [][9]string{
			{"9", "Invoice", date, "9", "Late Co", "", "1200 · Accounts Receivable", "25.00", ""},
			{"", "", "", "", "Lost Co", "", "9999 · Nowhere", "", "10.00"},
			{"", "", "", "", "Side Co", "", "4000 · Sales", "", "10.00"},
			{"", "", "", "", "Idle Vend", "", "4000 · Sales", "", "5.00"},
		}), invoices)
	}
	resp = late("07/01/2026")
	testStatus(t, testKind(t, resp, api.KindHistory), 2, api.StatusError, fmt.Sprintf(msgNoAccountF, "9999 · Nowhere"))
	for _, c := range []struct {
		kind, name string
		used       bool
	}{
		{api.KindCustomers, "Late Co", true},
		{api.KindCustomers, "Lost Co", false},
		{api.KindCustomers, "Side Co", false},
		{api.KindVendors, "Idle Vend", false},
		{api.KindCustomers, "Doc Co", true},
		{api.KindCustomers, "After Co", false},
	} {
		testHiddenUse(t, resp, c.kind, testCreateRow(t, resp, c.kind, c.name), c.used)
	}
	resp = late("01/10/2026")
	testStatus(t, testKind(t, resp, api.KindHistory), 2, api.StatusSkipped, reasonBeforeStart)
	testHiddenUse(t, resp, api.KindCustomers, testCreateRow(t, resp, api.KindCustomers, "Late Co"), false)
	// Use 1b with no date that is read: the transaction may be one of the
	// period.
	resp = late("13/45/2026")
	if row := testRow(t, testKind(t, resp, api.KindHistory), 2); row.Status != api.StatusError {
		t.Errorf("the transaction with no date read: %q %q, want an Error", row.Status, row.Reason)
	}
	testHiddenUse(t, resp, api.KindCustomers, testCreateRow(t, resp, api.KindCustomers, "Late Co"), true)

	// Use 2: with no Trial Balance there is no opening balance entry, and the
	// party entries post to Opening Balance Equity. The run has no stock
	// files either: an item's opening stock would use the account too.
	hiddenOBE := strings.Replace(text, "OPENBAL\t3000\tN", "OPENBAL\t3000\tY", 1)
	resp = testPlanDH(t, api.Snapshot{FiscalYearStartMonth: 1},
		testDHWithout(testDesktopHistoryCase(t), hiddenOBE, api.KindBalances, api.KindInventory, api.KindInventoryHistory)...)
	testNoOpeningEntry(t, resp)
	parties := 0
	for id := range testEntriesByTail(t, resp) {
		if strings.HasPrefix(id, "ar-") || strings.HasPrefix(id, "ap-") {
			parties++
		}
	}
	if parties == 0 {
		t.Errorf("no party entry")
	}
	testHiddenUse(t, resp, api.KindAccounts, testDHLineOBE, true)
}

// testDHEntries are the journal entries that the groups of the kind create,
// each with its lines.
func testDHEntries(t *testing.T, resp api.PlanResponse, kind string) []testEntry {
	t.Helper()
	var out []testEntry
	for _, g := range resp.Writes {
		for _, w := range g.Writes {
			switch {
			case g.Kind != kind || w.Op != api.OpCreate:
			case w.Collection == "books_journal_entries":
				out = append(out, testEntry{id: w.ID, entry: testBody(t, w)})
			case w.Collection == "books_journal_lines" && len(out) > 0:
				out[len(out)-1].lines = append(out[len(out)-1].lines, testBody(t, w))
			}
		}
	}
	return out
}

// testCreatesOf are the bodies of the creates of the collection.
func testCreatesOf(t *testing.T, resp api.PlanResponse, collection string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, g := range resp.Writes {
		for _, w := range g.Writes {
			if w.Op == api.OpCreate && w.Collection == collection {
				out = append(out, testBody(t, w))
			}
		}
	}
	return out
}

func TestDesktopHistory_CaseGolden(t *testing.T) {
	resp := testPlanDH(t, api.Snapshot{FiscalYearStartMonth: 1}, testDesktopHistoryCase(t)...)
	for _, k := range resp.Kinds {
		want := 0
		if k.Kind == api.KindUnpaidBills {
			want = len(testDHKeyErrors())
		}
		if k.Errors != want {
			t.Errorf("%s has %d Error rows, want %d: %v", k.Kind, k.Errors, want, testCounts(k))
		}
	}
	opening := testDHEntries(t, resp, api.KindBalances)
	if len(opening) != 1 || opening[0].entry["date"] != "2026-02-28" || opening[0].entry["memo"] != memoOpening {
		t.Errorf("opening balance entries %+v, want one dated 2026-02-28", opening)
	}
	income := testDHEntries(t, resp, api.KindIncomeExpenses)
	if len(income) != 1 {
		t.Fatalf("income and expenses entries %+v, want one", income)
	}
	// The early invoice is dated before the first day of the fiscal year: the
	// income and expenses entry takes its amount off the clearing account
	// (spec 10.4.4, 12.20).
	clearing := ""
	for _, w := range testWrites(resp, api.KindAccounts) {
		if testBody(t, w)["name"] == api.ClearingInvoicesName {
			clearing = w.ID
		}
	}
	found := false
	for _, l := range income[0].lines {
		if l["account"] == clearing && testCents(t, l, "credit") == 12000 && testCents(t, l, "debit") == 0 {
			found = true
		}
	}
	if clearing == "" || !found {
		t.Errorf("income and expenses lines %v, want a credit of 120.00 on %s %q", income[0].lines, api.ClearingInvoicesName, clearing)
	}
	// One customer (Acme:Deck) and two vendors (Vend A, Open Vend) have an
	// open balance at the history start.
	parties := map[string]int{}
	for id := range testEntriesByTail(t, resp) {
		if prefix, _, ok := strings.Cut(id, "-"); ok && (prefix == "ar" || prefix == "ap") {
			parties[prefix]++
		}
	}
	if parties["ar"] != 1 || parties["ap"] != 2 {
		t.Errorf("party entries %v, want 1 ar and 2 ap", parties)
	}
	var early []map[string]any
	for _, b := range testCreatesOf(t, resp, "books_invoices") {
		if strings.HasSuffix(testText(b["memo"]), "/1]") {
			early = append(early, b)
		}
	}
	if len(early) != 1 || early[0]["date"] != "2025-12-15" {
		t.Errorf("early invoices %v, want one dated 2025-12-15", early)
	}
	stocked := 0
	for _, b := range testCreatesOf(t, resp, "books_products") {
		if _, has := b["opening_quantity"]; has {
			stocked++
		}
	}
	if stocked != 1 {
		t.Errorf("%d products with opening stock, want 1 (Poly)", stocked)
	}
	receipts := 0
	for _, b := range testCreatesOf(t, resp, "books_bills") {
		if strings.HasPrefix(testText(b["memo"]), "QuickBooks Item Receipt") {
			receipts++
		}
	}
	// IR-7 of the period and IR-3 before the history start.
	if receipts != 2 {
		t.Errorf("%d bills of an Item Receipt, want 2", receipts)
	}
	for _, note := range resp.Notes {
		if strings.HasPrefix(note, "No ") || strings.Contains(note, "fiscal year") {
			t.Errorf("note %q", note)
		}
	}
	if len(resp.JournalGaps) != 0 {
		t.Errorf("journal gaps %v, want none", resp.JournalGaps)
	}
	// Books' equity after the run agrees with the Trial Balance's
	// (case-dh-trial-balance.csv lines 8 and 9): the early invoice's income
	// is in Books' Retained earnings once, as in QuickBooks.
	retained, obe := testBooksEquity(t, "2026-01-01", api.Snapshot{}, resp)
	if retained != 12000 || obe != 12500 {
		t.Errorf("Books' Retained earnings %d, Opening Balance Equity %d (credit, cents); want 12000 and 12500", retained, obe)
	}
	testGolden(t, "desktop-history-case.plan.json", resp)
}

// testBooksEquity is Retained earnings and Opening Balance Equity, credit
// less debit in cents, as Books' balance sheet shows them on a day from fy1
// on once the writes of the plans (in run order) are posted on a book of
// snap's accounts (books/server/report_balance_sheet.go balanceSheetSpec):
// Retained earnings is the lines on its account plus the income and expenses
// dated before fy1; Opening Balance Equity holds the items' opening stock too
// (books/server/product_opening_stock.go).
func testBooksEquity(t *testing.T, fy1 string, snap api.Snapshot, resps ...api.PlanResponse) (retained, obe int64) {
	t.Helper()
	var creates []map[string]any
	collections := []string{}
	accounts, products, dates, offsets := map[string]map[string]any{}, map[string]map[string]any{}, map[string]string{}, map[string]string{}
	for _, a := range snap.Accounts {
		accounts[a.ID] = map[string]any{"type": a.Type, "detail_type": a.DetailType}
	}
	for _, resp := range resps {
		for _, g := range resp.Writes {
			for _, w := range g.Writes {
				if w.Op != api.OpCreate {
					continue
				}
				b := testBody(t, w)
				creates, collections = append(creates, b), append(collections, w.Collection)
				switch w.Collection {
				case "books_accounts":
					accounts[w.ID] = b
				case "books_products":
					products[w.ID] = b
				case "books_journal_entries", "books_invoices", "books_bills", "books_inventory_adjustments":
					dates[w.ID] = testText(b["date"])
					offsets[w.ID] = testText(b["account"])
				}
			}
		}
	}
	post := func(account, date string, credit int64) {
		a, ok := accounts[account]
		if !ok {
			t.Fatalf("a line on the account %q, which the plan does not create", account)
		}
		switch {
		case a["detail_type"] == detailRetainedEarnings:
			retained += credit
		case a["detail_type"] == "opening_balance_equity":
			obe += credit
		case !balanceSheetTypes[testText(a["type"])] && date < fy1:
			retained += credit
		}
	}
	amount := func(b map[string]any) int64 {
		if _, has := b["amount"]; has {
			return testCents(t, b, "amount")
		}
		quantity, _ := b["quantity"].(float64)
		return int64(float64(testCents(t, b, "rate")) * quantity)
	}
	lineAccount := func(b map[string]any, productField string) string {
		if account := testText(b["account"]); account != "" {
			return account
		}
		p := products[testText(b["product"])]
		if productField == "expense_account" && p["type"] == "inventory" {
			return testText(p["asset_account"])
		}
		return testText(p[productField])
	}
	for i, b := range creates {
		switch collections[i] {
		case "books_journal_lines":
			post(testText(b["account"]), dates[testText(b["entry"])], -testNet(t, b))
		case "books_invoice_lines":
			post(lineAccount(b, "income_account"), dates[testText(b["invoice"])], amount(b))
		case "books_bill_lines":
			post(lineAccount(b, "expense_account"), dates[testText(b["bill"])], -amount(b))
		case "books_inventory_adjustment_lines":
			adjustment := testText(b["adjustment"])
			post(offsets[adjustment], dates[adjustment], testCents(t, b, "value"))
		case "books_products":
			obe += testCents(t, b, "opening_value")
		}
	}
	return retained, obe
}

// testInactiveFrom marks inactive each record of the snapshot whose create
// in the plan is inactive: the hidden records that the run did not use.
func testInactiveFrom(t *testing.T, resp api.PlanResponse, snap *api.Snapshot) {
	t.Helper()
	inactive := map[string]bool{}
	for _, g := range resp.Writes {
		for _, w := range g.Writes {
			if w.Op == api.OpCreate && testBody(t, w)["inactive"] == true {
				inactive[w.ID] = true
			}
		}
	}
	for i := range snap.Accounts {
		snap.Accounts[i].Inactive = inactive[snap.Accounts[i].ID]
	}
	for i := range snap.Customers {
		snap.Customers[i].Inactive = inactive[snap.Customers[i].ID]
	}
	for i := range snap.Vendors {
		snap.Vendors[i].Inactive = inactive[snap.Vendors[i].ID]
	}
	for i := range snap.Products {
		snap.Products[i].Inactive = inactive[snap.Products[i].ID]
	}
	if len(inactive) == 0 {
		t.Fatal("the first plan makes no record inactive")
	}
}

func TestDesktopHistory_SecondRunImportsNothing(t *testing.T) {
	files := testDesktopHistoryCase(t)
	first := testPlanDH(t, api.Snapshot{FiscalYearStartMonth: 1}, files...)
	if first.ReadyTotal == 0 {
		t.Fatal("the first plan has nothing Ready")
	}
	snap := testFullHistorySnapshot(t, first)
	testInactiveFrom(t, first, &snap)
	snap.OpeningBalanceID, snap.OpeningBalanceStatus, snap.OpeningBalanceMemo, snap.OpeningBalanceDate = "snapopening0001", "posted", memoOpening, "2026-02-28"
	snap.IncomeExpensesID, snap.IncomeExpensesStatus, snap.IncomeExpensesEntry = "snapincome00001", "posted", true
	snap.FiscalYearStartMonth = 1
	resp := testPlanDH(t, snap, files...)
	// The Bills B-9 stay the Errors of the first plan (testDHKeyErrors).
	for _, k := range resp.Kinds {
		for _, row := range k.Rows {
			if row.Status != api.StatusSkipped && !testDHKeyError(k.Kind, row) {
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
