package cli

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"tinycld.org/cli/client"
	"tinycld.org/cli/output"
	"tinycld.org/packages/books-quickbooks-import/api"
)

// cutoverInputSchema is the --input document of `cutover plan` and `cutover
// run` (cutoverInput).
var cutoverInputSchema = map[string]any{
	"type":                 "object",
	"additionalProperties": false,
	"properties": map[string]any{
		"date": map[string]any{"type": "string", "description": "the starting date, YYYY-MM-DD: the day after the last day of the QuickBooks books", "pattern": `^\d{4}-\d{2}-\d{2}$`},
		"files": map[string]any{
			"type":                 "object",
			"description":          "the path of the export of each kind; a relative path is relative to the working directory. A value is a string, or a list of strings for the kind history (a Journal in more than one file; at most 12 files). The kind " + api.KindListsName + " is the one IIF file of the QuickBooks Desktop lists (" + api.KindListsExport + "). The kinds history, inventory-history, open-invoices and unpaid-bills are the reports of a full history: their rows are skipped without `history: true`",
			"propertyNames":        map[string]any{"enum": cutoverKindList()},
			"additionalProperties": map[string]any{"oneOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 1, "maxItems": api.MaxJournalFiles}}},
			"minProperties":        1,
		},
		"mappings": map[string]any{
			"type":          "object",
			"description":   "for a kind of `files` other than lists (a lists file has no columns to map), the heading of the column of each field id (`inspect` lists the fields); a field it does not name keeps the suggested column; \"\" maps no column. For the kind history, the mapping applies to each of its files, by heading name",
			"propertyNames": map[string]any{"enum": mappingKindList()},
			"additionalProperties": map[string]any{
				"type":                 "object",
				"additionalProperties": map[string]any{"type": "string"},
			},
		},
		"date_format": map[string]any{
			"type":                 "object",
			"description":          "for a kind of `files` other than lists (a lists file has no dates to read), the date format of its date column; the suggested one when not named. For the kind history, the format applies to each of its files",
			"propertyNames":        map[string]any{"enum": mappingKindList()},
			"additionalProperties": map[string]any{"enum": api.DateFormats},
		},
		"income_and_expenses": map[string]any{"type": "boolean", "description": "import the income and expenses of the trial balance as one entry; with `history: true`, it counts only when the history starts later in the fiscal year: it then brings the income and expenses before the history start. True when not named"},
		"history":             map[string]any{"type": "boolean", "description": "the mode full-history: import each QuickBooks transaction from `history_start` through the starting date as a posted journal entry, the stock moves as inventory adjustments, and each open invoice and unpaid bill as a document, with one opening balance entry dated the day before the history starts that holds, for each asset, liability and equity account, its trial balance amount less the lines of the history (for Accounts receivable, Accounts payable and the inventory accounts, also less the open items and the opening stock that come in their own entries); it needs the file or files of the kind history (the Journal report) and `history_start`, and it is false when not named"},
		"history_start":       map[string]any{"type": "string", "description": "the first day of the history, YYYY-MM-DD: needed with `history: true`, and on or before `date`; not read without `history: true`", "pattern": `^\d{4}-\d{2}-\d{2}$`},
	},
	"required": []string{"date", "files"},
}

var planRowSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"row":    map[string]any{"type": "integer", "description": "the 1-based row of the file"},
		"name":   map[string]any{"type": "string"},
		"detail": map[string]any{"type": "string"},
		"status": map[string]any{"enum": []string{api.StatusReady, api.StatusSkipped, api.StatusError}},
		"reason": map[string]any{"type": "string"},
		"file":   map[string]any{"type": "string", "description": "the name of the row's file when its kind has more than one file"},
	},
}

var journalFileSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"file":  map[string]any{"type": "string"},
		"first": map[string]any{"type": "string", "description": "the first day of its transactions, or empty for none"},
		"last":  map[string]any{"type": "string", "description": "the last day of its transactions, or empty for none"},
		"rows":  map[string]any{"type": "integer"},
	},
}

var journalGapSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"from": map[string]any{"type": "string"},
		"to":   map[string]any{"type": "string"},
		"text": map[string]any{"type": "string", "description": "the warning: `cutover run` refuses the plan until --confirm-journal-gaps is given"},
	},
}

const confirmGapsFlag = "confirm-journal-gaps"

// bindConfirmGaps adds --confirm-journal-gaps. The plan is the same with it
// and without it: only `cutover run` reads it.
func bindConfirmGaps(cmd *cobra.Command) {
	cmd.Flags().Bool(confirmGapsFlag, false, "confirm that the company had no transactions in the times that the plan warns about")
}

// journalGapsError is the usage error of a plan with Journal warnings: nil
// for none, else the sentence and each warning on its own line.
func journalGapsError(gaps []api.JournalGap) error {
	if len(gaps) == 0 {
		return nil
	}
	lines := []string{"The Journal has times with no transactions. Run again with --confirm-journal-gaps if the company had no transactions then."}
	for _, gap := range gaps {
		lines = append(lines, gap.Text)
	}
	return usagef("%s", strings.Join(lines, "\n"))
}

var kindCountSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"kind": map[string]any{"type": "string"},
		"rows": map[string]any{"type": "integer"},
	},
}

var cutoverPlanSchema = map[string]any{
	"type":        "object",
	"description": "the plan of the plan route, without its writes",
	"properties": map[string]any{
		"kinds": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kind":    map[string]any{"type": "string"},
					"ready":   map[string]any{"type": "integer"},
					"skipped": map[string]any{"type": "integer"},
					"errors":  map[string]any{"type": "integer"},
					"rows":    map[string]any{"type": "array", "items": planRowSchema},
				},
			},
		},
		"notes":               map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"has_income_expenses": map[string]any{"type": "boolean", "description": "true when the trial balance has income or expense accounts"},
		"ready_total":         map[string]any{"type": "integer", "description": "the Ready rows of every kind: what `cutover run` imports"},
		"run_totals":          map[string]any{"type": "array", "items": kindCountSchema},
		"journal_files":       map[string]any{"type": "array", "description": "the Journal files in the joined order, with the first and last day of each; empty without a Journal file", "items": journalFileSchema},
		"journal_gaps":        map[string]any{"type": "array", "description": "the times of more than 31 days with no transaction; `cutover run` refuses the plan until --confirm-journal-gaps is given", "items": journalGapSchema},
	},
	"required": []string{"kinds", "notes", "has_income_expenses", "ready_total", "run_totals", "journal_files", "journal_gaps"},
}

// newCutoverCmd is `tinycld books-quickbooks-import cutover`: the plan and the
// run of a cutover import, which the app makes on its Import screen.
func newCutoverCmd(c *client.Client) *cobra.Command {
	cutover := newGroup("cutover", "Plan and run an import of QuickBooks Online exports: a cutover, or a full history")
	cutover.AddCommand(newCutoverPlanCmd(c))
	cutover.AddCommand(newCutoverRunCmd(c))
	return cutover
}

func newCutoverPlanCmd(c *client.Client) *cobra.Command {
	var input string
	cmd := newCommand(commandDef{
		Name:  "plan",
		Short: "Show what an import of the files (a cutover or a full history) would write",
		Long: "Send the files of the --input document to the server with a snapshot of the\n" +
			"Books data, and print the plan: the counts of each kind, every row with its\n" +
			"status and reason, and the notes. Nothing is written. With `history: true` in\n" +
			"the document, the plan is that of a full history.",
		Input:  cutoverInputSchema,
		Output: cutoverPlanSchema,
	}, func(cmd *cobra.Command, _ []string, o output.Options, _ bool) error {
		in, err := readCutoverInput(cmd, input)
		if err != nil {
			return err
		}
		plan, err := buildPlan(cmd.Context(), c, in)
		if err != nil {
			return err
		}
		return writePlan(cmd.OutOrStdout(), o, plan)
	})
	bindInput(cmd, &input)
	bindConfirmGaps(cmd)
	return cmd
}

// buildPlan inspects each file as the kind the input gives it, turns the
// headings of the input into column indexes, reads the snapshot of Books, and
// asks the plan route for the plan: the request the app sends.
func buildPlan(ctx context.Context, c *client.Client, in cutoverInput) (api.PlanResponse, error) {
	req := api.PlanRequest{Date: in.Date, Files: []api.PlanFile{}, IncomeAndExpenses: in.incomeAndExpenses(), History: in.History, HistoryStart: in.HistoryStart}
	parts := []client.FilePart{}
	for _, kind := range importKinds() {
		paths := in.Files[kind.ID]
		for i, path := range paths {
			answer, err := inspectFile(ctx, c, path, kind.ID)
			if err != nil {
				return api.PlanResponse{}, err
			}
			if answer.Refused || answer.Kind == "" {
				return api.PlanResponse{}, usagef("%s: %s", path, answer.Problem)
			}
			mapping, err := columnMapping(kind.ID, path, in.Mappings[kind.ID], answer)
			if err != nil {
				return api.PlanResponse{}, err
			}
			format, named := in.DateFormat[kind.ID]
			if !named {
				format = answer.DateFormat
			}
			part := partName(kind.ID, i, len(paths))
			req.Files = append(req.Files, api.PlanFile{Kind: kind.ID, Part: part, Mapping: mapping, DateFormat: format})
			parts = append(parts, client.FilePart{Field: part, Name: filepath.Base(path), Path: path})
		}
	}
	snapshot, err := loadSnapshot(ctx, c, in.Date, in.HistoryStart, in.History)
	if err != nil {
		return api.PlanResponse{}, err
	}
	req.Snapshot = snapshot
	return client.PostMultipart[api.PlanResponse](ctx, c, api.PlanPath, "request", req, parts, nil)
}

// partName is the multipart name of the file at index i of the count files of
// a kind: "file_<kind>" for one file, "file_<kind>_<n>" (n from 1) for more.
func partName(kind string, i, count int) string {
	if count == 1 {
		return "file_" + kind
	}
	return "file_" + kind + "_" + strconv.Itoa(i+1)
}

// planDoc is the plan without its writes: what `cutover plan --json` prints.
type planDoc struct {
	Kinds             []api.PlanKind    `json:"kinds"`
	Notes             []string          `json:"notes"`
	HasIncomeExpenses bool              `json:"has_income_expenses"`
	ReadyTotal        int               `json:"ready_total"`
	RunTotals         []api.KindCount   `json:"run_totals"`
	JournalFiles      []api.JournalFile `json:"journal_files"`
	JournalGaps       []api.JournalGap  `json:"journal_gaps"`
}

func planDocOf(plan api.PlanResponse) planDoc {
	return planDoc{
		Kinds:             append([]api.PlanKind{}, plan.Kinds...),
		Notes:             append([]string{}, plan.Notes...),
		HasIncomeExpenses: plan.HasIncomeExpenses,
		ReadyTotal:        plan.ReadyTotal,
		RunTotals:         append([]api.KindCount{}, plan.RunTotals...),
		JournalFiles:      append([]api.JournalFile{}, plan.JournalFiles...),
		JournalGaps:       append([]api.JournalGap{}, plan.JournalGaps...),
	}
}

func journalFileRows(files []api.JournalFile) [][]string {
	rows := make([][]string, len(files))
	for i, f := range files {
		days := "no dates"
		if f.First != "" || f.Last != "" {
			days = f.First + " to " + f.Last
		}
		rows[i] = []string{"  " + f.File, days, strconv.Itoa(f.Rows)}
	}
	return rows
}

// rowLabel is the row number, with the file name when the plan names one.
func rowLabel(row api.PlanRow) string {
	if row.File == "" {
		return strconv.Itoa(row.Row)
	}
	return row.File + " row " + strconv.Itoa(row.Row)
}

// planCountRows are the name and the three counts of each kind.
func planCountRows(plan api.PlanResponse) [][]string {
	rows := make([][]string, len(plan.Kinds))
	for i, k := range plan.Kinds {
		rows[i] = []string{kindName(k.Kind), strconv.Itoa(k.Ready), strconv.Itoa(k.Skipped), strconv.Itoa(k.Errors)}
	}
	return rows
}

// rowText is "<name>: <reason or detail>", or the name alone.
func rowText(row api.PlanRow) string {
	about := row.Reason
	if about == "" {
		about = row.Detail
	}
	if about == "" {
		return row.Name
	}
	return row.Name + ": " + about
}

func writePlan(w io.Writer, o output.Options, plan api.PlanResponse) error {
	headers := []string{"KIND", "READY", "SKIPPED", "ERRORS"}
	if o.Format != output.Table {
		return o.Write(w, headers, planCountRows(plan), planDocOf(plan))
	}
	if err := o.Write(w, headers, planCountRows(plan), nil); err != nil {
		return err
	}
	if len(plan.JournalFiles) > 0 {
		fmt.Fprintln(w, "\nJournal files")
		if err := o.Write(w, nil, journalFileRows(plan.JournalFiles), nil); err != nil {
			return err
		}
	}
	if len(plan.JournalGaps) > 0 {
		fmt.Fprintln(w, "\nWarnings")
		for _, gap := range plan.JournalGaps {
			fmt.Fprintf(w, "  %s\n", gap.Text)
		}
	}
	for _, k := range plan.Kinds {
		rows := make([][]string, len(k.Rows))
		for i, row := range k.Rows {
			rows[i] = []string{"  " + rowLabel(row), row.Status, rowText(row)}
		}
		fmt.Fprintf(w, "\n%s\n", kindName(k.Kind))
		if err := o.Write(w, nil, rows, nil); err != nil {
			return err
		}
	}
	if len(plan.Notes) > 0 {
		fmt.Fprintln(w, "\nNotes:")
	}
	for _, note := range plan.Notes {
		fmt.Fprintf(w, "  %s\n", note)
	}
	fmt.Fprintf(w, "\nReady to import: %d rows. `cutover run` writes them.\n", plan.ReadyTotal)
	return nil
}
