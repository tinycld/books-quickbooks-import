package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"tinycld.org/cli/client"
	"tinycld.org/cli/exitcode"
	"tinycld.org/cli/output"
	"tinycld.org/packages/books-quickbooks-import/api"
)

var inspectSchema = map[string]any{
	"type":        "object",
	"description": "the server's answer for the file, as the app gets it",
	"properties": map[string]any{
		"name": map[string]any{"type": "string", "description": "the file name"},
		"kind": map[string]any{"type": "string", "description": "the kind id the server recognises; empty when it recognises none"},
		"fields": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":       map[string]any{"type": "string", "description": "the field id that `mappings` takes"},
					"label":    map[string]any{"type": "string"},
					"required": map[string]any{"type": "boolean"},
					"is_date":  map[string]any{"type": "boolean"},
				},
			},
		},
		"headings":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "the cells of the header row, in column order"},
		"mapping":     map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "integer"}, "description": "field id → the suggested column (0-based), -1 for none"},
		"date_format": map[string]any{"type": "string", "description": "the suggested date format of a kind with a date column, else empty"},
		"row_count":   map[string]any{"type": "integer"},
		"as_of":       map[string]any{"type": "string", "description": "the as-of day (YYYY-MM-DD) of a report's title, or empty"},
		"problem":     map[string]any{"type": "string"},
		"refused":     map[string]any{"type": "boolean", "description": "true when the file cannot be used; the command then fails"},
	},
	"required": []string{"name", "kind", "fields", "headings", "mapping", "date_format", "row_count", "as_of", "problem", "refused"},
}

// newInspectCmd is `tinycld books-quickbooks-import inspect <file>`. It sends
// the file to the inspect route, as the app does when a file is chosen, and
// writes nothing.
func newInspectCmd(c *client.Client) *cobra.Command {
	return newCommand(commandDef{
		Name:  "inspect",
		Short: "Show the kind, the headings and the suggested columns of a QuickBooks export",
		Long: "Send one QuickBooks Online export to the server and print what it reads: the\n" +
			"kind of the file, its headings, the column it suggests for each field, the\n" +
			"row count and the as-of date of a report. Nothing is written.",
		Args:   []argSpec{{Name: "file", Help: "the path of a CSV or Excel file (" + strings.ReplaceAll(api.AcceptedExtensions, ",", ", ") + ")"}},
		Output: inspectSchema,
	}, func(cmd *cobra.Command, args []string, o output.Options, _ bool) error {
		path, err := readablePath(args[0])
		if err != nil {
			return err
		}
		answer, err := inspectFile(cmd.Context(), c, path, "")
		if err != nil {
			return err
		}
		if answer.Refused {
			return exitcode.New(exitcode.Refused, fmt.Errorf("%s: %s", filepath.Base(path), answer.Problem))
		}
		return writeInspect(cmd.OutOrStdout(), o, answer)
	})
}

// readablePath refuses a path that is not a file this command can read, or a
// file over the limit of the route, before any request. A file over the limit
// gets the problem the route and the app give it, as a refused file.
func readablePath(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", usagef("%s cannot be read: %v", path, err)
	}
	if info.IsDir() {
		return "", usagef("%s is a folder, not a file", path)
	}
	if info.Size() > api.MaxFileBytes {
		return "", exitcode.New(exitcode.Refused, fmt.Errorf("%s: %s", filepath.Base(path), api.ProblemTooBig))
	}
	return path, nil
}

// inspectFile sends the file as the part `file`; kind, when it is not "",
// is the kind id the server must read the file as.
func inspectFile(ctx context.Context, c *client.Client, path, kind string) (api.InspectResponse, error) {
	fields := []client.Field{}
	if kind != "" {
		fields = append(fields, client.Field{Name: "kind", Value: kind})
	}
	files := []client.FilePart{{Field: "file", Name: filepath.Base(path), Path: path}}
	return client.PostMultipartFields[api.InspectResponse](ctx, c, api.InspectPath, fields, files, nil)
}

// headingOf is the heading of a column as the app shows it: a blank heading
// is "Column <n>".
func headingOf(headings []string, column int) string {
	if column < 0 || column >= len(headings) {
		return ""
	}
	if strings.TrimSpace(headings[column]) == "" {
		return "Column " + strconv.Itoa(column+1)
	}
	return headings[column]
}

// inspectFieldRows are the field label and the heading of its column, or
// "not mapped", for each field of the kind.
func inspectFieldRows(answer api.InspectResponse) [][]string {
	rows := make([][]string, len(answer.Fields))
	for i, field := range answer.Fields {
		heading := "not mapped"
		if column, ok := answer.Mapping[field.ID]; ok && column >= 0 {
			heading = headingOf(answer.Headings, column)
		}
		rows[i] = []string{field.Label, heading}
	}
	return rows
}

func writeInspect(w io.Writer, o output.Options, answer api.InspectResponse) error {
	if o.Format != output.Table {
		return o.Write(w, []string{"FIELD", "COLUMN"}, inspectFieldRows(answer), answer)
	}
	kind := "not recognised"
	if answer.Kind != "" {
		kind = kindName(answer.Kind)
	}
	fmt.Fprintf(w, "File: %s\n", answer.Name)
	fmt.Fprintf(w, "Kind: %s\n", kind)
	fmt.Fprintf(w, "Rows: %d\n", answer.RowCount)
	if answer.AsOf != "" {
		fmt.Fprintf(w, "As of: %s\n", answer.AsOf)
	}
	if answer.DateFormat != "" {
		fmt.Fprintf(w, "Date format: %s\n", answer.DateFormat)
	}
	if answer.Problem != "" {
		fmt.Fprintf(w, "Problem: %s\n", answer.Problem)
	}
	headings := make([]string, len(answer.Headings))
	for i := range answer.Headings {
		headings[i] = headingOf(answer.Headings, i)
	}
	fmt.Fprintf(w, "Headings: %s\n", strings.Join(headings, ", "))
	if len(answer.Fields) > 0 {
		fmt.Fprintln(w, "\nColumns:")
	}
	for _, row := range inspectFieldRows(answer) {
		fmt.Fprintf(w, "  %s: %s\n", row[0], row[1])
	}
	return nil
}
