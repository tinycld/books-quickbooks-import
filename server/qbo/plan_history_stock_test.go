package qbo

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The inventory history of the plan: the Inventory Valuation Detail as
// inventory adjustments, and the Inventory Asset lines of the entries on the
// clearing account.

const (
	testStockAsset = "snapstock000001"
	testWidget     = "snapwidget00001"
	testGadget     = "snapgadget00001"
)

// testStockSnapshot is Books with the accounts of the product cases and two
// Inventory items.
func testStockSnapshot() api.Snapshot {
	snap := testProductSnapshot()
	snap.Products = []api.SnapshotProduct{
		{ID: testWidget, Name: "QBO case Widget", Type: "inventory"},
		{ID: testGadget, Name: "QBO case Gadget", Type: "inventory"},
		{ID: "snaplabor000001", Name: "QBO case Labor", Type: "service"},
	}
	return snap
}

// testStockFile is an Inventory Valuation Detail in the columns of
// testdrive-inventory-valuation-detail.csv, without group rows. Each row is:
// product, date, type, num, name, qty, inventory cost, qty on hand, asset
// value. Data row i is file row i+6.
func testStockFile(t *testing.T, rows ...[9]string) File {
	t.Helper()
	all := [][]string{
		{"QBO case Pool Company"}, {"Inventory Valuation Detail"}, {"All Dates"}, {""},
		{"", "Product/Service", "Transaction date", "Transaction type", "Num", "Name", "Qty", "Rate", "Inventory cost", "Qty on hand", "Asset value"},
	}
	for _, r := range rows {
		all = append(all, []string{"", r[0], r[1], r[2], r[3], r[4], r[5], "", r[6], r[7], r[8]})
	}
	return testFile(t, api.KindInventoryHistory, "case-valuation-detail.csv", testCSV(t, all...), nil)
}

func TestReadHistoryStock_TheRealSet(t *testing.T) {
	var h *historyStock
	testProbe(t, func(r *run) { h = readHistoryStock(r) })
	testRealPlanHistory(t, api.Snapshot{}, append(testHistorySet(t),
		testRealFile(t, api.KindInventoryHistory, "testdrive-inventory-valuation-detail.csv"))...)
	if h == nil || len(h.rows) != 16 || len(h.items) != 4 || len(h.keys) != 6 {
		t.Fatalf("the Valuation Detail reads as %+v; want 16 rows, 4 items, 6 keys", h)
	}
	var total int64
	for _, st := range h.rows {
		total += st.value
		if st.status != "" || st.product == "" || st.day != "2026-11-08" {
			t.Errorf("row %d: %+v", st.row.Number, st)
		}
	}
	if total != 59625 {
		t.Errorf("the Inventory cost of the rows adds up to %d, want 59625", total)
	}
	// The file gives the keys by item; the order of the day is that of the
	// rows of each item: Invoice 1035 is before the Bill.
	titles := make([]string, len(h.keys))
	for _, k := range h.keys {
		if k.problem != "" || k.outside {
			t.Errorf("key %s: problem %q, outside %v", k.title, k.problem, k.outside)
		}
		titles[k.order] = k.title
	}
	want := "Inventory Adjust START; Check 75; Invoice 1035; Bill; Invoice 1036; Invoice 1037"
	if got := strings.Join(titles, "; "); got != want {
		t.Errorf("the order of the day: %s; want %s", got, want)
	}
	if st := h.rows[0]; st.name != "Inventory Adjust START · "+st.label || st.detail != fmt.Sprintf("2026-11-08, quantity %s, cost %s.", quantityText(st.hundredths), centsText(st.value)) {
		t.Errorf("row %d: name %q, detail %q", st.row.Number, st.name, st.detail)
	}
}

func TestReadHistoryStock_Rows(t *testing.T) {
	var h *historyStock
	testProbe(t, func(r *run) { h = readHistoryStock(r) })
	snap := testStockSnapshot()
	snap.Products = append(snap.Products,
		api.SnapshotProduct{ID: "snapold00000001", Name: "QBO case Old", Type: "inventory", Inactive: true},
		api.SnapshotProduct{ID: "snapsprocket001", Name: "QBO case Sprocket", Type: "inventory"})
	testPlanHistory(t, snap, testJournal(t), testStockFile(t,
		[9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "10", "100.00", "10", "100.00"}, // row 6
		[9]string{"QBO case Widget", "02/02/2026", "Invoice", "20", "", "-4", "-40.00", "6", "60.00"}, // row 7
		[9]string{"QBO case Gadget", "02/01/2026", "Check", "10", "", "0", "0.00", "", ""},            // row 8
		[9]string{"QBO case Nothing", "02/03/2026", "Check", "11", "", "1", "5.00", "", ""},           // row 9
		[9]string{"QBO case Gadget", "02/05/2026", "Check", "13", "", "2", "20.00", "9", "20.00"},     // row 10
		[9]string{"QBO case Widget", "11/30/2026", "Check", "17", "", "x", "10.00", "", ""},           // row 11
		[9]string{"QBO case Labor", "02/01/2026", "Check", "19", "", "1", "10.00", "", ""},            // row 12
		[9]string{"QBO case Widget", "02/03/2026", "Check", "21", "", "1.555", "10.00", "", ""},       // row 13
		[9]string{"QBO case Widget", "02/03/2026", "Check", "21", "", "2", "-10.00", "", ""},          // row 14
		[9]string{"", "02/03/2026", "Check", "21", "", "2", "10.00", "", ""},                          // row 15
		[9]string{"QBO case Widget", "02/04/2026", "Check", "22", "", "x", "10.00", "", ""},           // row 16
		[9]string{"QBO case Widget", "02/04/2026", "Check", "22", "", "2000000", "10.00", "", ""},     // row 17
		[9]string{"QBO case Widget", "02/04/2026", "Check", "22", "", "1", "abc", "", ""},             // row 18
		[9]string{"QBO case Widget", "", "Check", "22", "", "1", "10.00", "", ""},                     // row 19
		[9]string{"QBO case Widget", "13/45/2026", "Check", "22", "", "1", "10.00", "", ""},           // row 20
		[9]string{"QBO case Old", "02/04/2026", "Check", "22", "", "1", "10.00", "", ""},              // row 21
		[9]string{"QBO case Sprocket", "02/04/2026", "Check", "22", "", "1", "5.00", "1", "9.00"},     // row 22
	))
	want := []struct{ status, reason string }{
		{"", ""}, {"", ""},
		{api.StatusSkipped, reasonNoChange},
		{api.StatusError, "No Inventory item named QBO case Nothing."},
		{api.StatusError, "Qty on hand is 9 in this row, and the rows of the file give 2: export the Inventory Valuation Detail report with All Dates."},
		{api.StatusSkipped, reasonAfterStart},
		{api.StatusError, "No Inventory item named QBO case Labor."},
		{api.StatusError, msgStockDecimals},
		{api.StatusError, msgStockSigns},
		{api.StatusError, msgStockNoProduct},
		{api.StatusError, msgStockQuantity},
		{api.StatusError, msgStockQuantityOver},
		{api.StatusError, msgStockCost},
		{api.StatusError, msgStockNoDate},
		{api.StatusError, "The date \"13/45/2026\" is not a date in the format "},
		{api.StatusError, "QBO case Old is inactive in Books."},
		{api.StatusError, "Asset value is 9.00 in this row, and the rows of the file give 5.00: export the Inventory Valuation Detail report with All Dates."},
	}
	if h == nil || len(h.rows) != len(want) {
		t.Fatalf("the file reads as %+v", h)
	}
	for i, st := range h.rows {
		if st.status != want[i].status || !strings.HasPrefix(st.reason, want[i].reason) || (want[i].reason == "") != (st.reason == "") {
			t.Errorf("row %d: %q %q, want %q %q", st.row.Number, st.status, st.reason, want[i].status, want[i].reason)
		}
	}
	if st := h.rows[1]; st.product != testWidget || st.hundredths != -400 || st.value != -4000 || st.key == nil || st.key.title != "Invoice 20" || st.key.day != "2026-02-02" {
		t.Errorf("row 7: %+v", st)
	}
	if a, b := h.rows[0].key, h.rows[2].key; a != b || len(a.rows) != 2 {
		t.Errorf("rows 6 and 8 of Check 10 do not share a key")
	}
}

// The helper gives msgStockQuantityOver for a quantity over the bound, and a
// text over 15 integer digits is not a number: ParseQuantity refuses it with
// msgStockQuantity before the bound is reached.
func TestStockHundredths_FarOverBound(t *testing.T) {
	if _, problem := stockHundredths("99999999999999999999"); problem != msgStockQuantity {
		t.Errorf("a 20-digit quantity gives the problem %q, want %q", problem, msgStockQuantity)
	}
	for _, text := range []string{"999999999999999", "-999999999999999", "1000000.01", "-1000000.01"} {
		if _, problem := stockHundredths(text); problem != msgStockQuantityOver {
			t.Errorf("stockHundredths(%q) problem %q, want %q", text, problem, msgStockQuantityOver)
		}
	}
	if h, problem := stockHundredths("-1000000"); problem != "" || h != -maxStockQuantity {
		t.Errorf("the bound itself: %d %q", h, problem)
	}
	var rows []*stockRow
	testProbe(t, func(r *run) { rows = readHistoryStock(r).rows })
	testPlanHistory(t, testStockSnapshot(), testJournal(t), testStockFile(t,
		[9]string{"QBO case Widget", "02/04/2026", "Check", "22", "", "999999999999999", "10.00", "", ""},
		[9]string{"QBO case Widget", "02/04/2026", "Check", "23", "", "-999999999999999", "-10.00", "", ""}))
	if len(rows) != 2 {
		t.Fatalf("%d rows", len(rows))
	}
	for _, st := range rows {
		if st.status != api.StatusError || st.reason != msgStockQuantityOver {
			t.Errorf("row %d: %q %q", st.row.Number, st.status, st.reason)
		}
	}
}

// A product that is not found by its name is found by the group path of the
// row, joined with ":".
func TestReadStockRow_ByGroupPath(t *testing.T) {
	var st *stockRow
	testProbe(t, func(r *run) {
		s := r.sheets[api.KindInventoryHistory]
		row := s.table.Rows[0]
		row.Group = []string{"QBO case Parts", "QBO case Bolt"}
		r.products[Fold("QBO case Parts:QBO case Bolt")] = productRef{id: "snapbolt0000001", typ: "inventory"}
		st = readStockRow(r, s, row)
	})
	testPlanHistory(t, testStockSnapshot(), testJournal(t), testStockFile(t,
		[9]string{"QBO case Bolt", "02/01/2026", "Check", "10", "", "1", "5.00", "", ""}))
	if st == nil || st.product != "snapbolt0000001" || st.status != "" {
		t.Errorf("the row reads as %+v", st)
	}
}

func TestCheckStockItem(t *testing.T) {
	type move struct {
		day               string
		hundredths, value int64
	}
	cases := []struct {
		name  string
		moves []move
		// row is the index of the row with the Error, -1 for none.
		row    int
		reason string
	}{
		{"an increase, a change of value, a decrease of all", []move{{"2026-02-01", 200, 1000}, {"2026-02-02", 0, 500}, {"2026-02-03", -200, -1500}}, -1, ""},
		{"free stock in and out", []move{{"2026-02-01", 200, 0}, {"2026-02-01", -100, 0}}, -1, ""},
		{"more out than in", []move{{"2026-02-01", 100, 100}, {"2026-02-02", -200, -100}}, 1, "Qty on hand is -1 after this row: Books does not take stock below 0."},
		{"the last stock leaves at another value", []move{{"2026-02-01", 100, 1000}, {"2026-02-02", -100, -900}}, 1, "Qty on hand is 0 and Asset value is 1.00 after this row."},
		{"a value below 0", []move{{"2026-02-01", 200, 1000}, {"2026-02-02", -100, -1500}}, 1, "Asset value is -5.00 after this row: Books does not take a stock value below 0."},
		{"a decrease without a cost", []move{{"2026-02-01", 200, 1000}, {"2026-02-02", -100, 0}}, 1, msgStockFreeDecrease},
		{"rows not in date order", []move{{"2026-02-02", 200, 1000}, {"2026-02-01", 100, 500}}, 1, "The row is dated before row 6 of the same item."},
	}
	for _, c := range cases {
		var rows []*stockRow
		for i, m := range c.moves {
			rows = append(rows, &stockRow{row: Row{Number: i + 6}, day: m.day, hundredths: m.hundredths, value: m.value})
		}
		checkStockItem(sheet{}, rows, "2026-02-01", openingStockOf{hundredths: 500, value: 500}, false, true)
		for i, st := range rows {
			want := ""
			if i == c.row {
				want = c.reason
			}
			if st.reason != want {
				t.Errorf("%s: row %d has the reason %q, want %q", c.name, i, st.reason, want)
			}
		}
	}

	// The sums start from the opening at the first row of the period: a row
	// before it stands in the file, and its number is not the opening's.
	opened := func(after string) []*stockRow {
		return []*stockRow{
			{row: Row{Number: 6, Cells: []string{"10"}}, day: "2026-01-10", hundredths: 1000, status: api.StatusSkipped},
			{row: Row{Number: 7, Cells: []string{after}}, day: "2026-04-01", hundredths: 500},
		}
	}
	s := sheet{file: File{Mapping: map[string]int{"quantity_after": 0}}}
	opening := openingStockOf{hundredths: 1100}
	for _, c := range []struct {
		name        string
		after       string
		fromSummary bool
		want        string
	}{
		{"the opening and the row", "16", true, ""},
		{"a difference with the Summary", "15", true, "Qty on hand is 15 in this row, and the Inventory Valuation Summary less the later rows gives 16. Export the Inventory Valuation Summary as of the starting date, and the Inventory Valuation Detail with all dates."},
		{"a difference with the Detail", "15", false, "Qty on hand is 15 in this row, and the rows of the file give 16: export the Inventory Valuation Detail report with All Dates."},
	} {
		rows := opened(c.after)
		checkStockItem(s, rows, "2026-03-01", opening, true, c.fromSummary)
		if got := rows[1].reason; got != c.want {
			t.Errorf("%s: row 7 has the reason %q, want %q", c.name, got, c.want)
		}
	}
	// Without the opening the sums run from 0: 10 + 5.
	rows := opened("16")
	checkStockItem(s, rows, "2026-03-01", opening, false, true)
	if want := "Qty on hand is 16 in this row, and the rows of the file give 15: export the Inventory Valuation Detail report with All Dates."; rows[1].reason != want {
		t.Errorf("no opening: row 7 has the reason %q, want %q", rows[1].reason, want)
	}
}

func TestHistoryStock_OrderOfADay(t *testing.T) {
	key := func(name string) *stockKey { return &stockKey{key: name, day: "2026-02-01"} }
	a, b, c := key("a"), key("b"), key("c")
	row := func(k *stockKey) *stockRow { return &stockRow{key: k} }
	// The file names c before b; the second item has b before c.
	h := &historyStock{keys: []*stockKey{a, c, b}, items: [][]*stockRow{{row(a), row(c)}, {row(a), row(b), row(c)}}}
	h.order()
	if got := fmt.Sprint(a.order, b.order, c.order); got != "0 1 2" || a.problem+b.problem+c.problem != "" {
		t.Errorf("order of a, b, c = %s (%q); want 0 1 2", got, a.problem+b.problem+c.problem)
	}
	// Two items that give two transactions in a different order.
	a, b = key("a"), key("b")
	h = &historyStock{keys: []*stockKey{a, b}, items: [][]*stockRow{{row(a), row(b)}, {row(b), row(a)}}}
	h.order()
	if a.problem != msgStockDayOrder || b.problem != msgStockDayOrder {
		t.Errorf("problems %q and %q, want the day order Error on both", a.problem, b.problem)
	}
	// A circle of three: each key of it is an Error.
	a, b, c = key("a"), key("b"), key("c")
	h = &historyStock{keys: []*stockKey{a, b, c}, items: [][]*stockRow{{row(a), row(b)}, {row(b), row(c)}, {row(c), row(a)}}}
	h.order()
	if a.problem != msgStockDayOrder || b.problem != msgStockDayOrder || c.problem != msgStockDayOrder {
		t.Errorf("problems %q, %q and %q, want the day order Error on the three", a.problem, b.problem, c.problem)
	}
	// Keys of two days need no order between them.
	a, b = key("a"), key("b")
	b.day = "2026-02-02"
	h = &historyStock{keys: []*stockKey{a, b}, items: [][]*stockRow{{row(a), row(b)}, {row(b), row(a)}}}
	h.order()
	if a.problem+b.problem != "" {
		t.Errorf("keys of two days have the problems %q and %q", a.problem, b.problem)
	}
}

// An unknown kind is a programmer error: it would make an account with no name.
func TestClearingAccount_UnknownKind(t *testing.T) {
	r := newRun(api.PlanRequest{Date: testCaseDate}, testCounter(), map[string]sheet{})
	defer func() {
		if recover() == nil {
			t.Errorf("an unknown clearing kind did not panic")
		}
	}()
	r.clearingAccount("nothing")
}

func TestClearingAccount(t *testing.T) {
	account := func(typ string, inactive bool) api.Snapshot {
		return api.Snapshot{Accounts: []api.SnapshotAccount{{ID: "snapclear000001", FullName: api.ClearingInventoryName, Type: typ, DetailType: typ, Inactive: inactive}}}
	}
	newTestRun := func(snap api.Snapshot) *run {
		return newRun(api.PlanRequest{Date: testCaseDate, Snapshot: snap}, testCounter(), map[string]sheet{})
	}
	r := newTestRun(api.Snapshot{})
	ref, problem := r.clearingAccount(clearingStock)
	again, _ := r.clearingAccount(clearingStock)
	if problem != "" || ref.id == "" || again.id != ref.id || ref.typ != "other_current_asset" {
		t.Fatalf("a new clearing account: %+v, %q, then %+v", ref, problem, again)
	}
	// No record names it: the plan does not make it.
	r.emitSetup()
	if len(r.groups) != 0 {
		t.Errorf("%d groups for a clearing account that no record names", len(r.groups))
	}
	r.useAccount(ref.id)
	r.emitSetup()
	if len(r.groups) != 1 || r.groups[0].Kind != api.KindAccounts || len(r.groups[0].Writes) != 1 || len(r.groups[0].Done) != 0 {
		t.Fatalf("groups: %+v", r.groups)
	}
	b := testBody(t, r.groups[0].Writes[0])
	if b["name"] != api.ClearingInventoryName || b["type"] != "other_current_asset" || b["detail_type"] != "other_current_asset" || b["id"] != ref.id {
		t.Errorf("the clearing account: %v", b)
	}

	r = newTestRun(account("other_current_asset", false))
	if ref, problem := r.clearingAccount(clearingStock); ref.id != "snapclear000001" || problem != "" {
		t.Errorf("the account of Books: %+v, %q", ref, problem)
	}
	r.useAccount("snapclear000001")
	r.emitSetup()
	if len(r.groups) != 0 {
		t.Errorf("the plan makes an account that Books has")
	}
	r = newTestRun(account("other_current_asset", true))
	if _, problem := r.clearingAccount(clearingStock); problem != "QuickBooks inventory clearing is inactive in Books." {
		t.Errorf("an inactive clearing account: %q", problem)
	}
	r = newTestRun(account("bank", false))
	if _, problem := r.clearingAccount(clearingStock); problem != notTypeMessage(api.ClearingInventoryName, "other_current_asset") {
		t.Errorf("a clearing account of another type: %q", problem)
	}
}

// testStockBlock is the rows of one transaction of testJournal that buys
// stock: amount from QBO case Checking to QBO case Stock asset.
func testStockBlock(id, date, typ, num, amount string) [][9]string {
	return [][9]string{
		{id},
		{"", date, typ, num, "", "", "QBO case Checking", "", amount},
		{"", "", "", "", "", "", "QBO case Stock asset", amount, ""},
		{"Total for " + id, "", "", "", "", "", "", amount, amount},
	}
}

// testAdjustment is one inventory adjustment the plan creates, with its lines.
type testAdjustment struct {
	id    string
	body  map[string]any
	lines []map[string]any
}

func testAdjustments(t *testing.T, resp api.PlanResponse) []testAdjustment {
	t.Helper()
	var out []testAdjustment
	for _, w := range testWrites(resp, api.KindInventoryHistory) {
		switch {
		case w.Op != api.OpCreate:
		case w.Collection == adjustmentsCollection:
			out = append(out, testAdjustment{id: w.ID, body: testBody(t, w)})
		case w.Collection == adjustmentLinesCollection && len(out) > 0:
			line := testBody(t, w)
			if line["adjustment"] != out[len(out)-1].id {
				t.Fatalf("line %s is not of the adjustment before it", w.ID)
			}
			out[len(out)-1].lines = append(out[len(out)-1].lines, line)
		default:
			t.Fatalf("an inventory history create of %s", w.Collection)
		}
	}
	return out
}

// testPosts are the ids that the groups of the kind post, in order.
func testPosts(resp api.PlanResponse, kind string) []string {
	var ids []string
	for _, w := range testWrites(resp, kind) {
		if w.Op == api.OpUpdate {
			ids = append(ids, w.ID+" "+w.Body)
		}
	}
	return ids
}

// testClearingID is the id of the clearing account the plan makes, "" for none.
func testClearingID(t *testing.T, resp api.PlanResponse, name string) string {
	t.Helper()
	id := ""
	for _, w := range testWrites(resp, api.KindAccounts) {
		if b := testBody(t, w); b["name"] == name {
			if id != "" {
				t.Fatalf("the plan makes %s twice", name)
			}
			id = w.ID
		}
	}
	return id
}

func TestPlanHistoryStock_TheRealSet(t *testing.T) {
	resp := testRealPlanHistory(t, api.Snapshot{}, append(testHistorySet(t),
		testRealFile(t, api.KindInventoryHistory, "testdrive-inventory-valuation-detail.csv"))...)
	k := testKind(t, resp, api.KindInventoryHistory)
	if got := testCounts(k); len(k.Rows) != 16 || got["ready: "] != 16 {
		t.Fatalf("%d rows: %v; want 16 Ready", len(k.Rows), got)
	}
	if got := testCounts(testKind(t, resp, api.KindHistory)); got["ready: "] != 125 {
		t.Fatalf("history rows: %v; want 125 Ready", got)
	}
	if bal := testKind(t, resp, api.KindBalances); bal.Errors != 0 {
		t.Errorf("the Trial Balance check has %d Errors", bal.Errors)
	}
	clearing := testClearingID(t, resp, api.ClearingInventoryName)
	if clearing == "" {
		t.Fatal("the plan does not make the inventory clearing account")
	}
	asset := ""
	for _, w := range testWrites(resp, api.KindAccounts) {
		if b := testBody(t, w); b["name"] == "Inventory Asset" {
			asset = w.ID
		}
	}
	// The adjustments of 11/08 in the order of the rows of each item: Invoice
	// 1035 is before the Bill in the rows of Sand Filter.
	adjustments := testAdjustments(t, resp)
	var memos []string
	var total float64
	lines := 0
	for _, a := range adjustments {
		memos = append(memos, a.body["memo"].(string))
		if a.body["account"] != clearing || a.body["date"] != "2026-11-08" || a.body["kind"] != "manual" || a.body["status"] != "draft" {
			t.Errorf("adjustment %v", a.body)
		}
		for _, line := range a.lines {
			lines++
			total += line["value"].(float64)
			if line["value_given"] != true {
				t.Errorf("a line without value_given: %v", line)
			}
		}
	}
	want := []string{
		"QuickBooks Inventory Adjust START [QB 110]", "QuickBooks Check 75 [QB 115]", "QuickBooks Invoice 1035 [QB 119]",
		"QuickBooks Bill [QB 126]", "QuickBooks Invoice 1036 [QB 129]", "QuickBooks Invoice 1037 [QB 130]",
	}
	if strings.Join(memos, "; ") != strings.Join(want, "; ") {
		t.Errorf("adjustments: %q; want %q", memos, want)
	}
	if lines != 16 || total != 59625 {
		t.Errorf("%d lines with the value %v, want 16 lines and 59625 (the Trial Balance's Inventory Asset)", lines, total)
	}
	// Invoice 1035 takes 4 PVC Pipes out at QuickBooks' cost of 10.00.
	if l := adjustments[2].lines[1]; l["quantity"] != float64(-4) || l["value"] != float64(-1000) || l["position"] != float64(2) {
		t.Errorf("the PVC Pipes line of Invoice 1035: %v", l)
	}
	posts := testPosts(resp, api.KindInventoryHistory)
	if len(posts) != 6 {
		t.Errorf("posts: %q", posts)
	}
	for i, post := range posts {
		if i < len(adjustments) && post != adjustments[i].id+" "+postedAdjustmentBody {
			t.Errorf("post %d is %q, want the post of the adjustment %s", i, post, adjustments[i].id)
		}
	}
	for _, note := range resp.Notes {
		if strings.Contains(note, "can have a balance") {
			t.Errorf("a note of the clearing balance with no Error row: %q", note)
		}
	}
	// The entries: no line on Inventory Asset is left, and each entry that
	// lost one says so in its memo.
	flagged, moved := 0, 0
	for _, e := range testHistoryEntries(t, resp) {
		_, _, stock, _ := historyTail(e.entry["memo"].(string))
		onClearing := 0
		for _, line := range e.lines {
			if line["account"] == asset {
				t.Errorf("entry %q has a line on Inventory Asset", e.entry["memo"])
			}
			if line["account"] == clearing {
				onClearing++
			}
		}
		if stock != (onClearing > 0) {
			t.Errorf("entry %q: stock flag %v with %d clearing lines", e.entry["memo"], stock, onClearing)
		}
		if stock {
			flagged++
		}
		moved += onClearing
	}
	if asset == "" || flagged != 9 || moved != 16 {
		t.Errorf("asset account %q; %d entries with the stock flag and %d lines moved; want 9 and 16", asset, flagged, moved)
	}
	// The accounts group of the clearing account is before the first document.
	first := map[string]int{}
	for i, g := range resp.Writes {
		for _, w := range g.Writes {
			if _, seen := first[w.Collection+" "+w.ID]; !seen {
				first[w.Collection+" "+w.ID] = i
			}
		}
	}
	for i, g := range resp.Writes {
		if g.Kind == api.KindHistory && i < first["books_accounts "+clearing] {
			t.Fatalf("history group %d is before the clearing account (group %d)", i, first["books_accounts "+clearing])
		}
	}
	found := false
	for _, total := range resp.RunTotals {
		if total.Kind == api.KindInventoryHistory {
			found = true
			if total.Rows != 16 {
				t.Errorf("run total of the inventory history = %d, want 16", total.Rows)
			}
		}
	}
	if !found {
		t.Errorf("no run total of the inventory history: %v", resp.RunTotals)
	}
}

func TestPlanHistoryStock_Rows(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testStockBlock("1", "02/01/2026", "Check", "10", "100.00"), // row 7
		[][9]string{ // row 11: a sale at cost
			{"2"},
			{"", "02/02/2026", "Invoice", "20", "", "", "QBO case COGS", "40.00", ""},
			{"", "", "", "", "", "", "QBO case Stock asset", "", "40.00"},
			{"Total for 2", "", "", "", "", "", "", "40.00", "40.00"},
		},
		testStockBlock("3", "02/03/2026", "Check", "11", "5.00"),  // row 15
		testStockBlock("4", "02/04/2026", "Check", "12", "50.00"), // row 19
		testStockBlock("5", "02/05/2026", "Check", "13", "20.00"), // row 23
		testStockBlock("6", "02/06/2026", "Check", "14", "10.00"), // row 27
		testStockBlock("7", "02/07/2026", "Check", "15", "12.00"), // row 31
		testStockBlock("9", "02/09/2026", "Check", "18", "7.00"),  // row 35: no rows in the Valuation Detail
	)...)
	stock := testStockFile(t,
		[9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "10", "100.00", "10", "100.00"}, // row 6
		[9]string{"QBO case Widget", "02/02/2026", "Invoice", "20", "", "-4", "-40.00", "6", "60.00"}, // row 7
		[9]string{"QBO case Gadget", "02/01/2026", "Check", "10", "", "0", "0.00", "", ""},            // row 8
		[9]string{"QBO case Nothing", "02/03/2026", "Check", "11", "", "1", "5.00", "", ""},           // row 9
		[9]string{"QBO case Gadget", "02/04/2026", "Check", "12", "", "5", "50.00", "5", "50.00"},     // row 10
		[9]string{"QBO case Gadget", "02/05/2026", "Check", "13", "", "2", "20.00", "9", "70.00"},     // row 11
		[9]string{"QBO case Gadget", "02/06/2026", "Check", "14", "", "1", "10.00", "8", "80.00"},     // row 12
		[9]string{"QBO case Widget", "02/07/2026", "Check", "15", "", "1", "10.00", "7", "70.00"},     // row 13
		[9]string{"QBO case Widget", "02/08/2026", "Check", "16", "", "1", "10.00", "8", "80.00"},     // row 14
		[9]string{"QBO case Widget", "11/30/2026", "Check", "17", "", "1", "10.00", "9", "90.00"},     // row 15
		[9]string{"QBO case Labor", "02/01/2026", "Check", "19", "", "1", "10.00", "", ""},            // row 16
		[9]string{"QBO case Widget", "11/30/2026", "Check", "17", "", "x", "10.00", "", ""},           // row 17
	)
	resp := testPlanHistory(t, testStockSnapshot(), journal, stock)
	k := testKind(t, resp, api.KindInventoryHistory)
	testStatus(t, k, 6, api.StatusReady, "")
	testStatus(t, k, 7, api.StatusReady, "")
	testStatus(t, k, 8, api.StatusSkipped, reasonNoChange)
	testStatus(t, k, 9, api.StatusError, "No Inventory item named QBO case Nothing.")
	testStatus(t, k, 10, api.StatusReady, "")
	testStatus(t, k, 11, api.StatusError, "Qty on hand is 9 in this row, and the rows of the file give 7: export the Inventory Valuation Detail report with All Dates.")
	testStatus(t, k, 12, api.StatusError, "Row 11 of the same item has an error.")
	testStatus(t, k, 13, api.StatusError, "The Journal gives 12.00 on the inventory asset accounts for this transaction, and the Inventory Valuation Detail gives 10.00.")
	testStatus(t, k, 14, api.StatusError, "The Journal has no transaction Check 16 on 2026-02-08.")
	testStatus(t, k, 15, api.StatusSkipped, reasonAfterStart)
	testStatus(t, k, 16, api.StatusError, "No Inventory item named QBO case Labor.")
	testStatus(t, k, 17, api.StatusSkipped, reasonAfterStart)
	if got := testRow(t, k, 7); got.Name != "Invoice 20 · QBO case Widget" || got.Detail != "2026-02-02, quantity -4, cost -40.00." {
		t.Errorf("row 7: name %q, detail %q", got.Name, got.Detail)
	}

	wantNote := "The Inventory history file has rows with an Error. Until they come in, the account QuickBooks inventory clearing can have a balance that is not 0."
	if !slices.Contains(resp.Notes, wantNote) {
		t.Errorf("notes = %q, want %q", resp.Notes, wantNote)
	}

	h := testKind(t, resp, api.KindHistory)
	testStatus(t, h, 7, api.StatusReady, "")
	testStatus(t, h, 11, api.StatusReady, "")
	testStatus(t, h, 15, api.StatusError, "Row 9 of the Inventory history file has an error.")
	testStatus(t, h, 19, api.StatusReady, "")
	testStatus(t, h, 23, api.StatusError, "Row 11 of the Inventory history file has an error.")
	testStatus(t, h, 27, api.StatusError, "Row 12 of the Inventory history file has an error.")
	testStatus(t, h, 31, api.StatusError, "Row 13 of the Inventory history file has an error.")
	testStatus(t, h, 35, api.StatusReady, "")

	clearing := testClearingID(t, resp, api.ClearingInventoryName)
	adjustments := testAdjustments(t, resp)
	if clearing == "" || len(adjustments) != 3 {
		t.Fatalf("clearing account %q and %d adjustments, want one and 3", clearing, len(adjustments))
	}
	if a := adjustments[0]; a.body["memo"] != "QuickBooks Check 10 [QB 1]" || len(a.lines) != 1 || a.lines[0]["product"] != testWidget ||
		a.lines[0]["quantity"] != float64(10) || a.lines[0]["value"] != float64(10000) {
		t.Errorf("the adjustment of Check 10: %v %v", a.body, a.lines)
	}
	if a := adjustments[1]; a.body["memo"] != "QuickBooks Invoice 20 [QB 2]" || a.lines[0]["quantity"] != float64(-4) || a.lines[0]["value"] != float64(-4000) {
		t.Errorf("the adjustment of Invoice 20: %v %v", a.body, a.lines)
	}
	byID := map[string]testEntry{}
	for _, e := range testHistoryEntries(t, resp) {
		id, _, _, _ := historyTail(e.entry["memo"].(string))
		byID[id] = e
	}
	if e := byID["1"]; e.entry["memo"] != "QuickBooks Check 10 [QB 1 stock]" || e.lines[1]["account"] != clearing || e.lines[1]["debit"] != float64(10000) {
		t.Errorf("the entry of Check 10: %v %v", e.entry, e.lines)
	}
	// A transaction with no rows in the Valuation Detail keeps its line.
	if e := byID["9"]; e.entry["memo"] != "QuickBooks Check 18 [QB 9]" || e.lines[1]["account"] != testStockAsset {
		t.Errorf("the entry of Check 18: %v %v", e.entry, e.lines)
	}
}

func TestPlanHistoryStock_AnEarlierRun(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testStockBlock("1", "02/01/2026", "Check", "10", "100.00"), // row 7
		testStockBlock("2", "02/02/2026", "Check", "11", "10.00"),  // row 11
		testStockBlock("3", "02/03/2026", "Check", "12", "10.00"),  // row 15
		testStockBlock("4", "02/04/2026", "Check", "13", "10.00"),  // row 19
	)...)
	stock := testStockFile(t,
		[9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "10", "100.00", "", ""}, // row 6
		[9]string{"QBO case Widget", "02/02/2026", "Check", "11", "", "1", "10.00", "", ""},   // row 7
		[9]string{"QBO case Gadget", "02/03/2026", "Check", "12", "", "1", "10.00", "", ""},   // row 8
		[9]string{"QBO case Gadget", "02/04/2026", "Check", "13", "", "1", "10.00", "", ""},   // row 9
	)
	snap := testStockSnapshot()
	snap.Accounts = append(snap.Accounts, api.SnapshotAccount{ID: "snapclear000001", FullName: api.ClearingInventoryName, Type: "other_current_asset", DetailType: "other_current_asset"})
	snap.HistoryEntries = []api.HistoryEntryRef{
		{ID: "snapentry000001", Number: "JE-1", Memo: "QuickBooks Check 10 [QB 1 stock]", Status: "posted"},
		{ID: "snapentry000002", Number: "JE-2", Memo: "QuickBooks Check 11 [QB 2 stock]", Status: "posted"},
		{ID: "snapentry000003", Number: "JE-3", Memo: "QuickBooks Check 12 [QB 3]", Status: "posted"},
	}
	snap.HistoryAdjustments = []api.HistoryEntryRef{
		{ID: "snapadjust00001", Number: "IA-1", Memo: "QuickBooks Check 10 [QB 1]", Status: "posted"},
		{ID: "snapadjust00002", Memo: "QuickBooks Check 11 [QB 2]", Status: "draft"},
	}
	resp := testPlanHistory(t, snap, journal, stock)
	k := testKind(t, resp, api.KindInventoryHistory)
	testStatus(t, k, 6, api.StatusSkipped, reasonExists)
	testStatus(t, k, 7, api.StatusReady, "")
	testStatus(t, k, 8, api.StatusError, "The transaction Check 12 has an error in the Journal: Void the entry JE-3 in Books, then import again.")
	testStatus(t, k, 9, api.StatusError, "Row 8 of the same item has an error.")
	if got := testRow(t, k, 7).Detail; !strings.HasSuffix(got, detailStockEarlierRun) {
		t.Errorf("row 7: detail %q", got)
	}
	testStatus(t, testKind(t, resp, api.KindHistory), 19, api.StatusError, "Row 9 of the Inventory history file has an error.")
	if got := testAdjustments(t, resp); len(got) != 0 {
		t.Errorf("%d adjustments created, want none", len(got))
	}
	if posts := testPosts(resp, api.KindInventoryHistory); len(posts) != 1 || posts[0] != "snapadjust00002 "+postedAdjustmentBody {
		t.Errorf("posts: %q, want the draft of the earlier run", posts)
	}
	if id := testClearingID(t, resp, api.ClearingInventoryName); id != "" {
		t.Errorf("the plan makes a clearing account that Books has: %s", id)
	}
}

func TestPlanHistoryStock_AKeyOfMoreThan500Lines(t *testing.T) {
	rows := make([][9]string, 501)
	for i := range rows {
		rows[i] = [9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "1", "1.00", "", ""}
	}
	journal := testJournal(t, testStockBlock("1", "02/01/2026", "Check", "10", "501.00")...)
	snap := testStockSnapshot()
	resp := testPlanHistory(t, snap, journal, testStockFile(t, rows...))
	adjustments := testAdjustments(t, resp)
	if len(adjustments) != 2 || len(adjustments[0].lines) != 500 || len(adjustments[1].lines) != 1 {
		t.Fatalf("%d adjustments, want 2 of 500 and 1 lines", len(adjustments))
	}
	if a, b := adjustments[0].body["memo"], adjustments[1].body["memo"]; a != "QuickBooks Check 10 [QB 1]" || b != "QuickBooks Check 10 [QB 1/2]" {
		t.Errorf("memos %q and %q", a, b)
	}
	if id, _, _, ok := historyTail("QuickBooks Check 10 [QB 1/2]"); !ok || id != "1/2" {
		t.Errorf("the tail of the second part reads as %q, %v", id, ok)
	}
	// The first adjustment is in Books: the next run writes only the second.
	snap.HistoryAdjustments = []api.HistoryEntryRef{{ID: "snapadjust00001", Number: "IA-1", Memo: "QuickBooks Check 10 [QB 1]", Status: "posted"}}
	resp = testPlanHistory(t, snap, journal, testStockFile(t, rows...))
	k := testKind(t, resp, api.KindInventoryHistory)
	if got := testCounts(k); got["skipped: "+reasonExists] != 500 || got["ready: "] != 1 {
		t.Errorf("rows of the second run: %v", got)
	}
	if got := testAdjustments(t, resp); len(got) != 1 || got[0].body["memo"] != "QuickBooks Check 10 [QB 1/2]" {
		t.Errorf("adjustments of the second run: %+v", got)
	}
}

func TestPlanHistoryStock_ADraftAndAPostedAdjustmentOfOneTail(t *testing.T) {
	rows := [][9]string{{"QBO case Widget", "02/01/2026", "Check", "10", "", "1", "1.00", "", ""}}
	journal := testJournal(t, testStockBlock("1", "02/01/2026", "Check", "10", "1.00")...)
	snap := testStockSnapshot()
	// The draft comes first: the posted adjustment still wins, or the plan posts a second copy.
	snap.HistoryAdjustments = []api.HistoryEntryRef{
		{ID: "snapadjustdraft", Memo: "QuickBooks Check 10 [QB 1]", Status: "draft"},
		{ID: "snapadjustpost1", Number: "IA-1", Memo: "QuickBooks Check 10 [QB 1]", Status: "posted"},
	}
	resp := testPlanHistory(t, snap, journal, testStockFile(t, rows...))
	k := testKind(t, resp, api.KindInventoryHistory)
	if got := testCounts(k); got["skipped: "+reasonExists] != 1 {
		t.Errorf("rows: %v, want one skipped as existing", got)
	}
	if posts := testPosts(resp, api.KindInventoryHistory); len(posts) != 0 {
		t.Errorf("posts: %q, want none", posts)
	}
}

func TestPlanHistoryStock_ValueOnlyAndSkippedRows(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testStockBlock("1", "02/01/2026", "Check", "10", "100.00"), // row 7
		testStockBlock("2", "02/02/2026", "Check", "11", "10.00"),  // row 11
		testStockBlock("3", "02/03/2026", "Check", "12", "7.00"),   // row 15
		testStockBlock("4", "02/04/2026", "Check", "13", "5.00"),   // row 19
	)...)
	stock := testStockFile(t,
		[9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "10", "100.00", "", ""}, // row 6
		[9]string{"QBO case Widget", "02/02/2026", "Check", "11", "", "0", "10.00", "", ""},   // row 7: only the value changes
		[9]string{"QBO case Gadget", "02/03/2026", "Check", "12", "", "0", "0.00", "", ""},    // row 8
		[9]string{"QBO case Gadget", "02/04/2026", "Check", "13", "", "0", "", "", ""},        // row 9
		[9]string{"QBO case Nothing", "02/04/2026", "Check", "13", "", "1", "5.00", "", ""},   // row 10
	)
	resp := testPlanHistory(t, testStockSnapshot(), journal, stock)
	k := testKind(t, resp, api.KindInventoryHistory)
	testStatus(t, k, 7, api.StatusReady, "")
	testStatus(t, k, 8, api.StatusSkipped, reasonNoChange)
	testStatus(t, k, 9, api.StatusSkipped, reasonNoChange)
	adjustments := testAdjustments(t, resp)
	if len(adjustments) != 2 {
		t.Fatalf("%d adjustments, want 2", len(adjustments))
	}
	if l := adjustments[1].lines[0]; l["quantity"] != float64(0) || l["value"] != float64(1000) || l["value_given"] != true {
		t.Errorf("the line that changes only the value: %v", l)
	}
	h := testKind(t, resp, api.KindHistory)
	// The rows of Check 12 have no cost and the Journal has 7.00: the sums differ.
	testStatus(t, h, 15, api.StatusError, "The Inventory history file has an error for this transaction: The Journal gives 7.00 on the inventory asset accounts for this transaction, and the Inventory Valuation Detail gives 0.00.")
	// The entry names the row with the Error, not the first row of the key.
	testStatus(t, h, 19, api.StatusError, "Row 10 of the Inventory history file has an error.")
}

func TestPlanHistoryStock_TheCloseDate(t *testing.T) {
	journal := testJournal(t, testStockBlock("1", "02/01/2026", "Check", "10", "100.00")...)
	stock := testStockFile(t, [9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "10", "100.00", "", ""})
	snap := testStockSnapshot()
	snap.CloseDate = "2026-02-01"
	snap.HistoryEntries = []api.HistoryEntryRef{{ID: "snapentry000001", Number: "JE-1", Memo: "QuickBooks Check 10 [QB 1 stock]", Status: "posted"}}
	resp := testPlanHistory(t, snap, journal, stock)
	testStatus(t, testKind(t, resp, api.KindInventoryHistory), 6, api.StatusError, fmt.Sprintf(msgClosedF, "2026-02-01"))
	testStatus(t, testKind(t, resp, api.KindHistory), 7, api.StatusSkipped, reasonExists)
	if got := testWrites(resp, api.KindInventoryHistory); len(got) != 0 {
		t.Errorf("%d inventory history writes, want none", len(got))
	}
}

func TestPlanHistoryStock_AClearingAccountThatCannotBeUsed(t *testing.T) {
	journal := testJournal(t, testStockBlock("1", "02/01/2026", "Check", "10", "100.00")...)
	stock := testStockFile(t, [9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "10", "100.00", "", ""})
	snap := testStockSnapshot()
	snap.Accounts = append(snap.Accounts, api.SnapshotAccount{ID: "snapclear000001", FullName: api.ClearingInventoryName, Type: "other_current_asset", DetailType: "other_current_asset", Inactive: true})
	resp := testPlanHistory(t, snap, journal, stock)
	testStatus(t, testKind(t, resp, api.KindInventoryHistory), 6, api.StatusError, "QuickBooks inventory clearing is inactive in Books.")
	testStatus(t, testKind(t, resp, api.KindHistory), 7, api.StatusError, "Row 6 of the Inventory history file has an error.")
	if got := len(testWrites(resp, api.KindInventoryHistory)) + len(testWrites(resp, api.KindHistory)); got != 0 {
		t.Errorf("%d writes, want none", got)
	}
}

// testDesktopItemRows is one item of a Desktop Inventory Valuation Detail.
// Each row is: Type, Date, Name, Num, Qty, On Hand, Asset Value.
type testDesktopItemRows struct {
	item string
	rows [][7]string
}

// testDesktopStockFile is a Desktop Inventory Valuation Detail in the columns
// of desktop-inventory-valuation-detail.csv: the group row Inventory, then
// each item as a group row with its rows and its total row. The header is
// file row 1 and the Inventory row file row 2.
func testDesktopStockFile(t *testing.T, items ...testDesktopItemRows) File {
	t.Helper()
	all := [][]string{
		{"", "Type", "Date", "Name", "Num", "Qty", "Cost", "On Hand", "U/M", "Avg Cost", "Asset Value"},
		{"Inventory", "", "", "", "", "", "", "", "", "", ""},
	}
	for _, item := range items {
		all = append(all, []string{item.item, "", "", "", "", "", "", "", "", "", ""})
		for _, r := range item.rows {
			all = append(all, []string{"", r[0], r[1], r[2], r[3], r[4], "", r[5], "ea", "", r[6]})
		}
		all = append(all, []string{"Total " + item.item, "", "", "", "", "", "", "", "", "", ""})
	}
	all = append(all,
		[]string{"Total Inventory", "", "", "", "", "", "", "", "", "", ""},
		[]string{"TOTAL", "", "", "", "", "", "", "", "", "", ""})
	f := testFile(t, api.KindInventoryHistory, "case-valuation-detail.csv", testCSV(t, all...), nil)
	f.DateFormat = api.FormatMDY
	return f
}

// testDesktopJournal is a Desktop Journal. Each line is: Trans #, Type,
// Date, Num, Name, Memo, Account, Debit, Credit; a block is the lines of one
// transaction, the first with the Trans #. The helper adds the header and the
// total row of each block.
func testDesktopJournal(t *testing.T, blocks ...[][9]string) File {
	t.Helper()
	all := [][]string{{"Trans #", "Type", "Date", "Num", "Name", "Memo", "Account", "Debit", "Credit"}}
	for _, block := range blocks {
		var debit, credit int64
		for _, line := range block {
			all = append(all, line[:])
			d, _ := ParseCents(line[7])
			c, _ := ParseCents(line[8])
			debit, credit = debit+d, credit+c
		}
		all = append(all, []string{"", "", "", "", "", "", "", centsText(debit), centsText(credit)})
	}
	f := testFile(t, api.KindHistory, "case-desktop-journal.csv", testCSV(t, all...), nil)
	f.DateFormat = api.FormatMDY
	return f
}

// testDesktopStockRows reads a Desktop Valuation Detail into stock rows with
// their quantities, by item text.
func testDesktopStockRows(t *testing.T, f File) (sheet, map[string][]*stockRow) {
	t.Helper()
	s, err := readSheet(f)
	if err != nil {
		t.Fatal(err)
	}
	items := map[string][]*stockRow{}
	for _, row := range s.table.Rows {
		hundredths, problem := stockHundredths(s.cell(row, "quantity"))
		if problem != "" {
			t.Fatalf("row %d: %s", row.Number, problem)
		}
		items[row.Cells[0]] = append(items[row.Cells[0]], &stockRow{row: row, label: row.Cells[0], hundredths: hundredths})
	}
	return s, items
}

func TestDesktopRowValues(t *testing.T) {
	s, items := testDesktopStockRows(t, testDesktopStockFile(t,
		testDesktopItemRows{"Alpha", [][7]string{
			{"Bill", "02/01/2026", "Vend A", "1", "10", "10", "100.00"},
			{"Bill", "02/02/2026", "Vend A", "2", "15", "25", "250.00"},
			{"Sales Receipt", "02/03/2026", "Cust A", "3", "-6", "19", "190.00"},
		}},
		testDesktopItemRows{"Beta", [][7]string{
			{"Bill", "02/01/2026", "Vend A", "1", "5", "12", "60.00"},
			{"Bill", "02/02/2026", "Vend A", "2", "1", "13", "65.00"},
		}},
		testDesktopItemRows{"Gamma", [][7]string{
			{"Bill", "02/01/2026", "Vend A", "1", "2", "2", "20.00"},
			{"Bill", "02/02/2026", "Vend A", "2", "1", "3", "abc"},
			{"Bill", "02/03/2026", "Vend A", "3", "1", "4", "42.00"},
		}},
		testDesktopItemRows{"Delta", [][7]string{
			{"Bill", "02/01/2026", "Vend A", "1", "3", "3", "30.00"},
		}},
	))
	for _, item := range []string{"Alpha", "Beta", "Gamma"} {
		desktopRowValues(s, items[item])
	}
	check := func(item string, values []int64, problems [][]string) {
		t.Helper()
		for i, st := range items[item] {
			if st.value != values[i] || !slices.Equal(st.problems, problems[i]) {
				t.Errorf("%s row %d: value %d, problems %q; want %d, %q", item, i, st.value, st.problems, values[i], problems[i])
			}
		}
	}
	check("Alpha", []int64{10000, 15000, -6000}, [][]string{nil, nil, nil})
	notFirst := []string{"The Inventory Valuation Detail does not start at the first transaction of Beta: export it with all dates."}
	check("Beta", []int64{6000, 500}, [][]string{notFirst, notFirst})
	check("Gamma", []int64{2000, 0, 2200}, [][]string{nil, {"Asset Value is not an amount."}, nil})
	check("Delta", []int64{0}, [][]string{nil})
}

// planProducts reads the Inventory history once, also for a run with no
// products file and no Inventory value file.
func TestPlanProducts_StockIsReadOnce(t *testing.T) {
	journal := testJournal(t, testStockBlock("1", "02/01/2026", "Check", "10", "100.00")...)
	stock := testStockFile(t, [9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "10", "100.00", "", ""})
	for _, c := range []struct {
		name    string
		history bool
		files   []File
		want    int
	}{
		{"history on with a Journal", true, []File{journal, stock}, 1},
		{"history off", false, []File{journal, stock}, -1},
		{"no Journal", true, []File{stock}, -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got *historyStock
			testProbe(t, func(r *run) { got = r.stock })
			if c.history {
				testPlanHistory(t, testStockSnapshot(), c.files...)
			} else {
				testPlan(t, testStockSnapshot(), c.files...)
			}
			switch {
			case c.want < 0 && got != nil:
				t.Errorf("r.stock = %+v, want nil", got)
			case c.want >= 0 && (got == nil || len(got.rows) != c.want || got.rows[0].product != testWidget):
				t.Errorf("r.stock = %+v, want %d row of %s", got, c.want, testWidget)
			}
		})
	}
}

const (
	testDesktopWidget  = "snapdwidget0001"
	testDesktopStock   = "snapdstock00001"
	testDesktopPayable = "snapdpay0000001"
)

// testDesktopStockSnapshot is testStockSnapshot with the accounts, the vendor
// and the Inventory item that the Desktop stock cases name.
func testDesktopStockSnapshot() api.Snapshot {
	snap := testStockSnapshot()
	snap.Accounts = append(snap.Accounts,
		api.SnapshotAccount{ID: testDesktopStock, FullName: "Stock asset", Type: "other_current_asset", DetailType: "inventory"},
		api.SnapshotAccount{ID: testDesktopPayable, FullName: "Payables", Type: "accounts_payable", DetailType: "accounts_payable"})
	snap.Vendors = append(snap.Vendors, api.SnapshotVendor{ID: "snapdvenda00001", DisplayName: "Vend A"})
	snap.Products = append(snap.Products, api.SnapshotProduct{ID: testDesktopWidget, Name: "Widget", Type: "inventory"})
	return snap
}

// testDesktopBill is a Desktop Journal of one Bill 7 of Vend A on 02/01/2026
// that buys 100.00 of stock.
func testDesktopBill(t *testing.T) File {
	t.Helper()
	return testDesktopJournal(t, [][9]string{
		{"201", "Bill", "02/01/2026", "7", "Vend A", "", "Payables", "", "100.00"},
		{"", "", "", "", "Vend A", "", "Stock asset", "100.00", ""},
	})
}

func TestPlanDesktopStock_Rows(t *testing.T) {
	stock := testDesktopStockFile(t, testDesktopItemRows{"Widget", [][7]string{
		{"Bill", "02/01/2026", "Vend A", "7", "10", "10", "100.00"}, // row 4
	}})
	resp := testPlanHistory(t, testDesktopStockSnapshot(), testDesktopBill(t), stock)
	k := testKind(t, resp, api.KindInventoryHistory)
	testStatus(t, k, 4, api.StatusReady, "")
	if got, want := testRow(t, k, 4).Detail, fmt.Sprintf(detailStockF, "2026-02-01", "10", "100.00"); got != want {
		t.Errorf("row 4: detail %q, want %q", got, want)
	}
	adjustments := testAdjustments(t, resp)
	if len(adjustments) != 1 || len(adjustments[0].lines) != 1 {
		t.Fatalf("adjustments: %+v, want one of one line", adjustments)
	}
	if l := adjustments[0].lines[0]; l["product"] != testDesktopWidget || l["quantity"] != float64(10) || l["value"] != float64(10000) {
		t.Errorf("the line: %v", l)
	}
	clearing := testClearingID(t, resp, api.ClearingInventoryName)
	entries := testHistoryEntries(t, resp)
	if clearing == "" || len(entries) != 1 {
		t.Fatalf("clearing account %q and %d entries, want one and 1", clearing, len(entries))
	}
	moved := false
	for _, line := range entries[0].lines {
		if line["account"] == testDesktopStock {
			t.Errorf("the entry keeps a line on the inventory asset account: %v", line)
		}
		moved = moved || (line["account"] == clearing && line["debit"] == float64(10000))
	}
	if !moved {
		t.Errorf("the entry has no clearing line of 100.00: %v", entries[0].lines)
	}
}

// A Desktop row finds its item by the report text (spec 5.1): a Books
// product by the text before the last " (".
func TestPlanDesktopStock_ItemByReportText(t *testing.T) {
	stock := testDesktopStockFile(t,
		testDesktopItemRows{"Widget (BLUE WIDGET)", [][7]string{
			{"Bill", "02/01/2026", "Vend A", "7", "10", "10", "100.00"}, // row 4
		}},
		testDesktopItemRows{"Nope", [][7]string{
			{"Bill", "02/01/2026", "Vend A", "8", "1", "1", "1.00"}, // row 7
			{"Bill", "02/02/2026", "Vend A", "9", "1", "2", "2.00"}, // row 8
		}})
	var rows []*stockRow
	testProbe(t, func(r *run) { rows = r.stock.rows })
	resp := testPlanHistory(t, testDesktopStockSnapshot(), testDesktopBill(t), stock)
	if len(rows) != 3 || rows[0].product != testDesktopWidget {
		t.Fatalf("rows: %+v; want 3, the first of %s", rows, testDesktopWidget)
	}
	k := testKind(t, resp, api.KindInventoryHistory)
	for _, row := range []int{7, 8} {
		testStatus(t, k, row, api.StatusError, "No Inventory item named Nope.")
	}
	testStatus(t, k, 4, api.StatusReady, "")
}

// The history planner matches the stock that planProducts read: when the run's
// stock has no keys before the history is planned, nothing of the file is
// matched, and so no adjustment is written. A planner that read the file
// again would write the adjustment of the 10 units.
func TestPlanHistoryStock_UsesTheStockOfTheRun(t *testing.T) {
	stock := testDesktopStockFile(t, testDesktopItemRows{"Widget", [][7]string{
		{"Bill", "02/01/2026", "Vend A", "7", "10", "10", "100.00"},
	}})
	saved := planLater
	planLater = append([]func(r *run){func(r *run) {
		if r.stock == nil || len(r.stock.keys) != 1 {
			t.Errorf("r.stock = %+v, want one key", r.stock)
			return
		}
		r.stock = &historyStock{rows: r.stock.rows}
	}}, saved...)
	t.Cleanup(func() { planLater = saved })
	resp := testPlanHistory(t, testDesktopStockSnapshot(), testDesktopBill(t), stock)
	if got := testAdjustments(t, resp); len(got) != 0 {
		t.Errorf("%d adjustments, want none: the file was read again", len(got))
	}
}

// Two item groups of one report that find the same product would count its
// stock two times: every row of the second group is an Error.
func TestPlanDesktopStock_TwoGroupsOfOneProduct(t *testing.T) {
	stock := testDesktopStockFile(t,
		testDesktopItemRows{"Widget", [][7]string{
			{"Bill", "02/01/2026", "Vend A", "7", "10", "10", "100.00"}, // row 4
		}},
		testDesktopItemRows{"Widget (BLUE WIDGET)", [][7]string{
			{"Bill", "02/01/2026", "Vend A", "8", "10", "10", "100.00"}, // row 7
			{"Bill", "02/02/2026", "Vend A", "9", "5", "15", "150.00"},  // row 8
		}})
	resp := testPlanHistory(t, testDesktopStockSnapshot(), testDesktopBill(t), stock)
	k := testKind(t, resp, api.KindInventoryHistory)
	testStatus(t, k, 4, api.StatusReady, "")
	for _, row := range []int{7, 8} {
		testStatus(t, k, row, api.StatusError, fmt.Sprintf(msgStockItemTwiceF, "Widget"))
	}
}

func TestPlanDesktopStock_NotFirstRow(t *testing.T) {
	stock := testDesktopStockFile(t, testDesktopItemRows{"Widget", [][7]string{
		{"Bill", "02/01/2026", "Vend A", "7", "5", "12", "50.00"}, // row 4
		{"Bill", "12/01/2026", "Vend A", "9", "1", "13", "60.00"}, // row 5: after the Starting date
	}})
	resp := testPlanHistory(t, testDesktopStockSnapshot(), testDesktopBill(t), stock)
	k := testKind(t, resp, api.KindInventoryHistory)
	testStatus(t, k, 4, api.StatusError, "The Inventory Valuation Detail does not start at the first transaction of Widget: export it with all dates.")
	testStatus(t, k, 5, api.StatusSkipped, reasonAfterStart)
}

func TestPlanHistoryStock_TwoItemsDisagreeOnTheOrderOfADay(t *testing.T) {
	journal := testJournal(t, testBlocks(
		testStockBlock("1", "02/01/2026", "Check", "10", "100.00"), // row 7
		testStockBlock("2", "02/01/2026", "Check", "11", "100.00"), // row 11
	)...)
	stock := testStockFile(t,
		[9]string{"QBO case Widget", "02/01/2026", "Check", "10", "", "5", "50.00", "", ""}, // row 6
		[9]string{"QBO case Widget", "02/01/2026", "Check", "11", "", "5", "50.00", "", ""}, // row 7
		[9]string{"QBO case Gadget", "02/01/2026", "Check", "11", "", "5", "50.00", "", ""}, // row 8
		[9]string{"QBO case Gadget", "02/01/2026", "Check", "10", "", "5", "50.00", "", ""}, // row 9
	)
	resp := testPlanHistory(t, testStockSnapshot(), journal, stock)
	k := testKind(t, resp, api.KindInventoryHistory)
	for row := 6; row <= 9; row++ {
		testStatus(t, k, row, api.StatusError, msgStockDayOrder)
	}
	h := testKind(t, resp, api.KindHistory)
	testStatus(t, h, 7, api.StatusError, "Row 6 of the Inventory history file has an error.")
	testStatus(t, h, 11, api.StatusError, "Row 7 of the Inventory history file has an error.")
	if got := len(testWrites(resp, api.KindInventoryHistory)) + len(testWrites(resp, api.KindHistory)); got != 0 {
		t.Errorf("%d writes, want none", got)
	}
}

// The case files of an item that the Desktop Inventory Valuation Detail does
// not show (tests/fixtures/qbd-cases): Hidden and Broken are inactive, Shown
// and Other are in the Detail, and Other's purchase description is the name
// Inactive case Hidden.
const (
	testInactiveLists   = "case-inactive-lists.iif"
	testInactiveJournal = "case-inactive-journal.csv"
	testInactiveDetail  = "case-inactive-detail.csv"
	testInactiveSummary = "case-inactive-summary.csv"
	// testInactiveLineAsset is the Inventory Asset line of the lists file.
	testInactiveLineAsset = 4
)

// The rows of the case files: the first row of each Journal transaction, and
// the rows of the Detail.
const (
	testInactiveRowAdjust    = 2
	testInactiveRowBill      = 7
	testInactiveRowLater     = 11
	testInactiveRowOther     = 4
	testInactiveRowShown     = 7
	testInactiveRowShownBill = 8
	// testInactiveRowTwin is the Detail row that TestInactiveItem_SameLeafUnderOtherParent
	// adds, of Parent A's Inactive case Twin.
	testInactiveRowTwin = 12
)

// testInactiveCase is the four case files, with the lists file text and the
// Journal text given (the case files' own for "").
func testInactiveCase(t *testing.T, lists, journal string) []File {
	t.Helper()
	return testInactiveCaseFiles(t, lists, journal, "", "")
}

// testInactiveCaseFiles is the four case files, with the text of each given
// (the case file's own for "").
func testInactiveCaseFiles(t *testing.T, lists, journal, detail, summary string) []File {
	t.Helper()
	own := func(text, name string) string {
		if text == "" {
			return string(fileBytes(t, testDesktopCasesDir, name))
		}
		return text
	}
	files := []File{testListsFile(testInactiveLists, []byte(own(lists, testInactiveLists)))}
	for _, c := range []struct{ kind, name, data string }{
		{api.KindHistory, testInactiveJournal, own(journal, testInactiveJournal)},
		{api.KindInventory, testInactiveSummary, own(summary, testInactiveSummary)},
		{api.KindInventoryHistory, testInactiveDetail, own(detail, testInactiveDetail)},
	} {
		f := testFile(t, c.kind, c.name, []byte(c.data), nil)
		f.DateFormat = api.FormatMDY
		files = append(files, f)
	}
	return files
}

// testLinesOn is the debit less the credit of each line of the entry on the
// account, in line order.
func testLinesOn(t *testing.T, e testEntry, account string) []int64 {
	t.Helper()
	var out []int64
	for _, l := range e.lines {
		if l["account"] == account {
			out = append(out, testCents(t, l, "debit")-testCents(t, l, "credit"))
		}
	}
	return out
}

// Spec 7.8, rule B as changed: the Journal lines of an item that the Detail
// does not show stay on the inventory asset account, and the key compares
// without them.
func TestInactiveItem_LinesStayOnTheAssetAccount(t *testing.T) {
	resp := testPlanDH(t, api.Snapshot{}, testInactiveCase(t, "", "")...)
	stock := testKind(t, resp, api.KindInventoryHistory)
	for _, row := range []int{testInactiveRowOther, testInactiveRowShown, testInactiveRowShownBill} {
		testStatus(t, stock, row, api.StatusReady, "")
	}
	history := testKind(t, resp, api.KindHistory)
	for _, row := range []int{testInactiveRowAdjust, testInactiveRowBill, testInactiveRowLater} {
		testStatus(t, history, row, api.StatusReady, "")
	}

	adjustments := testAdjustments(t, resp)
	if len(adjustments) != 2 {
		t.Fatalf("adjustments: %+v, want two", adjustments)
	}
	for i, want := range [][]int64{{1000, 4000}, {3000}} {
		var got []int64
		for _, l := range adjustments[i].lines {
			got = append(got, testCents(t, l, "value"))
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("adjustment %d: values %v, want only the Detail rows %v", i+1, got, want)
		}
	}

	asset := testWriteID(t, resp, api.KindAccounts, testInactiveLineAsset)
	clearing := testClearingID(t, resp, api.ClearingInventoryName)
	entries := testEntriesByTail(t, resp)
	for _, c := range []struct {
		tail             string
		onAsset, cleared []int64
	}{
		{"301", []int64{5200}, []int64{4000, 1000}},
		{"302", []int64{5400}, []int64{3000}},
		{"303", []int64{-1000}, nil},
	} {
		e := testEntryOf(t, entries, c.tail, 2)
		if got := testLinesOn(t, e, asset); !slices.Equal(got, c.onAsset) {
			t.Errorf("entry %s: %v on the inventory asset account, want %v", c.tail, got, c.onAsset)
		}
		if got := testLinesOn(t, e, clearing); !slices.Equal(got, c.cleared) {
			t.Errorf("entry %s: %v on the clearing account, want %v", c.tail, got, c.cleared)
		}
	}
}

// Each item whose lines a key leaves on the inventory asset account has one
// note with the sum of those lines. The -10.00 of Inactive case Hidden is in
// a transaction of no key of the Detail: it adds nothing.
func TestInactiveItem_Notes(t *testing.T) {
	resp := testPlanDH(t, api.Snapshot{}, testInactiveCase(t, "", "")...)
	prefix, _, _ := strings.Cut(noteInactiveItemF, "%s")
	var got []string
	for _, n := range resp.Notes {
		if strings.HasPrefix(n, prefix) {
			got = append(got, n)
		}
	}
	want := []string{
		fmt.Sprintf(noteInactiveItemF, "Inactive case Hidden", "52.00"),
		fmt.Sprintf(noteInactiveItemF, "Inactive case Broken", "54.00"),
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("notes %q, want %q, each once", got, want)
	}
}

// Spec 7.8 has one note for each item that the Detail does not show, also
// when the key of its lines is an Error after the match (here the close date):
// the user must learn of the item before the transaction comes in.
func TestInactiveItem_NotesOfAKeyWithAnError(t *testing.T) {
	resp := testPlanDH(t, api.Snapshot{CloseDate: "2026-11-05"}, testInactiveCase(t, "", "")...)
	stock := testKind(t, resp, api.KindInventoryHistory)
	for _, row := range []int{testInactiveRowOther, testInactiveRowShown, testInactiveRowShownBill} {
		testStatus(t, stock, row, api.StatusError, fmt.Sprintf(msgClosedF, "2026-11-05"))
	}
	for _, note := range []string{
		fmt.Sprintf(noteInactiveItemF, "Inactive case Hidden", "52.00"),
		fmt.Sprintf(noteInactiveItemF, "Inactive case Broken", "54.00"),
	} {
		if !slices.Contains(resp.Notes, note) {
			t.Errorf("notes %q, want %q", resp.Notes, note)
		}
	}
}

// journalItemOf takes the name before the descriptions, leaves a shown item
// out, and names no item when a step finds two.
func TestInactiveItem_NameBeforeDescription(t *testing.T) {
	item := func(name, desc, purchaseDesc string) string {
		return strings.Join([]string{"INVITEM", name, "9", "INVENTORY", desc, purchaseDesc, "Inactive case Sales", "Inventory Asset", "", "0", "0.00", "12.00", "10.00", "Y"}, "\t")
	}
	lists := string(fileBytes(t, testDesktopCasesDir, testInactiveLists)) + strings.Join([]string{
		item("Inactive case Twin A", "", "Inactive case Twin"),
		item("Inactive case Twin B", "", "Inactive case Twin"),
		item("Inactive case Lone", "Inactive case Lone text", ""),
		item("Inactive case Shadow", "", "Inactive case Lone"),
	}, "\n") + "\n"
	journal := strings.Replace(string(fileBytes(t, testDesktopCasesDir, testInactiveJournal)),
		"Inactive case Hidden Opening balance", "Inactive case Twin Opening balance", 1)

	type answer struct {
		name string
		ok   bool
	}
	shown := map[string]bool{}
	got := map[string]answer{}
	memos := []string{"Inactive case Hidden", "Inactive case Lone", "Inactive case Lone text", "Inactive case Twin", "Inactive case Other", "Inactive case Shown Inventory Adjustment"}
	testProbe(t, func(r *run) {
		ids := r.stock.shownItems()
		for _, item := range r.inventoryListItems() {
			if ids[item.id] {
				shown[item.name] = true
			}
		}
		for _, memo := range memos {
			name, ok := r.journalItemOf(memo, ids)
			got[memo] = answer{name, ok}
		}
	})
	resp := testPlanDH(t, api.Snapshot{}, testInactiveCase(t, lists, journal)...)

	if want := map[string]bool{"Inactive case Shown": true, "Inactive case Other": true}; !maps.Equal(shown, want) {
		t.Errorf("shown items %v, want %v", shown, want)
	}
	want := map[string]answer{
		// By the name, though it is the purchase description of the shown
		// item Inactive case Other.
		"Inactive case Hidden": {"Inactive case Hidden", true},
		// By the name, before the purchase description of Inactive case Shadow.
		"Inactive case Lone":      {"Inactive case Lone", true},
		"Inactive case Lone text": {"Inactive case Lone", true},
		// The purchase description of two items.
		"Inactive case Twin": {"", false},
		// Shown in the Detail.
		"Inactive case Other":                      {"", false},
		"Inactive case Shown Inventory Adjustment": {"", false},
	}
	if !maps.Equal(got, want) {
		t.Errorf("journalItemOf:\n got %v\nwant %v", got, want)
	}
	stock := testKind(t, resp, api.KindInventoryHistory)
	testStatus(t, stock, testInactiveRowOther, api.StatusError, fmt.Sprintf(msgStockSumsF, "102.00", "50.00"))
}

// An item is shown when a Detail row was matched to it, not when a Detail
// label is its last level: of two items Inactive case Twin under different
// parents, the Detail shows only the one under Parent A, so the Journal line
// of the one under Parent B stays on the inventory asset account.
func TestInactiveItem_SameLeafUnderOtherParent(t *testing.T) {
	item := func(name, quantity, value, hidden string) string {
		return strings.Join([]string{"INVITEM", name, "9", "INVENTORY", "", "", "Inactive case Sales", "Inventory Asset", "", quantity, value, "12.00", "10.00", hidden}, "\t")
	}
	lists := string(fileBytes(t, testDesktopCasesDir, testInactiveLists)) + strings.Join([]string{
		item("Inactive case Parent A", "0", "0.00", "N"),
		item("Inactive case Parent A:Inactive case Twin", "2", "20.00", "N"),
		item("Inactive case Parent B", "0", "0.00", "N"),
		item("Inactive case Parent B:Inactive case Twin", "0", "0.00", "Y"),
	}, "\n") + "\n"
	journal := strings.Replace(string(fileBytes(t, testDesktopCasesDir, testInactiveJournal)), `"TOTAL",,,,,,,196.00,196.00`, strings.Join([]string{
		`"304","Inventory Adjust","11/03/2026",,,"Inactive case Parent A:Inactive case Twin Inventory Adjustment","1300 · Inventory Asset",20.00,""`,
		`,,,,,"Inactive case Parent B:Inactive case Twin Opening balance","1300 · Inventory Asset",36.00,""`,
		`,,,,,"Inactive case count","3000 · Opening Balance Equity","",56.00`,
		`,,,,,,,56.00,56.00`,
		`"TOTAL",,,,,,,252.00,252.00`,
	}, "\n"), 1)
	detail := strings.Replace(string(fileBytes(t, testDesktopCasesDir, testInactiveDetail)), `"Total Inventory",,,,,,,8.00,"ea",,80.00
"TOTAL",,,,,,,8.00,"ea",,80.00`, strings.Join([]string{
		`"Inactive case Parent A",,,,,,,"",,,""`,
		`"Inactive case Twin",,,,,,,"",,,""`,
		`,"Inventory Adjust","11/03/2026",,,2,"",2,"ea",10.00,20.00`,
		`"Total Inactive case Twin",,,,,,,2.00,"ea",,20.00`,
		`"Total Inactive case Parent A",,,,,,,2.00,"ea",,20.00`,
		`"Total Inventory",,,,,,,10.00,"ea",,100.00`,
		`"TOTAL",,,,,,,10.00,"ea",,100.00`,
	}, "\n"), 1)
	summary := strings.Replace(string(fileBytes(t, testDesktopCasesDir, testInactiveSummary)), `"Total Inventory",8,"ea",,80.00,100.0%,,96.00,100.0%
"TOTAL",8,"ea",,80.00,100.0%,,96.00,100.0%`, strings.Join([]string{
		`"Inactive case Parent A",,,,,,,,`,
		`"Inactive case Twin",2,"ea",10.00,20.00,20.0%,12.00,24.00,20.0%`,
		`"Total Inactive case Parent A",2,"ea",,20.00,20.0%,,24.00,20.0%`,
		`"Total Inventory",10,"ea",,100.00,100.0%,,120.00,100.0%`,
		`"TOTAL",10,"ea",,100.00,100.0%,,120.00,100.0%`,
	}, "\n"), 1)

	resp := testPlanDH(t, api.Snapshot{}, testInactiveCaseFiles(t, lists, journal, detail, summary)...)
	stock := testKind(t, resp, api.KindInventoryHistory)
	for _, row := range []int{testInactiveRowOther, testInactiveRowShown, testInactiveRowShownBill, testInactiveRowTwin} {
		testStatus(t, stock, row, api.StatusReady, "")
	}
	asset := testWriteID(t, resp, api.KindAccounts, testInactiveLineAsset)
	clearing := testClearingID(t, resp, api.ClearingInventoryName)
	e := testEntryOf(t, testEntriesByTail(t, resp), "304", 2)
	if got, want := testLinesOn(t, e, asset), []int64{3600}; !slices.Equal(got, want) {
		t.Errorf("entry 304: %v on the inventory asset account, want %v", got, want)
	}
	if got, want := testLinesOn(t, e, clearing), []int64{2000}; !slices.Equal(got, want) {
		t.Errorf("entry 304: %v on the clearing account, want %v", got, want)
	}
	note := fmt.Sprintf(noteInactiveItemF, "Inactive case Parent B:Inactive case Twin", "36.00")
	if !slices.Contains(resp.Notes, note) {
		t.Errorf("notes %q, want %q", resp.Notes, note)
	}
}
