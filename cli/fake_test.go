package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"tinycld.org/cli/client"
	"tinycld.org/packages/books-quickbooks-import/api"
)

// The fake server of the import commands: an httptest.Server that records each
// request and answers from a table. The paths are the routes of the server
// module (server/routes.go) and PocketBase's record and batch routes.
const (
	fakeInspectRoute = "/api/books-quickbooks-import/inspect"
	fakePlanRoute    = "/api/books-quickbooks-import/plan"
	fakeBatchRoute   = "/api/batch"
)

// fakeIncomeMemoPrefix is the memo of the income and expenses entry of a starting
// date, without the date (server/qbo plan_balances.go).
const fakeIncomeMemoPrefix = "QuickBooks import: income and expenses through "

type staticStore struct{ tok client.TokenSet }

func (s *staticStore) Load() (client.TokenSet, error) { return s.tok, nil }
func (s *staticStore) Save(t client.TokenSet) error   { s.tok = t; return nil }

// fakeFile is one file part of a multipart request.
type fakeFile struct {
	Name string
	Data string
}

// fakeRequest is one request the fake got.
type fakeRequest struct {
	Method string
	Path   string
	Query  url.Values
	// Fields are the plain parts of a multipart request.
	Fields map[string]string
	// Files are the file parts of a multipart request, by part name.
	Files map[string]fakeFile
	// Batch is the requests of a POST /api/batch.
	Batch []fakeBatchOp
}

func (r fakeRequest) line() string { return r.Method + " " + r.Path }

// fakeBatchOp is one write of a batch as the fake read it.
type fakeBatchOp struct {
	Method string         `json:"method"`
	URL    string         `json:"url"`
	Body   map[string]any `json:"body"`
}

// fakeBatchAnswer is how the fake answers one batch. The zero value stores the
// creates and answers 200. A batch that creates an id the fake holds is
// refused at that write, as PocketBase refuses it, whatever the answer says.
type fakeBatchAnswer struct {
	// status and body refuse the batch: nothing is stored.
	status int
	body   string
	// lost closes the connection with no answer; stored says whether the
	// fake stored the creates first.
	lost, stored bool
}

type fakeQBO struct {
	t  *testing.T
	mu sync.Mutex

	requests []fakeRequest
	// inspect is the answer of the inspect route for each file name.
	inspect map[string]string
	// plan is the answer of the plan route.
	plan string
	// rows are the records of each collection that a list read gets.
	rows map[string][]map[string]any
	// batches are the answers of the batches, in order; a batch past the end
	// gets the zero answer.
	batches []fakeBatchAnswer
	// stored holds "<collection>/<id>" of every record a batch created.
	stored map[string]bool
}

func newFakeQBO(t *testing.T) *fakeQBO {
	return &fakeQBO{t: t, inspect: map[string]string{}, rows: map[string][]map[string]any{}, stored: map[string]bool{}}
}

func (f *fakeQBO) serve() *client.Client {
	return clientFor(f.t, http.HandlerFunc(f.handle))
}

// clientFor serves handler on a test server and returns a signed-in client of
// it.
func clientFor(t *testing.T, handler http.Handler) *client.Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	store := &staticStore{tok: client.TokenSet{AccessToken: "test-token", RefreshToken: "r", ExpiresAt: time.Now().Add(time.Hour)}}
	return client.New(srv.URL, store, srv.Client())
}

func (f *fakeQBO) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	req := fakeRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query()}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		req.Fields, req.Files = f.readMultipart(r)
	}
	if r.Method == http.MethodPost && r.URL.Path == fakeBatchRoute {
		var body struct {
			Requests []fakeBatchOp `json:"requests"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			f.t.Errorf("POST %s: the body is not a batch: %v", fakeBatchRoute, err)
		}
		req.Batch = body.Requests
	}
	f.requests = append(f.requests, req)
	switch {
	case r.Method == http.MethodPost && r.URL.Path == fakeInspectRoute:
		file, ok := req.Files["file"]
		answer, known := f.inspect[file.Name]
		if !ok || !known {
			f.t.Errorf("POST %s: no answer for the file part %+v", fakeInspectRoute, req.Files)
			answerJSON(w, http.StatusBadRequest, `{"data":{},"message":"Choose a file to inspect.","status":400}`)
			return
		}
		answerJSON(w, http.StatusOK, answer)
	case r.Method == http.MethodPost && r.URL.Path == fakePlanRoute:
		answerJSON(w, http.StatusOK, f.plan)
	case r.Method == http.MethodPost && r.URL.Path == fakeBatchRoute:
		f.batch(w, len(f.batchRequests())-1, req.Batch)
	case r.Method == http.MethodGet && collectionPath(r.URL.Path) != "" && recordID(r.URL.Path) == "":
		items := f.list(collectionPath(r.URL.Path), r.URL.Query().Get("filter"))
		data, _ := json.Marshal(map[string]any{"page": 1, "perPage": 200, "totalItems": -1, "totalPages": -1, "items": items})
		answerJSON(w, http.StatusOK, string(data))
	case r.Method == http.MethodGet && collectionPath(r.URL.Path) != "":
		collection, id := collectionPath(r.URL.Path), recordID(r.URL.Path)
		if !f.stored[collection+"/"+id] {
			answerJSON(w, http.StatusNotFound, `{"data":{},"message":"The requested resource wasn't found.","status":404}`)
			return
		}
		answerJSON(w, http.StatusOK, fmt.Sprintf(`{"id":%q,"collectionName":%q}`, id, collection))
	default:
		answerJSON(w, http.StatusNotFound, `{"data":{},"message":"The requested resource wasn't found.","status":404}`)
	}
}

func (f *fakeQBO) readMultipart(r *http.Request) (map[string]string, map[string]fakeFile) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		f.t.Errorf("%s %s: the body is not multipart: %v", r.Method, r.URL.Path, err)
		return nil, nil
	}
	fields := map[string]string{}
	for name, values := range r.MultipartForm.Value {
		fields[name] = values[0]
	}
	files := map[string]fakeFile{}
	for name, headers := range r.MultipartForm.File {
		src, err := headers[0].Open()
		if err != nil {
			f.t.Errorf("part %s: %v", name, err)
			continue
		}
		data, _ := io.ReadAll(src)
		src.Close()
		files[name] = fakeFile{Name: headers[0].Filename, Data: string(data)}
	}
	return fields, files
}

// collectionPath is the collection of a record path, or "".
func collectionPath(path string) string {
	rest, ok := strings.CutPrefix(path, "/api/collections/")
	if !ok {
		return ""
	}
	collection, tail, _ := strings.Cut(rest, "/")
	if tail != "records" && !strings.HasPrefix(tail, "records/") {
		return ""
	}
	return collection
}

// recordID is the id of a one-record path, or "" for a list path.
func recordID(path string) string {
	_, id, _ := strings.Cut(strings.TrimPrefix(path, "/api/collections/"), "/records/")
	if !strings.Contains(path, "/records/") {
		return ""
	}
	return id
}

// list answers a list read. The journal lines are answered whole, and a read
// of the reversals gets the rows that reverse an entry. A read whose filter
// holds the history marker
// gets the rows that are not void and whose memo holds the marker, and for
// the journal entries only the manual ones. The journal entries are read by
// two more filters (the opening balance entry, and the income and expenses
// entries by their memo), so the fake answers each with its own rows; every
// other list is answered whole.
func (f *fakeQBO) list(collection, filter string) []map[string]any {
	out := []map[string]any{}
	for _, row := range f.rows[collection] {
		memo, _ := row["memo"].(string)
		keep := true
		switch {
		case collection == "books_journal_lines":
		case strings.Contains(filter, "reverses"):
			reverses, _ := row["reverses"].(string)
			keep = reverses != ""
		case strings.Contains(filter, api.MemoHistoryMarker):
			keep = strings.Contains(memo, api.MemoHistoryMarker) && row["status"] != "void" &&
				(collection != "books_journal_entries" || row["origin"] == "manual")
		case collection != "books_journal_entries":
		case strings.Contains(filter, "opening_balance"):
			keep = row["origin"] == "opening_balance"
		case strings.Contains(filter, "memo"):
			keep = strings.HasPrefix(memo, fakeIncomeMemoPrefix)
		default:
			keep = false
		}
		if keep {
			out = append(out, row)
		}
	}
	return out
}

// batch answers the n-th batch (0-based).
func (f *fakeQBO) batch(w http.ResponseWriter, n int, ops []fakeBatchOp) {
	answer := fakeBatchAnswer{}
	if n < len(f.batches) {
		answer = f.batches[n]
	}
	for i, op := range ops {
		if op.Method != http.MethodPost {
			continue
		}
		id, _ := op.Body["id"].(string)
		if f.stored[collectionPath(op.URL)+"/"+id] {
			answerJSON(w, http.StatusBadRequest, fmt.Sprintf(`{"data":{"requests":{"%d":{"code":"batch_request_failed","message":"Batch request failed.","response":{"data":{"id":{"code":"validation_pk_invalid","message":"The record id already exists."}},"message":"Failed to create record.","status":400}}}},"message":"Batch transaction failed.","status":400}`, i))
			return
		}
	}
	if answer.status != 0 {
		answerJSON(w, answer.status, answer.body)
		return
	}
	if !answer.lost || answer.stored {
		for _, op := range ops {
			if id, _ := op.Body["id"].(string); op.Method == http.MethodPost && id != "" {
				f.stored[collectionPath(op.URL)+"/"+id] = true
			}
		}
	}
	if answer.lost {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			f.t.Fatalf("the fake cannot close the connection: %v", err)
		}
		conn.Close()
		return
	}
	answerJSON(w, http.StatusOK, `[]`)
}

func answerJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	io.WriteString(w, body)
}

// batchRequests are the POST /api/batch requests, in order.
func (f *fakeQBO) batchRequests() []fakeRequest {
	out := []fakeRequest{}
	for _, r := range f.requests {
		if r.Method == http.MethodPost && r.Path == fakeBatchRoute {
			out = append(out, r)
		}
	}
	return out
}

// lines are the request lines ("POST /api/batch"), in order.
func (f *fakeQBO) lines() []string {
	out := make([]string, len(f.requests))
	for i, r := range f.requests {
		out[i] = r.line()
	}
	return out
}

// writeTestFile writes a file in a folder of the test and answers its path.
func writeTestFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// fakeFieldDef is a field of a kind, as the inspect route answers it.
type fakeFieldDef struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
	IsDate   bool   `json:"is_date"`
}

// The fields of two kinds, as server/qbo/kinds.go declares them.
var (
	accountFields = []fakeFieldDef{
		{ID: "name", Label: "Name", Required: true},
		{ID: "type", Label: "Type", Required: true},
		{ID: "detail_type", Label: "Detail type"},
		{ID: "number", Label: "Number"},
		{ID: "description", Label: "Description"},
	}
	balanceFields = []fakeFieldDef{
		{ID: "account", Label: "Account", Required: true},
		{ID: "debit", Label: "Debit", Required: true},
		{ID: "credit", Label: "Credit", Required: true},
	}
)

// inspectAnswer is the JSON of an inspect answer of a recognised file.
func inspectAnswer(name, kind string, fields []fakeFieldDef, headings []string, mapping map[string]int, rows int, asOf string) string {
	data, _ := json.Marshal(map[string]any{
		"name": name, "kind": kind, "source": "quickbooks-online", "lists": []any{}, "first_date": "", "last_date": "",
		"fields": fields, "headings": headings, "mapping": mapping,
		"date_format": "M/D/YYYY", "row_count": rows, "as_of": asOf, "problem": "", "refused": false,
	})
	return string(data)
}

// The inspect answers of the two files most tests use.
var (
	accountHeadings = []string{"Full name", "Type", "Detail type", "Account #", "Description"}
	accountMapping  = map[string]int{"name": 0, "type": 1, "detail_type": 2, "number": 3, "description": 4}
	balanceHeadings = []string{"Account", "Debit", "Credit"}
	balanceMapping  = map[string]int{"account": 0, "debit": 1, "credit": 2}
)

func (f *fakeQBO) knowsAccounts(name string) {
	f.inspect[name] = inspectAnswer(name, "accounts", accountFields, accountHeadings, accountMapping, 3, "")
}

func (f *fakeQBO) knowsBalances(name string) {
	f.inspect[name] = inspectAnswer(name, "balances", balanceFields, balanceHeadings, balanceMapping, 2, "2026-06-30")
}

// planAnswer is the JSON of a plan answer.
func planAnswer(t *testing.T, plan map[string]any) string {
	t.Helper()
	data, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// inputDoc is the JSON of an --input document.
func inputDoc(t *testing.T, doc map[string]any) string {
	t.Helper()
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// emptyPlan is a plan with nothing to import.
func emptyPlan(t *testing.T) string {
	return planAnswer(t, map[string]any{
		"kinds": []any{}, "notes": []string{}, "has_income_expenses": false,
		"ready_total": 0, "run_totals": []any{}, "writes": []any{},
	})
}

// planRequestOf decodes the `request` part of the one plan request.
func (f *fakeQBO) planRequestOf(t *testing.T) (map[string]any, fakeRequest) {
	t.Helper()
	var found []fakeRequest
	for _, r := range f.requests {
		if r.Method == http.MethodPost && r.Path == fakePlanRoute {
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		t.Fatalf("plan requests = %d, want 1; requests: %v", len(found), f.lines())
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(found[0].Fields["request"]), &doc); err != nil {
		t.Fatalf("the request part is not JSON: %v\n%s", err, found[0].Fields["request"])
	}
	return doc, found[0]
}
