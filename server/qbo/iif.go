package qbo

import (
	"bytes"
	"strings"
	"time"
	"unicode/utf8"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The lists of an IIF file that the import reads.
const (
	iifAccounts   = "ACCNT"
	iifCustomers  = "CUST"
	iifVendors    = "VEND"
	iifItems      = "INVITEM"
	iifOtherNames = "OTHERNAME"
)

// iifDetectLines is how many lines from the top may hold the first list header.
const iifDetectLines = 20

// iifList is the rows of one list. Columns is the column name (upper case, as
// the "!" line spells it) → its index in Row.Cells. A row's Number is its line
// in the file, and its cells are the cells after the list word, unquoted and
// padded to the width of the header.
type iifList struct {
	Columns map[string]int
	Rows    []Row
}

// cell is the trimmed cell of the row in the column, "" for a column the list
// does not have. A nil list answers "".
func (l *iifList) cell(row Row, column string) string {
	if l == nil {
		return ""
	}
	i, ok := l.Columns[column]
	if !ok || i >= len(row.Cells) {
		return ""
	}
	return strings.TrimSpace(row.Cells[i])
}

// iifFile is a read IIF lists file. Lists holds the lists the import reads
// that have a header line; the others are absent.
type iifFile struct {
	Product, ExportDay string
	Lists              map[string]*iifList
}

var iifReadLists = map[string]bool{
	iifAccounts: true, iifCustomers: true, iifVendors: true, iifItems: true, iifOtherNames: true,
}

// isIIF reports whether the text is an IIF lists file: its first line starts
// with "!HDR" and a tab, or one of its first 20 lines starts with the header
// of a list it reads and a tab.
func isIIF(text []byte) bool {
	text = bytes.TrimPrefix(text, []byte(utf8BOM))
	for i := 0; i < iifDetectLines && len(text) > 0; i++ {
		line := text
		if end := bytes.IndexByte(text, '\n'); end >= 0 {
			line, text = text[:end], text[end+1:]
		} else {
			text = nil
		}
		if i == 0 && bytes.HasPrefix(line, []byte("!HDR\t")) {
			return true
		}
		for _, word := range []string{iifAccounts, iifCustomers, iifVendors, iifItems} {
			if bytes.HasPrefix(line, []byte("!"+word+"\t")) {
				return true
			}
		}
	}
	return false
}

// readIIF reads the lists of an IIF file. A text that is not IIF is a
// fileProblem(ProblemNoKind).
func readIIF(data []byte) (iifFile, error) {
	data = bytes.TrimPrefix(data, []byte(utf8BOM))
	// A NUL byte in text that is not UTF-8 is a binary file, as in readGrid.
	if !utf8.Valid(data) && bytes.IndexByte(data, 0) >= 0 {
		return iifFile{}, fileProblem(ProblemNotTable)
	}
	data = decodeText(data)
	if !isIIF(data) {
		return iifFile{}, fileProblem(ProblemNoKind)
	}
	file := iifFile{Lists: map[string]*iifList{}}
	var hdr *iifList
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		cells := splitIIFLine(line)
		word := cells[0]
		if name, isHeader := strings.CutPrefix(word, "!"); isHeader {
			readIIFHeader(&file, &hdr, name, cells[1:])
			continue
		}
		if word == "HDR" {
			readIIFHdr(&file, hdr, cells[1:])
			continue
		}
		list := file.Lists[word]
		if list == nil || !iifReadLists[word] {
			continue
		}
		width := len(list.Columns)
		row := Row{Number: i + 1, Cells: cells[1:]}
		for len(row.Cells) < width {
			row.Cells = append(row.Cells, "")
		}
		list.Rows = append(list.Rows, row)
	}
	return file, nil
}

// readIIFHeader notes a "!" line: the !HDR line is kept to read the HDR row,
// and a list the import reads gets its columns (the first header of a list
// wins).
func readIIFHeader(file *iifFile, hdr **iifList, name string, cells []string) {
	columns := make(map[string]int, len(cells))
	for i, c := range cells {
		key := strings.ToUpper(strings.TrimSpace(c))
		if _, dup := columns[key]; !dup {
			columns[key] = i
		}
	}
	switch {
	case name == "HDR":
		*hdr = &iifList{Columns: columns}
	case iifReadLists[name]:
		// The first header names the columns: QuickBooks writes one header per
		// list, so a repeat is ignored and later rows keep the first layout.
		if file.Lists[name] == nil {
			file.Lists[name] = &iifList{Columns: columns}
		}
	}
}

// readIIFHdr takes the product and the export day from the HDR row, by the
// names of the !HDR line.
func readIIFHdr(file *iifFile, hdr *iifList, cells []string) {
	if hdr == nil {
		return
	}
	row := Row{Cells: cells}
	file.Product = hdr.cell(row, "PROD")
	if day, err := time.Parse(time.DateOnly, hdr.cell(row, "DATE")); err == nil {
		file.ExportDay = day.Format(time.DateOnly)
	}
}

// splitIIFLine splits a line at its tabs, then unquotes each cell. The split
// comes first: a quoted cell holds no tab, and a name can hold one lone `"`
// (an inch mark), which a CSV reader would refuse.
func splitIIFLine(line string) []string {
	cells := strings.Split(line, "\t")
	for i, c := range cells {
		if len(c) >= 2 && strings.HasPrefix(c, `"`) && strings.HasSuffix(c, `"`) {
			cells[i] = strings.ReplaceAll(c[1:len(c)-1], `""`, `"`)
		}
	}
	return cells
}

// counts is the rows of accounts, customers, vendors and products, in this
// order, always four entries.
func (f iifFile) counts() []api.KindCount {
	rows := func(word string) int {
		if l := f.Lists[word]; l != nil {
			return len(l.Rows)
		}
		return 0
	}
	return []api.KindCount{
		{Kind: api.KindAccounts, Rows: rows(iifAccounts)},
		{Kind: api.KindCustomers, Rows: rows(iifCustomers)},
		{Kind: api.KindVendors, Rows: rows(iifVendors)},
		{Kind: api.KindProducts, Rows: rows(iifItems)},
	}
}

// mostRows is the row count of the longest list the import reads, for the
// limit of a file.
func (f iifFile) mostRows() int {
	most := 0
	for _, l := range f.Lists {
		most = max(most, len(l.Rows))
	}
	return most
}
