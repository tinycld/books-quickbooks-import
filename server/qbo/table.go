package qbo

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nathanstitt/omnidoc/pkg/xls"
	"github.com/nathanstitt/omnidoc/pkg/xlsx"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// Table is the data rows of a file under its header row.
type Table struct {
	Headings []string
	Rows     []Row
	// AsOf is the day (YYYY-MM-DD) of the title "As of <day>" of an
	// Inventory Valuation Summary or a Trial Balance, or "".
	AsOf string
	// EmptyGroups is, for a kind of pathKinds, each group row that closed
	// with no data row under it: Number is its file row, Cells its cells, and
	// Group its path with the group itself last. A Journal id row followed at
	// once by its total is a transaction with no amounts. Nil for every other
	// kind.
	EmptyGroups []Row
	// Source is api.SourceOnline or api.SourceDesktop.
	Source string
}

// Row is one data row.
type Row struct {
	// Number is the 1-based row of the file.
	Number int
	Cells  []string
	// Group is the texts of the group rows the row is under, outermost first,
	// for a kind of pathKinds; nil for every other kind.
	Group []string
}

// excelDigits is the count of significant digits Excel keeps of a number.
const excelDigits = 15

var (
	zipMagic = []byte("PK\x03\x04")
	// cfbMagic is the Compound File signature that starts an .xls workbook.
	cfbMagic = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
	utf8BOM  = []byte("\xef\xbb\xbf")
)

// openXLS reads an .xls workbook; a variable so that a test can make it fail.
var openXLS = xls.OpenBytes

// readGrid reads the cells of a file by its content, not its name: a zip is
// an .xlsx workbook and a Compound File an .xls workbook, each read from its
// first sheet; other UTF-8 text is CSV.
func readGrid(data []byte) ([][]string, error) {
	if bytes.HasPrefix(data, zipMagic) {
		workbook, err := xlsx.OpenBytes(context.Background(), data)
		if err != nil {
			return nil, fileProblem(ProblemUnreadable)
		}
		return gridOf(workbook)
	}
	if bytes.HasPrefix(data, cfbMagic) {
		workbook, err := openXLS(context.Background(), data)
		if err != nil {
			return nil, xlsProblem(err)
		}
		return gridOf(workbook)
	}
	text := bytes.TrimPrefix(data, utf8BOM)
	// An empty file has nothing to read, not a header that matches no kind.
	if len(text) == 0 {
		return nil, fileProblem(ProblemUnreadable)
	}
	if !utf8.Valid(text) {
		// A NUL byte is a binary file; other text is Windows-1252.
		if bytes.IndexByte(text, 0) >= 0 {
			return nil, fileProblem(ProblemNotTable)
		}
		text = decodeText(text)
	}
	return readCSV(text)
}

// readCSV puts each record in one row, with a blank row for each empty line
// between two records (encoding/csv skips blank lines), so a row's number is
// its row in the file, as in the workbook. A quoted cell with a line break
// is in one row.
func readCSV(text []byte) ([][]string, error) {
	reader := csv.NewReader(bytes.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	var grid [][]string
	// endLine is the last line of the record before; endOffset is where it
	// ended in the text.
	endLine, endOffset := 0, int64(0)
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return grid, nil
		}
		if err != nil {
			return nil, fileProblem(ProblemUnreadable)
		}
		startLine, _ := reader.FieldPos(0)
		for range startLine - endLine - 1 {
			grid = append(grid, nil)
		}
		grid = append(grid, trimCells(record))
		offset := reader.InputOffset()
		endLine += bytes.Count(text[endOffset:offset], []byte("\n"))
		if offset == int64(len(text)) && !bytes.HasSuffix(text, []byte("\n")) {
			endLine++
		}
		endOffset = offset
	}
}

// xlsProblem is the problem of an .xls file that the reader refused: a
// password and a version of Excel 4.0 or older have their own text, every other
// error (not a workbook, corrupt, too large) is a file that cannot be read.
func xlsProblem(err error) error {
	switch {
	case errors.Is(err, xls.ErrEncrypted):
		return fileProblem(ProblemEncrypted)
	case errors.Is(err, xls.ErrUnsupportedVersion):
		return fileProblem(ProblemOldExcel)
	default:
		return fileProblem(ProblemUnreadable)
	}
}

// gridOf is the first sheet of a workbook, .xlsx or .xls, as cell texts.
func gridOf(workbook *xlsx.Workbook) ([][]string, error) {
	if workbook == nil || len(workbook.Sheets) == 0 {
		return nil, fileProblem(ProblemUnreadable)
	}
	cells := workbook.Sheets[0].Cells
	grid := make([][]string, len(cells))
	for r, row := range cells {
		texts := make([]string, len(row))
		for c, cell := range row {
			texts[c] = cellText(cell)
		}
		grid[r] = trimCells(texts)
	}
	return grid, nil
}

// cellText is the cell as the CSV export writes it: a number at Excel's own
// precision of 15 significant digits, in plain decimals (2.9999999999999996
// is 3), a date as YYYY-MM-DD.
func cellText(cell xlsx.Cell) string {
	switch cell.Value.Kind {
	case xlsx.KindNumber:
		rounded, _ := strconv.ParseFloat(strconv.FormatFloat(cell.Value.F, 'g', excelDigits, 64), 64)
		return strconv.FormatFloat(rounded, 'f', -1, 64)
	case xlsx.KindDate:
		return cell.Value.T.Format("2006-01-02")
	default:
		return cell.Text
	}
}

func trimCells(cells []string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = strings.TrimSpace(c)
	}
	return out
}

// headingsOf is the header row without its trailing blank cells.
func headingsOf(row []string) []string {
	end := len(row)
	for end > 0 && row[end-1] == "" {
		end--
	}
	return append([]string{}, row[:end]...)
}

// ReadTable reads the data rows of a file whose kind is known.
func ReadTable(data []byte, kind Kind) (Table, error) {
	// The kind lists has no columns: an IIF file holds it, never a table file.
	if kind.ID == api.KindLists {
		return Table{}, fileProblem(ProblemNoKind)
	}
	grid, err := readGrid(data)
	if err != nil {
		return Table{}, err
	}
	header := headerRowOf(grid, kind)
	if header < 0 {
		return Table{}, fileProblem(ProblemNoKind)
	}
	if problem, _, _ := oldLayout(grid[header]); problem != "" {
		return Table{}, fileProblem(problem)
	}
	if isDesktopHeader(grid, header, kind) && desktopCut(grid, header, kind) {
		return Table{}, fileProblem(ProblemCutReport)
	}
	table, _ := tableOf(grid, header, kind)
	return table, nil
}

// tableOf builds the table under the header row and answers it with the
// suggested mapping its rows were read by.
func tableOf(grid [][]string, header int, kind Kind) (Table, map[string]int) {
	if isDesktopHeader(grid, header, kind) {
		return desktopTable(grid, header, kind)
	}
	headings := headingsOf(grid[header])
	mapping := suggestMapping(headings, kind)
	table := Table{Headings: headings, Rows: dataRows(grid, header, kind, mapping), Source: api.SourceOnline}
	if pathKinds[kind.ID] {
		paths, empties := groupPaths(grid, header, kind, mapping)
		for i := range table.Rows {
			table.Rows[i].Group = paths[table.Rows[i].Number-1]
		}
		for _, g := range empties {
			table.EmptyGroups = append(table.EmptyGroups, Row{Number: g.row + 1, Cells: padded(grid[g.row], len(grid[header])), Group: g.path})
		}
	}
	if asOfKinds[kind.ID] {
		table.AsOf = asOfOf(grid[:header])
	}
	return table, mapping
}

// asOfOf reads the day of the first title row "As of <day>".
func asOfOf(titles [][]string) string {
	for _, row := range titles {
		if day, ok := parseAsOf(firstNonBlank(row)); ok {
			return day
		}
	}
	return ""
}

func firstNonBlank(cells []string) string {
	for _, c := range cells {
		if c != "" {
			return c
		}
	}
	return ""
}

// nonBlankColumns answers the columns of the row that hold text.
func nonBlankColumns(cells []string) []int {
	var columns []int
	for i, c := range cells {
		if c != "" {
			columns = append(columns, i)
		}
	}
	return columns
}

// dataRows answers the rows below the header that hold data. Blank rows,
// total rows, group rows and the report's footer are left out. The footer is
// the block of one-cell rows at the end of the file that comes after a blank
// row or a total row; a one-cell row anywhere else is data. It walks up from
// the bottom, so it meets the footer before it knows what is above it.
func dataRows(grid [][]string, header int, kind Kind, mapping map[string]int) []Row {
	width := len(grid[header])
	groups := groupKinds[kind.ID] && mapping[kind.nameField()] >= 0
	var kept, pending []Row
	inFooter := true
	for i := len(grid) - 1; i > header; i-- {
		cells := grid[i]
		columns := nonBlankColumns(cells)
		if len(columns) == 0 || isTotalRow(cells[columns[0]]) {
			pending = nil
			continue
		}
		if groups && isGroupRow(cells, kind, mapping) {
			continue
		}
		row := Row{Number: i + 1, Cells: padded(cells, width)}
		if inFooter && len(columns) == 1 {
			pending = append(pending, row)
			continue
		}
		inFooter = false
		kept = append(append(kept, pending...), row)
		pending = nil
	}
	kept = append(kept, pending...)
	for l, r := 0, len(kept)-1; l < r; l, r = l+1, r-1 {
		kept[l], kept[r] = kept[r], kept[l]
	}
	return kept
}

func isTotalRow(first string) bool {
	folded := Fold(first)
	return folded == "total" || strings.HasPrefix(folded, "total for")
}

// isGroupRow answers whether every mapped required field other than the
// name is blank: the row only heads the rows of a group.
func isGroupRow(cells []string, kind Kind, mapping map[string]int) bool {
	checked := false
	for _, f := range kind.Fields {
		column := mapping[f.ID]
		if !f.Required || f.ID == kind.nameField() || column < 0 {
			continue
		}
		checked = true
		if column < len(cells) && cells[column] != "" {
			return false
		}
	}
	return checked
}

func padded(cells []string, width int) []string {
	if len(cells) >= width {
		return cells
	}
	out := make([]string, width)
	copy(out, cells)
	return out
}
