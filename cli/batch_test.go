package cli

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"tinycld.org/cli/client"
	"tinycld.org/cli/exitcode"
)

// The cases of books/cli/batch_test.go for the functions this package copies
// from books/cli/batch.go.

// The bodies of a failed batch, from the real server (books/cli/batch_test.go):
// a guard refusal of the fourth write, and a schema refusal of the second.
const (
	batchGuardRefusal  = `{"data":{"requests":{"3":{"code":"batch_request_failed","message":"Batch request failed.","response":{"data":{},"message":"Debits (5.00) do not equal credits (4.00). The entry is out of balance by 1.00.","status":400}}}},"message":"Batch transaction failed.","status":400}`
	batchSchemaRefusal = `{"data":{"requests":{"1":{"code":"batch_request_failed","message":"Batch request failed.","response":{"data":{"account":{"code":"validation_missing_rel_records","message":"Failed to find all relation records with the provided ids."}},"message":"Failed to create record.","status":400}}}},"message":"Batch transaction failed.","status":400}`
)

func fourOps() []batchOp {
	return []batchOp{
		{Method: "POST", URL: "/api/collections/books_journal_entries/records", Label: "journal entry"},
		{Method: "POST", URL: "/api/collections/books_journal_lines/records", Label: "lines[0]"},
		{Method: "POST", URL: "/api/collections/books_journal_lines/records", Label: "lines[1]"},
		{Method: "PATCH", URL: "/api/collections/books_journal_entries/records/entry0000000001", Label: "post"},
	}
}

// batchFailure reads the index of the write that failed and answers that
// write's refusal.
func TestBatchFailureIsTheRefusalOfTheWrite(t *testing.T) {
	cases := []struct {
		name, body, message string
		field               string
	}{
		{"a guard refusal of the fourth write", batchGuardRefusal, "post: Debits (5.00) do not equal credits (4.00). The entry is out of balance by 1.00.", ""},
		{"a schema refusal of the second write", batchSchemaRefusal, "lines[0]: Failed to create record.", "account"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := batchFailure(fourOps(), &client.APIError{Status: 400, Message: "Batch transaction failed.", Body: []byte(tc.body)})
			var api *client.APIError
			if !errors.As(err, &api) {
				t.Fatalf("err = %v, want an APIError", err)
			}
			if api.Status != 400 || api.Message != tc.message {
				t.Errorf("status %d, message %q; want 400, %q", api.Status, api.Message, tc.message)
			}
			if got := exitcode.Of(exitcode.Classify(err)); got != exitcode.Refused {
				t.Errorf("exit = %d, want %d", got, exitcode.Refused)
			}
			fields := refusedFields(api.Body)
			if (tc.field == "") != (len(fields) == 0) || (tc.field != "" && fields[tc.field].Code == "") {
				t.Errorf("fields = %v, want the field %q", fields, tc.field)
			}
		})
	}
}

func TestBatchFailureKeepsAnErrorOfAnotherShape(t *testing.T) {
	scope := &client.APIError{Status: 403, Message: "Operation 1 of the batch requires the books:write scope",
		Body: []byte(`{"data":{},"message":"Operation 1 of the batch requires the books:write scope","status":403}`)}
	page := &client.APIError{Status: 502, Body: []byte("<html>Bad Gateway</html>")}
	odd := &client.APIError{Status: 400, Message: "Batch transaction failed.",
		Body: []byte(`{"data":{"requests":{"x":{"response":{"status":400}}}},"message":"Batch transaction failed.","status":400}`)}
	plain := errors.New("dial tcp: connection refused")
	for _, err := range []error{scope, page, odd, plain} {
		if got := batchFailure(fourOps(), err); got != err {
			t.Errorf("batchFailure(%v) = %v, want the same error", err, got)
		}
	}
	if got := batchFailure(fourOps(), nil); got != nil {
		t.Errorf("batchFailure(nil) = %v", got)
	}
}

// The server makes the groups of a plan; sendBatch cuts nothing. A group over
// the limit of one batch is refused before anything is sent.
func TestSendBatchRefusesAGroupOverTheLimit(t *testing.T) {
	f := newFakeQBO(t)
	ops := make([]batchOp, maxBatchWrites+1)
	for i := range ops {
		ops[i] = batchOp{Method: "POST", URL: "/api/collections/books_accounts/records"}
	}
	err := sendBatch(context.Background(), f.serve(), ops)
	if got := exitcode.Of(err); got != exitcode.Usage {
		t.Errorf("exit = %d, want %d; err: %v", got, exitcode.Usage, err)
	}
	if len(f.requests) != 0 {
		t.Errorf("requests = %v, want none", f.lines())
	}
}

// One group is one request, with every write in it, and the labels are not
// sent.
func TestSendBatchSendsTheGroupAsOneRequest(t *testing.T) {
	f := newFakeQBO(t)
	ops := []batchOp{
		{Method: "POST", URL: "/api/collections/books_accounts/records", Body: map[string]any{"id": "acctchecking001", "name": "Checking"}, Label: "Chart of accounts row 2"},
		{Method: "PATCH", URL: "/api/collections/books_journal_entries/records/entryopen000001", Body: map[string]any{"status": "posted"}, Label: "Opening balances row 2"},
	}
	if err := sendBatch(context.Background(), f.serve(), ops); err != nil {
		t.Fatal(err)
	}
	batches := f.batchRequests()
	if len(f.requests) != 1 || len(batches) != 1 {
		t.Fatalf("requests = %v, want one POST %s", f.lines(), fakeBatchRoute)
	}
	want := []fakeBatchOp{
		{Method: "POST", URL: "/api/collections/books_accounts/records", Body: map[string]any{"id": "acctchecking001", "name": "Checking"}},
		{Method: "PATCH", URL: "/api/collections/books_journal_entries/records/entryopen000001", Body: map[string]any{"status": "posted"}},
	}
	if !reflect.DeepEqual(batches[0].Batch, want) {
		t.Errorf("sent %+v\nwant %+v", batches[0].Batch, want)
	}
}

func TestSendBatchUnwrapsARefusal(t *testing.T) {
	c := clientFor(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		answerJSON(w, http.StatusBadRequest, batchSchemaRefusal)
	}))
	err := sendBatch(context.Background(), c, fourOps())
	if err == nil || !strings.Contains(err.Error(), "lines[0]: Failed to create record.") {
		t.Errorf("err = %v", err)
	}
}
