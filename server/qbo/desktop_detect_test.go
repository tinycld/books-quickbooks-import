package qbo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

func TestDetectDesktop_Real(t *testing.T) {
	for _, c := range []struct {
		name   string
		kind   string
		header int
	}{
		{"desktop-trial-balance-cash.csv", "balances", 1},
		{"desktop-inventory-valuation.csv", "inventory", 0},
		{"desktop-open-po.csv", "purchase-orders", 0},
	} {
		grid, err := readGrid(fileBytes(t, testDesktopDir, c.name))
		if err != nil {
			t.Fatal(err)
		}
		header, kind := detectDesktop(grid)
		if header != c.header || kind.ID != c.kind {
			t.Errorf("%s: detectDesktop = %d, %q; want %d, %q", c.name, header, kind.ID, c.header, c.kind)
		}
		if got := desktopHeader(grid, kind); got != c.header {
			t.Errorf("%s: desktopHeader = %d, want %d", c.name, got, c.header)
		}
	}
}

// The A/R and A/P Aging Detail of Desktop: the Name column is the party.
func TestDetectDesktop_Aging(t *testing.T) {
	for _, c := range []struct {
		name, kind string
		want       map[string]int
	}{
		{"desktop-ar-aging-detail.csv", api.KindOpenInvoices, map[string]int{
			"date": 2, "type": 1, "number": 3, "party": 5, "terms": 6, "due_date": 7, "amount": -1, "open_balance": 10,
		}},
		{"desktop-ap-aging-detail.csv", api.KindUnpaidBills, map[string]int{
			"date": 2, "type": 1, "number": 3, "party": 4, "due_date": 5, "amount": -1, "open_balance": 7,
		}},
	} {
		data := fileBytes(t, testDesktopDir, c.name)
		grid, err := readGrid(data)
		if err != nil {
			t.Fatal(err)
		}
		if header, kind := detectDesktop(grid); header != 0 || kind.ID != c.kind {
			t.Errorf("%s: detectDesktop = %d, %q; want 0, %q", c.name, header, kind.ID, c.kind)
		}
		got := Inspect(c.name, data, "")
		requireKind(t, c.name, got, c.kind)
		if got.Source != api.SourceDesktop {
			t.Errorf("%s: Source = %q, want %q", c.name, got.Source, api.SourceDesktop)
		}
		requireColumns(t, c.name, got.Mapping, c.want)
	}
}

// Spec 3.3.10: the Desktop Open Invoices and Unpaid Bills reports have no Name
// column; they are refused, not read.
func TestDetectDesktop_OldLayoutsAreRefused(t *testing.T) {
	requireOldLayoutRefused(t, "desktop-open-invoices.csv", fileBytes(t, testDesktopDir, "desktop-open-invoices.csv"), api.SourceDesktop, api.KindOpenInvoices,
		"This is the Open Invoices report. Export the A/R Aging Detail report as of the starting date.")
	requireOldLayoutRefused(t, "desktop-unpaid-bills.csv", fileBytes(t, testDesktopDir, "desktop-unpaid-bills.csv"), api.SourceDesktop, api.KindUnpaidBills,
		"This is the Unpaid Bills report. Export the A/P Aging Detail report as of the starting date.")
}

// Review focus 1: no Online file takes the Desktop branch.
func TestDetectDesktop_OnlineFilesStayOnline(t *testing.T) {
	var names []string
	names = append(names, testRealFiles...)
	for _, f := range testHistoryFiles {
		names = append(names, f.name)
	}
	names = append(names, testXLSFiles...)
	for _, name := range names {
		data := fileBytes(t, testRealDir, name)
		grid, err := readGrid(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if header, _ := detectDesktop(grid); header != -1 {
			t.Errorf("%s: detectDesktop = %d, want -1", name, header)
		}
		got := Inspect(name, data, "")
		if got.Source != api.SourceOnline {
			t.Errorf("%s: Source = %q, want %q", name, got.Source, api.SourceOnline)
		}
		golden, err := os.ReadFile(filepath.Join("testdata", "golden", name+".inspect.json"))
		if err != nil {
			t.Fatal(err)
		}
		var want struct{ Kind string }
		if err := json.Unmarshal(golden, &want); err != nil {
			t.Fatal(err)
		}
		if got.Kind != want.Kind {
			t.Errorf("%s: Kind = %q, golden %q", name, got.Kind, want.Kind)
		}
	}
}

func TestDesktopMapping(t *testing.T) {
	for _, c := range []struct {
		name, kind string
		want       map[string]int
	}{
		{"desktop-trial-balance-cash.csv", "balances", map[string]int{"account": 0, "debit": 1, "credit": 2}},
		{"desktop-inventory-valuation.csv", "inventory", map[string]int{"name": 0, "quantity": 1, "value": 4}},
		{"desktop-open-po.csv", "purchase-orders", map[string]int{
			"number": 2, "date": 1, "vendor": 3, "product": 0, "open_quantity": 10, "rate": -1, "quantity": 7, "total": 11,
		}},
	} {
		kind := kindOf(t, c.kind)
		grid, err := readGrid(fileBytes(t, testDesktopDir, c.name))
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
