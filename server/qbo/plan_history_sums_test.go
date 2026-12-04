package qbo

import (
	"fmt"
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
// a deposit with no open row, and a bill of V of 90.00.
func testSumsJournal(t *testing.T) File {
	t.Helper()
	return testJournal(t, testBlocks(
		testInvoiceTxn("1", "04/01/2026", "1001", "A", "700.00"),
		testMoveBlock("2", "04/02/2026", "Deposit", "QBO case Checking", "QBO case Sales", "10.00"),
		testOpenBlock("3", "05/01/2026", "Bill", "B1", "V", "90.00"),
	)...)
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
	first := testPlanSums(t, testSumsJournal(t), testSumsInvoices(t), testSumsBills(t), testSumsBalances(t, "0.00"))
	if _, ok := testEntriesByID(t, first)["1"]; ok {
		t.Fatal("the first run writes the invoice's transaction")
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
	resp := testPlanFiscalIDs(t, newID, testPartiesStart, 3, true, snap,
		testSumsJournal(t), testSumsInvoices(t), testSumsBills(t), testSumsBalances(t, "758.05"))
	testNoSumError(t, "the second run", resp)
	testWantRow(t, resp, testSumInvoiceName, api.StatusReady, "")
	e, ok := testEntriesByID(t, resp)["1"]
	if !ok || !strings.HasSuffix(e.entry["memo"].(string), historyTailText("1", historyFlagOpen)) {
		t.Errorf("the invoice's transaction: %v (found %v), want the memo tail %q", e.entry, ok, historyTailText("1", historyFlagOpen))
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
