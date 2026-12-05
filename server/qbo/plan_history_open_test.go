package qbo

import (
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The open invoices and the unpaid bills of the plan: one Books document for
// each open balance, and the A/R (A/P) line of the entry split.

const (
	testReceivable = "snapar000000001"
	testPayable    = "snapap000000001"
	testMarina     = "snapcust0000001"
	testDock       = "snapcust0000002"
	testShell      = "snapvend0000001"
)

// testOpenSnapshot is Books with the accounts of the balance cases, an A/R and
// an A/P account, three customers and a vendor.
func testOpenSnapshot() api.Snapshot {
	snap := testBalanceSnapshot()
	snap.Accounts = append(snap.Accounts,
		api.SnapshotAccount{ID: testReceivable, FullName: "QBO case Receivable", Type: "accounts_receivable", DetailType: "accounts_receivable"},
		api.SnapshotAccount{ID: testPayable, FullName: "QBO case Payable", Type: "accounts_payable", DetailType: "accounts_payable"})
	snap.Customers = []api.SnapshotCustomer{
		{ID: testMarina, DisplayName: "QBO case Marina"},
		{ID: testDock, DisplayName: "Dock 4", Parent: testMarina},
		{ID: "snapcust0000003", DisplayName: "QBO case Gone", Inactive: true},
	}
	snap.Vendors = []api.SnapshotVendor{{ID: testShell, DisplayName: "QBO case Shell"}}
	return snap
}

// testOpenBlock is the rows of one transaction of testJournal: an Invoice
// (QBO case Receivable to QBO case Sales), or a Bill (QBO case Van:Fuel to
// QBO case Payable) when typ is "Bill".
func testOpenBlock(id, date, typ, num, name, amount string) [][9]string {
	if typ == "Bill" {
		return [][9]string{
			{id},
			{"", date, typ, num, name, "", "QBO case Payable", "", amount},
			{"", "", "", "", "", "", "QBO case Van:Fuel", amount, ""},
			{"Total for " + id, "", "", "", "", "", "", amount, amount},
		}
	}
	return [][9]string{
		{id},
		{"", date, typ, num, name, "", "QBO case Receivable", amount, ""},
		{"", "", "", "", "", "", "QBO case Sales", "", amount},
		{"Total for " + id, "", "", "", "", "", "", amount, amount},
	}
}

// The aging bucket group of the row cases and its total row. The bucket of a
// row is not read, so the cases put every row under one.
const (
	testBucket      = "> 90 days past due"
	testBucketTotal = "Total for > 90 days past due"
)

// testOpenInvoices is an A/R Aging Detail report in the layout of
// qbo-cases/case-history-open-invoices.csv. A row with text only in its first
// cell is a bucket row or a total row. Each data row is: "", date, type, num,
// customer, term, due date, open balance. Row i is file row i+6.
func testOpenInvoices(t *testing.T, asOf string, rows ...[8]string) File {
	t.Helper()
	all := [][]string{
		{"QBO case Pool Company"}, {"A/R Aging Detail Report"}, {"As of " + asOf}, {""},
		{"", "Date", "Transaction type", "Num", "Customer full name", "Term", "Due date", "Open balance"},
	}
	for _, r := range rows {
		all = append(all, r[:])
	}
	all = append(all, []string{"TOTAL", "", "", "", "", "", "", ""})
	return testFile(t, api.KindOpenInvoices, "case-open-invoices.csv", testCSV(t, all...), nil)
}

// testUnpaidBills is an A/P Aging Detail report in the layout of
// qbo-cases/case-history-unpaid-bills.csv. Each data row is: "", date, type,
// num, vendor, due date, past due, amount, open balance. Row i is file row i+6.
func testUnpaidBills(t *testing.T, asOf string, rows ...[9]string) File {
	t.Helper()
	all := [][]string{
		{"QBO case Pool Company"}, {"A/P Aging Detail Report"}, {"As of " + asOf}, {""},
		{"", "Date", "Transaction type", "Num", "Vendor display name", "Due date", "Past due", "Amount", "Open balance"},
	}
	for _, r := range rows {
		all = append(all, r[:])
	}
	all = append(all, []string{"TOTAL", "", "", "", "", "", "", "", ""})
	return testFile(t, api.KindUnpaidBills, "case-unpaid-bills.csv", testCSV(t, all...), nil)
}

// testOpenDocs are the documents that the groups of a kind create, each with
// its lines. parent is the field of a line that names its document.
func testOpenDocs(t *testing.T, resp api.PlanResponse, kind, collection, parent string) []testAdjustment {
	t.Helper()
	var out []testAdjustment
	for _, w := range testWrites(resp, kind) {
		switch {
		case w.Op != api.OpCreate:
		case w.Collection == collection:
			out = append(out, testAdjustment{id: w.ID, body: testBody(t, w)})
		case len(out) > 0 && testBody(t, w)[parent] == out[len(out)-1].id:
			out[len(out)-1].lines = append(out[len(out)-1].lines, testBody(t, w))
		default:
			t.Fatalf("a create of %s that is no line of the document before it", w.Collection)
		}
	}
	return out
}

func testInvoices(t *testing.T, resp api.PlanResponse) []testAdjustment {
	t.Helper()
	return testOpenDocs(t, resp, api.KindOpenInvoices, "books_invoices", "invoice")
}

func testBills(t *testing.T, resp api.PlanResponse) []testAdjustment {
	t.Helper()
	return testOpenDocs(t, resp, api.KindUnpaidBills, "books_bills", "bill")
}

// testEntriesByID are the entries the plan creates, by QuickBooks' id.
func testEntriesByID(t *testing.T, resp api.PlanResponse) map[string]testEntry {
	t.Helper()
	byID := map[string]testEntry{}
	for _, e := range testHistoryEntries(t, resp) {
		id, _, _, _ := historyTail(e.entry["memo"].(string))
		byID[id] = e
	}
	return byID
}

// testOpenJournal is the Journal of the row cases.
func testOpenJournal(t *testing.T) File {
	t.Helper()
	return testJournal(t, testBlocks(
		testOpenBlock("5", "03/02/2026", "Invoice", "1001", "QBO case Marina:Dock 4", "75.00"), // row 7
		testOpenBlock("6", "03/03/2026", "Bill", "", "QBO case Shell", "40.00"),                // row 11
		testOpenBlock("7", "03/04/2026", "Invoice", "1002", "QBO case Marina", "100.00"),       // row 15
		testOpenBlock("8", "03/05/2026", "Invoice", "1003", "QBO case Gone", "15.00"),          // row 19
		testOpenBlock("9", "03/06/2026", "Invoice", "1004", "QBO case Marina", "20.00"),        // row 23
	)...)
}

func TestPlanHistoryOpen_Rows(t *testing.T) {
	invoices := testOpenInvoices(t, "November 29, 2026",
		[8]string{testBucket}, // row 6
		[8]string{"", "03/04/2026", "Invoice", "1002", "QBO case Marina", "Net 30", "04/03/2026", "30.00"}, // row 7: part paid
		[8]string{"", "03/06/2026", "Invoice", "1004", "QBO case Marina", "", "", "25.00"},                 // row 8: more than the transaction
		[8]string{"", "03/07/2026", "Invoice", "1009", "QBO case Marina", "", "", "5.00"},                  // row 9: not in the Journal
		[8]string{"", "03/04/2026", "Payment", "", "QBO case Marina", "", "", "-10.00"},                    // row 10
		[8]string{"", "11/30/2026", "Invoice", "1010", "QBO case Marina", "", "", "5.00"},                  // row 11: after the starting date
		[8]string{"", "03/02/2026", "Invoice", "1001", "QBO case Marina:Dock 4", "Net 45", "", "75.00"},    // row 12
		[8]string{"", "03/05/2026", "Invoice", "1003", "QBO case Gone", "", "03/01/2026", "15.00"},         // row 13: an inactive customer
		[8]string{testBucketTotal}, // row 14
	)
	bills := testUnpaidBills(t, "November 29, 2026",
		[9]string{testBucket}, // row 6
		[9]string{"", "03/03/2026", "Bill", "", "QBO case Shell", "04/02/2026", "", "40.00", "40.00"}, // row 7
		[9]string{testBucketTotal}, // row 8
	)
	resp := testPlanHistory(t, testOpenSnapshot(), testOpenJournal(t), invoices, bills)

	k := testKind(t, resp, api.KindOpenInvoices)
	if len(k.Rows) != 7 {
		t.Fatalf("%d open invoices rows, want 7: %+v", len(k.Rows), k.Rows)
	}
	testStatus(t, k, 7, api.StatusReady, "")
	testStatus(t, k, 8, api.StatusError, "Open balance 25.00 is above the Accounts receivable amount of the transaction, 20.00.")
	testStatus(t, k, 9, api.StatusError, "The Journal has no transaction Invoice 1009 on 2026-03-07.")
	testStatus(t, k, 10, api.StatusSkipped, reasonNotDocument)
	testStatus(t, k, 11, api.StatusSkipped, reasonAfterStart)
	testStatus(t, k, 12, api.StatusReady, "")
	testStatus(t, k, 13, api.StatusError, "QBO case Gone is inactive in Books.")
	if got := testRow(t, k, 7); got.Name != "Invoice 1002 · QBO case Marina" || got.Detail != "2026-03-04, open 30.00. Part paid in QuickBooks: 30.00 of 100.00 is open." {
		t.Errorf("row 7: name %q, detail %q", got.Name, got.Detail)
	}
	if got := testRow(t, k, 12); got.Name != "Invoice 1001 · QBO case Marina:Dock 4" || got.Detail != "2026-03-02, open 75.00. Terms Net 45 not imported: Books has no such terms." {
		t.Errorf("row 12: name %q, detail %q", got.Name, got.Detail)
	}
	b := testKind(t, resp, api.KindUnpaidBills)
	testStatus(t, b, 7, api.StatusReady, "")

	h := testKind(t, resp, api.KindHistory)
	testStatus(t, h, 7, api.StatusReady, "")
	testStatus(t, h, 11, api.StatusReady, "")
	testStatus(t, h, 15, api.StatusReady, "")
	testStatus(t, h, 19, api.StatusError, "Row 13 of the A/R Aging Detail file has an error.")
	testStatus(t, h, 23, api.StatusError, "Row 8 of the A/R Aging Detail file has an error.")

	// The Invoices side has Error rows, so it has the note; the Bills side has
	// none, so it has no note.
	if got := testHasNote(resp, fmt.Sprintf(noteClearingBalanceF, api.KindOpenInvoicesName, api.ClearingInvoicesName)); got != 1 {
		t.Errorf("%d notes for the open invoices, want 1", got)
	}
	if got := testHasNote(resp, fmt.Sprintf(noteClearingBalanceF, api.KindUnpaidBillsName, api.ClearingBillsName)); got != 0 {
		t.Errorf("%d notes for the unpaid bills, want 0", got)
	}

	invoiceClearing := testClearingID(t, resp, api.ClearingInvoicesName)
	billClearing := testClearingID(t, resp, api.ClearingBillsName)
	if invoiceClearing == "" || billClearing == "" {
		t.Fatalf("clearing accounts %q and %q, want both made", invoiceClearing, billClearing)
	}
	// The product of the invoice lines, in a group of its own.
	product := ""
	for _, w := range testWrites(resp, api.KindProducts) {
		p := testBody(t, w)
		if p["name"] != api.OpenBalanceProductName || p["type"] != "service" || p["income_account"] != invoiceClearing || product != "" {
			t.Errorf("a products write %v", p)
		}
		product = w.ID
	}
	if product == "" {
		t.Fatal("the plan does not make the open balance product")
	}

	docs := testInvoices(t, resp)
	if len(docs) != 2 {
		t.Fatalf("%d invoices, want 2", len(docs))
	}
	// By day: Invoice 1001 (03/02), then Invoice 1002 (03/04).
	if d := docs[0]; d.body["customer"] != testDock || d.body["date"] != "2026-03-02" || d.body["due_date"] != "2026-03-02" || d.body["terms"] != nil ||
		d.body["memo"] != "QuickBooks Invoice 1001 [QB 5]" || d.body["status"] != "draft" {
		t.Errorf("the invoice of 1001: %v", d.body)
	}
	if d := docs[1]; d.body["customer"] != testMarina || d.body["date"] != "2026-03-04" || d.body["due_date"] != "2026-04-03" || d.body["terms"] != "net_30" ||
		d.body["memo"] != "QuickBooks Invoice 1002 [QB 7]" {
		t.Errorf("the invoice of 1002: %v", d.body)
	}
	if len(docs[1].lines) != 1 {
		t.Fatalf("the invoice of 1002 has %d lines, want 1", len(docs[1].lines))
	}
	if l := docs[1].lines[0]; l["kind"] != "item" || l["product"] != product || l["quantity"] != float64(1) || l["rate"] != float64(3000) || l["position"] != float64(1) || l["taxable"] != nil {
		t.Errorf("the line of the invoice of 1002: %v", l)
	}
	billDocs := testBills(t, resp)
	if len(billDocs) != 1 || len(billDocs[0].lines) != 1 {
		t.Fatalf("bills: %+v, want one with one line", billDocs)
	}
	if d := billDocs[0]; d.body["vendor"] != testShell || d.body["date"] != "2026-03-03" || d.body["due_date"] != "2026-04-02" || d.body["ref_no"] != nil ||
		d.body["memo"] != "QuickBooks Bill [QB 6]" || d.body["status"] != "draft" {
		t.Errorf("the bill: %v", d.body)
	}
	if l := billDocs[0].lines[0]; l["kind"] != "account" || l["account"] != billClearing || l["amount"] != float64(4000) || l["position"] != float64(1) {
		t.Errorf("the line of the bill: %v", l)
	}
	for kind, want := range map[string]int{api.KindOpenInvoices: 2, api.KindUnpaidBills: 1} {
		posts := testPosts(resp, kind)
		if len(posts) != want {
			t.Errorf("%s: %d posts, want %d", kind, len(posts), want)
		}
		for _, post := range posts {
			if !strings.HasSuffix(post, " "+postedBody) {
				t.Errorf("%s: post %q", kind, post)
			}
		}
	}

	// The entries: the open balance is on the clearing account.
	byID := testEntriesByID(t, resp)
	// The fourth is the party entry of QBO case Marina (spec 10.4): its rows
	// add to 50.00 and its period lines to 120.00, so it opens at 70.00
	// credit.
	if len(byID) != 4 {
		t.Fatalf("%d entries, want 4 (transactions 5, 6, 7 and the party entry of Marina)", len(byID))
	}
	if e := byID["ar-"+testMarina]; len(e.lines) != 2 || e.lines[0]["account"] != testReceivable || testNet(t, e.lines[0]) != -7000 || e.lines[0]["customer"] != testMarina {
		t.Errorf("the party entry of Marina: %v %v", e.entry, e.lines)
	}
	if e := byID["5"]; e.entry["memo"] != "QuickBooks Invoice 1001 · QBO case Marina:Dock 4 [QB 5 open]" || len(e.lines) != 2 ||
		e.lines[0]["account"] != invoiceClearing || e.lines[0]["debit"] != float64(7500) || e.lines[0]["customer"] != nil {
		t.Errorf("the entry of Invoice 1001: %v %v", e.entry, e.lines)
	}
	if e := byID["6"]; e.entry["memo"] != "QuickBooks Bill · QBO case Shell [QB 6 open]" || len(e.lines) != 2 ||
		e.lines[0]["account"] != billClearing || e.lines[0]["credit"] != float64(4000) || e.lines[0]["vendor"] != nil {
		t.Errorf("the entry of the bill: %v %v", e.entry, e.lines)
	}
	// Part paid: the paid part stays on A/R with the customer, and the open
	// part is the line after it.
	e := byID["7"]
	if len(e.lines) != 3 {
		t.Fatalf("the entry of Invoice 1002 has %d lines, want 3: %v", len(e.lines), e.lines)
	}
	if l := e.lines[0]; l["account"] != testReceivable || l["debit"] != float64(7000) || l["customer"] != testMarina || l["position"] != float64(1) {
		t.Errorf("the A/R line of Invoice 1002: %v", l)
	}
	if l := e.lines[1]; l["account"] != invoiceClearing || l["debit"] != float64(3000) || l["customer"] != nil || l["position"] != float64(2) {
		t.Errorf("the clearing line of Invoice 1002: %v", l)
	}
	if l := e.lines[2]; l["account"] != "snapsales000001" || l["credit"] != float64(10000) {
		t.Errorf("the income line of Invoice 1002: %v", l)
	}

	// The groups: the clearing accounts, then the product, then the documents.
	first := map[string]int{}
	for i, g := range resp.Writes {
		for _, w := range g.Writes {
			if _, seen := first[w.ID]; !seen {
				first[w.ID] = i
			}
		}
	}
	if !(first[invoiceClearing] < first[product] && first[product] < first[docs[0].id]) {
		t.Errorf("groups: clearing account %d, product %d, first invoice %d", first[invoiceClearing], first[product], first[docs[0].id])
	}
	for _, total := range resp.RunTotals {
		if (total.Kind == api.KindOpenInvoices && total.Rows != 2) || (total.Kind == api.KindUnpaidBills && total.Rows != 1) {
			t.Errorf("run total %+v", total)
		}
	}
}

func TestPlanHistoryOpen_AnEarlierRun(t *testing.T) {
	invoices := testOpenInvoices(t, "November 29, 2026",
		[8]string{testBucket}, // row 6
		[8]string{"", "03/04/2026", "Invoice", "1002", "QBO case Marina", "", "", "30.00"},        // row 7
		[8]string{"", "03/02/2026", "Invoice", "1001", "QBO case Marina:Dock 4", "", "", "75.00"}, // row 8
		[8]string{testBucketTotal}, // row 9
	)
	bills := testUnpaidBills(t, "November 29, 2026",
		[9]string{testBucket}, // row 6
		[9]string{"", "03/03/2026", "Bill", "", "QBO case Shell", "", "", "40.00", "40.00"}, // row 7
		[9]string{testBucketTotal}, // row 8
	)
	snap := testOpenSnapshot()
	snap.Accounts = append(snap.Accounts,
		api.SnapshotAccount{ID: "snapclear000002", FullName: api.ClearingInvoicesName, Type: "income", DetailType: "other_primary_income"},
		api.SnapshotAccount{ID: "snapclear000003", FullName: api.ClearingBillsName, Type: "expense", DetailType: "other_business_expenses"})
	snap.Products = []api.SnapshotProduct{{ID: "snapopenprod001", Name: api.OpenBalanceProductName, Type: "service"}}
	snap.HistoryEntries = []api.HistoryEntryRef{
		{ID: "snapentry000005", Number: "JE-5", Memo: "QuickBooks Invoice 1001 [QB 5 open]", Status: "posted"},
		{ID: "snapentry000006", Number: "JE-6", Memo: "QuickBooks Bill [QB 6 open]", Status: "posted"},
		// The entry of Invoice 1002 came in without the open flag.
		{ID: "snapentry000007", Number: "JE-7", Memo: "QuickBooks Invoice 1002 [QB 7]", Status: "posted"},
	}
	snap.HistoryInvoices = []api.HistoryEntryRef{{ID: "snapinvoice0001", Memo: "QuickBooks Invoice 1001 [QB 5]", Status: "draft"}}
	snap.HistoryBills = []api.HistoryEntryRef{{ID: "snapbill0000001", Number: "1001", Memo: "QuickBooks Bill [QB 6]", Status: "posted"}}
	resp := testPlanHistory(t, snap, testOpenJournal(t), invoices, bills)

	k := testKind(t, resp, api.KindOpenInvoices)
	testStatus(t, k, 7, api.StatusError, "The transaction Invoice 1002 · QBO case Marina has an error in the Journal: Void the entry JE-7 in Books, then import again.")
	testStatus(t, k, 8, api.StatusReady, "")
	if got := testRow(t, k, 8).Detail; !strings.HasSuffix(got, detailOpenEarlierRun) {
		t.Errorf("row 8: detail %q", got)
	}
	testStatus(t, testKind(t, resp, api.KindUnpaidBills), 7, api.StatusSkipped, reasonExists)
	if got := len(testInvoices(t, resp)) + len(testBills(t, resp)); got != 0 {
		t.Errorf("%d documents created, want none", got)
	}
	if posts := testPosts(resp, api.KindOpenInvoices); len(posts) != 1 || posts[0] != "snapinvoice0001 "+postedBody {
		t.Errorf("posts: %q, want the draft of the earlier run", posts)
	}
	if got := len(testWrites(resp, api.KindProducts)) + len(testWrites(resp, api.KindAccounts)); got != 0 {
		t.Errorf("%d writes of accounts and products, want none: Books has them", got)
	}
}

func TestPlanHistoryOpen_ADraftAndAPostedRecordOfOneTail(t *testing.T) {
	bills := testUnpaidBills(t, "November 29, 2026",
		[9]string{testBucket}, // row 6
		[9]string{"", "03/03/2026", "Bill", "", "QBO case Shell", "", "", "40.00", "40.00"}, // row 7
		[9]string{testBucketTotal}, // row 8
	)
	snap := testOpenSnapshot()
	snap.Accounts = append(snap.Accounts,
		api.SnapshotAccount{ID: "snapclear000003", FullName: api.ClearingBillsName, Type: "expense", DetailType: "other_business_expenses"})
	snap.Products = []api.SnapshotProduct{{ID: "snapopenprod001", Name: api.OpenBalanceProductName, Type: "service"}}
	snap.HistoryEntries = []api.HistoryEntryRef{{ID: "snapentry000006", Number: "JE-6", Memo: "QuickBooks Bill [QB 6 open]", Status: "posted"}}
	// The snapshot has no order: the draft comes first, and the plan must not post it.
	snap.HistoryBills = []api.HistoryEntryRef{
		{ID: "snapbilldraft01", Memo: "QuickBooks Bill [QB 6]", Status: "draft"},
		{ID: "snapbillposted1", Number: "1001", Memo: "QuickBooks Bill [QB 6]", Status: "posted"},
	}
	resp := testPlanHistory(t, snap, testOpenJournal(t), testOpenInvoices(t, "November 29, 2026"), bills)
	testStatus(t, testKind(t, resp, api.KindUnpaidBills), 7, api.StatusSkipped, reasonExists)
	if posts := testPosts(resp, api.KindUnpaidBills); len(posts) != 0 {
		t.Errorf("posts: %q, want none", posts)
	}
}

func TestPlanHistoryOpen_TwoBillsWithOneKey(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testOpenBlock("1", "03/03/2026", "Bill", "", "QBO case Shell", "2,000.00"), // row 7: paid
		testOpenBlock("2", "03/03/2026", "Bill", "", "QBO case Shell", "40.00"),    // row 11: unpaid
	)...)
	rows := [][9]string{
		{testBucket},
		{"", "03/03/2026", "Bill", "", "QBO case Shell", "", "", "40.00", "40.00"}, // row 7
		{testBucketTotal},
	}
	resp := testPlanHistory(t, testOpenSnapshot(), journal, testUnpaidBills(t, "November 29, 2026", rows...))
	docs := testBills(t, resp)
	if len(docs) != 1 || docs[0].body["memo"] != "QuickBooks Bill [QB 2]" {
		t.Fatalf("bills: %+v, want the one of transaction 2", docs)
	}
	byID := testEntriesByID(t, resp)
	if _, open, _, _ := historyTail(byID["1"].entry["memo"].(string)); open {
		t.Errorf("the entry of transaction 1 has the open flag: %v", byID["1"].entry)
	}
	// Without the Amount column the row takes the transaction of the key whose
	// A/P amount is the open balance (spec 7.7 of the Desktop design).
	bills := testUnpaidBills(t, "November 29, 2026", rows...)
	bills.Mapping["amount"] = -1
	resp = testPlanHistory(t, testOpenSnapshot(), journal, bills)
	docs = testBills(t, resp)
	if len(docs) != 1 || docs[0].body["memo"] != "QuickBooks Bill [QB 2]" {
		t.Fatalf("bills without the Amount column: %+v, want the one of transaction 2", docs)
	}
	if got := testRow(t, testKind(t, resp, api.KindUnpaidBills), 7).Detail; strings.Contains(got, "Part paid") {
		t.Errorf("row 7: detail %q, want no part-paid detail", got)
	}
}

func TestPlanHistoryOpen_TheFileRules(t *testing.T) {
	journal := testOpenJournal(t)
	row := [8]string{"", "03/04/2026", "Invoice", "1002", "QBO case Marina", "", "", "30.00"}
	// The report is as of another day: each row is an Error, and the entry
	// comes in whole.
	resp := testPlanHistory(t, testOpenSnapshot(), journal, testOpenInvoices(t, "November 30, 2026", [8]string{testBucket}, row))
	testStatus(t, testKind(t, resp, api.KindOpenInvoices), 7, api.StatusError, fmt.Sprintf(msgAsOfF, "2026-11-30", testCaseDate))
	testStatus(t, testKind(t, resp, api.KindHistory), 15, api.StatusReady, "")
	if e := testEntriesByID(t, resp)["7"]; e.entry["memo"] != "QuickBooks Invoice 1002 · QBO case Marina [QB 7]" || len(e.lines) != 2 {
		t.Errorf("the entry of Invoice 1002: %v %v", e.entry, e.lines)
	}
	// The A/P Aging Detail names its day too, with the same rule.
	bill := [9]string{"", "03/03/2026", "Bill", "", "QBO case Shell", "", "", "40.00", "40.00"}
	resp = testPlanHistory(t, testOpenSnapshot(), journal, testUnpaidBills(t, "November 30, 2026", [9]string{testBucket}, bill))
	testStatus(t, testKind(t, resp, api.KindUnpaidBills), 7, api.StatusError, fmt.Sprintf(msgAsOfF, "2026-11-30", testCaseDate))
	testStatus(t, testKind(t, resp, api.KindHistory), 11, api.StatusReady, "")
	if e := testEntriesByID(t, resp)["6"]; e.entry["memo"] != "QuickBooks Bill · QBO case Shell [QB 6]" || len(e.lines) != 2 {
		t.Errorf("the entry of the bill: %v %v", e.entry, e.lines)
	}
	if got := len(testBills(t, resp)); got != 0 {
		t.Errorf("%d bills from a report as of another day", got)
	}
	cases := []struct {
		name   string
		party  string
		row    [8]string
		reason string
	}{
		{"no customer", "", row, msgOpenNoCustomer},
		{"a customer Books does not have", "QBO case Stranger", row, "No customer named QBO case Stranger."},
		{"no date", "QBO case Marina", [8]string{"", "", "Invoice", "1002", "", "", "", "30.00"}, msgStockNoDate},
		{"an open balance that is no amount", "QBO case Marina", [8]string{"", "03/04/2026", "Invoice", "1002", "", "", "", "thirty"}, msgOpenAmount},
		{"an open balance of 0", "QBO case Marina", [8]string{"", "03/04/2026", "Invoice", "1002", "", "", "", "0.00"}, msgOpenNotAboveZero},
		{"a due date that is no date", "QBO case Marina", [8]string{"", "03/04/2026", "Invoice", "1002", "", "", "soon", "30.00"}, `The due date "soon" is not a date in the format M/D/YYYY.`},
	}
	// Each case file has a second row with a date, so that Inspect finds the
	// date format of the file also when the case row has no date.
	other := [8]string{"", "03/05/2026", "Payment", "", "QBO case Marina", "", "", "-1.00"}
	for _, c := range cases {
		c.row[4] = c.party
		resp := testPlanHistory(t, testOpenSnapshot(), journal, testOpenInvoices(t, "November 29, 2026", [8]string{testBucket}, c.row, other))
		k := testKind(t, resp, api.KindOpenInvoices)
		if got := testRow(t, k, 7); len(k.Rows) != 2 || got.Status != api.StatusError || got.Reason != c.reason {
			t.Errorf("%s: rows %+v; want row 7 an Error %q", c.name, k.Rows, c.reason)
		}
		if got := len(testInvoices(t, resp)); got != 0 {
			t.Errorf("%s: %d invoices", c.name, got)
		}
	}
	// The books are closed through the day of the invoice, and Books holds its
	// entry: the row is an Error and the entry stays.
	snap := testOpenSnapshot()
	snap.CloseDate = "2026-03-04"
	snap.HistoryEntries = []api.HistoryEntryRef{{ID: "snapentry000007", Number: "JE-7", Memo: "QuickBooks Invoice 1002 [QB 7 open]", Status: "posted"}}
	resp = testPlanHistory(t, snap, journal, testOpenInvoices(t, "November 29, 2026", [8]string{testBucket}, row))
	testStatus(t, testKind(t, resp, api.KindOpenInvoices), 7, api.StatusError, fmt.Sprintf(msgClosedF, "2026-03-04"))
	testStatus(t, testKind(t, resp, api.KindHistory), 15, api.StatusSkipped, reasonExists)
	// A due date before the date is not written.
	early := [8]string{"", "03/04/2026", "Invoice", "1002", "QBO case Marina", "", "03/01/2026", "30.00"}
	resp = testPlanHistory(t, testOpenSnapshot(), journal, testOpenInvoices(t, "November 29, 2026", [8]string{testBucket}, early))
	if docs := testInvoices(t, resp); len(docs) != 1 || docs[0].body["due_date"] != "2026-03-04" {
		t.Errorf("an invoice with a due date before its date: %+v", docs)
	}
	if got := testRow(t, testKind(t, resp, api.KindOpenInvoices), 7).Detail; !strings.Contains(got, "Due date 2026-03-01 is before the date: the document is due on its date.") {
		t.Errorf("row 7: detail %q", got)
	}
}

func TestPlanHistoryOpen_AProductThatCannotBeUsed(t *testing.T) {
	snap := testOpenSnapshot()
	snap.Products = []api.SnapshotProduct{{ID: "snapopenprod001", Name: api.OpenBalanceProductName, Type: "inventory"}}
	invoices := testOpenInvoices(t, "November 29, 2026",
		[8]string{testBucket},
		[8]string{"", "03/04/2026", "Invoice", "1002", "QBO case Marina", "", "", "30.00"})
	resp := testPlanHistory(t, snap, testOpenJournal(t), invoices)
	testStatus(t, testKind(t, resp, api.KindOpenInvoices), 7, api.StatusError, msgOpenProductType)
	testStatus(t, testKind(t, resp, api.KindHistory), 15, api.StatusError, "Row 7 of the A/R Aging Detail file has an error.")
	// A Service that is inactive.
	snap.Products = []api.SnapshotProduct{{ID: "snapopenprod001", Name: api.OpenBalanceProductName, Type: typeService, Inactive: true}}
	resp = testPlanHistory(t, snap, testOpenJournal(t), invoices)
	testStatus(t, testKind(t, resp, api.KindOpenInvoices), 7, api.StatusError, "QuickBooks open balance is inactive in Books.")
	if got := len(testInvoices(t, resp)); got != 0 {
		t.Errorf("%d invoices on an inactive product", got)
	}
}

// A Num over 40 characters is not written to ref_no; a shorter one is.
func TestPlanHistoryOpen_TheNumOfABill(t *testing.T) {
	long := strings.Repeat("7", 41)
	journal := testJournal(t, testBlocks(
		testOpenBlock("1", "03/03/2026", "Bill", "B-55", "QBO case Shell", "40.00"),
		testOpenBlock("2", "03/04/2026", "Bill", long, "QBO case Shell", "60.00"),
	)...)
	bills := testUnpaidBills(t, "November 29, 2026",
		[9]string{testBucket},
		[9]string{"", "03/03/2026", "Bill", "B-55", "QBO case Shell", "", "", "40.00", "40.00"}, // row 7
		[9]string{"", "03/04/2026", "Bill", long, "QBO case Shell", "", "", "60.00", "60.00"})   // row 8
	resp := testPlanHistory(t, testOpenSnapshot(), journal, bills)
	docs := testBills(t, resp)
	if len(docs) != 2 || docs[0].body["ref_no"] != "B-55" || docs[1].body["ref_no"] != nil {
		t.Fatalf("bills %+v; want ref_no B-55 on the first and none on the second", docs)
	}
	k := testKind(t, resp, api.KindUnpaidBills)
	if got := testRow(t, k, 8); got.Status != api.StatusReady || !strings.Contains(got.Detail, detailRefNo) {
		t.Errorf("row 8: %+v, want Ready with the detail %q", got, detailRefNo)
	}
	if got := testRow(t, k, 7).Detail; strings.Contains(got, detailRefNo) {
		t.Errorf("row 7: detail %q", got)
	}
}

// An account of Books with the name of a clearing account that is inactive:
// the rows that need it are Errors.
func TestPlanHistoryOpen_AClearingAccountThatCannotBeUsed(t *testing.T) {
	snap := testOpenSnapshot()
	snap.Accounts = append(snap.Accounts, api.SnapshotAccount{
		ID: "snapclearing001", FullName: clearingDetails[clearingBills].name, Type: "expense", Inactive: true,
	})
	journal := testJournal(t, testOpenBlock("1", "03/03/2026", "Bill", "B-55", "QBO case Shell", "40.00")...)
	bills := testUnpaidBills(t, "November 29, 2026",
		[9]string{testBucket},
		[9]string{"", "03/03/2026", "Bill", "B-55", "QBO case Shell", "", "", "40.00", "40.00"})
	resp := testPlanHistory(t, snap, journal, bills)
	if got := testRow(t, testKind(t, resp, api.KindUnpaidBills), 7); got.Status != api.StatusError || got.Reason == "" {
		t.Errorf("row 7: %+v, want an Error with the reason of the account", got)
	}
	if got := len(testBills(t, resp)); got != 0 {
		t.Errorf("%d bills on a clearing account that is inactive", got)
	}
}

// An entry of 1000 lines whose A/R line is split in part has 1001 lines.
func TestPlanHistoryOpen_ASplitOverTheLinesBound(t *testing.T) {
	block := [][9]string{
		{"1"},
		{"", "03/04/2026", "Invoice", "1002", "QBO case Marina", "", "QBO case Receivable", "9.99", ""},
	}
	for i := 0; i < 999; i++ {
		block = append(block, [9]string{"", "", "", "", "", "", "QBO case Sales", "", "0.01"})
	}
	block = append(block, [9]string{"Total for 1", "", "", "", "", "", "", "9.99", "9.99"})
	invoices := testOpenInvoices(t, "November 29, 2026",
		[8]string{testBucket},
		[8]string{"", "03/04/2026", "Invoice", "1002", "QBO case Marina", "", "", "5.00"})
	resp := testPlanHistory(t, testOpenSnapshot(), testJournal(t, block...), invoices)
	lines := "Books takes at most 1,000 lines in one entry; the transaction has 1001."
	testStatus(t, testKind(t, resp, api.KindHistory), 7, api.StatusError, lines)
	testStatus(t, testKind(t, resp, api.KindOpenInvoices), 7, api.StatusError, "The transaction Invoice 1002 · QBO case Marina has an error in the Journal: "+lines)
	// The one entry is the party entry of QBO case Marina (spec 10.4): its row
	// is 5.00 and its period line 9.99, so it opens at 4.99 credit.
	byID := testEntriesByID(t, resp)
	if e, ok := byID["ar-"+testMarina]; !ok || len(byID) != 1 || testNet(t, e.lines[0]) != -499 {
		t.Errorf("entries %v, want only the party entry of Marina", byID)
	}
	for _, g := range resp.Writes {
		if g.Kind != api.KindHistory {
			t.Errorf("a group of the kind %s", g.Kind)
		}
	}
}

// Spec 5.4: each side that has an Error row says that its clearing account can
// have a balance until the rows come in.
func TestPlanHistoryOpen_ANoteForErrorRows(t *testing.T) {
	invoices := testOpenInvoices(t, "November 29, 2026",
		[8]string{testBucket},
		[8]string{"", "03/04/2026", "Invoice", "1002", "QBO case Marina", "", "", "thirty"})
	bills := testUnpaidBills(t, "November 29, 2026",
		[9]string{testBucket},
		[9]string{"", "03/03/2026", "Bill", "", "QBO case Shell", "", "", "40.00", "forty"})
	resp := testPlanHistory(t, testOpenSnapshot(), testOpenJournal(t), invoices, bills)
	sides := []struct{ kind, label, account string }{
		{api.KindOpenInvoices, api.KindOpenInvoicesName, api.ClearingInvoicesName},
		{api.KindUnpaidBills, api.KindUnpaidBillsName, api.ClearingBillsName},
	}
	for _, s := range sides {
		if got := testKind(t, resp, s.kind).Errors; got != 1 {
			t.Errorf("%s: %d Errors, want 1", s.kind, got)
		}
		if got := testHasNote(resp, fmt.Sprintf(noteClearingBalanceF, s.label, s.account)); got != 1 {
			t.Errorf("%s: %d notes, want 1", s.kind, got)
		}
	}
}

// The real set. The numbers are from the files: 20 Invoice rows of 5,281.52
// and 5 Bill rows of 1,602.67; Invoice 1021 has 239.00 open of 459.00; the two
// bills of Whitcombe Assurance Groups share a key (QuickBooks ids 1 and 19) and
// the unpaid one is id 19; Invoice 1035 (id 119) and the bill of Kessler
// Timber (id 126) move stock too.
func TestPlanHistoryOpen_TheRealSet(t *testing.T) {
	resp := testRealPlanHistory(t, api.Snapshot{}, append(testHistorySet(t),
		testRealFile(t, api.KindInventoryHistory, "testdrive-inventory-valuation-detail.csv"),
		testRealFile(t, api.KindOpenInvoices, "testdrive-ar-aging-detail.csv"),
		testRealFile(t, api.KindUnpaidBills, "testdrive-ap-aging-detail.csv"))...)
	for kind, rows := range map[string]int{api.KindOpenInvoices: 20, api.KindUnpaidBills: 5, api.KindInventoryHistory: 16} {
		k := testKind(t, resp, kind)
		if got := testCounts(k); len(k.Rows) != rows || got["ready: "] != rows {
			t.Fatalf("%s: %d rows: %v; want %d Ready", kind, len(k.Rows), got, rows)
		}
	}
	if got := testCounts(testKind(t, resp, api.KindHistory)); got["ready: "] != 125 {
		t.Fatalf("history rows: %v; want 125 Ready", got)
	}
	if bal := testKind(t, resp, api.KindBalances); bal.Errors != 0 {
		t.Errorf("the Trial Balance check has %d Errors", bal.Errors)
	}
	if got := testRow(t, testKind(t, resp, api.KindOpenInvoices), 16).Detail; !strings.Contains(got, "Part paid in QuickBooks: 239.00 of 459.00 is open.") {
		t.Errorf("Invoice 1021: detail %q", got)
	}
	invoiceClearing := testClearingID(t, resp, api.ClearingInvoicesName)
	billClearing := testClearingID(t, resp, api.ClearingBillsName)
	var rates, amounts float64
	for _, d := range testInvoices(t, resp) {
		rates += d.lines[0]["rate"].(float64)
	}
	memos := map[string]bool{}
	for _, d := range testBills(t, resp) {
		amounts += d.lines[0]["amount"].(float64)
		memos[d.body["memo"].(string)] = true
	}
	if rates != 528152 || amounts != 160267 {
		t.Errorf("the invoices add up to %v and the bills to %v; want 528152 and 160267", rates, amounts)
	}
	if !memos["QuickBooks Bill [QB 19]"] || memos["QuickBooks Bill [QB 1]"] {
		t.Errorf("bill memos %v: the bill of Whitcombe Assurance Groups is transaction 19", memos)
	}
	// The entries: the clearing lines hold the same amounts, on the other side.
	flagged, both := 0, 0
	var debits, credits float64
	for _, e := range testHistoryEntries(t, resp) {
		_, open, stock, _ := historyTail(e.entry["memo"].(string))
		if open {
			flagged++
		}
		if open && stock {
			both++
		}
		for _, line := range e.lines {
			switch line["account"] {
			case invoiceClearing:
				debits += line["debit"].(float64)
			case billClearing:
				credits += line["credit"].(float64)
			}
		}
	}
	if flagged != 25 || debits != 528152 || credits != 160267 {
		t.Errorf("%d entries with the open flag, %v on the invoices clearing account and %v on the bills clearing account", flagged, debits, credits)
	}
	// Invoices 1035, 1036, 1037 and the bill of Kessler Timber.
	if both != 4 {
		t.Errorf("%d entries with both flags, want 4", both)
	}
}

// Spec 3.3.10: the party has no other source than its column, so a file whose
// party column is not mapped is refused at Plan.
func TestOpenKinds_PartyIsRequired(t *testing.T) {
	for _, c := range []struct {
		file File
		want string
	}{
		{testOpenInvoices(t, "November 29, 2026"), "A/R Aging Detail: Customer needs a column."},
		{testUnpaidBills(t, "November 29, 2026"), "A/P Aging Detail: Vendor needs a column."},
	} {
		c.file.Mapping["party"] = -1
		req := api.PlanRequest{Date: testCaseDate, History: true, HistoryStart: "2026-11-01", Files: []api.PlanFile{
			{Kind: c.file.Kind, Part: c.file.Name, Mapping: c.file.Mapping, DateFormat: c.file.DateFormat},
		}}
		if _, err := (Planner{NewID: testCounter()}).Plan(req, []File{c.file}); err == nil || err.Error() != c.want {
			t.Errorf("%s with no party column: Plan error %v, want %q", c.file.Kind, err, c.want)
		}
	}
}

// testOpenParty is the party and the open balance of a row.
type testOpenParty struct {
	party string
	open  int64
}

// testOpenParties reads each row of a case file with readOpenRow and answers
// them by Num; a duplicate Num fails the test.
func testOpenParties(t *testing.T, kind, name string, side *openSide) map[string]testOpenParty {
	t.Helper()
	s, err := readSheet(testFile(t, kind, name, fileBytes(t, testCasesDir, name), nil))
	if err != nil {
		t.Fatal(err)
	}
	r := newRun(api.PlanRequest{Date: testCaseDate}, testCounter(), map[string]sheet{kind: s})
	out := map[string]testOpenParty{}
	for _, row := range s.table.Rows {
		o := readOpenRow(r, side, s, row)
		if _, dup := out[o.number]; dup {
			t.Fatalf("%s: a second row has the Num %q; a merge would hide a row", name, o.number)
		}
		out[o.number] = testOpenParty{party: o.party, open: o.open}
	}
	return out
}

// The party of an A/R Aging Detail row is its Customer full name cell; the
// aging bucket over it is no party. The parties and the open balances are
// those that the old layouts' groups gave (TestGroupPaths_AParentWithItsOwnRows,
// TestGroupPaths_ASubsNameOfALaterGroup).
func TestOpenRows_PartyFromNameColumn(t *testing.T) {
	got := testOpenParties(t, api.KindOpenInvoices, "case-open-invoices-groups.csv", openInvoicesSide)
	maps.Copy(got, testOpenParties(t, api.KindOpenInvoices, "case-open-invoices-groups-sub-name.csv", openInvoicesSide))
	want := map[string]testOpenParty{
		"2001": {"Parent Co", 1000},
		"2002": {"Parent Co:Branch", 2000},
		"2003": {"Parent Co:Parent Co", 3000},
		"2004": {"Solo", 4000},
		"2005": {"Roofers with sub-contractors", 5000},
		"2006": {"Last", 6000},
		"3001": {"Roofers", 1000},
		"3002": {"", 2000},
		"3003": {"Roofers with sub-contractors", 3000},
		"3004": {"", 4000},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
	for number, row := range got {
		if row.party == "Current" || row.party == "1 - 30 days past due" {
			t.Errorf("row %s: the bucket %q is the party", number, row.party)
		}
	}

	invoices := testOpenParties(t, api.KindOpenInvoices, "case-history-open-invoices.csv", openInvoicesSide)
	if want := (map[string]testOpenParty{"9101": {"QBO hist Customer", 12000}}); !reflect.DeepEqual(invoices, want) {
		t.Errorf("invoices = %v, want %v", invoices, want)
	}
	bills := testOpenParties(t, api.KindUnpaidBills, "case-history-unpaid-bills.csv", unpaidBillsSide)
	if want := (map[string]testOpenParty{"": {"QBO hist Vendor", 8000}}); !reflect.DeepEqual(bills, want) {
		t.Errorf("bills = %v, want %v", bills, want)
	}
}

// The case files of a Desktop key that is not one transaction (spec 7.7):
// each aging row has no Num, so its key holds two Journal transactions.
const (
	testKeyLists    = "case-key-lists.iif"
	testKeyJournal  = "case-key-journal.csv"
	testKeyBills    = "case-key-ap-aging.csv"
	testKeyInvoices = "case-key-ar-aging.csv"
	testKeyStart    = "2026-11-01"
	// The first row of Trans # 901 in the Journal, and the rows of the aging
	// files.
	testKeyRowFirstReceipt = 2
	testKeyRowReceipt      = 3
	testKeyRowBill1        = 4
	testKeyRowBill2        = 5
	testKeyRowInvoice      = 3
)

// testPlanKeyCase plans the four case files of a Desktop key, with no
// balances file.
func testPlanKeyCase(t *testing.T) api.PlanResponse {
	t.Helper()
	return testPlanHistoryFrom(t, testKeyStart, testDesktopDate, api.Snapshot{},
		testListsFile(testKeyLists, fileBytes(t, testDesktopCasesDir, testKeyLists)),
		testDHReport(t, api.KindHistory, testKeyJournal),
		testDHReport(t, api.KindOpenInvoices, testKeyInvoices),
		testDHReport(t, api.KindUnpaidBills, testKeyBills))
}

// testKeyOpen is true for an entry whose memo tail has the open flag.
func testKeyOpen(t *testing.T, e testEntry) bool {
	t.Helper()
	_, open, _, _ := historyTail(testText(e.entry["memo"]))
	return open
}

// testKeyClearing is the clearing account of the bills: the account of the
// line of the Item Receipt's bill.
func testKeyClearing(t *testing.T, resp api.PlanResponse) string {
	t.Helper()
	line := testDocCreate(t, resp, api.KindUnpaidBills, "books_bill_lines", testKeyRowReceipt)
	return testText(line["account"])
}

// testKeyNoClearing fails the test when an entry has a line on the account.
func testKeyNoClearing(t *testing.T, e testEntry, tail, clearing string) {
	t.Helper()
	if testKeyOpen(t, e) {
		t.Errorf("entry %s has the open flag: %v", tail, e.entry)
	}
	for _, l := range e.lines {
		if l["account"] == clearing {
			t.Errorf("entry %s: line %v is on the clearing account", tail, l)
		}
	}
}

func TestOpenKey_TakesTheTransactionOfTheOpenBalance(t *testing.T) {
	resp := testPlanKeyCase(t)
	testStatus(t, testKind(t, resp, api.KindUnpaidBills), testKeyRowReceipt, api.StatusReady, "")
	bill := testDocCreate(t, resp, api.KindUnpaidBills, "books_bills", testKeyRowReceipt)
	if want := "QuickBooks Item Receipt [QB 902]"; bill["memo"] != want {
		t.Errorf("bill of the Item Receipt: memo %v, want %q", bill["memo"], want)
	}
	clearing := testKeyClearing(t, resp)
	entries := testEntriesByTail(t, resp)
	taken := testEntryOf(t, entries, "902", 2)
	if !testKeyOpen(t, taken) {
		t.Errorf("entry 902 has no open flag: %v", taken.entry)
	}
	moved := false
	for _, l := range taken.lines {
		if l["account"] == clearing && testCents(t, l, "credit") == 27120 && testCents(t, l, "debit") == 0 {
			moved = true
		}
	}
	if !moved {
		t.Errorf("entry 902: lines %v, want the A/P 271.20 on the clearing account %s", taken.lines, clearing)
	}
	// Trans # 901 has only 0.00 lines: it stays the Journal row that writes
	// nothing, not the row's transaction.
	testStatus(t, testKind(t, resp, api.KindHistory), testKeyRowFirstReceipt, api.StatusSkipped, reasonNoAmounts)
	if e, ok := entries["901"]; ok {
		t.Errorf("entry 901 is written: %v", e.entry)
	}
}

func TestOpenKey_TwoFitIsAnError(t *testing.T) {
	resp := testPlanKeyCase(t)
	bills := testKind(t, resp, api.KindUnpaidBills)
	want := fmt.Sprintf(msgOpenKeyManyF, 2, "Bill · Key case Vendor B", "2026-11-03", "50.00")
	for _, row := range []int{testKeyRowBill1, testKeyRowBill2} {
		testStatus(t, bills, row, api.StatusError, want)
	}
	clearing := testKeyClearing(t, resp)
	entries := testEntriesByTail(t, resp)
	for _, tail := range []string{"903", "904"} {
		testKeyNoClearing(t, testEntryOf(t, entries, tail, 2), tail, clearing)
	}
}

func TestOpenKey_NoneFitIsAnError(t *testing.T) {
	resp := testPlanKeyCase(t)
	want := fmt.Sprintf(msgOpenKeyNoneF, "Invoice · Key case Customer", "2026-11-04", "Accounts receivable", "100.00")
	testStatus(t, testKind(t, resp, api.KindOpenInvoices), testKeyRowInvoice, api.StatusError, want)
	entries := testEntriesByTail(t, resp)
	for _, tail := range []string{"905", "906"} {
		if e := testEntryOf(t, entries, tail, 2); testKeyOpen(t, e) || len(e.lines) != 2 {
			t.Errorf("entry %s: %v with lines %v, want its two lines and no open flag", tail, e.entry, e.lines)
		}
	}
}

// A row with an Amount keeps the rule of the full history design 7.1: the
// first transaction of the key whose amount is the row's Amount, even when a
// second one has the same amount (the Online case set, with a second invoice
// 9101 ahead of the first).
func TestOpenKey_RowWithAmountKeepsTheOldRule(t *testing.T) {
	files := testCaseHistorySet(t)
	for i, f := range files {
		if f.Kind != api.KindHistory {
			continue
		}
		text := string(f.Data)
		block := "9010,,,,,,,,\n" +
			",11/04/2026,Invoice,9101,QBO hist Customer,,QBO hist Receivable,120.00,\n" +
			",11/04/2026,Invoice,9101,QBO hist Customer,QBO hist service,QBO hist Sales,,120.00\n" +
			"Total for 9010,,,,,,,$120.00,$120.00\n"
		if !strings.Contains(text, "9003,,,,,,,,\n") {
			t.Fatal("the case Journal has no transaction 9003")
		}
		text = strings.Replace(text, "9003,,,,,,,,\n", block+"9003,,,,,,,,\n", 1)
		text = strings.Replace(text, `"$1,730.00","$1,730.00"`, `"$1,850.00","$1,850.00"`, 1)
		files[i] = testFile(t, f.Kind, f.Name, []byte(text), nil)
	}
	resp := testPlanHistory(t, api.Snapshot{}, files...)
	invoices := testKind(t, resp, api.KindOpenInvoices)
	testStatus(t, invoices, 7, api.StatusReady, "")
	docs := testInvoices(t, resp)
	if len(docs) != 1 || docs[0].body["memo"] != "QuickBooks Invoice 9101 [QB 9010]" {
		t.Fatalf("invoices: %+v, want the one of transaction 9010", docs)
	}
	byID := testEntriesByID(t, resp)
	if _, open, _, _ := historyTail(testText(byID["9003"].entry["memo"])); open {
		t.Errorf("the entry of transaction 9003 has the open flag: %v", byID["9003"].entry)
	}
}
