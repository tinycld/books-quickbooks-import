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
	"sync/atomic"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"tinycld.org/core/oauth"
	"tinycld.org/core/rlstest"
	"tinycld.org/packages/books-quickbooks-import/api"
)

// POST /api/books-quickbooks-import/inspect. The test app has core's
// collections only, no Books collection: the route reads no stored data, so
// a read of a Books collection fails these tests.

const testInspectURL = "/api/books-quickbooks-import/inspect"

// inspectApp is a core-only app wired by Register, with its router built once
// (OnServe runs once).
type inspectApp struct {
	app *tests.TestApp
	mux http.Handler
}

func newInspectApp(t *testing.T) *inspectApp {
	t.Helper()
	oauth.ResetRegistry()
	t.Cleanup(oauth.ResetRegistry)
	app := rlstest.NewAssembledApp(t)
	Register(&pocketbase.PocketBase{App: app})
	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	var mux http.Handler
	serve := &core.ServeEvent{App: app, Router: router}
	if err := app.OnServe().Trigger(serve, func(e *core.ServeEvent) error {
		built, err := e.Router.BuildMux()
		mux = built
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return &inspectApp{app: app, mux: mux}
}

var testUserSeq atomic.Uint64

func (ta *inspectApp) signedInUser(t *testing.T, disabled bool) string {
	t.Helper()
	users, err := ta.app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatalf("find users: %v", err)
	}
	n := testUserSeq.Add(1)
	u := core.NewRecord(users)
	u.SetEmail(fmt.Sprintf("qbo-case-%d@example.com", n))
	u.Set("username", fmt.Sprintf("qbo_case_%d", n))
	u.Set("name", "QBO case user")
	u.Set("role", "member")
	u.SetVerified(true)
	rlstest.SetPassword(u, "Password123!")
	if err := ta.app.Save(u); err != nil {
		t.Fatalf("save user: %v", err)
	}
	token, err := u.NewAuthToken()
	if err != nil {
		t.Fatalf("mint token: %v", err)
	}
	if disabled {
		u.Set("disabled", true)
		if err := ta.app.Save(u); err != nil {
			t.Fatalf("disable user: %v", err)
		}
	}
	return token
}

// post sends a multipart body: a `file` part when fileName is not empty, and
// the form fields.
func (ta *inspectApp) post(t *testing.T, token, fileName string, data []byte, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if fileName != "" {
		part, err := w.CreateFormFile("file", fileName)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, testInspectURL, &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	rec := httptest.NewRecorder()
	ta.mux.ServeHTTP(rec, req)
	return rec
}

func accountsFile(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "tests", "fixtures", "qbo", "testdrive-accounts.csv"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestInspectRoute_AnswersTheKind(t *testing.T) {
	ta := newInspectApp(t)
	rec := ta.post(t, ta.signedInUser(t, false), "testdrive-accounts.csv", accountsFile(t), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
	var got api.InspectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	if got.Kind != "accounts" || got.Name != "testdrive-accounts.csv" || got.Refused || got.Problem != "" {
		t.Errorf("answer = %+v, want kind accounts for testdrive-accounts.csv", got)
	}
}

func TestInspectRoute_AnswersAListsFile(t *testing.T) {
	ta := newInspectApp(t)
	data, err := os.ReadFile(filepath.Join("..", "tests", "fixtures", "qbd-cases", "case-lists.iif"))
	if err != nil {
		t.Fatal(err)
	}
	rec := ta.post(t, ta.signedInUser(t, false), "case-lists.iif", data, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
	var got api.InspectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	if got.Kind != api.KindLists || got.Source != api.SourceDesktop || got.Refused {
		t.Fatalf("answer = %+v, want the lists of a Desktop file", got)
	}
	if len(got.Lists) != 4 {
		t.Fatalf("lists = %+v, want four", got.Lists)
	}
	for i, want := range []int{3, 2, 1, 2} {
		if got.Lists[i].Rows != want {
			t.Errorf("lists[%d] = %+v, want %d rows", i, got.Lists[i], want)
		}
	}
}

func TestInspectRoute_ForcedKind(t *testing.T) {
	ta := newInspectApp(t)
	rec := ta.post(t, ta.signedInUser(t, false), "testdrive-accounts.csv", accountsFile(t), map[string]string{"kind": "vendors"})
	var got api.InspectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
	if got.Kind != "vendors" {
		t.Errorf("Kind = %q, want the vendors of the kind field", got.Kind)
	}
}

func TestInspectRoute_RefusesWithoutAUser(t *testing.T) {
	ta := newInspectApp(t)
	rec := ta.post(t, "", "testdrive-accounts.csv", accountsFile(t), nil)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status %d, want 401; body %s", rec.Code, rec.Body.String())
	}
}

func TestInspectRoute_RefusesADisabledUser(t *testing.T) {
	ta := newInspectApp(t)
	rec := ta.post(t, ta.signedInUser(t, true), "testdrive-accounts.csv", accountsFile(t), nil)
	if rec.Code != http.StatusForbidden {
		t.Errorf("status %d, want 403; body %s", rec.Code, rec.Body.String())
	}
}

// A `kind` field that names no kind is a typo of the caller (the CLI sends
// the text the user typed): the route refuses it instead of reading the file
// as if no kind were set.
func TestInspectRoute_RefusesAnUnknownKind(t *testing.T) {
	ta := newInspectApp(t)
	rec := ta.post(t, ta.signedInUser(t, false), "testdrive-accounts.csv", accountsFile(t), map[string]string{"kind": "vendor"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400; body %s", rec.Code, rec.Body.String())
	}
	var refusal struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &refusal); err != nil || refusal.Message != "The kind \"vendor\" is not a QuickBooks export kind." {
		t.Errorf("refusal = %s", rec.Body.String())
	}
}

// A body over the route's BodyLimit (one file of the size limit plus 1 MB)
// reaches ParseMultipartForm as an *http.MaxBytesError: 413 with the size
// problem.
func TestInspectRoute_RefusesABodyOverTheLimit(t *testing.T) {
	ta := newInspectApp(t)
	data := bytes.Repeat([]byte("a"), api.MaxFileBytes+1<<20+1)
	rec := ta.post(t, ta.signedInUser(t, false), "big.csv", data, nil)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status %d, want 413; body %.300s", rec.Code, rec.Body.String())
	}
	var refusal struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &refusal); err != nil || refusal.Message != "The file is over 10 MB." {
		t.Errorf("refusal = %.300s, want the message %q", rec.Body.String(), "The file is over 10 MB.")
	}
}

func TestInspectRoute_RefusesARequestWithNoFile(t *testing.T) {
	ta := newInspectApp(t)
	rec := ta.post(t, ta.signedInUser(t, false), "", nil, map[string]string{"kind": "accounts"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400; body %s", rec.Code, rec.Body.String())
	}
	var refusal struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &refusal); err != nil || refusal.Message == "" {
		t.Errorf("a 400 with no message: %s", rec.Body.String())
	}
}
