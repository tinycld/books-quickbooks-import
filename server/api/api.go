// Package api holds the request and response shapes of the QuickBooks import
// routes. The manifest's `payloads` field points the generator here, so the
// app's TypeScript types and the CLI read this one definition.
package api

// MaxFileBytes is the largest file the import reads (10 MB).
const MaxFileBytes = 10485760

// MaxDataRows is the most data rows one file may hold.
const MaxDataRows = 20000

// AcceptedExtensions is the accept list of the file picker: the formats of
// both sources. OnlineExtensions are those of QuickBooks Online alone.
const (
	AcceptedExtensions = ".csv,.xlsx,.xls,.iif"
	OnlineExtensions   = ".csv,.xlsx,.xls"
)

// MaxJournalFiles is the most Journal files one plan reads.
const MaxJournalFiles = 12

// ProblemTooBig is the problem of a file over MaxFileBytes. The app shows it
// before an upload too, so it reads the text from here.
const ProblemTooBig = "The file is over 10 MB."

// The source of a file: the product that wrote it.
const (
	SourceOnline  = "quickbooks-online"
	SourceDesktop = "quickbooks-desktop"
)

// The status of a plan row.
const (
	StatusReady   = "ready"
	StatusSkipped = "skipped"
	StatusError   = "error"
)

// The operation of a record write.
const (
	OpCreate = "create"
	OpUpdate = "update"
)

// The routes of the import. The server binds them, and the app and the
// command line call them.
const (
	InspectPath = "/api/books-quickbooks-import/inspect"
	PlanPath    = "/api/books-quickbooks-import/plan"
)

// The memo texts of the records an import makes. The plan writes them, and
// the snapshot finds an earlier import's records by them.
const (
	// MemoIncomeExpensesPrefix is the memo of the income and expenses entry,
	// before its date.
	MemoIncomeExpensesPrefix = "QuickBooks import: income and expenses through "
	// MemoOrderPrefix is the memo of an imported purchase order, before its
	// QuickBooks order number.
	MemoOrderPrefix = "QuickBooks PO "
	// MemoHistoryMarker starts the tail of the memo of a record of a full
	// history: "[QB 131]", "[QB 131 open stock]". The text after it is
	// QuickBooks' id of the transaction, then the flags.
	MemoHistoryMarker = "[QB "
)

// The names of the clearing accounts a full history import makes. The journal
// entry of a transaction and its adjustment, invoice or bill each post one
// side to a clearing account, so each has a balance of 0 when the files agree.
const (
	ClearingInventoryName = "QuickBooks inventory clearing"
	ClearingInvoicesName  = "QuickBooks open invoices clearing"
	ClearingBillsName     = "QuickBooks unpaid bills clearing"
)

// OpenBalanceProductName is the Service product of the line of an imported
// open invoice. Its income account is the open invoices clearing account.
const OpenBalanceProductName = "QuickBooks open balance"

// KindIncomeExpenses is the write group of the income and expenses entry,
// which is no file kind of its own.
const KindIncomeExpenses = "income-expenses"

// KindIncomeExpensesName is the name of the income and expenses group on the
// screen and in the command line's output.
const KindIncomeExpensesName = "Income and expenses"

// The ids of the seven kinds of file. Kinds lists them in order.
const (
	KindAccounts       = "accounts"
	KindCustomers      = "customers"
	KindVendors        = "vendors"
	KindProducts       = "products"
	KindInventory      = "inventory"
	KindBalances       = "balances"
	KindPurchaseOrders = "purchase-orders"
)

// The name of each kind on the screen and in the command line's output.
const (
	KindAccountsName       = "Chart of accounts"
	KindCustomersName      = "Customers"
	KindVendorsName        = "Vendors"
	KindProductsName       = "Products and services"
	KindInventoryName      = "Inventory value"
	KindBalancesName       = "Opening balances"
	KindPurchaseOrdersName = "Open purchase orders"
)

// The QuickBooks Online export of each kind, which the app shows as the
// source of its file.
const (
	KindAccountsExport       = "Account List report"
	KindCustomersExport      = "Customers list, Export to Excel"
	KindVendorsExport        = "Vendors list, Export to Excel"
	KindProductsExport       = "Products and Services list, Export to Excel"
	KindInventoryExport      = "Inventory Valuation Summary report, as of the starting date"
	KindBalancesExport       = "Trial Balance report, as of the starting date"
	KindPurchaseOrdersExport = "Open Purchase Order Detail report"
)

// Kinds are the seven kinds, in the order of the spec's Terms table, which is
// the order of the app and of the command line. server/qbo adds the fields of
// each; the CLI checks the kind ids of its input against this list.
var Kinds = []struct{ ID, Name string }{
	{KindAccounts, KindAccountsName},
	{KindCustomers, KindCustomersName},
	{KindVendors, KindVendorsName},
	{KindProducts, KindProductsName},
	{KindInventory, KindInventoryName},
	{KindBalances, KindBalancesName},
	{KindPurchaseOrders, KindPurchaseOrdersName},
}

// The ids of the four kinds of file of a full history. HistoryKinds lists them
// in order. They come after the seven kinds of a cutover.
const (
	KindHistory          = "history"
	KindInventoryHistory = "inventory-history"
	KindOpenInvoices     = "open-invoices"
	KindUnpaidBills      = "unpaid-bills"
)

// The name of each history kind on the screen and in the command line's output.
const (
	KindHistoryName          = "History"
	KindInventoryHistoryName = "Inventory history"
	KindOpenInvoicesName     = "A/R Aging Detail"
	KindUnpaidBillsName      = "A/P Aging Detail"
)

// The QuickBooks Online export of each history kind.
const (
	KindHistoryExport          = "Journal report, All Dates"
	KindInventoryHistoryExport = "Inventory Valuation Detail report, All Dates"
	KindOpenInvoicesExport     = "A/R Aging Detail report, as of the starting date"
	KindUnpaidBillsExport      = "A/P Aging Detail report, as of the starting date"
)

// HistoryKinds are the four kinds of a full history, in the order of the
// full history design's Terms table. A plan reads them only with History on.
var HistoryKinds = []struct{ ID, Name string }{
	{KindHistory, KindHistoryName},
	{KindInventoryHistory, KindInventoryHistoryName},
	{KindOpenInvoices, KindOpenInvoicesName},
	{KindUnpaidBills, KindUnpaidBillsName},
}

// KindLists is the kind of a QuickBooks Desktop IIF lists file. It is no row
// of Kinds: the file fills the kinds accounts, customers, vendors and products.
const (
	KindLists       = "lists"
	KindListsName   = "Lists"
	KindListsExport = "File → Utilities → Export → Lists to IIF Files"
)

// The QuickBooks Desktop export of each kind that has none of the Online
// export's text (KindListsExport is the Desktop export of the four lists).
const (
	KindInventoryDesktopExport        = "Inventory Valuation Summary report, as of the starting date"
	KindBalancesDesktopExport         = "Trial Balance report, as of the starting date, accrual basis"
	KindPurchaseOrdersDesktopExport   = "Open Purchase Orders Detail report, all dates"
	KindHistoryDesktopExport          = "Journal report, from the history start through the starting date, in one file or more"
	KindInventoryHistoryDesktopExport = "Inventory Valuation Detail report, all dates"
	KindOpenInvoicesDesktopExport     = "A/R Aging Detail report, as of the starting date"
	KindUnpaidBillsDesktopExport      = "A/P Aging Detail report, as of the starting date"
)

// DesktopKinds are the Desktop cutover kinds, in the order of the spec. The
// history kinds of a Desktop run are HistoryKinds, as for Online.
var DesktopKinds = []string{KindLists, KindInventory, KindBalances, KindPurchaseOrders}

// The date formats of a date column. DateFormats lists them.
const (
	FormatMDY = "M/D/YYYY"
	FormatDMY = "D/M/YYYY"
	FormatISO = "YYYY-MM-DD"
)

// DateFormats are the date formats a file may have.
var DateFormats = []string{FormatMDY, FormatDMY, FormatISO}

// FieldDef is one field of a kind that a column maps to.
type FieldDef struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
	IsDate   bool   `json:"is_date"`
}

// InspectResponse is the answer of the inspect route for one file.
type InspectResponse struct {
	Name   string     `json:"name"`
	Source string     `json:"source"` // SourceOnline or SourceDesktop, or "" for a file of no kind.
	Kind   string     `json:"kind"`
	Fields []FieldDef `json:"fields"`
	// Headings are the cells of the header row, in column order.
	Headings []string `json:"headings"`
	// Mapping is field id → column index (0-based), -1 for no column.
	Mapping    map[string]int `json:"mapping"`
	DateFormat string         `json:"date_format"`
	RowCount   int            `json:"row_count"`
	// AsOf is the as-of day (YYYY-MM-DD) of a report's title, or "".
	AsOf string `json:"as_of"`
	// FirstDate and LastDate (YYYY-MM-DD) are the first and the last transaction
	// day of a Journal file, or "" for a file of another kind or with no dated
	// transaction.
	FirstDate string `json:"first_date"`
	LastDate  string `json:"last_date"`
	// Lists is the count of rows of each list of a lists file (an empty slice
	// for any other file).
	Lists   []KindCount `json:"lists"`
	Problem string      `json:"problem"`
	// Refused is true when the file cannot be used at all.
	Refused bool `json:"refused"`
}

// SnapshotAccount is one Books account of the snapshot.
type SnapshotAccount struct {
	ID         string `json:"id"`
	Number     string `json:"number"`
	FullName   string `json:"full_name"`
	Type       string `json:"type"`
	DetailType string `json:"detail_type"`
	Inactive   bool   `json:"inactive"`
	Parent     string `json:"parent"`
}

// SnapshotCustomer is one Books customer of the snapshot.
type SnapshotCustomer struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Parent      string `json:"parent"`
	// Inactive is true for a customer that Books refuses on a journal line.
	Inactive bool `json:"inactive"`
}

// SnapshotVendor is one Books vendor of the snapshot.
type SnapshotVendor struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	// Inactive is true for a vendor that Books refuses on a purchase order.
	Inactive bool `json:"inactive"`
}

// SnapshotProduct is one Books product of the snapshot.
type SnapshotProduct struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Inactive bool   `json:"inactive"`
	// OpeningValue is the opening value in cents of an Inventory item, which
	// Books posted to AssetAccount against Opening Balance Equity.
	OpeningValue int64 `json:"opening_value"`
	// OpeningQuantity is the opening quantity in units, as Books stores it.
	OpeningQuantity float64 `json:"opening_quantity"`
	AssetAccount    string  `json:"asset_account"`
}

// SnapshotOrder is one Books purchase order that an earlier import made.
type SnapshotOrder struct {
	Vendor string `json:"vendor"`
	Memo   string `json:"memo"`
}

// HistoryEntryRef is one Books record that an earlier full history import
// made: its memo holds MemoHistoryMarker.
type HistoryEntryRef struct {
	ID string `json:"id"`
	// Number is the Books number of a posted record, "" for a draft.
	Number string `json:"number"`
	Memo   string `json:"memo"`
	// Status is draft or posted.
	Status string `json:"status"`
}

// HistoryLineRef is one line with a customer or a vendor of a history entry
// (a HistoryEntryRef of the journal entries). The json names are the
// PocketBase field names, so a row of books_journal_lines decodes into it.
// Debit and Credit are cents.
type HistoryLineRef struct {
	ID       string `json:"id"`
	Entry    string `json:"entry"`
	Position int    `json:"position"`
	Account  string `json:"account"`
	Customer string `json:"customer"`
	Vendor   string `json:"vendor"`
	Debit    int64  `json:"debit"`
	Credit   int64  `json:"credit"`
	// Settles is the id of the line this line settles, or "".
	Settles string `json:"settles"`
}

// OpeningLine is one line of the opening balance entry of Books: the Books
// account id and the cents of the line.
type OpeningLine struct {
	Account string `json:"account"`
	Debit   int64  `json:"debit"`
	Credit  int64  `json:"credit"`
}

// Snapshot is what the client reads from Books and sends with the files.
type Snapshot struct {
	Accounts           []SnapshotAccount  `json:"accounts"`
	Customers          []SnapshotCustomer `json:"customers"`
	Vendors            []SnapshotVendor   `json:"vendors"`
	Products           []SnapshotProduct  `json:"products"`
	OpeningBalanceDate string             `json:"opening_balance_date"`
	OpeningBalanceID   string             `json:"opening_balance_id"`
	// OpeningBalanceStatus is draft or posted.
	OpeningBalanceStatus string `json:"opening_balance_status"`
	OpeningBalanceMemo   string `json:"opening_balance_memo"`
	// OpeningBalanceLines are the lines of the opening balance entry; [] when
	// there is no entry.
	OpeningBalanceLines []OpeningLine `json:"opening_balance_lines"`
	IncomeExpensesID    string        `json:"income_expenses_id"`
	// IncomeExpensesStatus is draft or posted.
	IncomeExpensesStatus string `json:"income_expenses_status"`
	CloseDate            string `json:"close_date"`
	CostingMethod        string `json:"costing_method"`
	CostingLocked        bool   `json:"costing_locked"`
	// IncomeExpensesEntry is true when IncomeExpensesID is set.
	IncomeExpensesEntry bool            `json:"income_expenses_entry"`
	PurchaseOrders      []SnapshotOrder `json:"purchase_orders"`
	// HistoryEntries are the manual journal entries that are not void and
	// whose memo holds MemoHistoryMarker.
	HistoryEntries []HistoryEntryRef `json:"history_entries"`
	// HistoryAdjustments are the inventory adjustments that are not void and
	// whose memo holds MemoHistoryMarker.
	HistoryAdjustments []HistoryEntryRef `json:"history_adjustments"`
	// HistoryInvoices and HistoryBills are the invoices and the bills that
	// are not void and whose memo holds MemoHistoryMarker.
	HistoryInvoices []HistoryEntryRef `json:"history_invoices"`
	HistoryBills    []HistoryEntryRef `json:"history_bills"`
	// HistoryLines are the lines with a customer or a vendor of the
	// HistoryEntries.
	HistoryLines []HistoryLineRef `json:"history_lines"`
	// HistoryReversed are the ids of the HistoryEntries that a posted entry
	// reverses, each one time.
	HistoryReversed []string `json:"history_reversed"`
	// FiscalYearStartMonth is the first month of the fiscal year of Books, 1
	// to 12; 0 or another value reads as 1.
	FiscalYearStartMonth int `json:"fiscal_year_start_month"`
}

// PlanFile is the mapping of one uploaded file of a plan request.
type PlanFile struct {
	Kind string `json:"kind"`
	// Part is the name of the multipart part that holds the file.
	Part       string         `json:"part"`
	Mapping    map[string]int `json:"mapping"`
	DateFormat string         `json:"date_format"`
}

// PlanRequest is the JSON part of the plan route.
type PlanRequest struct {
	Date              string     `json:"date"`
	Files             []PlanFile `json:"files"`
	IncomeAndExpenses bool       `json:"income_and_expenses"`
	// History is the "Include history" choice: the plan reads the four
	// history kinds and brings every transaction through the starting date.
	History bool `json:"history"`
	// HistoryStart is the first day of the history, YYYY-MM-DD. It is read
	// only with History on.
	HistoryStart string   `json:"history_start"`
	Snapshot     Snapshot `json:"snapshot"`
}

// PlanRow is one data row of a file with its status.
type PlanRow struct {
	// Row is the 1-based row of the file.
	Row    int    `json:"row"`
	Name   string `json:"name"`
	Detail string `json:"detail"`
	Status string `json:"status"`
	Reason string `json:"reason"`
	// File is the name of the row's file when its kind has more than one
	// file, else "".
	File string `json:"file,omitempty"`
}

// PlanKind is the rows and the counts of one kind.
type PlanKind struct {
	Kind    string    `json:"kind"`
	Ready   int       `json:"ready"`
	Skipped int       `json:"skipped"`
	Errors  int       `json:"errors"`
	Rows    []PlanRow `json:"rows"`
}

// KindCount is a count of rows of one kind.
type KindCount struct {
	Kind string `json:"kind"`
	Rows int    `json:"rows"`
}

// RecordWrite is one record write of the plan.
type RecordWrite struct {
	Op         string `json:"op"`
	Collection string `json:"collection"`
	ID         string `json:"id"`
	// Body is the JSON object of the record, as text.
	Body string `json:"body"`
	Row  int    `json:"row"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// WriteGroup is the writes of one transaction, and the rows they finish.
type WriteGroup struct {
	Kind   string        `json:"kind"`
	Done   []KindCount   `json:"done"`
	Writes []RecordWrite `json:"writes"`
}

// PlanResponse is the answer of the plan route.
type PlanResponse struct {
	Kinds             []PlanKind   `json:"kinds"`
	Notes             []string     `json:"notes"`
	HasIncomeExpenses bool         `json:"has_income_expenses"`
	ReadyTotal        int          `json:"ready_total"`
	RunTotals         []KindCount  `json:"run_totals"`
	Writes            []WriteGroup `json:"writes"`
	// JournalFiles is the Journal files in the joined order, and JournalGaps
	// the times with no transaction that the user confirms. Both are there
	// only with Include history on and a Journal file.
	JournalFiles []JournalFile `json:"journal_files,omitempty"`
	JournalGaps  []JournalGap  `json:"journal_gaps,omitempty"`
}

// JournalFile is one Journal file of a plan: its name, the first and the last
// day of its transactions ("" for none), and its count of data rows.
type JournalFile struct {
	File  string `json:"file"`
	First string `json:"first"`
	Last  string `json:"last"`
	Rows  int    `json:"rows"`
}

// JournalGap is a time of more than 31 days with no transaction, from From
// through To, and the warning text of it.
type JournalGap struct {
	From string `json:"from"`
	To   string `json:"to"`
	Text string `json:"text"`
}
