package qbo

import (
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The whole plan of the real list files, and the plan of a second run over
// the Books that the first one makes.

func testListFiles(t *testing.T) []File {
	t.Helper()
	return []File{
		testRealFile(t, "accounts", "testdrive-accounts.csv"),
		testRealFile(t, "products", "testdrive-products.csv"),
		testRealFile(t, "inventory", "testdrive-inventory-valuation.xlsx"),
	}
}

func TestPlanLists_Golden(t *testing.T) {
	testGolden(t, "lists.plan.json", testRealPlan(t, api.Snapshot{}, testListFiles(t)...))
}

func TestPlanLists_SecondRunImportsNothing(t *testing.T) {
	first := testRealPlan(t, api.Snapshot{}, testListFiles(t)...)
	if first.ReadyTotal == 0 {
		t.Fatal("the first plan has nothing Ready")
	}
	snap := testSnapshotFrom(t, first)
	if len(snap.Accounts) == 0 || len(snap.Products) == 0 {
		t.Fatalf("the first plan writes %d accounts and %d products, want both", len(snap.Accounts), len(snap.Products))
	}
	second := testRealPlan(t, snap, testListFiles(t)...)
	if second.ReadyTotal != 0 {
		t.Errorf("ReadyTotal = %d, want 0", second.ReadyTotal)
	}
	if len(second.Writes) != 0 {
		t.Errorf("%d write groups, want none", len(second.Writes))
	}
	if len(second.Kinds) != 3 {
		t.Errorf("%d kinds, want the 3 of the files", len(second.Kinds))
	}
	for _, k := range second.Kinds {
		for _, r := range k.Rows {
			if r.Status != api.StatusSkipped {
				t.Errorf("%s row %d (%s): status %q, reason %q; want skipped", k.Kind, r.Row, r.Name, r.Status, r.Reason)
			}
		}
	}
}
