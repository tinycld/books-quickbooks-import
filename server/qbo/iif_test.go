package qbo

import (
	"reflect"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The IIF reader against the hand-built cases of tests/fixtures/qbd-cases and
// the anonymized sample of tests/fixtures/qbd (never edited).

const testDesktopCasesDir = "../../tests/fixtures/qbd-cases"

func readCaseIIF(t *testing.T) iifFile {
	t.Helper()
	file, err := readIIF(fileBytes(t, testDesktopCasesDir, "case-lists.iif"))
	if err != nil {
		t.Fatalf("readIIF(case-lists.iif): %v", err)
	}
	return file
}

func readRealIIF(t *testing.T) iifFile {
	t.Helper()
	file, err := readIIF(fileBytes(t, testDesktopDir, "desktop-lists.iif"))
	if err != nil {
		t.Fatalf("readIIF(desktop-lists.iif): %v", err)
	}
	return file
}

func TestIsIIF(t *testing.T) {
	filler := strings.Repeat("a,b\n", 20)
	cases := []struct {
		name string
		text string
		want bool
	}{
		{"hdr first line", "!HDR\tPROD\nHDR\tx\n", true},
		{"cust on the third line", "a\tb\nc\td\n!CUST\tNAME\n", true},
		{"accnt on line 20", strings.Repeat("a,b\n", 19) + "!ACCNT\tNAME\n", true},
		{"csv", "Account Name,Type\nCash,Bank\n", false},
		{"empty", "", false},
		{"accnt on line 21", filler + "!ACCNT\tNAME\n", false},
		{"hdr without a tab", "!HDR\n", false},
	}
	for _, c := range cases {
		if got := isIIF([]byte(c.text)); got != c.want {
			t.Errorf("%s: isIIF = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestReadIIF_Case(t *testing.T) {
	file := readCaseIIF(t)
	if file.Product != "QuickBooks Premier" {
		t.Errorf("Product = %q", file.Product)
	}
	if file.ExportDay != "2026-12-01" {
		t.Errorf("ExportDay = %q", file.ExportDay)
	}
	for list, want := range map[string]int{iifAccounts: 3, iifCustomers: 2, iifVendors: 1, iifItems: 2} {
		got := file.Lists[list]
		if got == nil {
			t.Errorf("%s: list is absent", list)
			continue
		}
		if len(got.Rows) != want {
			t.Errorf("%s: %d rows, want %d", list, len(got.Rows), want)
		}
	}
	if _, ok := file.Lists[iifOtherNames]; ok {
		t.Error("OTHERNAME is present, the file has no !OTHERNAME line")
	}
	if len(file.Lists) != 4 {
		t.Errorf("%d lists, want 4 (CLASS, CUSTNAMEDICT and the END line are left out)", len(file.Lists))
	}

	customers := file.Lists[iifCustomers]
	first := customers.Rows[0]
	if first.Number != 12 {
		t.Errorf("first CUST row: Number = %d, want 12", first.Number)
	}
	if got := customers.cell(first, "NAME"); got != "Fairview High School" {
		t.Errorf("NAME = %q", got)
	}
	if got := customers.cell(first, "HIDDEN"); got != "N" {
		t.Errorf("HIDDEN (last column) = %q", got)
	}
	if got := customers.cell(first, "NOPE"); got != "" {
		t.Errorf("NOPE = %q, want empty", got)
	}
	short := customers.Rows[1]
	if len(short.Cells) != len(first.Cells) {
		t.Errorf("a short row has %d cells, want it padded to %d", len(short.Cells), len(first.Cells))
	}
	if got := customers.cell(short, "HIDDEN"); got != "" {
		t.Errorf("HIDDEN of a short row = %q, want empty", got)
	}
	var nilList *iifList
	if got := nilList.cell(first, "NAME"); got != "" {
		t.Errorf("a nil list answers %q", got)
	}
}

func TestReadIIF_Quotes(t *testing.T) {
	file := readCaseIIF(t)
	customers := file.Lists[iifCustomers]
	row := customers.Rows[0]
	for column, want := range map[string]string{
		"BALANCE": "18,766.49",
		"BADDR2":  "Fairview City, DE 19458",
		"NOTE":    `He said "no"`,
	} {
		if got := customers.cell(row, column); got != want {
			t.Errorf("%s = %q, want %q", column, got, want)
		}
	}
	items := file.Lists[iifItems]
	if got := items.cell(items.Rows[0], "NAME"); got != "4' Blades" {
		t.Errorf("item NAME = %q, want %q", got, "4' Blades")
	}
}

func TestReadIIF_ColumnsByName(t *testing.T) {
	vendors := readCaseIIF(t).Lists[iifVendors]
	row := vendors.Rows[0]
	if got := vendors.cell(row, "NAME"); got != "Cedar Supply" {
		t.Errorf("NAME = %q", got)
	}
	if got := vendors.cell(row, "HIDDEN"); got != "Y" {
		t.Errorf("HIDDEN = %q", got)
	}
	if want := map[string]int{"HIDDEN": 0, "NAME": 1, "REFNUM": 2, "PHONE1": 3}; !reflect.DeepEqual(vendors.Columns, want) {
		t.Errorf("Columns = %v, want %v", vendors.Columns, want)
	}
}

func TestReadIIF_NotIIF(t *testing.T) {
	_, err := readIIF([]byte("Account Name,Type\nCash,Bank\n"))
	if got := problemText(err); got != ProblemNoKind {
		t.Errorf("problem = %q, want %q", got, ProblemNoKind)
	}
}

func TestReadIIF_NulByte(t *testing.T) {
	text := "!HDR\tPROD\nHDR\tQuickBooks\n!VEND\tNAME\nVEND\tCaf\xe9\x00\n"
	_, err := readIIF([]byte(text))
	if got := problemText(err); got != ProblemNotTable {
		t.Errorf("problem = %q, want %q", got, ProblemNotTable)
	}
	got := Inspect("a.iif", []byte(text), "")
	if got.Problem != ProblemNotTable {
		t.Errorf("Inspect problem = %q, want %q", got.Problem, ProblemNotTable)
	}
	if _, err := readIIF([]byte("!HDR\tPROD\nHDR\tQuickBooks\n!VEND\tNAME\nVEND\tCaf\xe9\n")); err != nil {
		t.Errorf("Windows-1252 without NUL: %v", err)
	}
}

func TestReadTable_RefusesLists(t *testing.T) {
	kind, _ := KindByID("lists")
	csv := []byte("Account Name,Type\nCash,Bank\n")
	if _, err := ReadTable(csv, kind); problemText(err) != ProblemNoKind {
		t.Errorf("ReadTable problem = %q, want %q", problemText(err), ProblemNoKind)
	}
	_, err := readSheet(File{Name: "a.csv", Kind: "lists", Data: csv})
	if err == nil || !strings.Contains(err.Error(), ProblemNoKind) {
		t.Errorf("readSheet error = %v, want the text %q", err, ProblemNoKind)
	}
}

func TestReadIIF_Real(t *testing.T) {
	file := readRealIIF(t)
	if file.ExportDay != "2026-12-01" {
		t.Errorf("ExportDay = %q", file.ExportDay)
	}
	hidden := map[string]int{iifAccounts: 134, iifCustomers: 25, iifVendors: 352, iifItems: 10}
	for list, want := range map[string]int{iifAccounts: 237, iifCustomers: 884, iifVendors: 1033, iifItems: 161} {
		l := file.Lists[list]
		if l == nil || len(l.Rows) != want {
			t.Errorf("%s: want %d rows, got %v", list, want, l)
			continue
		}
		count := 0
		for _, row := range l.Rows {
			if l.cell(row, "HIDDEN") == "Y" {
				count++
			}
		}
		if count != hidden[list] {
			t.Errorf("%s: %d hidden rows, want %d", list, count, hidden[list])
		}
	}
	others := file.Lists[iifOtherNames]
	if others == nil || len(others.Rows) != 0 {
		t.Errorf("OTHERNAME: want a list with 0 rows, got %v", others)
	}

	accounts := file.Lists[iifAccounts]
	if row := accounts.Rows[0]; row.Number != 4 || accounts.cell(row, "NAME") != "Cash" {
		t.Errorf("first ACCNT row: Number = %d, NAME = %q", row.Number, accounts.cell(row, "NAME"))
	}
	customers := file.Lists[iifCustomers]
	if row := customers.Rows[0]; row.Number != 455 || customers.cell(row, "NAME") != "Chitbr Steh Chithy" {
		t.Errorf("first CUST row: Number = %d, NAME = %q", row.Number, customers.cell(row, "NAME"))
	}
	for list, l := range file.Lists {
		for _, row := range l.Rows {
			for _, cell := range row.Cells {
				if strings.ContainsRune(cell, '�') {
					t.Fatalf("%s line %d: a cell holds U+FFFD: %q", list, row.Number, cell)
				}
			}
		}
	}
}

func TestInspect_Lists(t *testing.T) {
	name := "desktop-lists.iif"
	data := fileBytes(t, testDesktopDir, name)
	want := []api.KindCount{{Kind: "accounts", Rows: 237}, {Kind: "customers", Rows: 884}, {Kind: "vendors", Rows: 1033}, {Kind: "products", Rows: 161}}
	for _, force := range []string{"", "accounts"} {
		got := Inspect(name, data, force)
		if got.Kind != "lists" || got.Source != api.SourceDesktop {
			t.Errorf("force %q: Kind = %q, Source = %q", force, got.Kind, got.Source)
		}
		if got.RowCount != 2315 {
			t.Errorf("force %q: RowCount = %d, want 2315", force, got.RowCount)
		}
		if !reflect.DeepEqual(got.Lists, want) {
			t.Errorf("force %q: Lists = %v, want %v", force, got.Lists, want)
		}
		if got.Refused || got.Problem != "" {
			t.Errorf("force %q: Refused = %v, Problem = %q", force, got.Refused, got.Problem)
		}
		if len(got.Fields) != 0 || len(got.Headings) != 0 || len(got.Mapping) != 0 || got.DateFormat != "" || got.AsOf != "" {
			t.Errorf("force %q: fields, headings, mapping, date format and as-of must be empty: %+v", force, got)
		}
	}
	kind, ok := KindByID("lists")
	if !ok || kind.ID != "lists" || kind.Name != "Lists" || kind.Export != api.KindListsExport || kind.Fields == nil || len(kind.Fields) != 0 {
		t.Errorf("KindByID(lists) = %+v, %v", kind, ok)
	}
	for _, k := range Kinds() {
		if k.ID == "lists" {
			t.Error("Kinds() holds the kind lists")
		}
	}
}

func TestInspect_ListsProblems(t *testing.T) {
	got := Inspect("none.iif", fileBytes(t, testDesktopCasesDir, "case-lists-no-lists.iif"), "")
	if got.Kind != "lists" || got.Problem != ProblemNoDataRows || got.Refused {
		t.Errorf("no lists: Kind = %q, Problem = %q, Refused = %v", got.Kind, got.Problem, got.Refused)
	}

	var big strings.Builder
	big.WriteString("!HDR\tPROD\tDATE\nHDR\tQuickBooks Premier\t2026-12-01\n!VEND\tNAME\tHIDDEN\n")
	for i := 0; i <= api.MaxDataRows; i++ {
		big.WriteString("VEND\tVendor\tN\n")
	}
	got = Inspect("big.iif", []byte(big.String()), "")
	if !got.Refused || got.Problem != ProblemTooManyRows {
		t.Errorf("20,001 rows: Refused = %v, Problem = %q", got.Refused, got.Problem)
	}

	got = Inspect("a.csv", []byte("Account Name,Type\nCash,Bank\n"), "lists")
	if got.Problem != ProblemNoKind || got.Refused {
		t.Errorf("CSV forced to lists: Problem = %q, Refused = %v", got.Problem, got.Refused)
	}
}
