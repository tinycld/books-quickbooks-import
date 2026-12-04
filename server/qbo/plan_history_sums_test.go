package qbo

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The check of the open item reports against the Trial Balance (spec 5.4.2):
// the A/R (A/P) Aging Detail adds to the Trial Balance's Accounts receivable
// (payable), or the party entries and the opening balance entry are not
// written, and the transactions of the file's rows are held back.

// testPlanSums plans a history from testPartiesStart through testOpeningDate,
// with fiscal month 3: the history start is the first day of the fiscal year.
func testPlanSums(t *testing.T, files ...File) api.PlanResponse {
	t.Helper()
	return testPlanFiscal(t, testPartiesStart, 3, true, testPartySnapshot(), files...)
}

// testSumText is the sum Error of a side.
func testSumText(report, file, balances, label string) string {
	return fmt.Sprintf(msgReportSumF, report, file, balances, label, testOpeningDate)
}

// testNoSumError fails when a row of the plan has a sum Error.
func testNoSumError(t *testing.T, label string, resp api.PlanResponse) {
	t.Helper()
	for _, k := range resp.Kinds {
		for _, row := range k.Rows {
			if strings.Contains(row.Reason, " report adds to ") {
				t.Errorf("%s: %s row %d (%s): %q", label, k.Kind, row.Row, row.Name, row.Reason)
			}
		}
	}
}

// testSumsJournal is the period of the sum cases: an invoice of A of 700.00,
// a deposit with no open row, and a bill of V of 90.00, then the blocks
// given.
func testSumsJournal(t *testing.T, extra ...[][9]string) File {
	t.Helper()
	blocks := append([][][9]string{
		testInvoiceTxn("1", "04/01/2026", "1001", "A", "700.00"),
		testMoveBlock("2", "04/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "10.00"),
		testOpenBlock("3", "05/01/2026", "Bill", "B1", "V", "90.00"),
	}, extra...)
	return testJournal(t, testBlocks(blocks...)...)
}

// testSumsPayment is a payment of A in the period of 41.95 on its invoice 900
// of 100.00, dated before the history start, which stays open at 58.05. It
// comes before invoice 1001, so no line of the period is its target.
func testSumsPayment() [][9]string {
	return testPaymentTxn("4", "03/15/2026", "", "A", "41.95")
}

const testSumPaymentName = "Payment · A"

// testNoClearingNote fails when the plan has the clearing note of the A/R
// side: nothing of that side moves to its clearing account.
func testNoClearingNote(t *testing.T, label string, resp api.PlanResponse) {
	t.Helper()
	if got := testHasNote(resp, fmt.Sprintf(noteClearingBalanceF, api.KindOpenInvoicesName, api.ClearingInvoicesName)); got != 0 {
		t.Errorf("%s: %d clearing notes of the A/R side, want none", label, got)
	}
}

// testSumsInvoices is the A/R Aging Detail of the sum cases: the invoice of
// the period, open in whole, and one of A before the history start.
func testSumsInvoices(t *testing.T) File {
	t.Helper()
	return testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "04/01/2026", "Invoice", "1001", "A", "", "", "700.00"}, // row 6
		[8]string{"", "02/01/2026", "Invoice", "900", "A", "", "", "58.05"},   // row 7
	)
}

// testSumsBills is the A/P Aging Detail of the sum cases: the bill of the
// period, open in whole.
func testSumsBills(t *testing.T) File {
	t.Helper()
	return testUnpaidBills(t, testOpeningAsOf,
		[9]string{"", "05/01/2026", "Bill", "B1", "V", "", "", "90.00", "90.00"}) // row 6
}

// testSumsBalances is the Trial Balance of the sum cases with the Accounts
// receivable debit given.
func testSumsBalances(t *testing.T, receivable string) File {
	t.Helper()
	return testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Receivable", receivable, ""}, // row 6
		[3]string{"QBO case Checking", "10.00", ""},      // row 7
		[3]string{"QBO case Sales", "", "710.00"},        // row 8
		[3]string{"QBO case Van:Fuel", "90.00", ""},      // row 9
		[3]string{"QBO case Payable", "", "90.00"},       // row 10
	)
}

const (
	testSumInvoiceName = "Invoice 1001 · A"
	testSumBillName    = "Bill B1 · V"
	testSumDepositName = "Deposit"
)

func TestReportSums_Differs(t *testing.T) {
	resp := testPlanSums(t, testSumsJournal(t), testSumsInvoices(t), testSumsBills(t), testSumsBalances(t, "0.00"))
	want := "The A/R Aging Detail report adds to 758.05, and the Trial Balance has 0.00 on Accounts receivable. Export both as of 2026-11-30, and the Trial Balance on accrual basis."
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, want)
	testEveryRow(t, testKind(t, resp, api.KindOpenInvoices), api.StatusError, want)
	testNoOpeningEntry(t, resp)
	for id := range testPartyEntries(t, resp) {
		if strings.HasPrefix(id, "ar-") {
			t.Errorf("a party entry of the A/R side: [QB %s]", id)
		}
	}
	// The invoice's transaction is held back: the Error, and no write.
	testWantRow(t, resp, testSumInvoiceName, api.StatusError, want)
	if _, ok := testEntriesByID(t, resp)["1"]; ok {
		t.Error("the invoice's transaction is written")
	}
	if got := len(testInvoices(t, resp)); got != 0 {
		t.Errorf("%d invoices, want none", got)
	}
	testWantRow(t, resp, testSumDepositName, api.StatusReady, "")
	testNoClearingNote(t, "a sum side", resp)
	// The A/P side agrees: 90.00 and 90.00 credit.
	b := testKind(t, resp, api.KindUnpaidBills)
	testStatus(t, b, 6, api.StatusReady, "")
	testWantRow(t, resp, testSumBillName, api.StatusReady, "")
	if got := len(testBills(t, resp)); got != 1 {
		t.Errorf("%d bills, want 1", got)
	}

	// A transaction that Books holds stays Skipped as existing.
	snap := testPartySnapshot()
	snap.HistoryEntries = []api.HistoryEntryRef{{ID: "snapentry000001", Number: "JE-1", Memo: "QuickBooks Invoice 1001 [QB 1]", Status: "posted"}}
	resp = testPlanFiscal(t, testPartiesStart, 3, true, snap, testSumsJournal(t), testSumsInvoices(t), testSumsBills(t), testSumsBalances(t, "0.00"))
	testWantRow(t, resp, testSumInvoiceName, api.StatusSkipped, reasonExists)
	testEveryRow(t, testKind(t, resp, api.KindOpenInvoices), api.StatusError, want)
}

func TestReportSums_Agrees(t *testing.T) {
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "01/10/2026", "Invoice", "901", "A", "", "", "100.00"}, // row 6
		[8]string{"", "01/20/2026", "Invoice", "902", "B", "", "", "50.00"},  // row 7
	)
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Checking", "10.00", ""},
		[3]string{"QBO case Sales", "", "10.00"},
		[3]string{"QBO case Receivable", "120.00", ""},
		[3]string{"QBO case Receivable 2", "30.00", ""},
	)
	resp := testPlanSums(t, testEarlyJournal(t), invoices, balances)
	testNoSumError(t, "two A/R accounts", resp)
	k := testKind(t, resp, api.KindOpenInvoices)
	testStatus(t, k, 6, api.StatusReady, "")
	testStatus(t, k, 7, api.StatusReady, "")

	bills := testUnpaidBills(t, testOpeningAsOf,
		[9]string{"", "01/10/2026", "Bill", "B-1", "V", "", "", "90.00", "90.00"}) // row 6
	payable := func(debit, credit string) File {
		return testBalancesFile(t, testOpeningAsOf,
			[3]string{"QBO case Checking", "10.00", ""},
			[3]string{"QBO case Sales", "", "10.00"},
			[3]string{"QBO case Payable", debit, credit},
		)
	}
	resp = testPlanSums(t, testEarlyJournal(t), bills, payable("", "90.00"))
	testNoSumError(t, "A/P 90.00 credit", resp)
	testStatus(t, testKind(t, resp, api.KindUnpaidBills), 6, api.StatusReady, "")

	resp = testPlanSums(t, testEarlyJournal(t), bills, payable("90.00", ""))
	want := testSumText("A/P Aging Detail", "90.00", "-90.00", "Accounts payable")
	testEveryRow(t, testKind(t, resp, api.KindUnpaidBills), api.StatusError, want)
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, want)
}

func TestReportSums_WhatCounts(t *testing.T) {
	balances := func(receivable string) File {
		return testBalancesFile(t, testOpeningAsOf,
			[3]string{"QBO case Checking", "10.00", ""},
			[3]string{"QBO case Sales", "", "10.00"},
			[3]string{"QBO case Receivable", receivable, ""},
		)
	}
	// (a) Every type counts: a payment below 0 beside an invoice.
	invoices := testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "01/10/2026", "Invoice", "901", "A", "", "", "150.00"}, // row 6
		[8]string{"", "01/20/2026", "Payment", "", "A", "", "", "-50.00"},    // row 7
	)
	resp := testPlanSums(t, testEarlyJournal(t), invoices, balances("100.00"))
	testNoSumError(t, "(a)", resp)

	// (b) A cell that is no amount counts 0, and the row keeps its own Error.
	invoices = testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "01/10/2026", "Invoice", "901", "A", "", "", "100.00"}, // row 6
		[8]string{"", "01/20/2026", "Invoice", "902", "B", "", "", "abc"},    // row 7
	)
	resp = testPlanSums(t, testEarlyJournal(t), invoices, balances("100.00"))
	testNoSumError(t, "(b)", resp)
	testStatus(t, testKind(t, resp, api.KindOpenInvoices), 7, api.StatusError, msgOpenAmount)

	// (c) A row after the Starting date counts: the file is not as of that day.
	invoices = testOpenInvoices(t, testOpeningAsOf,
		[8]string{"", "01/10/2026", "Invoice", "901", "A", "", "", "100.00"}, // row 6
		[8]string{"", "12/05/2026", "Invoice", "903", "A", "", "", "40.00"},  // row 7
	)
	resp = testPlanSums(t, testEarlyJournal(t), invoices, balances("100.00"))
	want := testSumText("A/R Aging Detail", "140.00", "100.00", "Accounts receivable")
	testEveryRow(t, testKind(t, resp, api.KindOpenInvoices), api.StatusError, want)
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, want)
}

func TestReportSums_SecondRunBringsThemTogether(t *testing.T) {
	want := testSumText("A/R Aging Detail", "758.05", "0.00", "Accounts receivable")
	journal := testSumsJournal(t, testSumsPayment())
	first := testPlanSums(t, journal, testSumsInvoices(t), testSumsBills(t), testSumsBalances(t, "0.00"))
	if _, ok := testEntriesByID(t, first)["1"]; ok {
		t.Fatal("the first run writes the invoice's transaction")
	}
	// The payment of A would settle the line of A's party entry once the
	// report is corrected (history spec 13): it waits for it.
	testWantRow(t, first, testSumPaymentName, api.StatusError, want)
	if _, ok := testEntriesByID(t, first)["4"]; ok {
		t.Fatal("the first run writes the payment of A")
	}
	n := 0
	newID := func() string {
		n++
		return fmt.Sprintf("nx%013d", n)
	}
	snap := testEarlySnapshotAfter(t, testPartySnapshot(), first)
	if snap.OpeningBalanceID != "" {
		t.Fatalf("the first run writes an opening balance entry %s", snap.OpeningBalanceID)
	}
	// The corrected Trial Balance: Accounts receivable at the report's sum,
	// and Checking 100.00 above the period's 51.95, so the opening balance
	// entry has a line.
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Receivable", "758.05", ""}, // row 6
		[3]string{"QBO case Checking", "151.95", ""},   // row 7
		[3]string{"QBO case Sales", "", "710.00"},      // row 8
		[3]string{"QBO case Van:Fuel", "90.00", ""},    // row 9
		[3]string{"QBO case Payable", "", "90.00"},     // row 10
	)
	resp := testPlanFiscalIDs(t, newID, testPartiesStart, 3, true, snap,
		journal, testSumsInvoices(t), testSumsBills(t), balances)
	testNoSumError(t, "the second run", resp)
	testWantRow(t, resp, testSumInvoiceName, api.StatusReady, "")
	byID := testEntriesByID(t, resp)
	e, ok := byID["1"]
	if !ok || !strings.HasSuffix(e.entry["memo"].(string), historyTailText("1", historyFlagOpen)) {
		t.Errorf("the invoice's transaction: %v (found %v), want the memo tail %q", e.entry, ok, historyTailText("1", historyFlagOpen))
	}
	// A's party entry: open 758.05 less the period's 658.05 is 100.00, of
	// which 58.05 is the clearing line of invoice 900 and 41.95 the party
	// line, which the payment settles.
	party, payment := byID["ar-"+testPartyA].lines, byID["4"].lines
	if len(party) != 3 || len(payment) != 2 {
		t.Fatalf("lines: party %v, payment %v", party, payment)
	}
	testPartyLine(t, party[0], testReceivable, 4195, "customer", testPartyA)
	testWantRow(t, resp, testSumPaymentName, api.StatusReady, "")
	if payment[1]["settles"] == nil || payment[1]["settles"] != party[0]["id"] {
		t.Errorf("the payment's A/R line settles %v, want the party line %v", payment[1]["settles"], party[0]["id"])
	}
	if got, want := testOpeningNetsOn(t, resp, testPartiesDay), map[string]int64{testChecking: 10000, testOBE: -10000}; !reflect.DeepEqual(got, want) {
		t.Errorf("the opening balance entry %v, want %v", got, want)
	}
	k := testKind(t, resp, api.KindOpenInvoices)
	testStatus(t, k, 6, api.StatusReady, "")
	testStatus(t, k, 7, api.StatusReady, "")
	void := strings.SplitN(msgVoidEntryF, "%s", 2)[0]
	for _, kind := range resp.Kinds {
		for _, row := range kind.Rows {
			if strings.HasPrefix(row.Reason, void) {
				t.Errorf("%s row %d (%s): %q", kind.Kind, row.Row, row.Name, row.Reason)
			}
		}
	}
}

func TestReportSums_NoCheck(t *testing.T) {
	// No Trial Balance: no check, and the rows keep their statuses.
	resp := testPlanSums(t, testSumsJournal(t), testSumsInvoices(t), testSumsBills(t))
	testNoSumError(t, "no Trial Balance", resp)
	k := testKind(t, resp, api.KindOpenInvoices)
	testStatus(t, k, 6, api.StatusReady, "")
	testStatus(t, k, 7, api.StatusReady, "")

	// A Trial Balance and no A/R Aging Detail file.
	resp = testPlanSums(t, testSumsJournal(t), testSumsBills(t), testSumsBalances(t, "0.00"))
	testNoSumError(t, "no A/R Aging Detail", resp)

	// An A/R Aging Detail as of another day: its own Error only.
	other := testOpenInvoices(t, "November 29, 2026",
		[8]string{"", "04/01/2026", "Invoice", "1001", "A", "", "", "700.00"}) // row 6
	resp = testPlanSums(t, testSumsJournal(t), other, testSumsBills(t), testSumsBalances(t, "0.00"))
	testNoSumError(t, "A/R Aging Detail of another day", resp)
	testEveryRow(t, testKind(t, resp, api.KindOpenInvoices), api.StatusError, fmt.Sprintf(msgAsOfF, "2026-11-29", testOpeningDate))

	// A Trial Balance as of another day: its own Error only.
	balances := testBalancesFile(t, "November 29, 2026",
		[3]string{"QBO case Receivable", "0.00", ""},
		[3]string{"QBO case Payable", "", "90.00"})
	resp = testPlanSums(t, testSumsJournal(t), testSumsInvoices(t), testSumsBills(t), balances)
	testNoSumError(t, "Trial Balance of another day", resp)
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, fmt.Sprintf(msgAsOfF, "2026-11-29", testOpeningDate))

	// A Trial Balance row with an Error of its own: no sum hides it.
	balances = testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Receivable", "0.00", ""}, // row 6
		[3]string{"Nope", "5.00", ""},                // row 7
		[3]string{"QBO case Payable", "", "90.00"})   // row 8
	resp = testPlanSums(t, testSumsJournal(t), testSumsInvoices(t), testSumsBills(t), balances)
	testNoSumError(t, "a row Nope", resp)
	testStatus(t, testKind(t, resp, api.KindBalances), 7, api.StatusError, "No account named Nope.")
}

// A side with the as-of Error has no party entries either (Task 15 rule 1):
// a payment of a party with documents before the history start waits for
// the corrected file, as on a side with a sum problem. A party with no
// opening and no such rows has no entry to wait for.
func TestReportSums_AsOfHoldsThePayments(t *testing.T) {
	journal := testSumsJournal(t, testSumsPayment(),
		testInvoiceTxn("5", "07/01/2026", "2001", "B", "50.00"),
		testPaymentTxn("6", "07/15/2026", "", "B", "50.00"))
	other := testOpenInvoices(t, "November 29, 2026",
		[8]string{"", "04/01/2026", "Invoice", "1001", "A", "", "", "700.00"}, // row 6
		[8]string{"", "02/01/2026", "Invoice", "900", "A", "", "", "58.05"},   // row 7
	)
	resp := testPlanSums(t, journal, other, testSumsBills(t))
	asOf := fmt.Sprintf(msgAsOfF, "2026-11-29", testOpeningDate)
	testEveryRow(t, testKind(t, resp, api.KindOpenInvoices), api.StatusError, asOf)
	testWantRow(t, resp, testSumPaymentName, api.StatusError, asOf)
	byID := testEntriesByID(t, resp)
	if _, ok := byID["4"]; ok {
		t.Error("the payment of A is written")
	}
	testWantRow(t, resp, "Payment · B", api.StatusReady, "")
	if _, ok := byID["6"]; !ok {
		t.Error("the payment of B is not written")
	}
	testNoClearingNote(t, "an as-of side", resp)
}

// A Trial Balance row whose own Error shows once the entry is planned (an
// inactive account whose line would not be 0) keeps it under the sum Error.
func TestReportSums_InactiveRowKeepsItsError(t *testing.T) {
	snap := testPartySnapshot()
	snap.Accounts = append(snap.Accounts, api.SnapshotAccount{
		ID: "snapoldbank0001", FullName: "QBO case Old Bank", Type: "bank", DetailType: "checking", Inactive: true,
	})
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Receivable", "0.00", ""}, // row 6
		[3]string{"QBO case Checking", "10.00", ""},  // row 7
		[3]string{"QBO case Sales", "", "710.00"},    // row 8
		[3]string{"QBO case Old Bank", "5.00", ""},   // row 9
	)
	resp := testPlanFiscal(t, testPartiesStart, 3, true, snap, testSumsJournal(t), testSumsInvoices(t), balances)
	want := testSumText("A/R Aging Detail", "758.05", "0.00", "Accounts receivable")
	k := testKind(t, resp, api.KindBalances)
	for _, row := range []int{6, 7, 8} {
		testStatus(t, k, row, api.StatusError, want)
	}
	testStatus(t, k, 9, api.StatusError, fmt.Sprintf(msgInactiveF, "QBO case Old Bank"))
	testEveryRow(t, testKind(t, resp, api.KindOpenInvoices), api.StatusError, want)
}

func TestReportSums_BothSides(t *testing.T) {
	balances := testBalancesFile(t, testOpeningAsOf,
		[3]string{"QBO case Receivable", "0.00", ""},
		[3]string{"QBO case Payable", "", "0.00"})
	resp := testPlanSums(t, testSumsJournal(t), testSumsInvoices(t), testSumsBills(t), balances)
	ar := testSumText("A/R Aging Detail", "758.05", "0.00", "Accounts receivable")
	ap := testSumText("A/P Aging Detail", "90.00", "0.00", "Accounts payable")
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, ar)
	testEveryRow(t, testKind(t, resp, api.KindOpenInvoices), api.StatusError, ar)
	testEveryRow(t, testKind(t, resp, api.KindUnpaidBills), api.StatusError, ap)
	testWantRow(t, resp, testSumBillName, api.StatusError, ap)
	if got := len(testBills(t, resp)); got != 0 {
		t.Errorf("%d bills, want none", got)
	}
}
