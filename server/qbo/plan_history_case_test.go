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
		{api.KindHistory, 4, 1, 0},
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

// One record of each document kind is created, and four journal entries.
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
	// Pump and "QuickBooks open balance". Four entries (9001 to 9004; 9005 is
	// after the starting date) of two lines each.
	want := map[string]int{
		"books_accounts":                   10,
		"books_customers":                  1,
		"books_vendors":                    1,
		"books_products":                   2,
		"books_journal_entries":            4,
		"books_journal_lines":              8,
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
