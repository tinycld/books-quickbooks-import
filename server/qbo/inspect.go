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
		Lists:    []api.KindCount{},
	}
	if len(data) > api.MaxFileBytes {
		return refused(answer, api.ProblemTooBig)
	}
	if isIIF(data) {
		return inspectIIF(answer, data)
	}
	if forceKind == api.KindLists {
		answer.Problem = ProblemNoKind
		return answer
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

	if problem, oldKind, source := oldLayout(grid[header]); problem != "" {
		answer.Source = source
		answer.Kind = oldKind
		return refused(answer, problem)
	}

	// Before the row limit: a cut file has 32,768 rows, more than 20,000.
	if isDesktopHeader(grid, header, kind) && desktopCut(grid, header, kind) {
		answer.Source = api.SourceDesktop
		answer.Kind = kind.ID
		return refused(answer, ProblemCutReport)
	}

	table, mapping := tableOf(grid, header, kind)
	answer.Source = table.Source
	answer.Kind = kind.ID
	answer.Fields = kind.forSource(table.Source).Fields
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
	if kind.ID == api.KindHistory {
		answer.FirstDate, answer.LastDate = journalDates(table, kind, answer)
	}
	return answer
}

// journalDates are the first and the last transaction day of a Journal file,
// read with the mapping and the date format that Inspect found. A file that
// cannot be read as a Journal, or has no dated transaction, answers "".
func journalDates(table Table, kind Kind, answer api.InspectResponse) (first, last string) {
	f := File{Name: answer.Name, Kind: kind.ID, Mapping: answer.Mapping, DateFormat: answer.DateFormat}
	file := newJournalFile(sheet{file: f, kind: kind.forSource(table.Source), table: table})
	return file.first, file.last
}

// inspectIIF answers an IIF lists file. The layout is fixed, so no kind is
// read from the caller and no column is mapped.
func inspectIIF(answer api.InspectResponse, data []byte) api.InspectResponse {
	file, err := readIIF(data)
	if err != nil {
		return refused(answer, problemText(err))
	}
	answer.Source = api.SourceDesktop
	answer.Kind = api.KindLists
	answer.Lists = file.counts()
	for _, c := range answer.Lists {
		answer.RowCount += c.Rows
	}
	switch {
	case file.mostRows() > api.MaxDataRows:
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
