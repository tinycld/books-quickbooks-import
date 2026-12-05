package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"tinycld.org/cli/exitcode"
	"tinycld.org/packages/books-quickbooks-import/api"
)

const trialBalanceCSV = "Trial Balance\nAs of June 30, 2026\nAccount,Debit,Credit\nChecking,1250.00,\n"

// inspect sends the file to the inspect route, as the app does, and nothing
// else; --json prints the server's answer as it came.
func TestInspectSendsTheFileAndPrintsTheAnswer(t *testing.T) {
	f := newFakeQBO(t)
	f.knowsBalances("trial-balance.csv")
	path := writeTestFile(t, "trial-balance.csv", trialBalanceCSV)
	out, _, err := runCmd(t, f.serve(), "", groupName, "inspect", path, "--json")
	if err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	if got := strings.Join(f.lines(), ", "); got != "POST "+fakeInspectRoute {
		t.Fatalf("requests = %s, want the one POST %s", got, fakeInspectRoute)
	}
	file, ok := f.requests[0].Files["file"]
	if !ok || file.Name != "trial-balance.csv" || file.Data != trialBalanceCSV {
		t.Errorf("file parts = %+v, want the file as the part `file`", f.requests[0].Files)
	}
	var printed, answered map[string]any
	if jsonErr := json.Unmarshal([]byte(out), &printed); jsonErr != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", jsonErr, out)
	}
	if jsonErr := json.Unmarshal([]byte(f.inspect["trial-balance.csv"]), &answered); jsonErr != nil {
		t.Fatal(jsonErr)
	}
	if !reflect.DeepEqual(printed, answered) {
		t.Errorf("stdout = %v\nwant the server's answer unchanged: %v", printed, answered)
	}
}

func TestInspectTextNamesTheKindTheCountTheDateAndEachField(t *testing.T) {
	f := newFakeQBO(t)
	f.inspect["trial-balance.csv"] = inspectAnswer("trial-balance.csv", "balances", balanceFields,
		[]string{"Account", "Debit", "Credit", "Memo"}, map[string]int{"account": 0, "debit": 1, "credit": -1}, 137, "2026-06-30")
	path := writeTestFile(t, "trial-balance.csv", trialBalanceCSV)
	out, _, err := runCmd(t, f.serve(), "", groupName, "inspect", path)
	if err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	if !strings.Contains(out, "Source: QuickBooks Online\n") {
		t.Errorf("stdout has no line Source: QuickBooks Online:\n%s", out)
	}
	for _, want := range []string{"Opening balances", "2026-06-30"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout has no %q:\n%s", want, out)
		}
	}
	if !regexp.MustCompile(`\b137\b`).MatchString(out) {
		t.Errorf("stdout has no row count 137:\n%s", out)
	}
	for _, line := range []string{"Account: Account", "Debit: Debit", "Credit: not mapped"} {
		if !regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(line) + `\s*$`).MatchString(out) {
			t.Errorf("stdout has no line %q:\n%s", line, out)
		}
	}
}

// withAnswerKeys is an inspect answer with some keys replaced.
func withAnswerKeys(t *testing.T, answer string, keys map[string]any) string {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(answer), &doc); err != nil {
		t.Fatal(err)
	}
	for k, v := range keys {
		doc[k] = v
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInspectOfAListsFilePrintsTheSourceAndTheCounts(t *testing.T) {
	f := newFakeQBO(t)
	f.inspect["lists.iif"] = withAnswerKeys(t, inspectAnswer("lists.iif", "lists", []fakeFieldDef{}, []string{}, map[string]int{}, 0, ""), map[string]any{
		"source": "quickbooks-desktop",
		"lists": []map[string]any{
			{"kind": "accounts", "rows": 237}, {"kind": "customers", "rows": 884},
			{"kind": "vendors", "rows": 1033}, {"kind": "products", "rows": 161},
		},
	})
	path := writeTestFile(t, "lists.iif", "!ACCNT\n")
	out, _, err := runCmd(t, f.serve(), "", groupName, "inspect", path)
	if err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	for _, want := range []string{"Source: QuickBooks Desktop\n", "Lists: 237 accounts, 884 customers, 1,033 vendors, 161 items\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout has no %q:\n%s", want, out)
		}
	}
	jsonOut, _, err := runCmd(t, f.serve(), "", groupName, "inspect", path, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(jsonOut), &doc); err != nil {
		t.Fatal(err)
	}
	if lists, _ := doc["lists"].([]any); doc["source"] != "quickbooks-desktop" || len(lists) != 4 {
		t.Errorf("json = %v, want the source and four lists", doc)
	}
}

func TestInspectOfAJournalPrintsItsDates(t *testing.T) {
	base := inspectAnswer("j.csv", "history", historyFields, []string{"Date", "Account"}, map[string]int{"date": 0, "account": 1}, 5, "")
	path := writeTestFile(t, "j.csv", "Date,Account\n")
	f := newFakeQBO(t)
	f.inspect["j.csv"] = withAnswerKeys(t, base, map[string]any{"first_date": "2026-06-20", "last_date": "2026-11-28"})
	out, _, err := runCmd(t, f.serve(), "", groupName, "inspect", path)
	if err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	for _, want := range []string{"First date: 2026-06-20\n", "Last date: 2026-11-28\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout has no %q:\n%s", want, out)
		}
	}
	f.inspect["j.csv"] = base
	out, _, err = runCmd(t, f.serve(), "", groupName, "inspect", path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "First date") || strings.Contains(out, "Last date") {
		t.Errorf("stdout has date lines for an answer with no dates:\n%s", out)
	}
	jsonOut, _, err := runCmd(t, f.serve(), "", groupName, "inspect", path, "--json")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"first_date"`, `"last_date"`, `"source"`, `"lists"`} {
		if !strings.Contains(jsonOut, key) {
			t.Errorf("json has no %s:\n%s", key, jsonOut)
		}
	}
	f.inspect["j.csv"] = withAnswerKeys(t, base, map[string]any{"lists": nil})
	jsonOut, _, err = runCmd(t, f.serve(), "", groupName, "inspect", path, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(jsonOut), &doc); err != nil {
		t.Fatal(err)
	}
	if lists, ok := doc["lists"].([]any); !ok || len(lists) != 0 {
		t.Errorf("lists = %v, want an empty array for a null list", doc["lists"])
	}
}

// The source line must not depend on the list that `sources` prints.
func TestInspectNamesTheSourceWhateverTheSourcesList(t *testing.T) {
	withSources(t, nil)
	f := newFakeQBO(t)
	f.inspect["lists.iif"] = withAnswerKeys(t, inspectAnswer("lists.iif", "lists", []fakeFieldDef{}, []string{}, map[string]int{}, 0, ""), map[string]any{"source": "quickbooks-desktop"})
	path := writeTestFile(t, "lists.iif", "!ACCNT\n")
	out, _, err := runCmd(t, f.serve(), "", groupName, "inspect", path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Source: QuickBooks Desktop\n") {
		t.Errorf("stdout has no source line:\n%s", out)
	}
}

func TestInspectOfAPathThatDoesNotExistIsAUsageError(t *testing.T) {
	f := newFakeQBO(t)
	path := filepath.Join(t.TempDir(), "no-such-file.csv")
	_, _, err := runCmd(t, f.serve(), "", groupName, "inspect", path)
	if got := exitcode.Of(err); got != exitcode.Usage {
		t.Fatalf("exit = %d, want %d; err: %v", got, exitcode.Usage, err)
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("message = %q, want it to name %s", err.Error(), path)
	}
	if len(f.requests) != 0 {
		t.Errorf("requests = %v, want none", f.lines())
	}
}

// bigTestFile is a sparse file of one byte over the largest file the route
// takes.
func bigTestFile(t *testing.T, name string) string {
	t.Helper()
	path := writeTestFile(t, name, "")
	if err := os.Truncate(path, api.MaxFileBytes+1); err != nil {
		t.Fatal(err)
	}
	return path
}

// A file over the limit is refused before it is sent, with the words the app
// shows for it.
func TestInspectOfAFileOverTheLimitSendsNothing(t *testing.T) {
	f := newFakeQBO(t)
	f.knowsAccounts("big.csv")
	path := bigTestFile(t, "big.csv")
	_, _, err := runCmd(t, f.serve(), "", groupName, "inspect", path)
	want := "big.csv: " + api.ProblemTooBig
	if exitcode.Of(err) == exitcode.OK || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
	if len(f.requests) != 0 {
		t.Errorf("requests = %v, want none", f.lines())
	}
}

// A refused file is a failure of the command: its message names the file and
// the problem.
func TestInspectOfARefusedFileFails(t *testing.T) {
	f := newFakeQBO(t)
	data, _ := json.Marshal(map[string]any{
		"name": "notes.txt", "kind": "", "source": "", "lists": []any{}, "first_date": "", "last_date": "", "fields": []any{}, "headings": []string{}, "mapping": map[string]int{},
		"date_format": "", "row_count": 0, "as_of": "", "problem": "Not a CSV or Excel file.", "refused": true,
	})
	f.inspect["notes.txt"] = string(data)
	path := writeTestFile(t, "notes.txt", "just some words\n")
	_, _, err := runCmd(t, f.serve(), "", groupName, "inspect", path)
	if exitcode.Of(err) == exitcode.OK {
		t.Fatal("a refused file must not exit 0")
	}
	if err.Error() != "notes.txt: Not a CSV or Excel file." {
		t.Errorf("message = %q, want %q", err.Error(), "notes.txt: Not a CSV or Excel file.")
	}
}
