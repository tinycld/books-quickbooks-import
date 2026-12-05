package qbo

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The plan of the chart of accounts. The helpers of this file serve the other
// plan tests of the package too.

// testDate is the Starting date of the real Online set (round 2);
// testCaseDate is that of the qbo-cases files and the tests' own tables.
const (
	testDate     = "2026-12-02"
	testCaseDate = "2026-11-29"
)

// testCounter is the NewID of every plan test: id0000000000001,
// id0000000000002, …
func testCounter() func() string {
	n := 0
	return func() string {
		n++
		return fmt.Sprintf("id%013d", n)
	}
}

func testCSV(t *testing.T, rows ...[]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.WriteAll(rows); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// testFile is the File of a kind with the mapping Inspect suggests for it,
// changed by overrides.
func testFile(t *testing.T, kind, name string, data []byte, overrides map[string]int) File {
	t.Helper()
	got := Inspect(name, data, kind)
	if got.Kind != kind {
		t.Fatalf("%s: Inspect kind = %q (problem %q), want %q", name, got.Kind, got.Problem, kind)
	}
	mapping := map[string]int{}
	for id, column := range got.Mapping {
		mapping[id] = column
	}
	for id, column := range overrides {
		mapping[id] = column
	}
	return File{Kind: kind, Name: name, Data: data, Mapping: mapping, DateFormat: got.DateFormat}
}

func testRealFile(t *testing.T, kind, name string) File {
	t.Helper()
	return testFile(t, kind, name, fileBytes(t, testRealDir, name), nil)
}

func testPlanOn(t *testing.T, date string, snapshot api.Snapshot, files ...File) api.PlanResponse {
	t.Helper()
	req := api.PlanRequest{Date: date, Snapshot: snapshot, IncomeAndExpenses: true}
	for _, f := range files {
		req.Files = append(req.Files, api.PlanFile{Kind: f.Kind, Part: f.Name, Mapping: f.Mapping, DateFormat: f.DateFormat})
	}
	resp, err := Planner{NewID: testCounter()}.Plan(req, files)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	return resp
}

// testPlan plans the case files on their Starting date.
func testPlan(t *testing.T, snapshot api.Snapshot, files ...File) api.PlanResponse {
	t.Helper()
	return testPlanOn(t, testCaseDate, snapshot, files...)
}

// testRealPlan plans files of the real set on its Starting date.
func testRealPlan(t *testing.T, snapshot api.Snapshot, files ...File) api.PlanResponse {
	t.Helper()
	return testPlanOn(t, testDate, snapshot, files...)
}

// testProbe adds a planLater step that hands the run to probe, for the one
// plan of the test.
func testProbe(t *testing.T, probe func(r *run)) {
	t.Helper()
	saved := planLater
	planLater = append(append([]func(r *run){}, saved...), probe)
	t.Cleanup(func() { planLater = saved })
}

func testKind(t *testing.T, resp api.PlanResponse, kind string) api.PlanKind {
	t.Helper()
	for _, k := range resp.Kinds {
		if k.Kind == kind {
			return k
		}
	}
	t.Fatalf("the plan has no kind %q: %+v", kind, resp.Kinds)
	return api.PlanKind{}
}

func testRow(t *testing.T, k api.PlanKind, row int) api.PlanRow {
	t.Helper()
	for _, r := range k.Rows {
		if r.Row == row {
			return r
		}
	}
	t.Fatalf("%s: no row %d in %+v", k.Kind, row, k.Rows)
	return api.PlanRow{}
}

func testStatus(t *testing.T, k api.PlanKind, row int, status, reason string) {
	t.Helper()
	got := testRow(t, k, row)
	if got.Status != status || got.Reason != reason {
		t.Errorf("%s row %d (%s): status %q, reason %q; want %q, %q", k.Kind, row, got.Name, got.Status, got.Reason, status, reason)
	}
}

// testWrites is every write of the groups of a kind, in order.
func testWrites(resp api.PlanResponse, kind string) []api.RecordWrite {
	var out []api.RecordWrite
	for _, g := range resp.Writes {
		if g.Kind == kind {
			out = append(out, g.Writes...)
		}
	}
	return out
}

func testBody(t *testing.T, w api.RecordWrite) map[string]any {
	t.Helper()
	var b map[string]any
	if err := json.Unmarshal([]byte(w.Body), &b); err != nil {
		t.Fatalf("body of %s is not a JSON object: %v: %s", w.ID, err, w.Body)
	}
	return b
}

// testWriteOf is the last write of the file row (the record of the row is
// written after the parents it makes) and its body.
func testWriteOf(t *testing.T, resp api.PlanResponse, kind string, row int) (api.RecordWrite, map[string]any) {
	t.Helper()
	var found *api.RecordWrite
	for _, w := range testWrites(resp, kind) {
		if w.Row == row {
			w := w
			found = &w
		}
	}
	if found == nil {
		t.Fatalf("%s: no write of row %d", kind, row)
	}
	return *found, testBody(t, *found)
}

func testKeys(b map[string]any) []string {
	keys := make([]string, 0, len(b))
	for k := range b {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func testHasNote(resp api.PlanResponse, note string) int {
	n := 0
	for _, got := range resp.Notes {
		if got == note {
			n++
		}
	}
	return n
}

// testSnapshotFrom is the snapshot of a Books that holds the records of the
// writes of a plan: each account with its id and full name, each product
// with its id and name.
func testSnapshotFrom(t *testing.T, resp api.PlanResponse) api.Snapshot {
	t.Helper()
	var snap api.Snapshot
	type account struct{ name, parent string }
	accounts := map[string]account{}
	var order []string
	bodies := map[string]map[string]any{}
	for _, w := range testWrites(resp, "accounts") {
		b := testBody(t, w)
		bodies[w.ID] = b
		parent, _ := b["parent"].(string)
		name, _ := b["name"].(string)
		accounts[w.ID] = account{name: name, parent: parent}
		order = append(order, w.ID)
	}
	fullName := func(id string) string {
		var parts []string
		for id != "" {
			a, ok := accounts[id]
			if !ok {
				t.Fatalf("account %s has a parent that the plan does not write", id)
			}
			parts = append([]string{a.name}, parts...)
			id = a.parent
		}
		return strings.Join(parts, ":")
	}
	for _, id := range order {
		b := bodies[id]
		number, _ := b["number"].(string)
		typ, _ := b["type"].(string)
		detail, _ := b["detail_type"].(string)
		snap.Accounts = append(snap.Accounts, api.SnapshotAccount{
			ID: id, Number: number, FullName: fullName(id), Type: typ, DetailType: detail, Parent: accounts[id].parent,
		})
	}
	for _, w := range testWrites(resp, "products") {
		b := testBody(t, w)
		name, _ := b["name"].(string)
		typ, _ := b["type"].(string)
		snap.Products = append(snap.Products, api.SnapshotProduct{ID: w.ID, Name: name, Type: typ})
	}
	return snap
}

// testAccountsCSV is an account list with a number column. Data row i is
// file row i+2.
func testAccountsCSV(t *testing.T, rows ...[]string) []byte {
	t.Helper()
	all := append([][]string{{"Account Name", "Type", "Detail type", "Number", "Description"}}, rows...)
	return testCSV(t, all...)
}

func testAccountsFile(t *testing.T, rows ...[]string) File {
	t.Helper()
	return testFile(t, "accounts", "case-accounts.csv", testAccountsCSV(t, rows...), nil)
}

func testAccountPlan(t *testing.T, snapshot api.Snapshot, rows ...[]string) (api.PlanResponse, api.PlanKind) {
	t.Helper()
	resp := testPlan(t, snapshot, testAccountsFile(t, rows...))
	return resp, testKind(t, resp, "accounts")
}

type testDetailType struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type testAccountType struct {
	Key         string           `json:"key"`
	Label       string           `json:"label"`
	DetailTypes []testDetailType `json:"detailTypes"`
}

// testAccountTypes reads the package's copy of the Books table.
func testAccountTypes(t *testing.T) map[string]testAccountType {
	t.Helper()
	data, err := os.ReadFile("account_types.json")
	if err != nil {
		t.Fatalf("read account_types.json: %v", err)
	}
	var list []testAccountType
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatalf("account_types.json: %v", err)
	}
	out := map[string]testAccountType{}
	for _, at := range list {
		out[at.Key] = at
	}
	return out
}

func testDetailLabel(t *testing.T, types map[string]testAccountType, typ, key string) string {
	t.Helper()
	for _, dt := range types[typ].DetailTypes {
		if dt.Key == key {
			return dt.Label
		}
	}
	t.Fatalf("account_types.json: %s has no detail type %s", typ, key)
	return ""
}

func TestPlanAccounts_RealFile(t *testing.T) {
	resp := testRealPlan(t, api.Snapshot{}, testRealFile(t, "accounts", "testdrive-accounts.csv"))
	k := testKind(t, resp, "accounts")
	if len(k.Rows) != 89 {
		t.Fatalf("%d rows, want the 89 accounts of the file", len(k.Rows))
	}
	for _, r := range k.Rows {
		if r.Status != api.StatusReady {
			t.Errorf("row %d (%s): status %q, reason %q; want ready", r.Row, r.Name, r.Status, r.Reason)
		}
	}
	if k.Ready != len(k.Rows) {
		t.Errorf("Ready = %d, want %d", k.Ready, len(k.Rows))
	}
	position := map[string]int{}
	var writes []api.RecordWrite
	for _, g := range resp.Writes {
		if g.Kind != "accounts" {
			t.Errorf("a group of kind %q, want accounts only", g.Kind)
		}
		if len(g.Writes) == 0 || len(g.Writes) > 200 {
			t.Errorf("a group of %d writes, want 1 to 200", len(g.Writes))
		}
		for _, w := range g.Writes {
			if w.Collection != "books_accounts" || w.Op != api.OpCreate {
				t.Errorf("write %s: %s %s, want create books_accounts", w.ID, w.Op, w.Collection)
			}
			if len(w.ID) != 15 {
				t.Errorf("write id %q has %d characters, want 15", w.ID, len(w.ID))
			}
			if _, seen := position[w.ID]; seen {
				t.Errorf("write id %q is used twice", w.ID)
			}
			position[w.ID] = len(writes)
			writes = append(writes, w)
		}
	}
	for i, w := range writes {
		parent, _ := testBody(t, w)["parent"].(string)
		if parent == "" {
			continue
		}
		at, ok := position[parent]
		if !ok || at >= i {
			t.Errorf("write %d (%s) has the parent %s, which is not written before it", i, w.Name, parent)
		}
	}
	if len(writes) != k.Ready {
		t.Errorf("%d writes, want one for each of the %d Ready rows", len(writes), k.Ready)
	}
}

func TestPlanAccounts_XLSXEqualsCSV(t *testing.T) {
	fromCSV := testRealPlan(t, api.Snapshot{}, testRealFile(t, "accounts", "testdrive-accounts.csv"))
	fromXLSX := testRealPlan(t, api.Snapshot{}, testRealFile(t, "accounts", "testdrive-accounts.xlsx"))
	if len(fromCSV.Kinds) == 0 || len(fromCSV.Kinds[0].Rows) == 0 {
		t.Fatalf("the plan of the csv has no rows: %+v", fromCSV.Kinds)
	}
	if !reflect.DeepEqual(fromCSV.Kinds, fromXLSX.Kinds) {
		t.Errorf("the rows of the .xlsx differ from the rows of the .csv:\n csv: %+v\nxlsx: %+v", fromCSV.Kinds, fromXLSX.Kinds)
	}
	if !reflect.DeepEqual(fromCSV.Writes, fromXLSX.Writes) {
		t.Errorf("the writes of the .xlsx differ from the writes of the .csv:\n csv: %+v\nxlsx: %+v", fromCSV.Writes, fromXLSX.Writes)
	}
	if !reflect.DeepEqual(fromCSV, fromXLSX) {
		t.Errorf("the plan of the .xlsx differs from the plan of the .csv")
	}
}

func TestPlanAccounts_MatchesBooksAccounts(t *testing.T) {
	t.Run("by number", func(t *testing.T) {
		snap := api.Snapshot{Accounts: []api.SnapshotAccount{{ID: "snapnumber00001", Number: "1000", FullName: "Other name", Type: "bank", DetailType: "checking"}}}
		resp, k := testAccountPlan(t, snap, []string{"Cash at bank", "Bank", "Checking", "1000", ""})
		testStatus(t, k, 2, api.StatusSkipped, "already exists")
		if n := len(testWrites(resp, "accounts")); n != 0 {
			t.Errorf("%d writes, want none for a matched row", n)
		}
	})
	t.Run("by full name without case", func(t *testing.T) {
		snap := api.Snapshot{Accounts: []api.SnapshotAccount{{ID: "snaputility0001", FullName: "utilities", Type: "expense", DetailType: "utilities"}}}
		_, k := testAccountPlan(t, snap, []string{"Utilities", "Expenses", "Utilities", "", ""})
		testStatus(t, k, 2, api.StatusSkipped, "already exists")
	})
	t.Run("by number and name once", func(t *testing.T) {
		snap := api.Snapshot{Accounts: []api.SnapshotAccount{{ID: "snaploan0000001", Number: "2000", FullName: "Loan", Type: "other_current_liability", DetailType: "short_term_loan"}}}
		resp, k := testAccountPlan(t, snap, []string{"Loan", "Other Current Liabilities", "", "2000", ""})
		testStatus(t, k, 2, api.StatusSkipped, "already exists")
		if len(k.Rows) != 1 || k.Skipped != 1 || k.Ready != 0 || k.Errors != 0 {
			t.Errorf("rows %d, Ready %d, Skipped %d, Errors %d; want the one row skipped once", len(k.Rows), k.Ready, k.Skipped, k.Errors)
		}
		if n := len(testWrites(resp, "accounts")); n != 0 {
			t.Errorf("%d writes, want none", n)
		}
	})
}

func TestPlanAccounts_Levels(t *testing.T) {
	t.Run("five levels", func(t *testing.T) {
		resp, k := testAccountPlan(t, api.Snapshot{}, []string{"A:B:C:D:E", "Expenses", "", "", ""})
		testStatus(t, k, 2, api.StatusReady, "")
		writes := testWrites(resp, "accounts")
		if len(writes) != 5 {
			t.Fatalf("%d writes, want 5 (A, B, C, D, E)", len(writes))
		}
		parent := ""
		for i, leaf := range []string{"A", "B", "C", "D", "E"} {
			b := testBody(t, writes[i])
			got, _ := b["parent"].(string)
			if b["name"] != leaf || got != parent {
				t.Errorf("write %d: name %v, parent %q; want %s under %q", i, b["name"], got, leaf, parent)
			}
			parent = writes[i].ID
		}
	})
	t.Run("six levels", func(t *testing.T) {
		resp, k := testAccountPlan(t, api.Snapshot{}, []string{"A:B:C:D:E:F", "Expenses", "", "", ""})
		testStatus(t, k, 2, api.StatusError, "An account name has at most 5 levels.")
		if n := len(testWrites(resp, "accounts")); n != 0 {
			t.Errorf("%d writes, want none for an Error row", n)
		}
	})
	t.Run("parent in an Error row", func(t *testing.T) {
		_, k := testAccountPlan(t, api.Snapshot{},
			[]string{"Broken", "Mystery", "", "", ""},
			[]string{"Broken:Child", "Expenses", "", "", ""},
		)
		testStatus(t, k, 2, api.StatusError, "QuickBooks type Mystery is not known.")
		testStatus(t, k, 3, api.StatusError, "No account named Broken.")
	})
}

func TestPlanAccounts_ParentInBooks(t *testing.T) {
	snap := api.Snapshot{Accounts: []api.SnapshotAccount{{ID: "snapparent00001", FullName: "Utilities", Type: "expense", DetailType: "utilities"}}}
	resp, k := testAccountPlan(t, snap, []string{"Utilities:Water", "Expenses", "Utilities", "", ""})
	testStatus(t, k, 2, api.StatusReady, "")
	if n := len(testWrites(resp, "accounts")); n != 1 {
		t.Errorf("%d writes, want the one of the child", n)
	}
	_, b := testWriteOf(t, resp, "accounts", 2)
	if b["parent"] != "snapparent00001" || b["name"] != "Water" {
		t.Errorf("body %v, want name Water under the snapshot id snapparent00001", b)
	}
}

func TestPlanAccounts_TypeTable(t *testing.T) {
	cases := []struct{ quickbooks, books string }{
		{"Bank", "bank"},
		{"Accounts receivable (A/R)", "accounts_receivable"},
		{"Other Current Assets", "other_current_asset"},
		{"Fixed Assets", "fixed_asset"},
		{"Other Assets", "other_asset"},
		{"Accounts payable (A/P)", "accounts_payable"},
		{"Credit Card", "credit_card"},
		{"Other Current Liabilities", "other_current_liability"},
		{"Long Term Liabilities", "long_term_liability"},
		{"Equity", "equity"},
		{"Income", "income"},
		{"Cost of Goods Sold", "cost_of_goods_sold"},
		{"Expenses", "expense"},
		{"Other Income", "other_income"},
		{"Other Expense", "other_expense"},
		// Singular, plural and case.
		{"BANK", "bank"},
		{"Accounts receivable", "accounts_receivable"},
		{"A/R", "accounts_receivable"},
		{"accounts payable", "accounts_payable"},
		{"A/P", "accounts_payable"},
		{"Other Current Asset", "other_current_asset"},
		{"fixed asset", "fixed_asset"},
		{"Other Asset", "other_asset"},
		{"Other Current Liability", "other_current_liability"},
		{"Long Term Liability", "long_term_liability"},
		{"Long-term liabilities", "long_term_liability"},
		{"cost of goods sold", "cost_of_goods_sold"},
		{"Expense", "expense"},
		{"Other Expenses", "other_expense"},
		{"OTHER INCOME", "other_income"},
	}
	var rows [][]string
	for i, c := range cases {
		detail := ""
		if strings.EqualFold(c.books, "bank") {
			detail = "Checking"
		}
		rows = append(rows, []string{fmt.Sprintf("Type case %02d", i), c.quickbooks, detail, "", ""})
	}
	rows = append(rows, []string{"Type case odd", "Mystery", "", "", ""})
	resp, k := testAccountPlan(t, api.Snapshot{}, rows...)
	for i, c := range cases {
		row := i + 2
		got := testRow(t, k, row)
		if got.Status != api.StatusReady {
			t.Errorf("type %q: status %q, reason %q; want ready", c.quickbooks, got.Status, got.Reason)
			continue
		}
		_, b := testWriteOf(t, resp, "accounts", row)
		if b["type"] != c.books {
			t.Errorf("type %q: Books type %v, want %s", c.quickbooks, b["type"], c.books)
		}
	}
	testStatus(t, k, len(cases)+2, api.StatusError, "QuickBooks type Mystery is not known.")
}

func TestPlanAccounts_DetailType(t *testing.T) {
	types := testAccountTypes(t)
	firstOther := ""
	for _, dt := range types["expense"].DetailTypes {
		if strings.HasPrefix(dt.Key, "other") {
			firstOther = dt.Key
			break
		}
	}
	if firstOther == "" {
		t.Fatal("account_types.json: expense has no detail type whose key starts with other")
	}
	otherLabel := testDetailLabel(t, types, "expense", firstOther)
	owners := testDetailLabel(t, types, "equity", "owners_equity")
	cases := []struct {
		quickbooksType, quickbooksDetail string
		books, detail                    string
	}{
		{"Bank", "Checking", "checking", ""},
		{"Expenses", "Zebra", firstOther, "Detail type Zebra is not in Books: set to " + otherLabel + "."},
		{"Equity", "Partner's Equity", "owners_equity", "Detail type Partner's Equity is not in Books: set to " + owners + "."},
		{"Accounts receivable (A/R)", "Zebra", "accounts_receivable", "Detail type Zebra is not in Books: set to " + testDetailLabel(t, types, "accounts_receivable", "accounts_receivable") + "."},
		{"Accounts payable (A/P)", "Zebra", "accounts_payable", "Detail type Zebra is not in Books: set to " + testDetailLabel(t, types, "accounts_payable", "accounts_payable") + "."},
		{"Credit Card", "Zebra", "credit_card", "Detail type Zebra is not in Books: set to " + testDetailLabel(t, types, "credit_card", "credit_card") + "."},
		{"Expenses", "", firstOther, "No detail type: set to " + otherLabel + "."},
		{"Equity", "", "owners_equity", "No detail type: set to " + owners + "."},
	}
	var rows [][]string
	for i, c := range cases {
		rows = append(rows, []string{fmt.Sprintf("Detail case %d", i), c.quickbooksType, c.quickbooksDetail, "", ""})
	}
	resp, k := testAccountPlan(t, api.Snapshot{}, rows...)
	for i, c := range cases {
		row := i + 2
		got := testRow(t, k, row)
		if got.Status != api.StatusReady || got.Detail != c.detail {
			t.Errorf("%s / %q: status %q, detail %q; want ready, %q", c.quickbooksType, c.quickbooksDetail, got.Status, got.Detail, c.detail)
			continue
		}
		_, b := testWriteOf(t, resp, "accounts", row)
		if b["detail_type"] != c.books {
			t.Errorf("%s / %q: detail_type %v, want %s", c.quickbooksType, c.quickbooksDetail, b["detail_type"], c.books)
		}
	}
}

func TestPlanAccounts_OneRetainedEarnings(t *testing.T) {
	snap := api.Snapshot{Accounts: []api.SnapshotAccount{{ID: "snapretained001", FullName: "Profit kept", Type: "equity", DetailType: "retained_earnings"}}}
	probed := false
	var gotID string
	var gotOK bool
	testProbe(t, func(r *run) {
		probed = true
		gotID, _, _, gotOK = r.accountByName("Retained Earnings")
	})
	resp, k := testAccountPlan(t, snap, []string{"Retained Earnings", "Equity", "Retained Earnings", "", ""})
	testStatus(t, k, 2, api.StatusSkipped, "Books has a Retained earnings account already")
	if n := len(testWrites(resp, "accounts")); n != 0 {
		t.Errorf("%d writes, want none: Books refuses a second Retained earnings account", n)
	}
	if !probed {
		t.Fatal("Plan did not call the planLater step")
	}
	if !gotOK || gotID != "snapretained001" {
		t.Errorf("accountByName(Retained Earnings) = %q, %v; want the Books account snapretained001", gotID, gotOK)
	}
}

func TestPlanAccounts_DuplicateName(t *testing.T) {
	resp, k := testAccountPlan(t, api.Snapshot{},
		[]string{"Supplies", "Expenses", "", "", ""},
		[]string{"Rent", "Expenses", "", "", ""},
		[]string{"Supplies", "Expenses", "", "", ""},
	)
	testStatus(t, k, 2, api.StatusReady, "")
	testStatus(t, k, 4, api.StatusError, "Row 2 has the same name.")
	if n := len(testWrites(resp, "accounts")); n != 2 {
		t.Errorf("%d writes, want 2 (the second Supplies is an Error)", n)
	}
}

func TestPlanAccounts_BooksRules(t *testing.T) {
	snap := api.Snapshot{Accounts: []api.SnapshotAccount{
		{ID: "snaptruck000001", FullName: "Truck", Type: "fixed_asset", DetailType: "vehicles"},
		{ID: "snapold00000001", FullName: "Old", Type: "expense", DetailType: "utilities", Inactive: true},
		{ID: "snaprent0000001", Number: "6100", FullName: "Rent", Type: "expense", DetailType: "rent_lease"},
	}}
	longName := strings.Repeat("N", 201)
	longDescription := strings.Repeat("d", 1001)
	resp, k := testAccountPlan(t, snap,
		[]string{"Vehicles", "Fixed Assets", "Vehicles", "", ""},
		[]string{"Vehicles:Fuel", "Expenses", "Auto", "", ""},
		[]string{"Truck:Gas", "Expenses", "Auto", "", ""},
		[]string{"Old:New", "Expenses", "Utilities", "", ""},
		[]string{"Rent", "Expenses", "Rent or Lease", "6200", ""},
		[]string{longName, "Expenses", "", "", ""},
		[]string{"Long notes", "Expenses", "", "", longDescription},
	)
	testStatus(t, k, 2, api.StatusReady, "")
	testStatus(t, k, 3, api.StatusError, "The type must be the type of Vehicles.")
	testStatus(t, k, 4, api.StatusError, "The type must be the type of Truck.")
	testStatus(t, k, 5, api.StatusError, "Old is inactive in Books.")
	testStatus(t, k, 6, api.StatusError, "Books has an account named Rent with another number.")
	testStatus(t, k, 7, api.StatusError, "The name is over 200 characters.")
	testStatus(t, k, 8, api.StatusReady, "")
	if got := testRow(t, k, 8).Detail; !strings.Contains(got, "Description cut to 1,000 characters.") {
		t.Errorf("row 8 detail %q, want it to say the description is cut", got)
	}
	_, b := testWriteOf(t, resp, "accounts", 8)
	if d, _ := b["description"].(string); d != longDescription[:1000] {
		t.Errorf("description has %d characters, want the first 1000", len(d))
	}
}

func TestPlanAccounts_Body(t *testing.T) {
	const numberDetail = "Number not imported: Books takes letters, digits, dots and dashes, at most 20."
	resp, k := testAccountPlan(t, api.Snapshot{},
		[]string{"Utilities", "Expenses", "Utilities", "6200", ""},
		[]string{"Utilities:Water", "Expenses", "Utilities", "6300", "Water bills"},
		[]string{"Odd number", "Expenses", "Utilities", "AB_1", ""},
		[]string{"Long number", "Expenses", "Utilities", "123456789012345678901", ""},
		[]string{"Dotted number", "Expenses", "Utilities", "1.2-A", ""},
	)
	allowed := map[string]bool{"id": true, "name": true, "number": true, "type": true, "detail_type": true, "parent": true, "description": true, "inactive": true}
	for _, w := range testWrites(resp, "accounts") {
		for _, key := range testKeys(testBody(t, w)) {
			if !allowed[key] {
				t.Errorf("write %s (%s) has the key %q (Books refuses currency and full_name)", w.ID, w.Name, key)
			}
		}
	}
	parentWrite, _ := testWriteOf(t, resp, "accounts", 2)
	_, b := testWriteOf(t, resp, "accounts", 3)
	wantKeys := []string{"description", "detail_type", "id", "name", "number", "parent", "type"}
	if got := testKeys(b); !reflect.DeepEqual(got, wantKeys) {
		t.Errorf("keys %v, want %v", got, wantKeys)
	}
	want := map[string]any{
		"id": testWriteIDOf(t, resp, 3), "name": "Water", "number": "6300", "type": "expense",
		"detail_type": "utilities", "parent": parentWrite.ID, "description": "Water bills",
	}
	if !reflect.DeepEqual(b, want) {
		t.Errorf("body %v, want %v", b, want)
	}
	for _, row := range []int{4, 5} {
		got := testRow(t, k, row)
		if got.Status != api.StatusReady || !strings.Contains(got.Detail, numberDetail) {
			t.Errorf("row %d: status %q, detail %q; want ready and %q", row, got.Status, got.Detail, numberDetail)
		}
		if _, b := testWriteOf(t, resp, "accounts", row); b["number"] != nil {
			t.Errorf("row %d: number %v, want none", row, b["number"])
		}
	}
	if _, b := testWriteOf(t, resp, "accounts", 6); b["number"] != "1.2-A" {
		t.Errorf("row 6: number %v, want 1.2-A", b["number"])
	}
}

func testWriteIDOf(t *testing.T, resp api.PlanResponse, row int) string {
	t.Helper()
	w, _ := testWriteOf(t, resp, "accounts", row)
	return w.ID
}

// A row's number is its row in the file: a quoted cell that holds a line
// break is one row, as in the .xlsx of the same rows.
func TestPlanAccounts_RowNumbersWithLineBreakInCell(t *testing.T) {
	t.Run("multi-line cell", func(t *testing.T) {
		resp, k := testAccountPlan(t, api.Snapshot{},
			[]string{"First", "Expenses", "", "", "line one\nline two"},
			[]string{"Second", "Expenses", "", "", ""},
			[]string{"Second", "Expenses", "", "", ""},
		)
		var numbers []int
		for _, r := range k.Rows {
			numbers = append(numbers, r.Row)
		}
		if !reflect.DeepEqual(numbers, []int{2, 3, 4}) {
			t.Errorf("row numbers %v, want [2 3 4]: %+v", numbers, k.Rows)
		}
		testStatus(t, k, 2, api.StatusReady, "")
		testStatus(t, k, 3, api.StatusReady, "")
		testStatus(t, k, 4, api.StatusError, "Row 3 has the same name.")
		if _, b := testWriteOf(t, resp, "accounts", 2); b["description"] != "line one\nline two" {
			t.Errorf("description %q, want the two lines of the cell", b["description"])
		}
	})
	t.Run("blank line after a multi-line cell", func(t *testing.T) {
		data := testAccountsCSV(t,
			[]string{"First", "Expenses", "", "", "line one\nline two"},
		)
		data = append(data, '\n')
		data = append(data, testCSV(t, []string{"Second", "Expenses", "", "", ""})...)
		resp := testPlan(t, api.Snapshot{}, testFile(t, "accounts", "case-accounts.csv", data, nil))
		k := testKind(t, resp, "accounts")
		var numbers []int
		for _, r := range k.Rows {
			numbers = append(numbers, r.Row)
		}
		if !reflect.DeepEqual(numbers, []int{2, 4}) {
			t.Errorf("row numbers %v, want [2 4] (row 3 is the blank line): %+v", numbers, k.Rows)
		}
	})
}

// A child row that is above its parent row in the file is still written
// after its parent.
func TestPlanAccounts_ChildRowBeforeParentRow(t *testing.T) {
	resp, k := testAccountPlan(t, api.Snapshot{},
		[]string{"QBO case Parent:QBO case Child", "Expenses", "", "", ""},
		[]string{"QBO case Parent", "Expenses", "", "", ""},
	)
	testStatus(t, k, 2, api.StatusReady, "")
	testStatus(t, k, 3, api.StatusReady, "")
	writes := testWrites(resp, "accounts")
	if len(writes) != 2 {
		t.Fatalf("%d writes, want 2 (the parent and the child): %+v", len(writes), writes)
	}
	parent, _ := testWriteOf(t, resp, "accounts", 3)
	child, b := testWriteOf(t, resp, "accounts", 2)
	if writes[0].ID != parent.ID || writes[1].ID != child.ID {
		t.Errorf("writes %s, %s; want the parent %s first, then the child %s", writes[0].ID, writes[1].ID, parent.ID, child.ID)
	}
	if b["parent"] != parent.ID || b["name"] != "QBO case Child" {
		t.Errorf("child body %v, want name QBO case Child under %s", b, parent.ID)
	}
}

// The case file of the e2e tests plans as its brief says: 6 Ready, 2 Error.
func TestPlanAccounts_CaseFile(t *testing.T) {
	resp := testPlan(t, api.Snapshot{}, testFile(t, "accounts", "case-accounts.csv", fileBytes(t, testCasesDir, "case-accounts.csv"), nil))
	k := testKind(t, resp, "accounts")
	if len(k.Rows) != 8 || k.Ready != 6 || k.Errors != 2 || k.Skipped != 0 {
		t.Errorf("rows %d, Ready %d, Skipped %d, Errors %d; want 8, 6, 0, 2: %+v", len(k.Rows), k.Ready, k.Skipped, k.Errors, k.Rows)
	}
	for _, r := range k.Rows {
		if r.Status == api.StatusError && r.Reason != "QuickBooks type Mystery is not known." && r.Reason != "An account name has at most 5 levels." {
			t.Errorf("row %d (%s): Error %q, want only QBO case Odd and QBO case Deep in error", r.Row, r.Name, r.Reason)
		}
	}
}
