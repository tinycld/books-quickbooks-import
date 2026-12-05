package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"testing"

	"tinycld.org/cli/exitcode"
	"tinycld.org/packages/books-quickbooks-import/api"
)

// The filters of the reads of an earlier full history, as the spec's data
// table gives them (section 11).
const (
	wantEntriesFilter = "origin = 'manual' && status != 'void' && memo ~ '[QB '"
	wantRecordsFilter = "status != 'void' && memo ~ '[QB '"
)

// historyReads are the collections of the four history lists, by the key of
// the snapshot.
var historyReads = []struct{ key, collection, filter string }{
	{"history_entries", "books_journal_entries", wantEntriesFilter},
	{"history_adjustments", "books_inventory_adjustments", wantRecordsFilter},
	{"history_invoices", "books_invoices", wantRecordsFilter},
	{"history_bills", "books_bills", wantRecordsFilter},
}

// filtersOf are the filters of the list reads of a collection, in order.
func (f *fakeQBO) filtersOf(collection string) []string {
	filters := []string{}
	for _, r := range f.requests {
		if r.Method == http.MethodGet && r.Path == "/api/collections/"+collection+"/records" {
			filters = append(filters, r.Query.Get("filter"))
		}
	}
	return filters
}

// With the history, the snapshot holds the records of an earlier full
// history: those that are not void and whose memo holds the marker.
func TestCutoverPlanWithHistoryReadsTheRecordsOfAnEarlierRun(t *testing.T) {
	f, doc := planFake(t)
	doc["history"] = true
	doc["history_start"] = "2026-01-01"
	f.rows["books_journal_entries"] = append(f.rows["books_journal_entries"],
		map[string]any{"id": "entryhist000001", "number": "JE-7", "date": "2026-02-01", "status": "posted", "origin": "manual", "memo": "QuickBooks Invoice 1001 [QB 7 open]"},
		map[string]any{"id": "entryhist000002", "number": "", "date": "2026-02-02", "status": "draft", "origin": "manual", "memo": "QuickBooks Check 12 [QB 8]"},
		map[string]any{"id": "entryhist000003", "number": "JE-9", "date": "2026-02-03", "status": "void", "origin": "manual", "memo": "QuickBooks Check 13 [QB 9]"},
		map[string]any{"id": "entrymanual0001", "number": "JE-10", "date": "2026-02-04", "status": "posted", "origin": "manual", "memo": "Rent of February"},
	)
	f.rows["books_inventory_adjustments"] = []map[string]any{
		{"id": "adjhist00000001", "number": "ADJ-1", "status": "posted", "kind": "manual", "memo": "QuickBooks Bill 55 [QB 20]"},
		{"id": "adjmanual000001", "number": "ADJ-2", "status": "posted", "kind": "manual", "memo": "Stock count"},
	}
	f.rows["books_invoices"] = []map[string]any{
		{"id": "invhist00000001", "number": "INV-1", "status": "draft", "memo": "QuickBooks Invoice 1001 [QB 7]", "total": 10000},
		{"id": "invhist00000002", "number": "INV-2", "status": "void", "memo": "QuickBooks Invoice 1002 [QB 10]"},
	}
	f.rows["books_bills"] = []map[string]any{
		{"id": "billhist0000001", "number": "BILL-1", "status": "posted", "memo": "QuickBooks Bill 55 [QB 20]", "ref_no": "55"},
	}
	if _, _, err := runCutoverPlan(t, f, doc, "--json"); err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	for _, read := range historyReads {
		filters := f.filtersOf(read.collection)
		if countOf(filters, read.filter) != 1 {
			t.Errorf("%s: filters %q, want one read of %q", read.collection, filters, read.filter)
		}
	}
	request, _ := f.planRequestOf(t)
	if request["history"] != true {
		t.Errorf("request history = %v, want true", request["history"])
	}
	snapshot, _ := request["snapshot"].(map[string]any)
	want := map[string][]any{
		"history_entries": {
			map[string]any{"id": "entryhist000001", "number": "JE-7", "memo": "QuickBooks Invoice 1001 [QB 7 open]", "status": "posted"},
			map[string]any{"id": "entryhist000002", "number": "", "memo": "QuickBooks Check 12 [QB 8]", "status": "draft"},
		},
		"history_adjustments": {map[string]any{"id": "adjhist00000001", "number": "ADJ-1", "memo": "QuickBooks Bill 55 [QB 20]", "status": "posted"}},
		"history_invoices":    {map[string]any{"id": "invhist00000001", "number": "INV-1", "memo": "QuickBooks Invoice 1001 [QB 7]", "status": "draft"}},
		"history_bills":       {map[string]any{"id": "billhist0000001", "number": "BILL-1", "memo": "QuickBooks Bill 55 [QB 20]", "status": "posted"}},
	}
	for key, rows := range want {
		if got, _ := snapshot[key].([]any); !reflect.DeepEqual(got, rows) {
			t.Errorf("snapshot %s = %v\nwant %v", key, snapshot[key], rows)
		}
	}
	// The cutover's fields of the snapshot stay: the history entries are not
	// taken for the income and expenses entry.
	// The opening day of the history start 2026-01-01 is 2025-12-31.
	if snapshot["income_expenses_id"] != "entryincome0002" || snapshot["opening_balance_id"] != "entryopen000001" {
		t.Errorf("snapshot income_expenses_id = %v, opening_balance_id = %v", snapshot["income_expenses_id"], snapshot["opening_balance_id"])
	}
}

// Without the history, the plan does not read the history lists: a cutover
// asks Books for what it asked before.
func TestCutoverPlanWithoutHistoryDoesNotReadTheHistoryRecords(t *testing.T) {
	f, doc := planFake(t)
	if _, _, err := runCutoverPlan(t, f, doc, "--json"); err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	for _, collection := range []string{"books_inventory_adjustments", "books_invoices", "books_bills"} {
		if filters := f.filtersOf(collection); len(filters) != 0 {
			t.Errorf("%s was read %d times, want none", collection, len(filters))
		}
	}
	if filters := f.filtersOf("books_journal_entries"); len(filters) != 2 {
		t.Errorf("books_journal_entries: filters %q, want the two of a cutover", filters)
	}
	// The screen sends [] for the four lists too: a null here would make the
	// two clients differ.
	request, _ := f.planRequestOf(t)
	snapshot, _ := request["snapshot"].(map[string]any)
	for _, read := range historyReads {
		list, ok := snapshot[read.key].([]any)
		if !ok || len(list) != 0 {
			t.Errorf("snapshot %s = %#v, want an empty JSON array", read.key, snapshot[read.key])
		}
	}
}

// With the history and no record of an earlier run, a read finds no rows: the
// four lists still go out as [], never null (ruling R25).
func TestCutoverPlanWithHistoryAndNoEarlierRunSendsEmptyLists(t *testing.T) {
	f, doc := planFake(t)
	doc["history"] = true
	doc["history_start"] = "2026-01-01"
	if _, _, err := runCutoverPlan(t, f, doc, "--json"); err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	request, _ := f.planRequestOf(t)
	snapshot, _ := request["snapshot"].(map[string]any)
	for _, read := range historyReads {
		list, ok := snapshot[read.key].([]any)
		if !ok || len(list) != 0 {
			t.Errorf("snapshot %s = %#v, want an empty JSON array", read.key, snapshot[read.key])
		}
	}
}

// The filters of the reads of the party lines of the history entries and of
// the entries that a posted entry reverses (spec 13.4).
const (
	wantLinesFilter        = "(customer != '' || vendor != '') && entry.origin = 'manual' && entry.status != 'void' && entry.memo ~ '[QB '"
	wantOpeningLinesFilter = "entry.origin = 'opening_balance' && entry.status != 'void'"
	wantReversedFilter     = "status = 'posted' && reverses != '' && reverses.origin = 'manual' && reverses.status != 'void' && reverses.memo ~ '[QB '"
)

// countOf is the number of filters equal to want.
func countOf(filters []string, want string) int {
	n := 0
	for _, filter := range filters {
		if filter == want {
			n++
		}
	}
	return n
}

// snapshotOf decodes the snapshot of the one plan request.
func snapshotOf(t *testing.T, f *fakeQBO) map[string]any {
	t.Helper()
	request, _ := f.planRequestOf(t)
	snapshot, _ := request["snapshot"].(map[string]any)
	return snapshot
}

// requireEmptyArray fails unless the snapshot's key is a JSON [], not null.
func requireEmptyArray(t *testing.T, snapshot map[string]any, key string) {
	t.Helper()
	if list, ok := snapshot[key].([]any); !ok || len(list) != 0 {
		t.Errorf("snapshot %s = %#v, want an empty JSON array", key, snapshot[key])
	}
}

// With the history, the snapshot holds the party lines of the history entries
// and the ids of the history entries that a posted entry reverses.
func TestSnapshotReadsTheHistoryLines(t *testing.T) {
	t.Run("with history", func(t *testing.T) {
		f, doc := planFake(t)
		doc["history"] = true
		doc["history_start"] = "2026-01-01"
		f.rows["books_journal_lines"] = []map[string]any{
			{"id": "linehist0000001", "entry": "entryhist000001", "position": 1, "account": "acctar000000001", "customer": "custacme0000001", "vendor": "", "debit": 17500, "credit": 0, "settles": "linehist0000009"},
			{"id": "linehist0000002", "entry": "entryhist000002", "position": 2, "account": "acctap000000001", "customer": "", "vendor": "vendpaper000001", "debit": 0, "credit": 4250, "settles": ""},
		}
		f.rows["books_journal_entries"] = append(f.rows["books_journal_entries"],
			map[string]any{"id": "entryrev0000001", "status": "posted", "origin": "manual", "memo": "Reversal", "reverses": "entryhist000001"},
			map[string]any{"id": "entryrev0000002", "status": "posted", "origin": "manual", "memo": "Reversal", "reverses": "entryhist000001"},
			map[string]any{"id": "entryrev0000003", "status": "posted", "origin": "manual", "memo": "Reversal", "reverses": "entryhist000002"},
		)
		if _, _, err := runCutoverPlan(t, f, doc, "--json"); err != nil {
			t.Fatalf("exit %d: %v", exitcode.Of(err), err)
		}
		if n := countOf(f.filtersOf("books_journal_lines"), wantLinesFilter); n != 1 {
			t.Errorf("books_journal_lines: %d reads of %q, want 1", n, wantLinesFilter)
		}
		if n := countOf(f.filtersOf("books_journal_entries"), wantReversedFilter); n != 1 {
			t.Errorf("books_journal_entries: %d reads of %q, want 1", n, wantReversedFilter)
		}
		snapshot := snapshotOf(t, f)
		wantLines := []any{
			map[string]any{"id": "linehist0000001", "entry": "entryhist000001", "position": float64(1), "account": "acctar000000001", "customer": "custacme0000001", "vendor": "", "debit": float64(17500), "credit": float64(0), "settles": "linehist0000009"},
			map[string]any{"id": "linehist0000002", "entry": "entryhist000002", "position": float64(2), "account": "acctap000000001", "customer": "", "vendor": "vendpaper000001", "debit": float64(0), "credit": float64(4250), "settles": ""},
		}
		if got, _ := snapshot["history_lines"].([]any); !reflect.DeepEqual(got, wantLines) {
			t.Errorf("snapshot history_lines = %v\nwant %v", snapshot["history_lines"], wantLines)
		}
		wantReversed := []any{"entryhist000001", "entryhist000002"}
		if got, _ := snapshot["history_reversed"].([]any); !reflect.DeepEqual(got, wantReversed) {
			t.Errorf("snapshot history_reversed = %v, want %v", snapshot["history_reversed"], wantReversed)
		}
	})

	t.Run("without history", func(t *testing.T) {
		f, doc := planFake(t)
		if _, _, err := runCutoverPlan(t, f, doc, "--json"); err != nil {
			t.Fatalf("exit %d: %v", exitcode.Of(err), err)
		}
		if n := countOf(f.filtersOf("books_journal_lines"), wantLinesFilter); n != 0 {
			t.Errorf("the history lines were read %d times, want none", n)
		}
		if n := countOf(f.filtersOf("books_journal_entries"), wantReversedFilter); n != 0 {
			t.Errorf("books_journal_entries: %d reads of the reversals, want none", n)
		}
		snapshot := snapshotOf(t, f)
		requireEmptyArray(t, snapshot, "history_lines")
		requireEmptyArray(t, snapshot, "history_reversed")
	})

	t.Run("with history and no rows", func(t *testing.T) {
		f, doc := planFake(t)
		doc["history"] = true
		doc["history_start"] = "2026-01-01"
		if _, _, err := runCutoverPlan(t, f, doc, "--json"); err != nil {
			t.Fatalf("exit %d: %v", exitcode.Of(err), err)
		}
		snapshot := snapshotOf(t, f)
		requireEmptyArray(t, snapshot, "history_lines")
		requireEmptyArray(t, snapshot, "history_reversed")
	})
}

func TestOpeningDay(t *testing.T) {
	for in, want := range map[string]string{
		"2026-03-01": "2026-02-28",
		"2024-03-01": "2024-02-29",
		"2026-01-01": "2025-12-31",
		"2026-11-30": "2026-11-29",
		"":           "",
		"2026-13-01": "",
		"03/01/2026": "",
		"1899-12-31": "",
	} {
		if got := openingDay(in); got != want {
			t.Errorf("openingDay(%q) = %q, want %q", in, got, want)
		}
	}
}

// The snapshot sends the fiscal month of the settings row, 0 when it has none.
func TestSnapshotSendsTheFiscalMonth(t *testing.T) {
	t.Run("a row with the field", func(t *testing.T) {
		f, doc := planFake(t)
		f.rows["books_settings"][0]["fiscal_year_start_month"] = 7
		if _, _, err := runCutoverPlan(t, f, doc, "--json"); err != nil {
			t.Fatalf("exit %d: %v", exitcode.Of(err), err)
		}
		if got := snapshotOf(t, f)["fiscal_year_start_month"]; got != float64(7) {
			t.Errorf("snapshot fiscal_year_start_month = %v, want 7", got)
		}
	})
	t.Run("a row without the field", func(t *testing.T) {
		f, doc := planFake(t)
		delete(f.rows["books_settings"][0], "fiscal_year_start_month")
		if _, _, err := runCutoverPlan(t, f, doc, "--json"); err != nil {
			t.Fatalf("exit %d: %v", exitcode.Of(err), err)
		}
		if got := snapshotOf(t, f)["fiscal_year_start_month"]; got != float64(0) {
			t.Errorf("snapshot fiscal_year_start_month = %v, want 0", got)
		}
	})
}

// The income and expenses entry of a run is the one whose memo names the
// opening day of a history, and the Starting date without one.
func TestSnapshotFindsTheIncomeEntryByTheOpeningDayOfAHistory(t *testing.T) {
	incomeOf := func(t *testing.T, memoDay string, history bool) map[string]any {
		t.Helper()
		f, doc := planFake(t)
		doc["date"] = "2026-11-30"
		f.rows["books_journal_entries"] = []map[string]any{
			{"id": "entryincome0009", "date": "2026-02-28", "status": "draft", "origin": "manual", "memo": fakeIncomeMemoPrefix + memoDay},
		}
		if history {
			doc["history"] = true
			doc["history_start"] = "2026-03-01"
		}
		if _, _, err := runCutoverPlan(t, f, doc, "--json"); err != nil {
			t.Fatalf("exit %d: %v", exitcode.Of(err), err)
		}
		return snapshotOf(t, f)
	}
	t.Run("a history finds the entry of the opening day", func(t *testing.T) {
		snapshot := incomeOf(t, "2026-02-28", true)
		if snapshot["income_expenses_entry"] != true || snapshot["income_expenses_id"] != "entryincome0009" || snapshot["income_expenses_status"] != "draft" {
			t.Errorf("snapshot income entry = %v %v %v, want true entryincome0009 draft", snapshot["income_expenses_entry"], snapshot["income_expenses_id"], snapshot["income_expenses_status"])
		}
	})
	t.Run("no history does not find it", func(t *testing.T) {
		if snapshot := incomeOf(t, "2026-02-28", false); snapshot["income_expenses_entry"] != false || snapshot["income_expenses_id"] != "" {
			t.Errorf("snapshot income entry = %v %v, want false and no id", snapshot["income_expenses_entry"], snapshot["income_expenses_id"])
		}
	})
	t.Run("a history ignores the entry of the Starting date", func(t *testing.T) {
		if snapshot := incomeOf(t, "2026-11-30", true); snapshot["income_expenses_entry"] != false {
			t.Errorf("income_expenses_entry = %v, want false", snapshot["income_expenses_entry"])
		}
	})
	t.Run("a history matches no entry that is not of its opening day", func(t *testing.T) {
		for _, memoDay := range []string{"", "2026-02-28"} {
			f, doc := planFake(t)
			doc["date"] = "2026-11-30"
			doc["history"] = true
			doc["history_start"] = "2026-11-30"
			f.rows["books_journal_entries"] = []map[string]any{
				{"id": "entryincome0008", "date": "2026-02-28", "status": "draft", "origin": "manual", "memo": fakeIncomeMemoPrefix + memoDay},
				{"id": "entryincome0007", "date": "2026-02-28", "status": "draft", "origin": "manual", "memo": ""},
			}
			if _, _, err := runCutoverPlan(t, f, doc, "--json"); err != nil {
				t.Fatalf("exit %d: %v", exitcode.Of(err), err)
			}
			if snapshot := snapshotOf(t, f); snapshot["income_expenses_entry"] != false || snapshot["income_expenses_id"] != "" {
				t.Errorf("memo day %q: snapshot income entry = %v %v, want false and no id", memoDay, snapshot["income_expenses_entry"], snapshot["income_expenses_id"])
			}
		}
	})
	t.Run("no history finds the entry of the Starting date", func(t *testing.T) {
		if snapshot := incomeOf(t, "2026-11-30", false); snapshot["income_expenses_entry"] != true {
			t.Errorf("income_expenses_entry = %v, want true", snapshot["income_expenses_entry"])
		}
	})
}

// With no history and an empty Starting date, no income entry matches: not the
// entry whose memo is the bare prefix, and not one with a blank memo. The
// command refuses an empty date before any read, so loadSnapshot is called
// directly.
func TestSnapshotMatchesNoIncomeEntryForAnEmptyStartingDate(t *testing.T) {
	f := newFakeQBO(t)
	f.rows = booksRows()
	f.rows["books_journal_entries"] = []map[string]any{
		{"id": "entryincome0008", "date": "2026-02-28", "status": "draft", "origin": "manual", "memo": fakeIncomeMemoPrefix},
		{"id": "entryincome0007", "date": "2026-02-28", "status": "draft", "origin": "manual", "memo": ""},
	}
	snap, err := loadSnapshot(context.Background(), f.serve(), "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if snap.IncomeExpensesEntry || snap.IncomeExpensesID != "" {
		t.Errorf("income entry = %v %q, want false and no id", snap.IncomeExpensesEntry, snap.IncomeExpensesID)
	}
}

// The snapshot holds the lines of the opening balance entry, by account id, in
// cents; with no opening entry it holds [].
func TestSnapshotSendsTheOpeningEntryLines(t *testing.T) {
	t.Run("with an opening entry", func(t *testing.T) {
		f, doc := planFake(t)
		f.rows["books_journal_lines"] = []map[string]any{
			{"id": "lineopen0000001", "entry": "entryopen000001", "position": 0, "account": "acctchecking001", "debit": 70000, "credit": 0},
			{"id": "lineopen0000002", "entry": "entryopen000001", "position": 1, "account": "acctloan0000001", "debit": 0, "credit": 40000},
			{"id": "lineopen0000003", "entry": "entryopen000001", "position": 2, "account": "accteq000000001", "debit": 0, "credit": 30000},
			// A line of another entry is not the opening entry's.
			{"id": "lineother000001", "entry": "entryincome0001", "position": 0, "account": "acctsales000001", "debit": 0, "credit": 90000},
		}
		if _, _, err := runCutoverPlan(t, f, doc, "--json"); err != nil {
			t.Fatalf("exit %d: %v", exitcode.Of(err), err)
		}
		if n := countOf(f.filtersOf("books_journal_lines"), wantOpeningLinesFilter); n != 1 {
			t.Errorf("books_journal_lines: %d reads of %q, want 1", n, wantOpeningLinesFilter)
		}
		want := []any{
			map[string]any{"account": "acctchecking001", "debit": float64(70000), "credit": float64(0)},
			map[string]any{"account": "acctloan0000001", "debit": float64(0), "credit": float64(40000)},
			map[string]any{"account": "accteq000000001", "debit": float64(0), "credit": float64(30000)},
		}
		if got, _ := snapshotOf(t, f)["opening_balance_lines"].([]any); !reflect.DeepEqual(got, want) {
			t.Errorf("snapshot opening_balance_lines = %v\nwant %v", got, want)
		}
	})

	t.Run("with no opening entry", func(t *testing.T) {
		f, doc := planFake(t)
		f.rows["books_journal_entries"] = f.rows["books_journal_entries"][1:]
		f.rows["books_journal_lines"] = []map[string]any{
			{"id": "lineopen0000001", "entry": "entryopen000001", "position": 0, "account": "acctchecking001", "debit": 70000, "credit": 0},
		}
		if _, _, err := runCutoverPlan(t, f, doc, "--json"); err != nil {
			t.Fatalf("exit %d: %v", exitcode.Of(err), err)
		}
		requireEmptyArray(t, snapshotOf(t, f), "opening_balance_lines")
	})
}

// fullHistoryFiles are the files of the real set, by kind.
var fullHistoryFiles = []struct{ kind, name string }{
	{"accounts", "testdrive-accounts.csv"},
	{"customers", "testdrive-customers.xls"},
	{"vendors", "testdrive-vendors.xls"},
	{"products", "testdrive-products.csv"},
	{"inventory", "testdrive-inventory-valuation.xlsx"},
	{"balances", "testdrive-trial-balance.csv"},
	{"purchase-orders", "testdrive-open-po.xlsx"},
	{api.KindHistory, "testdrive-journal.csv"},
	{api.KindInventoryHistory, "testdrive-inventory-valuation-detail.csv"},
	{api.KindOpenInvoices, "testdrive-ar-aging-detail.csv"},
	{api.KindUnpaidBills, "testdrive-ap-aging-detail.csv"},
}

// fullHistoryFake answers the plan of the real set (the golden of the
// planner, server/qbo/testdata/golden/full-history.plan.json) for the eleven
// real files. The fake does not read the files: the plan is the planner's.
func fullHistoryFake(t *testing.T) (*fakeQBO, map[string]any, api.PlanResponse) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "server", "qbo", "testdata", "golden", "full-history.plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	var plan api.PlanResponse
	if err := json.Unmarshal(data, &plan); err != nil {
		t.Fatalf("the golden is not a plan: %v", err)
	}
	f := newFakeQBO(t)
	f.plan = string(data)
	files := map[string]string{}
	for _, file := range fullHistoryFiles {
		f.knowsKind(file.name, file.kind)
		files[file.kind] = filepath.Join("..", "tests", "fixtures", "qbo", file.name)
	}
	// The golden plans from the planner tests' history start.
	return f, map[string]any{"date": "2026-12-02", "files": files, "history": true, "history_start": "2000-01-01"}, plan
}

// The run of a full history writes each group of the planner's plan as one
// batch: the entries, the adjustments, the invoices and the bills go through
// the same path as the records of a cutover.
func TestCutoverRunOfAFullHistoryWritesThePlanOfTheRealSet(t *testing.T) {
	f, doc, plan := fullHistoryFake(t)
	out, _, err := runCutoverRun(t, f, doc, "--yes", "--confirm-journal-gaps", "--json")
	if err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	request, _ := f.planRequestOf(t)
	if request["history"] != true {
		t.Errorf("request history = %v, want true", request["history"])
	}
	if parts := requestParts(t, request); len(parts) != 11 || parts[7] != "file_history" || parts[10] != "file_unpaid-bills" {
		t.Errorf("request parts = %v, want the eleven kinds in order", parts)
	}

	var groups []api.WriteGroup
	created := map[string]int{}
	for _, g := range plan.Writes {
		if len(g.Writes) > 0 {
			groups = append(groups, g)
		}
		for _, w := range g.Writes {
			if w.Op == api.OpCreate {
				created[w.Collection]++
			}
		}
	}
	batches := f.batchRequests()
	if len(batches) != len(groups) {
		t.Fatalf("batches = %d, want %d: one for each group of the plan that has writes", len(batches), len(groups))
	}
	for g, group := range groups {
		sent := batches[g].Batch
		if len(sent) != len(group.Writes) {
			t.Fatalf("batch %d (%s) has %d writes, want %d", g, group.Kind, len(sent), len(group.Writes))
		}
		for i, w := range group.Writes {
			method, url := "POST", "/api/collections/"+w.Collection+"/records"
			if w.Op == api.OpUpdate {
				method, url = "PATCH", url+"/"+w.ID
			}
			if sent[i].Method != method || sent[i].URL != url {
				t.Fatalf("batch %d request %d = %s %s, want %s %s", g, i, sent[i].Method, sent[i].URL, method, url)
			}
			if w.Op == api.OpCreate && sent[i].Body["id"] != w.ID {
				t.Fatalf("batch %d request %d has the id %v, want %s", g, i, sent[i].Body["id"], w.ID)
			}
		}
	}

	var result runResult
	if jsonErr := json.Unmarshal([]byte(out), &result); jsonErr != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%.300s", jsonErr, out)
	}
	imported := map[string]int{}
	for _, k := range result.Kinds {
		imported[k.Kind] = k.Imported
	}
	// The served golden is the plan of the round 2 set: 125 transactions come
	// in, one is after its Starting date.
	for kind, want := range map[string]int{api.KindHistory: 125, api.KindInventoryHistory: 16, api.KindOpenInvoices: 20, api.KindUnpaidBills: 5} {
		if imported[kind] != want {
			t.Errorf("%s: %d rows imported, want %d; kinds: %+v", kind, imported[kind], want, result.Kinds)
		}
	}
	got := map[string]int{}
	for _, record := range result.Created {
		got[record.Collection]++
	}
	if !reflect.DeepEqual(got, created) {
		t.Errorf("created by collection = %v\nwant the creates of the plan: %v", got, created)
	}
	// 125 transactions, 6 adjustments, 20 open invoices and 5 unpaid bills;
	// with the history, the plan has no other journal entry (spec 5.1).
	for collection, want := range map[string]int{"books_journal_entries": 125, "books_inventory_adjustments": 6, "books_invoices": 20, "books_bills": 5} {
		if got[collection] != want {
			t.Errorf("%s: %d records created, want %d", collection, got[collection], want)
		}
	}
}

// The table of a run names each history kind with its rows.
func TestCutoverRunOfAFullHistoryNamesTheHistoryKinds(t *testing.T) {
	f, doc, _ := fullHistoryFake(t)
	out, _, err := runCutoverRun(t, f, doc, "--yes", "--confirm-journal-gaps")
	if err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	for kind, rows := range map[string]int{api.KindHistory: 125, api.KindInventoryHistory: 16, api.KindOpenInvoices: 20, api.KindUnpaidBills: 5} {
		// The name starts the cell: "History" is not in "Inventory history".
		line := regexp.MustCompile(`(?m)^.*\b` + regexp.QuoteMeta(kindName(kind)) + `\b.*\b` + strconv.Itoa(rows) + `\b.*$`)
		if !line.MatchString(out) {
			t.Errorf("stdout has no line of %s with %d imported rows:\n%.1500s", kindName(kind), rows, out)
		}
	}
}
