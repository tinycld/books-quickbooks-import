package cli

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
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
		"lists",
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

// planFilesOf are the `files` entries of a plan request.
func planFilesOf(request map[string]any) []map[string]any {
	out := []map[string]any{}
	items, _ := request["files"].([]any)
	for _, item := range items {
		file, _ := item.(map[string]any)
		out = append(out, file)
	}
	return out
}

func inspectRequestsOf(f *fakeQBO) []fakeRequest {
	out := []fakeRequest{}
	for _, r := range f.requests {
		if r.line() == "POST "+fakeInspectRoute {
			out = append(out, r)
		}
	}
	return out
}

func TestCutoverInputWithAListsFileSendsTheKindLists(t *testing.T) {
	f := newFakeQBO(t)
	f.inspect["lists.iif"] = inspectAnswer("lists.iif", api.KindLists, []fakeFieldDef{}, []string{}, map[string]int{}, 0, "")
	f.plan = emptyPlan(t)
	path := writeTestFile(t, "lists.iif", "!ACCNT\tNAME\n")
	if _, _, err := runCutoverPlan(t, f, map[string]any{"date": "2026-06-30", "files": map[string]string{"lists": path}}); err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	inspects := inspectRequestsOf(f)
	if len(inspects) != 1 || inspects[0].Fields["kind"] != api.KindLists {
		t.Fatalf("inspect requests = %+v, want one with the kind lists", inspects)
	}
	request, plan := f.planRequestOf(t)
	files := planFilesOf(request)
	if len(files) != 1 || files[0]["kind"] != "lists" || files[0]["part"] != "file_lists" {
		t.Fatalf("plan files = %v, want one {kind lists, part file_lists}", files)
	}
	if mapping, _ := files[0]["mapping"].(map[string]any); len(mapping) != 0 {
		t.Errorf("mapping = %v, want none", mapping)
	}
	if got := plan.Files["file_lists"]; got.Name != "lists.iif" {
		t.Errorf("part file_lists = %+v, want lists.iif", got)
	}
}

func TestCutoverInputWithTwoJournalFilesSendsOnePartForEach(t *testing.T) {
	f := newFakeQBO(t)
	f.inspect["a.csv"] = inspectAnswer("a.csv", "history", historyFields, []string{"Date", "Account"}, map[string]int{"date": 0, "account": 1}, 1, "")
	f.inspect["b.csv"] = inspectAnswer("b.csv", "history", historyFields, []string{"Account", "Date"}, map[string]int{"date": 1, "account": 0}, 1, "")
	f.plan = emptyPlan(t)
	a := writeTestFile(t, "a.csv", "Date,Account\n01/02/2026,Checking\n")
	b := writeTestFile(t, "b.csv", "Account,Date\nChecking,01/03/2026\n")
	doc := map[string]any{
		"date": "2026-06-30", "files": map[string]any{"history": []string{a, b}},
		"history": true, "history_start": "2026-01-01",
		"mappings": map[string]any{"history": map[string]string{"date": "Date"}},
	}
	if _, _, err := runCutoverPlan(t, f, doc); err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	if got := len(inspectRequestsOf(f)); got != 2 {
		t.Errorf("inspect requests = %d, want 2", got)
	}
	request, plan := f.planRequestOf(t)
	files := planFilesOf(request)
	if len(files) != 2 || files[0]["part"] != "file_history_1" || files[1]["part"] != "file_history_2" {
		t.Fatalf("plan files = %v, want the parts file_history_1 and file_history_2", files)
	}
	for i, wantColumn := range []float64{0, 1} {
		mapping, _ := files[i]["mapping"].(map[string]any)
		if files[i]["kind"] != "history" || mapping["date"] != wantColumn {
			t.Errorf("file %d = %v, want kind history and the date column %v", i+1, files[i], wantColumn)
		}
	}
	if plan.Files["file_history_1"].Name != "a.csv" || plan.Files["file_history_2"].Name != "b.csv" {
		t.Errorf("parts = %+v, want a.csv and b.csv", plan.Files)
	}
}

func TestCutoverInputWithOneJournalFileKeepsThePartName(t *testing.T) {
	for name, value := range map[string]func(string) any{
		"a string": func(p string) any { return p },
		"a list":   func(p string) any { return []string{p} },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeQBO(t)
			f.knowsKind("a.csv", "history")
			f.plan = emptyPlan(t)
			path := writeTestFile(t, "a.csv", "Date,Account\n01/02/2026,Checking\n")
			doc := map[string]any{"date": "2026-06-30", "files": map[string]any{"history": value(path)}, "history": true, "history_start": "2026-01-01"}
			if _, _, err := runCutoverPlan(t, f, doc); err != nil {
				t.Fatalf("exit %d: %v", exitcode.Of(err), err)
			}
			request, _ := f.planRequestOf(t)
			files := planFilesOf(request)
			if len(files) != 1 || files[0]["part"] != "file_history" {
				t.Errorf("plan files = %v, want the part file_history", files)
			}
		})
	}
}

func TestCutoverInputFileListRules(t *testing.T) {
	a := writeTestFile(t, "a.csv", accountsCSV)
	b := writeTestFile(t, "b.csv", accountsCSV)
	many := make([]string, api.MaxJournalFiles+1)
	for i := range many {
		many[i] = a
	}
	cases := []struct {
		name string
		doc  map[string]any
		want string
	}{
		{"two paths of accounts", map[string]any{"files": map[string]any{"accounts": []string{a, b}}}, "files.accounts"},
		{"an empty list", map[string]any{"files": map[string]any{"history": []string{}}, "history": true, "history_start": "2026-01-01"}, "files.history"},
		{"too many journal files", map[string]any{"files": map[string]any{"history": many}, "history": true, "history_start": "2026-01-01"}, "12"},
		{"a number", map[string]any{"files": map[string]any{"history": 5}, "history": true, "history_start": "2026-01-01"}, "files.history"},
		{"mappings of lists", map[string]any{"files": map[string]any{"lists": a}, "mappings": map[string]any{"lists": map[string]string{"name": "Name"}}}, "A lists file has no columns to map."},
		{"date format of lists", map[string]any{"files": map[string]any{"lists": a}, "date_format": map[string]string{"lists": "MM/DD/YYYY"}}, "A lists file has no dates to read."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeQBO(t)
			f.knowsAccounts("a.csv")
			f.plan = emptyPlan(t)
			c.doc["date"] = "2026-06-30"
			_, _, err := runCutoverPlan(t, f, c.doc)
			requireUsage(t, err, c.want)
			if len(f.requests) != 0 {
				t.Errorf("requests = %v, want none", f.lines())
			}
		})
	}
}

func TestCutoverInputHistoryStartRules(t *testing.T) {
	cases := []struct {
		name, start, usage string
		sent               bool
	}{
		{"missing", "", `history_start is needed with "history": true: the first day of the history (YYYY-MM-DD).`, false},
		{"not a day", "2026-13-01", `The history start is not a day: "2026-13-01".`, false},
		{"after the date", "2026-12-01", "The history start 2026-12-01 is after the starting date 2026-11-30.", false},
		{"on the date", "2026-11-30", "", true},
		{"before the date", "2026-03-01", "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeQBO(t)
			f.knowsKind("a.csv", "history")
			f.plan = emptyPlan(t)
			path := writeTestFile(t, "a.csv", "Date,Account\n01/02/2026,Checking\n")
			doc := map[string]any{"date": "2026-11-30", "files": map[string]string{"history": path}, "history": true}
			if c.start != "" {
				doc["history_start"] = c.start
			}
			_, _, err := runCutoverPlan(t, f, doc)
			if !c.sent {
				requireUsage(t, err, c.usage)
				if len(f.requests) != 0 {
					t.Errorf("requests = %v, want none", f.lines())
				}
				return
			}
			if err != nil {
				t.Fatalf("exit %d: %v", exitcode.Of(err), err)
			}
			request, _ := f.planRequestOf(t)
			if request["history_start"] != c.start {
				t.Errorf("history_start = %v, want %s", request["history_start"], c.start)
			}
		})
	}
	t.Run("history off", func(t *testing.T) {
		f := newFakeQBO(t)
		f.knowsAccounts("accounts.csv")
		f.plan = emptyPlan(t)
		path := writeTestFile(t, "accounts.csv", accountsCSV)
		doc := map[string]any{"date": "2026-11-30", "files": map[string]string{"accounts": path}, "history": false, "history_start": "nonsense"}
		if _, _, err := runCutoverPlan(t, f, doc); err != nil {
			t.Fatalf("exit %d: %v", exitcode.Of(err), err)
		}
		request, _ := f.planRequestOf(t)
		if request["history_start"] != "" {
			t.Errorf("history_start = %q, want empty with history off", request["history_start"])
		}
	})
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

// The schema of the input names the key, the twelve kind ids with lists, the
// file list and the history start, for each of the two commands; the inspect
// schema names the source, the lists and the two dates.
func TestSchemaOfTheInputNamesHistoryAndTheHistoryKinds(t *testing.T) {
	for _, command := range []string{"plan", "run"} {
		spec := specOfCommand(t, "cutover", command)
		var schema struct {
			Properties struct {
				History struct {
					Type        string `json:"type"`
					Description string `json:"description"`
				} `json:"history"`
				HistoryStart struct {
					Description string `json:"description"`
				} `json:"history_start"`
				Files struct {
					Description   string `json:"description"`
					PropertyNames struct {
						Enum []string `json:"enum"`
					} `json:"propertyNames"`
				} `json:"files"`
				Mappings struct {
					PropertyNames struct {
						Enum []string `json:"enum"`
					} `json:"propertyNames"`
				} `json:"mappings"`
				DateFormat struct {
					Description   string `json:"description"`
					PropertyNames struct {
						Enum []string `json:"enum"`
					} `json:"propertyNames"`
				} `json:"date_format"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(spec.Input, &schema); err != nil {
			t.Fatalf("cutover %s: the input is not a JSON Schema: %v", command, err)
		}
		if schema.Properties.History.Type != "boolean" {
			t.Errorf("cutover %s: history has the type %q, want boolean", command, schema.Properties.History.Type)
		}
		if got := schema.Properties.Files.PropertyNames.Enum; !reflect.DeepEqual(got, cutoverKindList()) || len(got) != 12 || got[0] != api.KindLists {
			t.Errorf("cutover %s: the kinds of files = %v, want lists and the eleven kind ids", command, got)
		}
		if got := schema.Properties.Mappings.PropertyNames.Enum; slices.Contains(got, api.KindLists) || len(got) != 11 {
			t.Errorf("cutover %s: the kinds of mappings = %v, want the eleven without lists", command, got)
		}
		if got := schema.Properties.DateFormat.PropertyNames.Enum; slices.Contains(got, api.KindLists) || len(got) != 11 {
			t.Errorf("cutover %s: the kinds of date_format = %v, want the eleven without lists", command, got)
		}
		if text := schema.Properties.DateFormat.Description; !strings.Contains(text, "lists file has no dates") {
			t.Errorf("cutover %s: the text of date_format = %q, want it to say a lists file has no dates", command, text)
		}
		files, history := schema.Properties.Files.Description, schema.Properties.History.Description
		for _, want := range []string{api.KindListsName, "list of strings", "12"} {
			if !strings.Contains(files, want) {
				t.Errorf("cutover %s: the text of files has no %q:\n%s", command, want, files)
			}
		}
		if start := schema.Properties.HistoryStart.Description; !strings.Contains(start, "on or before `date`") || !strings.Contains(start, "needed") {
			t.Errorf("cutover %s: the text of history_start = %q, want its rule", command, start)
		}
		if strings.Contains(history, "no opening balance entry") || !strings.Contains(history, "less the lines of the history") {
			t.Errorf("cutover %s: the text of history must give the opening balance rule of spec 10.2:\n%s", command, history)
		}
	}
	spec := specOfCommand(t, "inspect")
	output, _ := schemaProperties(t, spec.Output)
	for _, want := range []string{"source", "lists", "first_date", "last_date"} {
		if !slices.Contains(output, want) {
			t.Errorf("inspect output properties = %v, want %s", output, want)
		}
	}
}
