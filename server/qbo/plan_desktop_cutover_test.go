package qbo

import (
	"fmt"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The plan of a QuickBooks Desktop cutover (spec section 6): the lists file,
// the Trial Balance, the Inventory Valuation Summary and the Open Purchase
// Orders, with Include history off.

// testDesktopDate is the day of the Trial Balance of the Desktop set and of
// the case set.
const testDesktopDate = "2026-11-30"

// The case files of a Desktop cutover (tests/fixtures/qbd-cases).
const (
	testCutoverLists     = "case-cutover-lists.iif"
	testCutoverBalances  = "case-cutover-trial-balance.csv"
	testCutoverInventory = "case-cutover-inventory.csv"
	testCutoverOrders    = "case-cutover-open-po.csv"
)

// The lines of case-cutover-lists.iif.
const (
	testCutLineChecking     = 4
	testCutLineSavings      = 6
	testCutLineOldBank      = 7
	testCutLinePayable      = 9
	testCutLineOBE          = 10
	testCutLineBob          = 14
	testCutLineHiddenVendor = 15
	testCutLinePoly         = 17
	testCutLineGloves       = 18
	testCutLinePadsLarge    = 19
	testCutLineMatsLarge    = 20
)

// testDesktopSet is the Desktop files of a cutover: the lists file, the
// accrual Trial Balance, the Inventory Valuation Summary and the Open
// Purchase Orders.
func testDesktopSet(t *testing.T) []File {
	t.Helper()
	lists := "desktop-lists.iif"
	report := func(kind, name string) File {
		return testFile(t, kind, name, fileBytes(t, testDesktopDir, name), nil)
	}
	return []File{
		testListsFile(lists, fileBytes(t, testDesktopDir, lists)),
		report(api.KindBalances, "desktop-trial-balance.csv"),
		report(api.KindInventory, "desktop-inventory-valuation.csv"),
		report(api.KindPurchaseOrders, "desktop-open-po.csv"),
	}
}

// testDesktopCase is the four case files of a Desktop cutover.
func testDesktopCase(t *testing.T) []File {
	t.Helper()
	return []File{
		testListsFile(testCutoverLists, fileBytes(t, testDesktopCasesDir, testCutoverLists)),
		testCutoverFile(t, api.KindBalances, testCutoverBalances),
		testCutoverFile(t, api.KindInventory, testCutoverInventory),
		testCutoverFile(t, api.KindPurchaseOrders, testCutoverOrders),
	}
}

// testCutoverFile is a case report, with the extra lines put before its TOTAL
// line.
func testCutoverFile(t *testing.T, kind, name string, extra ...string) File {
	t.Helper()
	data := fileBytes(t, testDesktopCasesDir, name)
	if len(extra) > 0 {
		text := string(data)
		i := strings.Index(text, `"TOTAL"`)
		if i < 0 {
			t.Fatalf("%s has no TOTAL line", name)
		}
		data = []byte(text[:i] + strings.Join(extra, "\n") + "\n" + text[i:])
	}
	return testFile(t, kind, name, data, nil)
}

// testCutoverCaseWith is the case set with extra lines in the report of the
// kind.
func testCutoverCaseWith(t *testing.T, kind string, extra ...string) []File {
	t.Helper()
	files := testDesktopCase(t)
	for i, f := range files {
		if f.Kind == kind {
			files[i] = testCutoverFile(t, kind, f.Name, extra...)
		}
	}
	return files
}

// testWriteID is the id of the record the plan creates for the row.
func testWriteID(t *testing.T, resp api.PlanResponse, kind string, row int) string {
	t.Helper()
	w, _ := testWriteOf(t, resp, kind, row)
	return w.ID
}

func TestDesktopCutover_Balances(t *testing.T) {
	resp := testPlanOn(t, testDesktopDate, api.Snapshot{}, testCutoverCaseWith(t, api.KindBalances, `"9999 · Nowhere",5.00,""`)...)
	k := testKind(t, resp, api.KindBalances)
	for row := 3; row <= 10; row++ {
		testStatus(t, k, row, api.StatusReady, "")
	}
	testStatus(t, k, 11, api.StatusError, fmt.Sprintf(msgNoAccountF, "9999 · Nowhere"))

	// The lines of the opening entry, in order: 1010 · Checking by its
	// number, Savings by the number of its last level, Accounts Payable, and
	// Opening Balance Equity. Old Bank has 0.00, and Inventory Asset has the
	// value of the items (151.00), which Books posts with their opening stock.
	type line struct {
		account       string
		debit, credit float64
	}
	id := func(lineNo int) string { return testWriteID(t, resp, api.KindAccounts, lineNo) }
	want := []line{
		{id(testCutLineChecking), 100000, 0},
		{id(testCutLineSavings), 50000, 0},
		{id(testCutLinePayable), 0, 20000},
		{id(testCutLineOBE), 0, 130000},
	}
	var got []line
	for _, w := range testWrites(resp, api.KindBalances) {
		if w.Collection != "books_journal_lines" {
			continue
		}
		b := testBody(t, w)
		account, _ := b["account"].(string)
		debit, _ := b["debit"].(float64)
		credit, _ := b["credit"].(float64)
		got = append(got, line{account, debit, credit})
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("opening entry lines\n got %v\nwant %v", got, want)
	}
	for _, note := range resp.Notes {
		if strings.Contains(note, inventoryDiffMarker) {
			t.Errorf("note %q, want no inventory difference", note)
		}
	}

	other := "2026-12-01"
	resp = testPlanOn(t, other, api.Snapshot{}, testDesktopCase(t)...)
	k = testKind(t, resp, api.KindBalances)
	for _, row := range k.Rows {
		if want := fmt.Sprintf(msgAsOfF, testDesktopDate, other); row.Status != api.StatusError || row.Reason != want {
			t.Errorf("row %d (%s) on %s: status %q, reason %q; want the Error %q", row.Row, row.Name, other, row.Status, row.Reason, want)
		}
	}
}

// testOpening is the opening fields of the products write of a lists line.
func testOpening(t *testing.T, resp api.PlanResponse, line int) (quantity, value any, date any) {
	t.Helper()
	_, b := testWriteOf(t, resp, api.KindProducts, line)
	return b["opening_quantity"], b["opening_value"], b["opening_date"]
}

func testWantStock(t *testing.T, resp api.PlanResponse, line int, quantity, value float64) {
	t.Helper()
	q, v, d := testOpening(t, resp, line)
	if q != quantity || v != value || d != testDesktopDate {
		t.Errorf("line %d: opening %v at %v on %v; want %v at %v on %s", line, q, v, d, quantity, value, testDesktopDate)
	}
}

func testWantNoStock(t *testing.T, resp api.PlanResponse, line int) {
	t.Helper()
	if q, v, d := testOpening(t, resp, line); q != nil || v != nil || d != nil {
		t.Errorf("line %d: opening %v at %v on %v; want no opening stock", line, q, v, d)
	}
}

func TestDesktopCutover_Inventory(t *testing.T) {
	resp := testPlanOn(t, testDesktopDate, api.Snapshot{}, testCutoverCaseWith(t, api.KindInventory, `"Nothing Here",1,"ea",1.00,1.00,0.7%,0.00,0.00,0%`)...)
	k := testKind(t, resp, api.KindInventory)
	for _, row := range []int{3, 4, 6, 9} {
		testStatus(t, k, row, api.StatusReady, "")
	}
	testStatus(t, k, 12, api.StatusError, fmt.Sprintf(msgNoInventoryItemF, "Nothing Here"))

	// Poly (6 MIL CLR) names Poly by its purchase description; each Large is
	// the item of its own group.
	testWantStock(t, resp, testCutLinePoly, 10, 12500)
	testWantStock(t, resp, testCutLinePadsLarge, 3, 600)
	testWantStock(t, resp, testCutLineMatsLarge, 5, 2000)

	testWantNoStock(t, resp, testCutLineGloves)
	gloves := testRow(t, testKind(t, resp, api.KindProducts), testCutLineGloves)
	if gloves.Status != api.StatusReady || !strings.Contains(gloves.Detail, detailBelowZero) {
		t.Errorf("Gloves: status %q, detail %q; want Ready with %q", gloves.Status, gloves.Detail, detailBelowZero)
	}
	if note := fmt.Sprintf(noteDesktopNoDayF, testDesktopDate); testHasNote(resp, note) != 1 {
		t.Errorf("notes %q, want %q once", resp.Notes, note)
	}
}

func TestDesktopCutover_StockFromLists(t *testing.T) {
	var files []File
	for _, f := range testDesktopCase(t) {
		if f.Kind != api.KindInventory {
			files = append(files, f)
		}
	}
	resp := testPlanOn(t, testDesktopDate, api.Snapshot{}, files...)
	// QNTY 4 at VALUE 50.00, not 4 × COST 20.00.
	testWantStock(t, resp, testCutLinePoly, 4, 5000)
	testWantStock(t, resp, testCutLinePadsLarge, 3, 600)
	testWantNoStock(t, resp, testCutLineMatsLarge)
	testWantNoStock(t, resp, testCutLineGloves)
	if note := fmt.Sprintf(noteListsStockF, "2026-12-01"); testHasNote(resp, note) != 1 {
		t.Errorf("notes %q, want %q once", resp.Notes, note)
	}
	if testHasNote(resp, noteNoValuation) != 0 {
		t.Errorf("notes %q, want no %q", resp.Notes, noteNoValuation)
	}
}

func TestDesktopCutover_StockFromListsBadValue(t *testing.T) {
	text := string(fileBytes(t, testDesktopCasesDir, testCutoverLists))
	polyLine := "INVITEM\tPoly\t1\tINVENTORY\tPoly sheeting\t6 MIL CLR\tSales\tInventory Asset\tCost of Goods Sold\t4\t50.00\t"
	if !strings.Contains(text, polyLine) {
		t.Fatalf("%s has no line %q", testCutoverLists, polyLine)
	}
	text = strings.Replace(text, polyLine, strings.Replace(polyLine, "\t50.00\t", "\tabc\t", 1), 1)
	resp := testPlanOn(t, testDesktopDate, api.Snapshot{}, testListsFile(testCutoverLists, []byte(text)))
	testWantNoStock(t, resp, testCutLinePoly)
	poly := testRow(t, testKind(t, resp, api.KindProducts), testCutLinePoly)
	want := fmt.Sprintf(detailListsValueF, "abc")
	if poly.Status != api.StatusReady || !strings.Contains(poly.Detail, want) {
		t.Errorf("Poly: status %q, detail %q; want Ready with %q", poly.Status, poly.Detail, want)
	}
	if strings.Contains(poly.Detail, msgInvValue) {
		t.Errorf("Poly: detail %q names the Asset value of an Inventory value file", poly.Detail)
	}
}

func TestDesktopCutover_Orders(t *testing.T) {
	resp := testPlanOn(t, testDesktopDate, api.Snapshot{}, testDesktopCase(t)...)
	k := testKind(t, resp, api.KindPurchaseOrders)
	for _, row := range []int{4, 8, 14} {
		testStatus(t, k, row, api.StatusReady, "")
	}
	testStatus(t, k, 13, api.StatusSkipped, reasonFullyReceived)

	product := func(line int) string { return testWriteID(t, resp, api.KindProducts, line) }
	check := func(o testOrder, want ...[3]any) {
		t.Helper()
		if len(o.lines) != len(want) {
			t.Fatalf("order %v: %d lines, want %d", o.order["memo"], len(o.lines), len(want))
		}
		for i, w := range want {
			line := o.lines[i]
			if line["product"] != w[0] || line["quantity"] != w[1] || line["rate"] != w[2] || line["purchase_order"] != o.id {
				t.Errorf("order %v line %d: %v; want product %v, quantity %v, rate %v", o.order["memo"], i+1, line, w[0], w[1], w[2])
			}
		}
	}
	// Bob's 4" Co of the report is the vendor Bob's 4' Co of the lists file.
	// Its order 12/22/25 has the rows 4 and 8; the order number is text.
	bob := testOrderFor(t, resp, testWriteID(t, resp, api.KindVendors, testCutLineBob), "12/22/25")
	if bob.order["date"] != "2026-11-20" {
		t.Errorf("order 12/22/25 date %v, want 2026-11-20", bob.order["date"])
	}
	// Row 4: Backordered 3, 100.00 ÷ Qty 3 = 33.333… → 3,333 cents. Row 8,
	// under Pads → Large: Backordered 2, 10.00 ÷ Qty 4 = 250 cents.
	check(bob, [3]any{product(testCutLinePoly), float64(3), float64(3333)}, [3]any{product(testCutLinePadsLarge), float64(2), float64(250)})

	hidden := testWriteID(t, resp, api.KindVendors, testCutLineHiddenVendor)
	check(testOrderFor(t, resp, hidden, "8"), [3]any{product(testCutLineMatsLarge), float64(5), float64(400)})
	testNoOrderFor(t, resp, hidden, "7")
	testHidden(t, resp, api.KindVendors, testCutLineHiddenVendor, false, detailHiddenUsed)
	if n := len(testOrders(t, resp)); n != 2 {
		t.Errorf("%d orders, want 2", n)
	}
}

// With Include history off the history kinds of a Desktop run are Skipped
// (spec 6.4).
func TestDesktopCutover_HistoryKindsAreSkipped(t *testing.T) {
	resp := testPlanOn(t, testDesktopDate, api.Snapshot{},
		testFile(t, api.KindOpenInvoices, fileOpenInvoices, fileBytes(t, testDesktopDir, fileOpenInvoices), nil),
		testFile(t, api.KindHistory, "case-journal.csv", fileBytes(t, testDesktopCasesDir, "case-journal.csv"), nil),
	)
	for _, kind := range []string{api.KindOpenInvoices, api.KindHistory} {
		k := testKind(t, resp, kind)
		if len(k.Rows) == 0 {
			t.Errorf("%s: no rows", kind)
		}
		for _, row := range k.Rows {
			if row.Status != api.StatusSkipped || row.Reason != reasonHistoryOff {
				t.Errorf("%s row %d: status %q, reason %q; want Skipped %q", kind, row.Row, row.Status, row.Reason, reasonHistoryOff)
			}
		}
		if writes := testWrites(resp, kind); len(writes) != 0 {
			t.Errorf("%s: %d writes, want none", kind, len(writes))
		}
	}
}

func TestDesktopCutover_CaseGolden(t *testing.T) {
	testGolden(t, "desktop-cutover-case.plan.json", testPlanOn(t, testDesktopDate, api.Snapshot{}, testDesktopCase(t)...))
}

// The rows of the Desktop set, measured on the files: the lists of
// desktop-lists.iif, and the data rows of each report. The accrual Trial
// Balance (desktop-trial-balance.csv) has 122 rows: the 121 of the cash file
// and Use Tax.
var testDesktopRows = map[string]int{
	api.KindAccounts: 237, api.KindCustomers: 884, api.KindVendors: 1033, api.KindProducts: 161,
	api.KindInventory: 102, api.KindBalances: 122, api.KindPurchaseOrders: 11,
}

func TestDesktopCutover_Golden(t *testing.T) {
	var errorTexts map[string]string
	testProbe(t, func(r *run) { errorTexts = testErrorItemTexts(r) })
	resp := testPlanOn(t, testDesktopDate, api.Snapshot{}, testDesktopSet(t)...)
	for kind, rows := range testDesktopRows {
		k := testKind(t, resp, kind)
		if len(k.Rows) != rows || k.Ready+k.Skipped+k.Errors != rows {
			t.Errorf("%s: %d rows, %d Ready + %d Skipped + %d Errors; want %d rows", kind, len(k.Rows), k.Ready, k.Skipped, k.Errors, rows)
		}
	}
	if k := testKind(t, resp, api.KindProducts); k.Errors != 19 {
		t.Errorf("products: %d Errors, want the 19 of part 1 Task 7", k.Errors)
	}
	for _, row := range testKind(t, resp, api.KindBalances).Rows {
		if strings.HasPrefix(row.Reason, "No account named") || strings.HasPrefix(row.Reason, "More than one account") {
			t.Errorf("balances row %d %q: %s", row.Row, row.Name, row.Reason)
		}
	}
	// The Trial Balance has 42,543.86 on the asset account. The items have
	// 20,367.91: the report total 20,467.17 less the rows below zero, and less
	// the two Error items (rows 66 and 91), which get no stock.
	diff := fmt.Sprintf(noteInventoryDiffF, "*Inventory Asset", "42,543.86", "20,367.91", "22,175.95")
	if testHasNote(resp, diff) != 1 {
		t.Errorf("notes %q, want %q once", resp.Notes, diff)
	}
	notFound := map[string]func(api.PlanRow) (string, bool){
		api.KindInventory: func(row api.PlanRow) (string, bool) {
			return row.Name, row.Reason == fmt.Sprintf(msgNoInventoryItemF, row.Name)
		},
		api.KindPurchaseOrders: func(row api.PlanRow) (string, bool) {
			text, ok := strings.CutPrefix(row.Reason, "No product named ")
			return strings.TrimSuffix(text, "."), ok
		},
	}
	for kind, named := range notFound {
		for _, row := range testKind(t, resp, kind).Rows {
			if row.Status != api.StatusError {
				continue
			}
			text, ok := named(row)
			if !ok {
				continue
			}
			if _, isError := errorTexts[foldDesktop(text)]; !isError {
				t.Errorf("%s row %d: %q names no Error item", kind, row.Row, row.Reason)
			}
		}
	}
	noVendor := 0
	for _, row := range testKind(t, resp, api.KindPurchaseOrders).Rows {
		if row.Status == api.StatusError && row.Reason == msgNoVendor {
			noVendor++
			if row.Row != 25 || row.Name != "45B" {
				t.Errorf("purchase-orders row %d (%s): %q, want only row 25, Num 45B", row.Row, row.Name, row.Reason)
			}
		}
	}
	if noVendor != 1 {
		t.Errorf("purchase-orders: %d rows %q, want 1", noVendor, msgNoVendor)
	}
	testGolden(t, "desktop-cutover.plan.json", resp)
}

// testSnapshotAfter is the Books that the first plan of the case set makes:
// its accounts, vendors and products, each hidden record that it did not use
// inactive; its opening entry and its income and expenses entry, posted; and
// its purchase orders.
func testSnapshotAfter(t *testing.T, first api.PlanResponse) api.Snapshot {
	t.Helper()
	snap := testSnapshotFrom(t, first)
	inactive := map[string]bool{}
	for _, g := range first.Writes {
		for _, w := range g.Writes {
			if w.Op == api.OpCreate && testBody(t, w)["inactive"] == true {
				inactive[w.ID] = true
			}
		}
	}
	for i := range snap.Accounts {
		snap.Accounts[i].Inactive = inactive[snap.Accounts[i].ID]
	}
	for i := range snap.Products {
		snap.Products[i].Inactive = inactive[snap.Products[i].ID]
	}
	for _, w := range testWrites(first, api.KindVendors) {
		name, _ := testBody(t, w)["display_name"].(string)
		snap.Vendors = append(snap.Vendors, api.SnapshotVendor{ID: w.ID, DisplayName: name, Inactive: inactive[w.ID]})
	}
	snap.OpeningBalanceID, snap.OpeningBalanceStatus, snap.OpeningBalanceMemo, snap.OpeningBalanceDate = "abc", "posted", testOpeningMemo, testDesktopDate
	snap.IncomeExpensesID, snap.IncomeExpensesStatus, snap.IncomeExpensesEntry = "def", "posted", true
	for _, o := range testOrders(t, first) {
		vendor, _ := o.order["vendor"].(string)
		memo, _ := o.order["memo"].(string)
		snap.PurchaseOrders = append(snap.PurchaseOrders, api.SnapshotOrder{Vendor: vendor, Memo: memo})
	}
	return snap
}

func TestDesktopCutover_SecondRunImportsNothing(t *testing.T) {
	files := testDesktopCase(t)
	first := testPlanOn(t, testDesktopDate, api.Snapshot{}, files...)
	if first.ReadyTotal == 0 {
		t.Fatal("the first plan has nothing Ready")
	}
	if n := len(testOrders(t, first)); n != 2 {
		t.Fatalf("the first plan has %d orders, want 2", n)
	}
	oldBank := testWriteID(t, first, api.KindAccounts, testCutLineOldBank)
	second := testSnapshotAfter(t, first)
	resp := testPlanOn(t, testDesktopDate, second, files...)
	for _, k := range resp.Kinds {
		for _, row := range k.Rows {
			if row.Status != api.StatusSkipped {
				t.Errorf("%s row %d (%s): status %q, reason %q; want Skipped", k.Kind, row.Row, row.Name, row.Status, row.Reason)
			}
		}
	}
	if resp.ReadyTotal != 0 {
		t.Errorf("ReadyTotal = %d, want 0", resp.ReadyTotal)
	}
	if len(resp.Writes) != 0 {
		t.Errorf("%d write groups, want none: %+v", len(resp.Writes), resp.Writes)
	}
	inactive := false
	for _, a := range second.Accounts {
		if a.ID == oldBank {
			inactive = a.Inactive
		}
	}
	if !inactive {
		t.Errorf("Old Bank (%s) is active after the first run, want inactive", oldBank)
	}
	testStatus(t, testKind(t, resp, api.KindBalances), 5, api.StatusSkipped, reasonNoBalance)
}
