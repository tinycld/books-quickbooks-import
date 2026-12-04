package qbo

import (
	"bytes"
	"encoding/csv"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The Online exports in testRealDir.
const (
	testRealARAging = "testdrive-ar-aging-detail.csv"
	testRealTxnList = "testdrive-transaction-list.csv"
)

// testAgingCaseFiles are the Aging Detail files of qbo-cases, each as of Nov
// 29, 2026.
var testAgingCaseFiles = []string{
	"case-history-open-invoices.csv", "case-history-unpaid-bills.csv",
	"case-open-invoices-groups.csv", "case-open-invoices-groups-sub-name.csv",
}

// agingBucket answers the days past due of a row under the bucket.
func agingBucket(bucket string) (lo, hi int, known bool) {
	switch bucket {
	case "Current":
		return math.MinInt, 0, true
	case "1 - 30 days past due":
		return 1, 30, true
	case "31 - 60 days past due":
		return 31, 60, true
	case "61 - 90 days past due":
		return 61, 90, true
	case "> 90 days past due":
		return 91, math.MaxInt, true
	}
	return 0, 0, false
}

// The aging case files look like real reports: as of Nov 29, 2026, each row is
// under the bucket of its days past due (`Current` is not yet due).
func TestAgingCaseFiles_BucketsFollowDueDates(t *testing.T) {
	asOf := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	for _, name := range testAgingCaseFiles {
		reader := csv.NewReader(bytes.NewReader(fileBytes(t, testCasesDir, name)))
		reader.FieldsPerRecord = -1
		records, err := reader.ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		dueColumn := -1
		for _, rec := range records {
			if i := slices.Index(rec, "Due date"); i >= 0 {
				dueColumn = i
				break
			}
		}
		if dueColumn < 0 {
			t.Fatalf("%s has no Due date column", name)
		}
		bucket := ""
		for _, rec := range records {
			if rec[0] != "" && !strings.HasPrefix(rec[0], "Total for") && rec[0] != "TOTAL" {
				bucket = rec[0]
			}
			if rec[0] != "" || len(rec) <= dueColumn || rec[2] == "" || rec[2] == "Transaction type" {
				continue
			}
			due, err := time.Parse("01/02/2006", rec[dueColumn])
			if err != nil {
				t.Fatalf("%s: due date %q: %v", name, rec[dueColumn], err)
			}
			days := int(asOf.Sub(due).Hours() / 24)
			lo, hi, known := agingBucket(bucket)
			if !known {
				t.Fatalf("%s: bucket %q is no aging bucket", name, bucket)
			}
			if days < lo || days > hi {
				t.Errorf("%s: %s %s due %s is %d days past due, under %q", name, rec[2], rec[3], rec[dueColumn], days, bucket)
			}
		}
	}
}

// A Transaction List has `Transaction type` and `Name` but no open-balance
// column: the aging signatures must not take it.
func TestDetect_TransactionListIsNotAging(t *testing.T) {
	got := Inspect(testRealTxnList, fileBytes(t, testRealDir, testRealTxnList), "")
	if got.Kind == api.KindOpenInvoices || got.Kind == api.KindUnpaidBills {
		t.Errorf("%s: Kind = %q, want no open-items kind", testRealTxnList, got.Kind)
	}
	requireKind(t, testRealTxnList, got, "")
}

// The hand-built files of the guard e2e test (qbo-cutover-import-run.spec.ts,
// "a second import while the opening lines differ ..."): the screen gives a
// file no kind, so the server must know each one by its headings.
func TestDetect_GuardCaseFiles(t *testing.T) {
	for _, c := range []struct{ name, kind string }{
		{"case-guard-accounts.csv", api.KindAccounts},
		{"case-guard-trial-balance.csv", api.KindBalances},
		{"case-guard-journal.csv", api.KindHistory},
		{"case-guard-journal-added.csv", api.KindHistory},
	} {
		got := Inspect(c.name, fileBytes(t, testCasesDir, c.name), "")
		requireKind(t, c.name, got, c.kind)
		if got.Refused || got.Problem != "" {
			t.Errorf("%s: Refused = %v, Problem = %q; want a recognised file", c.name, got.Refused, got.Problem)
		}
		if got.Source != api.SourceOnline {
			t.Errorf("%s: Source = %q, want %q", c.name, got.Source, api.SourceOnline)
		}
	}
}

// The A/R and A/P Aging Detail reports of QuickBooks Online: each is its own
// side, and the name column is the party.
func TestDetect_AgingReports(t *testing.T) {
	for _, c := range []struct {
		dir, name, kind string
		party           int
	}{
		{testCasesDir, "case-open-invoices-groups.csv", api.KindOpenInvoices, 4},
		{testCasesDir, "case-open-invoices-groups-sub-name.csv", api.KindOpenInvoices, 4},
		{testCasesDir, "case-history-open-invoices.csv", api.KindOpenInvoices, 4},
		{testCasesDir, "case-history-unpaid-bills.csv", api.KindUnpaidBills, 4},
		{testRealDir, testRealARAging, api.KindOpenInvoices, 4},
		{testRealDir, "testdrive-ap-aging-detail.csv", api.KindUnpaidBills, 4},
	} {
		got := Inspect(c.name, fileBytes(t, c.dir, c.name), "")
		requireKind(t, c.name, got, c.kind)
		if got.Source != api.SourceOnline {
			t.Errorf("%s: Source = %q, want %q", c.name, got.Source, api.SourceOnline)
		}
		requireColumns(t, c.name, got.Mapping, map[string]int{"party": c.party})
	}

	ar := Inspect("ar.csv", fileBytes(t, testRealDir, testRealARAging), "")
	requireColumns(t, testRealARAging, ar.Mapping, map[string]int{
		"date": 1, "type": 2, "number": 3, "party": 4, "due_date": 5, "amount": 6, "open_balance": 7, "terms": -1,
	})
	arTerms := Inspect("ar-terms.csv", fileBytes(t, testCasesDir, "case-history-open-invoices.csv"), "")
	requireColumns(t, "case-history-open-invoices.csv", arTerms.Mapping, map[string]int{
		"date": 1, "type": 2, "number": 3, "party": 4, "terms": 5, "due_date": 6, "amount": 7, "open_balance": 8,
	})
	ap := Inspect("ap.csv", fileBytes(t, testCasesDir, "case-history-unpaid-bills.csv"), "")
	requireColumns(t, "case-history-unpaid-bills.csv", ap.Mapping, map[string]int{
		"date": 1, "type": 2, "number": 3, "party": 4, "due_date": 5, "amount": 7, "open_balance": 8,
	})

	// An A/R Aging Detail with the optional Past due column is still A/R: Past
	// due and Amount without Terms is the A/P reading only with Vendor display
	// name.
	pastDue := "Case Company\nA/R Aging Detail Report\n\"As of Nov 29, 2026\"\n\n" +
		",Date,Transaction type,Num,Customer full name,Due date,Past due,Amount,Open balance\n" +
		"Current,,,,,,,,\n" +
		",11/01/2026,Invoice,1001,Solo,12/01/2026,0,100.00,100.00\n" +
		"Total for Current,,,,,,,$100.00,$100.00\n"
	got := Inspect("ar-past-due.csv", []byte(pastDue), "")
	requireKind(t, "ar-past-due.csv", got, api.KindOpenInvoices)
	requireColumns(t, "ar-past-due.csv", got.Mapping, map[string]int{"party": 4})

	// A/P with a Terms column is still A/P: the vendor column says the side.
	terms := "Case Company\nA/P Aging Detail Report\n\"As of Nov 29, 2026\"\n\n" +
		",Date,Transaction type,Num,Vendor display name,Terms,Due date,Open balance\n" +
		"Current,,,,,,,\n" +
		",11/01/2026,Bill,B-1,Shell,Net 30,12/01/2026,100.00\n" +
		"Total for Current,,,,,,,$100.00\n"
	got = Inspect("ap-terms.csv", []byte(terms), "")
	requireKind(t, "ap-terms.csv", got, api.KindUnpaidBills)
	requireColumns(t, "ap-terms.csv", got.Mapping, map[string]int{"party": 4})
}

// requireOldLayoutRefused checks that Inspect, with no kind and with each open
// item kind set by hand, and ReadTable refuse a file of an old layout with the
// problem.
func requireOldLayoutRefused(t *testing.T, name string, data []byte, source, kind, problem string) {
	t.Helper()
	for _, force := range []string{"", api.KindOpenInvoices, api.KindUnpaidBills} {
		got := Inspect(name, data, force)
		if !got.Refused || got.Problem != problem || got.Source != source || got.Kind != kind {
			t.Errorf("%s (kind %q): refused %v, problem %q, source %q, kind %q; want refused, %q, %q, %q",
				name, force, got.Refused, got.Problem, got.Source, got.Kind, problem, source, kind)
		}
	}
	for _, id := range []string{api.KindOpenInvoices, api.KindUnpaidBills} {
		if _, err := ReadTable(data, kindOf(t, id)); err == nil || err.Error() != problem {
			t.Errorf("%s: ReadTable as %s = %v, want %q", name, id, err, problem)
		}
	}
}

// Spec 3.3.10: the Open Invoices and Unpaid Bills reports of Online have no
// party column; they are refused, not read.
func TestDetect_OldOpenItemLayoutsAreRefused(t *testing.T) {
	const (
		invoices = "This is the Open Invoices report. Export the A/R Aging Detail report as of the starting date."
		bills    = "This is the Unpaid Bills report. Export the A/P Aging Detail report as of the starting date."
	)
	requireOldLayoutRefused(t, "case-old-open-invoices.csv", fileBytes(t, testCasesDir, "case-old-open-invoices.csv"),
		api.SourceOnline, api.KindOpenInvoices, invoices)
	requireOldLayoutRefused(t, "case-old-unpaid-bills.csv", fileBytes(t, testCasesDir, "case-old-unpaid-bills.csv"),
		api.SourceOnline, api.KindUnpaidBills, bills)
	// Past due is an optional column of Open Invoices: with it, the file is
	// still the Open Invoices report, not Unpaid Bills.
	pastDue := "Open Invoices\n" +
		",Date,Transaction type,Num,Term,Due date,Past due,Open balance\n" +
		"Amy's Bird Sanctuary,,,,,,,\n" +
		",11/01/2026,Invoice,1001,Net 30,12/01/2026,0,100.00\n"
	requireOldLayoutRefused(t, "past-due.csv", []byte(pastDue), api.SourceOnline, api.KindOpenInvoices, invoices)
}
