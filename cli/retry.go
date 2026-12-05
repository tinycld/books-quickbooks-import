package cli

// Copied from books/cli/retry.go (resendWaits, lostAnswer, sendResent,
// unansweredError, explain, recordExists), not imported: packages never
// import each other. Keep the two copies the same.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"time"

	"tinycld.org/cli/client"
	"tinycld.org/cli/exitcode"
)

// resendWaits are the pauses before each resend of a write whose answer was
// lost: three resends, about seven seconds in all. It is a variable so a test
// can take the pauses out.
var resendWaits = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}

// lostAnswer reports whether err says that the answer to a write did not come
// back: the connection failed or timed out, or a proxy answered 502, 503 or
// 504 for a server it could not reach. Such a write may be stored or not. A 500
// and every 4xx are the server's own answer, and the caller's cancel is not a
// failure of the server.
func lostAnswer(err error) bool {
	var api *client.APIError
	if errors.As(err, &api) {
		return slices.Contains([]int{502, 503, 504}, api.Status)
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	var netErr net.Error
	return errors.As(err, &netErr) || errors.Is(err, context.DeadlineExceeded)
}

// sendResent sends one write, and sends the same write again after each pause
// while its answer is lost. The write names the id of each record it creates,
// so the server cannot store it twice: it refuses a create of an id it holds.
// So a resend that is refused may be the answer to a write an earlier send
// stored; stored reads what the server holds and says whether that is so, and
// then the write is done. The refusal of the first send is returned as it is:
// no earlier send can explain it.
func sendResent(ctx context.Context, send func() error, stored func() (bool, error)) error {
	err := send()
	for sent := 1; err != nil; sent++ {
		if !lostAnswer(err) {
			if sent == 1 {
				return err
			}
			done, checkErr := stored()
			if checkErr != nil {
				return &unansweredError{sends: sent, err: fmt.Errorf("a resend was refused (%v), and the read that checks for an earlier send failed: %w", err, checkErr)}
			}
			if done {
				return nil
			}
			return err
		}
		if sent > len(resendWaits) || ctx.Err() != nil {
			return &unansweredError{sends: sent, err: err}
		}
		select {
		case <-ctx.Done():
			return &unansweredError{sends: sent, err: err}
		case <-time.After(resendWaits[sent-1]):
		}
		err = send()
	}
	return nil
}

// unansweredError is a write whose answer never came back, so it may be stored
// or not. Its text names the write and the next step (explain sets both); with
// --json it is the message, not the proxy's page.
type unansweredError struct {
	sends      int
	err        error
	what, next string
}

func (e *unansweredError) Error() string {
	return fmt.Sprintf("the answer to %s was lost (%d sends; the last: %v): it may be stored or not. %s", e.what, e.sends, e.err, e.next)
}

func (e *unansweredError) Unwrap() error { return e.err }

// explain gives a lost write its words, and exit 7: the same call can succeed
// later. Any other error is returned as it is.
func explain(err error, what, next string) error {
	var lost *unansweredError
	if !errors.As(err, &lost) {
		return err
	}
	lost.what, lost.next = what, next
	return exitcode.New(exitcode.Unavailable, lost)
}

// recordExists reports whether the server holds the record.
func recordExists(ctx context.Context, c *client.Client, collection, id string) (bool, error) {
	_, err := client.GetRecord[map[string]any](ctx, c, collection, id)
	if err == nil {
		return true, nil
	}
	if exitcode.Of(exitcode.Classify(err)) == exitcode.NotFound {
		return false, nil
	}
	return false, err
}
