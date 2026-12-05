package qbo

import "tinycld.org/packages/books-quickbooks-import/api"

// desktopSignatures are the headings of the reports of QuickBooks Desktop, in
// the order they are tried; they come before the Online signatures. A Desktop
// report has no title rows and no heading over its first column.
var desktopSignatures = []signature{
	{kind: api.KindHistory, matches: func(s headingSet) bool {
		return s.any("Trans #") && s.any("Type") && s.any("Date") && s.any("Account") && s.any("Debit") && s.any("Credit")
	}},
	{kind: api.KindInventoryHistory, matches: func(s headingSet) bool {
		return s.any("Type") && s.any("Date") && s.any("Qty") && s.any("On Hand") && s.any("Asset Value") && !s.any("Trans #")
	}},
	// The A/R and A/P Aging Detail name the party in their Name column; the old
	// Open Invoices and Unpaid Bills (no Name), which are refused, follow.
	{kind: api.KindOpenInvoices, matches: func(s headingSet) bool {
		return s.any("Type") && s.any("Date") && s.any("Name") && s.any("Due Date") && s.any("Aging") && s.any("Open Balance") && s.any("Terms")
	}},
	{kind: api.KindUnpaidBills, matches: func(s headingSet) bool {
		return s.any("Type") && s.any("Date") && s.any("Name") && s.any("Due Date") && s.any("Aging") && s.any("Open Balance") && !s.any("Terms")
	}},
	{kind: api.KindOpenInvoices, old: ProblemOldOpenInvoices, matches: func(s headingSet) bool {
		return s.any("Type") && s.any("Date") && s.any("Due Date") && s.any("Aging") && s.any("Open Balance") && s.any("Terms")
	}},
	{kind: api.KindUnpaidBills, old: ProblemOldUnpaidBills, matches: func(s headingSet) bool {
		return s.any("Type") && s.any("Date") && s.any("Due Date") && s.any("Aging") && s.any("Open Balance") && !s.any("Terms")
	}},
	{kind: api.KindPurchaseOrders, matches: func(s headingSet) bool {
		return s.any("Num") && s.any("Name") && s.any("Qty") && s.any("Rcv'd") && s.any("Backordered")
	}},
	{kind: api.KindInventory, matches: func(s headingSet) bool {
		return s.any("On Hand") && s.any("Avg Cost") && s.any("Asset Value") && !s.any("Type")
	}},
	// The day above the header is checked by balancesDayAbove: the Online Trial
	// Balance has the same headings under its title rows.
	{kind: api.KindBalances, matches: func(s headingSet) bool {
		return len(s) == 2 && s.any("Debit") && s.any("Credit")
	}},
}

// desktopFields holds, for each Desktop kind, the heading of the column of
// each field. The field that reads the first column has no entry.
var desktopFields = map[string]map[string]string{
	api.KindBalances: {"debit": "Debit", "credit": "Credit"},
	api.KindHistory: {
		"date": "Date", "type": "Type", "number": "Num", "name": "Name", "description": "Memo",
		"account": "Account", "debit": "Debit", "credit": "Credit",
	},
	api.KindInventoryHistory: {
		"date": "Date", "type": "Type", "number": "Num", "name": "Name",
		"quantity": "Qty", "quantity_after": "On Hand", "value_after": "Asset Value",
	},
	api.KindOpenInvoices: {
		"date": "Date", "type": "Type", "number": "Num", "party": "Name", "terms": "Terms", "due_date": "Due Date", "open_balance": "Open Balance",
	},
	api.KindUnpaidBills: {
		"date": "Date", "type": "Type", "number": "Num", "party": "Name", "due_date": "Due Date", "open_balance": "Open Balance",
	},
	api.KindInventory: {
		"quantity": "On Hand", "value": "Asset Value",
	},
	api.KindPurchaseOrders: {
		"number": "Num", "date": "Date", "vendor": "Name", "open_quantity": "Backordered", "quantity": "Qty", "total": "Amount",
	},
}

// desktopFirstColumn is the field that reads the first column of each Desktop
// kind, the column that has no heading.
var desktopFirstColumn = map[string]string{
	api.KindBalances:         "account",
	api.KindInventory:        "name",
	api.KindPurchaseOrders:   "product",
	api.KindInventoryHistory: "product",
}

// matchesDesktop answers whether the row is the header row of the Desktop kind.
func matchesDesktop(grid [][]string, row int, sig signature) bool {
	if !sig.matches(newHeadingSet(grid[row])) {
		return false
	}
	return sig.kind != api.KindBalances || balancesDayAbove(grid, row)
}

// balancesDayAbove answers whether the row is the first of the file or the row
// above it holds exactly one non-blank cell that reads as a day.
func balancesDayAbove(grid [][]string, row int) bool {
	if row == 0 {
		return true
	}
	columns := nonBlankColumns(grid[row-1])
	if len(columns) != 1 {
		return false
	}
	_, ok := parseDesktopDay(grid[row-1][columns[0]])
	return ok
}

// desktopHeader finds the header row of a Desktop kind: the first of the first
// 20 rows that matches the kind's Desktop signature, else -1.
func desktopHeader(grid [][]string, kind Kind) int {
	for _, sig := range desktopSignatures {
		if sig.kind != kind.ID {
			continue
		}
		for i := 0; i < len(grid) && i < headerScanRows; i++ {
			if matchesDesktop(grid, i, sig) {
				return i
			}
		}
	}
	return -1
}

// isDesktopHeader answers whether the header row of a file is the Desktop
// header of the kind: a file the user set the kind of can still be an Online one.
func isDesktopHeader(grid [][]string, header int, kind Kind) bool {
	return header >= 0 && desktopHeader(grid, kind) == header
}

// detectDesktop finds the header row and the kind of a Desktop report, or -1.
func detectDesktop(grid [][]string) (int, Kind) {
	for i := 0; i < len(grid) && i < headerScanRows; i++ {
		for _, sig := range desktopSignatures {
			if matchesDesktop(grid, i, sig) {
				kind, _ := KindByID(sig.kind)
				return i, kind
			}
		}
	}
	return -1, Kind{}
}

// desktopMapping is the fixed mapping of a Desktop report: every field of the
// kind is a key, -1 for a field with no column.
func desktopMapping(headings []string, kind Kind) map[string]int {
	mapping := map[string]int{}
	for _, f := range kind.Fields {
		mapping[f.ID] = -1
		if f.ID == desktopFirstColumn[kind.ID] {
			mapping[f.ID] = 0
			continue
		}
		wanted := Fold(desktopFields[kind.ID][f.ID])
		if wanted == "" {
			continue
		}
		for column, heading := range headings {
			if column > 0 && Fold(heading) == wanted {
				mapping[f.ID] = column
				break
			}
		}
	}
	return mapping
}
