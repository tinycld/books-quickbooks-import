package qbo

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

const (
	testValuationDetail = "desktop-inventory-valuation-detail.csv"
	testCaseJournal     = "case-journal.csv"
	fileOpenInvoices    = "desktop-ar-aging-detail.csv"
	fileUnpaidBills     = "desktop-ap-aging-detail.csv"
)

func TestDetectDesktop_History(t *testing.T) {
	for _, c := range []struct {
		dir, name, kind string
	}{
		{testDesktopDir, testValuationDetail, "inventory-history"},
		{testDesktopDir, fileOpenInvoices, "open-invoices"},
		{testDesktopDir, fileUnpaidBills, "unpaid-bills"},
		{testDesktopCasesDir, testCaseJournal, "history"},
	} {
		grid, err := readGrid(fileBytes(t, c.dir, c.name))
		if err != nil {
			t.Fatal(err)
		}
		header, kind := detectDesktop(grid)
		if header != 0 || kind.ID != c.kind {
			t.Errorf("%s: detectDesktop = %d, %q; want 0, %q", c.name, header, kind.ID, c.kind)
		}
		if got := desktopHeader(grid, kind); got != 0 {
			t.Errorf("%s: desktopHeader = %d, want 0", c.name, got)
		}
	}

	bills, err := readGrid(fileBytes(t, testDesktopDir, fileUnpaidBills))
	if err != nil {
		t.Fatal(err)
	}
	if got := desktopHeader(bills, kindOf(t, "open-invoices")); got != -1 {
		t.Errorf("Unpaid Bills as open-invoices: header %d, want -1 (it has no Terms)", got)
	}
	detail, err := readGrid(fileBytes(t, testDesktopDir, testValuationDetail))
	if err != nil {
		t.Fatal(err)
	}
	if got := desktopHeader(detail, kindOf(t, "inventory")); got != -1 {
		t.Errorf("the Valuation Detail as inventory: header %d, want -1 (it has Type)", got)
	}
}

func TestDesktopMapping_History(t *testing.T) {
	for _, c := range []struct {
		dir, name, kind string
		want            map[string]int
	}{
		{testDesktopCasesDir, testCaseJournal, "history", map[string]int{
			"date": 2, "type": 1, "number": 3, "name": 4, "description": 5, "account": 6, "debit": 7, "credit": 8,
		}},
		{testDesktopDir, testValuationDetail, "inventory-history", map[string]int{
			"date": 2, "product": 0, "type": 1, "number": 4, "name": 3, "quantity": 5, "value": -1, "quantity_after": 7, "value_after": 10,
		}},
		{testDesktopDir, fileOpenInvoices, "open-invoices", map[string]int{
			"date": 2, "type": 1, "number": 3, "party": 5, "terms": 6, "due_date": 7, "amount": -1, "open_balance": 10,
		}},
		{testDesktopDir, fileUnpaidBills, "unpaid-bills", map[string]int{
			"date": 2, "type": 1, "number": 3, "party": 4, "due_date": 5, "amount": -1, "open_balance": 7,
		}},
	} {
		kind := kindOf(t, c.kind)
		grid, err := readGrid(fileBytes(t, c.dir, c.name))
		if err != nil {
			t.Fatal(err)
		}
		header := desktopHeader(grid, kind)
		got := desktopMapping(headingsOf(grid[header]), kind)
		if len(got) != len(kind.Fields) {
			t.Errorf("%s: %d fields in the mapping, want %d", c.name, len(got), len(kind.Fields))
		}
		requireColumns(t, c.name, got, c.want)
	}
}

func TestKindForSource(t *testing.T) {
	online := kindOf(t, "inventory-history")
	desktop := online.forSource(api.SourceDesktop)
	required := map[string]bool{}
	for _, f := range desktop.Fields {
		required[f.ID] = f.Required
	}
	if required["value"] || !required["quantity_after"] || !required["value_after"] {
		t.Errorf("Desktop inventory-history: required = %v; want value off, quantity_after and value_after on", required)
	}
	if len(desktop.Fields) != len(online.Fields) {
		t.Errorf("%d fields, want %d", len(desktop.Fields), len(online.Fields))
	}
	for _, f := range kindOf(t, "inventory-history").Fields {
		if f.ID == "value" && !f.Required {
			t.Errorf("forSource changed the fields of the kind itself: %+v", f)
		}
	}
	if got := online.forSource(api.SourceOnline); !reflect.DeepEqual(got, kindOf(t, "inventory-history")) {
		t.Errorf("Online inventory-history = %+v, want the kind itself", got)
	}
	history := kindOf(t, "history")
	if got := history.forSource(api.SourceDesktop); !reflect.DeepEqual(got, history) {
		t.Errorf("Desktop history = %+v, want the kind itself", got)
	}

	data := fileBytes(t, testDesktopDir, testValuationDetail)
	seen := Inspect(testValuationDetail, data, "")
	if !reflect.DeepEqual(seen.Fields, desktop.Fields) {
		t.Errorf("Inspect answered the fields %+v, want the Desktop fields", seen.Fields)
	}
	if seen.Mapping["value"] != -1 {
		t.Fatalf("Mapping[value] = %d, want -1", seen.Mapping["value"])
	}
	if _, err := readSheet(File{Name: testValuationDetail, Kind: "inventory-history", Data: data, Mapping: seen.Mapping, DateFormat: api.FormatMDY}); err != nil {
		t.Errorf("readSheet refused the Desktop mapping: %v", err)
	}
}

func TestDesktopJournal_Blocks(t *testing.T) {
	blocks := readHistory(historySheet(t, testDesktopCasesDir, testCaseJournal))
	if len(blocks) != 5 {
		t.Fatalf("%d blocks, want 5", len(blocks))
	}
	type want struct {
		id, typ, day, number, name string
		lines                      []string
	}
	for i, w := range []want{
		{"101", "Check", "2026-03-05", "1050", "Acme Supply", []string{"Acme Supply", "Acme Supply"}},
		{"102", "Invoice", "2026-03-10", "1001", "Hank Kayak Rentals", []string{"Hank Kayak Rentals", "", ""}},
		{"103", "Deposit", "2026-03-12", "", "Customer One", []string{"Customer One", "Customer Two"}},
		{"104", "General Journal", "2026-03-15", "GJ-1", "", []string{"", ""}},
		{"105", "Bill", "2026-03-20", "B-77", "Lantern Supply", []string{"Lantern Supply", "Lantern Supply"}},
	} {
		b := blocks[i]
		if b.ID != w.id || b.Type != w.typ || b.Day != w.day || b.Number != w.number || b.Name != w.name {
			t.Errorf("block %d = {%q %q %q %q %q}, want %+v", i, b.ID, b.Type, b.Day, b.Number, b.Name, w)
		}
		if len(b.Lines) != len(w.lines) {
			t.Errorf("block %s: %d lines, want %d", w.id, len(b.Lines), len(w.lines))
			continue
		}
		for j, name := range w.lines {
			if b.Lines[j].Name != name {
				t.Errorf("block %s line %d: Name = %q, want %q", w.id, j, b.Lines[j].Name, name)
			}
		}
		if i != 3 && b.Problem != "" {
			t.Errorf("block %s: Problem = %q", w.id, b.Problem)
		}
	}
	if want := fmt.Sprintf(historyNotBalanced, "100.00", "90.00"); blocks[3].Problem != want {
		t.Errorf("block 104: Problem = %q, want %q", blocks[3].Problem, want)
	}
	bill := blocks[4].Lines
	if bill[0].Credit != 125000 || bill[1].Debit != 125000 || bill[1].Description != "Pipe, fittings and fuel" {
		t.Errorf("block 105 lines = %+v, want 125,000 cents and a memo with a comma", bill)
	}
}

// journalWithPadding is the case Journal without its last total row, with lines
// added until it is rows rows below the header. A line ends the file.
func journalWithPadding(t *testing.T, rows int, keepTotal bool) []byte {
	t.Helper()
	lines := strings.Split(strings.TrimRight(string(fileBytes(t, testDesktopCasesDir, testCaseJournal)), "\n"), "\n")
	total := lines[len(lines)-1]
	lines = lines[:len(lines)-1]
	pad := ",,,,\"Lantern Supply\",\"Fuel\",\"5000 Cost of Goods Sold\",1.00,\"\""
	for len(lines)-1 < rows {
		lines = append(lines, pad)
	}
	if keepTotal {
		lines[len(lines)-1] = total
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

func TestDesktopJournal_NoTotalRowIsCut(t *testing.T) {
	kind := kindOf(t, "history")
	cut := journalWithPadding(t, desktopCutRows, false)
	if _, err := ReadTable(cut, kind); err == nil || err.Error() != ProblemCutReport {
		t.Errorf("ReadTable of the cut Journal: error = %v, want %q", err, ProblemCutReport)
	}
	if got := Inspect("cut.csv", cut, ""); !got.Refused || got.Problem != ProblemCutReport {
		t.Errorf("Inspect: Refused = %v, Problem = %q; want the cut report", got.Refused, got.Problem)
	}
	if _, err := ReadTable(journalWithPadding(t, desktopCutRows, true), kind); err != nil {
		t.Errorf("ReadTable of the Journal that ends in a total row: %v", err)
	}
	if _, err := ReadTable(fileBytes(t, testDesktopCasesDir, testCaseJournal), kind); err != nil {
		t.Errorf("ReadTable of the case Journal: %v", err)
	}
}

// journalEndingIn is the padded Journal with its last row replaced by last.
func journalEndingIn(t *testing.T, last string) []byte {
	t.Helper()
	lines := strings.Split(strings.TrimRight(string(journalWithPadding(t, desktopCutRows, false)), "\n"), "\n")
	lines[len(lines)-1] = last
	return []byte(strings.Join(lines, "\n") + "\n")
}

func TestDesktopJournal_TotalRowRule(t *testing.T) {
	kind := kindOf(t, "history")
	for _, c := range []struct {
		name, last string
		cut        bool
	}{
		{"a blank total row", ",,,,,,,5.00,5.00", false},
		{"a total row of spaces", ",\"  \",,,\"  \",,\"  \",5.00,5.00", false},
		{"a Trans # row with an amount only", "\"999\",,,,,,,5.00,5.00", true},
		{"a line with an account", ",,,,,,\"1000 Checking\",5.00,5.00", true},
	} {
		_, err := ReadTable(journalEndingIn(t, c.last), kind)
		if got := err != nil && err.Error() == ProblemCutReport; got != c.cut {
			t.Errorf("%s: cut = %v (error %v), want %v", c.name, got, err, c.cut)
		}
	}

	// A workbook cell keeps its spaces; the predicate trims them.
	mapping := map[string]int{"account": 6, "name": 4, "debit": 7, "credit": 8}
	spaces := []string{"", "", "", "", "  ", "", "  ", "5.00", "5.00"}
	if !desktopJournalTotal(spaces, 0, mapping) {
		t.Errorf("a row of spaces with an amount is not a total row")
	}

	// The reader and the cut rule share the predicate: a row of spaces is no line.
	data := []byte("\"Trans #\",\"Type\",\"Date\",\"Num\",\"Name\",\"Memo\",\"Account\",\"Debit\",\"Credit\"\n" +
		"\"1\",\"Check\",\"03/05/2026\",\"1\",\"A\",,\"1000 Checking\",\"\",\"5.00\"\n" +
		",,,,\"A\",,\"6100 Supplies\",5.00,\"\"\n" +
		",,,,\"  \",,\"  \",5.00,5.00\n")
	table, err := ReadTable(data, kind)
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Rows) != 2 {
		t.Errorf("%d rows, want 2 (the row of spaces is a total row)", len(table.Rows))
	}
}

func countTypes(table Table, column int) map[string]int {
	counts := map[string]int{}
	for _, row := range table.Rows {
		counts[row.Cells[column]]++
	}
	return counts
}

func TestDesktopTable_ValuationDetail(t *testing.T) {
	table := readDesktopTable(t, testValuationDetail, "inventory-history")
	if len(table.Rows) != 1228 {
		t.Fatalf("%d rows, want 1228", len(table.Rows))
	}
	for _, row := range table.Rows {
		if strings.TrimSpace(row.Cells[0]) == "" {
			t.Fatalf("row %d has no item in column 0", row.Number)
		}
		for _, group := range row.Group {
			if group == "Inventory" {
				t.Fatalf("row %d: Group = %q holds the item type", row.Number, row.Group)
			}
		}
		if len(row.Group) == 0 || row.Group[len(row.Group)-1] != row.Cells[0] {
			t.Fatalf("row %d: Group = %q, Cells[0] = %q; want the innermost group in column 0", row.Number, row.Group, row.Cells[0])
		}
	}
	first := table.Rows[0]
	if first.Number != 4 || first.Cells[1] != "Inventory Adjust" || first.Cells[2] != "12/31/2025" ||
		first.Cells[5] != "3" || first.Cells[7] != "3" || first.Cells[10] != "0.00" {
		t.Errorf("first row = %d %q", first.Number, first.Cells)
	}
	want := map[string]int{"Sales Receipt": 844, "Inventory Adjust": 247, "Bill": 117, "Item Receipt": 18, "Credit Card Charge": 1, "Credit": 1}
	if got := countTypes(table, 1); !reflect.DeepEqual(got, want) {
		t.Errorf("rows by type = %v, want %v", got, want)
	}
}

func TestDesktopTable_OpenInvoices(t *testing.T) {
	table := readDesktopTable(t, fileOpenInvoices, "open-invoices")
	if len(table.Rows) != 22 {
		t.Fatalf("%d rows, want 22", len(table.Rows))
	}
	want := map[string]int{"Invoice": 17, "Payment": 3, "Check": 2}
	if got := countTypes(table, 1); !reflect.DeepEqual(got, want) {
		t.Errorf("rows by type = %v, want %v", got, want)
	}
	byNumber := map[int]Row{}
	for _, row := range table.Rows {
		byNumber[row.Number] = row
	}
	if got, want := byNumber[4].Group, []string{"Current"}; !reflect.DeepEqual(got, want) {
		t.Errorf("row 4: Group = %q, want %q", got, want)
	}
	if got, want := byNumber[7].Group, []string{"1 - 30"}; !reflect.DeepEqual(got, want) {
		t.Errorf("row 7: Group = %q, want %q", got, want)
	}
	if got := sumColumnCents(t, fileOpenInvoices, table.Rows, 10); got != 7645480 {
		t.Errorf("sum of Open Balance = %d, want 7645480", got)
	}
}

func TestDesktopTable_UnpaidBills(t *testing.T) {
	table := readDesktopTable(t, fileUnpaidBills, "unpaid-bills")
	if len(table.Rows) != 22 {
		t.Fatalf("%d rows, want 22", len(table.Rows))
	}
	want := map[string]int{"Bill": 17, "Item Receipt": 3, "Credit": 2}
	if got := countTypes(table, 1); !reflect.DeepEqual(got, want) {
		t.Errorf("rows by type = %v, want %v", got, want)
	}
	for _, row := range table.Rows {
		if len(row.Group) != 1 {
			t.Errorf("row %d: Group = %q, want the aging bucket only", row.Number, row.Group)
		}
	}
	if got := sumColumnCents(t, fileUnpaidBills, table.Rows, 7); got != 364140 {
		t.Errorf("sum of Open Balance = %d, want 364140", got)
	}
}

// The old Desktop Open Invoices and Unpaid Bills files (no Name column) read as
// before: the party is the group path. Task 8h removes them.
func TestDesktopTable_OldOpenItems(t *testing.T) {
	for _, c := range []struct {
		name, kind string
		side       *openSide
		rows       int
		column     int
		sum        int64
		parties    map[int]string
	}{
		{"desktop-open-invoices.csv", api.KindOpenInvoices, openInvoicesSide, 21, 9, 7580480, map[int]string{
			4:  "Paola Sanand:26-0578- 313 Flofl Zouzorc Rd",
			77: "Dosza Joussn LLC:Dosza Joussn LLC - Other",
		}},
		{"desktop-unpaid-bills.csv", api.KindUnpaidBills, unpaidBillsSide, 22, 6, 364140, map[int]string{
			3:  "Worket Licktreartre Company",
			26: "Dosza Joussn  LLC",
		}},
	} {
		table := readDesktopTable(t, c.name, c.kind)
		if len(table.Rows) != c.rows {
			t.Fatalf("%s: %d rows, want %d", c.name, len(table.Rows), c.rows)
		}
		if got := sumColumnCents(t, c.name, table.Rows, c.column); got != c.sum {
			t.Errorf("%s: sum of Open Balance = %d, want %d", c.name, got, c.sum)
		}
		data := fileBytes(t, testDesktopDir, c.name)
		seen := Inspect(c.name, data, "")
		s, err := readSheet(File{Name: c.name, Kind: c.kind, Data: data, Mapping: seen.Mapping, DateFormat: seen.DateFormat})
		if err != nil {
			t.Fatal(err)
		}
		r := newRun(api.PlanRequest{Date: testCaseDate}, testCounter(), map[string]sheet{c.kind: s})
		parties := map[int]string{}
		for _, row := range s.table.Rows {
			parties[row.Number] = readOpenRow(r, c.side, s, row).party
		}
		for number, want := range c.parties {
			if parties[number] != want {
				t.Errorf("%s row %d: party %q, want %q", c.name, number, parties[number], want)
			}
		}
	}
}

// The party of a Desktop aging row is its Name cell, never the aging bucket
// (the group) the row is under.
func TestDesktopHistory_AgingParty(t *testing.T) {
	for _, c := range []struct {
		name, kind string
		side       *openSide
		column     int
	}{
		{fileOpenInvoices, api.KindOpenInvoices, openInvoicesSide, 5},
		{fileUnpaidBills, api.KindUnpaidBills, unpaidBillsSide, 4},
	} {
		data := fileBytes(t, testDesktopDir, c.name)
		seen := Inspect(c.name, data, "")
		s, err := readSheet(File{Name: c.name, Kind: c.kind, Data: data, Mapping: seen.Mapping, DateFormat: seen.DateFormat})
		if err != nil {
			t.Fatal(err)
		}
		r := newRun(api.PlanRequest{Date: testCaseDate}, testCounter(), map[string]sheet{c.kind: s})
		for _, row := range s.table.Rows {
			o := readOpenRow(r, c.side, s, row)
			if want := strings.TrimSpace(row.Cells[c.column]); o.party != want || want == "" {
				t.Errorf("%s row %d: party %q, want the Name cell %q", c.name, row.Number, o.party, want)
			}
			for _, bucket := range row.Group {
				if o.party == bucket {
					t.Errorf("%s row %d: the bucket %q is the party", c.name, row.Number, bucket)
				}
			}
		}
	}
	ar := readDesktopTable(t, fileOpenInvoices, api.KindOpenInvoices)
	if got := sumColumnCents(t, fileOpenInvoices, ar.Rows, 10); got != 7645480 {
		t.Errorf("A/R sum of Open Balance = %d, want 7645480", got)
	}
	ap := readDesktopTable(t, fileUnpaidBills, api.KindUnpaidBills)
	if got := sumColumnCents(t, fileUnpaidBills, ap.Rows, 7); got != 364140 {
		t.Errorf("A/P sum of Open Balance = %d, want 364140", got)
	}
}
