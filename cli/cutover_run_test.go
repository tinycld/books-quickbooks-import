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

// runCutoverRun runs `cutover run` with the input document on stdin.
func runCutoverRun(t *testing.T, f *fakeQBO, doc map[string]any, flags ...string) (string, string, error) {
	t.Helper()
	args := append([]string{groupName, "cutover", "run", "--input", "-"}, flags...)
	return runCmd(t, f.serve(), inputDoc(t, doc), args...)
}

type testWrite struct {
	op, collection, id, body string
	row                      int
	name, kind               string
}

type testGroup struct {
	kind   string
	done   map[string]int
	writes []testWrite
}

func planCreate(collection, id, body string, row int, name, kind string) testWrite {
	return testWrite{"create", collection, id, body, row, name, kind}
}

func planUpdate(collection, id, body string, row int, name, kind string) testWrite {
	return testWrite{"update", collection, id, body, row, name, kind}
}

// fakeRunPlan is the JSON of a plan with these groups; skipped is the Skipped
// count of each kind.
func fakeRunPlan(t *testing.T, skipped map[string]int, groups []testGroup) string {
	kinds := []any{}
	for _, kind := range []string{"accounts", "customers", "vendors", "products", "inventory", "balances", "purchase-orders"} {
		count, has := skipped[kind]
		if !has {
			continue
		}
		kinds = append(kinds, map[string]any{"kind": kind, "ready": 1, "skipped": count, "errors": 0, "rows": []any{}})
	}
	writes := []any{}
	ready := 0
	for _, g := range groups {
		done := []any{}
		for kind, rows := range g.done {
			done = append(done, map[string]any{"kind": kind, "rows": rows})
			ready += rows
		}
		list := []any{}
		for _, w := range g.writes {
			list = append(list, map[string]any{"op": w.op, "collection": w.collection, "id": w.id, "body": w.body, "row": w.row, "name": w.name, "kind": w.kind})
		}
		writes = append(writes, map[string]any{"kind": g.kind, "done": done, "writes": list})
	}
	return planAnswer(t, map[string]any{
		"kinds": kinds, "notes": []string{}, "has_income_expenses": false,
		"ready_total": ready, "run_totals": []any{}, "writes": writes,
	})
}

// fourGroups is a plan of two accounts, an opening balance entry (a draft
// with two lines, then its post), and a purchase order with one line.
var fourGroups = []testGroup{
	{kind: "accounts", done: map[string]int{"accounts": 2}, writes: []testWrite{
		planCreate("books_accounts", "acctchecking001", `{"name":"Checking","full_name":"Checking","type":"asset","detail_type":"bank","number":"1000"}`, 2, "Checking", "accounts"),
		planCreate("books_accounts", "acctsavings0001", `{"name":"Savings","full_name":"Checking:Savings","type":"asset","detail_type":"bank","parent":"acctchecking001"}`, 3, "Checking:Savings", "accounts"),
	}},
	{kind: "balances", done: map[string]int{}, writes: []testWrite{
		planCreate("books_journal_entries", "entryopen000001", `{"date":"2026-06-30","status":"draft","origin":"opening_balance","doc_type":"journal","memo":"QuickBooks import: opening balances"}`, 2, "Checking", "balances"),
		planCreate("books_journal_lines", "lineopen0000001", `{"entry":"entryopen000001","account":"acctchecking001","debit":125000,"credit":0,"position":0}`, 2, "Checking", "balances"),
		planCreate("books_journal_lines", "lineopen0000002", `{"entry":"entryopen000001","account":"accteq000000001","debit":0,"credit":125000,"position":1,"memo":"Opening Balance Equity"}`, 3, "Opening Balance Equity", "balances"),
	}},
	{kind: "balances", done: map[string]int{"balances": 2}, writes: []testWrite{
		planUpdate("books_journal_entries", "entryopen000001", `{"status":"posted","revision":2}`, 2, "Checking", "balances"),
	}},
	{kind: "purchase-orders", done: map[string]int{"purchase-orders": 1}, writes: []testWrite{
		planCreate("books_purchase_orders", "poqbo1001000001", `{"vendor":"vendpaper000001","date":"2026-05-01","memo":"QuickBooks PO 1001","status":"open"}`, 5, "1001", "purchase-orders"),
		planCreate("books_purchase_order_lines", "polineqbo000001", `{"order":"poqbo1001000001","product":"prodwidget00001","quantity":3,"rate":900,"position":0}`, 5, "1001", "purchase-orders"),
	}},
}

var fourSkipped = map[string]int{"accounts": 1, "balances": 0, "purchase-orders": 3}

// runFake answers the inspect of accounts.csv, empty snapshot reads, and the
// plan.
func runFake(t *testing.T, plan string) (*fakeQBO, map[string]any) {
	f := newFakeQBO(t)
	f.knowsAccounts("accounts.csv")
	f.plan = plan
	doc := map[string]any{"date": "2026-06-30", "files": map[string]string{"accounts": writeTestFile(t, "accounts.csv", accountsCSV)}}
	return f, doc
}

func TestCutoverRunWithoutYesIsAUsageErrorAndSendsNothing(t *testing.T) {
	f, doc := runFake(t, fakeRunPlan(t, fourSkipped, fourGroups))
	_, _, err := runCutoverRun(t, f, doc)
	if got := exitcode.Of(err); got != exitcode.Usage {
		t.Fatalf("exit = %d, want %d; err: %v", got, exitcode.Usage, err)
	}
	if !strings.Contains(err.Error(), "--yes") {
		t.Errorf("message = %q, want it to name --yes", err.Error())
	}
	if len(f.requests) != 0 {
		t.Errorf("requests = %v, want none", f.lines())
	}
}

// The parity proof: each group of the plan is one batch, in the plan's order,
// and each write is the plan's body as it is, with the id for a create.
func TestCutoverRunWritesEachGroupOfThePlanAsOneBatch(t *testing.T) {
	f, doc := runFake(t, fakeRunPlan(t, fourSkipped, fourGroups))
	out, _, err := runCutoverRun(t, f, doc, "--yes", "--json")
	if err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	batches := f.batchRequests()
	if len(batches) != len(fourGroups) {
		t.Fatalf("batches = %d, want %d; requests: %v", len(batches), len(fourGroups), f.lines())
	}
	for g, group := range fourGroups {
		sent := batches[g].Batch
		if len(sent) != len(group.writes) {
			t.Errorf("batch %d has %d writes, want %d", g, len(sent), len(group.writes))
			continue
		}
		for i, w := range group.writes {
			var want map[string]any
			if jsonErr := json.Unmarshal([]byte(w.body), &want); jsonErr != nil {
				t.Fatal(jsonErr)
			}
			wantMethod, wantURL := "POST", "/api/collections/"+w.collection+"/records"
			if w.op == "create" {
				want["id"] = w.id
			} else {
				wantMethod, wantURL = "PATCH", wantURL+"/"+w.id
			}
			if sent[i].Method != wantMethod || sent[i].URL != wantURL {
				t.Errorf("batch %d request %d = %s %s, want %s %s", g, i, sent[i].Method, sent[i].URL, wantMethod, wantURL)
			}
			if !reflect.DeepEqual(sent[i].Body, want) {
				t.Errorf("batch %d request %d body = %v\nwant the plan's body key for key: %v", g, i, sent[i].Body, want)
			}
		}
	}

	var result struct {
		Kinds []struct {
			Kind     string `json:"kind"`
			Imported int    `json:"imported"`
			Skipped  int    `json:"skipped"`
		} `json:"kinds"`
		Created []struct {
			Kind       string `json:"kind"`
			Collection string `json:"collection"`
			ID         string `json:"id"`
			Name       string `json:"name"`
		} `json:"created"`
	}
	if jsonErr := json.Unmarshal([]byte(out), &result); jsonErr != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", jsonErr, out)
	}
	counts := map[string][2]int{}
	for _, k := range result.Kinds {
		counts[k.Kind] = [2]int{k.Imported, k.Skipped}
	}
	for kind, want := range map[string][2]int{"accounts": {2, 1}, "balances": {2, 0}, "purchase-orders": {1, 3}} {
		if counts[kind] != want {
			t.Errorf("kind %s imported, skipped = %v, want %v; kinds: %+v", kind, counts[kind], want, result.Kinds)
		}
	}
	created := []string{}
	for _, c := range result.Created {
		created = append(created, c.Collection+"/"+c.ID)
	}
	want := []string{
		"books_accounts/acctchecking001", "books_accounts/acctsavings0001",
		"books_journal_entries/entryopen000001", "books_journal_lines/lineopen0000001", "books_journal_lines/lineopen0000002",
		"books_purchase_orders/poqbo1001000001", "books_purchase_order_lines/polineqbo000001",
	}
	if !reflect.DeepEqual(created, want) {
		t.Errorf("created = %v\nwant     %v", created, want)
	}
}

func TestCutoverRunTextListsTheCountsAndTheCreatedRecords(t *testing.T) {
	f, doc := runFake(t, fakeRunPlan(t, fourSkipped, fourGroups))
	out, _, err := runCutoverRun(t, f, doc, "--yes")
	if err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	for name, counts := range map[string][]string{"Chart of accounts": {"2", "1"}, "Open purchase orders": {"1", "3"}} {
		found := false
		for _, line := range strings.Split(out, "\n") {
			if !strings.Contains(line, name) {
				continue
			}
			found = true
			for _, n := range counts {
				if !regexp.MustCompile(`\b` + n + `\b`).MatchString(line) {
					t.Errorf("line %q has no count %s", line, n)
				}
			}
		}
		if !found {
			t.Errorf("stdout has no line for %s:\n%s", name, out)
		}
	}
	for _, record := range [][2]string{
		{"books_accounts", "acctchecking001"}, {"books_journal_lines", "lineopen0000002"}, {"books_purchase_order_lines", "polineqbo000001"},
	} {
		if !regexp.MustCompile(`(?m)^.*` + record[0] + `.*` + record[1] + `.*$|^.*` + record[1] + `.*` + record[0] + `.*$`).MatchString(out) {
			t.Errorf("stdout has no line with %s and %s:\n%s", record[0], record[1], out)
		}
	}
}

func TestCutoverRunOfAPlanWithNothingReadyWritesNothing(t *testing.T) {
	f, doc := runFake(t, fakeRunPlan(t, map[string]int{"accounts": 3}, nil))
	out, errOut, err := runCutoverRun(t, f, doc, "--yes")
	if err != nil {
		t.Fatalf("exit %d, want 0: %v", exitcode.Of(err), err)
	}
	if len(f.batchRequests()) != 0 {
		t.Errorf("requests = %v, want no batch", f.lines())
	}
	if !strings.Contains(out+errOut, "Nothing to import: every row exists already or has an error.") {
		t.Errorf("stdout:\n%s\nstderr:\n%s\nwant the nothing-to-import line", out, errOut)
	}
}

// The spec's line of an empty run is the output of the command, so --quiet,
// which removes progress text only, keeps it; --json stays one document.
func TestCutoverRunOfAPlanWithNothingReadyPrintsTheLineUnderQuiet(t *testing.T) {
	f, doc := runFake(t, fakeRunPlan(t, map[string]int{"accounts": 3}, nil))
	out, _, err := runCutoverRun(t, f, doc, "--yes", "--quiet")
	if err != nil {
		t.Fatalf("exit %d, want 0: %v", exitcode.Of(err), err)
	}
	if !strings.Contains(out, "Nothing to import: every row exists already or has an error.") {
		t.Errorf("stdout:\n%s\nwant the nothing-to-import line, also with --quiet", out)
	}
	f, doc = runFake(t, fakeRunPlan(t, map[string]int{"accounts": 3}, nil))
	out, _, err = runCutoverRun(t, f, doc, "--yes", "--quiet", "--json")
	if err != nil {
		t.Fatalf("--json: exit %d, want 0: %v", exitcode.Of(err), err)
	}
	var printed map[string]any
	if jsonErr := json.Unmarshal([]byte(out), &printed); jsonErr != nil {
		t.Errorf("--json: stdout is not one JSON document: %v\n%s", jsonErr, out)
	}
}

// incomeGroups is the income and expenses entry of a trial balance: its draft
// with two lines, then its post, which imports the two rows.
var incomeGroups = []testGroup{
	{kind: "income-expenses", done: map[string]int{}, writes: []testWrite{
		planCreate("books_journal_entries", "entryincome0001", `{"date":"2026-06-30","status":"draft","origin":"manual","doc_type":"journal","memo":"QuickBooks import: income and expenses through 2026-06-30"}`, 4, "Sales", "income-expenses"),
		planCreate("books_journal_lines", "lineincome00001", `{"entry":"entryincome0001","account":"acctsales000001","debit":0,"credit":90000,"position":0}`, 4, "Sales", "income-expenses"),
		planCreate("books_journal_lines", "lineincome00002", `{"entry":"entryincome0001","account":"acctrent0000001","debit":90000,"credit":0,"position":1}`, 5, "Rent", "income-expenses"),
	}},
	{kind: "income-expenses", done: map[string]int{"income-expenses": 2}, writes: []testWrite{
		planUpdate("books_journal_entries", "entryincome0001", `{"status":"posted","revision":2}`, 4, "Sales", "income-expenses"),
	}},
}

// The income and expenses group is named as the app names it, in the result
// and in a refusal.
func TestCutoverRunNamesTheIncomeAndExpensesGroup(t *testing.T) {
	f, doc := runFake(t, fakeRunPlan(t, map[string]int{"balances": 0}, incomeGroups))
	out, _, err := runCutoverRun(t, f, doc, "--yes")
	if err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	if !regexp.MustCompile(`(?m)^\s*Income and expenses\s+2\s+0\s*$`).MatchString(out) {
		t.Errorf("stdout has no line \"Income and expenses 2 0\":\n%s", out)
	}

	f, doc = runFake(t, fakeRunPlan(t, map[string]int{"balances": 0}, incomeGroups))
	f.batches = []fakeBatchAnswer{{status: http.StatusBadRequest, body: `{"data":{"requests":{"2":{"code":"batch_request_failed","message":"Batch request failed.","response":{"data":{},"message":"The account is inactive.","status":400}}}},"message":"Batch transaction failed.","status":400}`}}
	_, _, err = runCutoverRun(t, f, doc, "--yes")
	want := "Income and expenses row 5 (Rent): The account is inactive. 0 records were imported before this row. Run the command again: rows that exist are skipped."
	if err == nil || err.Error() != want {
		t.Errorf("message =\n  %v\nwant\n  %s", err, want)
	}
}

// The count of the records stored before a refusal has one form for every
// number, as the app's stop card writes it.
func TestCutoverRunRefusalAfterOneRecordUsesTheSpecText(t *testing.T) {
	groups := []testGroup{
		{kind: "accounts", done: map[string]int{"accounts": 1}, writes: []testWrite{fourGroups[0].writes[0]}},
		refusedGroups[1],
	}
	f, doc := runFake(t, fakeRunPlan(t, map[string]int{"accounts": 0, "customers": 0}, groups))
	f.batches = []fakeBatchAnswer{{}, {status: http.StatusBadRequest, body: nameTakenRefusal}}
	_, _, err := runCutoverRun(t, f, doc, "--yes")
	want := "Customers row 3 (Beta Co): The name is taken. 1 records were imported before this row. Run the command again: rows that exist are skipped."
	if err == nil || err.Error() != want {
		t.Errorf("message =\n  %v\nwant\n  %s", err, want)
	}
}

// refusedGroups is two accounts, two customers and a vendor: the batch of the
// customers is refused at its second write.
var refusedGroups = []testGroup{
	fourGroups[0],
	{kind: "customers", done: map[string]int{"customers": 2}, writes: []testWrite{
		planCreate("books_customers", "custacme0000001", `{"display_name":"Acme Supply"}`, 2, "Acme Supply", "customers"),
		planCreate("books_customers", "custbeta0000001", `{"display_name":"Beta Co"}`, 3, "Beta Co", "customers"),
	}},
	{kind: "vendors", done: map[string]int{"vendors": 1}, writes: []testWrite{
		planCreate("books_vendors", "vendpaper000001", `{"display_name":"Paper Mill"}`, 2, "Paper Mill", "vendors"),
	}},
}

const nameTakenRefusal = `{"data":{"requests":{"1":{"code":"batch_request_failed","message":"Batch request failed.","response":{"data":{},"message":"The name is taken.","status":400}}}},"message":"Batch transaction failed.","status":400}`

const nameTakenMessage = "Customers row 3 (Beta Co): The name is taken. 2 records were imported before this row. Run the command again: rows that exist are skipped."

// A refused write stops the run: the message names the kind, the row and the
// name of the refused write, and the records stored before it.
func TestCutoverRunStopsAtARefusedWrite(t *testing.T) {
	for _, flags := range [][]string{{"--yes"}, {"--yes", "--json"}} {
		f, doc := runFake(t, fakeRunPlan(t, map[string]int{"accounts": 0, "customers": 0, "vendors": 0}, refusedGroups))
		f.batches = []fakeBatchAnswer{{}, {status: http.StatusBadRequest, body: nameTakenRefusal}}
		out, _, err := runCutoverRun(t, f, doc, flags...)
		if got := exitcode.Of(err); got != exitcode.Refused {
			t.Fatalf("%v: exit = %d, want %d (the exit of a 400 refusal); err: %v", flags, got, exitcode.Refused, err)
		}
		if err.Error() != nameTakenMessage {
			t.Errorf("%v: message =\n  %s\nwant\n  %s", flags, err.Error(), nameTakenMessage)
		}
		if got := len(f.batchRequests()); got != 2 {
			t.Errorf("%v: batches = %d, want 2: no batch after the refusal", flags, got)
		}
		if len(flags) == 1 {
			continue
		}
		var printed errorDoc
		if jsonErr := json.Unmarshal([]byte(out), &printed); jsonErr != nil {
			t.Fatalf("stdout is not the error document: %v\n%s", jsonErr, out)
		}
		if printed.Error.Message != nameTakenMessage || printed.Error.Code != "refused" {
			t.Errorf("error document = %+v\nwant code refused and the message %q", printed.Error, nameTakenMessage)
		}
	}
}

// lostGroups is two accounts and a customer.
var lostGroups = []testGroup{
	fourGroups[0],
	refusedGroups[2],
}

// The answer of the first batch is lost after the fake stored it. The resend
// is the same batch with the same ids, which the fake refuses; the records are
// there, so the group counts as stored and the run goes on.
func TestCutoverRunGoesOnWhenALostBatchWasStored(t *testing.T) {
	quickResends(t)
	f, doc := runFake(t, fakeRunPlan(t, map[string]int{"accounts": 0, "vendors": 0}, lostGroups))
	f.batches = []fakeBatchAnswer{{lost: true, stored: true}}
	_, _, err := runCutoverRun(t, f, doc, "--yes")
	if err != nil {
		t.Fatalf("exit %d, want 0: %v", exitcode.Of(err), err)
	}
	batches := f.batchRequests()
	if len(batches) != 3 {
		t.Fatalf("batches = %d, want the lost one, its resend and the next group; requests: %v", len(batches), f.lines())
	}
	if !reflect.DeepEqual(batches[0].Batch, batches[1].Batch) {
		t.Errorf("the resend is not the same batch:\n%v\nfirst:\n%v", batches[1].Batch, batches[0].Batch)
	}
	if len(batches[2].Batch) != 1 || batches[2].Batch[0].URL != "/api/collections/books_vendors/records" {
		t.Errorf("third batch = %v, want the vendor group", batches[2].Batch)
	}
	lines := strings.Join(f.lines(), "\n")
	for _, id := range []string{"acctchecking001", "acctsavings0001"} {
		if !strings.Contains(lines, "GET /api/collections/books_accounts/records/"+id) {
			t.Errorf("requests have no check of %s:\n%s", id, lines)
		}
	}
}

// The answer is lost, the resend is refused, and the check finds the records
// are not there: the run stops at the group's first row.
func TestCutoverRunStopsWhenALostBatchWasNotStored(t *testing.T) {
	quickResends(t)
	f, doc := runFake(t, fakeRunPlan(t, map[string]int{"accounts": 0, "vendors": 0}, lostGroups))
	idTaken := `{"data":{"requests":{"0":{"code":"batch_request_failed","message":"Batch request failed.","response":{"data":{"id":{"code":"validation_pk_invalid","message":"The record id already exists."}},"message":"Failed to create record.","status":400}}}},"message":"Batch transaction failed.","status":400}`
	f.batches = []fakeBatchAnswer{{lost: true}, {status: http.StatusBadRequest, body: idTaken}}
	_, _, err := runCutoverRun(t, f, doc, "--yes")
	if exitcode.Of(err) == exitcode.OK {
		t.Fatal("the run must fail when a lost batch was not stored")
	}
	want := "The connection failed at Chart of accounts row 2. Run the command again: rows that exist are skipped."
	if err.Error() != want {
		t.Errorf("message =\n  %s\nwant\n  %s", err.Error(), want)
	}
	if got := len(f.batchRequests()); got != 2 {
		t.Errorf("batches = %d, want the lost one and its resend, and no next group", got)
	}
	if !strings.Contains(strings.Join(f.lines(), "\n"), "GET /api/collections/books_accounts/records/acctchecking001") {
		t.Errorf("requests have no check of the first account: %v", f.lines())
	}
}

// gapPlan is a plan of one Ready group and these Journal gap texts.
func gapPlan(t *testing.T, texts ...string) string {
	gaps := []any{}
	for _, text := range texts {
		gaps = append(gaps, map[string]any{"from": "2025-12-31", "to": "2026-02-09", "text": text})
	}
	var plan map[string]any
	if err := json.Unmarshal([]byte(fakeRunPlan(t, map[string]int{"accounts": 0}, fourGroups[:1])), &plan); err != nil {
		t.Fatal(err)
	}
	plan["journal_gaps"] = gaps
	return planAnswer(t, plan)
}

const gapHeader = "The Journal has times with no transactions. Run again with --confirm-journal-gaps if the company had no transactions then."

func TestCutoverRunWithAJournalWarningWritesNothing(t *testing.T) {
	f, doc := runFake(t, gapPlan(t, "gap one text", "gap two text"))
	_, _, err := runCutoverRun(t, f, doc, "--yes")
	requireUsage(t, err, gapHeader)
	msg := err.Error()
	if one, two := strings.Index(msg, "\ngap one text"), strings.Index(msg, "\ngap two text"); one < 0 || two < one {
		t.Errorf("message = %q, want both texts on their own lines, in order", msg)
	}
	if len(f.batchRequests()) != 0 {
		t.Errorf("batches = %v, want none", f.lines())
	}

	f, doc = runFake(t, gapPlan(t, "gap one text"))
	out, _, err := runCutoverRun(t, f, doc, "--yes", "--json")
	requireUsage(t, err, "gap one text")
	if !strings.Contains(out, gapHeader) || !strings.Contains(out, "gap one text") {
		t.Errorf("error document = %s, want the header and the text", out)
	}
	if len(f.batchRequests()) != 0 {
		t.Errorf("batches sent with --json: %v", f.lines())
	}

	f, doc = runFake(t, planAnswer(t, map[string]any{
		"kinds": []any{}, "notes": []string{}, "has_income_expenses": false, "ready_total": 0, "run_totals": []any{}, "writes": []any{},
		"journal_gaps": []any{map[string]any{"from": "a", "to": "b", "text": "gap one text"}},
	}))
	_, _, err = runCutoverRun(t, f, doc, "--yes")
	requireUsage(t, err, "gap one text")
}

func TestCutoverRunWithConfirmJournalGapsWrites(t *testing.T) {
	f, doc := runFake(t, gapPlan(t, "gap one text"))
	out, _, err := runCutoverRun(t, f, doc, "--yes", "--confirm-journal-gaps", "--json")
	if err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	if got := len(f.batchRequests()); got != 1 {
		t.Fatalf("batches = %d, want 1", got)
	}
	if !strings.Contains(out, "acctchecking001") || !strings.Contains(out, "acctsavings0001") {
		t.Errorf("result = %s, want the two created accounts", out)
	}
}

func TestCutoverRunConfirmWithoutYesIsTheYesError(t *testing.T) {
	f, doc := runFake(t, gapPlan(t, "gap one text"))
	_, _, err := runCutoverRun(t, f, doc, "--confirm-journal-gaps")
	requireUsage(t, err, "--yes")
	if len(f.requests) != 0 {
		t.Errorf("requests = %v, want none", f.lines())
	}
}
