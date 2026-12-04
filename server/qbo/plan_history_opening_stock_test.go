package qbo

import (
	"fmt"
	"reflect"
	"strings"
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

// testNoOpeningFields fails when a products create has opening fields.
func testNoOpeningFields(t *testing.T, resp api.PlanResponse) {
	t.Helper()
	for _, w := range testWrites(resp, api.KindProducts) {
		b := testBody(t, w)
		for _, key := range []string{"opening_quantity", "opening_value", "opening_date"} {
			if _, has := b[key]; has {
				t.Errorf("%s: the product has %s", w.Name, key)
			}
		}
	}
}

// testInventoryHistoryNotes is the number of notes that name the Inventory
// Valuation Detail report as missing in the words before rule 8.
func testInventoryHistoryNotes(resp api.PlanResponse) int {
	n := 0
	for _, note := range resp.Notes {
		if strings.Contains(note, "add the Inventory Valuation Detail report") {
			n++
		}
	}
	return n
}

// testDesktopSummaryCase is the case lists file and Inventory Valuation
// Summary of a Desktop cutover.
func testDesktopSummaryCase(t *testing.T) []File {
	t.Helper()
	return []File{
		testListsFile(testCutoverLists, fileBytes(t, testDesktopCasesDir, testCutoverLists)),
		testCutoverFile(t, api.KindInventory, testCutoverInventory),
	}
}

func TestOpeningStock_NoDetailFile(t *testing.T) {
	_, journal := testDerivedStock(t)
	products := testProductsFile(t, testInventoryItem(testBolt))
	summary := testSummaryFile(t, [3]string{testBolt, "12", "240.00"})
	resp := testPlanStock(t, testOpeningStockSnapshot(), journal, products, summary)
	if got, want := testOpeningFields(t, resp, 2), []any{float64(12), float64(24000), testStockOpening}; !reflect.DeepEqual(got, want) {
		t.Errorf("opening fields %v, want %v", got, want)
	}
	noDetail := "No Inventory Valuation Detail: the stock of 2026-11-30 comes in at the history start, and the stock changes of the period are not brought."
	if testHasNote(resp, noDetail) != 1 {
		t.Errorf("notes %q, want %q once", resp.Notes, noDetail)
	}
	if n := testInventoryHistoryNotes(resp); n != 0 {
		t.Errorf("notes %q: %d of the missing Inventory history, want 0", resp.Notes, n)
	}

	t.Run("Desktop", func(t *testing.T) {
		journal := testDesktopJournal(t, [][9]string{
			{"301", "Check", "04/01/2026", "9", "", "", "1010 · Operating Cash", "", "10.00"},
			{"", "", "", "", "", "", "2000 · Accounts Payable", "10.00", ""},
		})
		resp := testPlanStock(t, api.Snapshot{}, append(testDesktopSummaryCase(t), journal)...)
		for _, c := range []struct {
			line            int
			quantity, value float64
		}{{testCutLinePoly, 10, 12500}, {testCutLinePadsLarge, 3, 600}, {testCutLineMatsLarge, 5, 2000}} {
			if q, v, d := testOpening(t, resp, c.line); q != c.quantity || v != c.value || d != testStockOpening {
				t.Errorf("line %d: opening %v at %v on %v; want %v at %v on %s", c.line, q, v, d, c.quantity, c.value, testStockOpening)
			}
		}
		noDay := "The Inventory Valuation Summary of QuickBooks Desktop names no day: the import takes it as of 2026-11-30."
		for _, note := range []string{noDetail, noDay} {
			if testHasNote(resp, note) != 1 {
				t.Errorf("notes %q, want %q once", resp.Notes, note)
			}
		}

		// With a Desktop Detail the Summary is as of the day of the Detail.
		resp = testPlanStock(t, api.Snapshot{}, append(testDesktopSummaryCase(t), journal, testDesktopStockFile(t))...)
		for _, note := range []string{noDetail, noDay} {
			if testHasNote(resp, note) != 0 {
				t.Errorf("with the Detail, notes %q, want no %q", resp.Notes, note)
			}
		}
	})
}

func TestOpeningStock_NoSummaryFile(t *testing.T) {
	const fromDetail = "No Inventory Valuation Summary: opening stock is worked out from the Inventory Valuation Detail."
	products := testProductsFile(t, testInventoryItem(testBolt))
	opening := []any{float64(10), float64(20000), testStockOpening}
	periodBlock := testStockBlock("2", "04/01/2026", "Check", "2", "100.00")
	period := [9]string{testBolt, "04/01/2026", "Check", "2", "", "5", "100.00", "15", "300.00"}
	journal := testJournal(t, periodBlock...)

	t.Run("the after-cells of the first row of the period", func(t *testing.T) {
		resp := testPlanStock(t, testOpeningStockSnapshot(), journal, testStockFile(t, period), products)
		if got := testOpeningFields(t, resp, 2); !reflect.DeepEqual(got, opening) {
			t.Errorf("opening fields %v, want %v", got, opening)
		}
		testStatus(t, testKind(t, resp, api.KindInventoryHistory), 6, api.StatusReady, "")
		testNoErrorRows(t, resp)
		if testHasNote(resp, fromDetail) != 1 {
			t.Errorf("notes %q, want %q once", resp.Notes, fromDetail)
		}
	})

	t.Run("a row before the start above it", func(t *testing.T) {
		stock := testStockFile(t,
			[9]string{testBolt, "01/10/2026", "Check", "1", "", "3", "60.00", "3", "60.00"}, // row 6
			period, // row 7
		)
		journal := testJournal(t, testBlocks(testStockBlock("1", "01/10/2026", "Check", "1", "60.00"), periodBlock)...)
		resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products)
		if got := testOpeningFields(t, resp, 2); !reflect.DeepEqual(got, opening) {
			t.Errorf("opening fields %v, want %v", got, opening)
		}
		testStatus(t, testKind(t, resp, api.KindInventoryHistory), 7, api.StatusReady, "")
	})

	before := func(quantity string) File {
		return testStockFile(t,
			[9]string{testBolt, "01/10/2026", "Check", "1", "", quantity, "200.00", "", ""}, // row 6
			[9]string{testBolt, "04/01/2026", "Check", "2", "", "5", "100.00", "", ""},      // row 7
		)
	}
	twoBlocks := testJournal(t, testBlocks(testStockBlock("1", "01/10/2026", "Check", "1", "200.00"), periodBlock)...)

	t.Run("no after-cells: the rows before the start", func(t *testing.T) {
		resp := testPlanStock(t, testOpeningStockSnapshot(), twoBlocks, before("10"), products)
		if got := testOpeningFields(t, resp, 2); !reflect.DeepEqual(got, opening) {
			t.Errorf("opening fields %v, want %v", got, opening)
		}
		testStatus(t, testKind(t, resp, api.KindInventoryHistory), 7, api.StatusReady, "")
	})

	t.Run("no after-cells and a row before the start that is not read", func(t *testing.T) {
		resp := testPlanStock(t, testOpeningStockSnapshot(), twoBlocks, before("abc"), products)
		testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusError, testUnknownText(6))
		if n := len(testWrites(resp, api.KindProducts)); n != 0 {
			t.Errorf("%d products writes, want 0", n)
		}
	})

	t.Run("no row in the period", func(t *testing.T) {
		stock := testStockFile(t, [9]string{testBolt, "01/10/2026", "Check", "1", "", "4", "80.00", "4", "80.00"})
		journal := testJournal(t, testStockBlock("1", "01/10/2026", "Check", "1", "80.00")...)
		resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products)
		if got, want := testOpeningFields(t, resp, 2), []any{float64(4), float64(8000), testStockOpening}; !reflect.DeepEqual(got, want) {
			t.Errorf("opening fields %v, want %v", got, want)
		}
		if testHasNote(resp, fromDetail) != 1 {
			t.Errorf("notes %q, want %q once", resp.Notes, fromDetail)
		}
	})

	t.Run("Desktop", func(t *testing.T) {
		stock := testDesktopStockFile(t, testDesktopItemRows{"Widget", [][7]string{
			{"Bill", "02/01/2026", "Vend A", "7", "10", "10", "200.00"},
			{"Bill", "04/01/2026", "Vend A", "8", "5", "15", "300.00"},
		}})
		var got map[string]openingStockOf
		testProbe(t, func(r *run) { got = r.stock.opening })
		testPlanStock(t, testDesktopStockSnapshot(), testDesktopBill(t), stock)
		if want := (openingStockOf{hundredths: 1000, value: 20000}); got[testDesktopWidget] != want {
			t.Errorf("opening of Widget %+v, want %+v", got[testDesktopWidget], want)
		}
	})

	t.Run("an opening entry in Books", func(t *testing.T) {
		snap := testOpeningStockSnapshot()
		testOwnOpeningEntry(&snap)
		resp := testPlanStock(t, snap, journal, testStockFile(t, period), products)
		testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusError, msgNewItemAfterOpening)
		testStatus(t, testKind(t, resp, api.KindInventoryHistory), 6, api.StatusError, msgNewItemAfterOpening)
		if n := len(testWrites(resp, api.KindProducts)); n != 0 {
			t.Errorf("%d products writes, want 0", n)
		}
		if testHasNote(resp, fromDetail) != 1 {
			t.Errorf("notes %q, want %q once", resp.Notes, fromDetail)
		}
	})

	t.Run("the books closed", func(t *testing.T) {
		snap := testOpeningStockSnapshot()
		snap.CloseDate = testStockOpening
		resp := testPlanStock(t, snap, journal, testStockFile(t, period), products)
		testNoOpeningFields(t, resp)
		p := testKind(t, resp, api.KindProducts)
		testStatus(t, p, 2, api.StatusReady, "")
		if got, want := testRow(t, p, 2).Detail, "No opening stock: the books are closed through 2026-02-28."; got != want {
			t.Errorf("products row 2: detail %q, want %q", got, want)
		}
		testStatus(t, testKind(t, resp, api.KindInventoryHistory), 6, api.StatusError, testStockOpeningText("10 at 200.00"))
		if testHasNote(resp, fromDetail) != 1 {
			t.Errorf("notes %q, want %q once", resp.Notes, fromDetail)
		}
	})

	t.Run("neither inventory file", func(t *testing.T) {
		resp := testPlanStock(t, testOpeningStockSnapshot(), journal, products)
		if got := testOpeningFields(t, resp, 2); got != nil {
			t.Errorf("opening fields %v, want none", got)
		}
		for _, note := range resp.Notes {
			if strings.Contains(note, "Inventory") {
				t.Errorf("note %q", note)
			}
		}
	})
}

func TestOpeningStock_CloseDate(t *testing.T) {
	stock, journal := testDerivedStock(t)
	products := testProductsFile(t, testInventoryItem(testBolt))
	summary := testSummaryFile(t, [3]string{testBolt, "12", "240.00"})
	snap := testOpeningStockSnapshot()
	snap.CloseDate = testStockOpening
	var opening map[string]openingStockOf
	testProbe(t, func(r *run) { opening = r.stock.opening })
	resp := testPlanStock(t, snap, journal, stock, products, summary)
	testEveryRow(t, testKind(t, resp, api.KindInventory), api.StatusError, "The books are closed through 2026-02-28.")
	testNoOpeningFields(t, resp)
	p := testKind(t, resp, api.KindProducts)
	testStatus(t, p, 2, api.StatusReady, "")
	if got, want := testRow(t, p, 2).Detail, "No opening stock: the books are closed through 2026-02-28."; got != want {
		t.Errorf("products row 2: detail %q, want %q", got, want)
	}
	// The opening is still derived (Task 20 reads it).
	w, _ := testWriteOf(t, resp, api.KindProducts, 2)
	if got, want := opening[w.ID], (openingStockOf{hundredths: 1000, value: 20000}); got != want {
		t.Errorf("historyStock.opening[%s] = %+v, want %+v", w.ID, got, want)
	}

	snap.CloseDate = "2026-02-27"
	resp = testPlanStock(t, snap, journal, stock, products, summary)
	if got, want := testOpeningFields(t, resp, 2), []any{float64(10), float64(20000), testStockOpening}; !reflect.DeepEqual(got, want) {
		t.Errorf("closed through 2026-02-27: opening fields %v, want %v", got, want)
	}

	other := testFile(t, api.KindInventory, "case-inventory.csv", testCSV(t,
		[]string{"QBO case Pool Company", "", "", "", ""},
		[]string{"Inventory Valuation Summary", "", "", "", ""},
		[]string{"As of Nov 29, 2026", "", "", "", ""},
		[]string{"", "SKU", "Qty", "Asset Value", "Calc. Avg"},
		[]string{testBolt, "", "12", "240.00", ""},
	), nil)
	resp = testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, other)
	testEveryRow(t, testKind(t, resp, api.KindInventory), api.StatusError, "The file is as of 2026-11-29; the starting date is 2026-11-30.")
	testNoOpeningFields(t, resp)
	if got, want := testRow(t, testKind(t, resp, api.KindProducts), 2).Detail, "No opening stock: the inventory file has errors."; got != want {
		t.Errorf("another day: products row 2: detail %q, want %q", got, want)
	}
}

// testOwnOpeningEntry is the import's own posted opening balance entry of the
// history start in Books.
func testOwnOpeningEntry(snap *api.Snapshot) {
	snap.OpeningBalanceID = "snapopening0001"
	snap.OpeningBalanceMemo = memoOpening
	snap.OpeningBalanceDate = testStockOpening
	snap.OpeningBalanceStatus = "posted"
}

func TestOpeningStock_BooksHasOpeningEntry(t *testing.T) {
	const nut = "snapnut00000001"
	snap := testOpeningStockSnapshot()
	testOwnOpeningEntry(&snap)
	snap.Products = append(snap.Products, api.SnapshotProduct{ID: nut, Name: testNut, Type: "inventory"})
	// The Summary of Bolt is its period: its derived opening is 0 and 0.
	stock := testStockFile(t,
		[9]string{testBolt, "04/01/2026", "Check", "2", "", "5", "100.00", "5", "100.00"}, // row 6
		[9]string{testBolt, "06/01/2026", "Check", "", "", "-3", "-60.00", "2", "40.00"},  // row 7
	)
	journal := testJournal(t, testBlocks(
		testStockBlock("2", "04/01/2026", "Check", "2", "100.00"),
		testMoveBlock("3", "06/01/2026", "Check", "QBO case Checking", "QBO case Stock asset", "60.00"),
	)...)
	products := testProductsFile(t, testInventoryItem(testBolt))
	summary := testSummaryFile(t, [3]string{testBolt, "2", "40.00"}, [3]string{testNut, "1", "10.00"})
	resp := testPlanStock(t, snap, journal, stock, products, summary)
	testNoOpeningFields(t, resp)
	inv := testKind(t, resp, api.KindInventory)
	testStatus(t, inv, 5, api.StatusError, msgOpeningStockRefused)
	testStatus(t, inv, 6, api.StatusSkipped, reasonExists)
	p := testKind(t, resp, api.KindProducts)
	testStatus(t, p, 2, api.StatusReady, "")
	if got := testRow(t, p, 2).Detail; got != msgOpeningStockRefused {
		t.Errorf("products row 2: detail %q, want %q", got, msgOpeningStockRefused)
	}
}

func TestOpeningStock_NewItemAfterOpeningEntry(t *testing.T) {
	const bolt = "snapbolt0000001"
	// Bolt (A) opens at 3 / 150.00; Nut (X) at 1 / 50.00: its Summary 2 /
	// 70.00 less the period's 1 / 20.00.
	stock := testStockFile(t,
		[9]string{testNut, "01/10/2026", "Check", "1", "", "1", "50.00", "1", "50.00"}, // row 6
		[9]string{testNut, "04/01/2026", "Check", "2", "", "1", "20.00", "2", "70.00"}, // row 7
	)
	journal := testJournal(t, testBlocks(
		testStockBlock("1", "01/10/2026", "Check", "1", "50.00"),
		testStockBlock("2", "04/01/2026", "Check", "2", "20.00"),
	)...)
	summary := testSummaryFile(t, [3]string{testBolt, "3", "150.00"}, [3]string{testNut, "2", "70.00"})
	balances := testBalancesFile(t, "November 30, 2026",
		[3]string{"QBO case Stock asset", "320.00", ""}, // row 6
		[3]string{"QBO case Checking", "", "320.00"},    // row 7
	)
	nut := testInventoryItem(testNut)

	// Run 1: Nut has no income account.
	noIncome := nut
	noIncome.income = ""
	resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, testProductsFile(t, testInventoryItem(testBolt), noIncome), summary, balances)
	if got, want := testOpeningFields(t, resp, 2), []any{float64(3), float64(15000), testStockOpening}; !reflect.DeepEqual(got, want) {
		t.Errorf("run 1: Bolt opening fields %v, want %v", got, want)
	}
	testStatus(t, testKind(t, resp, api.KindProducts), 3, api.StatusError, msgIncomeRequired)
	// Stock asset: 320.00 less the period's 20.00 less Bolt's 150.00; Nut's
	// 50.00 stays in it.
	want := map[string]int64{testStockAsset: 15000, "snapbank0000001": -30000, testOBE: 15000}
	if got := testOpeningNetsOn(t, resp, testStockOpening); !reflect.DeepEqual(got, want) {
		t.Errorf("run 1: opening lines %v, want %v", got, want)
	}

	// Run 2: Bolt is in Books with its opening value, and the opening entry
	// of run 1 is posted; Nut is corrected.
	snap := testOpeningStockSnapshot()
	snap.Products = append(snap.Products, api.SnapshotProduct{ID: bolt, Name: testBolt, Type: "inventory", OpeningQuantity: 3, OpeningValue: 15000, AssetAccount: testStockAsset})
	testOwnOpeningEntry(&snap)
	snap.OpeningBalanceLines = testOpeningLinesOf(t, resp)
	files := []File{journal, stock, testProductsFile(t, testInventoryItem(testBolt), nut), summary, balances}
	resp = testPlanStock(t, snap, files...)
	p := testKind(t, resp, api.KindProducts)
	testStatus(t, p, 3, api.StatusError, msgNewItemAfterOpening)
	if got := testWrites(resp, api.KindProducts); len(got) != 0 {
		t.Errorf("run 2: %d products writes, want 0", len(got))
	}
	testStatus(t, testKind(t, resp, api.KindInventoryHistory), 7, api.StatusError, msgNewItemAfterOpening)
	for _, row := range testKind(t, resp, api.KindBalances).Rows {
		if row.Status == api.StatusError {
			t.Errorf("run 2: balances row %d is the Error %q", row.Row, row.Reason)
		}
	}

	// Run 3: the opening entry is voided.
	snap.OpeningBalanceID, snap.OpeningBalanceMemo, snap.OpeningBalanceDate, snap.OpeningBalanceStatus = "", "", "", ""
	snap.OpeningBalanceLines = nil
	resp = testPlanStock(t, snap, files...)
	testStatus(t, testKind(t, resp, api.KindProducts), 3, api.StatusReady, "")
	if got, want := testOpeningFields(t, resp, 3), []any{float64(1), float64(5000), testStockOpening}; !reflect.DeepEqual(got, want) {
		t.Errorf("run 3: Nut opening fields %v, want %v", got, want)
	}
	want = map[string]int64{testStockAsset: 10000, "snapbank0000001": -30000, testOBE: 20000}
	if got := testOpeningNetsOn(t, resp, testStockOpening); !reflect.DeepEqual(got, want) {
		t.Errorf("run 3: opening lines %v, want %v", got, want)
	}
}

func TestOpeningStock_NoJournal(t *testing.T) {
	products := testProductsFile(t, testInventoryItem(testBolt))
	summary := testSummaryFile(t, [3]string{testBolt, "12", "240.00"})
	resp := testPlanStock(t, testOpeningStockSnapshot(), products, summary)
	testEveryRow(t, testKind(t, resp, api.KindInventory), api.StatusError, "The Journal file is missing.")
	testNoOpeningFields(t, resp)
	if got := testRow(t, testKind(t, resp, api.KindProducts), 2).Detail; got != detailNoJournalStock {
		t.Errorf("products row 2: detail %q, want %q", got, detailNoJournalStock)
	}
}

// testPeriodStock is the stock rows of _Derived without the row before the
// history start (file rows 6 and 7), and the Journal of them.
func testPeriodStock(t *testing.T) (File, File) {
	t.Helper()
	stock := testStockFile(t,
		[9]string{testBolt, "04/01/2026", "Check", "2", "", "5", "100.00", "15", "300.00"}, // row 6
		[9]string{testBolt, "06/01/2026", "Check", "", "", "-3", "-60.00", "12", "240.00"}, // row 7
	)
	journal := testJournal(t, testBlocks(
		testStockBlock("2", "04/01/2026", "Check", "2", "100.00"),
		testMoveBlock("3", "06/01/2026", "Check", "QBO case Checking", "QBO case Stock asset", "60.00"),
	)...)
	return stock, journal
}

// testNoErrorRows fails when a kind of the plan has an Error row.
func testNoErrorRows(t *testing.T, resp api.PlanResponse) {
	t.Helper()
	for _, k := range resp.Kinds {
		for _, row := range k.Rows {
			if row.Status == api.StatusError {
				t.Errorf("%s row %d is the Error %q", k.Kind, row.Row, row.Reason)
			}
		}
	}
}

func TestOpeningStock_PeriodOnlyFile(t *testing.T) {
	stock, journal := testPeriodStock(t)
	products := testProductsFile(t, testInventoryItem(testBolt))
	summary := testSummaryFile(t, [3]string{testBolt, "12", "240.00"})
	resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary)
	if got, want := testOpeningFields(t, resp, 2), []any{float64(10), float64(20000), testStockOpening}; !reflect.DeepEqual(got, want) {
		t.Errorf("opening fields %v, want %v", got, want)
	}
	k := testKind(t, resp, api.KindInventoryHistory)
	testStatus(t, k, 6, api.StatusReady, "")
	testStatus(t, k, 7, api.StatusReady, "")
	testNoErrorRows(t, resp)
}

// testSummaryDiffers is msgSummaryDiffersF of a label and two numbers.
func testSummaryDiffers(label, summary, cell string) string {
	return fmt.Sprintf("%s is %s in the Inventory Valuation Summary, and the last row of the item in the Inventory Valuation Detail has %s. Export both reports as of the starting date.", label, summary, cell)
}

// testDesktopGizmo is a Desktop lists file with the new Inventory item Gizmo.
func testDesktopGizmo() File {
	return testListsFile("case-items.iif", []byte("!INVITEM\tNAME\tINVITEMTYPE\tACCNT\tASSETACCNT\tCOGSACCNT\n"+
		"INVITEM\tGizmo\tINVENTORY\tQBO case Sales\tQBO case Stock asset\tQBO case COGS\n"))
}

// testDesktopSummary is a Desktop Inventory Valuation Summary of Gizmo; its
// row is file row 3.
func testDesktopSummary(t *testing.T, quantity, value string) File {
	t.Helper()
	return testFile(t, api.KindInventory, "case-desktop-summary.csv", testCSV(t,
		[]string{"", "On Hand", "U/M", "Avg Cost", "Asset Value", "% of Tot Asset", "Sales Price", "Retail Value", "% of Tot Retail"},
		[]string{"Inventory", "", "", "", "", "", "", "", ""},
		[]string{"Gizmo", quantity, "ea", "", value, "100%", "", "", ""},
		[]string{"Total Inventory", quantity, "ea", "", value, "100%", "", "", ""},
		[]string{"TOTAL", quantity, "ea", "", value, "100%", "", "", ""},
	), nil)
}

func TestOpeningStock_SummaryDisagrees(t *testing.T) {
	stock, journal := testDerivedStock(t)
	products := testProductsFile(t, testInventoryItem(testBolt))
	balances := testBalancesFile(t, "November 30, 2026",
		[3]string{"QBO case Stock asset", "240.00", ""}, // row 6
		[3]string{"QBO case Checking", "", "240.00"},    // row 7
	)

	t.Run("the Summary and the last row", func(t *testing.T) {
		summary := testSummaryFile(t, [3]string{testBolt, "13", "240.00"})
		resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary, balances)
		differs := testSummaryDiffers("Qty on hand", "13", "12")
		testStatus(t, testKind(t, resp, api.KindInventory), 5, api.StatusError, differs)
		rowError := "Row 5 of the Inventory value file has an error."
		testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusError, rowError)
		k := testKind(t, resp, api.KindInventoryHistory)
		testStatus(t, k, 6, api.StatusSkipped, reasonBeforeStart)
		testStatus(t, k, 7, api.StatusError, rowError)
		testStatus(t, k, 8, api.StatusError, rowError)
		testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, testBolt+": "+differs)
		testNoOpeningEntry(t, resp)
		if n := len(testWrites(resp, api.KindProducts)); n != 0 {
			t.Errorf("%d products writes, want 0", n)
		}
		if n := len(testAdjustments(t, resp)); n != 0 {
			t.Errorf("%d adjustments, want 0", n)
		}

		// The second run, with the Summary exported again: the first run
		// wrote no product and no opening entry.
		summary = testSummaryFile(t, [3]string{testBolt, "12", "240.00"})
		resp = testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary, balances)
		if got, want := testOpeningFields(t, resp, 2), []any{float64(10), float64(20000), testStockOpening}; !reflect.DeepEqual(got, want) {
			t.Errorf("second run: opening fields %v, want %v", got, want)
		}
		k = testKind(t, resp, api.KindInventoryHistory)
		testStatus(t, k, 7, api.StatusReady, "")
		testStatus(t, k, 8, api.StatusReady, "")
		testNoErrorRows(t, resp)
	})

	t.Run("Desktop", func(t *testing.T) {
		desktop := testDesktopStockFile(t, testDesktopItemRows{"Gizmo", [][7]string{
			{"Bill", "01/10/2026", "Vend A", "1", "10", "10", "200.00"},
			{"Bill", "04/01/2026", "Vend A", "2", "5", "15", "300.00"},
			{"Sales Receipt", "06/01/2026", "Cust A", "3", "-3", "12", "240.00"},
		}})
		// The Journal transactions of the two rows of the period.
		journal := testDesktopJournal(t,
			[][9]string{
				{"301", "Bill", "04/01/2026", "2", "Vend A", "", "Payables", "", "100.00"},
				{"", "", "", "", "Vend A", "", "QBO case Stock asset", "100.00", ""},
			},
			[][9]string{
				{"302", "Sales Receipt", "06/01/2026", "3", "Cust A", "", "QBO case Checking", "60.00", ""},
				{"", "", "", "", "Cust A", "", "QBO case Stock asset", "", "60.00"},
			})
		resp := testPlanStock(t, testDesktopStockSnapshot(), testDesktopGizmo(), journal, desktop, testDesktopSummary(t, "12", "260.00"))
		testStatus(t, testKind(t, resp, api.KindInventory), 3, api.StatusError, testSummaryDiffers("Asset value", "260.00", "240.00"))
		testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusError, "Row 3 of the Inventory value file has an error.")

		resp = testPlanStock(t, testDesktopStockSnapshot(), testDesktopGizmo(), journal, desktop, testDesktopSummary(t, "12", "240.00"))
		testStatus(t, testKind(t, resp, api.KindInventory), 3, api.StatusReady, "")
		testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusReady, "")
		k := testKind(t, resp, api.KindInventoryHistory)
		testStatus(t, k, 5, api.StatusReady, "")
		testStatus(t, k, 6, api.StatusReady, "")
		testNoErrorRows(t, resp)
		if n := len(testAdjustments(t, resp)); n != 2 {
			t.Errorf("%d adjustments, want 2", n)
		}
	})

	// Rule 15 compares the numbers rounded to hundredths, as the Summary is
	// kept: the two reports agree on 12.375.
	t.Run("a quantity of 3 decimals in both", func(t *testing.T) {
		stock := testStockFile(t, [9]string{testBolt, "01/10/2026", "Check", "1", "", "12.375", "120.00", "12.375", "120.00"}) // row 6
		journal := testJournal(t, testStockBlock("1", "01/10/2026", "Check", "1", "120.00")...)
		summary := testSummaryFile(t, [3]string{testBolt, "12.375", "120.00"})
		var problem string
		testProbe(t, func(r *run) { problem = r.balancesProblem })
		resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary)
		testStatus(t, testKind(t, resp, api.KindInventory), 5, api.StatusReady, "")
		testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusReady, "")
		if problem != "" {
			t.Errorf("balancesProblem %q, want none", problem)
		}
	})

	// A product in Books, with the opening balance entry in Books: its
	// Inventory value row is Skipped, so its period rows name the difference.
	t.Run("a product in Books with the opening entry", func(t *testing.T) {
		snap := testOpeningStockSnapshot()
		testOwnOpeningEntry(&snap)
		snap.Products = append(snap.Products, api.SnapshotProduct{ID: "snapbolt0000001", Name: testBolt, Type: "inventory", OpeningValue: 20000, AssetAccount: testStockAsset})
		summary := testSummaryFile(t, [3]string{testBolt, "13", "240.00"})
		resp := testPlanStock(t, snap, journal, stock, summary)
		testStatus(t, testKind(t, resp, api.KindInventory), 5, api.StatusSkipped, reasonExists)
		k := testKind(t, resp, api.KindInventoryHistory)
		differs := testSummaryDiffers("Qty on hand", "13", "12")
		testStatus(t, k, 7, api.StatusError, differs)
		testStatus(t, k, 8, api.StatusError, differs)
	})

	t.Run("a Detail that does not agree with itself", func(t *testing.T) {
		stock := testStockFile(t,
			[9]string{testBolt, "01/10/2026", "Check", "1", "", "10", "200.00", "10", "200.00"}, // row 6
			[9]string{testBolt, "04/01/2026", "Check", "2", "", "5", "100.00", "16", "300.00"},  // row 7
			[9]string{testBolt, "06/01/2026", "Check", "", "", "-3", "-60.00", "12", "240.00"},  // row 8
		)
		summary := testSummaryFile(t, [3]string{testBolt, "12", "240.00"})
		resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary)
		k := testKind(t, resp, api.KindInventoryHistory)
		testStatus(t, k, 7, api.StatusError, "Qty on hand is 16 in this row, and the Inventory Valuation Summary less the later rows gives 15. Export the Inventory Valuation Summary as of the starting date, and the Inventory Valuation Detail with all dates.")
		testStatus(t, k, 8, api.StatusError, "Row 7 of the same item has an error.")
	})
}

// An item with stock rows and no Inventory value row has the Summary 0 and 0
// (rule 4): its last row on or before the Starting date is compared with it.
func TestOpeningStock_NoSummaryRow(t *testing.T) {
	products := testProductsFile(t, testInventoryItem(testBolt), testInventoryItem(testNut))
	summary := testSummaryFile(t, [3]string{testNut, "3", "30.00"})
	balances := testBalancesFile(t, "November 30, 2026",
		[3]string{"QBO case Stock asset", "110.00", ""}, // row 6
		[3]string{"QBO case Checking", "", "110.00"},    // row 7
	)
	stock := testStockFile(t, [9]string{testBolt, "01/10/2026", "Check", "1", "", "4", "80.00", "4", "80.00"}) // row 6
	journal := testJournal(t, testStockBlock("1", "01/10/2026", "Check", "1", "80.00")...)
	var problem string
	testProbe(t, func(r *run) { problem = r.balancesProblem })
	resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary, balances)
	differs := testSummaryDiffers("Qty on hand", "0", "4")
	testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusError, differs)
	testStatus(t, testKind(t, resp, api.KindInventoryHistory), 6, api.StatusSkipped, reasonBeforeStart)
	if want := testBolt + ": " + differs; problem != want {
		t.Errorf("balancesProblem %q, want %q", problem, want)
	}
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, testBolt+": "+differs)
	for _, w := range testWrites(resp, api.KindProducts) {
		if w.Name == testBolt {
			t.Errorf("a products write of %s", testBolt)
		}
	}

	// A period row of the item gets the same Error.
	t.Run("with a row of the period", func(t *testing.T) {
		stock := testStockFile(t,
			[9]string{testBolt, "01/10/2026", "Check", "1", "", "4", "80.00", "4", "80.00"},  // row 6
			[9]string{testBolt, "04/01/2026", "Check", "2", "", "1", "20.00", "5", "100.00"}, // row 7
		)
		journal := testJournal(t, testBlocks(
			testStockBlock("1", "01/10/2026", "Check", "1", "80.00"),
			testStockBlock("2", "04/01/2026", "Check", "2", "20.00"),
		)...)
		resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary)
		differs := testSummaryDiffers("Qty on hand", "0", "5")
		testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusError, differs)
		testStatus(t, testKind(t, resp, api.KindInventoryHistory), 7, api.StatusError, differs)
	})

	t.Run("the last row at 0 and 0", func(t *testing.T) {
		stock := testStockFile(t,
			[9]string{testBolt, "01/10/2026", "Check", "1", "", "4", "80.00", "4", "80.00"}, // row 6
			[9]string{testBolt, "02/10/2026", "Check", "", "", "-4", "-80.00", "0", "0.00"}, // row 7
		)
		journal := testJournal(t, testBlocks(
			testStockBlock("1", "01/10/2026", "Check", "1", "80.00"),
			testMoveBlock("2", "02/10/2026", "Check", "QBO case Checking", "QBO case Stock asset", "80.00"),
		)...)
		resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary)
		testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusReady, "")
		testNoErrorRows(t, resp)
	})
}

func TestOpeningStock_NoPeriodRows(t *testing.T) {
	stock := testStockFile(t, [9]string{testBolt, "01/10/2026", "Check", "1", "", "4", "80.00", "4", "80.00"}) // row 6
	journal := testJournal(t, testStockBlock("1", "01/10/2026", "Check", "1", "80.00")...)
	products := testProductsFile(t, testInventoryItem(testBolt), testInventoryItem(testNut))
	balances := testBalancesFile(t, "November 30, 2026",
		[3]string{"QBO case Stock asset", "110.00", ""}, // row 6
		[3]string{"QBO case Checking", "", "110.00"},    // row 7
	)
	summary := func(quantity string) File {
		return testSummaryFile(t, [3]string{testBolt, quantity, "80.00"}, [3]string{testNut, "3", "30.00"})
	}
	resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary("4"))
	if got, want := testOpeningFields(t, resp, 2), []any{float64(4), float64(8000), testStockOpening}; !reflect.DeepEqual(got, want) {
		t.Errorf("opening fields %v, want %v", got, want)
	}
	// An item with no stock row: the Summary.
	if got, want := testOpeningFields(t, resp, 3), []any{float64(3), float64(3000), testStockOpening}; !reflect.DeepEqual(got, want) {
		t.Errorf("%s: opening fields %v, want %v", testNut, got, want)
	}
	testNoErrorRows(t, resp)

	resp = testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary("5"), balances)
	differs := testSummaryDiffers("Qty on hand", "5", "4")
	testStatus(t, testKind(t, resp, api.KindInventory), 5, api.StatusError, differs)
	testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusError, "Row 5 of the Inventory value file has an error.")
	testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, testBolt+": "+differs)
	testStatus(t, testKind(t, resp, api.KindInventoryHistory), 6, api.StatusSkipped, reasonBeforeStart)

	// The second run, with the Summary corrected: the first run wrote no
	// product and no opening entry.
	resp = testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary("4"), balances)
	if got, want := testOpeningFields(t, resp, 2), []any{float64(4), float64(8000), testStockOpening}; !reflect.DeepEqual(got, want) {
		t.Errorf("second run: opening fields %v, want %v", got, want)
	}
	// Stock asset: 110.00 less the items' 80.00 and 30.00.
	if got, want := testOpeningNetsOn(t, resp, testStockOpening), map[string]int64{"snapbank0000001": -11000, testOBE: 11000}; !reflect.DeepEqual(got, want) {
		t.Errorf("second run: opening lines %v, want %v", got, want)
	}

	t.Run("Desktop", func(t *testing.T) {
		desktop := testDesktopStockFile(t, testDesktopItemRows{"Gizmo", [][7]string{
			{"Bill", "01/10/2026", "Vend A", "1", "4", "4", "80.00"},
		}})
		journal := testDesktopJournal(t, [][9]string{
			{"301", "Check", "04/01/2026", "9", "", "", "QBO case Checking", "", "10.00"},
			{"", "", "", "", "", "", "Payables", "10.00", ""},
		})
		resp := testPlanStock(t, testDesktopStockSnapshot(), testDesktopGizmo(), journal, desktop, testDesktopSummary(t, "4", "80.00"))
		if got, want := testOpeningFields(t, resp, 2), []any{float64(4), float64(8000), testStockOpening}; !reflect.DeepEqual(got, want) {
			t.Errorf("opening fields %v, want %v", got, want)
		}
		balances := testFile(t, api.KindBalances, "case-desktop-trial-balance.csv", testCSV(t,
			[]string{"", "Nov 30, 26"},
			[]string{"", "Debit", "Credit"},
			[]string{"QBO case Stock asset", "80.00", ""},
			[]string{"QBO case Checking", "", "80.00"},
			[]string{"TOTAL", "80.00", "80.00"},
		), nil)
		snap := testDesktopStockSnapshot()
		snap.Accounts = append(snap.Accounts, api.SnapshotAccount{ID: testOBE, FullName: "QBO case Opening Balance Equity", Type: "equity", DetailType: "opening_balance_equity"})
		resp = testPlanStock(t, snap, testDesktopGizmo(), journal, desktop, testDesktopSummary(t, "5", "80.00"), balances)
		differs := testSummaryDiffers("Qty on hand", "5", "4")
		testStatus(t, testKind(t, resp, api.KindInventory), 3, api.StatusError, differs)
		testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusError, "Row 3 of the Inventory value file has an error.")
		testStatus(t, testKind(t, resp, api.KindInventoryHistory), 4, api.StatusSkipped, reasonBeforeStart)
		testEveryRow(t, testKind(t, resp, api.KindBalances), api.StatusError, "Gizmo: "+differs)
		testNoOpeningEntry(t, resp)

		// The second run, with the Summary corrected.
		resp = testPlanStock(t, snap, testDesktopGizmo(), journal, desktop, testDesktopSummary(t, "4", "80.00"), balances)
		testNoErrorRows(t, resp)
		if got, want := testOpeningFields(t, resp, 2), []any{float64(4), float64(8000), testStockOpening}; !reflect.DeepEqual(got, want) {
			t.Errorf("second run: opening fields %v, want %v", got, want)
		}
		// Stock asset: 80.00 less the item's 80.00; Checking and Payables less
		// the Check of the period.
		want := map[string]int64{"snapbank0000001": -7000, testDesktopPayable: -1000, testOBE: 8000}
		if got := testOpeningNetsOn(t, resp, testStockOpening); !reflect.DeepEqual(got, want) {
			t.Errorf("second run: opening lines %v, want %v", got, want)
		}
	})
}

// testStockOpeningText is msgStockOpeningF of an opening.
func testStockOpeningText(opening string) string {
	return fmt.Sprintf("Books does not hold the opening stock that the reports give for this item (%s), so its stock changes are not brought.", opening)
}

func TestOpeningStock_NotHeldFailsTheRows(t *testing.T) {
	stock := testStockFile(t, [9]string{testBolt, "04/01/2026", "Check", "1", "", "5", "100.00", "", ""})
	journal := testJournal(t, testStockBlock("1", "04/01/2026", "Check", "1", "100.00")...)
	products := testProductsFile(t, testInventoryItem(testBolt))
	resp := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, testSummaryFile(t, [3]string{testBolt, "2", "40.00"}))
	testStatus(t, testKind(t, resp, api.KindInventoryHistory), 6, api.StatusError, testStockOpeningText("-3 at -60.00"))
	entryError := 0
	for _, row := range testKind(t, resp, api.KindHistory).Rows {
		if row.Status == api.StatusError && row.Reason == "Row 6 of the Inventory history file has an error." {
			entryError++
		}
	}
	if entryError != 1 {
		t.Errorf("%d Journal rows with the Error of row 6, want 1", entryError)
	}
	if n := len(testAdjustments(t, resp)); n != 0 {
		t.Errorf("%d adjustments, want 0", n)
	}

	// An opening of 0 and 0 with no fields is what Books holds.
	resp = testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, testSummaryFile(t, [3]string{testBolt, "5", "100.00"}))
	if got := testOpeningFields(t, resp, 2); got != nil {
		t.Errorf("opening 0 and 0: opening fields %v, want none", got)
	}
	testStatus(t, testKind(t, resp, api.KindInventoryHistory), 6, api.StatusReady, "")
}

// A product in Books is held when its opening quantity and its opening value
// both equal the derived opening (rule 14); the quantity is compared in
// hundredths.
func TestOpeningStock_HoldComparesQuantityAndValue(t *testing.T) {
	stock := testStockFile(t, [9]string{testBolt, "04/01/2026", "Check", "1", "", "5", "100.00", "", ""})
	journal := testJournal(t, testStockBlock("1", "04/01/2026", "Check", "1", "100.00")...)
	products := testProductsFile(t, testInventoryItem(testBolt))
	for _, c := range []struct {
		name           string
		summaryQty     string
		summaryValue   string
		quantity       float64
		value          int64
		held           bool
		derivedOpening string
	}{
		{"0 at 0.00 against 0 at 0.00", "5", "100.00", 0, 0, true, ""},
		{"0 at 0.00 against 5 at 0.00", "5", "100.00", 5, 0, false, "0 at 0.00"},
		{"3 at 100.00 against 4 at 100.00", "8", "200.00", 4, 10000, false, "3 at 100.00"},
		{"3 at 100.00 against 3 at 100.00", "8", "200.00", 3, 10000, true, ""},
		{"2.3 at 100.00 against 2.3 at 100.00", "7.3", "200.00", 2.3, 10000, true, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			snap := testOpeningStockSnapshot()
			snap.Products = append(snap.Products, api.SnapshotProduct{ID: "snapbolt0000001", Name: testBolt, Type: "inventory", OpeningQuantity: c.quantity, OpeningValue: c.value, AssetAccount: testStockAsset})
			resp := testPlanStock(t, snap, journal, stock, products, testSummaryFile(t, [3]string{testBolt, c.summaryQty, c.summaryValue}))
			k := testKind(t, resp, api.KindInventoryHistory)
			if c.held {
				testStatus(t, k, 6, api.StatusReady, "")
				return
			}
			testStatus(t, k, 6, api.StatusError, testStockOpeningText(c.derivedOpening))
		})
	}
}

// testBooksAfter is testOpeningStockSnapshot with what a plan wrote: its
// products with their opening stock, and each record of the history.
func testBooksAfter(t *testing.T, first api.PlanResponse) api.Snapshot {
	t.Helper()
	snap := testFullHistorySnapshot(t, first)
	base := testOpeningStockSnapshot()
	snap.Accounts = append(base.Accounts, snap.Accounts...)
	snap.CostingMethod = base.CostingMethod
	return snap
}

func TestOpeningStock_SecondRun(t *testing.T) {
	products := testProductsFile(t, testInventoryItem(testBolt))
	summary := testSummaryFile(t, [3]string{testBolt, "12", "240.00"})
	for _, c := range []struct {
		name  string
		files func(t *testing.T) (File, File)
		// early is the row before the history start, 0 for none.
		early, first int
	}{
		{"all dates", testDerivedStock, 6, 7},
		{"the period only", testPeriodStock, 0, 6},
	} {
		t.Run(c.name, func(t *testing.T) {
			stock, journal := c.files(t)
			// Stock asset opens at 200.00, Bolt's opening value: its line is
			// 0. Checking opens at 200.00 credit.
			balances := testBalancesFile(t, "November 30, 2026",
				[3]string{"QBO case Stock asset", "240.00", ""}, // row 6
				[3]string{"QBO case Checking", "", "240.00"},    // row 7
			)
			first := testPlanStock(t, testOpeningStockSnapshot(), journal, stock, products, summary, balances)
			if first.ReadyTotal == 0 {
				t.Fatal("the first run writes nothing")
			}
			want := map[string]int64{"snapbank0000001": -20000, testOBE: 20000}
			if got := testOpeningNetsOn(t, first, testStockOpening); !reflect.DeepEqual(got, want) {
				t.Errorf("first run: opening lines %v, want %v", got, want)
			}
			// Books after the first run, with its opening balance entry and the
			// lines of it.
			snap := testBooksAfter(t, first)
			testOwnOpeningEntry(&snap)
			if len(snap.OpeningBalanceLines) != 2 {
				t.Fatalf("the snapshot has %d opening lines, want 2", len(snap.OpeningBalanceLines))
			}
			resp := testPlanStock(t, snap, journal, stock, products, summary, balances)
			testNoReason(t, resp, msgOpeningLinesDiffer)
			testStatus(t, testKind(t, resp, api.KindBalances), 7, api.StatusSkipped, testExistsReason)
			testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusSkipped, reasonExists)
			testStatus(t, testKind(t, resp, api.KindInventory), 5, api.StatusSkipped, reasonExists)
			k := testKind(t, resp, api.KindInventoryHistory)
			if c.early != 0 {
				testStatus(t, k, c.early, api.StatusSkipped, reasonBeforeStart)
			}
			testStatus(t, k, c.first, api.StatusSkipped, reasonExists)
			testStatus(t, k, c.first+1, api.StatusSkipped, reasonExists)
			testNoErrorRows(t, resp)
			if resp.ReadyTotal != 0 || len(resp.Writes) != 0 {
				t.Errorf("ReadyTotal %d, %d write groups; want 0 and none", resp.ReadyTotal, len(resp.Writes))
			}
		})
	}
}

func TestOpeningStock_BooksOpeningDiffers(t *testing.T) {
	stock, journal := testDerivedStock(t)
	products := testProductsFile(t, testInventoryItem(testBolt))
	summary := testSummaryFile(t, [3]string{testBolt, "12", "240.00"})
	first := testPlanStock(t, testOpeningStockSnapshot(), journal, products, summary)
	if got, want := testOpeningFields(t, first, 2), []any{float64(12), float64(24000), testStockOpening}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first run: opening fields %v, want %v", got, want)
	}
	// The second run brings the Detail, on Books after the first run: no
	// adjustment brings the stock a second time.
	resp := testPlanStock(t, testBooksAfter(t, first), journal, stock, products, summary)
	testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusSkipped, reasonExists)
	k := testKind(t, resp, api.KindInventoryHistory)
	for _, row := range []int{7, 8} {
		if got := testRow(t, k, row); got.Status != api.StatusError {
			t.Errorf("second run: row %d: %+v, want an Error", row, got)
		}
	}
	if n := len(testAdjustments(t, resp)); n != 0 {
		t.Errorf("second run: %d adjustments, want 0", n)
	}

	// Books with only the product of the first run.
	snap := testOpeningStockSnapshot()
	snap.Products = testBooksAfter(t, first).Products
	if len(snap.Products) != 1 || snap.Products[0].OpeningValue != 24000 {
		t.Fatalf("Books products %+v, want Bolt at 24000", snap.Products)
	}
	resp = testPlanStock(t, snap, journal, stock, products, summary)
	testStatus(t, testKind(t, resp, api.KindProducts), 2, api.StatusSkipped, reasonExists)
	k = testKind(t, resp, api.KindInventoryHistory)
	testStatus(t, k, 7, api.StatusError, testStockOpeningText("10 at 200.00"))
	testStatus(t, k, 8, api.StatusError, testStockOpeningText("10 at 200.00"))
	if n := len(testAdjustments(t, resp)); n != 0 {
		t.Errorf("%d adjustments, want 0", n)
	}

	// The value agrees with the derived opening, the quantity (12) does not.
	snap.Products[0].OpeningValue = 20000
	resp = testPlanStock(t, snap, journal, stock, products, summary)
	testStatus(t, testKind(t, resp, api.KindInventoryHistory), 7, api.StatusError, testStockOpeningText("10 at 200.00"))

	snap.Products[0].OpeningQuantity = 10
	resp = testPlanStock(t, snap, journal, stock, products, summary)
	k = testKind(t, resp, api.KindInventoryHistory)
	testStatus(t, k, 7, api.StatusReady, "")
	testStatus(t, k, 8, api.StatusReady, "")
}
