package booksquickbooksimport

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	data, err := os.ReadFile(filepath.Join("..", "tests", "fixtures", "qbo-r2", "testdrive-journal.csv"))
	if err != nil {
		t.Fatal(err)
	}
	inspected := qbo.Inspect("testdrive-journal.csv", data, "")
	if inspected.Kind != api.KindHistory {
		t.Fatalf("Inspect kind %q, want %s", inspected.Kind, api.KindHistory)
	}
	req.History = history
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
