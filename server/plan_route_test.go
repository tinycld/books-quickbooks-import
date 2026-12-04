package booksquickbooksimport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tinycld.org/packages/books-quickbooks-import/api"
	"tinycld.org/packages/books-quickbooks-import/qbo"
)

// POST /api/books-quickbooks-import/plan, on the core-only app of the inspect
// route tests: the route reads no stored data.

const testPlanURL = "/api/books-quickbooks-import/plan"

type testPart struct {
	part, fileName string
	data           []byte
}

func (ta *inspectApp) postPlan(t *testing.T, token string, request any, parts ...testPart) *httptest.ResponseRecorder {
	t.Helper()
	text, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := w.WriteField("request", string(text)); err != nil {
		t.Fatal(err)
	}
	for _, p := range parts {
		part, err := w.CreateFormFile(p.part, p.fileName)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(p.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, testPlanURL, &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	rec := httptest.NewRecorder()
	ta.mux.ServeHTTP(rec, req)
	return rec
}

// testAccountsRequest is a plan request for the real accounts file in the
// part files.0, with the mapping Inspect suggests.
func testAccountsRequest(t *testing.T) (api.PlanRequest, testPart) {
	t.Helper()
	data := accountsFile(t)
	inspected := qbo.Inspect("testdrive-accounts.csv", data, "")
	if inspected.Kind != "accounts" {
		t.Fatalf("Inspect kind %q, want accounts", inspected.Kind)
	}
	req := api.PlanRequest{
		Date:  "2026-12-02",
		Files: []api.PlanFile{{Kind: "accounts", Part: "files.0", Mapping: inspected.Mapping, DateFormat: inspected.DateFormat}},
	}
	return req, testPart{part: "files.0", fileName: "testdrive-accounts.csv", data: data}
}

func testRefusal(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400; body %.500s", rec.Code, rec.Body.String())
	}
	var refusal struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &refusal); err != nil || refusal.Message == "" {
		t.Fatalf("a 400 with no message: %.500s", rec.Body.String())
	}
	return refusal.Message
}

func TestPlanRoute_AnswersThePlan(t *testing.T) {
	ta := newInspectApp(t)
	req, part := testAccountsRequest(t)
	rec := ta.postPlan(t, ta.signedInUser(t, false), req, part)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %.500s", rec.Code, rec.Body.String())
	}
	var got api.PlanResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode %.500s: %v", rec.Body.String(), err)
	}
	if len(got.Kinds) == 0 || got.Kinds[0].Kind != "accounts" {
		t.Fatalf("kinds %+v, want kinds[0] accounts", got.Kinds)
	}
	if got.Kinds[0].Ready == 0 || len(got.Writes) == 0 {
		t.Errorf("Ready %d with %d write groups, want the accounts of the file planned", got.Kinds[0].Ready, len(got.Writes))
	}
}

func TestPlanRoute_RefusesWithoutAUser(t *testing.T) {
	ta := newInspectApp(t)
	req, part := testAccountsRequest(t)
	rec := ta.postPlan(t, "", req, part)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status %d, want 401; body %.500s", rec.Code, rec.Body.String())
	}
}

func TestPlanRoute_RefusesAnUnknownKind(t *testing.T) {
	ta := newInspectApp(t)
	req, part := testAccountsRequest(t)
	req.Files[0].Kind = "nonsense"
	msg := testRefusal(t, ta.postPlan(t, ta.signedInUser(t, false), req, part))
	if !strings.Contains(msg, "nonsense") {
		t.Errorf("message %q, want it to name the kind nonsense", msg)
	}
}

func TestPlanRoute_RefusesAMissingFilePart(t *testing.T) {
	ta := newInspectApp(t)
	req, _ := testAccountsRequest(t)
	testRefusal(t, ta.postPlan(t, ta.signedInUser(t, false), req))
}

func TestPlanRoute_RefusesAColumnTheFileDoesNotHave(t *testing.T) {
	ta := newInspectApp(t)
	req, part := testAccountsRequest(t)
	req.Files[0].Mapping["detail_type"] = 99
	msg := testRefusal(t, ta.postPlan(t, ta.signedInUser(t, false), req, part))
	if folded := strings.ToLower(msg); !strings.Contains(folded, "detail type") && !strings.Contains(folded, "detail_type") {
		t.Errorf("message %q, want it to name the field Detail type", msg)
	}
}

func TestPlanRoute_RefusesAFileInspectRefuses(t *testing.T) {
	ta := newInspectApp(t)
	req, _ := testAccountsRequest(t)
	pdf, err := os.ReadFile(filepath.Join("..", "tests", "fixtures", "qbo-cases", "notes.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	msg := testRefusal(t, ta.postPlan(t, ta.signedInUser(t, false), req, testPart{part: "files.0", fileName: "notes.pdf", data: pdf}))
	if msg != "notes.pdf: Not a CSV or Excel file." {
		t.Errorf("message %q, want %q", msg, "notes.pdf: Not a CSV or Excel file.")
	}
}

// testHistoryRequest is testAccountsRequest with the real Journal in the part
// files.1.
func testHistoryRequest(t *testing.T, history bool) (api.PlanRequest, []testPart) {
	t.Helper()
	req, accounts := testAccountsRequest(t)
	data, err := os.ReadFile(filepath.Join("..", "tests", "fixtures", "qbo", "testdrive-journal.csv"))
	if err != nil {
		t.Fatal(err)
	}
	inspected := qbo.Inspect("testdrive-journal.csv", data, "")
	if inspected.Kind != api.KindHistory {
		t.Fatalf("Inspect kind %q, want %s", inspected.Kind, api.KindHistory)
	}
	req.History = history
	if history {
		// 24 days before the first transaction (2026-06-25): no warning.
		req.HistoryStart = "2026-06-01"
	}
	req.Files = append(req.Files, api.PlanFile{Kind: api.KindHistory, Part: "files.1", Mapping: inspected.Mapping, DateFormat: inspected.DateFormat})
	return req, []testPart{accounts, {part: "files.1", fileName: "testdrive-journal.csv", data: data}}
}

func testPlanAnswer(t *testing.T, rec *httptest.ResponseRecorder) api.PlanResponse {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %.500s", rec.Code, rec.Body.String())
	}
	var got api.PlanResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode %.500s: %v", rec.Body.String(), err)
	}
	return got
}

func testHistoryKind(t *testing.T, resp api.PlanResponse) api.PlanKind {
	t.Helper()
	for _, k := range resp.Kinds {
		if k.Kind == api.KindHistory {
			return k
		}
	}
	t.Fatalf("the plan has no history kind: %+v", resp.Kinds)
	return api.PlanKind{}
}

func TestPlanRoute_PlansTheHistoryWhenTheRequestAsks(t *testing.T) {
	ta := newInspectApp(t)
	req, parts := testHistoryRequest(t, true)
	got := testPlanAnswer(t, ta.postPlan(t, ta.signedInUser(t, false), req, parts...))
	// 126 transactions of the real Journal have amounts; one of them is after
	// the Starting date.
	if k := testHistoryKind(t, got); k.Ready != 125 {
		t.Errorf("history: %d Ready, %d Skipped, %d Errors; want 125 Ready", k.Ready, k.Skipped, k.Errors)
	}
	groups := 0
	for _, g := range got.Writes {
		if g.Kind == api.KindHistory {
			groups++
		}
	}
	if groups == 0 {
		t.Error("the plan has no history group")
	}
}

func casesFile(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "tests", "fixtures", dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// testCasePlanFile is a file of the plan with the kind, the mapping and the
// date format that Inspect gives it.
func testCasePlanFile(t *testing.T, name, part string, data []byte) (api.PlanFile, testPart) {
	t.Helper()
	inspected := qbo.Inspect(name, data, "")
	if inspected.Kind == "" || inspected.Refused {
		t.Fatalf("%s: Inspect kind %q, problem %q", name, inspected.Kind, inspected.Problem)
	}
	file := api.PlanFile{Kind: inspected.Kind, Part: part, Mapping: inspected.Mapping, DateFormat: inspected.DateFormat}
	return file, testPart{part: part, fileName: name, data: data}
}

// testJournalCaseRequest is the plan of the QBO case history: its four list
// files, then each of the Journal parts (the file name of part n is
// "journal-<n>.csv").
func testJournalCaseRequest(t *testing.T, journals ...[]byte) (api.PlanRequest, []testPart) {
	t.Helper()
	req := api.PlanRequest{Date: "2026-11-29", History: true, HistoryStart: "2026-11-01"}
	var parts []testPart
	for i, name := range []string{"case-history-accounts.csv", "case-history-customers.csv", "case-history-vendors.csv", "case-history-products.csv"} {
		file, part := testCasePlanFile(t, name, fmt.Sprintf("files.%d", i), casesFile(t, "qbo-cases", name))
		req.Files = append(req.Files, file)
		parts = append(parts, part)
	}
	for i, data := range journals {
		file, part := testCasePlanFile(t, fmt.Sprintf("journal-%d.csv", i+1), fmt.Sprintf("file_history_%d", i+1), data)
		req.Files = append(req.Files, file)
		parts = append(parts, part)
	}
	return req, parts
}

// cutJournal cuts the case Journal after the line that starts with the text,
// and gives both parts the heading rows.
func cutJournal(t *testing.T, afterLine string) (first, second []byte) {
	t.Helper()
	whole := string(casesFile(t, "qbo-cases", "case-history-journal.csv"))
	at := strings.Index(whole, afterLine)
	if at < 0 {
		t.Fatalf("no line %q in the case Journal", afterLine)
	}
	end := at + strings.Index(whole[at:], "\n") + 1
	heading := strings.Join(strings.SplitAfter(whole, "\n")[:5], "")
	return []byte(whole[:end]), []byte(heading + whole[end:])
}

func historyRowCount(t *testing.T, got api.PlanResponse) int {
	t.Helper()
	return len(testHistoryKind(t, got).Rows)
}

func TestPlanRoute_TakesTwoJournalFiles(t *testing.T) {
	ta := newInspectApp(t)
	token := ta.signedInUser(t, false)
	whole := casesFile(t, "qbo-cases", "case-history-journal.csv")
	oneReq, oneParts := testJournalCaseRequest(t, whole)
	one := testPlanAnswer(t, ta.postPlan(t, token, oneReq, oneParts...))

	first, second := cutJournal(t, "Total for 9002")
	req, parts := testJournalCaseRequest(t, first, second)
	got := testPlanAnswer(t, ta.postPlan(t, token, req, parts...))
	if len(got.JournalFiles) != 2 || got.JournalFiles[0].File != "journal-1.csv" || got.JournalFiles[1].File != "journal-2.csv" {
		t.Fatalf("journal_files = %+v, want the two parts in date order", got.JournalFiles)
	}
	if got.JournalFiles[0].Last >= got.JournalFiles[1].First {
		t.Errorf("journal_files = %+v, want the first part before the second", got.JournalFiles)
	}
	for _, row := range testHistoryKind(t, got).Rows {
		if row.File == "" {
			t.Errorf("history row %d has no file", row.Row)
		}
	}
	if two, whole := historyRowCount(t, got), historyRowCount(t, one); two != whole || two == 0 {
		t.Errorf("two parts: %d history rows, one file: %d; want the same count", two, whole)
	}
}

func TestPlanRoute_AnswersTheJournalWarnings(t *testing.T) {
	ta := newInspectApp(t)
	req, parts := testJournalCaseRequest(t, casesFile(t, "qbo-cases", "case-history-journal.csv"))
	req.HistoryStart = "2026-06-01"
	got := testPlanAnswer(t, ta.postPlan(t, ta.signedInUser(t, false), req, parts...))
	want := []api.JournalGap{{
		From: "2026-06-01",
		To:   "2026-11-01",
		Text: "No transactions from 2026-06-01 to 2026-11-01. If a Journal file is missing, add it. If the company had no transactions then, confirm.",
	}}
	if !reflect.DeepEqual(got.JournalGaps, want) {
		t.Errorf("journal_gaps = %+v, want %+v", got.JournalGaps, want)
	}
	groups := 0
	for _, g := range got.Writes {
		if g.Kind == api.KindHistory {
			groups++
		}
	}
	if groups == 0 {
		t.Error("the plan has no history write group")
	}
}

func TestPlanRoute_RefusesTooManyFiles(t *testing.T) {
	ta := newInspectApp(t)
	token := ta.signedInUser(t, false)
	max := len(qbo.Kinds()) - 1 + api.MaxJournalFiles
	req := api.PlanRequest{Date: "2026-12-02"}
	for i := 0; i <= max; i++ {
		req.Files = append(req.Files, api.PlanFile{Kind: api.KindAccounts, Part: fmt.Sprintf("files.%d", i)})
	}
	msg := testRefusal(t, ta.postPlan(t, token, req))
	if want := fmt.Sprintf("A plan reads at most %d files.", max); msg != want {
		t.Errorf("message %q, want %q", msg, want)
	}

	// MaxJournalFiles Journal files, each one day apart so none overlaps, are
	// planned.
	heading := strings.Join(strings.SplitAfter(string(casesFile(t, "qbo-cases", "case-history-journal.csv")), "\n")[:5], "")
	journals := make([][]byte, api.MaxJournalFiles)
	for i := range journals {
		group, day := 9001+i, 2+i
		body := fmt.Sprintf("%d,,,,,,,,\n"+
			",11/%02d/2026,Deposit,,,QBO hist deposit,QBO hist Checking,\"1,000.00\",\n"+
			",11/%02d/2026,Deposit,,,,QBO hist Sales,,\"1,000.00\"\n"+
			"Total for %d,,,,,,,\"$1,000.00\",\"$1,000.00\"\n", group, day, day, group)
		journals[i] = []byte(heading + body)
	}
	jreq, parts := testJournalCaseRequest(t, journals...)
	rec := ta.postPlan(t, token, jreq, parts...)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d Journal files: status %d: %s", api.MaxJournalFiles, rec.Code, rec.Body.String())
	}
	got := testPlanAnswer(t, rec)
	if len(got.JournalFiles) != api.MaxJournalFiles {
		t.Errorf("journal_files has %d entries, want %d", len(got.JournalFiles), api.MaxJournalFiles)
	}
}

func TestPlanRoute_TakesAListsFile(t *testing.T) {
	ta := newInspectApp(t)
	data := casesFile(t, "qbd-cases", "case-lists-accounts.iif")
	req := api.PlanRequest{Date: "2026-12-02", Files: []api.PlanFile{{Kind: api.KindLists, Part: "files.0"}}}
	got := testPlanAnswer(t, ta.postPlan(t, ta.signedInUser(t, false), req, testPart{part: "files.0", fileName: "case-lists-accounts.iif", data: data}))
	rows := 0
	for _, k := range got.Kinds {
		if k.Kind == api.KindLists {
			t.Errorf("the plan has a kind %q", api.KindLists)
		}
		if k.Kind == api.KindAccounts {
			rows = len(k.Rows)
		}
	}
	if rows == 0 {
		t.Errorf("the plan has no accounts rows: %+v", got.Kinds)
	}
}

func TestPlanRoute_SkipsTheHistoryWithoutTheChoice(t *testing.T) {
	ta := newInspectApp(t)
	req, parts := testHistoryRequest(t, false)
	got := testPlanAnswer(t, ta.postPlan(t, ta.signedInUser(t, false), req, parts...))
	if k := testHistoryKind(t, got); k.Ready != 0 || k.Errors != 0 || k.Skipped != 127 {
		t.Errorf("history: %d Ready, %d Skipped, %d Errors; want 127 Skipped", k.Ready, k.Skipped, k.Errors)
	}
	for _, g := range got.Writes {
		if g.Kind == api.KindHistory {
			t.Fatal("a history group with Include history off")
		}
	}
}
