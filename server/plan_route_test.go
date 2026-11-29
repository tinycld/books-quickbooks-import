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
		Date:  "2026-11-29",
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
