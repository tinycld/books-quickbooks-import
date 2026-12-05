package qbo

import (
	"reflect"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The date rules of the starting date: the as-of date of the trial balance
// and the Inventory Valuation Summary, and the Books close date.

var testOpeningKeys = []string{"opening_quantity", "opening_value", "opening_date"}

// testInventoryProducts answers the product writes of the plan by file row,
// and which of them are Inventory items.
func testInventoryProducts(t *testing.T, resp api.PlanResponse) (map[int]api.RecordWrite, map[int]bool) {
	t.Helper()
	writes, inventory := map[int]api.RecordWrite{}, map[int]bool{}
	for _, w := range testWrites(resp, "products") {
		writes[w.Row] = w
		inventory[w.Row] = testBody(t, w)["type"] == "inventory"
	}
	return writes, inventory
}

func testAllRows(t *testing.T, resp api.PlanResponse, kind, status, reason string) {
	t.Helper()
	k := testKind(t, resp, kind)
	if len(k.Rows) == 0 {
		t.Fatalf("no %s rows", kind)
	}
	for _, r := range k.Rows {
		testStatus(t, k, r.Row, status, reason)
	}
}

func TestPlanDates_AsOfDiffers(t *testing.T) {
	onDay := testPlanOn(t, testDate, api.Snapshot{}, testRealSet(t, "testdrive-trial-balance.csv")...)
	resp := testPlanOn(t, "2026-12-03", api.Snapshot{}, testRealSet(t, "testdrive-trial-balance.csv")...)
	const want = "The file is as of " + testDate + "; the starting date is 2026-12-03."
	testAllRows(t, resp, "balances", api.StatusError, want)
	testAllRows(t, resp, "inventory", api.StatusError, want)

	if !reflect.DeepEqual(testKind(t, resp, "accounts"), testKind(t, onDay, "accounts")) {
		t.Error("the accounts rows differ from the plan on the as-of day")
	}
	if !reflect.DeepEqual(testWrites(resp, "accounts"), testWrites(onDay, "accounts")) {
		t.Error("the accounts writes differ from the plan on the as-of day")
	}
	writes, inventory := testInventoryProducts(t, resp)
	dayWrites, _ := testInventoryProducts(t, onDay)
	products, dayProducts := testKind(t, resp, "products"), testKind(t, onDay, "products")
	sawItem := false
	for _, r := range products.Rows {
		w, ok := writes[r.Row]
		if !ok {
			t.Errorf("products row %d (%s): no write, want every product written", r.Row, r.Name)
			continue
		}
		if !inventory[r.Row] {
			if !reflect.DeepEqual(r, testRow(t, dayProducts, r.Row)) || !reflect.DeepEqual(w, dayWrites[r.Row]) {
				t.Errorf("products row %d (%s) differs from the plan on the as-of day", r.Row, r.Name)
			}
			continue
		}
		sawItem = true
		if r.Status != api.StatusReady || !strings.Contains(r.Detail, "No opening stock: the inventory file has errors.") {
			t.Errorf("products row %d (%s): status %q, detail %q; want ready, no opening stock: the inventory file has errors", r.Row, r.Name, r.Status, r.Detail)
		}
		testNoKeys(t, "the item "+r.Name, testBody(t, w), testOpeningKeys...)
	}
	if !sawItem {
		t.Error("no Inventory item in the plan")
	}
}

func TestPlanDates_CloseDate(t *testing.T) {
	t.Run("on the close date", func(t *testing.T) {
		resp := testRealPlan(t, api.Snapshot{CloseDate: testDate}, testRealSet(t, "testdrive-trial-balance.csv")...)
		const want = "The books are closed through " + testDate + "."
		testAllRows(t, resp, "balances", api.StatusError, want)
		testAllRows(t, resp, "inventory", api.StatusError, want)
	})
	t.Run("after the close date", func(t *testing.T) {
		resp := testRealPlan(t, api.Snapshot{CloseDate: "2026-12-01"}, testRealSet(t, "testdrive-trial-balance.csv")...)
		for _, kind := range []string{"balances", "inventory"} {
			k := testKind(t, resp, kind)
			if k.Ready == 0 {
				t.Errorf("%s: no Ready row", kind)
			}
			for _, r := range k.Rows {
				if strings.HasPrefix(r.Reason, "The books are closed") {
					t.Errorf("%s row %d: %q, want no close date error", kind, r.Row, r.Reason)
				}
			}
		}
	})
	t.Run("no inventory file", func(t *testing.T) {
		products := testRealFile(t, "products", "testdrive-products.csv")
		resp := testRealPlan(t, api.Snapshot{CloseDate: testDate}, testRealFile(t, "accounts", "testdrive-accounts.csv"), products)
		cells := testRealProductCells(t)
		writes, inventory := testInventoryProducts(t, resp)
		k := testKind(t, resp, "products")
		sawItem := false
		for row, isItem := range inventory {
			if !isItem || strings.TrimSpace(cells[row][products.Mapping["quantity"]]) == "" {
				continue
			}
			if q, _, _ := ParseQuantity(cells[row][products.Mapping["quantity"]]); q == 0 {
				continue
			}
			sawItem = true
			r := testRow(t, k, row)
			if r.Status != api.StatusReady || !strings.Contains(r.Detail, "No opening stock: the books are closed through "+testDate+".") {
				t.Errorf("products row %d (%s): status %q, detail %q; want ready, no opening stock: the books are closed", r.Row, r.Name, r.Status, r.Detail)
			}
			testNoKeys(t, "the item "+r.Name, testBody(t, writes[row]), testOpeningKeys...)
		}
		if !sawItem {
			t.Error("no Inventory item with a quantity in the plan")
		}
	})
}

func TestPlanDates_NoAsOfRow(t *testing.T) {
	resp := testPlanOn(t, "2026-11-30", testBalanceSnapshot(), testBalancesFile(t, "",
		[3]string{"QBO case Checking", "100.00", ""},
		[3]string{"QBO case Card", "", "40.00"},
	))
	k := testKind(t, resp, "balances")
	testStatus(t, k, 6, api.StatusReady, "")
	testStatus(t, k, 7, api.StatusReady, "")
	testCheckEntry(t, testOneEntry(t, resp, "balances"))
}
