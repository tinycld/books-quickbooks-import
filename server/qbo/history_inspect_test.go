package qbo

import (
	"reflect"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The four reports of a full history, against the real exports.

var testHistoryFiles = []struct {
	name, kind string
	rows       int
	asOf       string
}{
	{"testdrive-journal.csv", api.KindHistory, 0, ""},
	{"testdrive-journal.xlsx", api.KindHistory, 0, ""},
	{"testdrive-inventory-valuation-detail.csv", api.KindInventoryHistory, 0, ""},
	{"testdrive-inventory-valuation-detail.xlsx", api.KindInventoryHistory, 0, ""},
	{"testdrive-ar-aging-detail.csv", api.KindOpenInvoices, 20, "2026-12-02"},
	{"testdrive-ar-aging-detail.xlsx", api.KindOpenInvoices, 20, "2026-12-02"},
	// The as-of title of an unpaid-bills file is not read (asOfKinds).
	{"testdrive-ap-aging-detail.csv", api.KindUnpaidBills, 5, ""},
	{"testdrive-ap-aging-detail.xlsx", api.KindUnpaidBills, 5, ""},
}

func TestInspect_HistoryKinds(t *testing.T) {
	for _, f := range testHistoryFiles {
		t.Run(f.name, func(t *testing.T) {
			got := inspectReal(t, f.name)
			requireKind(t, f.name, got, f.kind)
			if f.rows != 0 && got.RowCount != f.rows {
				t.Errorf("RowCount = %d, want %d", got.RowCount, f.rows)
			}
			if got.AsOf != f.asOf {
				t.Errorf("AsOf = %q, want %q", got.AsOf, f.asOf)
			}
			if got.DateFormat != api.FormatMDY {
				t.Errorf("DateFormat = %q, want %q", got.DateFormat, api.FormatMDY)
			}
			for _, field := range got.Fields {
				if _, ok := got.Mapping[field.ID]; field.Required && !ok {
					t.Errorf("the required field %q has no column", field.ID)
				}
			}
		})
	}
}

// The transaction list has no kind: the history comes from the Journal.
func TestInspect_TheTransactionListIsNoKind(t *testing.T) {
	got := Inspect("testdrive-transaction-list.csv", fileBytes(t, testRealDir, "testdrive-transaction-list.csv"), "")
	if got.Kind != "" || got.Problem != wantNoKind {
		t.Errorf("Kind = %q, Problem = %q; want no kind", got.Kind, got.Problem)
	}
}

// An Open Invoices export with the optional Past due column stays open
// invoices: Past due alone does not make it the Unpaid Bills report.
func TestInspect_OpenInvoicesWithAPastDueColumn(t *testing.T) {
	csv := "Open Invoices\n" +
		",Date,Transaction type,Num,Term,Due date,Past due,Open balance\n" +
		"Amy's Bird Sanctuary,,,,,,,\n" +
		",11/01/2026,Invoice,1001,Net 30,12/01/2026,0,100.00\n"
	got := Inspect("report.csv", []byte(csv), "")
	requireKind(t, "report.csv", got, api.KindOpenInvoices)
}

func TestInspect_HistoryGolden(t *testing.T) {
	for _, f := range testHistoryFiles {
		t.Run(f.name, func(t *testing.T) {
			testGolden(t, f.name+".inspect.json", Inspect(f.name, fileBytes(t, testRealDir, f.name), ""))
		})
	}
}

func TestKinds_HistoryKindsComeAfterTheCutoverKinds(t *testing.T) {
	var ids []string
	for _, k := range Kinds() {
		ids = append(ids, k.ID)
	}
	want := []string{
		"accounts", "customers", "vendors", "products", "inventory", "balances", "purchase-orders",
		"history", "inventory-history", "open-invoices", "unpaid-bills",
	}
	if !reflect.DeepEqual(ids, want) {
		t.Errorf("Kinds() = %q, want %q", ids, want)
	}
}

func groupOfRow(t *testing.T, table Table, number int) []string {
	t.Helper()
	for _, row := range table.Rows {
		if row.Number == number {
			return row.Group
		}
	}
	t.Fatalf("the table has no row %d", number)
	return nil
}

// Row.Group of the real files: the aging bucket of an A/R and an A/P row (a
// sub-customer is in the name cell, not a group), the transaction id of a
// Journal block.
func TestReadTable_GroupPaths(t *testing.T) {
	invoices := readRealTable(t, "testdrive-ar-aging-detail.csv", api.KindOpenInvoices)
	for number, want := range map[int][]string{
		7:  {"61 - 90 days past due"},
		12: {"31 - 60 days past due"},
		19: {"1 - 30 days past due"},
		31: {"CURRENT"},
	} {
		if got := groupOfRow(t, invoices, number); !reflect.DeepEqual(got, want) {
			t.Errorf("A/R aging row %d: Group = %q, want %q", number, got, want)
		}
	}
	bills := readRealTable(t, "testdrive-ap-aging-detail.csv", api.KindUnpaidBills)
	if got := groupOfRow(t, bills, 7); !reflect.DeepEqual(got, []string{"31 - 60 days past due"}) {
		t.Errorf("A/P aging row 7: Group = %q", got)
	}
	journal := readRealTable(t, "testdrive-journal.csv", api.KindHistory)
	for _, row := range journal.Rows {
		if len(row.Group) != 1 {
			t.Fatalf("journal row %d: Group = %q, want the transaction id only", row.Number, row.Group)
		}
	}
	detail := readRealTable(t, "testdrive-inventory-valuation-detail.csv", api.KindInventoryHistory)
	for _, row := range detail.Rows {
		if len(row.Group) == 0 {
			t.Fatalf("valuation detail row %d has no group", row.Number)
		}
	}
	// A kind that is not of pathKinds keeps Group nil.
	for _, row := range readRealTable(t, "testdrive-inventory-valuation.xlsx", api.KindInventory).Rows {
		if row.Group != nil {
			t.Fatalf("inventory row %d: Group = %q, want nil", row.Number, row.Group)
		}
	}
}

// The layouts no real file shows: a parent with rows of its own, then its
// sub-groups ("Total for X", sub-groups, "Total for X with sub-items"), a
// sub-group with the name of its parent, and a group whose own name ends in
// " with sub-<word>".
func TestGroupPaths_AParentWithItsOwnRows(t *testing.T) {
	table, err := ReadTable(fileBytes(t, testCasesDir, "case-open-invoices-groups.csv"), kindOf(t, api.KindOpenInvoices))
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"Parent Co"},
		{"Parent Co", "Branch"},
		{"Parent Co", "Parent Co"},
		{"Solo"},
		{"Roofers with sub-contractors"},
		{"Last"},
	}
	var got [][]string
	for _, row := range table.Rows {
		got = append(got, row.Group)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("groups = %q, want %q", got, want)
	}
}

// A group "Roofers" closes at its plain total, although a later group has the
// name "Roofers with sub-contractors": that later total is a plain total too.
func TestGroupPaths_ASubsNameOfALaterGroup(t *testing.T) {
	table, err := ReadTable(fileBytes(t, testCasesDir, "case-open-invoices-groups-sub-name.csv"), kindOf(t, api.KindOpenInvoices))
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"Roofers"},
		nil,
		{"Roofers with sub-contractors"},
		nil,
	}
	var got [][]string
	for _, row := range table.Rows {
		got = append(got, row.Group)
	}
	if len(got) != len(want) {
		t.Fatalf("groups = %q, want %q", got, want)
	}
	for i := range want {
		if len(got[i]) != len(want[i]) || (len(want[i]) > 0 && got[i][0] != want[i][0]) {
			t.Errorf("row %d: group = %q, want %q", i, got[i], want[i])
		}
	}
}
