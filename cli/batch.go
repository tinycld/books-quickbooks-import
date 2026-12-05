package cli

// Copied from books/cli/batch.go (batchPath, maxBatchWrites, batchOp,
// recordsURL, createOp, updateOp, sendBatch, batchFailure), not imported:
// packages never import each other. Keep the code of the two copies the same;
// the comments speak of this package. books/cli has deleteOp and newRecordID
// too: the plan route chooses every id and deletes nothing, so they are not
// copied.

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strconv"

	"tinycld.org/cli/client"
)

// batchPath is PocketBase's batch route: several record writes in one request
// and one database transaction. A write group of the plan is written this way,
// as the app writes it, so a refused write leaves nothing of its group behind.
const batchPath = "/api/batch"

// maxBatchWrites is the most writes the Books server takes in one batch (its
// batch setting). The plan route makes the groups; this CLI cuts none.
const maxBatchWrites = 1100

// batchOp is one record write of a batch.
type batchOp struct {
	Method string         `json:"method"`
	URL    string         `json:"url"`
	Body   map[string]any `json:"body,omitempty"`
	// Label names the write in a refusal ("Customers row 3 (Beta Co)"). It is
	// not sent.
	Label string `json:"-"`
}

func recordsURL(collection string) string {
	return "/api/collections/" + url.PathEscape(collection) + "/records"
}

func createOp(collection, label string, body map[string]any) batchOp {
	return batchOp{Method: "POST", URL: recordsURL(collection), Body: body, Label: label}
}

func updateOp(collection, id, label string, body map[string]any) batchOp {
	return batchOp{Method: "PATCH", URL: recordsURL(collection) + "/" + url.PathEscape(id), Body: body, Label: label}
}

// sendBatch sends the writes as one transaction: all of them are stored, or
// none. The answers are not read.
func sendBatch(ctx context.Context, c *client.Client, ops []batchOp) error {
	// The plan route keeps each group under the limit; a group over it is
	// refused before anything is sent, never cut.
	if len(ops) > maxBatchWrites {
		return usagef("this group is %d writes, and Books takes %d in one step", len(ops), maxBatchWrites)
	}
	err := c.PostJSON(ctx, batchPath, map[string]any{"requests": ops}, nil)
	return batchFailure(ops, err)
}

// batchFailure turns the refusal of a batch into the refusal of the write that
// failed. PocketBase answers a failed batch with 400 "Batch transaction
// failed." and puts the real answer under data.requests.<index>.response; the
// status, the message and the fields a caller acts on are in there. An error of
// any other shape (403 from the scope check, a proxy's page) is returned as it
// is.
func batchFailure(ops []batchOp, err error) error {
	var api *client.APIError
	if err == nil || !errors.As(err, &api) {
		return err
	}
	var outer struct {
		Data struct {
			Requests map[string]struct {
				Response json.RawMessage `json:"response"`
			} `json:"requests"`
		} `json:"data"`
	}
	if json.Unmarshal(api.Body, &outer) != nil || len(outer.Data.Requests) == 0 {
		return err
	}
	indexes := make([]int, 0, len(outer.Data.Requests))
	for key := range outer.Data.Requests {
		index, convErr := strconv.Atoi(key)
		if convErr != nil {
			return err
		}
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	first := indexes[0]
	response := outer.Data.Requests[strconv.Itoa(first)].Response
	var inner struct {
		Status  int    `json:"status"`
		Message string `json:"message"`
	}
	if json.Unmarshal(response, &inner) != nil || inner.Status == 0 {
		return err
	}
	message := inner.Message
	if first < len(ops) && ops[first].Label != "" {
		message = ops[first].Label + ": " + message
	}
	return &client.APIError{Status: inner.Status, Message: message, Body: response}
}
