package qbo

import (
	"errors"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// Inspect reads a file and answers its kind, headings, suggested mapping,
// date format, row count and as-of day, or its problem. forceKind, when it is
// a kind id, is the kind the user set by hand: the headings then need not
// match the kind's signature.
func Inspect(name string, data []byte, forceKind string) api.InspectResponse {
	answer := api.InspectResponse{
		Name:     name,
		Fields:   []api.FieldDef{},
		Headings: []string{},
		Mapping:  map[string]int{},
	}
	if len(data) > api.MaxFileBytes {
		return refused(answer, api.ProblemTooBig)
	}
	grid, err := readGrid(data)
	if err != nil {
		return refused(answer, problemText(err))
	}

	header, kind := detect(grid)
	if forced, ok := KindByID(forceKind); ok {
		kind = forced
		header = headerRowOf(grid, kind)
	}
	if header < 0 {
		answer.Problem = ProblemNoKind
		return answer
	}

	table, mapping := tableOf(grid, header, kind)
	answer.Kind = kind.ID
	answer.Fields = kind.Fields
	answer.Headings = table.Headings
	answer.Mapping = mapping
	answer.RowCount = len(table.Rows)
	answer.AsOf = table.AsOf
	answer.DateFormat = dateFormatOf(table, kind, mapping)
	switch {
	case answer.RowCount > api.MaxDataRows:
		return refused(answer, ProblemTooManyRows)
	case answer.RowCount == 0:
		answer.Problem = ProblemNoDataRows
	}
	return answer
}

func refused(answer api.InspectResponse, problem string) api.InspectResponse {
	answer.Refused = true
	answer.Problem = problem
	return answer
}

func problemText(err error) string {
	var problem fileProblem
	if errors.As(err, &problem) {
		return string(problem)
	}
	return ProblemUnreadable
}

// dateFormatOf suggests the format of the kind's date column from its cells.
// A date field with no column gets SuggestDateFormat's default, so its picker
// has a value; a kind without a date field answers "".
func dateFormatOf(table Table, kind Kind, mapping map[string]int) string {
	for _, f := range kind.Fields {
		if !f.IsDate {
			continue
		}
		column, ok := mapping[f.ID]
		if !ok {
			column = -1
		}
		var values []string
		for _, row := range table.Rows {
			if column >= 0 && column < len(row.Cells) && row.Cells[column] != "" {
				values = append(values, row.Cells[column])
			}
		}
		return SuggestDateFormat(values)
	}
	return ""
}
