package qbo

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The whole plan of a cutover from the real files, and the plan of a second
// run over the Books that the first one makes.

const testCutoverVendor = "snapcutvendor01"

// testCutover answers the real set with testdrive-open-po.xlsx, and a
// snapshot that holds the vendor of the order.
func testCutover(t *testing.T) ([]File, api.Snapshot) {
	t.Helper()
	po := testRealFile(t, "purchase-orders", "testdrive-open-po.xlsx")
	table := readRealTable(t, "testdrive-open-po.xlsx", "purchase-orders")
	if len(table.Rows) == 0 {
		t.Fatal("testdrive-open-po.xlsx has no data rows")
	}
	vendor := table.Rows[0].Cells[po.Mapping["vendor"]]
	files := append(testRealSet(t, "testdrive-trial-balance.csv"), po)
	return files, api.Snapshot{Vendors: []api.SnapshotVendor{{ID: testCutoverVendor, DisplayName: vendor}}}
}

func TestPlanCutover_Golden(t *testing.T) {
	files, snap := testCutover(t)
	resp := testPlan(t, snap, files...)
	answer, err := json.MarshalIndent(resp, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	answer = append(answer, '\n')
	golden := filepath.Join("testdata", "golden", "cutover.plan.json")
	if *updateGolden {
		if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, answer, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read %s (make it with -update): %v", golden, err)
	}
	if !bytes.Equal(answer, want) {
		t.Errorf("the plan differs from %s:\n got: %s", golden, answer)
	}
}

func TestPlanCutover_GroupKinds(t *testing.T) {
	files, snap := testCutover(t)
	resp := testPlan(t, snap, files...)
	var kinds []string
	for _, g := range resp.Writes {
		if len(kinds) == 0 || kinds[len(kinds)-1] != g.Kind {
			kinds = append(kinds, g.Kind)
		}
	}
	want := []string{"accounts", "products", "balances", api.KindIncomeExpenses, "purchase-orders"}
	if len(kinds) != len(want) {
		t.Fatalf("the kinds of the groups in order are %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Errorf("the kinds of the groups in order are %v, want %v", kinds, want)
			break
		}
	}
}

func TestPlanCutover_SecondRunImportsNothing(t *testing.T) {
	files, snap := testCutover(t)
	first := testPlan(t, snap, files...)
	if first.ReadyTotal == 0 {
		t.Fatal("the first plan has nothing Ready")
	}
	orders := testOrders(t, first)
	if len(orders) != 1 {
		t.Fatalf("the first plan has %d orders, want 1", len(orders))
	}
	memo, _ := orders[0].order["memo"].(string)
	second := testSnapshotFrom(t, first)
	second.Vendors = snap.Vendors
	// The first run's own entries, both posted: the income and expense rows
	// are skipped by their own entry, not by the opening entry.
	second.OpeningBalanceID, second.OpeningBalanceStatus, second.OpeningBalanceMemo, second.OpeningBalanceDate = "abc", "posted", testOpeningMemo, testDate
	second.IncomeExpensesID, second.IncomeExpensesStatus, second.IncomeExpensesEntry = "def", "posted", true
	second.PurchaseOrders = []api.SnapshotOrder{{Vendor: testCutoverVendor, Memo: memo}}
	resp := testPlan(t, second, files...)
	// Spec line 87: every row of every kind is Skipped as existing.
	for _, k := range resp.Kinds {
		for _, row := range k.Rows {
			if row.Status != api.StatusSkipped {
				t.Errorf("%s row %d (%s): status %q, reason %q; want skipped", k.Kind, row.Row, row.Name, row.Status, row.Reason)
			}
		}
	}
	if resp.ReadyTotal != 0 {
		t.Errorf("ReadyTotal = %d, want 0", resp.ReadyTotal)
	}
	if len(resp.Writes) != 0 {
		t.Errorf("%d write groups, want none: %+v", len(resp.Writes), resp.Writes)
	}
}
