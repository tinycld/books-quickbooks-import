package cli

import (
	"encoding/json"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"tinycld.org/cli/exitcode"
)

// booksRows are the Books records the snapshot reads, with fields the
// snapshot does not take beside them.
func booksRows() map[string][]map[string]any {
	return map[string][]map[string]any{
		"books_accounts": {{
			"id": "acctchecking001", "number": "1000", "full_name": "Checking", "name": "Checking",
			"type": "asset", "detail_type": "bank", "inactive": true, "parent": "", "created": "2026-11-01 10:00:00.000Z",
		}},
		"books_customers": {{
			"id": "custacme0000001", "display_name": "Acme Supply", "parent": "custparent00001", "email": "a@example.com",
		}},
		"books_vendors": {{
			"id": "vendpaper000001", "display_name": "Paper Mill", "inactive": true, "terms": "net_30",
		}},
		"books_products": {{
			"id": "prodwidget00001", "name": "Widget", "type": "inventory", "inactive": true,
			"opening_quantity": 5, "opening_value": 125000, "asset_account": "acctinventory01", "sales_price": 900,
		}},
		"books_settings": {{
			"id": "booksettings001", "close_date": "2025-12-31", "costing_method": "average", "costing_locked": true, "fiscal_year_start_month": 1,
		}},
		"books_journal_entries": {
			{"id": "entryopen000001", "date": "2026-06-30", "status": "draft", "origin": "opening_balance", "memo": "QuickBooks import: opening balances"},
			// An entry of another starting date comes first: it is not this run's.
			{"id": "entryincome0002", "date": "2025-12-31", "status": "draft", "origin": "manual", "memo": fakeIncomeMemoPrefix + "2025-12-31"},
			{"id": "entryincome0001", "date": "2026-06-30", "status": "posted", "origin": "manual", "memo": fakeIncomeMemoPrefix + "2026-06-30"},
		},
		"books_purchase_orders": {{
			"id": "pobooks00000001", "vendor": "vendpaper000001", "memo": "QuickBooks PO 1001", "status": "open",
		}},
	}
}

// samplePlan is a plan of one kind with a Ready, a Skipped and an Error row,
// and one write group.
func samplePlan(t *testing.T) string {
	return planAnswer(t, map[string]any{
		"kinds": []any{map[string]any{
			"kind": "accounts", "ready": 7, "skipped": 4, "errors": 2,
			"rows": []any{
				map[string]any{"row": 2, "name": "Savings", "detail": "Bank · Savings", "status": "ready", "reason": ""},
				map[string]any{"row": 3, "name": "Checking", "detail": "Bank · Checking", "status": "skipped", "reason": "already exists"},
				map[string]any{"row": 4, "name": "Shipping", "detail": "", "status": "error", "reason": "The type Foo is not a QuickBooks account type."},
			},
		}},
		"notes":               []string{"Open balances of customers and vendors are not imported: Accounts receivable and Accounts payable come in as one total each."},
		"has_income_expenses": false,
		"ready_total":         7,
		"run_totals":          []any{map[string]any{"kind": "accounts", "rows": 7}},
		"writes": []any{map[string]any{
			"kind": "accounts", "done": []any{map[string]any{"kind": "accounts", "rows": 1}},
			"writes": []any{map[string]any{"op": "create", "collection": "books_accounts", "id": "acctsavings0001", "body": `{"name":"Savings"}`, "row": 2, "name": "Savings", "kind": "accounts"}},
		}},
	})
}

// planFake answers the inspects of an accounts file and a trial balance, the
// snapshot reads and the plan.
func planFake(t *testing.T) (*fakeQBO, map[string]any) {
	f := newFakeQBO(t)
	f.knowsAccounts("accounts.csv")
	f.knowsBalances("trial-balance.csv")
	f.rows = booksRows()
	f.plan = samplePlan(t)
	doc := map[string]any{
		"date": "2026-06-30",
		"files": map[string]string{
			"accounts": writeTestFile(t, "accounts.csv", accountsCSV),
			"balances": writeTestFile(t, "trial-balance.csv", trialBalanceCSV),
		},
	}
	return f, doc
}

var snapshotRead = regexp.MustCompile(`^/api/collections/books_[a-z_]+/records$`)

// The plan command inspects each file, reads the snapshot, asks for the plan,
// and writes nothing.
func TestCutoverPlanSendsTheFilesAndTheSnapshotAndWritesNothing(t *testing.T) {
	f, doc := planFake(t)
	if _, _, err := runCutoverPlan(t, f, doc, "--json"); err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	lines := f.lines()
	if len(lines) < 4 {
		t.Fatalf("requests = %v, want two inspects, the snapshot reads and the plan", lines)
	}
	inspected := []string{}
	for _, r := range f.requests[:2] {
		if r.line() != "POST "+fakeInspectRoute {
			t.Fatalf("requests = %v, want the two inspects first", lines)
		}
		inspected = append(inspected, r.Files["file"].Name)
	}
	if strings.Join(inspected, ",") != "accounts.csv,trial-balance.csv" && strings.Join(inspected, ",") != "trial-balance.csv,accounts.csv" {
		t.Errorf("inspected files = %v, want accounts.csv and trial-balance.csv", inspected)
	}
	reads := f.requests[2 : len(f.requests)-1]
	if len(reads) == 0 {
		t.Errorf("requests = %v, want the snapshot reads before the plan", lines)
	}
	for _, r := range reads {
		if r.Method != http.MethodGet || !snapshotRead.MatchString(r.Path) {
			t.Errorf("request %s between the inspects and the plan; want only GET /api/collections/books_*/records", r.line())
		}
		// A filter is constant text: no value of the input is put into one.
		if strings.Contains(r.Query.Get("filter"), "2026-06-30") {
			t.Errorf("%s: the filter %q holds the starting date", r.line(), r.Query.Get("filter"))
		}
	}
	if last := lines[len(lines)-1]; last != "POST "+fakePlanRoute {
		t.Errorf("last request = %s, want POST %s; requests: %v", last, fakePlanRoute, lines)
	}
	for _, line := range lines {
		if line == "POST "+fakeBatchRoute || strings.HasPrefix(line, "PATCH ") || strings.HasPrefix(line, "DELETE ") ||
			(strings.HasPrefix(line, "POST /api/collections/")) {
			t.Errorf("the plan command wrote: %s", line)
		}
	}

	request, plan := f.planRequestOf(t)
	if request["date"] != "2026-06-30" {
		t.Errorf("request date = %v, want 2026-06-30", request["date"])
	}
	parts := map[string]string{}
	files, _ := request["files"].([]any)
	for _, item := range files {
		file, _ := item.(map[string]any)
		kind, _ := file["kind"].(string)
		part, _ := file["part"].(string)
		parts[kind] = part
	}
	if !reflect.DeepEqual(parts, map[string]string{"accounts": "file_accounts", "balances": "file_balances"}) {
		t.Errorf("request files = %v, want the parts file_accounts and file_balances", request["files"])
	}
	if got := plan.Files["file_accounts"]; got.Name != "accounts.csv" || got.Data != accountsCSV {
		t.Errorf("part file_accounts = %+v, want accounts.csv", got)
	}
	if got := plan.Files["file_balances"]; got.Name != "trial-balance.csv" || got.Data != trialBalanceCSV {
		t.Errorf("part file_balances = %+v, want trial-balance.csv", got)
	}

	snapshot, _ := request["snapshot"].(map[string]any)
	first := func(key string) any {
		list, _ := snapshot[key].([]any)
		if len(list) != 1 {
			t.Errorf("snapshot %s = %v, want one row", key, snapshot[key])
			return nil
		}
		return list[0]
	}
	rows := []struct {
		key  string
		want map[string]any
	}{
		{"accounts", map[string]any{"id": "acctchecking001", "number": "1000", "full_name": "Checking", "type": "asset", "detail_type": "bank", "inactive": true, "parent": ""}},
		{"customers", map[string]any{"id": "custacme0000001", "display_name": "Acme Supply", "parent": "custparent00001", "inactive": false}},
		{"vendors", map[string]any{"id": "vendpaper000001", "display_name": "Paper Mill", "inactive": true}},
		{"products", map[string]any{"id": "prodwidget00001", "name": "Widget", "type": "inventory", "inactive": true, "opening_quantity": 5.0, "opening_value": 125000.0, "asset_account": "acctinventory01"}},
		{"purchase_orders", map[string]any{"vendor": "vendpaper000001", "memo": "QuickBooks PO 1001"}},
	}
	for _, row := range rows {
		if got := first(row.key); !reflect.DeepEqual(got, row.want) {
			t.Errorf("snapshot %s = %v\nwant %v", row.key, got, row.want)
		}
	}
	scalars := map[string]any{
		"opening_balance_date":   "2026-06-30",
		"opening_balance_id":     "entryopen000001",
		"opening_balance_status": "draft",
		"opening_balance_memo":   "QuickBooks import: opening balances",
		"income_expenses_id":     "entryincome0001",
		"income_expenses_status": "posted",
		"income_expenses_entry":  true,
		"close_date":             "2025-12-31",
		"costing_method":         "average",
		"costing_locked":         true,
	}
	for key, want := range scalars {
		if snapshot[key] != want {
			t.Errorf("snapshot %s = %v, want %v", key, snapshot[key], want)
		}
	}
}

func TestCutoverPlanJSONPrintsThePlanWithoutTheWrites(t *testing.T) {
	f, doc := planFake(t)
	out, _, err := runCutoverPlan(t, f, doc, "--json")
	if err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	var printed, answered map[string]any
	if jsonErr := json.Unmarshal([]byte(out), &printed); jsonErr != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", jsonErr, out)
	}
	if jsonErr := json.Unmarshal([]byte(f.plan), &answered); jsonErr != nil {
		t.Fatal(jsonErr)
	}
	for _, key := range []string{"kinds", "notes", "ready_total"} {
		if !reflect.DeepEqual(printed[key], answered[key]) {
			t.Errorf("stdout %s = %v, want the plan's %v", key, printed[key], answered[key])
		}
	}
	if _, has := printed["writes"]; has {
		t.Errorf("stdout has the plan's writes:\n%s", out)
	}
}

func TestCutoverPlanTextListsTheCountsTheRowsAndTheNotes(t *testing.T) {
	f, doc := planFake(t)
	out, _, err := runCutoverPlan(t, f, doc)
	if err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	counts := false
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "Chart of accounts") && regexp.MustCompile(`\b7\b`).MatchString(line) &&
			regexp.MustCompile(`\b4\b`).MatchString(line) && regexp.MustCompile(`\b2\b`).MatchString(line) {
			counts = true
		}
	}
	if !counts {
		t.Errorf("stdout has no line with Chart of accounts and its counts 7, 4 and 2:\n%s", out)
	}
	for _, row := range []string{
		`2\s+ready\s+Savings: Bank · Savings`,
		`3\s+skipped\s+Checking: already exists`,
		`4\s+error\s+Shipping: The type Foo is not a QuickBooks account type\.`,
	} {
		if !regexp.MustCompile(`(?mi)^\s*` + row + `\s*$`).MatchString(out) {
			t.Errorf("stdout has no row line %q:\n%s", row, out)
		}
	}
	if !strings.Contains(out, "Open balances of customers and vendors are not imported") {
		t.Errorf("stdout has no note:\n%s", out)
	}
}
