package qbo

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The plan of the trial balance: the opening balance entry and the income and
// expenses entry.

const (
	testPostedBody     = `{"revision":2,"status":"posted"}`
	testOpeningMemo    = "QuickBooks import: opening balances"
	testIncomeMemo     = "QuickBooks import: income and expenses through " + testDate
	testOBE            = "snapobe00000001"
	testExistsReason   = "Books has opening balances already"
	testIncomeExists   = "the income and expenses entry exists already"
	testNotBrought     = "income and expenses are not brought"
	testEarlierRunText = "Written by an earlier run: the entry is posted now."
)

// testBalanceSheetTypes are the Books types of the opening entry.
var testBalanceSheetTypes = map[string]bool{
	"bank": true, "accounts_receivable": true, "other_current_asset": true, "fixed_asset": true, "other_asset": true,
	"accounts_payable": true, "credit_card": true, "other_current_liability": true, "long_term_liability": true, "equity": true,
}

var (
	testEntryKeys = map[string]bool{"id": true, "date": true, "status": true, "origin": true, "doc_type": true, "memo": true}
	testLineKeys  = map[string]bool{"id": true, "entry": true, "account": true, "debit": true, "credit": true, "position": true}
)

// testBalanceAccounts are Books accounts that the built balance cases name.
var testBalanceAccounts = []api.SnapshotAccount{
	{ID: "snapcheck000001", FullName: "QBO case Checking", Type: "bank", DetailType: "checking"},
	{ID: "snapsaving00001", FullName: "QBO case Savings", Type: "bank", DetailType: "savings"},
	{ID: "snapcard0000001", FullName: "QBO case Card", Type: "credit_card", DetailType: "credit_card"},
	{ID: testOBE, FullName: "QBO case Opening Balance Equity", Type: "equity", DetailType: "opening_balance_equity"},
	{ID: "snapsales000001", FullName: "QBO case Sales", Type: "income", DetailType: "service_income"},
	{ID: "snapfuela000001", FullName: "QBO case Van:Fuel", Type: "expense", DetailType: "auto"},
	{ID: "snapfuelb000001", FullName: "QBO case Truck:Fuel", Type: "expense", DetailType: "auto"},
	{ID: "snapold00000001", FullName: "QBO case Old", Type: "bank", DetailType: "checking", Inactive: true},
}

func testBalanceSnapshot() api.Snapshot {
	return api.Snapshot{Accounts: append([]api.SnapshotAccount{}, testBalanceAccounts...)}
}

// testBalancesFile is a Trial Balance in the layout of
// testdrive-trial-balance.csv; data row i is file row i+6. An asOf of ""
// leaves the as-of title row out (its row is blank). Each row is account,
// debit, credit.
func testBalancesFile(t *testing.T, asOf string, rows ...[3]string) File {
	t.Helper()
	title := []string{""}
	if asOf != "" {
		title = []string{"As of " + asOf}
	}
	all := [][]string{{"QBO case Pool Company"}, {"Trial Balance"}, title, {""}, {"Account Name", "Debit", "Credit"}}
	for _, r := range rows {
		all = append(all, r[:])
	}
	all = append(all, []string{"TOTAL", "", ""})
	return testFile(t, "balances", "case-trial-balance.csv", testCSV(t, all...), nil)
}

// testRealSet is the real set of the checkpoint with the trial balance file
// named.
func testRealSet(t *testing.T, balances string) []File {
	t.Helper()
	return []File{
		testRealFile(t, "accounts", "testdrive-accounts.csv"),
		testRealFile(t, "products", "testdrive-products.csv"),
		testRealFile(t, "inventory", "testdrive-inventory-valuation.xlsx"),
		testRealFile(t, "balances", balances),
	}
}

// testPlanFull is testPlanOn with the income and expenses switch.
func testPlanFull(t *testing.T, date string, incomeAndExpenses bool, snapshot api.Snapshot, files ...File) api.PlanResponse {
	t.Helper()
	req := api.PlanRequest{Date: date, Snapshot: snapshot, IncomeAndExpenses: incomeAndExpenses}
	for _, f := range files {
		req.Files = append(req.Files, api.PlanFile{Kind: f.Kind, Part: f.Name, Mapping: f.Mapping, DateFormat: f.DateFormat})
	}
	resp, err := Planner{NewID: testCounter()}.Plan(req, files)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	return resp
}

// testEntry is one planned journal entry: the group of its creates, the
// group after it, the entry body and the line bodies.
type testEntry struct {
	create, post api.WriteGroup
	id           string
	entry        map[string]any
	lines        []map[string]any
}

// testEntries are the entries the groups of the kind create, each with the
// group that follows its creates.
func testEntries(t *testing.T, resp api.PlanResponse, kind string) []testEntry {
	t.Helper()
	var out []testEntry
	for i, g := range resp.Writes {
		if g.Kind != kind || len(g.Writes) == 0 || g.Writes[0].Collection != "books_journal_entries" || g.Writes[0].Op != api.OpCreate {
			continue
		}
		e := testEntry{create: g, id: g.Writes[0].ID, entry: testBody(t, g.Writes[0])}
		for _, w := range g.Writes[1:] {
			if w.Op != api.OpCreate || w.Collection != "books_journal_lines" {
				t.Fatalf("a write after the entry %s: %s %s, want create books_journal_lines", e.id, w.Op, w.Collection)
			}
			e.lines = append(e.lines, testBody(t, w))
		}
		if i+1 < len(resp.Writes) {
			e.post = resp.Writes[i+1]
		}
		out = append(out, e)
	}
	return out
}

func testOneEntry(t *testing.T, resp api.PlanResponse, kind string) testEntry {
	t.Helper()
	entries := testEntries(t, resp, kind)
	if len(entries) != 1 {
		t.Fatalf("%d %s entries, want 1", len(entries), kind)
	}
	return entries[0]
}

func testCents(t *testing.T, b map[string]any, key string) int64 {
	t.Helper()
	v, has := b[key]
	if !has {
		return 0
	}
	f, ok := v.(float64)
	if !ok || f != float64(int64(f)) {
		t.Fatalf("%s %v is not a whole number of cents: %v", key, v, b)
	}
	return int64(f)
}

// testNet is a line's debit less its credit.
func testNet(t *testing.T, line map[string]any) int64 {
	t.Helper()
	return testCents(t, line, "debit") - testCents(t, line, "credit")
}

// testCheckEntry checks the keys and the balance of an entry, and answers its
// lines by account id.
func testCheckEntry(t *testing.T, e testEntry) map[string]map[string]any {
	t.Helper()
	for _, key := range testKeys(e.entry) {
		if !testEntryKeys[key] {
			t.Errorf("entry %s has the key %q, which Books sets itself", e.id, key)
		}
	}
	if e.entry["id"] != e.id {
		t.Errorf("entry body id %v, want the write id %s", e.entry["id"], e.id)
	}
	byAccount := map[string]map[string]any{}
	var debits, credits int64
	for _, line := range e.lines {
		for _, key := range testKeys(line) {
			if !testLineKeys[key] {
				t.Errorf("line %v has the key %q, which Books sets itself", line["id"], key)
			}
		}
		if line["entry"] != e.id {
			t.Errorf("line %v: entry %v, want %s", line["id"], line["entry"], e.id)
		}
		account, _ := line["account"].(string)
		if _, twice := byAccount[account]; twice {
			t.Errorf("the account %s has two lines", account)
		}
		byAccount[account] = line
		debit, credit := testCents(t, line, "debit"), testCents(t, line, "credit")
		if (debit > 0) == (credit > 0) || debit < 0 || credit < 0 {
			t.Errorf("line of %s: debit %d, credit %d; want exactly one above 0", account, debit, credit)
		}
		debits += debit
		credits += credit
	}
	if debits != credits {
		t.Errorf("entry %s: debits %d, credits %d; want them equal", e.id, debits, credits)
	}
	return byAccount
}

// testRealBalances is the trial balance of the real set: each row's account
// with its Books type and id in the plan, and its amount from the file.
type testRealRow struct {
	row     int
	name    string
	typ, id string
	net     int64
}

func testRealBalances(t *testing.T, resp api.PlanResponse, balances string) []testRealRow {
	t.Helper()
	snap := testSnapshotFrom(t, resp)
	byName := map[string]api.SnapshotAccount{}
	for _, a := range snap.Accounts {
		byName[a.FullName] = a
	}
	var out []testRealRow
	for _, r := range readRealTable(t, balances, "balances").Rows {
		a, ok := byName[r.Cells[0]]
		if !ok {
			t.Fatalf("the plan writes no account %s of trial balance row %d", r.Cells[0], r.Number)
		}
		debit, credit := int64(0), int64(0)
		if r.Cells[1] != "" {
			debit, _ = ParseCents(r.Cells[1])
		}
		if r.Cells[2] != "" {
			credit, _ = ParseCents(r.Cells[2])
		}
		out = append(out, testRealRow{row: r.Number, name: r.Cells[0], typ: a.Type, id: a.ID, net: debit - credit})
	}
	return out
}

func testAccountID(t *testing.T, rows []testRealRow, name string) string {
	t.Helper()
	for _, r := range rows {
		if r.name == name {
			return r.id
		}
	}
	t.Fatalf("no trial balance row %s", name)
	return ""
}

func testReadyCount(t *testing.T, k api.PlanKind, rows []testRealRow, balanceSheet bool) int {
	t.Helper()
	n := 0
	for _, r := range rows {
		if testBalanceSheetTypes[r.typ] == balanceSheet && testRow(t, k, r.row).Status == api.StatusReady {
			n++
		}
	}
	return n
}

// entryLines applies the limits of an entry itself, so a later planner that
// builds a part's lines again gets them too.
func TestPlanBalances_EntryLinesLimits(t *testing.T) {
	r := newRun(api.PlanRequest{}, testCounter(), nil)
	obe := accountRef{id: "snapobe00000001", fullName: "Opening Balance Equity"}
	part := func(amounts ...int64) *entryPart {
		p := &entryPart{kind: api.KindBalances}
		for i, amount := range amounts {
			id := fmt.Sprintf("snaplimit%06d", i)
			p.rows = append(p.rows, &balanceRow{row: Row{Number: i + 1}, name: id, amount: amount, account: accountRef{id: id}, found: true, status: api.StatusReady})
		}
		return p
	}

	// A Ready row with no amount gives no line: the entry has too few.
	few := part(0)
	if _, lines, _ := r.entryLines(few, obe); lines != nil || few.rows[0].status != api.StatusSkipped || few.rows[0].reason != reasonNoBalance {
		t.Errorf("too few lines: lines %v, row %+v; want none and the row Skipped %q", lines, few.rows[0], reasonNoBalance)
	}

	// 1,000 rows and the Opening Balance Equity line: one line too many.
	many := part(make([]int64, maxEntryLines)...)
	for _, b := range many.rows {
		b.amount = 1
	}
	_, lines, notes := r.entryLines(many, obe)
	if lines != nil || notes != nil {
		t.Errorf("too many lines: lines %d, notes %v; want none", len(lines), notes)
	}
	want := fmt.Sprintf(msgTooManyLinesF, maxEntryLines+1)
	for _, b := range many.rows {
		if b.status != api.StatusError || b.reason != want {
			t.Fatalf("too many lines: row %+v; want the Error %q", b, want)
		}
	}
}

func TestPlanBalances_OpeningEntry(t *testing.T) {
	resp := testRealPlan(t, api.Snapshot{}, testRealSet(t, "testdrive-trial-balance.csv")...)
	rows := testRealBalances(t, resp, "testdrive-trial-balance.csv")
	e := testOneEntry(t, resp, "balances")
	want := map[string]any{"date": testDate, "status": "draft", "origin": "opening_balance", "doc_type": "journal"}
	for key, w := range want {
		if e.entry[key] != w {
			t.Errorf("entry %s = %v, want %v", key, e.entry[key], w)
		}
	}
	lines := testCheckEntry(t, e)
	typeOf := map[string]string{}
	for _, a := range testSnapshotFrom(t, resp).Accounts {
		typeOf[a.ID] = a.Type
	}
	for account := range lines {
		if !testBalanceSheetTypes[typeOf[account]] {
			t.Errorf("a line of the account %s of type %q, want balance-sheet accounts only", account, typeOf[account])
		}
	}
	// One line for each balance-sheet row with an amount (Inventory Asset is
	// 0 after its items), and Opening Balance Equity.
	obe := testAccountID(t, rows, "Opening Balance Equity")
	wantAccounts := map[string]bool{obe: true}
	for _, r := range rows {
		if !testBalanceSheetTypes[r.typ] || r.net == 0 || r.name == "Inventory Asset" || r.id == obe {
			continue
		}
		wantAccounts[r.id] = true
		if line, ok := lines[r.id]; !ok {
			t.Errorf("no line for %s (row %d)", r.name, r.row)
		} else if got := testNet(t, line); got != r.net {
			t.Errorf("line of %s: net %d, want the file's %d", r.name, got, r.net)
		}
	}
	if len(lines) != len(wantAccounts) {
		t.Errorf("%d lines, want %d (one per balance-sheet account with an amount)", len(lines), len(wantAccounts))
	}
	if got := testRow(t, testKind(t, resp, "balances"), 6).Detail; got != "1,201.00 debit" {
		t.Errorf("row 6 (Checking) detail %q, want 1,201.00 debit", got)
	}
}

func TestPlanBalances_OpeningBalanceEquityLine(t *testing.T) {
	resp := testRealPlan(t, api.Snapshot{}, testRealSet(t, "testdrive-trial-balance.csv")...)
	rows := testRealBalances(t, resp, "testdrive-trial-balance.csv")
	obe := testAccountID(t, rows, "Opening Balance Equity")
	// The opening values of the real items on Inventory Asset (596.25;
	// TestPlanProducts_InventoryValuationFile proves the figure). The Inventory Asset line is its
	// trial balance amount less these values, so here it is 0.
	const itemsOnInventoryAsset = 59625
	var fileRow, others int64
	for _, r := range rows {
		switch {
		case !testBalanceSheetTypes[r.typ]:
		case r.id == obe:
			fileRow = r.net
		case r.name == "Inventory Asset":
			others += r.net - itemsOnInventoryAsset
		default:
			others += r.net
		}
	}
	if fileRow != 933750 {
		t.Fatalf("the file's Opening Balance Equity row is %d, want the debit 933750", fileRow)
	}
	// others is the sum of the other lines of the entry; the balancing amount
	// makes debits equal credits.
	balancing := -(others + fileRow)
	wantLine := fileRow + balancing
	lines := testCheckEntry(t, testOneEntry(t, resp, "balances"))
	line, ok := lines[obe]
	if !ok {
		t.Fatal("no Opening Balance Equity line")
	}
	if got := testNet(t, line); got != wantLine {
		t.Errorf("Opening Balance Equity line net %d, want the file row %d plus the balancing amount %d = %d", got, fileRow, balancing, wantLine)
	}
}

func TestPlanBalances_InventoryAsset(t *testing.T) {
	const notePrefix = "Inventory Asset: the trial balance has"
	t.Run("the real set", func(t *testing.T) {
		resp := testRealPlan(t, api.Snapshot{}, testRealSet(t, "testdrive-trial-balance.csv")...)
		rows := testRealBalances(t, resp, "testdrive-trial-balance.csv")
		lines := testCheckEntry(t, testOneEntry(t, resp, "balances"))
		if line, has := lines[testAccountID(t, rows, "Inventory Asset")]; has {
			t.Errorf("a line for Inventory Asset (%v), want none: 596.25 less the items' 596.25 is 0", line)
		}
		for _, r := range rows {
			if r.name == "Inventory Asset" {
				testStatus(t, testKind(t, resp, "balances"), r.row, api.StatusReady, "")
			}
		}
		for _, n := range resp.Notes {
			if strings.HasPrefix(n, notePrefix) {
				t.Errorf("note %q, want no inventory difference note", n)
			}
		}
	})
	t.Run("a difference", func(t *testing.T) {
		files := testRealSet(t, "testdrive-trial-balance.csv")[:3]
		files = append(files, testBalancesFile(t, "Dec 2, 2026", [3]string{"Inventory Asset", "700.00", ""}))
		resp := testRealPlan(t, api.Snapshot{}, files...)
		testStatus(t, testKind(t, resp, "balances"), 6, api.StatusReady, "")
		var assetID string
		for _, a := range testSnapshotFrom(t, resp).Accounts {
			if a.FullName == "Inventory Asset" {
				assetID = a.ID
			}
		}
		lines := testCheckEntry(t, testOneEntry(t, resp, "balances"))
		line, ok := lines[assetID]
		if !ok {
			t.Fatal("no Inventory Asset line")
		}
		if got := testNet(t, line); got != 10375 {
			t.Errorf("Inventory Asset line net %d, want the debit 10375 (700.00 less 596.25)", got)
		}
		const note = "Inventory Asset: the trial balance has 700.00, the items have 596.25, the difference is 103.75."
		if n := testHasNote(resp, note); n != 1 {
			t.Errorf("note %q %d times, want once; notes %q", note, n, resp.Notes)
		}
	})
	t.Run("the items are in Books from an earlier run", func(t *testing.T) {
		// Run 1 brought the accounts, the products and the inventory; Books
		// posted the opening stock of the items. Run 2 adds the trial balance.
		first := testRealPlan(t, api.Snapshot{}, testRealSet(t, "testdrive-trial-balance.csv")[:3]...)
		snap := testSnapshotFrom(t, first)
		bodies := map[string]map[string]any{}
		for _, w := range testWrites(first, "products") {
			bodies[w.ID] = testBody(t, w)
		}
		var assetID string
		for _, a := range snap.Accounts {
			if a.FullName == "Inventory Asset" {
				assetID = a.ID
			}
		}
		var onAsset int64
		for i, p := range snap.Products {
			b := bodies[p.ID]
			value := testCents(t, b, "opening_value")
			asset, _ := b["asset_account"].(string)
			snap.Products[i].OpeningValue = value
			snap.Products[i].AssetAccount = asset
			if asset == assetID {
				onAsset += value
			}
		}
		if onAsset != 59625 {
			t.Fatalf("the items in Books on Inventory Asset have %d, want 59625", onAsset)
		}
		resp := testRealPlan(t, snap, testRealSet(t, "testdrive-trial-balance.csv")...)
		products := testKind(t, resp, "products")
		for _, r := range products.Rows {
			if r.Status != api.StatusSkipped || r.Reason != "already exists" {
				t.Fatalf("products row %d: status %q, reason %q; want Skipped: already exists", r.Row, r.Status, r.Reason)
			}
		}
		lines := testCheckEntry(t, testOneEntry(t, resp, "balances"))
		if line, has := lines[assetID]; has {
			t.Errorf("a line for Inventory Asset (net %d), want none: 596.25 less the items in Books' 596.25 is 0", testNet(t, line))
		}
		for _, n := range resp.Notes {
			if strings.HasPrefix(n, notePrefix) {
				t.Errorf("note %q, want no inventory difference note", n)
			}
		}
	})
	t.Run("a refused entry", func(t *testing.T) {
		// 999 banks, Inventory Asset and Opening Balance Equity: 1,001 lines,
		// which Books refuses, so the entry is not written.
		var snap api.Snapshot
		rows := [][3]string{{"Inventory Asset", "700.00", ""}}
		for i := range 999 {
			name := fmt.Sprintf("QBO case Bank %04d", i+1)
			snap.Accounts = append(snap.Accounts, api.SnapshotAccount{ID: fmt.Sprintf("snapbank%07d", i+1), FullName: name, Type: "bank", DetailType: "checking"})
			rows = append(rows, [3]string{name, "1.00", ""})
		}
		files := testRealSet(t, "testdrive-trial-balance.csv")[:3]
		files = append(files, testBalancesFile(t, "Dec 2, 2026", rows...))
		resp := testRealPlan(t, snap, files...)
		testStatus(t, testKind(t, resp, "balances"), 6, api.StatusError, "Books takes at most 1,000 lines in one entry; the file has 1001.")
		if n := len(testEntries(t, resp, "balances")); n != 0 {
			t.Fatalf("%d opening entries, want none", n)
		}
		for _, n := range resp.Notes {
			if strings.HasPrefix(n, notePrefix) {
				t.Errorf("note %q, want no inventory difference note: the entry is not written", n)
			}
		}
	})
}

func TestPlanBalances_IncomeExpensesEntry(t *testing.T) {
	resp := testRealPlan(t, api.Snapshot{}, testRealSet(t, "testdrive-trial-balance.csv")...)
	rows := testRealBalances(t, resp, "testdrive-trial-balance.csv")
	if !resp.HasIncomeExpenses {
		t.Error("HasIncomeExpenses = false, want true: the file has income and expense rows")
	}
	e := testOneEntry(t, resp, api.KindIncomeExpenses)
	want := map[string]any{"origin": "manual", "memo": testIncomeMemo, "date": testDate, "status": "draft", "doc_type": "journal"}
	for key, w := range want {
		if e.entry[key] != w {
			t.Errorf("entry %s = %v, want %v", key, e.entry[key], w)
		}
	}
	lines := testCheckEntry(t, e)
	obe := testAccountID(t, rows, "Opening Balance Equity")
	wantAccounts := map[string]bool{obe: true}
	var sum int64
	for _, r := range rows {
		if testBalanceSheetTypes[r.typ] || r.net == 0 {
			continue
		}
		wantAccounts[r.id] = true
		sum += r.net
		if line, ok := lines[r.id]; !ok {
			t.Errorf("no line for %s (row %d)", r.name, r.row)
		} else if got := testNet(t, line); got != r.net {
			t.Errorf("line of %s: net %d, want the file's %d", r.name, got, r.net)
		}
	}
	if len(lines) != len(wantAccounts) {
		t.Errorf("%d lines, want %d (the income and expense rows and Opening Balance Equity)", len(lines), len(wantAccounts))
	}
	if line, ok := lines[obe]; !ok {
		t.Error("no Opening Balance Equity line")
	} else if got := testNet(t, line); got != -sum {
		t.Errorf("Opening Balance Equity line net %d, want %d", got, -sum)
	}
	k := testKind(t, resp, "balances")
	wantDone := []api.KindCount{{Kind: api.KindIncomeExpenses, Rows: testReadyCount(t, k, rows, false)}}
	if !reflect.DeepEqual(e.post.Done, wantDone) {
		t.Errorf("Done of the post group %+v, want %+v", e.post.Done, wantDone)
	}
	opening := testOneEntry(t, resp, "balances")
	wantOpening := []api.KindCount{{Kind: "balances", Rows: testReadyCount(t, k, rows, true)}}
	if !reflect.DeepEqual(opening.post.Done, wantOpening) {
		t.Errorf("Done of the opening post group %+v, want %+v", opening.post.Done, wantOpening)
	}
}

func TestPlanBalances_IncomeExpensesOff(t *testing.T) {
	on := testRealPlan(t, api.Snapshot{}, testRealSet(t, "testdrive-trial-balance.csv")...)
	off := testPlanFull(t, testDate, false, api.Snapshot{}, testRealSet(t, "testdrive-trial-balance.csv")...)
	rows := testRealBalances(t, off, "testdrive-trial-balance.csv")
	if n := len(testEntries(t, off, api.KindIncomeExpenses)); n != 0 {
		t.Errorf("%d income-expenses entries, want none", n)
	}
	for _, g := range off.Writes {
		if g.Kind == api.KindIncomeExpenses {
			t.Errorf("an income-expenses group %+v, want none", g)
		}
	}
	k := testKind(t, off, "balances")
	for _, r := range rows {
		if !testBalanceSheetTypes[r.typ] {
			testStatus(t, k, r.row, api.StatusSkipped, testNotBrought)
		}
	}
	testCheckEntry(t, testOneEntry(t, off, "balances"))
	onGroups, offGroups := []api.WriteGroup{}, []api.WriteGroup{}
	for _, g := range on.Writes {
		if g.Kind == "balances" {
			onGroups = append(onGroups, g)
		}
	}
	for _, g := range off.Writes {
		if g.Kind == "balances" {
			offGroups = append(offGroups, g)
		}
	}
	if !reflect.DeepEqual(onGroups, offGroups) {
		t.Errorf("the opening entry with the switch off differs:\n  on: %+v\n off: %+v", onGroups, offGroups)
	}
	if !off.HasIncomeExpenses {
		t.Error("HasIncomeExpenses = false with the switch off, want true: the file has income and expense rows")
	}
}

func TestPlanBalances_GroupOrder(t *testing.T) {
	resp := testRealPlan(t, api.Snapshot{}, testRealSet(t, "testdrive-trial-balance.csv")...)
	entries := 0
	lastBalances, firstIncome := -1, len(resp.Writes)
	for i, g := range resp.Writes {
		switch g.Kind {
		case "balances":
			lastBalances = i
		case api.KindIncomeExpenses:
			firstIncome = min(firstIncome, i)
		}
		if len(g.Writes) == 0 || g.Writes[0].Collection != "books_journal_entries" || g.Writes[0].Op != api.OpCreate {
			continue
		}
		entries++
		if len(g.Done) != 0 {
			t.Errorf("the create group of %s has Done %+v, want none", g.Kind, g.Done)
		}
		if i+1 >= len(resp.Writes) {
			t.Fatalf("the create group of %s is the last group, want its post group after it", g.Kind)
		}
		post := resp.Writes[i+1]
		want := []api.RecordWrite{{Op: api.OpUpdate, Collection: "books_journal_entries", ID: g.Writes[0].ID, Body: testPostedBody}}
		got := make([]api.RecordWrite, len(post.Writes))
		for j, w := range post.Writes {
			got[j] = api.RecordWrite{Op: w.Op, Collection: w.Collection, ID: w.ID, Body: w.Body}
		}
		if post.Kind != g.Kind || !reflect.DeepEqual(got, want) {
			t.Errorf("the group after the creates of %s: kind %s, writes %+v; want the one update %+v", g.Kind, post.Kind, got, want)
		}
	}
	if entries != 2 {
		t.Errorf("%d entries, want 2", entries)
	}
	if lastBalances < 0 || firstIncome == len(resp.Writes) || lastBalances > firstIncome {
		t.Errorf("the last balances group is %d and the first income-expenses group %d; want every balances group first", lastBalances, firstIncome)
	}
}

func TestPlanBalances_XLSXEqualsCSV(t *testing.T) {
	fromCSV := testRealPlan(t, api.Snapshot{}, testRealSet(t, "testdrive-trial-balance.csv")...)
	fromXLSX := testRealPlan(t, api.Snapshot{}, testRealSet(t, "testdrive-trial-balance.xlsx")...)
	if n := len(testEntries(t, fromCSV, "balances")); n != 1 {
		t.Fatalf("%d opening entries from the csv, want 1", n)
	}
	if !reflect.DeepEqual(testKind(t, fromCSV, "balances"), testKind(t, fromXLSX, "balances")) {
		t.Errorf("the rows of the .xlsx differ:\n csv: %+v\nxlsx: %+v", testKind(t, fromCSV, "balances"), testKind(t, fromXLSX, "balances"))
	}
	if !reflect.DeepEqual(fromCSV.Writes, fromXLSX.Writes) {
		t.Errorf("the writes of the .xlsx differ from the writes of the .csv")
	}
}

func TestPlanBalances_ExistingEntries(t *testing.T) {
	t.Run("an opening balance entry", func(t *testing.T) {
		resp := testRealPlan(t, api.Snapshot{OpeningBalanceDate: "2026-01-01"}, testRealSet(t, "testdrive-trial-balance.csv")...)
		k := testKind(t, resp, "balances")
		if len(k.Rows) == 0 {
			t.Fatal("no balances rows")
		}
		for _, r := range k.Rows {
			testStatus(t, k, r.Row, api.StatusSkipped, testExistsReason)
		}
		const note = "Opening balances exist in Books (as of 2026-01-01). The import leaves them."
		if n := testHasNote(resp, note); n != 1 {
			t.Errorf("note %q %d times, want once; notes %q", note, n, resp.Notes)
		}
		for _, g := range resp.Writes {
			if g.Kind == "balances" || g.Kind == api.KindIncomeExpenses {
				t.Errorf("a %s group, want none", g.Kind)
			}
		}
	})
	// A row that is Skipped for itself keeps its own reason when Books has
	// opening balances: row 6 is an inactive account with no amount.
	t.Run("an opening balance entry and a row with no balance", func(t *testing.T) {
		snap := testBalanceSnapshot()
		snap.OpeningBalanceDate = "2026-01-01"
		resp := testPlan(t, snap, testBalancesFile(t, "Nov 29, 2026",
			[3]string{"QBO case Checking", "100.00", ""},
			[3]string{"QBO case Old", "", ""},
		))
		k := testKind(t, resp, "balances")
		testStatus(t, k, 6, api.StatusSkipped, testExistsReason)
		testStatus(t, k, 7, api.StatusSkipped, reasonNoBalance)
	})
	t.Run("an income and expenses entry", func(t *testing.T) {
		resp := testRealPlan(t, api.Snapshot{IncomeExpensesEntry: true}, testRealSet(t, "testdrive-trial-balance.csv")...)
		rows := testRealBalances(t, resp, "testdrive-trial-balance.csv")
		k := testKind(t, resp, "balances")
		for _, r := range rows {
			if !testBalanceSheetTypes[r.typ] {
				testStatus(t, k, r.row, api.StatusSkipped, testIncomeExists)
			}
		}
		testCheckEntry(t, testOneEntry(t, resp, "balances"))
		if n := len(testEntries(t, resp, api.KindIncomeExpenses)); n != 0 {
			t.Errorf("%d income-expenses entries, want none", n)
		}
	})
}

func TestPlanBalances_RowRules(t *testing.T) {
	resp := testPlan(t, testBalanceSnapshot(), testBalancesFile(t, "Nov 29, 2026",
		[3]string{"QBO case Checking", "100.00", ""},
		[3]string{"QBO case Nowhere", "5.00", ""},
		[3]string{"Fuel", "1.00", ""},
		[3]string{"QBO case Card", "abc", ""},
		[3]string{"QBO case Savings", "100.00", "30.00"},
	))
	k := testKind(t, resp, "balances")
	testStatus(t, k, 6, api.StatusReady, "")
	testStatus(t, k, 7, api.StatusError, "No account named QBO case Nowhere.")
	testStatus(t, k, 8, api.StatusError, "More than one account is named Fuel.")
	testStatus(t, k, 9, api.StatusError, "Debit is not an amount.")
	testStatus(t, k, 10, api.StatusReady, "")
	lines := testCheckEntry(t, testOneEntry(t, resp, "balances"))
	if got := testNet(t, lines["snapcheck000001"]); got != 10000 {
		t.Errorf("Checking line net %d, want 10000", got)
	}
	if got := testNet(t, lines["snapsaving00001"]); got != 7000 {
		t.Errorf("Savings line net %d, want the net 7000 of 100.00 debit and 30.00 credit", got)
	}
	if got := testNet(t, lines[testOBE]); got != -17000 {
		t.Errorf("Opening Balance Equity line net %d, want -17000", got)
	}
	if len(lines) != 3 {
		t.Errorf("%d lines, want 3 (Checking, Savings, Opening Balance Equity)", len(lines))
	}
}

func TestPlanBalances_NoOpeningBalanceEquity(t *testing.T) {
	var accounts []api.SnapshotAccount
	for _, a := range testBalanceAccounts {
		if a.DetailType != "opening_balance_equity" {
			accounts = append(accounts, a)
		}
	}
	resp := testPlan(t, api.Snapshot{Accounts: accounts}, testBalancesFile(t, "Nov 29, 2026",
		[3]string{"QBO case Checking", "100.00", ""},
		[3]string{"QBO case Sales", "", "100.00"},
	))
	k := testKind(t, resp, "balances")
	testStatus(t, k, 6, api.StatusError, "No Opening Balance Equity account.")
	testStatus(t, k, 7, api.StatusError, "No Opening Balance Equity account.")
	if len(resp.Writes) != 0 {
		t.Errorf("%d groups, want none", len(resp.Writes))
	}
}

// testWithoutOBE is accounts without the Opening Balance Equity account.
func testWithoutOBE(accounts []api.SnapshotAccount) []api.SnapshotAccount {
	var out []api.SnapshotAccount
	for _, a := range accounts {
		if a.DetailType != "opening_balance_equity" {
			out = append(out, a)
		}
	}
	return out
}

// An entry with no line needs no Opening Balance Equity account (spec
// 10.2.2); the opening stock of an item makes a line of a 0 row.
func TestPlanBalances_NoOpeningBalanceEquityNeeded(t *testing.T) {
	zero := testBalancesFile(t, "Nov 29, 2026",
		[3]string{"QBO case Checking", "0.00", ""},
		[3]string{"QBO case Inventory", "", "0.00"},
	)
	snap := testBalanceSnapshot()
	snap.Accounts = append(testWithoutOBE(snap.Accounts),
		api.SnapshotAccount{ID: "snapinvent00001", FullName: "QBO case Inventory", Type: "other_current_asset", DetailType: "inventory"})
	resp := testPlan(t, snap, zero)
	k := testKind(t, resp, "balances")
	testStatus(t, k, 6, api.StatusSkipped, reasonNoBalance)
	testStatus(t, k, 7, api.StatusSkipped, reasonNoBalance)
	if len(resp.Writes) != 0 {
		t.Errorf("%d groups, want none", len(resp.Writes))
	}

	snap.Products = []api.SnapshotProduct{{ID: "snapprod0000001", Name: "QBO case Widget", Type: "inventory", OpeningValue: 5000, AssetAccount: "snapinvent00001"}}
	resp = testPlan(t, snap, zero)
	k = testKind(t, resp, "balances")
	testStatus(t, k, 6, api.StatusError, msgNoOBE)
	testStatus(t, k, 7, api.StatusError, msgNoOBE)
}

func TestPlanBalances_EarlierDraft(t *testing.T) {
	files := func() []File { return testRealSet(t, "testdrive-trial-balance.csv") }
	t.Run("the opening entry", func(t *testing.T) {
		snap := api.Snapshot{OpeningBalanceID: "abc", OpeningBalanceStatus: "draft", OpeningBalanceMemo: testOpeningMemo, OpeningBalanceDate: testDate}
		resp := testRealPlan(t, snap, files()...)
		rows := testRealBalances(t, resp, "testdrive-trial-balance.csv")
		var groups []api.WriteGroup
		for _, g := range resp.Writes {
			if g.Kind == "balances" {
				groups = append(groups, g)
			}
		}
		balanceSheet := 0
		for _, r := range rows {
			if testBalanceSheetTypes[r.typ] {
				balanceSheet++
			}
		}
		want := []api.WriteGroup{{
			Kind: "balances",
			Done: []api.KindCount{{Kind: "balances", Rows: balanceSheet}},
			Writes: []api.RecordWrite{{
				Op: api.OpUpdate, Collection: "books_journal_entries", ID: "abc", Body: testPostedBody,
			}},
		}}
		if len(groups) != 1 || len(groups[0].Writes) != 1 {
			t.Fatalf("balances groups %+v, want the one update of abc", groups)
		}
		w := groups[0].Writes[0]
		got := []api.WriteGroup{{Kind: groups[0].Kind, Done: groups[0].Done, Writes: []api.RecordWrite{{Op: w.Op, Collection: w.Collection, ID: w.ID, Body: w.Body}}}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("balances groups %+v, want %+v", got, want)
		}
		k := testKind(t, resp, "balances")
		for _, r := range rows {
			if !testBalanceSheetTypes[r.typ] {
				continue
			}
			got := testRow(t, k, r.row)
			if got.Status != api.StatusReady || got.Detail != testEarlierRunText {
				t.Errorf("row %d (%s): status %q, detail %q; want ready, %q", r.row, r.name, got.Status, got.Detail, testEarlierRunText)
			}
		}
	})
	t.Run("the income and expenses entry", func(t *testing.T) {
		snap := api.Snapshot{IncomeExpensesID: "def", IncomeExpensesStatus: "draft", IncomeExpensesEntry: true}
		resp := testRealPlan(t, snap, files()...)
		rows := testRealBalances(t, resp, "testdrive-trial-balance.csv")
		var groups []api.WriteGroup
		for _, g := range resp.Writes {
			if g.Kind == api.KindIncomeExpenses {
				groups = append(groups, g)
			}
		}
		pl := 0
		for _, r := range rows {
			if !testBalanceSheetTypes[r.typ] {
				pl++
			}
		}
		if len(groups) != 1 || len(groups[0].Writes) != 1 {
			t.Fatalf("income-expenses groups %+v, want the one update of def", groups)
		}
		w := groups[0].Writes[0]
		if w.Op != api.OpUpdate || w.Collection != "books_journal_entries" || w.ID != "def" || w.Body != testPostedBody {
			t.Errorf("write %+v, want the update of def to %s", w, testPostedBody)
		}
		if want := []api.KindCount{{Kind: api.KindIncomeExpenses, Rows: pl}}; !reflect.DeepEqual(groups[0].Done, want) {
			t.Errorf("Done %+v, want %+v", groups[0].Done, want)
		}
		k := testKind(t, resp, "balances")
		for _, r := range rows {
			if testBalanceSheetTypes[r.typ] {
				continue
			}
			got := testRow(t, k, r.row)
			if got.Status != api.StatusReady || got.Detail != testEarlierRunText {
				t.Errorf("row %d (%s): status %q, detail %q; want ready, %q", r.row, r.name, got.Status, got.Detail, testEarlierRunText)
			}
		}
	})
	t.Run("a posted opening entry and the income and expenses draft", func(t *testing.T) {
		snap := api.Snapshot{
			OpeningBalanceID: "abc", OpeningBalanceStatus: "posted", OpeningBalanceMemo: testOpeningMemo, OpeningBalanceDate: testDate,
			IncomeExpensesID: "def", IncomeExpensesStatus: "draft", IncomeExpensesEntry: true,
		}
		resp := testRealPlan(t, snap, files()...)
		rows := testRealBalances(t, resp, "testdrive-trial-balance.csv")
		k := testKind(t, resp, "balances")
		pl := 0
		for _, r := range rows {
			if testBalanceSheetTypes[r.typ] {
				testStatus(t, k, r.row, api.StatusSkipped, testExistsReason)
				continue
			}
			pl++
			got := testRow(t, k, r.row)
			if got.Status != api.StatusReady || got.Detail != testEarlierRunText {
				t.Errorf("row %d (%s): status %q, detail %q; want ready, %q", r.row, r.name, got.Status, got.Detail, testEarlierRunText)
			}
		}
		const note = "Opening balances exist in Books (as of " + testDate + "). The import leaves them."
		if n := testHasNote(resp, note); n != 1 {
			t.Errorf("note %q %d times, want once; notes %q", note, n, resp.Notes)
		}
		var groups []api.WriteGroup
		for _, g := range resp.Writes {
			if g.Kind == "balances" {
				t.Errorf("a balances group %+v, want none", g)
			}
			if g.Kind == api.KindIncomeExpenses {
				groups = append(groups, g)
			}
			for _, w := range g.Writes {
				if w.Op == api.OpCreate && (w.Collection == "books_journal_entries" || w.Collection == "books_journal_lines") {
					t.Errorf("a %s group creates %s %s, want no entry or line created", g.Kind, w.Collection, w.ID)
				}
			}
		}
		if len(groups) != 1 || len(groups[0].Writes) != 1 {
			t.Fatalf("income-expenses groups %+v, want the one update of def", groups)
		}
		w := groups[0].Writes[0]
		if w.Op != api.OpUpdate || w.Collection != "books_journal_entries" || w.ID != "def" || w.Body != testPostedBody {
			t.Errorf("write %+v, want the update of def to %s", w, testPostedBody)
		}
		if want := []api.KindCount{{Kind: api.KindIncomeExpenses, Rows: pl}}; !reflect.DeepEqual(groups[0].Done, want) {
			t.Errorf("Done %+v, want %+v", groups[0].Done, want)
		}
	})
	t.Run("a draft of the import for another date", func(t *testing.T) {
		snap := api.Snapshot{OpeningBalanceID: "abc", OpeningBalanceStatus: "draft", OpeningBalanceMemo: testOpeningMemo, OpeningBalanceDate: "2026-11-28"}
		resp := testRealPlan(t, snap, files()...)
		k := testKind(t, resp, "balances")
		if len(k.Rows) == 0 {
			t.Fatal("no balances rows")
		}
		for _, r := range k.Rows {
			testStatus(t, k, r.Row, api.StatusSkipped, testExistsReason)
		}
		const note = "Opening balances exist in Books (as of 2026-11-28). The import leaves them."
		if n := testHasNote(resp, note); n != 1 {
			t.Errorf("note %q %d times, want once; notes %q", note, n, resp.Notes)
		}
		for _, g := range resp.Writes {
			for _, w := range g.Writes {
				if w.ID == "abc" {
					t.Errorf("a %s group writes %s %s abc, want no write of the draft of 2026-11-28", g.Kind, w.Op, w.Collection)
				}
			}
		}
	})
	t.Run("the income and expenses draft with the switch off", func(t *testing.T) {
		snap := api.Snapshot{IncomeExpensesID: "def", IncomeExpensesStatus: "draft", IncomeExpensesEntry: true}
		resp := testPlanFull(t, testDate, false, snap, files()...)
		rows := testRealBalances(t, resp, "testdrive-trial-balance.csv")
		for _, g := range resp.Writes {
			if g.Kind == api.KindIncomeExpenses {
				t.Errorf("an income-expenses group %+v, want none: the switch is off", g)
			}
		}
		k := testKind(t, resp, "balances")
		for _, r := range rows {
			if !testBalanceSheetTypes[r.typ] {
				testStatus(t, k, r.row, api.StatusSkipped, testNotBrought)
			}
		}
	})
	t.Run("rows that are not Ready", func(t *testing.T) {
		snap := testBalanceSnapshot()
		snap.OpeningBalanceID, snap.OpeningBalanceStatus, snap.OpeningBalanceMemo, snap.OpeningBalanceDate = "abc", "draft", testOpeningMemo, testCaseDate
		snap.IncomeExpensesID, snap.IncomeExpensesStatus, snap.IncomeExpensesEntry = "def", "draft", true
		resp := testPlan(t, snap, testBalancesFile(t, "Nov 29, 2026",
			[3]string{"QBO case Checking", "100.00", ""},
			[3]string{"QBO case Card", "abc", ""},
			[3]string{"QBO case Savings", "", ""},
			[3]string{"QBO case Sales", "", "100.00"},
			[3]string{"QBO case Van:Fuel", "x", ""},
			[3]string{"QBO case Truck:Fuel", "", ""},
		))
		k := testKind(t, resp, "balances")
		for _, row := range []int{6, 9} {
			got := testRow(t, k, row)
			if got.Status != api.StatusReady || got.Detail != testEarlierRunText {
				t.Errorf("row %d: status %q, detail %q; want ready, %q", row, got.Status, got.Detail, testEarlierRunText)
			}
		}
		testStatus(t, k, 7, api.StatusError, "Debit is not an amount.")
		testStatus(t, k, 8, api.StatusSkipped, "no balance")
		testStatus(t, k, 10, api.StatusError, "Debit is not an amount.")
		testStatus(t, k, 11, api.StatusSkipped, "no balance")
		done := map[string][]api.KindCount{}
		for _, g := range resp.Writes {
			if g.Kind == "balances" || g.Kind == api.KindIncomeExpenses {
				done[g.Kind] = append(done[g.Kind], g.Done...)
			}
		}
		want := map[string][]api.KindCount{
			"balances":             {{Kind: "balances", Rows: 1}},
			api.KindIncomeExpenses: {{Kind: api.KindIncomeExpenses, Rows: 1}},
		}
		if !reflect.DeepEqual(done, want) {
			t.Errorf("Done of the post groups %+v, want %+v (the Ready rows only)", done, want)
		}
	})
	for _, c := range []struct {
		what string
		snap api.Snapshot
	}{
		// A posted entry of an earlier run is the import's own: its income and
		// expense rows are planned (TestPlanBalances_IncomeExpensesByOwnState).
		{"a draft with another memo", api.Snapshot{OpeningBalanceID: "abc", OpeningBalanceStatus: "draft", OpeningBalanceMemo: "Typed in Books", OpeningBalanceDate: testDate}},
	} {
		t.Run(c.what, func(t *testing.T) {
			resp := testRealPlan(t, c.snap, files()...)
			k := testKind(t, resp, "balances")
			for _, r := range k.Rows {
				testStatus(t, k, r.Row, api.StatusSkipped, testExistsReason)
			}
			for _, g := range resp.Writes {
				if g.Kind == "balances" || g.Kind == api.KindIncomeExpenses {
					t.Errorf("a %s group %+v, want none", g.Kind, g)
				}
			}
		})
	}
}

// testPlannedIncome checks that the plan creates the income and expenses
// entry of the real set and posts it: the body, one line for each income and
// expense row with an amount, the Opening Balance Equity line that balances
// it, and the post group with the count of its Ready rows.
func testPlannedIncome(t *testing.T, resp api.PlanResponse, rows []testRealRow) {
	t.Helper()
	k := testKind(t, resp, "balances")
	for _, r := range rows {
		if !testBalanceSheetTypes[r.typ] && r.net != 0 {
			testStatus(t, k, r.row, api.StatusReady, "")
		}
	}
	e := testOneEntry(t, resp, api.KindIncomeExpenses)
	want := map[string]any{"origin": "manual", "memo": testIncomeMemo, "date": testDate, "status": "draft", "doc_type": "journal"}
	for key, w := range want {
		if e.entry[key] != w {
			t.Errorf("income and expenses entry %s = %v, want %v", key, e.entry[key], w)
		}
	}
	lines := testCheckEntry(t, e)
	obe := testAccountID(t, rows, "Opening Balance Equity")
	var sum int64
	n := 1
	for _, r := range rows {
		if testBalanceSheetTypes[r.typ] || r.net == 0 {
			continue
		}
		n++
		sum += r.net
		if line, ok := lines[r.id]; !ok {
			t.Errorf("no line for %s (row %d)", r.name, r.row)
		} else if got := testNet(t, line); got != r.net {
			t.Errorf("line of %s: net %d, want the file's %d", r.name, got, r.net)
		}
	}
	if len(lines) != n {
		t.Errorf("%d lines, want %d (the income and expense rows and Opening Balance Equity)", len(lines), n)
	}
	if got := testNet(t, lines[obe]); got != -sum {
		t.Errorf("Opening Balance Equity line net %d, want %d", got, -sum)
	}
	post := []api.RecordWrite{{Op: api.OpUpdate, Collection: "books_journal_entries", ID: e.id, Body: testPostedBody}}
	got := make([]api.RecordWrite, len(e.post.Writes))
	for j, w := range e.post.Writes {
		got[j] = api.RecordWrite{Op: w.Op, Collection: w.Collection, ID: w.ID, Body: w.Body}
	}
	if e.post.Kind != api.KindIncomeExpenses || !reflect.DeepEqual(got, post) {
		t.Errorf("the group after the creates: kind %s, writes %+v; want the one update %+v", e.post.Kind, got, post)
	}
	if want := []api.KindCount{{Kind: api.KindIncomeExpenses, Rows: testReadyCount(t, k, rows, false)}}; !reflect.DeepEqual(e.post.Done, want) {
		t.Errorf("Done of the post group %+v, want %+v", e.post.Done, want)
	}
}

// testNoGroup fails when the plan has a write group of the kind.
func testNoGroup(t *testing.T, resp api.PlanResponse, kind string) {
	t.Helper()
	for _, g := range resp.Writes {
		if g.Kind == kind {
			t.Errorf("a %s group %+v, want none", kind, g)
		}
	}
}

// The income and expense rows are planned by the state of their own entry
// (human, 2026-11-29): an opening balance entry of the import (its memo and the
// Starting date) does not skip them, one that the import did not make does.
func TestPlanBalances_IncomeExpensesByOwnState(t *testing.T) {
	files := func() []File { return testRealSet(t, "testdrive-trial-balance.csv") }
	ownPosted := api.Snapshot{OpeningBalanceID: "abc", OpeningBalanceStatus: "posted", OpeningBalanceMemo: testOpeningMemo, OpeningBalanceDate: testDate}
	t.Run("the import's posted opening entry and no income and expenses entry", func(t *testing.T) {
		resp := testRealPlan(t, ownPosted, files()...)
		rows := testRealBalances(t, resp, "testdrive-trial-balance.csv")
		k := testKind(t, resp, "balances")
		for _, r := range rows {
			if testBalanceSheetTypes[r.typ] {
				testStatus(t, k, r.row, api.StatusSkipped, testExistsReason)
			}
		}
		testPlannedIncome(t, resp, rows)
		testNoGroup(t, resp, "balances")
		const note = "Opening balances exist in Books (as of " + testDate + "). The import leaves them."
		if n := testHasNote(resp, note); n != 1 {
			t.Errorf("note %q %d times, want once; notes %q", note, n, resp.Notes)
		}
	})
	t.Run("the import's draft of the Starting date and no income and expenses entry", func(t *testing.T) {
		snap := ownPosted
		snap.OpeningBalanceStatus = "draft"
		resp := testRealPlan(t, snap, files()...)
		testPlannedIncome(t, resp, testRealBalances(t, resp, "testdrive-trial-balance.csv"))
	})
	t.Run("the import's posted opening entry with the switch off", func(t *testing.T) {
		resp := testPlanFull(t, testDate, false, ownPosted, files()...)
		k := testKind(t, resp, "balances")
		for _, r := range testRealBalances(t, resp, "testdrive-trial-balance.csv") {
			if !testBalanceSheetTypes[r.typ] {
				testStatus(t, k, r.row, api.StatusSkipped, testNotBrought)
			}
		}
		testNoGroup(t, resp, api.KindIncomeExpenses)
	})
	for _, c := range []struct {
		what   string
		snap   api.Snapshot
		reason string
	}{
		{"the import's posted opening entry and the income and expenses entry", func() api.Snapshot {
			s := ownPosted
			s.IncomeExpensesID, s.IncomeExpensesStatus, s.IncomeExpensesEntry = "def", "posted", true
			return s
		}(), testIncomeExists},
		{"an opening entry made by hand and the income and expenses entry", api.Snapshot{
			OpeningBalanceID: "abc", OpeningBalanceStatus: "posted", OpeningBalanceMemo: "Typed in Books", OpeningBalanceDate: testDate,
			IncomeExpensesID: "def", IncomeExpensesStatus: "posted", IncomeExpensesEntry: true,
		}, testIncomeExists},
		{"an opening entry made by hand", api.Snapshot{
			OpeningBalanceID: "abc", OpeningBalanceStatus: "posted", OpeningBalanceMemo: "Typed in Books", OpeningBalanceDate: testDate,
		}, testExistsReason},
		{"the import memo with another date", api.Snapshot{
			OpeningBalanceID: "abc", OpeningBalanceStatus: "posted", OpeningBalanceMemo: testOpeningMemo, OpeningBalanceDate: "2026-11-28",
		}, testExistsReason},
	} {
		t.Run(c.what, func(t *testing.T) {
			resp := testRealPlan(t, c.snap, files()...)
			k := testKind(t, resp, "balances")
			pl := 0
			for _, r := range testRealBalances(t, resp, "testdrive-trial-balance.csv") {
				if testBalanceSheetTypes[r.typ] {
					testStatus(t, k, r.row, api.StatusSkipped, testExistsReason)
					continue
				}
				pl++
				testStatus(t, k, r.row, api.StatusSkipped, c.reason)
			}
			if pl == 0 {
				t.Fatal("no income or expense row")
			}
			testNoGroup(t, resp, "balances")
			testNoGroup(t, resp, api.KindIncomeExpenses)
		})
	}
	t.Run("rows of the built case", func(t *testing.T) {
		snap := testBalanceSnapshot()
		snap.OpeningBalanceID, snap.OpeningBalanceStatus, snap.OpeningBalanceMemo, snap.OpeningBalanceDate = "abc", "posted", testOpeningMemo, testCaseDate
		resp := testPlan(t, snap, testBalancesFile(t, "Nov 29, 2026",
			[3]string{"QBO case Checking", "100.00", ""},
			[3]string{"QBO case Sales", "", "100.00"},
			[3]string{"QBO case Nowhere", "5.00", ""},
		))
		k := testKind(t, resp, "balances")
		testStatus(t, k, 6, api.StatusSkipped, testExistsReason)
		testStatus(t, k, 7, api.StatusReady, "")
		testStatus(t, k, 8, api.StatusSkipped, testExistsReason)
		lines := testCheckEntry(t, testOneEntry(t, resp, api.KindIncomeExpenses))
		if got := testNet(t, lines["snapsales000001"]); got != -10000 {
			t.Errorf("Sales line net %d, want -10000", got)
		}
		if got := testNet(t, lines[testOBE]); got != 10000 {
			t.Errorf("Opening Balance Equity line net %d, want 10000", got)
		}
		if len(lines) != 2 {
			t.Errorf("%d lines, want 2 (Sales, Opening Balance Equity)", len(lines))
		}
		testNoGroup(t, resp, "balances")
	})
	t.Run("no Opening Balance Equity account", func(t *testing.T) {
		var accounts []api.SnapshotAccount
		for _, a := range testBalanceAccounts {
			if a.DetailType != "opening_balance_equity" {
				accounts = append(accounts, a)
			}
		}
		snap := api.Snapshot{Accounts: accounts}
		snap.OpeningBalanceID, snap.OpeningBalanceStatus, snap.OpeningBalanceMemo, snap.OpeningBalanceDate = "abc", "posted", testOpeningMemo, testCaseDate
		resp := testPlan(t, snap, testBalancesFile(t, "Nov 29, 2026",
			[3]string{"QBO case Checking", "100.00", ""},
			[3]string{"QBO case Sales", "", "100.00"},
		))
		k := testKind(t, resp, "balances")
		testStatus(t, k, 6, api.StatusSkipped, testExistsReason)
		testStatus(t, k, 7, api.StatusError, "No Opening Balance Equity account.")
		if len(resp.Writes) != 0 {
			t.Errorf("%d groups, want none", len(resp.Writes))
		}
	})
}

// testManyBanks is a snapshot of n bank accounts and Opening Balance Equity,
// and a trial balance of a 1.00 debit on each bank and a 5.00 credit on
// Opening Balance Equity: an entry of n+1 lines.
func testManyBanks(t *testing.T, n int) (api.Snapshot, File) {
	t.Helper()
	snap := api.Snapshot{Accounts: []api.SnapshotAccount{{ID: testOBE, FullName: "QBO case Opening Balance Equity", Type: "equity", DetailType: "opening_balance_equity"}}}
	var rows [][3]string
	for i := range n {
		name := fmt.Sprintf("QBO case Bank %04d", i+1)
		snap.Accounts = append(snap.Accounts, api.SnapshotAccount{ID: fmt.Sprintf("snapbank%07d", i+1), FullName: name, Type: "bank", DetailType: "checking"})
		rows = append(rows, [3]string{name, "1.00", ""})
	}
	rows = append(rows, [3]string{"QBO case Opening Balance Equity", "", "5.00"})
	return snap, testBalancesFile(t, "Nov 29, 2026", rows...)
}

func TestPlanBalances_PostRules(t *testing.T) {
	t.Run("an inactive account", func(t *testing.T) {
		resp := testPlan(t, testBalanceSnapshot(), testBalancesFile(t, "Nov 29, 2026",
			[3]string{"QBO case Checking", "100.00", ""},
			[3]string{"QBO case Old", "5.00", ""},
		))
		k := testKind(t, resp, "balances")
		testStatus(t, k, 6, api.StatusReady, "")
		testStatus(t, k, 7, api.StatusError, "QBO case Old is inactive in Books.")
		if _, has := testCheckEntry(t, testOneEntry(t, resp, "balances"))["snapold00000001"]; has {
			t.Error("a line for the inactive account, want none")
		}
	})
	t.Run("a second row of an inactive account", func(t *testing.T) {
		resp := testPlan(t, testBalanceSnapshot(), testBalancesFile(t, "Nov 29, 2026",
			[3]string{"QBO case Checking", "100.00", ""},
			[3]string{"QBO case Old", "5.00", ""},
			[3]string{"QBO case Old", "3.00", ""},
		))
		k := testKind(t, resp, "balances")
		testStatus(t, k, 7, api.StatusError, "QBO case Old is inactive in Books.")
		testStatus(t, k, 8, api.StatusError, fmt.Sprintf(msgSameNameF, 7))
	})
	t.Run("1,001 lines", func(t *testing.T) {
		snap, file := testManyBanks(t, 1000)
		resp := testPlan(t, snap, file)
		k := testKind(t, resp, "balances")
		if len(k.Rows) != 1001 || k.Errors != 1001 {
			t.Errorf("rows %d, Errors %d; want 1001 Errors", len(k.Rows), k.Errors)
		}
		const want = "Books takes at most 1,000 lines in one entry; the file has 1001."
		for _, r := range k.Rows {
			if r.Status != api.StatusError || r.Reason != want {
				t.Errorf("row %d: status %q, reason %q; want Error %q", r.Row, r.Status, r.Reason, want)
				break
			}
		}
		if n := len(testEntries(t, resp, "balances")); n != 0 {
			t.Errorf("%d opening entries, want none", n)
		}
	})
	t.Run("1,000 lines", func(t *testing.T) {
		snap, file := testManyBanks(t, 999)
		resp := testPlan(t, snap, file)
		if k := testKind(t, resp, "balances"); k.Ready != 1000 {
			t.Errorf("Ready %d, want 1000", k.Ready)
		}
		e := testOneEntry(t, resp, "balances")
		if len(e.lines) != 1000 {
			t.Errorf("%d lines, want 1000", len(e.lines))
		}
		testCheckEntry(t, e)
	})
	t.Run("fewer than 2 lines", func(t *testing.T) {
		resp := testPlan(t, testBalanceSnapshot(), testBalancesFile(t, "Nov 29, 2026",
			[3]string{"QBO case Opening Balance Equity", "", "5.00"},
		))
		testStatus(t, testKind(t, resp, "balances"), 6, api.StatusSkipped, "no balance")
		if len(resp.Writes) != 0 {
			t.Errorf("%d groups, want none: an entry of one line is not written", len(resp.Writes))
		}
	})
}
