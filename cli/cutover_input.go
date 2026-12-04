package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// cutoverInput is the --input document of `cutover plan` and `cutover run`.
type cutoverInput struct {
	// Date is the starting date, YYYY-MM-DD.
	Date string `json:"date"`
	// Files is the path of the file of each kind, by kind id.
	Files map[string]string `json:"files"`
	// Mappings is, for a kind, the heading of the column of each field. A
	// field it does not name keeps the column the server suggests.
	Mappings map[string]map[string]string `json:"mappings,omitempty"`
	// DateFormat is the date format of the file of a kind.
	DateFormat map[string]string `json:"date_format,omitempty"`
	// IncomeAndExpenses is the switch of the income and expenses entry; true
	// when the document does not name it.
	IncomeAndExpenses *bool `json:"income_and_expenses,omitempty"`
	// History is the Include history choice of the screen: true imports the
	// transactions before the starting date from the files of the four
	// history kinds. False when the document does not name it.
	History bool `json:"history,omitempty"`
	// HistoryStart is the first day of the history, YYYY-MM-DD; the server
	// reads it only with History on.
	HistoryStart string `json:"history_start,omitempty"`
}

// cutoverInputKeys are the top-level keys of the document.
var cutoverInputKeys = []string{"date", "files", "mappings", "date_format", "income_and_expenses", "history", "history_start"}

// The kinds and the date formats are the server module's (api.Kinds,
// api.HistoryKinds, api.DateFormats): the planner reads the same lists.

// importKinds are the kinds of a file of the input: the seven of a cutover
// and then the four of a full history, which is the order of the files of
// the plan request.
func importKinds() []struct{ ID, Name string } {
	return append(append([]struct{ ID, Name string }{}, api.Kinds...), api.HistoryKinds...)
}

// kindName is the name of a kind id or of the income and expenses group, or
// the id when it is neither.
func kindName(id string) string {
	if id == api.KindIncomeExpenses {
		return api.KindIncomeExpensesName
	}
	for _, k := range importKinds() {
		if k.ID == id {
			return k.Name
		}
	}
	return id
}

func isCutoverKind(id string) bool {
	return slices.ContainsFunc(importKinds(), func(k struct{ ID, Name string }) bool { return k.ID == id })
}

// cutoverKindList is the kind ids of importKinds, in order.
func cutoverKindList() []string {
	kinds := importKinds()
	ids := make([]string, len(kinds))
	for i, k := range kinds {
		ids[i] = k.ID
	}
	return ids
}

func cutoverKindIDs() string {
	return strings.Join(cutoverKindList(), ", ")
}

var isoDay = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// readCutoverInput reads and checks the --input document. Every failure is a
// usage error, before any request. A relative path of a file is relative to
// the working directory; the path the result holds is absolute.
func readCutoverInput(cmd *cobra.Command, path string) (cutoverInput, error) {
	var in cutoverInput
	doc, err := readInput(cmd, path)
	if err != nil {
		return in, err
	}
	for _, key := range sortedKeys(doc) {
		if !slices.Contains(cutoverInputKeys, key) {
			return in, usagef("the input has no key %q; its keys are %s", key, strings.Join(cutoverInputKeys, ", "))
		}
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return in, usagef("--input: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return in, usagef("--input: %v", err)
	}
	if err := checkStartingDate(in.Date); err != nil {
		return in, err
	}
	if len(in.Files) == 0 {
		return in, usagef("The input needs one file or more.")
	}
	files := map[string]string{}
	for _, kind := range sortedKeys(in.Files) {
		if !isCutoverKind(kind) {
			return in, usagef("files names %q, which is not a QuickBooks export kind; the kinds are %s", kind, cutoverKindIDs())
		}
		abs, err := cutoverFilePath(kind, in.Files[kind])
		if err != nil {
			return in, err
		}
		files[kind] = abs
	}
	in.Files = files
	for _, kind := range sortedKeys(in.Mappings) {
		if _, has := in.Files[kind]; !has {
			return in, usagef("mappings names %q, which has no file in files", kind)
		}
	}
	for _, kind := range sortedKeys(in.DateFormat) {
		if _, has := in.Files[kind]; !has {
			return in, usagef("date_format names %q, which has no file in files", kind)
		}
		if format := in.DateFormat[kind]; !slices.Contains(api.DateFormats, format) {
			return in, usagef("date_format.%s is %q; it must be one of %s", kind, format, strings.Join(api.DateFormats, ", "))
		}
	}
	return in, nil
}

// checkStartingDate refuses a date that is not a real day written YYYY-MM-DD.
func checkStartingDate(date string) error {
	if !isoDay.MatchString(date) {
		return usagef("date is %q; it must be a day written YYYY-MM-DD", date)
	}
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return usagef("date is %q, which is not a day", date)
	}
	return nil
}

// cutoverFilePath makes the path of a file absolute and checks that it is a
// file that can be read and that the route takes (api.MaxFileBytes).
func cutoverFilePath(kind, path string) (string, error) {
	if path == "" {
		return "", usagef("files.%s is empty; give the path of the file", kind)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", usagef("files.%s: %v", kind, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", usagef("files.%s: %s cannot be read: %v", kind, path, err)
	}
	if info.IsDir() {
		return "", usagef("files.%s: %s is a folder, not a file", kind, path)
	}
	if info.Size() > api.MaxFileBytes {
		return "", usagef("%s: %s", path, api.ProblemTooBig)
	}
	return abs, nil
}

// incomeAndExpenses is the switch of the document, true when it is not named.
func (in cutoverInput) incomeAndExpenses() bool {
	return in.IncomeAndExpenses == nil || *in.IncomeAndExpenses
}

// columnMapping is the mapping of the plan request for the file of a kind: the
// column the server suggested for each field (answer.Mapping, -1 for none),
// with the column of each heading the document names. A heading is the first
// column with that text; "Column <n>" names a column with a blank heading (as
// the app shows it), and "" names no column. A field or a heading that does
// not exist is a usage error that names it.
func columnMapping(kind, path string, named map[string]string, answer api.InspectResponse) (map[string]int, error) {
	mapping := map[string]int{}
	fieldIDs := make([]string, len(answer.Fields))
	for i, field := range answer.Fields {
		fieldIDs[i] = field.ID
		mapping[field.ID] = -1
	}
	for id, column := range answer.Mapping {
		mapping[id] = column
	}
	for _, field := range sortedKeys(named) {
		if !slices.Contains(fieldIDs, field) {
			return nil, usagef("mappings.%s names the field %q, which %s files do not have; the fields are %s",
				kind, field, kindName(kind), strings.Join(fieldIDs, ", "))
		}
		column, ok := headingColumn(answer.Headings, named[field])
		if !ok {
			return nil, usagef("mappings.%s.%s: %s has no column %q", kind, field, filepath.Base(path), named[field])
		}
		mapping[field] = column
	}
	return mapping, nil
}

// headingColumn is the 0-based index of the first column with the heading.
func headingColumn(headings []string, heading string) (int, bool) {
	if heading == "" {
		return -1, true
	}
	if index := slices.Index(headings, heading); index >= 0 {
		return index, true
	}
	n, found := strings.CutPrefix(heading, "Column ")
	if !found {
		return 0, false
	}
	position, err := strconv.Atoi(n)
	if err != nil || position < 1 || position > len(headings) || strings.TrimSpace(headings[position-1]) != "" {
		return 0, false
	}
	return position - 1, true
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
