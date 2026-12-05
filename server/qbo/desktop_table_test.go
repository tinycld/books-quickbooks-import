package qbo

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

func TestParseDesktopDay(t *testing.T) {
	for text, want := range map[string]string{
		"Nov 30, 26":        "2026-11-30",
		"Nov 30, 2026":      "2026-11-30",
		"November 30, 2026": "2026-11-30",
		"2026-11-30":        "2026-11-30",
		"Jan 5, 99":         "1999-01-05",
		"Jan 5, 68":         "2068-01-05",
		"Jan 5, 69":         "1969-01-05",
	} {
		got, ok := parseDesktopDay(text)
		if !ok || got != want {
			t.Errorf("parseDesktopDay(%q) = %q, %v; want %q", text, got, ok, want)
		}
	}
	for _, text := range []string{"Feb 30, 26", "As of Nov 30, 2026", ""} {
		if got, ok := parseDesktopDay(text); ok {
			t.Errorf("parseDesktopDay(%q) = %q, ok; want not ok", text, got)
		}
	}
}

func readDesktopTable(t *testing.T, name, kind string) Table {
	t.Helper()
	table, err := ReadTable(fileBytes(t, testDesktopDir, name), kindOf(t, kind))
	if err != nil {
		t.Fatalf("ReadTable(%s): %v", name, err)
	}
	if table.Source != api.SourceDesktop {
		t.Errorf("%s: Source = %q, want %q", name, table.Source, api.SourceDesktop)
	}
	return table
}

func TestDesktopTable_TrialBalance(t *testing.T) {
	name := "desktop-trial-balance-cash.csv"
	table := readDesktopTable(t, name, "balances")
	if table.AsOf != "2026-11-30" {
		t.Errorf("AsOf = %q, want 2026-11-30", table.AsOf)
	}
	if len(table.Rows) != 121 {
		t.Fatalf("%d rows, want 121", len(table.Rows))
	}
	if first := table.Rows[0]; first.Number != 3 || first.Cells[0] != "Cash" {
		t.Errorf("first row = %d %q, want 3 Cash", first.Number, first.Cells[0])
	}
	for _, row := range table.Rows {
		if strings.EqualFold(row.Cells[0], "TOTAL") {
			t.Errorf("row %d is the TOTAL row", row.Number)
		}
	}
	debit := sumColumnCents(t, name, table.Rows, 1)
	credit := sumColumnCents(t, name, table.Rows, 2)
	if debit != 144163958 || credit != debit {
		t.Errorf("debit = %d, credit = %d, want 144163958 for both", debit, credit)
	}
}

func TestDesktopTable_InventoryValuation(t *testing.T) {
	name := "desktop-inventory-valuation.csv"
	table := readDesktopTable(t, name, "inventory")
	if len(table.Rows) != 102 {
		t.Fatalf("%d rows, want 102", len(table.Rows))
	}
	sprayvisor := "1/2 Face Sprayvisor - Large (1/2 Face Sprayvisor 8457 Series - Large)"
	found := false
	for _, row := range table.Rows {
		switch row.Cells[0] {
		case "Inventory", "Total Inventory", "TOTAL":
			t.Errorf("row %d (%q) is a group or total row", row.Number, row.Cells[0])
		case sprayvisor:
			found = true
			if row.Cells[1] != "3" || row.Cells[4] != "90.57" {
				t.Errorf("%s: quantity %q, value %q; want 3 and 90.57", sprayvisor, row.Cells[1], row.Cells[4])
			}
		}
		if len(row.Group) != 0 {
			t.Errorf("row %d: Group = %q, want none (the item type is dropped)", row.Number, row.Group)
		}
	}
	if !found {
		t.Errorf("no row named %q", sprayvisor)
	}
	if got := sumColumnCents(t, name, table.Rows, 4); got != 2046717 {
		t.Errorf("sum of the value column = %d, want 2046717", got)
	}
}

func TestDesktopTable_SubItems(t *testing.T) {
	data := fileBytes(t, testDesktopCasesDir, "case-inventory-subitems.csv")
	table, err := ReadTable(data, kindOf(t, "inventory"))
	if err != nil {
		t.Fatal(err)
	}
	if table.Source != api.SourceDesktop || len(table.Rows) != 4 {
		t.Fatalf("Source = %q, %d rows; want Desktop and 4", table.Source, len(table.Rows))
	}
	want := map[string][]string{
		"Pad - Large (Prefilter pad, large)":      {"Pads"},
		"Pad - Small (Prefilter pad, small)":      {"Pads"},
		"Spare Filter (Spare filter cartridge)":   nil,
		"Dust Mask Kit (Dust mask kit, complete)": nil,
	}
	seen := map[string]bool{}
	for _, row := range table.Rows {
		seen[row.Cells[0]] = true
		group, ok := want[row.Cells[0]]
		if !ok {
			t.Errorf("unexpected row %q", row.Cells[0])
			continue
		}
		if len(group) == 0 && len(row.Group) != 0 || len(group) > 0 && !reflect.DeepEqual(row.Group, group) {
			t.Errorf("%s: Group = %q, want %q", row.Cells[0], row.Group, group)
		}
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("missing row %q", name)
		}
	}
}

// An item named like a total is a data row unless the text after "Total " is an
// open group.
func TestDesktopTable_TotalNeedsOpenGroup(t *testing.T) {
	text := ",\"On Hand\",\"U/M\",\"Avg Cost\",\"Asset Value\"\n" +
		"\"Inventory\",,,,\n" +
		"\"Total Station\",1,\"ea\",5.00,5.00\n" +
		"\"Total Inventory\",1,,,5.00\n" +
		"\"TOTAL\",1,,,5.00\n"
	table, err := ReadTable([]byte(text), kindOf(t, "inventory"))
	if err != nil {
		t.Fatal(err)
	}
	if len(table.Rows) != 1 || table.Rows[0].Cells[0] != "Total Station" {
		t.Errorf("rows = %v, want one row, Total Station", table.Rows)
	}
}

func TestDesktopTable_OpenPurchaseOrders(t *testing.T) {
	table := readDesktopTable(t, "desktop-open-po.csv", "purchase-orders")
	if len(table.Rows) != 11 {
		t.Fatalf("%d rows, want 11", len(table.Rows))
	}
	first, second := table.Rows[0], table.Rows[1]
	if first.Number != 4 || first.Cells[0] != "2 Mil Poly" || first.Cells[2] != "12/22/25" ||
		first.Cells[3] != "Worket Licktreartre Company" || first.Cells[10] != "6" || first.Cells[11] != "162.00" {
		t.Errorf("first row = %d %q", first.Number, first.Cells)
	}
	if second.Cells[0] != "6 Mil Poly (6 MIL 20X100 CLR POLY)" {
		t.Errorf("second row product = %q", second.Cells[0])
	}
	pairs := map[string]bool{}
	for _, row := range table.Rows {
		pairs[fmt.Sprintf("%s|%s", row.Cells[2], row.Cells[3])] = true
	}
	if len(pairs) != 2 {
		t.Errorf("%d distinct pairs of number and vendor, want 2: %v", len(pairs), pairs)
	}
}

// agingRows reads an aging file and checks its row count and the sum of its
// Open Balance column; the group and total rows are never data.
func agingRows(t *testing.T, name, kind string, rows, column int, sum int64) Table {
	t.Helper()
	table := readDesktopTable(t, name, kind)
	if len(table.Rows) != rows {
		t.Fatalf("%s: %d rows, want %d", name, len(table.Rows), rows)
	}
	for _, row := range table.Rows {
		if strings.TrimSpace(row.Cells[1]) == "" {
			t.Errorf("%s row %d (%q) has no type: a group or total row", name, row.Number, row.Cells)
		}
	}
	if got := sumColumnCents(t, name, table.Rows, column); got != sum {
		t.Errorf("%s: sum of Open Balance = %d, want %d", name, got, sum)
	}
	return table
}

func TestDesktopTable_ARAging(t *testing.T) {
	table := agingRows(t, "desktop-ar-aging-detail.csv", api.KindOpenInvoices, 22, 10, 7645480)
	party := "Jennie Viljendm:26-0655 1453 Jillm End Pkwy D375"
	found := false
	for _, row := range table.Rows {
		if row.Cells[3] == "089345" {
			found = true
			if row.Cells[5] != party || row.Cells[10] != "650.00" {
				t.Errorf("089345: name %q, open balance %q; want %q and 650.00", row.Cells[5], row.Cells[10], party)
			}
		}
	}
	if !found {
		t.Errorf("no row of invoice 089345")
	}
}

func TestDesktopTable_APAging(t *testing.T) {
	table := agingRows(t, "desktop-ap-aging-detail.csv", api.KindUnpaidBills, 22, 7, 364140)
	// The sheet has no Amount column, so the amount field of the kind has no column to map.
	if slices.Contains(table.Headings, "Amount") {
		t.Errorf("headings %q have an Amount column; want none", table.Headings)
	}
	party := "Dosza Joussn  LLC"
	found := false
	for _, row := range table.Rows {
		if row.Cells[2] == "06/01/2024" {
			found = true
			if row.Cells[4] != party || row.Cells[7] != "2000.00" {
				t.Errorf("06/01/2024 bill: name %q, open balance %q; want %q and 2000.00", row.Cells[4], row.Cells[7], party)
			}
		}
	}
	if !found {
		t.Errorf("no bill dated 06/01/2024")
	}
}

func TestDesktopTable_AccrualTrialBalance(t *testing.T) {
	name := "desktop-trial-balance.csv"
	table := readDesktopTable(t, name, "balances")
	if table.AsOf != "2026-11-30" {
		t.Errorf("AsOf = %q, want 2026-11-30", table.AsOf)
	}
	if len(table.Rows) != 122 {
		t.Fatalf("%d rows, want 122", len(table.Rows))
	}
	debit := sumColumnCents(t, name, table.Rows, 1)
	credit := sumColumnCents(t, name, table.Rows, 2)
	if debit != 147202034 || credit != debit {
		t.Errorf("debit = %d, credit = %d, want 147202034 for both", debit, credit)
	}
	receivable, payable := 0, 0
	for _, row := range table.Rows {
		switch {
		case strings.Contains(row.Cells[0], "1200 Accounts Receivable"):
			receivable++
			if cents := cellCents(t, name, row, 1); cents != 7645480 {
				t.Errorf("Accounts Receivable debit %q, want 7645480 cents", row.Cells[1])
			}
		case strings.Contains(row.Cells[0], "2150 Accounts Payable"):
			payable++
			if cents := cellCents(t, name, row, 2); cents != 364140 {
				t.Errorf("Accounts Payable credit %q, want 364140 cents", row.Cells[2])
			}
		}
	}
	if receivable != 1 {
		t.Errorf("%d Accounts Receivable rows, want 1", receivable)
	}
	if payable != 1 {
		t.Errorf("%d Accounts Payable rows, want 1", payable)
	}
}

// cellCents parses the amount in a column of a row and stops the test when the
// cell is not an amount.
func cellCents(t *testing.T, name string, row Row, column int) int64 {
	t.Helper()
	cents, ok := ParseCents(row.Cells[column])
	if !ok {
		t.Fatalf("%s row %d: column %d %q is not an amount", name, row.Number, column, row.Cells[column])
	}
	return cents
}

// desktopTrialBalanceText is a Desktop Trial Balance of rows account rows.
func desktopTrialBalanceText(rows int, total bool) []byte {
	var b strings.Builder
	b.WriteString(",\"Nov 30, 26\"\n,\"Debit\",\"Credit\"\n")
	for i := range rows {
		fmt.Fprintf(&b, "\"Account %d\",1.00,\"\"\n", i)
	}
	if total {
		b.WriteString("\"TOTAL\",1.00,1.00\n")
	}
	return []byte(b.String())
}

func TestDesktopCutReport(t *testing.T) {
	balances := kindOf(t, "balances")
	cut := desktopTrialBalanceText(desktopCutRows, false)
	grid, err := readGrid(cut)
	if err != nil {
		t.Fatal(err)
	}
	if !desktopCut(grid, 1, balances) {
		t.Error("desktopCut = false for 32,768 rows and no TOTAL row")
	}
	got := Inspect("cut.csv", cut, "")
	if !got.Refused || got.Problem != ProblemCutReport || got.Source != api.SourceDesktop {
		t.Errorf("Inspect: Refused = %v, Problem = %q, Source = %q; want the cut report of Desktop", got.Refused, got.Problem, got.Source)
	}
	if _, err := ReadTable(cut, balances); err == nil || err.Error() != ProblemCutReport {
		t.Errorf("ReadTable error = %v, want %q", err, ProblemCutReport)
	}

	full := desktopTrialBalanceText(desktopCutRows, true)
	grid, err = readGrid(full)
	if err != nil {
		t.Fatal(err)
	}
	if desktopCut(grid, 1, balances) {
		t.Error("desktopCut = true for a file that ends in a TOTAL row")
	}
	if got := Inspect("full.csv", full, ""); !got.Refused || got.Problem != ProblemTooManyRows {
		t.Errorf("Inspect with TOTAL: Refused = %v, Problem = %q; want %q", got.Refused, got.Problem, ProblemTooManyRows)
	}

	// One row short of the limit below the header: not cut.
	edge := desktopTrialBalanceText(desktopCutRows-1, false)
	grid, err = readGrid(edge)
	if err != nil {
		t.Fatal(err)
	}
	if desktopCut(grid, 1, balances) {
		t.Error("desktopCut = true for 32,767 rows below the header and no TOTAL row")
	}
	if got := Inspect("edge.csv", edge, ""); got.Problem == ProblemCutReport {
		t.Errorf("Inspect: Problem = %q for 32,767 rows below the header", got.Problem)
	}

	short := desktopTrialBalanceText(100, false)
	grid, err = readGrid(short)
	if err != nil {
		t.Fatal(err)
	}
	if desktopCut(grid, 1, balances) {
		t.Error("desktopCut = true for 100 rows")
	}
}
