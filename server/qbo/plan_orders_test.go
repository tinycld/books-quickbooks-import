package qbo

import (
	"fmt"
	"reflect"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The plan of the open purchase orders.

const (
	testVendorA = "snapvendora0001"
	testVendorB = "snapvendorb0001"
	testService = "snapservice0001"
	testPOCase  = "case-open-po.csv"
)

// testOrderSnapshot holds the vendors and the product of case-open-po.csv;
// QBO case Ghost is in no snapshot.
func testOrderSnapshot() api.Snapshot {
	return api.Snapshot{
		Vendors: []api.SnapshotVendor{
			{ID: testVendorA, DisplayName: "QBO case Vendor A"},
			{ID: testVendorB, DisplayName: "QBO case Vendor B"},
		},
		Products: []api.SnapshotProduct{{ID: testService, Name: "QBO case Service", Type: "service"}},
	}
}

func testOrderCaseFile(t *testing.T) File {
	t.Helper()
	return testFile(t, "purchase-orders", testPOCase, fileBytes(t, testCasesDir, testPOCase), nil)
}

// testPORow is one row of an Open Purchase Order Detail file.
type testPORow struct {
	date, number, vendor, product, quantity, open, total, rate string
}

// testPOFile is an Open Purchase Order Detail in the layout of
// case-open-po.csv, all rows under one product group row; data row i is
// file row i+7.
func testPOFile(t *testing.T, rows ...testPORow) File {
	t.Helper()
	all := [][]string{
		{"QBO case Pool Company"},
		{"Open Purchase Order Detail"},
		{"January 1-November 29, 2026"},
		{""},
		{"", "Transaction date", "Num", "Vendor display name", "Product/Service", "Account Name", "Quantity", "Received quantity", "Backordered quantity", "Total amount", "Received amount", "PO open balance", "Rate"},
		{"QBO case Service"},
	}
	for _, r := range rows {
		all = append(all, []string{"", r.date, r.number, r.vendor, r.product, "QBO case Materials", r.quantity, "0", r.open, r.total, "0.00", r.total, r.rate})
	}
	all = append(all, []string{"Total for QBO case Service"})
	return testFile(t, "purchase-orders", "case-po.csv", testCSV(t, all...), nil)
}

// testOrder is one planned purchase order: its group, the order body and
// the line bodies in write order.
type testOrder struct {
	group api.WriteGroup
	order map[string]any
	id    string
	lines []map[string]any
}

func testOrders(t *testing.T, resp api.PlanResponse) []testOrder {
	t.Helper()
	var out []testOrder
	for _, g := range resp.Writes {
		if g.Kind != "purchase-orders" {
			continue
		}
		if len(g.Writes) < 2 {
			t.Fatalf("a purchase-orders group of %d writes, want the order and its lines: %+v", len(g.Writes), g)
		}
		o := testOrder{group: g}
		for i, w := range g.Writes {
			want := "books_purchase_order_lines"
			if i == 0 {
				want = "books_purchase_orders"
			}
			if w.Op != api.OpCreate || w.Collection != want {
				t.Fatalf("write %d of a purchase-orders group: %s %s, want create %s", i, w.Op, w.Collection, want)
			}
			if i == 0 {
				o.order, o.id = testBody(t, w), w.ID
				continue
			}
			o.lines = append(o.lines, testBody(t, w))
		}
		out = append(out, o)
	}
	return out
}

// testOrderFor is the planned order of the vendor with the QuickBooks number.
func testOrderFor(t *testing.T, resp api.PlanResponse, vendor, number string) testOrder {
	t.Helper()
	var found []testOrder
	for _, o := range testOrders(t, resp) {
		if o.order["vendor"] == vendor && o.order["memo"] == "QuickBooks PO "+number {
			found = append(found, o)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d orders of vendor %s with memo QuickBooks PO %s, want 1", len(found), vendor, number)
	}
	return found[0]
}

func testNoOrderFor(t *testing.T, resp api.PlanResponse, vendor, number string) {
	t.Helper()
	for _, o := range testOrders(t, resp) {
		if o.order["vendor"] == vendor && o.order["memo"] == "QuickBooks PO "+number {
			t.Errorf("an order of vendor %s with memo QuickBooks PO %s is planned, want none: %v", vendor, number, o.order)
		}
	}
}

func testNoKeys(t *testing.T, what string, b map[string]any, keys ...string) {
	t.Helper()
	for _, k := range keys {
		if _, has := b[k]; has {
			t.Errorf("%s has the key %q (%v), want none: %v", what, k, b[k], b)
		}
	}
}

var testOrderServerKeys = []string{"number", "sequence", "subtotal", "total", "open_amount", "currency", "revision"}
var testLineServerKeys = []string{"amount", "received", "billed", "open_quantity", "open_amount"}

func TestPlanOrders_RealFile(t *testing.T) {
	po := testRealFile(t, "purchase-orders", "testdrive-open-po.xlsx")
	table := readRealTable(t, "testdrive-open-po.xlsx", "purchase-orders")
	if len(table.Rows) != 1 {
		t.Fatalf("testdrive-open-po.xlsx has %d data rows, want 1", len(table.Rows))
	}
	row := table.Rows[0]
	vendorName := row.Cells[po.Mapping["vendor"]]
	productName := row.Cells[po.Mapping["product"]]
	files := []File{
		testRealFile(t, "accounts", "testdrive-accounts.csv"),
		testRealFile(t, "products", "testdrive-products.csv"),
		po,
	}

	t.Run("vendor in Books", func(t *testing.T) {
		snap := api.Snapshot{Vendors: []api.SnapshotVendor{{ID: testVendorA, DisplayName: vendorName}}}
		resp := testRealPlan(t, snap, files...)
		k := testKind(t, resp, "purchase-orders")
		testStatus(t, k, row.Number, api.StatusReady, "")
		productID := ""
		for _, w := range testWrites(resp, "products") {
			if testBody(t, w)["name"] == productName {
				productID = w.ID
			}
		}
		if productID == "" {
			t.Fatalf("the plan writes no product named %s", productName)
		}
		orders := testOrders(t, resp)
		if len(orders) != 1 {
			t.Fatalf("%d purchase-orders groups, want 1", len(orders))
		}
		o := orders[0]
		if !reflect.DeepEqual(o.group.Done, []api.KindCount{{Kind: "purchase-orders", Rows: 1}}) {
			t.Errorf("Done %+v, want [{purchase-orders 1}]", o.group.Done)
		}
		wantOrder := map[string]any{"id": o.id, "vendor": testVendorA, "date": "2026-11-06", "status": "open", "memo": "QuickBooks PO 1002"}
		for key, want := range wantOrder {
			if o.order[key] != want {
				t.Errorf("order %s = %v, want %v", key, o.order[key], want)
			}
		}
		testNoKeys(t, "the order body", o.order, testOrderServerKeys...)
		if len(o.lines) != 1 {
			t.Fatalf("%d lines, want 1", len(o.lines))
		}
		line := o.lines[0]
		wantLine := map[string]any{"purchase_order": o.id, "kind": "item", "product": productID, "quantity": float64(1), "rate": float64(12500), "position": float64(1)}
		for key, want := range wantLine {
			if line[key] != want {
				t.Errorf("line %s = %v, want %v", key, line[key], want)
			}
		}
		testNoKeys(t, "the line body", line, testLineServerKeys...)
	})

	t.Run("vendor not in Books", func(t *testing.T) {
		resp := testRealPlan(t, api.Snapshot{}, files...)
		testStatus(t, testKind(t, resp, "purchase-orders"), row.Number, api.StatusError, "No vendor named "+vendorName+".")
		if n := len(testOrders(t, resp)); n != 0 {
			t.Errorf("%d purchase-orders groups, want none", n)
		}
	})
}

func TestPlanOrders_CaseFile(t *testing.T) {
	resp := testPlan(t, testOrderSnapshot(), testOrderCaseFile(t))
	k := testKind(t, resp, "purchase-orders")

	t.Run("order 2001 of vendor A", func(t *testing.T) {
		testStatus(t, k, 10, api.StatusReady, "")
		testStatus(t, k, 11, api.StatusReady, "")
		o := testOrderFor(t, resp, testVendorA, "2001")
		if !reflect.DeepEqual(o.group.Done, []api.KindCount{{Kind: "purchase-orders", Rows: 2}}) {
			t.Errorf("Done %+v, want [{purchase-orders 2}]", o.group.Done)
		}
		if o.order["date"] != "2026-11-02" {
			t.Errorf("order date %v, want 2026-11-02", o.order["date"])
		}
		if len(o.lines) != 2 {
			t.Fatalf("%d lines, want 2", len(o.lines))
		}
		want := []map[string]any{
			// Rate 12.50; 3 of 5 ordered are open.
			{"purchase_order": o.id, "kind": "item", "product": testService, "quantity": float64(3), "rate": float64(1250), "position": float64(1)},
			// No Rate: Total amount 50.00 ÷ Quantity 2.
			{"purchase_order": o.id, "kind": "item", "product": testService, "quantity": float64(2), "rate": float64(2500), "position": float64(2)},
		}
		for i, line := range o.lines {
			for key, w := range want[i] {
				if line[key] != w {
					t.Errorf("line %d %s = %v, want %v", i+1, key, line[key], w)
				}
			}
			testNoKeys(t, fmt.Sprintf("line %d", i+1), line, testLineServerKeys...)
		}
	})

	t.Run("order 2002: a fully received row", func(t *testing.T) {
		testStatus(t, k, 12, api.StatusSkipped, "fully received")
		testStatus(t, k, 13, api.StatusReady, "")
		o := testOrderFor(t, resp, testVendorA, "2002")
		if len(o.lines) != 1 || o.lines[0]["quantity"] != float64(1) || o.lines[0]["rate"] != float64(2000) {
			t.Errorf("lines %v, want the one open row: quantity 1 at 2000", o.lines)
		}
	})

	t.Run("order 2003: a row with an unknown product", func(t *testing.T) {
		testStatus(t, k, 7, api.StatusError, "No product named QBO case Ghost.")
		testStatus(t, k, 14, api.StatusError, "Row 7 of this order has an error.")
		testNoOrderFor(t, resp, testVendorA, "2003")
	})

	t.Run("order 2001 of vendor B is a second order", func(t *testing.T) {
		testStatus(t, k, 15, api.StatusReady, "")
		o := testOrderFor(t, resp, testVendorB, "2001")
		if len(o.lines) != 1 || o.lines[0]["quantity"] != float64(4) || o.lines[0]["rate"] != float64(1000) {
			t.Errorf("lines %v, want one line: quantity 4 at 1000", o.lines)
		}
		a := testOrderFor(t, resp, testVendorA, "2001")
		if a.id == o.id {
			t.Errorf("vendor A and vendor B share the order %s", a.id)
		}
	})

	if n := len(testOrders(t, resp)); n != 3 {
		t.Errorf("%d orders, want 3 (2001 A, 2002 A, 2001 B)", n)
	}
}

func TestPlanOrders_RateFromTotal(t *testing.T) {
	resp := testPlan(t, testOrderSnapshot(), testPOFile(t,
		testPORow{date: "11/02/2026", number: "4001", vendor: "QBO case Vendor A", product: "QBO case Service", quantity: "3", open: "3", total: "10.00"},
	))
	testStatus(t, testKind(t, resp, "purchase-orders"), 7, api.StatusReady, "")
	o := testOrderFor(t, resp, testVendorA, "4001")
	if len(o.lines) != 1 || o.lines[0]["rate"] != float64(333) {
		t.Errorf("lines %v, want the rate 10.00 ÷ 3 rounded to 333 cents", o.lines)
	}
}

func TestPlanOrders_AlreadyInBooks(t *testing.T) {
	snap := testOrderSnapshot()
	snap.PurchaseOrders = []api.SnapshotOrder{{Vendor: testVendorA, Memo: "QuickBooks PO 2001"}}
	resp := testPlan(t, snap, testOrderCaseFile(t))
	k := testKind(t, resp, "purchase-orders")
	testStatus(t, k, 10, api.StatusSkipped, "already exists")
	testStatus(t, k, 11, api.StatusSkipped, "already exists")
	testNoOrderFor(t, resp, testVendorA, "2001")
	testStatus(t, k, 15, api.StatusReady, "")
	testOrderFor(t, resp, testVendorB, "2001")
}

func TestPlanOrders_BooksRules(t *testing.T) {
	row := func(number string) testPORow {
		return testPORow{date: "11/02/2026", number: number, vendor: "QBO case Vendor A", product: "QBO case Service", quantity: "1", open: "1", total: "5.00", rate: "5.00"}
	}
	t.Run("251 rows", func(t *testing.T) {
		var rows []testPORow
		for range 251 {
			rows = append(rows, row("5001"))
		}
		resp := testPlan(t, testOrderSnapshot(), testPOFile(t, rows...))
		k := testKind(t, resp, "purchase-orders")
		if len(k.Rows) != 251 || k.Errors != 251 {
			t.Errorf("rows %d, Errors %d; want 251 Errors", len(k.Rows), k.Errors)
		}
		for _, r := range k.Rows {
			if r.Status != api.StatusError || r.Reason != "A purchase order holds at most 250 lines." {
				t.Errorf("row %d: status %q, reason %q; want the 250-lines Error", r.Row, r.Status, r.Reason)
				break
			}
		}
		testNoOrderFor(t, resp, testVendorA, "5001")
	})
	t.Run("250 rows", func(t *testing.T) {
		var rows []testPORow
		for range 250 {
			rows = append(rows, row("5002"))
		}
		resp := testPlan(t, testOrderSnapshot(), testPOFile(t, rows...))
		if k := testKind(t, resp, "purchase-orders"); k.Ready != 250 {
			t.Errorf("Ready %d, want 250", k.Ready)
		}
		if o := testOrderFor(t, resp, testVendorA, "5002"); len(o.lines) != 250 {
			t.Errorf("%d lines, want 250", len(o.lines))
		}
	})
	t.Run("inactive product", func(t *testing.T) {
		snap := testOrderSnapshot()
		snap.Products[0].Inactive = true
		resp := testPlan(t, snap, testPOFile(t, row("5003")))
		testStatus(t, testKind(t, resp, "purchase-orders"), 7, api.StatusError, "QBO case Service is inactive in Books.")
		testNoOrderFor(t, resp, testVendorA, "5003")
	})
	t.Run("inactive vendor", func(t *testing.T) {
		snap := testOrderSnapshot()
		snap.Vendors[0].Inactive = true
		resp := testPlan(t, snap, testOrderCaseFile(t))
		k := testKind(t, resp, "purchase-orders")
		testStatus(t, k, 10, api.StatusError, "QBO case Vendor A is inactive in Books.")
		testStatus(t, k, 11, api.StatusError, "QBO case Vendor A is inactive in Books.")
		testNoOrderFor(t, resp, testVendorA, "2001")
		testStatus(t, k, 15, api.StatusReady, "")
		testOrderFor(t, resp, testVendorB, "2001")
	})
}

func TestPlanOrders_RowErrors(t *testing.T) {
	resp := testPlan(t, testOrderSnapshot(), testPOFile(t,
		testPORow{date: "11/02/2026", number: "6001", vendor: "QBO case Vendor A", product: "QBO case Service", quantity: "", open: "2"},
		testPORow{date: "next week", number: "6002", vendor: "QBO case Vendor A", product: "QBO case Service", quantity: "1", open: "1", rate: "5.00"},
	))
	k := testKind(t, resp, "purchase-orders")
	testStatus(t, k, 7, api.StatusError, "No rate: map Rate, or Total amount and Quantity.")
	testStatus(t, k, 8, api.StatusError, "Date is not a day (M/D/YYYY).")
	if n := len(testOrders(t, resp)); n != 0 {
		t.Errorf("%d orders, want none", n)
	}
}
