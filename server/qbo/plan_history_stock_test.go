package qbo

import (
	"fmt"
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
	testPlanHistory(t, api.Snapshot{}, append(testHistorySet(t),
		testRealFile(t, api.KindInventoryHistory, "testdrive-inventory-valuation-detail.csv"))...)
	if h == nil || len(h.rows) != 16 || len(h.items) != 4 || len(h.keys) != 6 {
		t.Fatalf("the Valuation Detail reads as %+v; want 16 rows, 4 items, 6 keys", h)
	}
	var total int64
	for _, st := range h.rows {
		total += st.value
		if st.status != "" || st.product == "" || st.day != "2026-11-03" {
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
		if k.problem != "" || k.after {
			t.Errorf("key %s: problem %q, after %v", k.title, k.problem, k.after)
		}
		titles[k.order] = k.title
	}
	want := "Inventory Adjust START; Check 75; Invoice 1035; Bill; Invoice 1036; Invoice 1037"
	if got := strings.Join(titles, "; "); got != want {
		t.Errorf("the order of the day: %s; want %s", got, want)
	}
	if st := h.rows[0]; st.name != "Inventory Adjust START · "+st.label || st.detail != fmt.Sprintf("2026-11-03, quantity %s, cost %s.", quantityText(st.hundredths), centsText(st.value)) {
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
		checkStockItem(sheet{}, rows)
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
	r := newRun(api.PlanRequest{Date: testDate}, testCounter(), map[string]sheet{})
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
		return newRun(api.PlanRequest{Date: testDate, Snapshot: snap}, testCounter(), map[string]sheet{})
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
