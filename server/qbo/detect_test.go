package qbo

import (
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// testRoundTwoDir holds the round 2 Online exports. The A/R Aging Detail is read
// from it by path until the file comes into the repo.
const (
	testRoundTwoDir     = "/Users/nas/mill/tinycld/docs/books-quickbooks-import/samples/anonymized"
	testRoundTwoARAging = "testdrive-ar-aging-detail.csv"
)

// The A/R and A/P Aging Detail reports of QuickBooks Online: each is its own
// side, and the name column is the party.
func TestDetect_AgingReports(t *testing.T) {
	for _, c := range []struct {
		dir, name, kind string
		party           int
	}{
		{testCasesDir, "case-ar-aging-groups.csv", api.KindOpenInvoices, 4},
		{testCasesDir, "case-ap-aging.csv", api.KindUnpaidBills, 4},
		{testRoundTwoDir, testRoundTwoARAging, api.KindOpenInvoices, 4},
		// The old layouts read as today: no party column.
		{testCasesDir, "case-open-invoices-groups.csv", api.KindOpenInvoices, -1},
		{testCasesDir, "case-open-invoices-groups-sub-name.csv", api.KindOpenInvoices, -1},
		{testCasesDir, "case-history-open-invoices.csv", api.KindOpenInvoices, -1},
		{testCasesDir, "case-history-unpaid-bills.csv", api.KindUnpaidBills, -1},
	} {
		got := Inspect(c.name, fileBytes(t, c.dir, c.name), "")
		requireKind(t, c.name, got, c.kind)
		if got.Source != api.SourceOnline {
			t.Errorf("%s: Source = %q, want %q", c.name, got.Source, api.SourceOnline)
		}
		requireColumns(t, c.name, got.Mapping, map[string]int{"party": c.party})
	}

	ar := Inspect("ar.csv", fileBytes(t, testCasesDir, "case-ar-aging-groups.csv"), "")
	requireColumns(t, "case-ar-aging-groups.csv", ar.Mapping, map[string]int{
		"date": 1, "type": 2, "number": 3, "party": 4, "due_date": 5, "amount": 6, "open_balance": 7, "terms": -1,
	})
	ap := Inspect("ap.csv", fileBytes(t, testCasesDir, "case-ap-aging.csv"), "")
	requireColumns(t, "case-ap-aging.csv", ap.Mapping, map[string]int{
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
