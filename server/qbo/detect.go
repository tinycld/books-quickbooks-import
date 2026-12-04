package qbo

import "tinycld.org/packages/books-quickbooks-import/api"

// headerScanRows is how many rows from the top the header row may be in.
const headerScanRows = 20

// headingLists holds, for each kind and field, the headings QuickBooks
// Online writes for the field, compared after Fold.
var headingLists = map[string]map[string][]string{
	"accounts": {
		"name":        {"Account Name", "Full name", "Account"},
		"type":        {"Type", "Account type"},
		"detail_type": {"Detail type", "Detail Type"},
		"number":      {"Number", "Account #", "Account number"},
		"description": {"Description"},
	},
	"customers": {
		"name":    {"Name", "Customer", "Customer full name", "Display name"},
		"company": {"Company name", "Company"},
		"email":   {"Email"},
		"phone":   {"Phone", "Phone Numbers"},
		"terms":   {"Terms"},
		"street":  {"Street Address", "Billing address", "Bill street"},
		"city":    {"City"},
		"state":   {"State"},
		"zip":     {"Zip", "ZIP code"},
		"country": {"Country"},
	},
	"vendors": {
		"name":           {"Vendor", "Vendor name", "Display name"},
		"company":        {"Company name", "Company"},
		"email":          {"Email"},
		"phone":          {"Phone", "Phone Numbers"},
		"terms":          {"Terms"},
		"tax_id":         {"Tax ID", "Business ID No. / Social Security No."},
		"is_1099":        {"1099 Tracking", "Track 1099"},
		"account_number": {"Account No.", "Account number"},
		"street":         {"Street Address", "Billing address", "Bill street"},
		"city":           {"City"},
		"state":          {"State"},
		"zip":            {"Zip", "ZIP code"},
		"country":        {"Country"},
	},
	"products": {
		"name":              {"Product/Service Name", "Product/Service", "Name"},
		"type":              {"Item type", "Type"},
		"sku":               {"SKU"},
		"sales_price":       {"Price", "Sales price / rate", "Sales Price"},
		"purchase_cost":     {"Cost", "Purchase cost"},
		"income_account":    {"Income Account"},
		"expense_account":   {"Expense Account"},
		"inventory_account": {"Inventory asset account", "Inventory Asset Account"},
		"quantity":          {"Quantity on hand", "Qty On Hand"},
	},
	"inventory": {
		// The Inventory Valuation Summary leaves the item column without a
		// heading: suggestMapping takes the blank column before SKU first.
		"name":     {"Product/Service", "Item"},
		"quantity": {"Qty", "Quantity"},
		"value":    {"Asset Value"},
	},
	"balances": {
		"account": {"Account Name", "Account"},
		"debit":   {"Debit"},
		"credit":  {"Credit"},
	},
	"history": {
		"date":        {"Transaction date", "Date"},
		"type":        {"Transaction type"},
		"number":      {"Num", "No."},
		"name":        {"Name"},
		"description": {"Description", "Memo/Description"},
		"account":     {"Account Name", "Account", "Account full name"},
		"debit":       {"Debit"},
		"credit":      {"Credit"},
	},
	"inventory-history": {
		"date":           {"Transaction date", "Date"},
		"product":        {"Product/Service", "Product/Service full name"},
		"type":           {"Transaction type"},
		"number":         {"Num", "No."},
		"name":           {"Name"},
		"quantity":       {"Qty", "Quantity"},
		"value":          {"Inventory cost"},
		"quantity_after": {"Qty on hand"},
		"value_after":    {"Asset value"},
	},
	"open-invoices": {
		"date":         {"Date", "Transaction date"},
		"type":         {"Transaction type"},
		"number":       {"Num", "No."},
		"party":        {"Customer full name"},
		"terms":        {"Term", "Terms"},
		"due_date":     {"Due date"},
		"amount":       {"Amount"},
		"open_balance": {"Open balance"},
	},
	"unpaid-bills": {
		"date":         {"Date", "Transaction date"},
		"type":         {"Transaction type"},
		"number":       {"Num", "No."},
		"party":        {"Vendor display name"},
		"due_date":     {"Due date"},
		"amount":       {"Amount"},
		"open_balance": {"Open balance"},
	},
	"purchase-orders": {
		"date":          {"Transaction date", "Date"},
		"number":        {"Num", "No."},
		"vendor":        {"Vendor display name", "Vendor"},
		"product":       {"Product/Service", "Product/Service full name"},
		"open_quantity": {"Backordered quantity", "Open quantity", "Backordered Qty"},
		"rate":          {"Rate"},
		"quantity":      {"Quantity", "Qty"},
		"total":         {"Total amount", "Amount"},
	},
}

// headingSet is the folded non-blank headings of a row.
type headingSet map[string]bool

func newHeadingSet(cells []string) headingSet {
	set := headingSet{}
	for _, c := range cells {
		if f := Fold(c); f != "" {
			set[f] = true
		}
	}
	return set
}

// any answers whether the row has one of the headings.
func (s headingSet) any(headings ...string) bool {
	for _, h := range headings {
		if s[Fold(h)] {
			return true
		}
	}
	return false
}

// signature is the set of headings that only one kind has together.
type signature struct {
	kind    string
	matches func(headingSet) bool
	// old is the problem of a layout that is refused, not read (spec 3.3.10),
	// or "".
	old string
}

// signatures is in the order they are tried. Open purchase orders come
// before vendors, because an order report may head its vendor column
// "Vendor", the vendors list's own heading. The four history reports come
// first: the Inventory Valuation Detail has the Qty and Asset value headings of
// the Inventory Valuation Summary, and the Journal the Debit and Credit of the
// Trial Balance.
var signatures = []signature{
	{kind: "history", matches: func(s headingSet) bool {
		return s.any("Transaction type") && s.any("Account Name", "Account", "Account full name") && s.any("Debit") && s.any("Credit")
	}},
	{kind: "inventory-history", matches: func(s headingSet) bool {
		return s.any("Transaction type") && s.any("Qty", "Quantity") && s.any("Inventory cost")
	}},
	// The Aging Detail reports name their side by the party column; they come
	// before the old layouts, which an A/R aging file with Past due and Amount
	// columns would match as Unpaid Bills.
	{kind: "unpaid-bills", matches: func(s headingSet) bool {
		return s.any("Transaction type") && s.any("Vendor display name") && s.any("Open balance")
	}},
	{kind: "open-invoices", matches: func(s headingSet) bool {
		return s.any("Transaction type") && s.any("Customer full name") && s.any("Open balance")
	}},
	// The old Unpaid Bills and Open Invoices reports, which are refused. Past due
	// is an optional column of Open Invoices too: Unpaid Bills also needs its
	// Amount column and the absence of Open Invoices' Term column.
	{kind: "unpaid-bills", old: ProblemOldUnpaidBills, matches: func(s headingSet) bool {
		return s.any("Transaction type") && s.any("Open balance") && s.any("Due date") && s.any("Past due") &&
			s.any("Amount") && !s.any("Term", "Terms")
	}},
	{kind: "open-invoices", old: ProblemOldOpenInvoices, matches: func(s headingSet) bool {
		return s.any("Transaction type") && s.any("Open balance") && s.any("Due date")
	}},
	{kind: "purchase-orders", matches: func(s headingSet) bool {
		return s.any("Num") && s.any("Vendor display name", "Vendor") && s.any("Product/Service")
	}},
	{kind: "accounts", matches: func(s headingSet) bool {
		// Type is not part of it: a file without its Type column is still an
		// account list, and the Map step shows the required field unmapped.
		return s.any("Account Name", "Account") && s.any("Detail type", "Total balance")
	}},
	{kind: "customers", matches: func(s headingSet) bool {
		return s.any("Name", "Customer") && s.any("Open Balance") && !s.any("1099 Tracking") && !s.any("Vendor")
	}},
	{kind: "vendors", matches: func(s headingSet) bool {
		return s.any("Vendor") || (s.any("Name") && s.any("1099 Tracking"))
	}},
	{kind: "products", matches: func(s headingSet) bool {
		return s.any("Product/Service Name") || (s.any("Item type") && s.any("Income Account"))
	}},
	{kind: "inventory", matches: func(s headingSet) bool {
		return s.any("Qty") && s.any("Asset Value")
	}},
	{kind: "balances", matches: func(s headingSet) bool {
		return s.any("Debit") && s.any("Credit") && len(s) <= 4
	}},
}

// oldLayout answers the problem, the kind and the source of a header row of an
// old Open Invoices or Unpaid Bills layout (spec 3.3.10), or "" when the row is
// no such header. The first signature the row matches, Desktop first, decides:
// an Aging Detail header matches its own signature before the old one.
func oldLayout(row []string) (problem, kind, source string) {
	set := newHeadingSet(row)
	for _, list := range []struct {
		signatures []signature
		source     string
	}{{desktopSignatures, api.SourceDesktop}, {signatures, api.SourceOnline}} {
		for _, sig := range list.signatures {
			if sig.matches(set) {
				if sig.old == "" {
					return "", "", ""
				}
				return sig.old, sig.kind, list.source
			}
		}
	}
	return "", "", ""
}

// signatureOf matches a row that one of the kind's signatures matches.
func signatureOf(kind string) func(headingSet) bool {
	return func(s headingSet) bool {
		for _, sig := range signatures {
			if sig.kind == kind && sig.matches(s) {
				return true
			}
		}
		return false
	}
}

// detect finds the header row of an unnamed file: the first of the first 20
// rows that matches the signature of a kind. It answers the row index and
// the kind, or -1 when no row matches.
func detect(grid [][]string) (int, Kind) {
	if header, kind := detectDesktop(grid); header >= 0 {
		return header, kind
	}
	for i := 0; i < len(grid) && i < headerScanRows; i++ {
		set := newHeadingSet(grid[i])
		for _, sig := range signatures {
			if sig.matches(set) {
				kind, _ := KindByID(sig.kind)
				return i, kind
			}
		}
	}
	return -1, Kind{}
}

// headerRowOf finds the header row of a file whose kind is known: the first
// of the first 20 rows that matches the kind's signature, else the first of
// them with two or more non-blank cells (a file the user set the kind of).
func headerRowOf(grid [][]string, kind Kind) int {
	if header := desktopHeader(grid, kind); header >= 0 {
		return header
	}
	matches := signatureOf(kind.ID)
	for i := 0; i < len(grid) && i < headerScanRows; i++ {
		if matches(newHeadingSet(grid[i])) {
			return i
		}
	}
	for i := 0; i < len(grid) && i < headerScanRows; i++ {
		if len(newHeadingSet(grid[i])) >= 2 {
			return i
		}
	}
	return -1
}

// suggestMapping takes for each field, in the kind's order, the first column
// whose heading is in the field's list and that no earlier field took.
func suggestMapping(headings []string, kind Kind) map[string]int {
	lists := headingLists[kind.ID]
	used := map[int]bool{}
	mapping := map[string]int{}
	for _, f := range kind.Fields {
		mapping[f.ID] = -1
	}
	if kind.ID == "inventory" {
		if column := blankBeforeSKU(headings); column >= 0 {
			mapping["name"] = column
			used[column] = true
		}
	}
	for _, f := range kind.Fields {
		if mapping[f.ID] >= 0 {
			continue
		}
		wanted := newHeadingSet(lists[f.ID])
		for column, heading := range headings {
			if !used[column] && wanted[Fold(heading)] {
				mapping[f.ID] = column
				used[column] = true
				break
			}
		}
	}
	return mapping
}

// blankBeforeSKU answers the column before the SKU heading when its heading
// is blank, else -1.
func blankBeforeSKU(headings []string) int {
	for column, heading := range headings {
		if Fold(heading) == "sku" && column > 0 && Fold(headings[column-1]) == "" {
			return column - 1
		}
	}
	return -1
}
