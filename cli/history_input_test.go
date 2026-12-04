package cli

import (
	"encoding/json"
	"reflect"
	"testing"

	"tinycld.org/cli/exitcode"
	"tinycld.org/packages/books-quickbooks-import/api"
)

// The fields of a history kind do not matter to the fake: the tests of the
// history name no column.
var historyFields = []fakeFieldDef{
	{ID: "date", Label: "Date", Required: true, IsDate: true},
	{ID: "account", Label: "Account", Required: true},
}

// knowsKind makes the fake answer the inspect of the file as the kind.
func (f *fakeQBO) knowsKind(name, kind string) {
	f.inspect[name] = inspectAnswer(name, kind, historyFields, []string{"Date", "Account"}, map[string]int{"date": 0, "account": 1}, 1, "")
}

// requestParts are the part names of the files of a plan request, in order.
func requestParts(t *testing.T, request map[string]any) []string {
	t.Helper()
	parts := []string{}
	files, _ := request["files"].([]any)
	for _, item := range files {
		file, _ := item.(map[string]any)
		part, _ := file["part"].(string)
		if part != "file_"+file["kind"].(string) {
			t.Errorf("file %v: want the part file_<kind>", file)
		}
		parts = append(parts, part)
	}
	return parts
}

func TestImportKindsAreTheCutoverKindsAndThenTheHistoryKinds(t *testing.T) {
	want := []string{
		"accounts", "customers", "vendors", "products", "inventory", "balances", "purchase-orders",
		"history", "inventory-history", "open-invoices", "unpaid-bills",
	}
	if got := cutoverKindList(); !reflect.DeepEqual(got, want) {
		t.Errorf("kind ids = %v\nwant     %v", got, want)
	}
	for _, k := range api.HistoryKinds {
		if !isCutoverKind(k.ID) {
			t.Errorf("%s is not a kind of the input", k.ID)
		}
		if got := kindName(k.ID); got != k.Name {
			t.Errorf("kindName(%s) = %q, want %q", k.ID, got, k.Name)
		}
	}
	if got := kindName(api.KindUnpaidBills); got != "A/P Aging Detail" {
		t.Errorf("kindName(unpaid-bills) = %q, want A/P Aging Detail", got)
	}
}

// The history choice and the files of the four history kinds go to the plan
// route as the screen sends them.
func TestCutoverInputWithHistorySendsTheChoiceAndTheHistoryFiles(t *testing.T) {
	f := newFakeQBO(t)
	f.knowsAccounts("accounts.csv")
	f.plan = emptyPlan(t)
	files := map[string]string{"accounts": writeTestFile(t, "accounts.csv", accountsCSV)}
	for _, k := range api.HistoryKinds {
		name := k.ID + ".csv"
		f.knowsKind(name, k.ID)
		files[k.ID] = writeTestFile(t, name, "Date,Account\n01/02/2026,Checking\n")
	}
	if _, _, err := runCutoverPlan(t, f, map[string]any{"date": "2026-06-30", "files": files, "history": true, "history_start": "2026-01-01"}); err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	request, plan := f.planRequestOf(t)
	if request["history"] != true {
		t.Errorf("request history = %v, want true", request["history"])
	}
	if request["history_start"] != "2026-01-01" {
		t.Errorf("request history_start = %v, want 2026-01-01", request["history_start"])
	}
	want := []string{"file_accounts", "file_history", "file_inventory-history", "file_open-invoices", "file_unpaid-bills"}
	if got := requestParts(t, request); !reflect.DeepEqual(got, want) {
		t.Errorf("request parts = %v\nwant          %v", got, want)
	}
	if got := plan.Files["file_history"]; got.Name != "history.csv" || got.Data != "Date,Account\n01/02/2026,Checking\n" {
		t.Errorf("part file_history = %+v, want history.csv", got)
	}
	for _, r := range f.requests {
		if r.line() == "POST "+fakeInspectRoute && r.Files["file"].Name == "open-invoices.csv" && r.Fields["kind"] != api.KindOpenInvoices {
			t.Errorf("the inspect of open-invoices.csv names the kind %q, want %s", r.Fields["kind"], api.KindOpenInvoices)
		}
	}
}

func TestCutoverInputWithoutHistorySendsTheChoiceOff(t *testing.T) {
	f, path := inputFake(t)
	if _, _, err := runCutoverPlan(t, f, map[string]any{"date": "2026-06-30", "files": map[string]string{"accounts": path}}); err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	request, _ := f.planRequestOf(t)
	if request["history"] != false {
		t.Errorf("request history = %v, want false when the input does not name it", request["history"])
	}
}

func TestCutoverInputWithAHistoryThatIsNoBooleanIsAUsageError(t *testing.T) {
	f, path := inputFake(t)
	_, _, err := runCutoverPlan(t, f, map[string]any{"date": "2026-06-30", "files": map[string]string{"accounts": path}, "history": "yes"})
	requireUsage(t, err, "history")
	if len(f.requests) != 0 {
		t.Errorf("requests = %v, want none", f.lines())
	}
}

// The schema of the input names the key and the eleven kind ids, for each of
// the two commands.
func TestSchemaOfTheInputNamesHistoryAndTheHistoryKinds(t *testing.T) {
	for _, command := range []string{"plan", "run"} {
		spec := specOfCommand(t, "cutover", command)
		var schema struct {
			Properties struct {
				History struct {
					Type string `json:"type"`
				} `json:"history"`
				Files struct {
					PropertyNames struct {
						Enum []string `json:"enum"`
					} `json:"propertyNames"`
				} `json:"files"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(spec.Input, &schema); err != nil {
			t.Fatalf("cutover %s: the input is not a JSON Schema: %v", command, err)
		}
		if schema.Properties.History.Type != "boolean" {
			t.Errorf("cutover %s: history has the type %q, want boolean", command, schema.Properties.History.Type)
		}
		if got := schema.Properties.Files.PropertyNames.Enum; !reflect.DeepEqual(got, cutoverKindList()) || len(got) != 11 {
			t.Errorf("cutover %s: the kinds of files = %v, want the eleven kind ids", command, got)
		}
	}
}
