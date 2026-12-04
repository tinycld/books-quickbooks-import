package qbo

import (
	"fmt"
	"reflect"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The opening stock at the history start (spec 10.5): the Inventory Valuation
// Summary less the stock changes of the period.

const (
	testStockStart   = "2026-03-01"
	testStockDay     = "2026-11-30"
	testStockOpening = "2026-02-28"
	testBolt         = "QBO case Bolt"
	testNut          = "QBO case Nut"
)

// testOpeningStockSnapshot is Books with the accounts of the product cases,
// Opening Balance Equity, and the costing method not locked yet.
func testOpeningStockSnapshot() api.Snapshot {
	snap := testProductSnapshot()
	snap.CostingLocked = false
	snap.Accounts = append(snap.Accounts, api.SnapshotAccount{ID: testOBE, FullName: "QBO case Opening Balance Equity", Type: "equity", DetailType: "opening_balance_equity"})
	return snap
}

// testInventoryItem is a products row of a new Inventory item.
func testInventoryItem(name string) testProduct {
	return testProduct{name: name, typ: "Inventory", income: "QBO case Sales", expense: "QBO case COGS", asset: "QBO case Stock asset"}
}

// testSummaryFile is an Inventory Valuation Summary as of testStockDay; data
// row i is file row i+5. Each row is name, quantity, asset value.
func testSummaryFile(t *testing.T, rows ...[3]string) File {
	t.Helper()
	all := [][]string{
		{"QBO case Pool Company", "", "", "", ""},
		{"Inventory Valuation Summary", "", "", "", ""},
		{"As of Nov 30, 2026", "", "", "", ""},
		{"", "SKU", "Qty", "Asset Value", "Calc. Avg"},
	}
	for _, r := range rows {
		all = append(all, []string{r[0], "", r[1], r[2], ""})
	}
	return testFile(t, "inventory", "case-inventory.csv", testCSV(t, all...), nil)
}

// testDerivedStock is the stock rows of testBolt in _Derived (file rows 6 to
// 8) and the Journal of them.
func testDerivedStock(t *testing.T) (File, File) {
	t.Helper()
	stock := testStockFile(t,
		[9]string{testBolt, "01/10/2026", "Check", "1", "", "10", "200.00", "10", "200.00"}, // row 6: before the start
		[9]string{testBolt, "04/01/2026", "Check", "2", "", "5", "100.00", "15", "300.00"},  // row 7
		[9]string{testBolt, "06/01/2026", "Check", "", "", "-3", "-60.00", "12", "240.00"},  // row 8
	)
	journal := testJournal(t, testBlocks(
		testStockBlock("1", "01/10/2026", "Check", "1", "200.00"),
		testStockBlock("2", "04/01/2026", "Check", "2", "100.00"),
		testMoveBlock("3", "06/01/2026", "Check", "QBO case Checking", "QBO case Stock asset", "60.00"),
	)...)
	return stock, journal
}

// testPlanStock plans from testStockStart through testStockDay.
func testPlanStock(t *testing.T, snap api.Snapshot, files ...File) api.PlanResponse {
	t.Helper()
	return testPlanHistoryFrom(t, testStockStart, testStockDay, snap, files...)
}

// testOpeningFields answers the opening fields of the products create of the
// row, nil when it has none; it fails when the row has no create.
func testOpeningFields(t *testing.T, resp api.PlanResponse, row int) []any {
	t.Helper()
	_, b := testWriteOf(t, resp, "products", row)
	q, hasQ := b["opening_quantity"]
	v, hasV := b["opening_value"]
	d, hasD := b["opening_date"]
	if !hasQ && !hasV && !hasD {
		return nil
	}
	return []any{q, v, d}
}

// testOpeningValues probes the sum of r.openingValues after planProducts.
func testOpeningValues(t *testing.T) *int64 {
	t.Helper()
	sum := new(int64)
	testProbe(t, func(r *run) {
		*sum = 0
		for _, v := range r.openingValues {
			*sum += v
		}
	})
	return sum
}

func TestOpeningStock_Derived(t *testing.T) {
	stock, journal := testDerivedStock(t)
	products := testProductsFile(t, testInventoryItem(testBolt))
	summary := testSummaryFile(t, [3]string{testBolt, "12", "240.00"})
	var opening map[string]openingStockOf
	testProbe(t, func(r *run) { opening = r.stock.opening })
	resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary)
	if got, want := testOpeningFields(t, resp, 2), []any{float64(10), float64(20000), testStockOpening}; !reflect.DeepEqual(got, want) {
		t.Errorf("opening fields %v, want %v", got, want)
	}
	inv := testKind(t, resp, "inventory")
	testStatus(t, inv, 5, api.StatusReady, "")
	if got, want := testRow(t, inv, 5).Detail, "On hand 12 and value 240.00, less the period's 2 and 40.00: opening stock 10 at 200.00."; got != want {
		t.Errorf("inventory row 5: detail %q, want %q", got, want)
	}
	k := testKind(t, resp, api.KindInventoryHistory)
	testStatus(t, k, 6, api.StatusSkipped, reasonBeforeStart)
	testStatus(t, k, 7, api.StatusReady, "")
	testStatus(t, k, 8, api.StatusReady, "")
	if n := len(testAdjustments(t, resp)); n != 2 {
		t.Errorf("%d adjustments, want 2", n)
	}
	if testHasNote(resp, fmt.Sprintf(noteCostingLockF, "FIFO")) != 1 {
		t.Errorf("notes %q, want the costing lock note", resp.Notes)
	}
	w, _ := testWriteOf(t, resp, "products", 2)
	if got, want := opening[w.ID], (openingStockOf{hundredths: 1000, value: 20000}); got != want {
		t.Errorf("historyStock.opening[%s] = %+v, want %+v", w.ID, got, want)
	}
}

func TestOpeningStock_ItemNotInSummary(t *testing.T) {
	stock := testStockFile(t,
		[9]string{testBolt, "01/10/2026", "Check", "1", "", "5", "50.00", "5", "50.00"}, // row 6
		[9]string{testBolt, "05/01/2026", "Check", "", "", "-5", "-50.00", "0", "0.00"}, // row 7
	)
	journal := testJournal(t, testBlocks(
		testStockBlock("1", "01/10/2026", "Check", "1", "50.00"),
		testMoveBlock("2", "05/01/2026", "Check", "QBO case Checking", "QBO case Stock asset", "50.00"),
	)...)
	products := testProductsFile(t, testInventoryItem(testBolt), testInventoryItem(testNut))
	summary := testSummaryFile(t, [3]string{testNut, "1", "10.00"})
	resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary)
	if got, want := testOpeningFields(t, resp, 2), []any{float64(5), float64(5000), testStockOpening}; !reflect.DeepEqual(got, want) {
		t.Errorf("opening fields %v, want %v", got, want)
	}
	p := testKind(t, resp, "products")
	testStatus(t, p, 2, api.StatusReady, "")
	if got, want := testRow(t, p, 2).Detail, "On hand 0 and value 0.00, less the period's -5 and -50.00: opening stock 5 at 50.00."; got != want {
		t.Errorf("products row 2: detail %q, want %q", got, want)
	}
	// An item with no stock rows: the Summary.
	if got, want := testOpeningFields(t, resp, 3), []any{float64(1), float64(1000), testStockOpening}; !reflect.DeepEqual(got, want) {
		t.Errorf("%s: opening fields %v, want %v", testNut, got, want)
	}
}

func TestOpeningStock_Refused(t *testing.T) {
	stock := testStockFile(t, [9]string{testBolt, "04/01/2026", "Check", "1", "", "5", "100.00", "", ""})
	journal := testJournal(t, testStockBlock("1", "04/01/2026", "Check", "1", "100.00")...)
	products := testProductsFile(t, testInventoryItem(testBolt))
	summary := testSummaryFile(t, [3]string{testBolt, "2", "40.00"})
	values := testOpeningValues(t)
	resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary)
	if got := testOpeningFields(t, resp, 2); got != nil {
		t.Errorf("opening fields %v, want none", got)
	}
	p := testKind(t, resp, "products")
	testStatus(t, p, 2, api.StatusReady, "")
	if got := testRow(t, p, 2).Detail; got != detailBelowZero {
		t.Errorf("products row 2: detail %q, want %q", got, detailBelowZero)
	}
	if *values != 0 {
		t.Errorf("openingValues add up to %d, want 0", *values)
	}
}

func TestOpeningStock_Refusals(t *testing.T) {
	for _, c := range []struct {
		name                  string
		quantity, value       string
		periodQty, periodCost string
		noAsset               bool
		want                  string
	}{
		{"decimals", "1.234", "10.00", "1", "5.00", false, detailDecimals},
		{"value below zero", "5", "10.00", "1", "50.00", false, detailValueNegative},
		{"quantity over", "1000010", "100.00", "5", "5.00", false, detailQuantityOver},
		{"value over", "10", "90,071,992,547,500.00", "1", "5.00", false, detailValueOver},
		{"no asset account", "5", "50.00", "1", "5.00", true, detailNoAsset},
		{"value only", "5", "125.00", "5", "100.00", false, detailOpeningValueOnly},
	} {
		t.Run(c.name, func(t *testing.T) {
			stock := testStockFile(t, [9]string{testBolt, "04/01/2026", "Check", "1", "", c.periodQty, c.periodCost, "", ""})
			journal := testJournal(t, testStockBlock("1", "04/01/2026", "Check", "1", c.periodCost)...)
			item := testInventoryItem(testBolt)
			snap := testOpeningStockSnapshot()
			if c.noAsset {
				// Two inventory asset accounts and none on the row: Books
				// has no one account to post the stock to.
				item.asset = ""
				snap.Accounts = append(snap.Accounts, api.SnapshotAccount{ID: "snapstock000002", FullName: "QBO case Stock 2", Type: "other_current_asset", DetailType: "inventory"})
			}
			summary := testSummaryFile(t, [3]string{testBolt, c.quantity, c.value})
			values := testOpeningValues(t)
			resp := testPlanStock(t, snap, journal, stock, testProductsFile(t, item), summary)
			if got := testOpeningFields(t, resp, 2); got != nil {
				t.Errorf("opening fields %v, want none", got)
			}
			p := testKind(t, resp, "products")
			testStatus(t, p, 2, api.StatusReady, "")
			if got := testRow(t, p, 2).Detail; got != c.want {
				t.Errorf("products row 2: detail %q, want %q", got, c.want)
			}
			if *values != 0 {
				t.Errorf("openingValues add up to %d, want 0", *values)
			}
		})
	}
}

func TestOpeningStock_HistoryOffIsTheCutover(t *testing.T) {
	stock, journal := testDerivedStock(t)
	products := testProductsFile(t, testInventoryItem(testBolt))
	summary := testSummaryFile(t, [3]string{testBolt, "12", "240.00"})
	resp := testPlanOn(t, testStockDay, testOpeningStockSnapshot(), journal, stock, products, summary)
	if got, want := testOpeningFields(t, resp, 2), []any{float64(12), float64(24000), testStockDay}; !reflect.DeepEqual(got, want) {
		t.Errorf("opening fields %v, want %v", got, want)
	}
}

// testUnknownText is msgStockUnknownF of a row.
func testUnknownText(row int) string {
	return fmt.Sprintf("The opening stock of this item is not known: row %d of the Inventory history file has an error. Correct the row, then import again.", row)
}

func TestOpeningStock_UnreadablePeriodRow(t *testing.T) {
	balances := testBalancesFile(t, "November 30, 2026",
		[3]string{"QBO case Stock asset", "240.00", ""}, // row 6
		[3]string{"QBO case Checking", "", "300.00"},    // row 7
	)
	products := testProductsFile(t, testInventoryItem(testBolt))
	summary := testSummaryFile(t, [3]string{testBolt, "12", "240.00"})
	_, journal := testDerivedStock(t)
	rows := func(bad [9]string) File {
		return testStockFile(t,
			[9]string{testBolt, "01/10/2026", "Check", "1", "", "10", "200.00", "10", "200.00"}, // row 6
			[9]string{testBolt, "04/01/2026", "Check", "2", "", "5", "100.00", "15", "300.00"},  // row 7
			bad, // row 8
		)
	}
	firstRun := func(name string, bad [9]string) {
		t.Run(name, func(t *testing.T) {
			resp := testPlanStock(t, testOpeningStockSnapshot(), journal, rows(bad), products, summary, balances)
			unknown := testUnknownText(8)
			testStatus(t, testKind(t, resp, "products"), 2, api.StatusError, unknown)
			k := testKind(t, resp, api.KindInventoryHistory)
			if got := testRow(t, k, 8); got.Status != api.StatusError || got.Reason == unknown {
				t.Errorf("row 8: %+v, want an Error of its own", got)
			}
			testStatus(t, k, 7, api.StatusError, unknown)
			testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, testBolt+": "+unknown)
			testNoOpeningEntry(t, resp)
			if n := len(testWrites(resp, "products")); n != 0 {
				t.Errorf("%d products writes, want 0", n)
			}
			if n := len(testAdjustments(t, resp)); n != 0 {
				t.Errorf("%d adjustments, want 0", n)
			}
		})
	}
	firstRun("Qty abc", [9]string{testBolt, "06/01/2026", "Check", "", "", "abc", "-60.00", "12", "240.00"})
	firstRun("date xx", [9]string{testBolt, "xx", "Check", "", "", "-3", "-60.00", "12", "240.00"})

	// The second run, with the row corrected: Books holds nothing of the
	// first run.
	stock, _ := testDerivedStock(t)
	resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary, balances)
	if got, want := testOpeningFields(t, resp, 2), []any{float64(10), float64(20000), testStockOpening}; !reflect.DeepEqual(got, want) {
		t.Errorf("second run: opening fields %v, want %v", got, want)
	}
	// Stock asset: 240.00 less the period's 40.00 less the item's 200.00 is
	// 0; Checking: 300.00 credit less the period's 40.00 credit.
	if got, want := testOpeningNetsOn(t, resp, testStockOpening), map[string]int64{"snapbank0000001": -26000, testOBE: 26000}; !reflect.DeepEqual(got, want) {
		t.Errorf("second run: opening lines %v, want %v", got, want)
	}
}

// An Online item whose only bad row is before the history start gets its
// opening stock: the period sums are known.
func TestOpeningStock_BadRowBeforeTheStart(t *testing.T) {
	stock := testStockFile(t,
		[9]string{testBolt, "01/10/2026", "Check", "1", "", "abc", "200.00", "", ""}, // row 6
		[9]string{testBolt, "04/01/2026", "Check", "2", "", "5", "100.00", "", ""},   // row 7
	)
	journal := testJournal(t, testBlocks(
		testStockBlock("1", "01/10/2026", "Check", "1", "200.00"),
		testStockBlock("2", "04/01/2026", "Check", "2", "100.00"),
	)...)
	products := testProductsFile(t, testInventoryItem(testBolt))
	summary := testSummaryFile(t, [3]string{testBolt, "15", "300.00"})
	resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary)
	testStatus(t, testKind(t, resp, api.KindInventoryHistory), 6, api.StatusError, msgStockQuantity)
	if got, want := testOpeningFields(t, resp, 2), []any{float64(10), float64(20000), testStockOpening}; !reflect.DeepEqual(got, want) {
		t.Errorf("opening fields %v, want %v", got, want)
	}
}

// An item whose Inventory value row has an Error of its own has no Summary.
func TestOpeningStock_SummaryRowError(t *testing.T) {
	stock, journal := testDerivedStock(t)
	products := testProductsFile(t, testInventoryItem(testBolt))
	summary := testSummaryFile(t, [3]string{testBolt, "abc", "240.00"})
	balances := testBalancesFile(t, "November 30, 2026", [3]string{"QBO case Checking", "", "300.00"})
	resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary, balances)
	want := "Row 5 of the Inventory value file has an error."
	testStatus(t, testKind(t, resp, "products"), 2, api.StatusError, want)
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, testBolt+": "+want)
}

// A Desktop item with an Asset Value that is not an amount on or before the
// Starting date has no known opening: the change goes into the next row.
func TestOpeningStock_DesktopAssetValueBeforeTheStart(t *testing.T) {
	stock := testDesktopStockFile(t, testDesktopItemRows{"Widget", [][7]string{
		{"Bill", "02/01/2026", "Vend A", "7", "10", "10", "abc"},   // row 4
		{"Bill", "02/02/2026", "Vend A", "8", "0", "10", "100.00"}, // row 5
	}})
	summary := testFile(t, api.KindInventory, "case-desktop-summary.csv", testCSV(t,
		[]string{"", "On Hand", "U/M", "Avg Cost", "Asset Value", "% of Tot Asset", "Sales Price", "Retail Value", "% of Tot Retail"},
		[]string{"Inventory", "", "", "", "", "", "", "", ""},
		[]string{"Widget", "10", "ea", "10.00", "100.00", "100%", "", "", ""},
		[]string{"Total Inventory", "10", "ea", "", "100.00", "100%", "", "", ""},
		[]string{"TOTAL", "10", "ea", "", "100.00", "100%", "", "", ""},
	), nil)
	var opening map[string]openingStockOf
	var problem string
	testProbe(t, func(r *run) { opening, problem = r.stock.opening, r.balancesProblem })
	testPlanStock(t, testDesktopStockSnapshot(), testDesktopBill(t), stock, summary)
	if _, has := opening[testDesktopWidget]; has {
		t.Errorf("opening of Widget %+v, want none", opening[testDesktopWidget])
	}
	if want := "Widget: " + testUnknownText(4); problem != want {
		t.Errorf("balancesProblem %q, want %q", problem, want)
	}
}

// A product in Books with no products row, whose Inventory value row has an
// Error of its own, has no Summary: its opening is not known (rule 4), and no
// opening is kept for it.
func TestOpeningStock_BooksItemSummaryRowError(t *testing.T) {
	const bolt = "snapbolt0000001"
	snap := testOpeningStockSnapshot()
	snap.Products = append(snap.Products, api.SnapshotProduct{ID: bolt, Name: testBolt, Type: "inventory"})
	stock, journal := testDerivedStock(t)
	summary := testSummaryFile(t, [3]string{testBolt, "abc", "240.00"})
	balances := testBalancesFile(t, "November 30, 2026", [3]string{"QBO case Checking", "", "300.00"})
	var opening map[string]openingStockOf
	testProbe(t, func(r *run) { opening = r.stock.opening })
	resp := testPlanStock(t, snap, journal, stock, summary, balances)
	testStatus(t, testKind(t, resp, "inventory"), 5, api.StatusError, msgInvQuantity)
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, testBolt+": Row 5 of the Inventory value file has an error.")
	testNoOpeningEntry(t, resp)
	if got, has := opening[bolt]; has {
		t.Errorf("historyStock.opening[%s] = %+v, want none", bolt, got)
	}
}

// A Summary quantity of more than 2 decimals refuses the opening fields, but
// the derived opening, the quantity rounded to hundredths, is kept, and its
// derivation is on the Inventory value row.
func TestOpeningStock_DecimalsKeepTheOpening(t *testing.T) {
	stock := testStockFile(t, [9]string{testBolt, "04/01/2026", "Check", "1", "", "1", "5.00", "", ""})
	journal := testJournal(t, testStockBlock("1", "04/01/2026", "Check", "1", "5.00")...)
	products := testProductsFile(t, testInventoryItem(testBolt))
	summary := testSummaryFile(t, [3]string{testBolt, "1.234", "10.00"})
	var opening map[string]openingStockOf
	testProbe(t, func(r *run) { opening = r.stock.opening })
	resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary)
	if got := testOpeningFields(t, resp, 2); got != nil {
		t.Errorf("opening fields %v, want none", got)
	}
	if got := testRow(t, testKind(t, resp, "products"), 2).Detail; got != detailDecimals {
		t.Errorf("products row 2: detail %q, want %q", got, detailDecimals)
	}
	inv := testKind(t, resp, "inventory")
	if got, want := testRow(t, inv, 5).Detail, "On hand 1.23 and value 10.00, less the period's 1 and 5.00: opening stock 0.23 at 5.00."; got != want {
		t.Errorf("inventory row 5: detail %q, want %q", got, want)
	}
	w, _ := testWriteOf(t, resp, "products", 2)
	if got, want := opening[w.ID], (openingStockOf{hundredths: 23, value: 500}); got != want {
		t.Errorf("historyStock.opening[%s] = %+v, want %+v", w.ID, got, want)
	}
}

// A new Desktop item with an Asset Value that is not an amount before the
// Starting date: its products row is the Error, and it is not created.
func TestOpeningStock_DesktopNewItemAssetValue(t *testing.T) {
	lists := testListsFile("case-items.iif", []byte("!INVITEM\tNAME\tINVITEMTYPE\tACCNT\tASSETACCNT\tCOGSACCNT\n"+
		"INVITEM\tGizmo\tINVENTORY\tQBO case Sales\tQBO case Stock asset\tQBO case COGS\n"))
	stock := testDesktopStockFile(t, testDesktopItemRows{"Gizmo", [][7]string{
		{"Bill", "02/01/2026", "Vend A", "7", "10", "10", "abc"},   // row 4
		{"Bill", "02/02/2026", "Vend A", "8", "0", "10", "100.00"}, // row 5
	}})
	summary := testFile(t, api.KindInventory, "case-desktop-summary.csv", testCSV(t,
		[]string{"", "On Hand", "U/M", "Avg Cost", "Asset Value", "% of Tot Asset", "Sales Price", "Retail Value", "% of Tot Retail"},
		[]string{"Inventory", "", "", "", "", "", "", "", ""},
		[]string{"Gizmo", "10", "ea", "10.00", "100.00", "100%", "", "", ""},
		[]string{"Total Inventory", "10", "ea", "", "100.00", "100%", "", "", ""},
		[]string{"TOTAL", "10", "ea", "", "100.00", "100%", "", "", ""},
	), nil)
	resp := testPlanStock(t, testDesktopStockSnapshot(), testDesktopBill(t), lists, stock, summary)
	testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusError, testUnknownText(4))
	if n := len(testWrites(resp, api.KindProducts)); n != 0 {
		t.Errorf("%d products writes, want 0", n)
	}
}

// The rows whose numbers are not in the period sums as they should be carry
// a flag where their problem is added; other problems do not.
func TestReadHistoryStock_UnknownFlags(t *testing.T) {
	var rows []*stockRow
	testProbe(t, func(r *run) { rows = r.stock.rows })
	testPlanHistory(t, testStockSnapshot(), testJournal(t), testStockFile(t,
		[9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "x", "10.00", "", ""},       // row 6
		[9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "1.555", "10.00", "", ""},   // row 7
		[9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "2000000", "10.00", "", ""}, // row 8
		[9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "1", "abc", "", ""},         // row 9
		[9]string{"QBO case Widget", "", "Check", "10", "", "1", "10.00", "", ""},                 // row 10
		[9]string{"QBO case Widget", "13/45/2026", "Check", "10", "", "1", "10.00", "", ""},       // row 11
		[9]string{"QBO case Nothing", "02/01/2026", "Check", "10", "", "1", "10.00", "", ""},      // row 12
		[9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "2", "-10.00", "", ""},      // row 13
	))
	want := []bool{true, true, true, true, true, true, false, false}
	if len(rows) != len(want) {
		t.Fatalf("%d rows, want %d", len(rows), len(want))
	}
	for i, st := range rows {
		if st.unread != want[i] || st.valueUnread {
			t.Errorf("row %d: unread %v, valueUnread %v; want %v, false", st.row.Number, st.unread, st.valueUnread, want[i])
		}
	}
	s, items := testDesktopStockRows(t, testDesktopStockFile(t,
		testDesktopItemRows{"Gamma", [][7]string{
			{"Bill", "02/01/2026", "Vend A", "1", "2", "2", "20.00"},
			{"Bill", "02/02/2026", "Vend A", "2", "1", "3", "abc"},
		}},
		testDesktopItemRows{"Beta", [][7]string{
			{"Bill", "02/01/2026", "Vend A", "1", "5", "12", "60.00"},
		}},
	))
	desktopRowValues(s, items["Gamma"])
	desktopRowValues(s, items["Beta"])
	if g := items["Gamma"]; g[0].valueUnread || g[0].unread || !g[1].valueUnread || g[1].unread {
		t.Errorf("Gamma: %+v %+v; want only row 2 with valueUnread", *g[0], *g[1])
	}
	if b := items["Beta"][0]; !b.unread || b.valueUnread {
		t.Errorf("Beta: unread %v, valueUnread %v; want true, false", b.unread, b.valueUnread)
	}
}

func TestOpeningStock_OpeningEntryIsLess(t *testing.T) {
	stock := testStockFile(t,
		[9]string{testBolt, "01/10/2026", "Check", "1", "", "3", "150.00", "", ""}, // row 6
		[9]string{testNut, "01/10/2026", "Check", "1", "", "1", "50.00", "", ""},   // row 7
	)
	journal := testJournal(t, testStockBlock("1", "01/10/2026", "Check", "1", "200.00")...)
	products := testProductsFile(t, testInventoryItem(testBolt), testInventoryItem(testNut))
	summary := testSummaryFile(t, [3]string{testBolt, "3", "150.00"}, [3]string{testNut, "1", "50.00"})
	balances := testBalancesFile(t, "November 30, 2026",
		[3]string{"QBO case Stock asset", "500.00", ""}, // row 6
		[3]string{"QBO case Checking", "", "500.00"},    // row 7
	)
	resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary, balances)
	want := map[string]int64{testStockAsset: 30000, "snapbank0000001": -50000, testOBE: 20000}
	if got := testOpeningNetsOn(t, resp, testStockOpening); !reflect.DeepEqual(got, want) {
		t.Errorf("opening lines %v, want %v", got, want)
	}
	if note := fmt.Sprintf(noteInventoryDiffF, "QBO case Stock asset", "500.00", "200.00", "300.00"); testHasNote(resp, note) != 1 {
		t.Errorf("notes %q, want %q", resp.Notes, note)
	}
}
