package qbo

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The plan of products and services and of the Inventory value file.

const (
	testNoValuationNote = "No Inventory Valuation Summary: opening values are quantity times purchase cost."
	testBundleReason    = "QuickBooks does not export the parts of a bundle. Create the bundle in Books."
)

// testProductAccounts are Books accounts that the product cases name.
var testProductAccounts = []api.SnapshotAccount{
	{ID: "snapsales000001", FullName: "QBO case Sales", Type: "income", DetailType: "service_income"},
	{ID: "snapother000001", FullName: "QBO case Other income", Type: "other_income", DetailType: "other_misc_income"},
	{ID: "snapcogs0000001", FullName: "QBO case COGS", Type: "cost_of_goods_sold", DetailType: "supplies_materials"},
	{ID: "snapstock000001", FullName: "QBO case Stock asset", Type: "other_current_asset", DetailType: "inventory"},
	{ID: "snapsupply00001", FullName: "QBO case Supplies", Type: "expense", DetailType: "other_business_expenses"},
	{ID: "snapoldsales001", FullName: "QBO case Old sales", Type: "income", DetailType: "service_income", Inactive: true},
	{ID: "snapbank0000001", FullName: "QBO case Checking", Type: "bank", DetailType: "checking"},
}

func testProductSnapshot() api.Snapshot {
	return api.Snapshot{Accounts: append([]api.SnapshotAccount{}, testProductAccounts...), CostingMethod: "fifo", CostingLocked: true}
}

// testProduct is one row of a products file in the layout of
// testdrive-products.csv.
type testProduct struct {
	name, quantity, typ, sku, price, cost, income, expense, asset string
}

// testProductHeadings are the 17 headings of testdrive-products.csv.
var testProductHeadings = []string{
	"Product/Service Name", "Variant Name", "Quantity on hand", "Item type", "Single,parent or variant?", "Category",
	"SKU", "Taxable", "Price", "Cost", "Income Account", "Expense Account", "Inventory asset account",
	"Sales Description", "Purchase Description", "Reorder Point", "Preferred Supplier",
}

// testProductsFile is a products file; data row i is file row i+2.
func testProductsFile(t *testing.T, rows ...testProduct) File {
	t.Helper()
	all := [][]string{testProductHeadings}
	for _, p := range rows {
		all = append(all, []string{
			p.name, p.name, p.quantity, p.typ, "Single", "", p.sku, "No", p.price, p.cost,
			p.income, p.expense, p.asset, "", "", "", "",
		})
	}
	return testFile(t, "products", "case-products.csv", testCSV(t, all...), nil)
}

// testInventoryFile is an Inventory Valuation Summary as of 2026-11-29; data
// row i is file row i+5. Each row is name, quantity, asset value.
func testInventoryFile(t *testing.T, rows ...[3]string) File {
	t.Helper()
	all := [][]string{
		{"QBO case Pool Company", "", "", "", ""},
		{"Inventory Valuation Summary", "", "", "", ""},
		{"As of Nov 29, 2026", "", "", "", ""},
		{"", "SKU", "Qty", "Asset Value", "Calc. Avg"},
	}
	for _, r := range rows {
		all = append(all, []string{r[0], "", r[1], r[2], ""})
	}
	return testFile(t, "inventory", "case-inventory.csv", testCSV(t, all...), nil)
}

func testRealProductCells(t *testing.T) map[int][]string {
	t.Helper()
	cells := map[int][]string{}
	for _, r := range readRealTable(t, "testdrive-products.csv", "products").Rows {
		cells[r.Number] = r.Cells
	}
	return cells
}

// testRealProductMapping is the column of each account field of the real
// products file.
var testRealProductMapping = map[string]int{"income_account": 10, "expense_account": 11, "inventory_account": 12, "type": 3}

func TestPlanProducts_RealFiles(t *testing.T) {
	resp := testRealPlan(t, api.Snapshot{},
		testRealFile(t, "accounts", "testdrive-accounts.csv"),
		testRealFile(t, "products", "testdrive-products.csv"),
	)
	k := testKind(t, resp, "products")
	cells := testRealProductCells(t)
	if len(k.Rows) != len(cells) || len(k.Rows) == 0 {
		t.Fatalf("%d rows, want the %d of the file", len(k.Rows), len(cells))
	}
	sawService, sawInventory := false, false
	for _, r := range k.Rows {
		if r.Status != api.StatusReady {
			t.Errorf("row %d (%s): status %q, reason %q; want ready", r.Row, r.Name, r.Status, r.Reason)
			continue
		}
		_, b := testWriteOf(t, resp, "products", r.Row)
		switch cells[r.Row][testRealProductMapping["type"]] {
		case "Service":
			sawService = true
			if b["type"] != "service" {
				t.Errorf("row %d: type %v, want service", r.Row, b["type"])
			}
		case "Inventory":
			sawInventory = true
			if b["type"] != "inventory" {
				t.Errorf("row %d: type %v, want inventory", r.Row, b["type"])
			}
		}
	}
	if !sawService || !sawInventory {
		t.Errorf("checked a Service row %v and an Inventory row %v; want both", sawService, sawInventory)
	}
	groups := 0
	for _, g := range resp.Writes {
		if g.Kind != "products" {
			continue
		}
		groups++
		if len(g.Writes) == 0 || len(g.Writes) > 50 {
			t.Errorf("a products group of %d writes, want 1 to 50", len(g.Writes))
		}
		for _, w := range g.Writes {
			if w.Collection != "books_products" || w.Op != api.OpCreate {
				t.Errorf("write %s: %s %s, want create books_products", w.ID, w.Op, w.Collection)
			}
		}
	}
	if groups == 0 {
		t.Error("no products group")
	}
}

func TestPlanProducts_AccountsFromBooksOrMissing(t *testing.T) {
	cells := testRealProductCells(t)
	t.Run("no accounts", func(t *testing.T) {
		resp := testRealPlan(t, api.Snapshot{}, testRealFile(t, "products", "testdrive-products.csv"))
		k := testKind(t, resp, "products")
		for _, r := range k.Rows {
			row := cells[r.Row]
			var wants []string
			for _, field := range []string{"income_account", "expense_account", "inventory_account"} {
				if name := row[testRealProductMapping[field]]; name != "" {
					wants = append(wants, "No account named "+name+".")
				}
			}
			if len(wants) == 0 {
				continue
			}
			if r.Status != api.StatusError || !testOneOf(r.Reason, wants) {
				t.Errorf("row %d (%s): status %q, reason %q; want an Error, one of %q", r.Row, r.Name, r.Status, r.Reason, wants)
			}
		}
		if n := len(testWrites(resp, "products")); n != 0 {
			t.Errorf("%d product writes, want none", n)
		}
	})
	t.Run("accounts in Books", func(t *testing.T) {
		accounts := testRealPlan(t, api.Snapshot{}, testRealFile(t, "accounts", "testdrive-accounts.csv"))
		snap := testSnapshotFrom(t, accounts)
		idOf := map[string]string{}
		for _, a := range snap.Accounts {
			idOf[a.FullName] = a.ID
		}
		resp := testRealPlan(t, snap, testRealFile(t, "products", "testdrive-products.csv"))
		k := testKind(t, resp, "products")
		bodyKey := map[string]string{"income_account": "income_account", "expense_account": "expense_account", "inventory_account": "asset_account"}
		for _, r := range k.Rows {
			if r.Status != api.StatusReady {
				t.Errorf("row %d (%s): status %q, reason %q; want ready", r.Row, r.Name, r.Status, r.Reason)
				continue
			}
			_, b := testWriteOf(t, resp, "products", r.Row)
			for field, key := range bodyKey {
				name := cells[r.Row][testRealProductMapping[field]]
				if name == "" {
					continue
				}
				if b[key] != idOf[name] || idOf[name] == "" {
					t.Errorf("row %d: %s = %v, want the Books id %q of %s", r.Row, key, b[key], idOf[name], name)
				}
			}
		}
	})
}

func testOneOf(got string, wants []string) bool {
	for _, w := range wants {
		if got == w {
			return true
		}
	}
	return false
}

func TestPlanProducts_Types(t *testing.T) {
	resp := testPlan(t, testProductSnapshot(), testProductsFile(t,
		testProduct{name: "QBO case Hose", typ: "Non-inventory", income: "QBO case Sales"},
		testProduct{name: "QBO case Kit", typ: "Bundle", income: "QBO case Sales"},
		testProduct{name: "QBO case Gift", typ: "Gadget", income: "QBO case Sales"},
	))
	k := testKind(t, resp, "products")
	testStatus(t, k, 2, api.StatusReady, "")
	if _, b := testWriteOf(t, resp, "products", 2); b["type"] != "non_inventory" {
		t.Errorf("Non-inventory: type %v, want non_inventory", b["type"])
	}
	testStatus(t, k, 3, api.StatusSkipped, testBundleReason)
	testStatus(t, k, 4, api.StatusError, "QuickBooks type Gadget is not known.")
	if n := len(testWrites(resp, "products")); n != 1 {
		t.Errorf("%d writes, want only the Non-inventory row's", n)
	}
}

func TestPlanProducts_CategoryPrefix(t *testing.T) {
	t.Run("dropped", func(t *testing.T) {
		resp := testPlan(t, testProductSnapshot(), testProductsFile(t,
			testProduct{name: "Design:Rock", typ: "Service", income: "QBO case Sales"},
		))
		testStatus(t, testKind(t, resp, "products"), 2, api.StatusReady, "")
		if _, b := testWriteOf(t, resp, "products", 2); b["name"] != "Rock" {
			t.Errorf("name %v, want Rock", b["name"])
		}
	})
	t.Run("kept when two would share a name", func(t *testing.T) {
		resp := testPlan(t, testProductSnapshot(), testProductsFile(t,
			testProduct{name: "Design:Rock", typ: "Service", income: "QBO case Sales"},
			testProduct{name: "Garden:Rock", typ: "Service", income: "QBO case Sales"},
		))
		k := testKind(t, resp, "products")
		for row, want := range map[int]string{2: "Design:Rock", 3: "Garden:Rock"} {
			testStatus(t, k, row, api.StatusReady, "")
			if _, b := testWriteOf(t, resp, "products", row); b["name"] != want {
				t.Errorf("row %d: name %v, want %s", row, b["name"], want)
			}
		}
	})
	t.Run("matched in Books without case", func(t *testing.T) {
		snap := testProductSnapshot()
		snap.Products = []api.SnapshotProduct{{ID: "snaprock0000001", Name: "rock", Type: "service"}}
		resp := testPlan(t, snap, testProductsFile(t,
			testProduct{name: "Design:Rock", typ: "Service", income: "QBO case Sales"},
		))
		testStatus(t, testKind(t, resp, "products"), 2, api.StatusSkipped, "already exists")
		if n := len(testWrites(resp, "products")); n != 0 {
			t.Errorf("%d writes, want none", n)
		}
	})
}

func TestPlanProducts_AccountRules(t *testing.T) {
	long := strings.Repeat("P", 201)
	resp := testPlan(t, testProductSnapshot(), testProductsFile(t,
		/* 2 */ testProduct{name: "QBO case No income", typ: "Service"},
		/* 3 */ testProduct{name: "QBO case Wrong income", typ: "Service", income: "QBO case Supplies"},
		/* 4 */ testProduct{name: "QBO case Lost income", typ: "Service", income: "QBO case Nowhere"},
		/* 5 */ testProduct{name: "QBO case Old income", typ: "Service", income: "QBO case Old sales"},
		/* 6 */ testProduct{name: "QBO case Wrong asset", typ: "Inventory", income: "QBO case Sales", expense: "QBO case COGS", asset: "QBO case Checking"},
		/* 7 */ testProduct{name: "QBO case Wrong COGS", typ: "Inventory", income: "QBO case Sales", expense: "QBO case Supplies", asset: "QBO case Stock asset"},
		/* 8 */ testProduct{name: "QBO case No asset", typ: "Inventory", income: "QBO case Sales", expense: "QBO case COGS"},
		/* 9 */ testProduct{name: "QBO case No COGS", typ: "Inventory", income: "QBO case Sales", asset: "QBO case Stock asset"},
		/* 10 */ testProduct{name: "QBO case Bought", typ: "Service", income: "QBO case Sales", expense: "QBO case Supplies", cost: "3.00"},
		/* 11 */ testProduct{name: "QBO case Cost only", typ: "Service", income: "QBO case Sales", cost: "4.00"},
		/* 12 */ testProduct{name: "QBO case Plain", typ: "Service", income: "QBO case Sales"},
		/* 13 */ testProduct{name: long, typ: "Service", income: "QBO case Sales"},
		/* 14 */ testProduct{name: "QBO case Other income", typ: "Non-inventory", income: "QBO case Other income"},
		/* 15 */ testProduct{name: "QBO case Stock no income", typ: "Inventory", expense: "QBO case COGS", asset: "QBO case Stock asset"},
		/* 16 */ testProduct{name: "QBO case Hose no income", typ: "Non-inventory"},
		/* 17 */ testProduct{name: "QBO case Lost expense", typ: "Service", income: "QBO case Sales", expense: "QBO case Gone"},
		/* 18 */ testProduct{name: "QBO case Old expense", typ: "Service", income: "QBO case Sales", expense: "QBO case Old sales"},
	))
	k := testKind(t, resp, "products")
	testStatus(t, k, 2, api.StatusError, "A product needs an income account.")
	testStatus(t, k, 3, api.StatusError, "QBO case Supplies is not an income account.")
	testStatus(t, k, 4, api.StatusError, "No account named QBO case Nowhere.")
	testStatus(t, k, 5, api.StatusError, "QBO case Old sales is inactive in Books.")
	testStatus(t, k, 6, api.StatusError, "QBO case Checking is not an Other current asset account.")
	testStatus(t, k, 7, api.StatusError, "QBO case Supplies is not a Cost of goods sold account.")
	testStatus(t, k, 8, api.StatusReady, "")
	if _, b := testWriteOf(t, resp, "products", 8); b["asset_account"] != nil {
		t.Errorf("row 8: asset_account %v, want no key (Books gives its default)", b["asset_account"])
	}
	testStatus(t, k, 9, api.StatusReady, "")
	if _, b := testWriteOf(t, resp, "products", 9); b["expense_account"] != nil {
		t.Errorf("row 9: expense_account %v, want no key (Books gives its default)", b["expense_account"])
	}
	testStatus(t, k, 10, api.StatusReady, "")
	if _, b := testWriteOf(t, resp, "products", 10); b["purchases"] != true || b["cost"] != float64(300) || b["expense_account"] != "snapsupply00001" {
		t.Errorf("row 10: purchases %v, cost %v, expense_account %v; want true, 300, snapsupply00001", b["purchases"], b["cost"], b["expense_account"])
	}
	testStatus(t, k, 11, api.StatusReady, "")
	if got := testRow(t, k, 11).Detail; !strings.Contains(got, "Purchase cost not imported: the row has no expense account.") {
		t.Errorf("row 11: detail %q, want the purchase cost not imported", got)
	}
	if _, b := testWriteOf(t, resp, "products", 11); (b["purchases"] != nil && b["purchases"] != false) || b["cost"] != nil {
		t.Errorf("row 11: purchases %v, cost %v; want purchases false and no cost", b["purchases"], b["cost"])
	}
	testStatus(t, k, 12, api.StatusReady, "")
	if got := testRow(t, k, 12).Detail; got != "" {
		t.Errorf("row 12: detail %q, want none", got)
	}
	if _, b := testWriteOf(t, resp, "products", 12); b["purchases"] != nil && b["purchases"] != false {
		t.Errorf("row 12: purchases %v, want false without an expense account", b["purchases"])
	}
	testStatus(t, k, 13, api.StatusError, "The name is over 200 characters.")
	testStatus(t, k, 14, api.StatusReady, "")
	if _, b := testWriteOf(t, resp, "products", 14); b["income_account"] != "snapother000001" {
		t.Errorf("row 14: income_account %v, want the Other income account snapother000001", b["income_account"])
	}
	testStatus(t, k, 15, api.StatusError, "A product needs an income account.")
	testStatus(t, k, 16, api.StatusError, "A product needs an income account.")
	testStatus(t, k, 17, api.StatusError, "No account named QBO case Gone.")
	testStatus(t, k, 18, api.StatusError, "QBO case Old sales is inactive in Books.")
}

func TestPlanProducts_Body(t *testing.T) {
	resp := testPlan(t, testProductSnapshot(), testProductsFile(t,
		testProduct{name: "QBO case Widget", quantity: "3", typ: "Inventory", sku: "W100-01", price: "20.00", cost: "8.00",
			income: "QBO case Sales", expense: "QBO case COGS", asset: "QBO case Stock asset"},
		testProduct{name: "QBO case Bad price", typ: "Service", price: "abc", income: "QBO case Sales"},
	))
	k := testKind(t, resp, "products")
	testStatus(t, k, 2, api.StatusReady, "")
	w, b := testWriteOf(t, resp, "products", 2)
	want := map[string]any{
		"id": w.ID, "type": "inventory", "name": "QBO case Widget", "vendor_part_no": "W100-01",
		"price": float64(2000), "cost": float64(800),
		"income_account": "snapsales000001", "expense_account": "snapcogs0000001", "asset_account": "snapstock000001",
		"purchases": true, "opening_quantity": float64(3), "opening_value": float64(2400), "opening_date": testCaseDate,
	}
	if !reflect.DeepEqual(b, want) {
		t.Errorf("body %v,\nwant %v", b, want)
	}
	for _, key := range []string{"code", "currency", "sku"} {
		if _, has := b[key]; has {
			t.Errorf("the body has the key %q", key)
		}
	}
	testStatus(t, k, 3, api.StatusError, "Sales price is not an amount.")
}

func TestPlanProducts_InventoryValuationFile(t *testing.T) {
	var openingValues map[string]int64
	testProbe(t, func(r *run) {
		openingValues = map[string]int64{}
		for id, v := range r.openingValues {
			openingValues[id] = v
		}
	})
	resp := testRealPlan(t, api.Snapshot{},
		testRealFile(t, "accounts", "testdrive-accounts.csv"),
		testRealFile(t, "products", "testdrive-products.csv"),
		testRealFile(t, "inventory", "testdrive-inventory-valuation.xlsx"),
	)
	want := map[string][2]float64{"Pump": {25, 25000}, "Sand Filter": {2, 25000}, "Return Jets": {25, 1875}, "PVC Pipes": {31, 7750}}
	seen := 0
	for _, w := range testWrites(resp, "products") {
		b := testBody(t, w)
		stock, ok := want[fmt.Sprint(b["name"])]
		if !ok {
			continue
		}
		seen++
		if b["opening_quantity"] != stock[0] || b["opening_value"] != stock[1] || b["opening_date"] != testDate {
			t.Errorf("%v: opening %v, %v, %v; want %v, %v, %s", b["name"], b["opening_quantity"], b["opening_value"], b["opening_date"], stock[0], stock[1], testDate)
		}
	}
	if seen != 4 {
		t.Errorf("%d Inventory items written, want 4", seen)
	}
	inv := testKind(t, resp, "inventory")
	if inv.Ready != 4 || len(inv.Rows) != 4 {
		t.Errorf("inventory: %d rows, %d Ready; want 4 Ready", len(inv.Rows), inv.Ready)
	}
	done := false
	for _, g := range resp.Writes {
		if g.Kind == "inventory" {
			t.Errorf("a write group of kind inventory: %+v", g)
		}
		if g.Kind == "products" {
			for _, c := range g.Done {
				if c == (api.KindCount{Kind: "inventory", Rows: 4}) {
					done = true
				}
			}
		}
	}
	if !done {
		t.Error("no products group has {inventory, 4} in its Done")
	}
	assetID := ""
	for _, w := range testWrites(resp, "accounts") {
		if testBody(t, w)["name"] == "Inventory Asset" {
			assetID = w.ID
		}
	}
	if assetID == "" {
		t.Fatal("no write of the account Inventory Asset")
	}
	if openingValues[assetID] != 59625 {
		t.Errorf("openingValues[Inventory Asset] = %d, want 59625 (all: %v)", openingValues[assetID], openingValues)
	}
}

func TestPlanProducts_OpeningStockWithoutValuationFile(t *testing.T) {
	t.Run("quantity times cost", func(t *testing.T) {
		resp := testPlan(t, testProductSnapshot(), testProductsFile(t,
			testProduct{name: "QBO case Valve", quantity: "4", typ: "Inventory", cost: "2.50",
				income: "QBO case Sales", expense: "QBO case COGS", asset: "QBO case Stock asset"},
		))
		testStatus(t, testKind(t, resp, "products"), 2, api.StatusReady, "")
		if _, b := testWriteOf(t, resp, "products", 2); b["opening_quantity"] != float64(4) || b["opening_value"] != float64(1000) || b["opening_date"] != testCaseDate {
			t.Errorf("opening %v, %v, %v; want 4, 1000, %s", b["opening_quantity"], b["opening_value"], b["opening_date"], testCaseDate)
		}
		if n := testHasNote(resp, testNoValuationNote); n != 1 {
			t.Errorf("the note %q is there %d times, want once; notes %q", testNoValuationNote, n, resp.Notes)
		}
	})
	t.Run("no item with a quantity", func(t *testing.T) {
		resp := testPlan(t, testProductSnapshot(), testProductsFile(t,
			testProduct{name: "QBO case Valve", quantity: "0", typ: "Inventory", cost: "2.50",
				income: "QBO case Sales", expense: "QBO case COGS", asset: "QBO case Stock asset"},
		))
		if n := testHasNote(resp, testNoValuationNote); n != 0 {
			t.Errorf("notes %q, want no %q", resp.Notes, testNoValuationNote)
		}
	})
}

func TestPlanProducts_QuantityWithoutOpeningStock(t *testing.T) {
	item := func(name, quantity string) testProduct {
		return testProduct{name: name, quantity: quantity, typ: "Inventory", cost: "2.50",
			income: "QBO case Sales", expense: "QBO case COGS", asset: "QBO case Stock asset"}
	}
	resp := testPlan(t, testProductSnapshot(), testProductsFile(t,
		item("QBO case Below", "-2"),
		item("QBO case Fine", "1.234"),
		item("QBO case Zero", "0"),
		item("QBO case Blank", ""),
	))
	k := testKind(t, resp, "products")
	details := map[int]string{
		2: "No opening stock: the quantity is below zero.",
		3: "No opening stock: the quantity has more than 2 decimals.",
		4: "",
		5: "",
	}
	for row, detail := range details {
		got := testRow(t, k, row)
		if got.Status != api.StatusReady || got.Detail != detail {
			t.Errorf("row %d: status %q, detail %q; want ready, %q", row, got.Status, got.Detail, detail)
		}
		_, b := testWriteOf(t, resp, "products", row)
		for _, key := range []string{"opening_quantity", "opening_value", "opening_date"} {
			if _, has := b[key]; has {
				t.Errorf("row %d: the body has %s, want no opening stock", row, key)
			}
		}
	}
}

func TestPlanProducts_CostingMethodNote(t *testing.T) {
	stocked := testProduct{name: "QBO case Valve", quantity: "4", typ: "Inventory", cost: "2.50",
		income: "QBO case Sales", expense: "QBO case COGS", asset: "QBO case Stock asset"}
	empty := stocked
	empty.quantity = "0"
	cases := []struct {
		what   string
		method string
		locked bool
		item   testProduct
		note   string
	}{
		{"fifo", "fifo", false, stocked, "Importing inventory locks the costing method (FIFO)."},
		{"average", "average", false, stocked, "Importing inventory locks the costing method (Average cost)."},
		{"locked", "fifo", true, stocked, ""},
		{"no opening stock", "fifo", false, empty, ""},
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			snap := testProductSnapshot()
			snap.CostingMethod, snap.CostingLocked = c.method, c.locked
			resp := testPlan(t, snap, testProductsFile(t, c.item))
			var locks []string
			for _, n := range resp.Notes {
				if strings.HasPrefix(n, "Importing inventory locks the costing method") {
					locks = append(locks, n)
				}
			}
			var want []string
			if c.note != "" {
				want = []string{c.note}
			}
			if !reflect.DeepEqual(locks, want) {
				t.Errorf("costing notes %q, want %q", locks, want)
			}
		})
	}
}

func TestPlanProducts_InventoryRows(t *testing.T) {
	t.Run("with a products file", func(t *testing.T) {
		snap := testProductSnapshot()
		snap.Products = []api.SnapshotProduct{{ID: "snapoldprod0001", Name: "QBO case Old", Type: "inventory"}}
		resp := testPlan(t, snap,
			testProductsFile(t, testProduct{name: "QBO case Widget", quantity: "3", typ: "Inventory", cost: "8.00",
				income: "QBO case Sales", expense: "QBO case COGS", asset: "QBO case Stock asset"}),
			testInventoryFile(t,
				[3]string{"QBO case Widget", "3", "24.00"},
				[3]string{"QBO case Ghost", "1", "5.00"},
				[3]string{"QBO case Old", "2", "10.00"},
			),
		)
		k := testKind(t, resp, "inventory")
		testStatus(t, k, 5, api.StatusReady, "")
		testStatus(t, k, 6, api.StatusError, "No Inventory item named QBO case Ghost.")
		testStatus(t, k, 7, api.StatusSkipped, "already exists")
	})
	t.Run("without a products file", func(t *testing.T) {
		resp := testPlan(t, testProductSnapshot(), testInventoryFile(t, [3]string{"QBO case Widget", "3", "24.00"}))
		testStatus(t, testKind(t, resp, "inventory"), 5, api.StatusError, "No Inventory item named QBO case Widget.")
	})
}

// When Books has an opening balance entry, posted or draft, of any memo and
// date, no item gets opening stock (human, 2026-11-29): Books posts opening
// stock against Opening Balance Equity, which the entry already holds.
func TestPlanProducts_OpeningBalancesInBooks(t *testing.T) {
	const refused = "Books has opening balances already. Import inventory in the same run as the trial balance."
	entries := []struct {
		what string
		snap func(s *api.Snapshot)
	}{
		{"an opening entry of another date", func(s *api.Snapshot) { s.OpeningBalanceDate = "2026-01-01" }},
		{"the import's posted entry", func(s *api.Snapshot) {
			s.OpeningBalanceID, s.OpeningBalanceStatus, s.OpeningBalanceMemo, s.OpeningBalanceDate = "abc", "posted", "QuickBooks import: opening balances", testCaseDate
		}},
		{"the import's draft of the Starting date", func(s *api.Snapshot) {
			s.OpeningBalanceID, s.OpeningBalanceStatus, s.OpeningBalanceMemo, s.OpeningBalanceDate = "abc", "draft", "QuickBooks import: opening balances", testCaseDate
		}},
		{"a draft made by hand", func(s *api.Snapshot) {
			s.OpeningBalanceID, s.OpeningBalanceStatus, s.OpeningBalanceMemo, s.OpeningBalanceDate = "abc", "draft", "Typed in Books", testCaseDate
		}},
	}
	item := testProduct{name: "QBO case Widget", quantity: "3", typ: "Inventory", cost: "8.00",
		income: "QBO case Sales", expense: "QBO case COGS", asset: "QBO case Stock asset"}
	service := testProduct{name: "QBO case Labor", typ: "Service", price: "40.00", income: "QBO case Sales"}
	// noStockNotes fails on a note that only a stocked item gives.
	noStockNotes := func(t *testing.T, resp api.PlanResponse) {
		t.Helper()
		for _, n := range resp.Notes {
			if n == testNoValuationNote || strings.HasPrefix(n, "Importing inventory locks the costing method") {
				t.Errorf("note %q, want none: no item is stocked", n)
			}
		}
	}
	for _, e := range entries {
		t.Run(e.what+", with an Inventory value file", func(t *testing.T) {
			var openingValues map[string]int64
			testProbe(t, func(r *run) {
				openingValues = map[string]int64{}
				for id, v := range r.openingValues {
					openingValues[id] = v
				}
			})
			snap := testProductSnapshot()
			snap.CostingLocked = false
			snap.Products = []api.SnapshotProduct{{ID: "snapoldprod0001", Name: "QBO case Old", Type: "inventory"}}
			e.snap(&snap)
			withoutEntry := testPlan(t, testProductSnapshot(), testProductsFile(t, item, service))
			resp := testPlan(t, snap,
				testProductsFile(t, item, service),
				testInventoryFile(t,
					[3]string{"QBO case Widget", "3", "24.00"},
					[3]string{"QBO case Ghost", "1", "5.00"},
					[3]string{"QBO case Old", "2", "10.00"},
				),
			)
			inv := testKind(t, resp, "inventory")
			for _, row := range []int{5, 6} {
				testStatus(t, inv, row, api.StatusError, refused)
			}
			// QBO case Old is in Books: it gets no stock in any case, so the
			// refusal does not reach it (spec line 87).
			testStatus(t, inv, 7, api.StatusSkipped, "already exists")
			products := testKind(t, resp, "products")
			got := testRow(t, products, 2)
			if got.Status != api.StatusReady || !strings.Contains(got.Detail, refused) {
				t.Errorf("the item: status %q, detail %q; want ready, %q", got.Status, got.Detail, refused)
			}
			_, b := testWriteOf(t, resp, "products", 2)
			testNoKeys(t, "the item", b, "opening_quantity", "opening_value", "opening_date")
			if !reflect.DeepEqual(testRow(t, products, 3), testRow(t, testKind(t, withoutEntry, "products"), 3)) {
				t.Errorf("the service row %+v differs from the plan without an opening entry", testRow(t, products, 3))
			}
			if _, sb := testWriteOf(t, resp, "products", 3); sb["type"] != "service" {
				t.Errorf("the service body %v, want type service", sb)
			}
			noStockNotes(t, resp)
			if openingValues["snapstock000001"] != 0 {
				t.Errorf("openingValues[QBO case Stock asset] = %d, want 0: no item is stocked", openingValues["snapstock000001"])
			}
		})
	}
	t.Run("without an Inventory value file", func(t *testing.T) {
		snap := testProductSnapshot()
		snap.CostingLocked = false
		snap.OpeningBalanceDate = "2026-01-01"
		resp := testPlan(t, snap, testProductsFile(t, item))
		got := testRow(t, testKind(t, resp, "products"), 2)
		if got.Status != api.StatusReady || !strings.Contains(got.Detail, refused) {
			t.Errorf("the item: status %q, detail %q; want ready, %q", got.Status, got.Detail, refused)
		}
		_, b := testWriteOf(t, resp, "products", 2)
		testNoKeys(t, "the item", b, "opening_quantity", "opening_value", "opening_date")
		noStockNotes(t, resp)
	})
	t.Run("an Inventory item with quantity 0 and no Inventory value file", func(t *testing.T) {
		snap := testProductSnapshot()
		snap.OpeningBalanceDate = "2026-01-01"
		empty := item
		empty.quantity = "0"
		resp := testPlan(t, snap, testProductsFile(t, empty))
		got := testRow(t, testKind(t, resp, "products"), 2)
		if got.Status != api.StatusReady || got.Detail != refused {
			t.Errorf("the item: status %q, detail %q; want ready, %q", got.Status, got.Detail, refused)
		}
	})
	t.Run("a run after a stopped run", func(t *testing.T) {
		// The stopped run wrote the products with their stock and the
		// import's own opening draft of the Starting date.
		snap := testProductSnapshot()
		snap.Products = []api.SnapshotProduct{
			{ID: "snapwidget00001", Name: "QBO case Widget", Type: "inventory", OpeningValue: 2400, AssetAccount: "snapstock000001"},
			{ID: "snaplabor000001", Name: "QBO case Labor", Type: "service"},
			{ID: "snapoldprod0001", Name: "QBO case Old", Type: "inventory", OpeningValue: 1000, AssetAccount: "snapstock000001"},
		}
		snap.OpeningBalanceID, snap.OpeningBalanceStatus, snap.OpeningBalanceMemo, snap.OpeningBalanceDate = "abc", "draft", testOpeningMemo, testCaseDate
		resp := testPlan(t, snap,
			testProductsFile(t, item, service),
			testInventoryFile(t,
				[3]string{"QBO case Widget", "3", "24.00"},
				[3]string{"QBO case Old", "2", "10.00"},
			),
		)
		inv := testKind(t, resp, "inventory")
		testStatus(t, inv, 5, api.StatusSkipped, "already exists")
		testStatus(t, inv, 6, api.StatusSkipped, "already exists")
		for _, k := range resp.Kinds {
			for _, row := range k.Rows {
				if row.Status == api.StatusError {
					t.Errorf("%s row %d (%s): error %q, want no error", k.Kind, row.Row, row.Name, row.Reason)
				}
			}
		}
		if len(testWrites(resp, "products")) != 0 {
			t.Errorf("product writes %+v, want none", testWrites(resp, "products"))
		}
	})
	t.Run("a date rule comes first", func(t *testing.T) {
		snap := testProductSnapshot()
		snap.OpeningBalanceDate, snap.CloseDate = "2026-01-01", testCaseDate
		resp := testPlan(t, snap, testProductsFile(t, item), testInventoryFile(t, [3]string{"QBO case Widget", "3", "24.00"}))
		testStatus(t, testKind(t, resp, "inventory"), 5, api.StatusError, "The books are closed through 2026-11-29.")
		got := testRow(t, testKind(t, resp, "products"), 2)
		if got.Status != api.StatusReady || got.Detail != "No opening stock: the books are closed through 2026-11-29." {
			t.Errorf("the item: status %q, detail %q; want ready, the close date detail", got.Status, got.Detail)
		}
	})
}

// An account that is an Error row of the accounts file is not found by its
// leaf name in another account: the product row is an Error that names it.
func TestPlanProducts_AccountInAnErrorRow(t *testing.T) {
	cases := []struct {
		what, errorRow, booksAccount, cell string
	}{
		{"full name", "Services", "Income:Services", "Services"},
		{"leaf name", "Parts:Repairs", "Other:Repairs", "Repairs"},
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			snap := testProductSnapshot()
			snap.Accounts = append(snap.Accounts, api.SnapshotAccount{ID: "snapleaf0000001", FullName: c.booksAccount, Type: "income", DetailType: "service_income"})
			resp := testPlan(t, snap,
				testAccountsFile(t, []string{c.errorRow, "Mystery", "", "", ""}),
				testProductsFile(t, testProduct{name: "QBO case Repair visit", typ: "Service", income: c.cell}),
			)
			if got := testRow(t, testKind(t, resp, "accounts"), 2); got.Status != api.StatusError {
				t.Fatalf("accounts row 2 (%s): status %q, want an Error row", c.errorRow, got.Status)
			}
			testStatus(t, testKind(t, resp, "products"), 2, api.StatusError, "No account named "+c.cell+".")
			if n := len(testWrites(resp, "products")); n != 0 {
				t.Errorf("%d product writes, want none (the product would be put on %s)", n, c.booksAccount)
			}
		})
	}
}

// Two Inventory value rows of one item: the first gives the opening stock,
// the second is an Error that names the first.
func TestPlanProducts_TwoInventoryRowsOfOneItem(t *testing.T) {
	resp := testPlan(t, testProductSnapshot(),
		testProductsFile(t, testProduct{name: "Pump", quantity: "9", typ: "Inventory", cost: "1.00",
			income: "QBO case Sales", expense: "QBO case COGS", asset: "QBO case Stock asset"}),
		testInventoryFile(t,
			[3]string{"Pump", "3", "24.00"},
			[3]string{"Filtration:Pump", "7", "70.00"},
		),
	)
	k := testKind(t, resp, "inventory")
	testStatus(t, k, 5, api.StatusReady, "")
	testStatus(t, k, 6, api.StatusError, "Row 5 has the same name.")
	testStatus(t, testKind(t, resp, "products"), 2, api.StatusReady, "")
	if _, b := testWriteOf(t, resp, "products", 2); b["opening_quantity"] != float64(3) || b["opening_value"] != float64(2400) {
		t.Errorf("opening %v, %v; want 3, 2400 (the first Inventory value row only)", b["opening_quantity"], b["opening_value"])
	}
}

// Books caps opening_quantity at 1,000,000 and opening_value at
// 9007199254740991 cents (../books/pb-migrations/2100000038_create_books_inventory.js):
// over a cap the item is imported without opening stock.
func TestPlanProducts_OpeningStockOverBooksLimits(t *testing.T) {
	const (
		quantityDetail = "No opening stock: the quantity is over 1,000,000."
		valueDetail    = "No opening stock: the value is over the Books limit."
	)
	item := func(quantity, cost string) testProduct {
		return testProduct{name: "QBO case Big", quantity: quantity, typ: "Inventory", cost: cost,
			income: "QBO case Sales", expense: "QBO case COGS", asset: "QBO case Stock asset"}
	}
	cases := []struct {
		what      string
		product   testProduct
		inventory *[3]string
		detail    string
	}{
		{"quantity from the Inventory value file", item("1", "1.00"), &[3]string{"QBO case Big", "1000001", "10.00"}, quantityDetail},
		{"quantity on hand", item("1000001", "1.00"), nil, quantityDetail},
		{"value from the Inventory value file", item("1", "1.00"), &[3]string{"QBO case Big", "1", "90071992547409.92"}, valueDetail},
		{"quantity times cost", item("2", "45035996273704.96"), nil, valueDetail},
	}
	for _, c := range cases {
		t.Run(c.what, func(t *testing.T) {
			files := []File{testProductsFile(t, c.product)}
			if c.inventory != nil {
				files = append(files, testInventoryFile(t, *c.inventory))
			}
			resp := testPlan(t, testProductSnapshot(), files...)
			got := testRow(t, testKind(t, resp, "products"), 2)
			if got.Status != api.StatusReady || got.Detail != c.detail {
				t.Errorf("status %q, reason %q, detail %q; want ready, %q", got.Status, got.Reason, got.Detail, c.detail)
			}
			if got.Status != api.StatusReady {
				return
			}
			_, b := testWriteOf(t, resp, "products", 2)
			for _, key := range []string{"opening_quantity", "opening_value", "opening_date"} {
				if v, has := b[key]; has {
					t.Errorf("the body has %s = %v, want no opening stock", key, v)
				}
			}
		})
	}
	t.Run("at the limits", func(t *testing.T) {
		resp := testPlan(t, testProductSnapshot(), testProductsFile(t, item("1", "1.00")),
			testInventoryFile(t, [3]string{"QBO case Big", "1000000", "90071992547409.91"}))
		testStatus(t, testKind(t, resp, "products"), 2, api.StatusReady, "")
		if _, b := testWriteOf(t, resp, "products", 2); b["opening_quantity"] != float64(1000000) || b["opening_value"] != float64(9007199254740991) {
			t.Errorf("opening %v, %v; want 1000000, 9007199254740991", b["opening_quantity"], b["opening_value"])
		}
	})
}

// Books keeps at most 100 characters of a vendor part number.
func TestPlanProducts_LongSKU(t *testing.T) {
	resp := testPlan(t, testProductSnapshot(), testProductsFile(t,
		testProduct{name: "QBO case Long SKU", typ: "Service", sku: strings.Repeat("S", 101), income: "QBO case Sales"},
		testProduct{name: "QBO case Full SKU", typ: "Service", sku: strings.Repeat("S", 100), income: "QBO case Sales"},
	))
	k := testKind(t, resp, "products")
	got := testRow(t, k, 2)
	if got.Status != api.StatusReady || got.Detail != "SKU not imported: it is over 100 characters." {
		t.Errorf("row 2: status %q, reason %q, detail %q; want ready, %q", got.Status, got.Reason, got.Detail, "SKU not imported: it is over 100 characters.")
	}
	if got.Status == api.StatusReady {
		if _, b := testWriteOf(t, resp, "products", 2); b["vendor_part_no"] != nil {
			t.Errorf("row 2: vendor_part_no has %d characters, want no key", len(fmt.Sprint(b["vendor_part_no"])))
		}
	}
	testStatus(t, k, 3, api.StatusReady, "")
	if _, b := testWriteOf(t, resp, "products", 3); b["vendor_part_no"] != strings.Repeat("S", 100) {
		t.Errorf("row 3: vendor_part_no %v, want the 100 characters", b["vendor_part_no"])
	}
}

// The case file of the e2e tests plans as its brief says, with the case
// accounts file.
func TestPlanProducts_CaseFile(t *testing.T) {
	resp := testPlan(t, api.Snapshot{CostingMethod: "fifo"},
		testFile(t, "accounts", "case-accounts.csv", fileBytes(t, testCasesDir, "case-accounts.csv"), nil),
		testFile(t, "products", "case-products.csv", fileBytes(t, testCasesDir, "case-products.csv"), nil),
	)
	k := testKind(t, resp, "products")
	testStatus(t, k, 2, api.StatusError, "No account named QBO case Stock.")
	testStatus(t, k, 3, api.StatusSkipped, testBundleReason)
	testStatus(t, k, 4, api.StatusReady, "")
	testStatus(t, k, 5, api.StatusReady, "")
	if got := testRow(t, k, 5).Detail; got != "No opening stock: the quantity is below zero." {
		t.Errorf("QBO case Loose: detail %q, want no opening stock", got)
	}
}
