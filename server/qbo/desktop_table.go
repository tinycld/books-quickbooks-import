package qbo

import (
	"strings"
	"time"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// desktopCutRows is how many rows below the header QuickBooks Desktop writes
// to a CSV file before it stops, with no total row and no warning.
const desktopCutRows = 32768

// desktopDayLayouts are the forms of a day in a Desktop report. Go reads a
// two-digit year 69 to 99 as 19xx and 00 to 68 as 20xx.
var desktopDayLayouts = []string{"Jan 2, 06", "Jan 2, 2006", "January 2, 2006", "2006-01-02"}

// parseDesktopDay reads a day of a Desktop report as YYYY-MM-DD.
func parseDesktopDay(text string) (string, bool) {
	s := strings.TrimSpace(text)
	for _, layout := range desktopDayLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return isoOf(t.Year(), int(t.Month()), t.Day())
		}
	}
	return "", false
}

// desktopCut answers whether a Desktop report was cut at the row limit: its
// last row is 32,768 or more rows below the header and is not a TOTAL row.
func desktopCut(grid [][]string, header int, kind Kind) bool {
	last := len(grid) - 1
	for last > header && len(nonBlankColumns(grid[last])) == 0 {
		last--
	}
	// Spec 3.4: the cut falls at "32,768 rows below the header", so the header
	// row itself is not counted.
	if last-header < desktopCutRows {
		return false
	}
	if Fold(grid[last][0]) == "total" {
		return false
	}
	// A Journal also ends complete at the total row of its last transaction.
	if kind.ID == api.KindHistory {
		mapping := desktopMapping(headingsOf(grid[header]), kind)
		return !desktopJournalTotal(grid[last], desktopTransColumn(grid[header]), mapping)
	}
	return true
}

// desktopTransColumn is the column of the Trans # heading, or -1.
func desktopTransColumn(headings []string) int {
	for column, heading := range headings {
		if Fold(heading) == "trans #" {
			return column
		}
	}
	return -1
}

// desktopJournalTotal answers whether a row of a Journal is the total row of a
// transaction: no Trans #, no account, no name, and an amount. The reader and
// the cut rule both use it.
func desktopJournalTotal(cells []string, transColumn int, mapping map[string]int) bool {
	cellOf := func(column int) string {
		if column < 0 || column >= len(cells) {
			return ""
		}
		return strings.TrimSpace(cells[column])
	}
	field := func(name string) string { return cellOf(mapping[name]) }
	return cellOf(transColumn) == "" && field("account") == "" && field("name") == "" &&
		(field("debit") != "" || field("credit") != "")
}

// desktopGroupKinds are the reports that put group rows above their rows.
var desktopGroupKinds = map[string]bool{
	api.KindInventory: true, api.KindPurchaseOrders: true, api.KindInventoryHistory: true,
	api.KindOpenInvoices: true, api.KindUnpaidBills: true,
}

// desktopItemKinds are the reports whose outermost group is the item type
// ("Inventory", "Assembly"), which is no part of an item's name.
var desktopItemKinds = map[string]bool{api.KindInventory: true, api.KindPurchaseOrders: true, api.KindInventoryHistory: true}

// desktopGroupFill are the reports whose first-column field reads the row's
// innermost group when the row's own first cell is blank.
var desktopGroupFill = map[string]bool{api.KindPurchaseOrders: true, api.KindInventoryHistory: true}

// desktopTable builds the table under the header row of a Desktop report.
func desktopTable(grid [][]string, header int, kind Kind) (Table, map[string]int) {
	headings := headingsOf(grid[header])
	mapping := desktopMapping(headings, kind)
	table := Table{Headings: headings, Source: api.SourceDesktop}
	if kind.ID == api.KindBalances && header > 0 {
		table.AsOf, _ = parseDesktopDay(firstNonBlank(grid[header-1]))
	}
	if kind.ID == api.KindHistory {
		table.Rows = desktopJournalRows(grid, header, mapping)
		return table, mapping
	}
	width := len(grid[header])
	var open []string
	for i := header + 1; i < len(grid); i++ {
		cells := grid[i]
		if len(nonBlankColumns(cells)) == 0 {
			continue
		}
		first := cells[0]
		if closed, ok := closeDesktopGroups(open, first); ok {
			open = closed
			continue
		}
		if desktopGroupKinds[kind.ID] && first != "" && desktopGroupRow(cells, kind, mapping) {
			open = append(open, first)
			continue
		}
		row := Row{Number: i + 1, Cells: append([]string{}, padded(cells, width)...)}
		path := open
		if desktopItemKinds[kind.ID] && len(open) > 0 {
			path = open[1:]
		}
		if len(path) > 0 {
			row.Group = append([]string{}, path...)
			if desktopGroupFill[kind.ID] && first == "" {
				row.Cells[0] = row.Group[len(row.Group)-1]
			}
		}
		table.Rows = append(table.Rows, row)
	}
	return table, mapping
}

// desktopJournalRows reads a Journal: a row with a Trans # starts a transaction
// and is its first line; the rows below it, down to the next Trans #, belong to
// it. The total row of a transaction and the TOTAL row are no rows. Each row
// carries its transaction id as its group.
func desktopJournalRows(grid [][]string, header int, mapping map[string]int) []Row {
	width := len(grid[header])
	transColumn := desktopTransColumn(grid[header])
	var rows []Row
	id := ""
	for i := header + 1; i < len(grid); i++ {
		cells := grid[i]
		if len(nonBlankColumns(cells)) == 0 {
			continue
		}
		trans := ""
		if transColumn >= 0 && transColumn < len(cells) {
			trans = cells[transColumn]
		}
		switch {
		case Fold(trans) == "total":
			continue
		case desktopJournalTotal(cells, transColumn, mapping):
			continue
		case trans != "":
			id = trans
		}
		row := Row{Number: i + 1, Cells: append([]string{}, padded(cells, width)...)}
		if id != "" {
			row.Group = []string{id}
		}
		rows = append(rows, row)
	}
	return rows
}

// closeDesktopGroups answers the open groups after a total row, and whether the
// row is one: TOTAL closes all; "Total <group>" closes the innermost open group
// of that name and the groups inside it. A row whose text after "Total " names
// no open group is no total row ("Total Station" is an item).
func closeDesktopGroups(open []string, first string) ([]string, bool) {
	folded := Fold(first)
	if folded == "total" {
		return nil, true
	}
	name, found := strings.CutPrefix(folded, "total ")
	if !found {
		return open, false
	}
	for level := len(open) - 1; level >= 0; level-- {
		if Fold(open[level]) == name {
			return open[:level], true
		}
	}
	return open, false
}

// desktopGroupRow answers whether the row has text in the first column and
// every mapped required field of another column blank: it only heads the rows
// of a group.
func desktopGroupRow(cells []string, kind Kind, mapping map[string]int) bool {
	checked := false
	for _, f := range kind.Fields {
		column := mapping[f.ID]
		if !f.Required || column <= 0 {
			continue
		}
		checked = true
		if column < len(cells) && cells[column] != "" {
			return false
		}
	}
	return checked
}
