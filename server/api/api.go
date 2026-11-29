// Package api holds the request and response shapes of the QuickBooks import
// routes. The manifest's `payloads` field points the generator here, so the
// app's TypeScript types and the CLI read this one definition.
package api

// MaxFileBytes is the largest file the import reads (10 MB).
const MaxFileBytes = 10485760

// MaxDataRows is the most data rows one file may hold.
const MaxDataRows = 20000

// AcceptedExtensions is the accept list of the file picker.
const AcceptedExtensions = ".csv,.xlsx"

// ProblemTooBig is the problem of a file over MaxFileBytes. The app shows it
// before an upload too, so it reads the text from here.
const ProblemTooBig = "The file is over 10 MB."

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

// KindIncomeExpenses is the write group of the income and expenses entry,
// which is no file kind of its own.
const KindIncomeExpenses = "income-expenses"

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
	Kind   string     `json:"kind"`
	Fields []FieldDef `json:"fields"`
	// Headings are the cells of the header row, in column order.
	Headings []string `json:"headings"`
	// Mapping is field id → column index (0-based), -1 for no column.
	Mapping    map[string]int `json:"mapping"`
	DateFormat string         `json:"date_format"`
	RowCount   int            `json:"row_count"`
	// AsOf is the as-of day (YYYY-MM-DD) of a report's title, or "".
	AsOf    string `json:"as_of"`
	Problem string `json:"problem"`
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
	OpeningValue int64  `json:"opening_value"`
	AssetAccount string `json:"asset_account"`
}

// SnapshotOrder is one Books purchase order that an earlier import made.
type SnapshotOrder struct {
	Vendor string `json:"vendor"`
	Memo   string `json:"memo"`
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
	IncomeExpensesID     string `json:"income_expenses_id"`
	// IncomeExpensesStatus is draft or posted.
	IncomeExpensesStatus string `json:"income_expenses_status"`
	CloseDate            string `json:"close_date"`
	CostingMethod        string `json:"costing_method"`
	CostingLocked        bool   `json:"costing_locked"`
	// IncomeExpensesEntry is true when IncomeExpensesID is set.
	IncomeExpensesEntry bool            `json:"income_expenses_entry"`
	PurchaseOrders      []SnapshotOrder `json:"purchase_orders"`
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
	Snapshot          Snapshot   `json:"snapshot"`
}

// PlanRow is one data row of a file with its status.
type PlanRow struct {
	// Row is the 1-based row of the file.
	Row    int    `json:"row"`
	Name   string `json:"name"`
	Detail string `json:"detail"`
	Status string `json:"status"`
	Reason string `json:"reason"`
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
}
