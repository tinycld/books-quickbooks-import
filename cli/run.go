package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"tinycld.org/cli/client"
	"tinycld.org/cli/exitcode"
	"tinycld.org/cli/output"
	"tinycld.org/packages/books-quickbooks-import/api"
)

// runAgain is the last sentence of every stopped run: the plan route skips a
// row whose record exists, so the same command goes on where it stopped.
const runAgain = "Run the command again: rows that exist are skipped."

const nothingToImport = "Nothing to import: every row exists already or has an error."

// runKind is the imported and skipped rows of one kind.
type runKind struct {
	Kind     string `json:"kind"`
	Imported int    `json:"imported"`
	Skipped  int    `json:"skipped"`
}

// createdRecord is one record the run created.
type createdRecord struct {
	Kind       string `json:"kind"`
	Collection string `json:"collection"`
	ID         string `json:"id"`
	Name       string `json:"name"`
}

// runResult is what `cutover run --json` prints.
type runResult struct {
	Kinds   []runKind       `json:"kinds"`
	Created []createdRecord `json:"created"`
}

var cutoverRunSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"kinds": map[string]any{
			"type":        "array",
			"description": "for each kind, the rows imported and the rows the plan skipped",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kind":     map[string]any{"type": "string"},
					"imported": map[string]any{"type": "integer"},
					"skipped":  map[string]any{"type": "integer"},
				},
				"required": []string{"kind", "imported", "skipped"},
			},
		},
		"created": map[string]any{
			"type":        "array",
			"description": "every record the run created, in the order it was written",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kind":       map[string]any{"type": "string"},
					"collection": map[string]any{"type": "string"},
					"id":         map[string]any{"type": "string", "description": "the id the Books commands take"},
					"name":       map[string]any{"type": "string"},
				},
				"required": []string{"kind", "collection", "id", "name"},
			},
		},
	},
	"required": []string{"kinds", "created"},
}

func newCutoverRunCmd(c *client.Client) *cobra.Command {
	var input string
	cmd := newCommand(commandDef{
		Name:  "run",
		Short: "Import the files (a cutover or a full history): write the plan to Books",
		Long: "Make the plan of `cutover plan` and write it to Books in the order of the app:\n" +
			"each group of writes is one transaction. Prints, for each kind, the rows\n" +
			"imported and skipped, and the id of each record created. It writes to Books,\n" +
			"so it needs --yes. A stopped run exits with the code of the refusal; run the\n" +
			"same command again, and the rows that exist are skipped. With `history: true`\n" +
			"in the document, the run is a full history.",
		Input:  cutoverInputSchema,
		Output: cutoverRunSchema,
	}, func(cmd *cobra.Command, _ []string, o output.Options, yes bool) error {
		if !yes {
			return usagef("cutover run writes to Books: pass --yes to run it.")
		}
		in, err := readCutoverInput(cmd, input)
		if err != nil {
			return err
		}
		plan, err := buildPlan(cmd.Context(), c, in)
		if err != nil {
			return err
		}
		confirmed, err := cmd.Flags().GetBool(confirmGapsFlag)
		if err != nil {
			return err
		}
		if !confirmed {
			if err := journalGapsError(plan.JournalGaps); err != nil {
				return err
			}
		}
		nothing := plan.ReadyTotal == 0
		if nothing && o.Format != output.Table {
			o.Info(cmd.ErrOrStderr(), nothingToImport)
		}
		result, err := runPlan(cmd.Context(), c, plan)
		if err != nil {
			return err
		}
		return writeRunResult(cmd.OutOrStdout(), o, result, nothing)
	})
	bindInput(cmd, &input)
	bindConfirmGaps(cmd)
	return cmd
}

// rowError is a write of the run that the server refused. Its text names the
// row and the records stored before it, which the server's message does not,
// so bodyOf keeps it for --json too.
type rowError struct {
	message string
	err     error
}

func (e *rowError) Error() string { return e.message }

func (e *rowError) Unwrap() error { return e.err }

// writeLabel names a write in a message: "<Kind name> row <n> (<name>)".
func writeLabel(w api.RecordWrite) string {
	return fmt.Sprintf("%s row %d (%s)", kindName(w.Kind), w.Row, w.Name)
}

// opOf is the batch request of one write of the plan: its body as it is,
// with the id for a create.
func opOf(w api.RecordWrite) (batchOp, error) {
	body := map[string]any{}
	dec := json.NewDecoder(bytes.NewReader([]byte(w.Body)))
	dec.UseNumber()
	if err := dec.Decode(&body); err != nil || body == nil {
		return batchOp{}, fmt.Errorf("%s: the plan holds a record that is not a JSON object", writeLabel(w))
	}
	switch w.Op {
	case api.OpCreate:
		body["id"] = w.ID
		return createOp(w.Collection, writeLabel(w), body), nil
	case api.OpUpdate:
		return updateOp(w.Collection, w.ID, writeLabel(w), body), nil
	}
	return batchOp{}, fmt.Errorf("%s: the plan holds a write of an unknown kind: %s", writeLabel(w), w.Op)
}

// groupStored reports whether the server holds every write of the group: each
// record it creates, and for an update the status it sets.
func groupStored(ctx context.Context, c *client.Client, group api.WriteGroup, ops []batchOp) (bool, error) {
	for i, w := range group.Writes {
		if w.Op == api.OpCreate {
			exists, err := recordExists(ctx, c, w.Collection, w.ID)
			if err != nil || !exists {
				return false, err
			}
			continue
		}
		record, err := client.GetRecord[map[string]any](ctx, c, w.Collection, w.ID)
		if err != nil {
			if exitcode.Of(exitcode.Classify(err)) == exitcode.NotFound {
				return false, nil
			}
			return false, err
		}
		if status, sets := ops[i].Body["status"]; sets && fmt.Sprint(record["status"]) != fmt.Sprint(status) {
			return false, nil
		}
	}
	return true, nil
}

// runPlan writes the groups of the plan in order, each as one batch, as the
// app writes them (lib/apply-writes.ts). A batch whose answer is lost is sent
// again with the same ids; a refused resend counts as stored when the server
// holds the group. The first group that fails stops the run.
func runPlan(ctx context.Context, c *client.Client, plan api.PlanResponse) (runResult, error) {
	imported := map[string]int{}
	order := []string{}
	result := runResult{Kinds: []runKind{}, Created: []createdRecord{}}
	for _, k := range plan.Kinds {
		order = append(order, k.Kind)
	}
	stored := 0
	for _, group := range plan.Writes {
		// An empty group still finishes its rows, as the app counts them
		// (hooks/useImportRun.ts).
		if len(group.Writes) > 0 {
			if err := writeGroup(ctx, c, group, stored); err != nil {
				return result, err
			}
		}
		for _, done := range group.Done {
			if _, listed := imported[done.Kind]; !listed && !slices.Contains(order, done.Kind) {
				order = append(order, done.Kind)
			}
			imported[done.Kind] += done.Rows
			stored += done.Rows
		}
		for _, w := range group.Writes {
			if w.Op == api.OpCreate {
				result.Created = append(result.Created, createdRecord{Kind: w.Kind, Collection: w.Collection, ID: w.ID, Name: w.Name})
			}
		}
	}
	skipped := map[string]int{}
	for _, k := range plan.Kinds {
		skipped[k.Kind] = k.Skipped
	}
	for _, kind := range order {
		result.Kinds = append(result.Kinds, runKind{Kind: kind, Imported: imported[kind], Skipped: skipped[kind]})
	}
	return result, nil
}

// writeGroup sends one group. before is the rows the run imported before it,
// which a refusal names.
func writeGroup(ctx context.Context, c *client.Client, group api.WriteGroup, before int) error {
	ops := make([]batchOp, len(group.Writes))
	for i, w := range group.Writes {
		op, err := opOf(w)
		if err != nil {
			return err
		}
		ops[i] = op
	}
	first := group.Writes[0]
	sends := 0
	send := func() error {
		sends++
		return sendBatch(ctx, c, ops)
	}
	err := sendResent(ctx, send, func() (bool, error) { return groupStored(ctx, c, group, ops) })
	if err == nil {
		return nil
	}
	var lost *unansweredError
	if errors.As(err, &lost) {
		return explain(err, "the write of "+writeLabel(first), runAgain)
	}
	if exitcode.Of(err) == exitcode.Usage {
		return err
	}
	// A resend was refused and the group is not stored: the first send never
	// reached the server, and nothing tells why the resend was refused.
	if sends > 1 {
		return exitcode.New(exitcode.Unavailable, fmt.Errorf("The connection failed at %s row %d. %s", kindName(first.Kind), first.Row, runAgain))
	}
	return refusalOf(err, ops, before)
}

// refusalOf is the message of a refused group: "<Kind name> row <n>
// (<name>): <the server's message> <N> records were imported before this row.
// Run the command again: …". It keeps the refusal under it, so the exit code
// is the code of the refusal.
func refusalOf(err error, ops []batchOp, before int) error {
	var refused *client.APIError
	if !errors.As(err, &refused) {
		return err
	}
	message := refused.Message
	if !labelled(message, ops) {
		message = ops[0].Label + ": " + message
	}
	return &rowError{message: message + " " + importedBefore(before) + " " + runAgain, err: err}
}

// labelled reports whether batchFailure put the label of a write before the
// message.
func labelled(message string, ops []batchOp) bool {
	for _, op := range ops {
		if strings.HasPrefix(message, op.Label+": ") {
			return true
		}
	}
	return false
}

// importedBefore is the spec's sentence, the same for every n, as the app
// writes it (components/StopCard.tsx).
func importedBefore(n int) string {
	return strconv.Itoa(n) + " records were imported before this row."
}

// writeRunResult writes the result. In a table, nothing puts the
// nothing-to-import line above the counts on stdout, which --quiet keeps.
func writeRunResult(w io.Writer, o output.Options, result runResult, nothing bool) error {
	counts := make([][]string, len(result.Kinds))
	for i, k := range result.Kinds {
		counts[i] = []string{kindName(k.Kind), strconv.Itoa(k.Imported), strconv.Itoa(k.Skipped)}
	}
	headers := []string{"KIND", "IMPORTED", "SKIPPED"}
	if o.Format != output.Table {
		return o.Write(w, headers, counts, result)
	}
	if nothing {
		fmt.Fprintln(w, nothingToImport)
	}
	if err := o.Write(w, headers, counts, nil); err != nil {
		return err
	}
	if len(result.Created) == 0 {
		return nil
	}
	created := make([][]string, len(result.Created))
	for i, r := range result.Created {
		created[i] = []string{r.Collection, r.ID, r.Name}
	}
	fmt.Fprintln(w, "\nCreated:")
	return o.Write(w, []string{"COLLECTION", "ID", "NAME"}, created, nil)
}
