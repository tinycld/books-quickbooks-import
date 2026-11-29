package qbo

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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
	resp := testPlan(t, api.Snapshot{}, testListFiles(t)...)
	answer, err := json.MarshalIndent(resp, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	answer = append(answer, '\n')
	golden := filepath.Join("testdata", "golden", "lists.plan.json")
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

func TestPlanLists_SecondRunImportsNothing(t *testing.T) {
	first := testPlan(t, api.Snapshot{}, testListFiles(t)...)
	if first.ReadyTotal == 0 {
		t.Fatal("the first plan has nothing Ready")
	}
	snap := testSnapshotFrom(t, first)
	if len(snap.Accounts) == 0 || len(snap.Products) == 0 {
		t.Fatalf("the first plan writes %d accounts and %d products, want both", len(snap.Accounts), len(snap.Products))
	}
	second := testPlan(t, snap, testListFiles(t)...)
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
