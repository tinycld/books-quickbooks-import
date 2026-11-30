package cli

import (
	"reflect"
	"strings"
	"testing"

	"tinycld.org/cli/exitcode"
	"tinycld.org/packages/books-quickbooks-import/api"
)

const accountsCSV = "Full name,Type,Detail type,Account #,Description\nChecking,Bank,Checking,1000,\n"

// runCutoverPlan runs `cutover plan` with the input document on stdin.
func runCutoverPlan(t *testing.T, f *fakeQBO, doc map[string]any, flags ...string) (string, string, error) {
	t.Helper()
	args := append([]string{groupName, "cutover", "plan", "--input", "-"}, flags...)
	return runCmd(t, f.serve(), inputDoc(t, doc), args...)
}

// inputFake answers an inspect of accounts.csv and an empty plan.
func inputFake(t *testing.T) (*fakeQBO, string) {
	f := newFakeQBO(t)
	f.knowsAccounts("accounts.csv")
	f.plan = emptyPlan(t)
	return f, writeTestFile(t, "accounts.csv", accountsCSV)
}

// requireUsage asserts a usage error whose message names want.
func requireUsage(t *testing.T, err error, want string) {
	t.Helper()
	if got := exitcode.Of(err); got != exitcode.Usage {
		t.Fatalf("exit = %d, want %d; err: %v", got, exitcode.Usage, err)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("message = %q, want it to name %s", err.Error(), want)
	}
}

// requireNoPlan asserts that no plan was asked and nothing was written.
func requireNoPlan(t *testing.T, f *fakeQBO) {
	t.Helper()
	for _, line := range f.lines() {
		if line == "POST "+fakePlanRoute || line == "POST "+fakeBatchRoute {
			t.Errorf("requests = %v, want no plan and no write", f.lines())
		}
	}
}

// A file over the limit is a usage error that names its path, before any
// request.
func TestCutoverInputWithAFileOverTheLimitIsAUsageError(t *testing.T) {
	f := newFakeQBO(t)
	f.knowsAccounts("accounts.csv")
	f.plan = emptyPlan(t)
	path := bigTestFile(t, "accounts.csv")
	_, _, err := runCutoverPlan(t, f, map[string]any{"date": "2026-06-30", "files": map[string]string{"accounts": path}})
	if got := exitcode.Of(err); got != exitcode.Usage {
		t.Errorf("exit = %d, want %d; err: %v", got, exitcode.Usage, err)
	}
	if want := path + ": " + api.ProblemTooBig; err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
	if len(f.requests) != 0 {
		t.Errorf("requests = %v, want none", f.lines())
	}
}

func TestCutoverInputWithAnUnknownKindIsAUsageError(t *testing.T) {
	f, path := inputFake(t)
	_, _, err := runCutoverPlan(t, f, map[string]any{"date": "2026-06-30", "files": map[string]string{"invoices": path}})
	requireUsage(t, err, "invoices")
	if len(f.requests) != 0 {
		t.Errorf("requests = %v, want none", f.lines())
	}
}

func TestCutoverInputWithAMappingOfAKindWithNoFileIsAUsageError(t *testing.T) {
	f, path := inputFake(t)
	_, _, err := runCutoverPlan(t, f, map[string]any{
		"date":     "2026-06-30",
		"files":    map[string]string{"accounts": path},
		"mappings": map[string]map[string]string{"vendors": {"name": "Vendor"}},
	})
	requireUsage(t, err, "vendors")
	requireNoPlan(t, f)
}

// The fields of a kind come from the inspect answer of its file.
func TestCutoverInputWithAnUnknownFieldIsAUsageError(t *testing.T) {
	f, path := inputFake(t)
	_, _, err := runCutoverPlan(t, f, map[string]any{
		"date":     "2026-06-30",
		"files":    map[string]string{"accounts": path},
		"mappings": map[string]map[string]string{"accounts": {"colour": "Type"}},
	})
	requireUsage(t, err, "colour")
	requireNoPlan(t, f)
}

func TestCutoverInputWithAHeadingTheFileDoesNotHaveIsAUsageError(t *testing.T) {
	f, path := inputFake(t)
	_, _, err := runCutoverPlan(t, f, map[string]any{
		"date":     "2026-06-30",
		"files":    map[string]string{"accounts": path},
		"mappings": map[string]map[string]string{"accounts": {"description": "Nope"}},
	})
	requireUsage(t, err, "Nope")
	requireNoPlan(t, f)
}

func TestCutoverInputWithAnUnknownDateFormatIsAUsageError(t *testing.T) {
	f, path := inputFake(t)
	_, _, err := runCutoverPlan(t, f, map[string]any{
		"date":        "2026-06-30",
		"files":       map[string]string{"accounts": path},
		"date_format": map[string]string{"accounts": "DD.MM.YYYY"},
	})
	if got := exitcode.Of(err); got != exitcode.Usage {
		t.Fatalf("exit = %d, want %d; err: %v", got, exitcode.Usage, err)
	}
	requireNoPlan(t, f)
}

func TestCutoverInputWithADateThatIsNotADayIsAUsageError(t *testing.T) {
	for _, date := range []string{"06/30/2026", "2026-6-30", ""} {
		f, path := inputFake(t)
		_, _, err := runCutoverPlan(t, f, map[string]any{"date": date, "files": map[string]string{"accounts": path}})
		if got := exitcode.Of(err); got != exitcode.Usage {
			t.Errorf("date %q: exit = %d, want %d; err: %v", date, got, exitcode.Usage, err)
		}
		requireNoPlan(t, f)
	}
}

func TestCutoverInputWithNoFileIsAUsageError(t *testing.T) {
	for _, doc := range []map[string]any{
		{"date": "2026-06-30"},
		{"date": "2026-06-30", "files": map[string]string{}},
	} {
		f, _ := inputFake(t)
		_, _, err := runCutoverPlan(t, f, doc)
		requireUsage(t, err, "The input needs one file or more.")
		if len(f.requests) != 0 {
			t.Errorf("%v: requests = %v, want none", doc, f.lines())
		}
	}
}

// A heading becomes the index of the first column that has it; a field the
// input does not name keeps the column the server suggested; the income and
// expenses switch is on when the input does not name it.
func TestCutoverInputMappingBecomesColumnIndexesOfThePlanRequest(t *testing.T) {
	f := newFakeQBO(t)
	f.inspect["accounts.csv"] = inspectAnswer("accounts.csv", "accounts", accountFields,
		[]string{"Full name", "Type", "Notes", "Detail type", "Notes"},
		map[string]int{"name": 0, "type": 1, "detail_type": 3, "number": -1, "description": -1}, 1, "")
	f.plan = emptyPlan(t)
	path := writeTestFile(t, "accounts.csv", "Full name,Type,Notes,Detail type,Notes\nChecking,Bank,a,Checking,b\n")
	_, _, err := runCutoverPlan(t, f, map[string]any{
		"date":     "2026-06-30",
		"files":    map[string]string{"accounts": path},
		"mappings": map[string]map[string]string{"accounts": {"description": "Notes"}},
	})
	if err != nil {
		t.Fatalf("exit %d: %v", exitcode.Of(err), err)
	}
	request, _ := f.planRequestOf(t)
	files, _ := request["files"].([]any)
	if len(files) != 1 {
		t.Fatalf("request files = %v, want one", request["files"])
	}
	file, _ := files[0].(map[string]any)
	want := map[string]any{"name": 0.0, "type": 1.0, "detail_type": 3.0, "number": -1.0, "description": 2.0}
	if !reflect.DeepEqual(file["mapping"], want) {
		t.Errorf("mapping = %v, want %v", file["mapping"], want)
	}
	if file["kind"] != "accounts" || file["part"] != "file_accounts" {
		t.Errorf("file = %v, want kind accounts in the part file_accounts", file)
	}
	if request["income_and_expenses"] != true {
		t.Errorf("income_and_expenses = %v, want true when the input does not name it", request["income_and_expenses"])
	}
}
