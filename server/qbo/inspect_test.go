package qbo

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/xlsx"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The reader against the real QuickBooks Online exports of
// tests/fixtures/qbo (round 2, never edited) and the hand-built cases of
// tests/fixtures/qbo-cases. The .xls files are in xls_test.go.

const (
	testRealDir  = "../../tests/fixtures/qbo"
	testCasesDir = "../../tests/fixtures/qbo-cases"
	// testDesktopDir holds the QuickBooks Desktop exports (never edited).
	testDesktopDir = "../../tests/fixtures/qbd"

	wantNoKind     = "No QuickBooks export has these column headings."
	wantNotTable   = "Not a CSV or Excel file."
	wantTooBig     = "The file is over 10 MB."
	wantTooMany    = "The file has more than 20,000 data rows."
	wantUnreadable = "The file cannot be read."
	wantNoDataRow  = "The file has no data rows."

	testAccountHeadings = "Account Name,Type,Detail type,Description,Total balance"
)

// The seven real files that are not .xls.
var testRealFiles = []string{
	"testdrive-accounts.csv",
	"testdrive-accounts.xlsx",
	"testdrive-products.csv",
	"testdrive-inventory-valuation.xlsx",
	"testdrive-trial-balance.csv",
	"testdrive-trial-balance.xlsx",
	"testdrive-open-po.xlsx",
}

// The Desktop files whose inspect answer is pinned (the lists file; the reports
// come with their own tasks).
var testDesktopFiles = []string{
	"desktop-lists.iif", "desktop-trial-balance-cash.csv", "desktop-inventory-valuation.csv", "desktop-open-po.csv",
	"desktop-inventory-valuation-detail.csv", "desktop-open-invoices.csv", "desktop-unpaid-bills.csv",
	"desktop-ar-aging-detail.csv", "desktop-ap-aging-detail.csv", "desktop-trial-balance.csv",
	"desktop-journal-2025.csv", "desktop-journal-2026.csv",
}

func fileBytes(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return data
}

func inspectReal(t *testing.T, name string) api.InspectResponse {
	t.Helper()
	got := Inspect(name, fileBytes(t, testRealDir, name), "")
	if got.Name != name {
		t.Errorf("%s: Name = %q", name, got.Name)
	}
	if got.Refused || got.Problem != "" {
		t.Errorf("%s: Refused = %v, Problem = %q; want a recognised file", name, got.Refused, got.Problem)
	}
	return got
}

func requireKind(t *testing.T, name string, got api.InspectResponse, kind string) {
	t.Helper()
	if got.Kind != kind {
		t.Fatalf("%s: Kind = %q, want %q", name, got.Kind, kind)
	}
}

func requireHeadings(t *testing.T, name string, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: Headings = %q, want %q", name, got, want)
	}
}

// requireColumns checks each named field's column; a field that is not a key
// of the mapping fails, because the mapping holds every field of the kind.
func requireColumns(t *testing.T, name string, got map[string]int, want map[string]int) {
	t.Helper()
	for field, column := range want {
		have, ok := got[field]
		if !ok {
			t.Errorf("%s: the mapping has no field %q", name, field)
			continue
		}
		if have != column {
			t.Errorf("%s: Mapping[%q] = %d, want %d", name, field, have, column)
		}
	}
}

func TestInspect_Accounts(t *testing.T) {
	var counts []int
	for _, name := range []string{"testdrive-accounts.csv", "testdrive-accounts.xlsx"} {
		got := inspectReal(t, name)
		requireKind(t, name, got, "accounts")
		requireHeadings(t, name, got.Headings, []string{"Account Name", "Type", "Detail type", "Description", "Total balance"})
		requireColumns(t, name, got.Mapping, map[string]int{
			"name": 0, "type": 1, "detail_type": 2, "description": 3, "number": -1,
		})
		counts = append(counts, got.RowCount)
	}
	// Rows 5 to 93 of the CSV: the title rows, TOTAL, the blank rows and the
	// footer are not data rows.
	if counts[0] != 89 || counts[1] != counts[0] {
		t.Errorf("RowCount of the CSV = %d and of the .xlsx = %d, want 89 for both", counts[0], counts[1])
	}
}

func TestInspect_Products(t *testing.T) {
	name := "testdrive-products.csv"
	got := inspectReal(t, name)
	requireKind(t, name, got, "products")
	if len(got.Headings) != 17 {
		t.Fatalf("%s: %d headings %q, want 17", name, len(got.Headings), got.Headings)
	}
	requireHeadings(t, name, got.Headings[:4], []string{"Product/Service Name", "Variant Name", "Quantity on hand", "Item type"})
	// A comma inside quotes is part of one heading.
	if got.Headings[4] != "Single,parent or variant?" {
		t.Errorf("%s: Headings[4] = %q, want %q", name, got.Headings[4], "Single,parent or variant?")
	}
	for column, heading := range map[int]string{
		6: "SKU", 8: "Price", 9: "Cost", 10: "Income Account", 11: "Expense Account", 12: "Inventory asset account",
	} {
		if got.Headings[column] != heading {
			t.Errorf("%s: Headings[%d] = %q, want %q", name, column, got.Headings[column], heading)
		}
	}
	requireColumns(t, name, got.Mapping, map[string]int{
		"name": 0, "quantity": 2, "type": 3,
		"sku": 6, "sales_price": 8, "purchase_cost": 9,
		"income_account": 10, "expense_account": 11, "inventory_account": 12,
	})
}

func TestInspect_InventoryValuation(t *testing.T) {
	name := "testdrive-inventory-valuation.xlsx"
	got := inspectReal(t, name)
	requireKind(t, name, got, "inventory")
	requireHeadings(t, name, got.Headings, []string{"", "SKU", "Qty", "Asset Value", "Calc. Avg"})
	requireColumns(t, name, got.Mapping, map[string]int{"name": 0, "quantity": 2, "value": 3})
	if got.AsOf != testDate {
		t.Errorf("%s: AsOf = %q, want %s", name, got.AsOf, testDate)
	}
	// Group rows, "Total for …" rows, TOTAL and the footer are not counted.
	if got.RowCount != 4 {
		t.Errorf("%s: RowCount = %d, want 4", name, got.RowCount)
	}
}

func TestInspect_TrialBalance(t *testing.T) {
	var counts []int
	for _, name := range []string{"testdrive-trial-balance.csv", "testdrive-trial-balance.xlsx"} {
		got := inspectReal(t, name)
		requireKind(t, name, got, "balances")
		requireHeadings(t, name, got.Headings, []string{"Account Name", "Debit", "Credit"})
		requireColumns(t, name, got.Mapping, map[string]int{"account": 0, "debit": 1, "credit": 2})
		if got.AsOf != testDate {
			t.Errorf("%s: AsOf = %q, want %s", name, got.AsOf, testDate)
		}
		counts = append(counts, got.RowCount)
	}
	// Rows 6 to 51 of the CSV.
	if counts[0] != 46 || counts[1] != counts[0] {
		t.Errorf("RowCount of the CSV = %d and of the .xlsx = %d, want 46 for both", counts[0], counts[1])
	}
}

func TestInspect_OpenPurchaseOrders(t *testing.T) {
	name := "testdrive-open-po.xlsx"
	got := inspectReal(t, name)
	requireKind(t, name, got, "purchase-orders")
	requireColumns(t, name, got.Mapping, map[string]int{
		"date": 1, "number": 2, "vendor": 3, "product": 4,
		"quantity": 6, "open_quantity": 8, "total": 9, "rate": -1,
	})
	if got.DateFormat != "M/D/YYYY" {
		t.Errorf("%s: DateFormat = %q, want M/D/YYYY", name, got.DateFormat)
	}
	if got.AsOf != "" {
		t.Errorf("%s: AsOf = %q, want none", name, got.AsOf)
	}
	if got.RowCount != 1 {
		t.Errorf("%s: RowCount = %d, want 1", name, got.RowCount)
	}
}

// The whole answer of each real file is pinned; `go test ./qbo -update`
// rewrites the golden files.
func TestInspect_Golden(t *testing.T) {
	for _, name := range testRealFiles {
		t.Run(name, func(t *testing.T) {
			testGolden(t, name+".inspect.json", Inspect(name, fileBytes(t, testRealDir, name), ""))
		})
	}
	for _, name := range testDesktopFiles {
		t.Run(name, func(t *testing.T) {
			testGolden(t, name+".inspect.json", Inspect(name, fileBytes(t, testDesktopDir, name), ""))
		})
	}
	t.Run(testCaseJournal, func(t *testing.T) {
		testGolden(t, testCaseJournal+".inspect.json", Inspect(testCaseJournal, fileBytes(t, testDesktopCasesDir, testCaseJournal), ""))
	})
}

func TestInspect_JournalDates(t *testing.T) {
	cases := []struct {
		dir, name, first, last string
		rows                   int
	}{
		{testRealDir, "testdrive-journal.csv", "2026-06-25", "2026-12-03", 335},
		{testCasesDir, "case-history-journal.csv", "2026-11-02", "2026-12-05", 18},
		{testDesktopCasesDir, testCaseJournal, "2026-03-05", "2026-03-20", 11},
		// The two halves of case-journal.csv; tests/e2e/desktop-import.spec.ts shows their
		// days and rows.
		{testDesktopCasesDir, "case-journal-part-1.csv", "2026-03-05", "2026-03-10", 5},
		{testDesktopCasesDir, "case-journal-part-2.csv", "2026-03-12", "2026-03-20", 6},
		{testRealDir, "testdrive-accounts.csv", "", "", 89},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Inspect(c.name, fileBytes(t, c.dir, c.name), "")
			if got.FirstDate != c.first || got.LastDate != c.last {
				t.Errorf("dates = %q..%q, want %q..%q", got.FirstDate, got.LastDate, c.first, c.last)
			}
			if got.RowCount != c.rows {
				t.Errorf("rows = %d, want %d", got.RowCount, c.rows)
			}
		})
	}
}

func TestInspect_JournalDatesEqualTheReadersRange(t *testing.T) {
	for _, name := range []string{"testdrive-journal.csv", "case-history-journal.csv"} {
		dir := testRealDir
		if name == "case-history-journal.csv" {
			dir = testCasesDir
		}
		data := fileBytes(t, dir, name)
		seen := Inspect(name, data, "")
		s, err := readSheet(File{Name: name, Kind: api.KindHistory, Data: data, Mapping: seen.Mapping, DateFormat: seen.DateFormat})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		file := newJournalFile(s)
		if seen.FirstDate != file.first || seen.LastDate != file.last {
			t.Errorf("%s: dates %q..%q, reader %q..%q", name, seen.FirstDate, seen.LastDate, file.first, file.last)
		}
	}
}

func TestInspect_JournalWithNoDatesIsNotRefused(t *testing.T) {
	data := fileBytes(t, testCasesDir, "case-history-journal.csv")
	broken := regexp.MustCompile(`\d\d/\d\d/\d{4}`).ReplaceAll(data, []byte("someday"))
	got := Inspect("broken.csv", broken, "")
	if got.Kind != api.KindHistory || got.Refused {
		t.Fatalf("Kind = %q, Refused = %v, Problem = %q; want an accepted Journal", got.Kind, got.Refused, got.Problem)
	}
	if got.FirstDate != "" || got.LastDate != "" {
		t.Errorf("dates = %q..%q, want none", got.FirstDate, got.LastDate)
	}
}

func TestInspect_SourceOfOnlineFiles(t *testing.T) {
	var names []string
	names = append(names, testRealFiles...)
	for _, f := range testHistoryFiles {
		names = append(names, f.name)
	}
	names = append(names, testXLSFiles...)
	for _, name := range names {
		if got := Inspect(name, fileBytes(t, testRealDir, name), "").Source; got != api.SourceOnline {
			t.Errorf("%s: Source = %q, want %q", name, got, api.SourceOnline)
		}
	}
	other := "not-quickbooks.csv"
	if got := Inspect(other, fileBytes(t, testCasesDir, other), "").Source; got != "" {
		t.Errorf("%s: Source = %q, want empty", other, got)
	}
}

func kindOf(t *testing.T, id string) Kind {
	t.Helper()
	kind, ok := KindByID(id)
	if !ok {
		t.Fatalf("KindByID(%q) is not ok", id)
	}
	return kind
}

func readRealTable(t *testing.T, name, kind string) Table {
	t.Helper()
	table, err := ReadTable(fileBytes(t, testRealDir, name), kindOf(t, kind))
	if err != nil {
		t.Fatalf("ReadTable(%s): %v", name, err)
	}
	return table
}

func sumColumnCents(t *testing.T, name string, rows []Row, column int) int64 {
	t.Helper()
	var sum int64
	for _, row := range rows {
		if column >= len(row.Cells) || strings.TrimSpace(row.Cells[column]) == "" {
			continue
		}
		cents, ok := ParseCents(row.Cells[column])
		if !ok {
			t.Errorf("%s row %d: column %d %q is not an amount", name, row.Number, column, row.Cells[column])
			continue
		}
		sum += cents
	}
	return sum
}

func TestReadTable_TrialBalance(t *testing.T) {
	for _, name := range []string{"testdrive-trial-balance.csv", "testdrive-trial-balance.xlsx"} {
		table := readRealTable(t, name, "balances")
		for _, row := range table.Rows {
			joined := strings.TrimSpace(strings.Join(row.Cells, ""))
			if joined == "" {
				t.Errorf("%s: row %d is blank", name, row.Number)
				continue
			}
			if len(row.Cells) > 0 && Fold(row.Cells[0]) == "total" {
				t.Errorf("%s: row %d is the TOTAL row", name, row.Number)
			}
			if strings.Contains(joined, "Accrual Basis") {
				t.Errorf("%s: row %d is the footer %q", name, row.Number, joined)
			}
		}
		// The .xlsx holds floats such as 5281.5199999999995: each rounds to
		// cents, or the sums miss.
		if debit := sumColumnCents(t, name, table.Rows, 1); debit != 4138760 {
			t.Errorf("%s: Debit cents add to %d, want 4138760", name, debit)
		}
		if credit := sumColumnCents(t, name, table.Rows, 2); credit != 4138760 {
			t.Errorf("%s: Credit cents add to %d, want 4138760", name, credit)
		}
	}
}

func TestReadTable_InventoryValuation(t *testing.T) {
	name := "testdrive-inventory-valuation.xlsx"
	table := readRealTable(t, name, "inventory")
	if len(table.Rows) != 4 {
		t.Fatalf("%s: %d rows, want 4", name, len(table.Rows))
	}
	wantQuantities := []float64{25, 2, 25, 31}
	wantCents := []int64{25000, 25000, 1875, 7750}
	for i, row := range table.Rows {
		quantity, _, ok := ParseQuantity(row.Cells[2])
		if !ok || quantity != wantQuantities[i] {
			t.Errorf("%s row %d: quantity %q = %v (ok %v), want %v", name, row.Number, row.Cells[2], quantity, ok, wantQuantities[i])
		}
		cents, ok := ParseCents(row.Cells[3])
		if !ok || cents != wantCents[i] {
			t.Errorf("%s row %d: value %q = %d (ok %v), want %d", name, row.Number, row.Cells[3], cents, ok, wantCents[i])
		}
	}
}

// titledCSV puts the account headings on row headerRow, below title rows of
// one cell, with one data row under them.
func titledCSV(headerRow int) []byte {
	var b strings.Builder
	for i := 1; i < headerRow; i++ {
		fmt.Fprintf(&b, "QBO case title line %d,,,,\n", i)
	}
	b.WriteString(testAccountHeadings + "\n")
	b.WriteString("QBO case Checking,Bank,Checking,,\"1,201.00\"\n")
	return []byte(b.String())
}

func TestInspect_HeaderRowWithinTheFirst20(t *testing.T) {
	found := Inspect("row-20.csv", titledCSV(20), "")
	if found.Kind != "accounts" || found.Problem != "" {
		t.Errorf("headings at row 20: Kind = %q, Problem = %q; want accounts and no problem", found.Kind, found.Problem)
	}
	missed := Inspect("row-21.csv", titledCSV(21), "")
	if missed.Kind != "" || missed.Problem != wantNoKind {
		t.Errorf("headings at row 21: Kind = %q, Problem = %q; want no kind and %q", missed.Kind, missed.Problem, wantNoKind)
	}
}

func requireProblem(t *testing.T, what string, got api.InspectResponse, refused bool, problem string) {
	t.Helper()
	if got.Refused != refused || got.Problem != problem {
		t.Errorf("%s: Refused = %v, Problem = %q; want %v and %q", what, got.Refused, got.Problem, refused, problem)
	}
}

func TestInspect_NotQuickBooks(t *testing.T) {
	got := Inspect("not-quickbooks.csv", fileBytes(t, testCasesDir, "not-quickbooks.csv"), "")
	if got.Kind != "" {
		t.Errorf("Kind = %q, want none", got.Kind)
	}
	requireProblem(t, "not-quickbooks.csv", got, false, wantNoKind)
}

func TestInspect_RefusesAFileThatIsNotATable(t *testing.T) {
	requireProblem(t, "notes.pdf", Inspect("notes.pdf", fileBytes(t, testCasesDir, "notes.pdf"), ""), true, wantNotTable)
	// Bytes with the Compound File signature go to the .xls reader: when they
	// are no workbook, the file cannot be read; they are not "not a table".
	biff := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 504)...)
	requireProblem(t, "xls bytes", Inspect("list.xls", biff, ""), true, wantUnreadable)
}

func TestInspect_RefusesAFileOver10MB(t *testing.T) {
	if api.MaxFileBytes != 10485760 || api.ProblemTooBig != wantTooBig {
		t.Fatalf("MaxFileBytes = %d, ProblemTooBig = %q", api.MaxFileBytes, api.ProblemTooBig)
	}
	data := bytes.Repeat([]byte("a"), api.MaxFileBytes+1)
	requireProblem(t, "a file of MaxFileBytes+1", Inspect("big.csv", data, ""), true, wantTooBig)
}

func accountRowsCSV(rows int) []byte {
	var b strings.Builder
	b.WriteString(testAccountHeadings + "\n")
	for i := 1; i <= rows; i++ {
		fmt.Fprintf(&b, "QBO case account %d,Bank,Checking,,1.00\n", i)
	}
	return []byte(b.String())
}

func TestInspect_RowLimit(t *testing.T) {
	if api.MaxDataRows != 20000 {
		t.Fatalf("MaxDataRows = %d, want 20000", api.MaxDataRows)
	}
	over := Inspect("over.csv", accountRowsCSV(api.MaxDataRows+1), "")
	requireProblem(t, "MaxDataRows+1 rows", over, true, wantTooMany)
	at := Inspect("at.csv", accountRowsCSV(api.MaxDataRows), "")
	requireProblem(t, "MaxDataRows rows", at, false, "")
	if at.Kind != "accounts" || at.RowCount != api.MaxDataRows {
		t.Errorf("MaxDataRows rows: Kind = %q, RowCount = %d", at.Kind, at.RowCount)
	}
}

func TestInspect_RefusesAZipThatIsNotAWorkbook(t *testing.T) {
	data := append([]byte("PK\x03\x04"), []byte("QBO case: this is not a workbook")...)
	requireProblem(t, "zip bytes", Inspect("broken.xlsx", data, ""), true, wantUnreadable)
}

func TestInspect_HeadingsWithNoDataRow(t *testing.T) {
	got := Inspect("empty.csv", []byte(testAccountHeadings+"\n"), "")
	if got.Kind != "accounts" {
		t.Errorf("Kind = %q, want accounts", got.Kind)
	}
	requireProblem(t, "headings only", got, false, wantNoDataRow)
}

// A 0-byte file, or one of only a byte order mark, cannot be read: it is
// refused, not offered as an unrecognised file.
func TestInspect_RefusesAnEmptyFile(t *testing.T) {
	requireProblem(t, "0 bytes", Inspect("empty.csv", []byte{}, ""), true, wantUnreadable)
	requireProblem(t, "a BOM only", Inspect("bom.csv", []byte("\xef\xbb\xbf"), ""), true, wantUnreadable)
}

// A one-cell row is data unless it is the footer: the one-cell rows at the end
// of the file below a blank row or a total row (spec "Files": only title rows,
// total rows, blank rows and the footer are not data rows).
func TestInspect_KeepsOneCellDataRows(t *testing.T) {
	// The name column of the forced kind is not mapped: a row with only its
	// first cell is still a data row.
	nameOnly := Inspect("suppliers.csv", []byte("Supplier,Phone\nQBO case Acme,\nQBO case Bolt,555-0100\n"), "vendors")
	requireKind(t, "suppliers.csv", nameOnly, "vendors")
	requireProblem(t, "suppliers.csv", nameOnly, false, "")
	if nameOnly.RowCount != 2 {
		t.Errorf("suppliers.csv: RowCount = %d, want 2", nameOnly.RowCount)
	}

	allNameOnly := Inspect("names.csv", []byte("Supplier,Phone\nQBO case Acme,\nQBO case Bolt,\n"), "vendors")
	requireKind(t, "names.csv", allNameOnly, "vendors")
	requireProblem(t, "names.csv", allNameOnly, false, "")
	if allNameOnly.RowCount != 2 {
		t.Errorf("names.csv: RowCount = %d, want 2", allNameOnly.RowCount)
	}

	accounts := testAccountHeadings + "\nQBO case A,Bank,Checking,,0\nQBO case B,,,,\n"
	last := Inspect("last-one-cell.csv", []byte(accounts), "")
	requireKind(t, "last-one-cell.csv", last, "accounts")
	if last.RowCount != 2 {
		t.Errorf("last-one-cell.csv: RowCount = %d, want 2", last.RowCount)
	}
	table, err := ReadTable([]byte(accounts), kindOf(t, "accounts"))
	if err != nil {
		t.Fatalf("ReadTable(last-one-cell.csv): %v", err)
	}
	var names []string
	for _, row := range table.Rows {
		names = append(names, row.Cells[0])
	}
	if !reflect.DeepEqual(names, []string{"QBO case A", "QBO case B"}) {
		t.Errorf("ReadTable(last-one-cell.csv) rows = %q, want QBO case A and QBO case B", names)
	}

	footed := accounts + ",,,,\n\"Accrual Basis Sunday, November 29, 2026\",,,,\n"
	withFooter := Inspect("footer.csv", []byte(footed), "")
	requireKind(t, "footer.csv", withFooter, "accounts")
	if withFooter.RowCount != 2 {
		t.Errorf("footer.csv: RowCount = %d, want 2", withFooter.RowCount)
	}
}

// An .xlsx number cell reads at Excel's 15 significant digits, so a binary
// float artifact does not add decimals.
func TestCellText_NumberAtFifteenDigits(t *testing.T) {
	for _, c := range []struct {
		f    float64
		text string
	}{
		{2.9999999999999996, "3"},
		{5281.5199999999995, "5281.52"},
	} {
		if got := cellText(xlsx.Cell{Value: xlsx.Value{Kind: xlsx.KindNumber, F: c.f}}); got != c.text {
			t.Errorf("cellText(%v) = %q, want %q", c.f, got, c.text)
		}
	}
}

func TestInspect_RequiredColumnMissing(t *testing.T) {
	name := "case-accounts-no-type.csv"
	got := Inspect(name, fileBytes(t, testCasesDir, name), "")
	requireKind(t, name, got, "accounts")
	requireHeadings(t, name, got.Headings, []string{"Account Name", "Detail type", "Description", "Total balance"})
	requireColumns(t, name, got.Mapping, map[string]int{"type": -1, "name": 0})
}

func TestInspect_ForcedKind(t *testing.T) {
	name := "not-quickbooks.csv"
	got := Inspect(name, fileBytes(t, testCasesDir, name), "vendors")
	requireKind(t, name, got, "vendors")
	if !reflect.DeepEqual(got.Fields, kindOf(t, "vendors").Fields) {
		t.Errorf("Fields = %+v, want the fields of vendors", got.Fields)
	}
	var ids []string
	for _, f := range got.Fields {
		ids = append(ids, f.ID)
	}
	wantIDs := []string{
		"name", "company", "email", "phone", "terms", "tax_id", "is_1099", "account_number",
		"street", "city", "state", "zip", "country",
	}
	if !reflect.DeepEqual(ids, wantIDs) {
		t.Errorf("vendor field ids = %q, want %q", ids, wantIDs)
	}
	// The file's headings are Note, Colour, Email: only Email is a vendor
	// heading.
	want := map[string]int{}
	for _, id := range wantIDs {
		want[id] = -1
	}
	want["email"] = 2
	if !reflect.DeepEqual(got.Mapping, want) {
		t.Errorf("Mapping = %v, want %v", got.Mapping, want)
	}
}

// A kind with a date field whose date column is not matched still answers a
// date format: the default of SuggestDateFormat, never "". A kind without a
// date field answers "".
func TestInspect_DateFormatWithoutADateColumn(t *testing.T) {
	name := "not-quickbooks.csv"
	got := Inspect(name, fileBytes(t, testCasesDir, name), "purchase-orders")
	requireKind(t, name, got, "purchase-orders")
	if got.Mapping["date"] != -1 {
		t.Fatalf("Mapping[date] = %d, want -1 (the file has no date heading)", got.Mapping["date"])
	}
	if got.DateFormat != "M/D/YYYY" {
		t.Errorf("purchase-orders without a date column: DateFormat = %q, want M/D/YYYY", got.DateFormat)
	}

	vendors := Inspect(name, fileBytes(t, testCasesDir, name), "vendors")
	if vendors.DateFormat != "" {
		t.Errorf("vendors (no date field): DateFormat = %q, want \"\"", vendors.DateFormat)
	}
}
