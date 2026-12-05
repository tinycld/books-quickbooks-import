package qbo

import (
	"maps"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// caseHistoryFiles is the hand-built full history of tests/fixtures/qbo-cases,
// which the e2e spec imports (tests/e2e/qbo-cutover-import-run.spec.ts). Each
// of its names starts with "QBO hist", so no record of it meets a record of the
// real set.
var caseHistoryFiles = []struct{ kind, name string }{
	{api.KindAccounts, "case-history-accounts.csv"},
	{api.KindCustomers, "case-history-customers.csv"},
	{api.KindVendors, "case-history-vendors.csv"},
	{api.KindProducts, "case-history-products.csv"},
	{api.KindHistory, "case-history-journal.csv"},
	{api.KindInventoryHistory, "case-history-inventory-detail.csv"},
	{api.KindOpenInvoices, "case-history-open-invoices.csv"},
	{api.KindUnpaidBills, "case-history-unpaid-bills.csv"},
}

func testCaseHistorySet(t *testing.T) []File {
	t.Helper()
	var files []File
	for _, f := range caseHistoryFiles {
		files = append(files, testFile(t, f.kind, f.name, fileBytes(t, testCasesDir, f.name), nil))
	}
	return files
}

// The screen gives a file no kind: the server must know each one by its
// headings.
func TestCaseHistory_EachFileIsRecognised(t *testing.T) {
	for _, f := range caseHistoryFiles {
		got := Inspect(f.name, fileBytes(t, testCasesDir, f.name), "")
		if got.Kind != f.kind || got.Problem != "" {
			t.Errorf("%s: kind %q, problem %q; want kind %q and no problem", f.name, got.Kind, got.Problem, f.kind)
		}
	}
}

// The counts that the e2e spec reads on the Review step.
func TestCaseHistory_Plan(t *testing.T) {
	resp := testPlanHistory(t, api.Snapshot{}, testCaseHistorySet(t)...)
	want := []struct {
		kind                   string
		ready, skipped, errors int
	}{
		{api.KindAccounts, 7, 0, 0},
		{api.KindCustomers, 1, 0, 0},
		{api.KindVendors, 1, 0, 0},
		{api.KindProducts, 1, 0, 0},
		{api.KindHistory, 8, 1, 0},
		{api.KindInventoryHistory, 1, 0, 0},
		{api.KindOpenInvoices, 1, 0, 0},
		{api.KindUnpaidBills, 1, 0, 0},
	}
	for _, w := range want {
		k := testKind(t, resp, w.kind)
		if k.Ready != w.ready || k.Skipped != w.skipped || k.Errors != w.errors {
			t.Errorf("%s: %d ready, %d skipped, %d errors; want %d, %d, %d\nrows: %v",
				w.kind, k.Ready, k.Skipped, k.Errors, w.ready, w.skipped, w.errors, testCounts(k))
		}
	}
	history := testKind(t, resp, api.KindHistory)
	if got := testCounts(history)[api.StatusSkipped+": "+reasonAfterStart]; got != 1 {
		t.Errorf("history rows after the starting date = %d, want 1\nrows: %v", got, testCounts(history))
	}
}

// One record of each document kind is created, and eight journal entries.
func TestCaseHistory_Creates(t *testing.T) {
	resp := testPlanHistory(t, api.Snapshot{}, testCaseHistorySet(t)...)
	creates := map[string]int{}
	for _, group := range resp.Writes {
		for _, w := range group.Writes {
			if w.Op == api.OpCreate {
				creates[w.Collection]++
			}
		}
	}
	// Ten accounts: the seven of the file and the three clearing accounts (the
	// inventory, invoice and bill records each name one). Two products: the
	// Pump and "QuickBooks open balance". Eight entries (9001 to 9004 and 9006
	// to 9009; 9005 is after the starting date) of two lines each.
	want := map[string]int{
		"books_accounts":                   10,
		"books_customers":                  1,
		"books_vendors":                    1,
		"books_products":                   2,
		"books_journal_entries":            8,
		"books_journal_lines":              16,
		"books_inventory_adjustments":      1,
		"books_inventory_adjustment_lines": 1,
		"books_invoices":                   1,
		"books_invoice_lines":              1,
		"books_bills":                      1,
		"books_bill_lines":                 1,
	}
	if !maps.Equal(creates, want) {
		t.Errorf("creates by collection = %v, want %v", creates, want)
	}
}

func historyCaseText(b map[string]any, key string) string {
	s, _ := b[key].(string)
	return s
}

func historyCaseAmount(b map[string]any, key string) float64 {
	n, _ := b[key].(float64)
	return n
}

// The two pairs of the set are invoice 9103 and its payment (17500) and bill
// 9008 and its payment (6000). Invoice 9101 and bill 9004 are open, so their
// lines go to the clearing account and settle nothing.
func TestCaseHistory_EachPaymentSettlesItsInvoiceOrBill(t *testing.T) {
	resp := testPlanHistory(t, api.Snapshot{}, testCaseHistorySet(t)...)
	lines := testLineWrites(t, resp)
	var settling []int
	for i, l := range lines {
		if historyCaseText(l, "settles") != "" {
			settling = append(settling, i)
		}
	}
	if len(lines) != 16 || len(settling) != 2 {
		t.Fatalf("%d lines, %d with settles; want 16 and 2\nlines: %v", len(lines), len(settling), lines)
	}
	wants := []struct {
		party, side, target string
		amount              float64
	}{
		{"customer", "credit", "debit", 17500},
		{"vendor", "debit", "credit", 6000},
	}
	for _, w := range wants {
		var found bool
		for _, i := range settling {
			s := lines[i]
			if historyCaseText(s, w.party) == "" || historyCaseAmount(s, w.side) != w.amount {
				continue
			}
			found = true
			var target map[string]any
			for _, earlier := range lines[:i] {
				if earlier["id"] == s["settles"] {
					target = earlier
				}
			}
			if target == nil {
				t.Errorf("%s line settles %v, which is no earlier line write", w.party, s["settles"])
				continue
			}
			if historyCaseAmount(target, w.target) != w.amount ||
				historyCaseText(target, "account") != historyCaseText(s, "account") ||
				historyCaseText(target, w.party) != historyCaseText(s, w.party) {
				t.Errorf("%s line %v settles %v; want a %s line of %v with the same account and %s",
					w.party, s, target, w.target, w.amount, w.party)
			}
		}
		if !found {
			t.Errorf("no %s line of %v with %s settles\nlines: %v", w.party, w.amount, w.side, lines)
		}
	}
}
