package qbo

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// File is one uploaded file of a plan, with its kind and its mapping.
type File struct {
	Kind string
	Name string
	Data []byte
	// Mapping is field id → column index (0-based), -1 for no column.
	Mapping    map[string]int
	DateFormat string
}

// Planner makes the plan of a set of files. NewID makes the id of each
// record the plan creates.
type Planner struct {
	NewID func() string
}

// planLater are the planners that run after the list kinds, in order. A
// later kind (opening balances, purchase orders) reads the accounts, vendors
// and products the lists planned through the run.
var planLater = []func(r *run){planBalances, planOrders}

// The row texts that more than one planner uses.
const (
	reasonExists   = "already exists"
	msgNoName      = "The row has no name."
	msgBlankLevel  = "A level of the name is blank."
	msgNameTooLong = "The name is over 200 characters."
	msgSameNameF   = "Row %d has the same name."
	msgNoTypeCell  = "The row has no QuickBooks type."
	msgUnknownType = "QuickBooks type %s is not known."
)

// maxNameLength is the Books bound of a name and a display name.
const maxNameLength = 200

// The notes of the plan.
const (
	noteOpenBalances     = "Open balances of customers and vendors are not imported: Accounts receivable and Accounts payable come in as one total each."
	noteNoValuation      = "No Inventory Valuation Summary: opening values are quantity times purchase cost."
	noteDesktopNoDayF    = "The Inventory Valuation Summary of QuickBooks Desktop names no day: the import takes it as of %s."
	noteListsStockF      = "No Inventory Valuation Summary: opening stock is the quantity and the value on %s, the day of the lists export."
	noteCostingLockF     = "Importing inventory locks the costing method (%s)."
	noteOpeningExistsF   = "Opening balances exist in Books (as of %s). The import leaves them."
	noteInventoryDiffF   = "%s: the trial balance has %s, the items have %s, the difference is %s."
	inventoryDiffMarker  = ": the trial balance has "
	openingExistsStarter = "Opening balances exist in Books"
)

// noteOrder is the order the Notes block lists the notes in: each test
// matches the notes of one rank. A note that none matches comes after these,
// in the order the planners added it.
var noteOrder = []func(note string) bool{
	startsWith(openingExistsStarter),
	startsWith(strings.SplitN(noteCostingLockF, "(", 2)[0]),
	// The notes of where the opening stock comes from.
	startsWith(noteNoValuation, formatStart(noteDesktopNoDayF), formatStart(noteListsStockF), formatStart(noteNoDetailF), noteStockFromDetail),
	func(note string) bool { return strings.Contains(note, inventoryDiffMarker) },
	startsWith(noteOpenBalances),
}

// startsWith matches a note that starts with one of the starts.
func startsWith(starts ...string) func(string) bool {
	return func(note string) bool {
		for _, start := range starts {
			if strings.HasPrefix(note, start) {
				return true
			}
		}
		return false
	}
}

// formatStart is the text of a note format before its first verb.
func formatStart(format string) string {
	return strings.SplitN(format, "%", 2)[0]
}

// runTotalOrder is the order of PlanResponse.RunTotals: the order Import
// writes the kinds in.
var runTotalOrder = []string{
	api.KindAccounts, api.KindCustomers, api.KindVendors, api.KindProducts, api.KindInventory, api.KindBalances, api.KindIncomeExpenses, api.KindPurchaseOrders,
	api.KindHistory, api.KindInventoryHistory, api.KindOpenInvoices, api.KindUnpaidBills,
}

// sheet is the table of one file, read by its mapping.
type sheet struct {
	file  File
	kind  Kind
	table Table
	// lists is the lists file of a sheet that listSheets made, else nil.
	lists *iifFile
	// hidden is the rows (by IIF line) whose HIDDEN is Y.
	hidden map[int]bool
}

// cell is the text of the row's cell of the field, or "" for a field with no
// column.
func (s sheet) cell(row Row, field string) string {
	column, ok := s.file.Mapping[field]
	if !ok || column < 0 || column >= len(row.Cells) {
		return ""
	}
	return row.Cells[column]
}

func (s sheet) mapped(field string) bool {
	column, ok := s.file.Mapping[field]
	return ok && column >= 0
}

// accountRef is an account of the plan or of Books.
type accountRef struct {
	id, typ, detail string
	inactive        bool
	// fullName is the name the user knows the account by.
	fullName string
	// number is the account's number in Books, "" for none. Books picks the
	// account of a document by it (chartOrderLess).
	number string
}

type productRef struct {
	id, typ  string
	inactive bool
	// path is, for an item of a lists file, the folded parent levels of its
	// IIF name joined with ":"; "" for a top-level item and a Books product.
	path string
}

// run is the working state of one plan.
type run struct {
	req    api.PlanRequest
	newID  func() string
	sheets map[string]sheet
	kinds  map[string]*api.PlanKind
	groups []api.WriteGroup
	notes  []string
	// source is api.SourceOnline or api.SourceDesktop, "" for a run with no
	// file. lists is the lists file of a Desktop run, else nil.
	source string
	lists  *iifFile

	// The keys of accounts, leaves, blocked, vendors, products and customers
	// are made with foldName.
	//
	// accounts is the accounts of Books and of the plan by folded full name;
	// leaves is them by folded leaf name, each leaf with the accounts that
	// have it.
	accounts map[string]accountRef
	leaves   map[string]map[string]accountRef
	// accountsByID is every account of Books and of the plan by id, also one
	// whose name another account took or a non-posting row blocked: the
	// period's sums and openingLess name accounts by id.
	accountsByID map[string]accountRef
	// accountNumbers is the accounts of the plan and of Books by folded
	// number. blockedNumbers is the numbers that are not in it: those that two
	// accounts have, and those of a non-posting or an Error row of the
	// accounts file.
	accountNumbers map[string]accountRef
	blockedNumbers map[string]bool
	// itemTexts is the items a Desktop report text names, one map for each
	// step of spec 5.1: the last level of an item of the lists, that level
	// with its purchase description or description, the name of a Books
	// product. The key is foldDesktop of the text.
	itemTexts [3]map[string][]productRef
	// listItems is the Inventory items of a Desktop lists file, read once by
	// inventoryListItems; nil until then.
	listItems []listItem
	// listItemIDs is the product id of each item of a Desktop lists file that
	// is Ready or in Books (addListItem), by listItemKey of its full name.
	listItemIDs map[string]string
	// blocked is the folded full names and leaf names of the Error rows of
	// the accounts file: a cell that names one names that row, not another
	// account with the same leaf.
	blocked map[string]bool
	// vendors and products are those of Books and of the plan by folded name.
	vendors  map[string]string
	products map[string]productRef
	// inactiveVendors is the ids of the vendors that are inactive in Books.
	inactiveVendors map[string]bool
	// openingValues is inventory asset account id → the sum of the opening
	// values of the items in Books on it and of the Ready items on it.
	openingValues map[string]int64
	// hasIncomeExpenses is true when a trial balance row names an income or
	// expense account.
	hasIncomeExpenses bool
	// customers is the customers of Books and of the plan by folded name: a
	// top-level customer by its display name, a sub-customer by
	// "<parent display name>:<display name>". inactiveCustomers is the ids of
	// those that are inactive in Books.
	customers         map[string]string
	inactiveCustomers map[string]bool
	// partyNames is the name of each customer and vendor record of Books and
	// of the plan, by id: a sub-customer as "<parent>:<display name>". A file
	// text that finds the record may differ from it by fold.
	partyNames map[string]string
	// history is the transactions of the Journal file, in file order, when
	// Include history is on. docs are the records of the history that are
	// written as a draft and then posted.
	history []*historyEntry
	docs    []plannedDoc
	// stock is the Inventory Valuation Detail, read once by planProducts when
	// Include history is on and the run has a Journal; nil without the file.
	stock *historyStock
	// journals is the Journal files, sorted by joinJournals. The sheet of the
	// first of them is sheets[api.KindHistory].
	journals []journalFile
	// historyStart is the first day of the period of the history and
	// openingDay the day before it; both "" with Include history off.
	historyStart, openingDay string
	// openingLess is account id → the debit less the credit, in cents, that
	// other records of the run bring on the opening day: the line of the
	// account in the history's opening balance entry is its opening balance
	// less this.
	openingLess map[string]int64
	// balancesProblem and unreadProblem, when not "", are the Error of every
	// row of the history's Trial Balance: no opening balance entry is
	// written. unreadProblem is set when a transaction of the period was not
	// read (spec 10.2.8).
	balancesProblem, unreadProblem string
	// openingLinesDiffer is true when Books has the history's own opening
	// balance entry and its lines differ from the lines the files give (spec
	// 10.2.7): the balances and the new transactions of the period are held.
	openingLinesDiffer bool
	// balanceRows is the rows of the history's Trial Balance, read once
	// (historyBalanceRows).
	balanceRows []*balanceRow
	// openRows is the rows of the A/R and the A/P Aging Detail by kind, read
	// once (openRowsOf). partyOpenings is the open balance at the history
	// start of each party (spec 10.4), by side kind + "\x00" + party id.
	openRows      map[string][]*openRow
	partyOpenings map[string]*partyOpening
	// sumProblems is the Error of each side whose report does not add to the
	// Trial Balance (spec 5.4.2), by side kind (checkReportSums).
	sumProblems map[string]string
	// incomePart is the history's income and expenses entry of case b of
	// spec 10.3 (history start after the first day of the fiscal year), nil
	// in the other cases. A later planner adds rows to it and builds its lines
	// again with entryLines.
	incomePart *entryPart
	// clearing is the clearing accounts of the history that a rule asked
	// for, by kind.
	clearing map[string]*clearingAccount
	// created is the record id of each create write → the index of its group
	// in groups and of the write in the group.
	created map[string][2]int
	// hidden is the records of the Ready rows that are hidden in QuickBooks
	// Desktop, by record id.
	hidden map[string]*hiddenRecord
}

// Plan reads the files and answers the plan. It answers an error only for a
// bad request: an unknown kind id, two files of one kind (the Journal alone
// takes more than one), two Journal files whose dates overlap, a mapping that
// the file does not fit, a file that cannot be read, a date that is not a
// day, or, with Include history on, a history start that is not a day or is
// after the starting date.
func (p Planner) Plan(req api.PlanRequest, files []File) (api.PlanResponse, error) {
	if _, ok := ParseDay(req.Date, api.FormatISO); !ok {
		return api.PlanResponse{}, fmt.Errorf("The starting date is not a day: %q.", req.Date)
	}
	historyStart, err := historyStartOf(req)
	if err != nil {
		return api.PlanResponse{}, err
	}
	sheets := map[string]sheet{}
	// given is the name of the file of each kind of the request; firstOf is
	// the first file of each source.
	given := map[string]string{}
	firstOf := map[string]string{}
	var lists *iifFile
	// Every file is read before the files are compared: the refusals of one
	// file (its size and its rows) come before the refusal of two files of
	// one kind, whatever the order of the files.
	reads := make([]requestFile, len(files))
	for i, f := range files {
		read, err := readRequestFile(f)
		if err != nil {
			return api.PlanResponse{}, err
		}
		reads[i] = read
	}
	// The kind history alone takes more than one file (spec 3.5).
	var journals []journalFile
	for i, f := range files {
		read := reads[i]
		for _, id := range read.kinds {
			if earlier, twice := given[id]; twice && id != api.KindHistory {
				kind, _ := KindByID(id)
				return api.PlanResponse{}, fmt.Errorf("%s and %s are both %s files: give one file of each kind.", earlier, f.Name, kind.Name)
			}
		}
		for _, id := range read.kinds {
			given[id] = f.Name
		}
		for id, s := range read.sheets {
			if id == api.KindHistory {
				journals = append(journals, newJournalFile(s))
				continue
			}
			sheets[id] = s
		}
		if _, ok := firstOf[read.source]; !ok {
			firstOf[read.source] = f.Name
		}
		if read.lists != nil {
			lists = read.lists
		}
	}
	desktop, isDesktop := firstOf[api.SourceDesktop]
	if online, isOnline := firstOf[api.SourceOnline]; isDesktop && isOnline {
		return api.PlanResponse{}, fmt.Errorf("%s is a QuickBooks Desktop file and %s is a QuickBooks Online file. Use the files of one product.", desktop, online)
	}
	journals, err = joinJournals(journals)
	if err != nil {
		return api.PlanResponse{}, err
	}
	if len(journals) > 0 {
		sheets[api.KindHistory] = journals[0].sheet
	}
	r := newRun(req, p.NewID, sheets)
	r.lists = lists
	r.journals = journals
	r.setPeriod(historyStart)
	planOtherNames(r)
	planAccounts(r)
	planCustomers(r)
	planVendors(r)
	planProducts(r)
	for _, later := range planLater {
		later(r)
	}
	planFullHistory(r)
	r.applyHidden()
	return r.response(), nil
}

// requestFile is one file of a plan request as read: the kinds it gives, its
// sheets by kind, its source, and its lists file.
type requestFile struct {
	kinds  []string
	sheets map[string]sheet
	source string
	lists  *iifFile
}

// listsKinds are the kinds a lists file gives: a request with a file of one
// of them and a lists file has two files of that kind.
var listsKinds = []string{api.KindLists, api.KindAccounts, api.KindCustomers, api.KindVendors, api.KindProducts}

// readRequestFile reads a lists file into the sheets of its lists, and any
// other file into its one sheet.
func readRequestFile(f File) (requestFile, error) {
	if f.Kind != api.KindLists {
		s, err := readSheet(f)
		if err != nil {
			return requestFile{}, err
		}
		return requestFile{kinds: []string{s.kind.ID}, sheets: map[string]sheet{s.kind.ID: s}, source: s.table.Source}, nil
	}
	if len(f.Data) > api.MaxFileBytes {
		return requestFile{}, fmt.Errorf("%s: %s", f.Name, api.ProblemTooBig)
	}
	lists, err := readIIF(f.Data)
	if err != nil {
		return requestFile{}, fmt.Errorf("%s: %s", f.Name, problemText(err))
	}
	if lists.mostRows() > api.MaxDataRows {
		return requestFile{}, fmt.Errorf("%s: %s", f.Name, ProblemTooManyRows)
	}
	return requestFile{kinds: listsKinds, sheets: listSheets(f, lists), source: api.SourceDesktop, lists: &lists}, nil
}

// readSheet checks the kind and the mapping of a file and reads its rows.
func readSheet(f File) (sheet, error) {
	kind, ok := KindByID(f.Kind)
	if !ok {
		return sheet{}, errors.New(UnknownKindMessage(f.Kind))
	}
	if len(f.Data) > api.MaxFileBytes {
		return sheet{}, fmt.Errorf("%s: %s", f.Name, api.ProblemTooBig)
	}
	table, err := ReadTable(f.Data, kind)
	if err != nil {
		return sheet{}, fmt.Errorf("%s: %s", f.Name, problemText(err))
	}
	if len(table.Rows) > api.MaxDataRows {
		return sheet{}, fmt.Errorf("%s: %s", f.Name, ProblemTooManyRows)
	}
	kind = kind.forSource(table.Source)
	mapping, err := checkMapping(f, kind, table)
	if err != nil {
		return sheet{}, err
	}
	f.Mapping = mapping
	if kindHasDate(kind) && !knownDateFormat(f.DateFormat) {
		return sheet{}, fmt.Errorf("%s: the date format %q is not one of %s.", kind.Name, f.DateFormat, strings.Join(api.DateFormats, ", "))
	}
	return sheet{file: f, kind: kind, table: table}, nil
}

// checkMapping answers the mapping with every field of the kind, -1 for a
// field with no column. A field the kind does not have, a column the file
// does not have, and a required field with no column are refused.
func checkMapping(f File, kind Kind, table Table) (map[string]int, error) {
	fields := map[string]bool{}
	for _, field := range kind.Fields {
		fields[field.ID] = true
	}
	for id := range f.Mapping {
		if !fields[id] {
			return nil, fmt.Errorf("%s: %s is not a field of this kind.", kind.Name, id)
		}
	}
	mapping := map[string]int{}
	for _, field := range kind.Fields {
		column, ok := f.Mapping[field.ID]
		if !ok {
			column = -1
		}
		if column < -1 || column >= len(table.Headings) {
			return nil, fmt.Errorf("%s: %s is mapped to column %d, which %s does not have.", kind.Name, field.Label, column+1, f.Name)
		}
		if column == -1 && field.Required {
			return nil, fmt.Errorf("%s: %s needs a column.", kind.Name, field.Label)
		}
		mapping[field.ID] = column
	}
	return mapping, nil
}

func kindHasDate(kind Kind) bool {
	for _, f := range kind.Fields {
		if f.IsDate {
			return true
		}
	}
	return false
}

func knownDateFormat(format string) bool {
	return slices.Contains(api.DateFormats, format)
}

func newRun(req api.PlanRequest, newID func() string, sheets map[string]sheet) *run {
	r := &run{
		req:             req,
		newID:           newID,
		sheets:          sheets,
		kinds:           map[string]*api.PlanKind{},
		accounts:        map[string]accountRef{},
		accountsByID:    map[string]accountRef{},
		leaves:          map[string]map[string]accountRef{},
		blocked:         map[string]bool{},
		vendors:         map[string]string{},
		products:        map[string]productRef{},
		inactiveVendors: map[string]bool{},
		openingValues:   map[string]int64{},
		openingLess:     map[string]int64{},

		customers:         map[string]string{},
		inactiveCustomers: map[string]bool{},
		partyNames:        map[string]string{},
		clearing:          map[string]*clearingAccount{},
		openRows:          map[string][]*openRow{},
		partyOpenings:     map[string]*partyOpening{},
		sumProblems:       map[string]string{},
		created:           map[string][2]int{},
		hidden:            map[string]*hiddenRecord{},
		accountNumbers:    map[string]accountRef{},
		blockedNumbers:    map[string]bool{},
		itemTexts:         [3]map[string][]productRef{{}, {}, {}},
		source:            sourceOf(sheets),
	}
	displayOf := map[string]string{}
	for _, c := range req.Snapshot.Customers {
		displayOf[c.ID] = c.DisplayName
	}
	for _, c := range req.Snapshot.Customers {
		name := c.DisplayName
		if c.Parent != "" {
			name = displayOf[c.Parent] + ":" + c.DisplayName
		}
		r.partyNames[c.ID] = name
		if _, taken := r.customers[r.foldName(name)]; !taken {
			r.customers[r.foldName(name)] = c.ID
		}
		if c.Inactive {
			r.inactiveCustomers[c.ID] = true
		}
	}
	for id := range sheets {
		r.kinds[id] = &api.PlanKind{Kind: id, Rows: []api.PlanRow{}}
	}
	for _, a := range req.Snapshot.Accounts {
		ref := snapshotRef(a)
		r.addAccount(a.FullName, ref)
		r.addAccountNumber(a.Number, ref)
	}
	for _, v := range req.Snapshot.Vendors {
		r.vendors[r.foldName(v.DisplayName)] = v.ID
		r.partyNames[v.ID] = v.DisplayName
		if v.Inactive {
			r.inactiveVendors[v.ID] = true
		}
	}
	for _, p := range req.Snapshot.Products {
		ref := productRef{id: p.ID, typ: p.Type, inactive: p.Inactive}
		r.products[r.foldName(p.Name)] = ref
		r.addItemText(itemTextBooks, p.Name, ref)
		// Books posted the opening stock of an item in Books already
		// (../books/server/stock_posting.go); a products file row of the item
		// is "already exists", so the plan never counts it a second time.
		if p.AssetAccount != "" && p.OpeningValue != 0 {
			r.openingValues[p.AssetAccount] += p.OpeningValue
		}
	}
	return r
}

// id makes the id of a record the plan creates.
func (r *run) id() string {
	return r.newID()
}

// addRow adds a row of a file to its kind and counts its status.
func (r *run) addRow(kind string, row api.PlanRow) {
	k, ok := r.kinds[kind]
	if !ok {
		k = &api.PlanKind{Kind: kind, Rows: []api.PlanRow{}}
		r.kinds[kind] = k
	}
	k.Rows = append(k.Rows, row)
	switch row.Status {
	case api.StatusReady:
		k.Ready++
	case api.StatusSkipped:
		k.Skipped++
	case api.StatusError:
		k.Errors++
	}
}

// addGroup adds the writes of one transaction, after the groups before it,
// and files where each create is, for patchBody.
func (r *run) addGroup(group api.WriteGroup) {
	r.groups = append(r.groups, group)
	for i, w := range group.Writes {
		if w.Op == api.OpCreate {
			r.created[w.ID] = [2]int{len(r.groups) - 1, i}
		}
	}
}

// note adds a line of the Notes block once.
func (r *run) note(text string) {
	for _, n := range r.notes {
		if n == text {
			return
		}
	}
	r.notes = append(r.notes, text)
}

// addAccount files an account by its full name and by its leaf name. The
// first account of a full name keeps it.
func (r *run) addAccount(fullName string, ref accountRef) {
	key := r.foldName(fullName)
	if key == "" {
		return
	}
	r.accountsByID[ref.id] = ref
	if _, taken := r.accounts[key]; !taken {
		r.accounts[key] = ref
	}
	leaf := leafOf(key)
	if r.leaves[leaf] == nil {
		r.leaves[leaf] = map[string]accountRef{}
	}
	r.leaves[leaf][ref.id] = ref
}

// blockAccount files the full name and the leaf name of an Error row of the
// accounts file. A name that an account of the plan or of Books has in full
// is not blocked: a repeated row names that account.
func (r *run) blockAccount(fullName string) {
	key := r.foldName(fullName)
	if _, taken := r.accounts[key]; key == "" || taken {
		return
	}
	r.blocked[key] = true
	r.blocked[leafOf(key)] = true
}

// blockNonPosting files the name of a Desktop non-posting account as one that
// finds no account, also when Books has an account of that full name: the
// non-posting rule comes before the Books match.
func (r *run) blockNonPosting(fullName string) {
	key := r.foldName(fullName)
	if ref, ok := r.accounts[key]; ok {
		delete(r.accounts, key)
		delete(r.leaves[leafOf(key)], ref.id)
	}
	r.blockAccount(fullName)
}

// foldName is the form a name is a key of the name maps in: foldDesktop for a
// Desktop run, where an IIF name and a report name can differ by `'` and `"`
// (spec 3.2.8), else Fold.
func (r *run) foldName(text string) string {
	if r.source == api.SourceDesktop {
		return foldDesktop(text)
	}
	return Fold(text)
}

// sourceOf is the source of the sheets of a request: Desktop when one is
// Desktop, Online when there is one, else "". Plan refuses a request with
// files of both sources.
func sourceOf(sheets map[string]sheet) string {
	source := ""
	for _, s := range sheets {
		if s.table.Source == api.SourceDesktop {
			return api.SourceDesktop
		}
		source = api.SourceOnline
	}
	return source
}

func leafOf(key string) string {
	if i := strings.LastIndex(key, ":"); i >= 0 {
		return strings.TrimSpace(key[i+1:])
	}
	return key
}

// findAccount answers the account of a full name, else the one account whose
// leaf name it is. A name of an Error row of the accounts file finds none.
func (r *run) findAccount(name string) (accountRef, bool) {
	key := r.foldName(name)
	if ref, ok := r.accounts[key]; ok {
		return ref, true
	}
	if r.blocked[key] {
		return accountRef{}, false
	}
	if byID := r.leaves[key]; len(byID) == 1 {
		for _, ref := range byID {
			return ref, true
		}
	}
	return accountRef{}, false
}

// accountByName answers the id, Books type and detail type of the account a
// file names: one the plan creates, one a skipped row matched, or one in
// Books.
func (r *run) accountByName(name string) (id string, typ string, detail string, ok bool) {
	ref, found := r.findAccount(name)
	return ref.id, ref.typ, ref.detail, found
}

// vendorByName answers the id of the vendor a file names.
func (r *run) vendorByName(name string) (id string, ok bool) {
	id, ok = r.vendors[r.foldName(name)]
	return id, ok
}

// productByName answers the id and the Books type of the product a file
// names.
func (r *run) productByName(name string) (id string, typ string, ok bool) {
	ref, found := r.products[r.foldName(name)]
	return ref.id, ref.typ, found
}

func (r *run) response() api.PlanResponse {
	resp := api.PlanResponse{
		Kinds:             []api.PlanKind{},
		Notes:             r.sortedNotes(),
		HasIncomeExpenses: r.hasIncomeExpenses,
		RunTotals:         []api.KindCount{},
		Writes:            append([]api.WriteGroup{}, r.groups...),
	}
	if r.req.History && len(r.journals) > 0 {
		resp.JournalFiles = r.journalFiles()
		resp.JournalGaps = journalGaps(r.journals, r.historyStart, r.req.Date)
	}
	for _, kind := range Kinds() {
		if k, ok := r.kinds[kind.ID]; ok {
			resp.Kinds = append(resp.Kinds, *k)
			resp.ReadyTotal += k.Ready
		}
	}
	done := map[string]int{}
	for _, g := range r.groups {
		for _, c := range g.Done {
			done[c.Kind] += c.Rows
		}
	}
	for _, kind := range runTotalOrder {
		if done[kind] > 0 {
			resp.RunTotals = append(resp.RunTotals, api.KindCount{Kind: kind, Rows: done[kind]})
		}
	}
	return resp
}

func (r *run) sortedNotes() []string {
	rank := func(note string) int {
		for i, matches := range noteOrder {
			if matches(note) {
				return i
			}
		}
		return len(noteOrder)
	}
	notes := append([]string{}, r.notes...)
	sort.SliceStable(notes, func(i, j int) bool { return rank(notes[i]) < rank(notes[j]) })
	return notes
}

// rowOf is the PlanRow of a file row.
func rowOf(row Row, name string, details []string, status, reason string) api.PlanRow {
	return api.PlanRow{Row: row.Number, Name: name, Detail: strings.Join(details, " "), Status: status, Reason: reason}
}

// nameParts splits a "Parent:Child" name into its levels, each trimmed. It
// answers the reason of an Error for a blank name or a blank level.
func nameParts(text string) ([]string, string) {
	if strings.TrimSpace(text) == "" {
		return nil, msgNoName
	}
	parts := strings.Split(text, ":")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
		if parts[i] == "" {
			return nil, msgBlankLevel
		}
	}
	return parts, ""
}

func tooLong(text string, limit int) bool {
	return utf8.RuneCountInString(text) > limit
}

// cut answers the text cut to limit characters, and whether it was cut.
func cut(text string, limit int) (string, bool) {
	if !tooLong(text, limit) {
		return text, false
	}
	return string([]rune(text)[:limit]), true
}

// firstRows remembers the first row of each match key of a file.
type firstRows map[string]int

// earlier answers the row of an earlier row with the key, and files the row
// under it when it is the first.
func (f firstRows) earlier(key string, row int) (int, bool) {
	if first, ok := f[key]; ok {
		return first, true
	}
	f[key] = row
	return 0, false
}
