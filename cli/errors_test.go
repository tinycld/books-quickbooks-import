package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"tinycld.org/cli/client"
	"tinycld.org/cli/exitcode"
	"tinycld.org/cli/output"
)

// failWith runs a probe command that returns err, and gives back stdout and
// the error the shell would get.
func failWith(t *testing.T, err error, flags ...string) (string, error) {
	t.Helper()
	root := probeRoot(probeDef, func(*cobra.Command, []string, output.Options, bool) error { return err })
	out, _, runErr := runRoot(t, root, "", append([]string{groupName, "probe", "abc"}, flags...)...)
	return out, runErr
}

func refusal() error {
	return &client.APIError{
		Status:  400,
		Message: "Failed to create record.",
		Body:    []byte(`{"data":{"name":{"code":"validation_required","message":"Cannot be blank."}}}`),
	}
}

func TestExitCodeFollowsTheHTTPStatus(t *testing.T) {
	cases := []struct{ status, want int }{
		{400, exitcode.Refused},
		{401, exitcode.Auth},
		{403, exitcode.Forbidden},
		{404, exitcode.NotFound},
		{503, exitcode.Unavailable},
	}
	for _, c := range cases {
		_, err := failWith(t, &client.APIError{Status: c.status, Message: "no"})
		if got := exitcode.Of(err); got != c.want {
			t.Errorf("HTTP %d: exit = %d, want %d", c.status, got, c.want)
		}
	}
}

func TestARefusalNamesItsFieldsInTheText(t *testing.T) {
	_, err := failWith(t, fmt.Errorf("customer Acme: %w", refusal()))
	if err == nil || !strings.Contains(err.Error(), "name: Cannot be blank.") {
		t.Fatalf("the text must name the refused field: %v", err)
	}
}

// The fields come out in name order, whatever order the server sent them in.
func TestARefusalListsItsFieldsInNameOrder(t *testing.T) {
	body := []byte(`{"data":{"name":{"code":"validation_required","message":"Cannot be blank."},"email":{"code":"validation_email","message":"Must be a valid email."}}}`)
	_, err := failWith(t, &client.APIError{Status: 400, Message: "Failed to create record.", Body: body})
	want := "(email: Must be a valid email.; name: Cannot be blank.)"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("the text must list the fields in name order, want %q: %v", want, err)
	}
}

func TestJSONErrorDocument(t *testing.T) {
	out, err := failWith(t, refusal(), "--json")
	if got := exitcode.Of(err); got != exitcode.Refused {
		t.Fatalf("exit = %d, want 6", got)
	}
	var doc errorDoc
	if jsonErr := json.Unmarshal([]byte(out), &doc); jsonErr != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", jsonErr, out)
	}
	want := errorBody{
		Code: "refused", Exit: 6, Message: "Failed to create record.", Status: 400,
		Fields: map[string]fieldError{"name": {Code: "validation_required", Message: "Cannot be blank."}},
	}
	if doc.Error.Code != want.Code || doc.Error.Exit != want.Exit || doc.Error.Message != want.Message ||
		doc.Error.Status != want.Status || doc.Error.Fields["name"] != want.Fields["name"] {
		t.Errorf("error document = %+v, want %+v", doc.Error, want)
	}
}

// A proxy answers with an HTML page: no fields, and the document still parses.
func TestANonJSONErrorBody(t *testing.T) {
	out, err := failWith(t, &client.APIError{Status: 502, Body: []byte("<html>Bad Gateway</html>")}, "--json")
	if got := exitcode.Of(err); got != exitcode.Unavailable {
		t.Fatalf("exit = %d, want 7", got)
	}
	var doc errorDoc
	if jsonErr := json.Unmarshal([]byte(out), &doc); jsonErr != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", jsonErr, out)
	}
	if doc.Error.Fields != nil || doc.Error.Status != 502 || doc.Error.Message == "" {
		t.Errorf("error document = %+v, want status 502, a message and no fields", doc.Error)
	}
}

func TestAuthExpiredIsExit3(t *testing.T) {
	out, err := failWith(t, client.ErrAuthExpired, "--json")
	if got := exitcode.Of(err); got != exitcode.Auth {
		t.Fatalf("exit = %d, want 3", got)
	}
	if !strings.Contains(out, `"code": "auth"`) {
		t.Errorf("the error document must carry code auth:\n%s", out)
	}
}

// Without --json a failure prints nothing on stdout: the shell prints the
// text on stderr.
func TestAFailureWithoutJSONPrintsNothingOnStdout(t *testing.T) {
	out, err := failWith(t, errors.New("boom"))
	if err == nil || out != "" {
		t.Errorf("stdout = %q, err = %v; want an error and an empty stdout", out, err)
	}
}

// A write that was stored, or whose answer was lost, keeps the CLI's own
// words with --json: they name the row and the next step, which the server's
// message does not (the stored-write and lost-answer branch of
// books/cli/errors.go bodyOf).
func TestBodyOfAStoredWriteKeepsTheCLIMessage(t *testing.T) {
	err := &storedError{fmt.Errorf("Chart of accounts row 2 (Checking) was imported, and then it could not be read: %w",
		&client.APIError{Status: 404, Message: "The requested resource wasn't found."})}
	body := bodyOf(err)
	if body.Message != err.Error() {
		t.Errorf("message = %q, want the CLI's %q", body.Message, err.Error())
	}
	if body.Status != 404 {
		t.Errorf("status = %d, want 404", body.Status)
	}
}

func TestBodyOfAnUnansweredWriteKeepsTheCLIMessage(t *testing.T) {
	lost := explain(&unansweredError{sends: 4, err: &client.APIError{Status: 503, Message: "Service Unavailable"}},
		"Chart of accounts row 2", "Run the command again: rows that exist are skipped.")
	body := bodyOf(lost)
	if body.Message != lost.Error() || !strings.Contains(body.Message, "Chart of accounts row 2") {
		t.Errorf("message = %q, want the CLI's %q", body.Message, lost.Error())
	}
	if body.Exit != exitcode.Unavailable || body.Status != 503 {
		t.Errorf("exit %d, status %d; want %d, 503", body.Exit, body.Status, exitcode.Unavailable)
	}
}

// Any other refusal still carries the server's own message.
func TestBodyOfARefusalHasTheServerMessage(t *testing.T) {
	body := bodyOf(fmt.Errorf("customer Acme: %w", refusal()))
	if body.Message != "Failed to create record." {
		t.Errorf("message = %q, want the server's", body.Message)
	}
}

func TestReportPassesSuccessThrough(t *testing.T) {
	if out, err := failWith(t, nil, "--json"); err != nil || out != "" {
		t.Errorf("stdout = %q, err = %v; want neither", out, err)
	}
}
