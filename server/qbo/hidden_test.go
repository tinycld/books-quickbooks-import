package qbo

import (
	"encoding/json"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The records that are hidden in QuickBooks Desktop (spec 4.1).

func TestBody_KeepsInactive(t *testing.T) {
	if got := body(map[string]any{"name": "A", "inactive": true}); !strings.Contains(got, `"inactive":true`) {
		t.Errorf("body with inactive true = %s, want the key", got)
	}
	if got := body(map[string]any{"name": "A", "inactive": false}); strings.Contains(got, "inactive") {
		t.Errorf("body with inactive false = %s, want no key", got)
	}
}

func TestPatchBody(t *testing.T) {
	testProbe(t, func(r *run) {
		var id, before string
		for _, g := range r.groups {
			for _, w := range g.Writes {
				if w.Kind == "accounts" && w.Row == 4 {
					id, before = w.ID, w.Body
				}
			}
		}
		if id == "" {
			t.Fatal("no write of the account of line 4")
		}
		if !r.patchBody(id, map[string]any{"description": "x"}) {
			t.Fatalf("patchBody(%s) = false, want true", id)
		}
		var want map[string]any
		if err := json.Unmarshal([]byte(before), &want); err != nil {
			t.Fatal(err)
		}
		want["description"] = "x"
		wantText, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		pos := r.created[id]
		if got := r.groups[pos[0]].Writes[pos[1]]; got.ID != id || got.Body != string(wantText) {
			t.Errorf("patched write %s body\n got %s\nwant %s", got.ID, got.Body, wantText)
		}
		if r.patchBody("unknown00000001", map[string]any{"description": "x"}) {
			t.Error("patchBody of an unknown id = true, want false")
		}
	})
	testPlan(t, api.Snapshot{}, testCaseListsFile(t))
}

// A hidden record with no create write would come in active while its row
// says it is inactive: that is a planner bug, and it stops the plan.
func TestHidden_ApplyPanicsWhenThereIsNoCreate(t *testing.T) {
	r := &run{
		created: map[string][2]int{},
		hidden:  map[string]*hiddenRecord{"nowrite00000001": {kind: api.KindAccounts, id: "nowrite00000001", row: 4}},
	}
	defer func() {
		if recover() == nil {
			t.Error("applyHidden of a hidden record with no create did not panic")
		}
	}()
	r.applyHidden()
}

// The lines of case-lists-hidden.iif. Books refuses, and so the rule of spec
// 4.1.2 keeps active a hidden record that the import uses:
//   - a post to an inactive account (../books/server/posting.go:219);
//   - an active account below an inactive parent (accounts.go:123); an
//     inactive account below an inactive parent is allowed (accounts.go:414);
//   - a new inactive Retained earnings account (accounts.go:213-217);
//   - an active customer below an inactive parent (customers.go:192-230);
//   - an inactive account of a new product, read without the product's own
//     inactive (products.go:261-276, product_stock.go:154).
const (
	testHiddenCase     = "case-lists-hidden.iif"
	testHiddenDate     = "2026-11-30"
	testLineOldBank    = 4
	testLineGroup      = 5
	testLineGroupLive  = 6
	testLineDead       = 7
	testLineDeader     = 8
	testLineRetained   = 9
	testLineOBE        = 10
	testLineOldSales   = 11
	testLineOlderSales = 12
	testLineInvAsset   = 13
	testLineChecking   = 14
	testLineOdd        = 15
	testLineGoneCo     = 17
	testLineGoneJob    = 18
	testLineOldVendor  = 20
	testLineLiveItem   = 22
	testLineGoneItem   = 23
	testLineOldStock   = 24
)

func testHiddenFile(t *testing.T) File {
	t.Helper()
	return testListsFile(testHiddenCase, fileBytes(t, testDesktopCasesDir, testHiddenCase))
}

// testHiddenBalances is a Desktop Trial Balance as of testHiddenDate. Each
// row is account, debit, credit.
func testHiddenBalances(t *testing.T, rows ...[]string) File {
	t.Helper()
	all := [][]string{{"", "Nov 30, 26"}, {"", "Debit", "Credit"}}
	all = append(all, rows...)
	all = append(all, []string{"TOTAL", "100.00", "100.00"})
	return testFile(t, api.KindBalances, "case-hidden-trial-balance.csv", testCSV(t, all...), nil)
}

// testHiddenRows are the Old Bank debit and its balancing row.
var testHiddenRows = [][]string{{"Old Bank", "100.00", ""}, {"Checking", "", "100.00"}}

// testHidden checks the create of a Ready row: with inactive true when
// wantInactive, else with no inactive key; and its detail ends with
// wantDetail, or holds no hidden text when wantDetail is "".
func testHidden(t *testing.T, resp api.PlanResponse, kind string, line int, wantInactive bool, wantDetail string) {
	t.Helper()
	row := testRow(t, testKind(t, resp, kind), line)
	if row.Status != api.StatusReady {
		t.Errorf("%s line %d (%s): status %q, reason %q; want Ready", kind, line, row.Name, row.Status, row.Reason)
		return
	}
	_, b := testWriteOf(t, resp, kind, line)
	inactive, has := b["inactive"]
	switch {
	case wantInactive && inactive != true:
		t.Errorf("%s line %d (%s): inactive = %v, want true", kind, line, row.Name, inactive)
	case !wantInactive && has:
		t.Errorf("%s line %d (%s): inactive = %v, want no key", kind, line, row.Name, inactive)
	}
	testHiddenDetail(t, kind, row, wantDetail)
}

func testHiddenDetail(t *testing.T, kind string, row api.PlanRow, wantDetail string) {
	t.Helper()
	if wantDetail == "" {
		if strings.Contains(row.Detail, "Inactive in QuickBooks") {
			t.Errorf("%s line %d (%s): detail %q, want no hidden text", kind, row.Row, row.Name, row.Detail)
		}
		return
	}
	if row.Detail != wantDetail && !strings.HasSuffix(row.Detail, " "+wantDetail) {
		t.Errorf("%s line %d (%s): detail %q, want it to end with %q", kind, row.Row, row.Name, row.Detail, wantDetail)
	}
}

func TestHidden_UnusedComeInInactive(t *testing.T) {
	resp := testPlan(t, api.Snapshot{}, testHiddenFile(t))
	for _, line := range []int{testLineOldBank, testLineDead, testLineDeader} {
		testHidden(t, resp, api.KindAccounts, line, true, detailHidden)
	}
	testHidden(t, resp, api.KindVendors, testLineOldVendor, true, detailHidden)
	testHidden(t, resp, api.KindProducts, testLineGoneItem, true, detailHidden)
	// A record that is not hidden is unchanged.
	testHidden(t, resp, api.KindAccounts, testLineGroupLive, false, "")
	testHidden(t, resp, api.KindProducts, testLineLiveItem, false, "")
}

func TestHidden_UsedRecordsComeInActive(t *testing.T) {
	resp := testPlan(t, api.Snapshot{}, testHiddenFile(t))
	// Use 1: the parent of an active account and of an active job. Use 2: the
	// income account of an active item and of a hidden item.
	for _, line := range []int{testLineGroup, testLineOldSales, testLineOlderSales} {
		testHidden(t, resp, api.KindAccounts, line, false, detailHiddenUsed)
	}
	testHidden(t, resp, api.KindCustomers, testLineGoneCo, false, detailHiddenUsed)
	testHidden(t, resp, api.KindCustomers, testLineGoneJob, false, "")

	// Uses 4 and 5: an account of a Trial Balance line, and Opening Balance
	// Equity of the planned opening entry. The file has no opening stock,
	// which uses Opening Balance Equity too.
	noStock := testHiddenNoStock(t)
	resp = testPlan(t, api.Snapshot{}, noStock)
	testHidden(t, resp, api.KindAccounts, testLineOldBank, true, detailHidden)
	testHidden(t, resp, api.KindAccounts, testLineOBE, true, detailHidden)
	resp = testPlanOn(t, testHiddenDate, api.Snapshot{}, noStock, testHiddenBalances(t, testHiddenRows...))
	testStatus(t, testKind(t, resp, api.KindBalances), 3, api.StatusReady, "")
	testHidden(t, resp, api.KindAccounts, testLineOldBank, false, detailHiddenUsed)
	testHidden(t, resp, api.KindAccounts, testLineOBE, false, detailHiddenUsed)
}

// testHiddenNoStock is case-lists-hidden.iif with Old Stock at QNTY 0.
func testHiddenNoStock(t *testing.T) File {
	t.Helper()
	data := fileBytes(t, testDesktopCasesDir, testHiddenCase)
	stockLine := "INVITEM\tOld Stock\t3\tINVENTORY\tOld Sales\t\t\t3\t30.00\t"
	if !strings.Contains(string(data), stockLine) {
		t.Fatalf("%s has no line %q", testHiddenCase, stockLine)
	}
	noStock := strings.Replace(string(data), stockLine, "INVITEM\tOld Stock\t3\tINVENTORY\tOld Sales\t\t\t0\t0\t", 1)
	return testListsFile(testHiddenCase, []byte(noStock))
}

func TestHidden_ItemWithOpeningStockIsUsed(t *testing.T) {
	// The cutover's stock rule: QNTY 3 × COST 10.00, no asset account of its
	// own, so the one INVENTORYASSET account (uses 4 and 7). Books posts the
	// stock against the first active Opening Balance Equity account and makes
	// a second one when all are inactive (../books/server/stock_posting.go:66,
	// document_posting.go:163-192), so that account is used too.
	resp := testPlan(t, api.Snapshot{}, testHiddenFile(t))
	testHidden(t, resp, api.KindProducts, testLineOldStock, false, detailHiddenUsed)
	_, stock := testWriteOf(t, resp, api.KindProducts, testLineOldStock)
	if stock["opening_quantity"] != float64(3) || stock["opening_value"] != float64(3000) {
		t.Errorf("Old Stock body: %v; want opening quantity 3, value 3000", stock)
	}
	testHidden(t, resp, api.KindAccounts, testLineInvAsset, false, detailHiddenUsed)
	testHidden(t, resp, api.KindAccounts, testLineOBE, false, detailHiddenUsed)

	resp = testPlan(t, api.Snapshot{}, testHiddenNoStock(t))
	testHidden(t, resp, api.KindProducts, testLineOldStock, true, detailHidden)
	testHidden(t, resp, api.KindAccounts, testLineInvAsset, true, detailHidden)
	testHidden(t, resp, api.KindAccounts, testLineOBE, true, detailHidden)
}

func TestHidden_ZeroBalanceIsNoUse(t *testing.T) {
	rows := append(append([][]string{}, testHiddenRows...), []string{"Dead", "0.00", ""})
	resp := testPlanOn(t, testHiddenDate, api.Snapshot{}, testHiddenFile(t), testHiddenBalances(t, rows...))
	testHidden(t, resp, api.KindAccounts, testLineDead, true, detailHidden)
	testHidden(t, resp, api.KindAccounts, testLineOldBank, false, detailHiddenUsed)
}

func TestHidden_RetainedEarningsStaysActive(t *testing.T) {
	resp := testPlan(t, api.Snapshot{}, testHiddenFile(t))
	testHidden(t, resp, api.KindAccounts, testLineRetained, false, detailHiddenUsed)
}

func TestHidden_SkippedAndErrorRowsAreNotTouched(t *testing.T) {
	snapshot := api.Snapshot{Accounts: []api.SnapshotAccount{
		{ID: "booksoldbank001", FullName: "Old Bank", Type: "bank", DetailType: "checking"},
	}}
	resp := testPlan(t, snapshot, testHiddenFile(t))
	k := testKind(t, resp, api.KindAccounts)
	testStatus(t, k, testLineOldBank, api.StatusSkipped, reasonExists)
	testHiddenDetail(t, api.KindAccounts, testRow(t, k, testLineOldBank), "")
	testStatus(t, k, testLineOdd, api.StatusError, "QuickBooks type XYZ is not known.")
	testHiddenDetail(t, api.KindAccounts, testRow(t, k, testLineOdd), "")
}

func TestBalances_ZeroOnInactiveBooksAccountIsSkipped(t *testing.T) {
	// Spec 4.1.6: a row of an account that is inactive in Books with no
	// amount is Skipped; with an amount it stays the Error.
	cases := []struct {
		debit, credit  string
		status, reason string
	}{
		{"", "", api.StatusSkipped, reasonNoBalance},
		{"0.00", "", api.StatusSkipped, reasonNoBalance},
		{"5.00", "", api.StatusError, "QBO case Old is inactive in Books."},
		// A choice, not a rule of the brief: the planner measures a row by
		// debit - credit, so equal amounts net to 0 and the row gives no line.
		{"5.00", "5.00", api.StatusSkipped, reasonNoBalance},
	}
	for _, c := range cases {
		resp := testPlan(t, testBalanceSnapshot(), testBalancesFile(t, "Nov 29, 2026", [3]string{"QBO case Old", c.debit, c.credit}))
		got := testRow(t, testKind(t, resp, api.KindBalances), 6)
		if got.Status != c.status || got.Reason != c.reason {
			t.Errorf("debit %q credit %q: status %q, reason %q; want %q, %q", c.debit, c.credit, got.Status, got.Reason, c.status, c.reason)
		}
	}
}

// Use 6: a Ready purchase order line makes its vendor and product active.
func TestHidden_PurchaseOrderLineUsesVendorAndProduct(t *testing.T) {
	// A Desktop Open Purchase Order file, in the layout of desktop-open-po.csv.
	order := testFile(t, api.KindPurchaseOrders, "case-hidden-po.csv", testCSV(t,
		[]string{"", "Date", "Num", "Name", "Source Name", "Memo", "Deliv Date", "Qty", "Rcv'd", "U/M", "Backordered", "Amount", "Open Balance"},
		[]string{"Inventory"},
		[]string{"Gone Item"},
		[]string{"", "11/20/2026", "9", "Old Vendor", "Old Vendor", "Gone Item", "11/25/2026", "2", "0", "", "2", "20.00", "20.00"},
		[]string{"Total Gone Item", "", "", "", "", "", "", "2", "0", "", "2", "20.00", "20.00"},
	), nil)
	resp := testPlanOn(t, testHiddenDate, api.Snapshot{}, testHiddenFile(t), order)
	row := testRow(t, testKind(t, resp, api.KindPurchaseOrders), 4)
	if row.Status != api.StatusReady {
		t.Fatalf("order row: status %q, reason %q; want Ready", row.Status, row.Reason)
	}
	testHidden(t, resp, api.KindVendors, testLineOldVendor, false, detailHiddenUsed)
	testHidden(t, resp, api.KindProducts, testLineGoneItem, false, detailHiddenUsed)

	resp = testPlanOn(t, testHiddenDate, api.Snapshot{}, testHiddenFile(t))
	testHidden(t, resp, api.KindVendors, testLineOldVendor, true, detailHidden)
	testHidden(t, resp, api.KindProducts, testLineGoneItem, true, detailHidden)
}

func TestHidden_OnlineRunsSendNoInactive(t *testing.T) {
	files, snap := testCutover(t)
	resp := testRealPlan(t, snap, files...)
	for _, g := range resp.Writes {
		for _, w := range g.Writes {
			if strings.Contains(w.Body, `"inactive"`) {
				t.Errorf("%s %s (%s): body %s holds inactive", g.Kind, w.ID, w.Name, w.Body)
			}
		}
	}
	for _, k := range resp.Kinds {
		for _, row := range k.Rows {
			if strings.Contains(row.Detail, "Inactive in QuickBooks") {
				t.Errorf("%s row %d: detail %q", k.Kind, row.Row, row.Detail)
			}
		}
	}
}
