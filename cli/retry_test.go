package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"tinycld.org/cli/client"
	"tinycld.org/cli/exitcode"
)

// The cases of books/cli/retry_test.go for the functions this package copies
// from books/cli/retry.go.

// quickResends takes the pauses out of the resends, for the length of a test.
func quickResends(t *testing.T) {
	t.Helper()
	orig := resendWaits
	resendWaits = make([]time.Duration, len(orig))
	t.Cleanup(func() { resendWaits = orig })
}

var (
	proxyAnswer = &client.APIError{Status: 503, Message: "Service Unavailable"}
	idRefusal   = &client.APIError{Status: 400, Message: "Failed to create record."}
)

// sendsOf answers each call with the next error of the list, then nil.
func sendsOf(errs ...error) (func() error, *int) {
	calls := 0
	return func() error {
		calls++
		if calls <= len(errs) {
			return errs[calls-1]
		}
		return nil
	}, &calls
}

func TestLostAnswer(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"a proxy answers 502", &client.APIError{Status: 502}, true},
		{"a proxy answers 503", &client.APIError{Status: 503}, true},
		{"a proxy answers 504", &client.APIError{Status: 504}, true},
		{"the server answers 500", &client.APIError{Status: 500}, false},
		{"the server refuses", &client.APIError{Status: 400}, false},
		{"the connection fails", &net.OpError{Op: "read", Err: errors.New("connection reset")}, true},
		{"the request times out", context.DeadlineExceeded, true},
		{"the caller cancels", context.Canceled, false},
	}
	for _, tc := range cases {
		if got := lostAnswer(fmt.Errorf("send: %w", tc.err)); got != tc.want {
			t.Errorf("%s: lostAnswer = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// While the answer is lost, the write is sent again after each pause.
func TestSendResentWaitsAndResends(t *testing.T) {
	orig := resendWaits
	resendWaits = []time.Duration{20 * time.Millisecond, 40 * time.Millisecond, time.Hour}
	t.Cleanup(func() { resendWaits = orig })
	send, calls := sendsOf(proxyAnswer, proxyAnswer)
	checked := false
	start := time.Now()
	err := sendResent(context.Background(), send, func() (bool, error) { checked = true; return false, nil })
	if err != nil {
		t.Fatalf("err = %v, want the third send to succeed", err)
	}
	if *calls != 3 {
		t.Errorf("sends = %d, want 3", *calls)
	}
	if elapsed := time.Since(start); elapsed < 60*time.Millisecond {
		t.Errorf("the resends came after %v, want the two pauses (60ms) first", elapsed)
	}
	if checked {
		t.Error("a write that was answered at last must not be checked")
	}
}

// No earlier send can explain the refusal of the first send.
func TestSendResentReturnsTheRefusalOfTheFirstSend(t *testing.T) {
	quickResends(t)
	send, calls := sendsOf(idRefusal)
	checked := false
	err := sendResent(context.Background(), send, func() (bool, error) { checked = true; return true, nil })
	if !errors.Is(err, idRefusal) || *calls != 1 || checked {
		t.Errorf("err = %v, sends = %d, checked = %v; want the refusal, one send and no check", err, *calls, checked)
	}
}

// A refused resend is the answer to an earlier send that was stored, when the
// server holds the write; else the refusal is the answer.
func TestSendResentCountsARefusedResendAsStoredWhenTheServerHoldsIt(t *testing.T) {
	quickResends(t)
	send, calls := sendsOf(proxyAnswer, idRefusal)
	if err := sendResent(context.Background(), send, func() (bool, error) { return true, nil }); err != nil || *calls != 2 {
		t.Errorf("stored: err = %v, sends = %d; want nil after 2 sends", err, *calls)
	}
	send, _ = sendsOf(proxyAnswer, idRefusal)
	if err := sendResent(context.Background(), send, func() (bool, error) { return false, nil }); !errors.Is(err, idRefusal) {
		t.Errorf("not stored: err = %v, want the refusal", err)
	}
}

// When the read that checks for an earlier send fails, the write may be
// stored or not.
func TestSendResentWhenTheCheckFailsIsUnanswered(t *testing.T) {
	quickResends(t)
	send, _ := sendsOf(proxyAnswer, idRefusal)
	err := sendResent(context.Background(), send, func() (bool, error) { return false, errors.New("read failed") })
	var lost *unansweredError
	if !errors.As(err, &lost) {
		t.Fatalf("err = %v, want an unanswered write", err)
	}
}

// No send is answered: the write is unanswered after the last pause, and
// explain gives it its words and exit 7.
func TestSendResentGivesUpAfterTheLastPause(t *testing.T) {
	quickResends(t)
	errs := make([]error, len(resendWaits)+5)
	for i := range errs {
		errs[i] = proxyAnswer
	}
	send, calls := sendsOf(errs...)
	err := sendResent(context.Background(), send, func() (bool, error) { return false, nil })
	if *calls != len(resendWaits)+1 {
		t.Errorf("sends = %d, want %d", *calls, len(resendWaits)+1)
	}
	var lost *unansweredError
	if !errors.As(err, &lost) {
		t.Fatalf("err = %v, want an unanswered write", err)
	}
	explained := explain(err, "Chart of accounts row 2", "Run the command again: rows that exist are skipped.")
	if got := exitcode.Of(explained); got != exitcode.Unavailable {
		t.Errorf("exit = %d, want %d", got, exitcode.Unavailable)
	}
	for _, want := range []string{"Chart of accounts row 2", "Run the command again: rows that exist are skipped."} {
		if !strings.Contains(explained.Error(), want) {
			t.Errorf("message %q has no %q", explained.Error(), want)
		}
	}
	plain := errors.New("other")
	if explain(plain, "x", "y") != plain {
		t.Error("explain must return an error that is not unanswered as it is")
	}
}

func TestRecordExists(t *testing.T) {
	c := clientFor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/collections/books_accounts/records/acctchecking001":
			answerJSON(w, http.StatusOK, `{"id":"acctchecking001"}`)
		case "/api/collections/books_accounts/records/acctbroken00001":
			answerJSON(w, http.StatusInternalServerError, `{"data":{},"message":"Something went wrong.","status":500}`)
		default:
			answerJSON(w, http.StatusNotFound, `{"data":{},"message":"The requested resource wasn't found.","status":404}`)
		}
	}))
	ctx := context.Background()
	if ok, err := recordExists(ctx, c, "books_accounts", "acctchecking001"); !ok || err != nil {
		t.Errorf("a stored record: %v, %v; want true", ok, err)
	}
	if ok, err := recordExists(ctx, c, "books_accounts", "acctmissing0001"); ok || err != nil {
		t.Errorf("a missing record: %v, %v; want false and no error", ok, err)
	}
	if _, err := recordExists(ctx, c, "books_accounts", "acctbroken00001"); err == nil {
		t.Error("a failed read must be an error")
	}
}
