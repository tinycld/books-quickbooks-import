package qbo

import (
	"fmt"
	"strings"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The open invoices and the unpaid bills (the full history design, section
// 7): each row of type Invoice (Bill) becomes one posted Books document for
// its open balance. The document posts the open balance to A/R (A/P), so the
// journal entry of the same transaction posts that part of its A/R (A/P) line
// to a clearing account.

// maxRefNoLength is the Books bound of a bill's ref_no
// (../books/pb-migrations, books_bills).
const maxRefNoLength = 40

const (
	reasonNotDocument   = "Books brings only invoices and bills as documents"
	msgOpenNoCustomer   = "The row is under no customer."
	msgOpenNoVendor     = "The row is under no vendor."
	msgOpenAmount       = "Open balance is not an amount."
	msgOpenNotAboveZero = "Open balance is not above 0."
	msgOpenDueF         = "The due date %q is not a date in the format %s."
	msgOpenOverF        = "Open balance %s is above the %s amount of the transaction, %s."
	msgOpenProductType  = "QuickBooks open balance is not a Service in Books."
	// msgOpenKeyManyF and msgOpenKeyNoneF are the Errors of a row with no
	// Amount whose key holds two or more Journal transactions (spec 7.7).
	msgOpenKeyManyF = "%d transactions of the Journal are %s of %s with the amount %s, so the row cannot be matched to one. Give the transactions a number (Num) in QuickBooks, then export the Journal and the report again."
	msgOpenKeyNoneF = "No transaction %s of %s in the Journal has the %s amount %s."
	msgEntryOpenF   = "Row %d of the %s file has an error."
	// msgNoPartyEntry is the plan's text: no path of the plan leaves a row
	// before the history start without its party's entry.
	msgNoPartyEntry      = "The row's customer or vendor has no open balance at history start entry."
	detailOpenF          = "%s, open %s."
	detailPartPaidF      = "Part paid in QuickBooks: %s of %s is open."
	detailDueBeforeF     = "Due date %s is before the date: the document is due on its date."
	detailRefNo          = "Num not imported: it is over 40 characters."
	detailOpenEarlierRun = "Written by an earlier run: the document is posted now."
	detailItemReceipt    = "Item receipt in QuickBooks: imported as a bill."
	typeItemReceipt      = "Item Receipt"
	openLineDescription  = "Open balance in QuickBooks"
	typeService          = "service"
)

// openSide is what differs between the A/R Aging Detail and the A/P Aging Detail.
type openSide struct {
	kind, fileName string
	// types are the Transaction types of a row that becomes a document (spec
	// 7.6: a Desktop Item Receipt is a bill).
	types []string
	// accountType is the Books type of the account whose line is split, and
	// accountLabel its name in a text.
	accountType, accountLabel string
	// clearing is the kind of the clearing account; clearingName its name.
	clearing, clearingName string
	// lineParent is the field of a line that names its document.
	collection, lineCollection, lineParent string
	noParty, noPartyF                      string
	// tailPrefix starts the memo tail id of a party entry (spec 10.4.2), and
	// noFileNote is the note of a run without the side's file (10.4.7).
	tailPrefix, noFileNote string
	// report is the name of the side's report in the sum Error (spec 5.4.2).
	report string
}

var (
	openInvoicesSide = &openSide{
		kind: api.KindOpenInvoices, fileName: api.KindOpenInvoicesName, types: []string{"Invoice"},
		accountType: "accounts_receivable", accountLabel: "Accounts receivable",
		clearing: clearingInvoices, clearingName: api.ClearingInvoicesName,
		collection: "books_invoices", lineCollection: "books_invoice_lines", lineParent: "invoice",
		noParty: msgOpenNoCustomer, noPartyF: msgNoCustomerF,
		tailPrefix: "ar-", noFileNote: noteNoOpenInvoices, report: "A/R Aging Detail",
	}
	unpaidBillsSide = &openSide{
		kind: api.KindUnpaidBills, fileName: api.KindUnpaidBillsName, types: []string{"Bill", typeItemReceipt},
		accountType: "accounts_payable", accountLabel: "Accounts payable",
		clearing: clearingBills, clearingName: api.ClearingBillsName,
		collection: "books_bills", lineCollection: "books_bill_lines", lineParent: "bill",
		noParty: msgOpenNoVendor, noPartyF: msgNoVendorF,
		tailPrefix: "ap-", noFileNote: noteNoUnpaidBills, report: "A/P Aging Detail",
	}
	openSides = []*openSide{openInvoicesSide, unpaidBillsSide}
)

// isDocument is true for a Transaction type of the side's documents.
func (side *openSide) isDocument(typ string) bool {
	for _, t := range side.types {
		if Fold(typ) == Fold(t) {
			return true
		}
	}
	return false
}

// signed is the amount of a line on the side's account: a debit of A/R, a
// credit of A/P.
func (side *openSide) signed(line historyEntryLine) int64 {
	if side == openInvoicesSide {
		return line.Debit - line.Credit
	}
	return line.Credit - line.Debit
}

// setAmount gives a line the amount on the side of the side's account.
func (side *openSide) setAmount(line *historyEntryLine, amount int64) {
	if side == openInvoicesSide {
		line.Debit, line.Credit = amount, 0
		return
	}
	line.Debit, line.Credit = 0, amount
}

// amountOf is the A/R (A/P) amount of the lines.
func (side *openSide) amountOf(lines []historyEntryLine) int64 {
	var total int64
	for _, line := range lines {
		if line.account.typ == side.accountType {
			total += side.signed(line)
		}
	}
	return total
}

// openRow is one row of the A/R Aging Detail or the A/P Aging Detail.
type openRow struct {
	side *openSide
	row  Row
	// name is the name of the row in the review; title is "Invoice 1021"; typ
	// is the row's Transaction type, which its key holds.
	name, title, typ string
	day, number      string
	// party is the customer or vendor cell of the row (never its aging
	// bucket), and partyID its Books record.
	party, partyID    string
	due, terms, refNo string
	// open is the Open balance in cents of a document row that the plan
	// takes. amount is the Amount of the row, when the file has the column and
	// the cell is an amount.
	open, amount int64
	hasAmount    bool
	// noAmountColumn is true for a row of a file with no Amount column (the
	// Desktop aging reports): its transaction is found by its open balance.
	noAmountColumn bool
	// balance is the Open balance cell of a row of any type, any sign, when
	// hasBalance; badBalance is true when the cell is not blank and is no
	// amount.
	balance                int64
	hasBalance, badBalance bool
	// document is true for a row of the side's document type (Invoice,
	// Bill).
	document bool
	// entry is the transaction of the row: its Journal transaction, or for a
	// row before the history start (spec 10.4.4) its party's entry. tail is the
	// id of the memo tail of the row's document: the Block.ID of the Journal
	// transaction, or side.tailPrefix + partyID + "/" + n for a row before the
	// history start; early marks such a row.
	entry *historyEntry
	tail  string
	early bool
	// status is "" until the plan knows what it does with the row.
	status, reason string
	details        []string
	// draft is the id of the draft an earlier run wrote.
	draft string
	// stockFollow is true when the row's only Error is msgStockBlockF from an
	// entry with stockHeld: earlyDocsFailed does not count it (spec 10.4.9).
	stockFollow bool
}

// fail makes a row that is still open an Error. It answers whether the row
// changed.
func (o *openRow) fail(reason string) bool {
	if o.status != "" {
		return false
	}
	o.status, o.reason = api.StatusError, reason
	return true
}

// historyOpen is the A/R Aging Detail and the A/P Aging Detail of a run.
type historyOpen struct {
	// rows are the rows of the invoices file, then those of the bills file.
	rows []*openRow
	// product is the id of the "QuickBooks open balance" product, once an
	// invoice of the plan names it; productWrite is its create when the plan
	// makes it.
	product      string
	productWrite *api.RecordWrite
}

// matchHistoryOpen reads the A/R Aging Detail and the A/P Aging Detail, matches each
// row to its Journal transaction, and splits the A/R (A/P) line of the
// transaction. It runs before settleHistory, which reads the open flag of an
// entry.
func matchHistoryOpen(r *run) *historyOpen {
	h := &historyOpen{}
	byKey := historyByKey(r)
	used := map[*historyEntry]bool{}
	for _, side := range openSides {
		s, ok := r.sheets[side.kind]
		if !ok {
			continue
		}
		asOf := r.asOfProblem(s.table.AsOf)
		sum := r.sumProblems[side.kind]
		for _, o := range r.openRowsOf(side) {
			h.rows = append(h.rows, o)
			switch {
			case asOf != "":
				o.status, o.reason = api.StatusError, asOf
			case sum != "":
				// Spec 5.4.2 (ruling 12): every row is the side's Error, and the
				// transaction of each row is held back (settle), not split. A
				// key Error of takeEntry gives way to the sum Error set after
				// it, and a transaction that the row does not take is not held.
				if o.matchesBlock(r) {
					o.takeEntry(byKey, used)
				}
				o.status, o.reason = api.StatusError, sum
			case !o.document || o.status == api.StatusSkipped || o.day == "":
			case r.beforeStart(o):
				h.matchEarly(r, o)
			default:
				o.takeEntry(byKey, used)
				h.match(r, o)
			}
		}
	}
	return h
}

// sideProblem is the Error of every row of the side's file: the as-of Error,
// else the sum problem (spec 5.4.2); "" for none, and without the file. Such
// a side has no party entries and moves nothing to its clearing account.
func (r *run) sideProblem(side *openSide) string {
	s, ok := r.sheets[side.kind]
	if !ok {
		return ""
	}
	if problem := r.asOfProblem(s.table.AsOf); problem != "" {
		return problem
	}
	return r.sumProblems[side.kind]
}

// matchesBlock is true for a row whose transaction is a Journal transaction
// of its key: a document row that is not Skipped, with a date, not before the
// history start.
func (o *openRow) matchesBlock(r *run) bool {
	return o.document && o.status != api.StatusSkipped && o.day != "" && !r.beforeStart(o)
}

// takeEntry binds the row to its Journal transaction (takeOpenEntry), whose
// Block.ID is the tail of its document. A row that takeOpenEntry cannot bind
// to one transaction of its key is its Error.
func (o *openRow) takeEntry(byKey map[string][]*historyEntry, used map[*historyEntry]bool) {
	e, problem := takeOpenEntry(byKey[historyKey(o.day, o.typ, o.number, o.party)], used, o)
	o.entry = e
	if e != nil {
		o.tail = e.Block.ID
	}
	if problem != "" {
		o.fail(problem)
	}
}

// openRowsOf answers the rows of the side's file, read once and kept on the
// run, so the party entries and the documents hold the same rows; nil
// without the file.
func (r *run) openRowsOf(side *openSide) []*openRow {
	if rows, ok := r.openRows[side.kind]; ok {
		return rows
	}
	s, ok := r.sheets[side.kind]
	if !ok {
		return nil
	}
	rows := make([]*openRow, 0, len(s.table.Rows))
	for _, row := range s.table.Rows {
		rows = append(rows, readOpenRow(r, side, s, row))
	}
	r.openRows[side.kind] = rows
	return rows
}

// readOpenRow reads the cells of one row. The party, the date and the Open
// balance are read for a row of every type, for the party entries. A row of
// another type, and a row after the starting date, are Skipped, whatever
// their other cells hold.
func readOpenRow(r *run, side *openSide, s sheet, row Row) *openRow {
	o := &openRow{side: side, row: row, party: strings.TrimSpace(s.cell(row, "party"))}
	o.typ = strings.TrimSpace(s.cell(row, "type"))
	o.number = strings.TrimSpace(s.cell(row, "number"))
	o.title = historyTitle(o.typ, o.number)
	o.name = historyRowName(s, row)
	if o.party != "" {
		o.name += " · " + o.party
	}
	dateProblem := ""
	if text := strings.TrimSpace(s.cell(row, "date")); text == "" {
		dateProblem = msgStockNoDate
	} else if day, ok := ParseDay(text, s.file.DateFormat); ok {
		o.day = day
	} else {
		dateProblem = fmt.Sprintf(msgStockDateF, text, s.file.DateFormat)
	}
	byName, inactive := r.customers, r.inactiveCustomers
	if side == unpaidBillsSide {
		byName, inactive = r.vendors, r.inactiveVendors
	}
	id, found := byName[r.foldName(o.party)]
	partyProblem := ""
	switch {
	case o.party == "":
		partyProblem = side.noParty
	case !found:
		partyProblem = fmt.Sprintf(side.noPartyF, o.party)
	case inactive[id]:
		partyProblem = fmt.Sprintf(msgInactiveF, o.party)
	default:
		o.partyID = id
	}
	if text := strings.TrimSpace(s.cell(row, "open_balance")); text != "" {
		o.balance, o.hasBalance = ParseCents(text)
		o.badBalance = !o.hasBalance
	}
	o.document = side.isDocument(o.typ)
	if !o.document {
		o.status, o.reason = api.StatusSkipped, reasonNotDocument
		// The cell counts in the party's open sum (spec 10.4.6): its problem
		// is the row's, so the user sees which cell to correct.
		if o.badBalance && o.partyID != "" && (o.day == "" || o.day <= r.req.Date) {
			o.status, o.reason = api.StatusError, msgOpenAmount
		}
		return o
	}
	if o.day != "" && o.day > r.req.Date {
		o.status, o.reason = api.StatusSkipped, reasonAfterStart
		return o
	}
	if Fold(o.typ) == Fold(typeItemReceipt) {
		o.details = append(o.details, detailItemReceipt)
	}
	var problems []string
	for _, p := range []string{dateProblem, partyProblem} {
		if p != "" {
			problems = append(problems, p)
		}
	}
	open, ok := o.balance, o.hasBalance
	switch {
	case !ok:
		problems = append(problems, msgOpenAmount)
	case open <= 0:
		problems = append(problems, msgOpenNotAboveZero)
	default:
		o.open = open
	}
	o.noAmountColumn = !s.mapped("amount")
	if text := strings.TrimSpace(s.cell(row, "amount")); text != "" {
		o.amount, o.hasAmount = ParseCents(text)
	}
	o.due = o.day
	if text := strings.TrimSpace(s.cell(row, "due_date")); text != "" {
		due, ok := ParseDay(text, s.file.DateFormat)
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf(msgOpenDueF, text, s.file.DateFormat))
		case o.day != "" && due < o.day:
			o.details = append(o.details, fmt.Sprintf(detailDueBeforeF, due))
		default:
			o.due = due
		}
	}
	if terms := strings.TrimSpace(s.cell(row, "terms")); terms != "" {
		if key, ok := termsOf[Fold(terms)]; ok {
			o.terms = key
		} else {
			o.details = append(o.details, fmt.Sprintf(detailTermsF, terms))
		}
	}
	if side == unpaidBillsSide && o.number != "" {
		if tooLong(o.number, maxRefNoLength) {
			o.details = append(o.details, detailRefNo)
		} else {
			o.refNo = o.number
		}
	}
	if len(problems) > 0 {
		o.fail(problems[0])
	}
	return o
}

// takeOpenEntry answers the Journal transaction of a row and marks it used,
// and the Error of the row or "". A row of a file with no Amount column takes
// the one unused transaction of its key; among two or more, the one whose A/R
// (A/P) amount is the open balance, else none (spec 7.7). Another row takes
// the first unused one whose A/R (A/P) amount is the Amount of the row, else
// the first unused one. It answers nil when the key has none left.
func takeOpenEntry(entries []*historyEntry, used map[*historyEntry]bool, o *openRow) (*historyEntry, string) {
	if o.noAmountColumn {
		return takeByOpenBalance(entries, used, o)
	}
	var first *historyEntry
	for _, e := range entries {
		if used[e] {
			continue
		}
		if !o.hasAmount || o.side.amountOf(e.Lines) == o.amount {
			used[e] = true
			return e, ""
		}
		if first == nil {
			first = e
		}
	}
	if first != nil {
		used[first] = true
	}
	return first, ""
}

// takeByOpenBalance is takeOpenEntry for a row with no Amount column. One
// unused transaction of the key is the row's, whatever its amount: match
// gives the part-paid detail or the Error of an open balance above it. The
// transactions that no row takes stay Journal transactions.
func takeByOpenBalance(entries []*historyEntry, used map[*historyEntry]bool, o *openRow) (*historyEntry, string) {
	var unused, fit []*historyEntry
	for _, e := range entries {
		if used[e] {
			continue
		}
		unused = append(unused, e)
		if o.side.amountOf(e.Lines) == o.open {
			fit = append(fit, e)
		}
	}
	key := o.title + " · " + o.party
	switch {
	case len(unused) == 0:
		return nil, ""
	case len(unused) == 1:
		fit = unused
	case len(fit) == 0:
		return nil, fmt.Sprintf(msgOpenKeyNoneF, key, o.day, o.side.accountLabel, centsText(o.open))
	case len(fit) > 1:
		return nil, fmt.Sprintf(msgOpenKeyManyF, len(fit), key, o.day, centsText(o.open))
	}
	used[fit[0]] = true
	return fit[0], ""
}

// match applies the rules that need the Journal transaction of a row, and
// splits the A/R (A/P) lines of the transaction: the open balance goes to the
// clearing account, and the paid part stays.
func (h *historyOpen) match(r *run, o *openRow) {
	e := o.entry
	switch {
	case e == nil:
		o.fail(fmt.Sprintf(msgStockNoBlockF, o.title, o.day))
		return
	case o.status != "" || e.status == api.StatusError:
		// spread carries the Error between the row and the transaction.
		return
	}
	side := o.side
	total := side.amountOf(e.Lines)
	if o.open > total {
		o.fail(fmt.Sprintf(msgOpenOverF, centsText(o.open), side.accountLabel, centsText(total)))
		return
	}
	clearing, problem := r.clearingAccount(side.clearing)
	if problem == "" && side == openInvoicesSide {
		problem = openProductProblem(r)
	}
	if problem != "" {
		o.fail(problem)
		return
	}
	// remaining ends at 0: amountOf nets the lines, so the debit (credit)
	// lines alone hold total or more, and o.open is not above total.
	remaining := o.open
	out := make([]historyEntryLine, 0, len(e.Out)+1)
	for _, line := range e.Out {
		amount := side.signed(line)
		if remaining == 0 || line.account.typ != side.accountType || amount <= 0 {
			out = append(out, line)
			continue
		}
		take := min(amount, remaining)
		remaining -= take
		moved := line
		moved.account, moved.customer, moved.vendor = clearing, "", ""
		if take < amount {
			kept := line
			side.setAmount(&kept, amount-take)
			side.setAmount(&moved, take)
			out = append(out, kept)
		}
		out = append(out, moved)
	}
	e.Out = out
	e.open = true
	if o.open < total {
		o.details = append(o.details, fmt.Sprintf(detailPartPaidF, centsText(o.open), centsText(total)))
	}
	// Spec 4.3: the bound of the lines of an entry is counted after the split.
	if len(e.Out) > maxEntryLines {
		e.failPending(fmt.Sprintf(msgHistoryLinesF, len(e.Out)))
	}
}

// matchEarly binds a document row dated before the history start to the entry
// of its party (spec 10.4.4), which addPartyEntry wrote with the row's
// clearing line. The row has no Journal transaction to compare with, so it
// has no "above the amount" Error and no part-paid detail; the other checks of
// match apply.
func (h *historyOpen) matchEarly(r *run, o *openRow) {
	// sideOpenings marks every such row unless the party entries are not made:
	// a transaction of the period is not read (the side's as-of Error is set by
	// the caller). Never a Journal transaction instead. No other path leaves a
	// row without its party's entry; should one, the row is an Error, not a
	// document with no clearing line.
	p, ok := r.partyOpenings[o.side.kind+"\x00"+o.partyID]
	switch {
	case !o.early && r.unreadProblem != "":
		o.fail(r.unreadProblem)
		return
	case !o.early || !ok || p.entry == nil:
		o.fail(msgNoPartyEntry)
		return
	}
	o.entry = p.entry
	if o.status != "" || o.entry.status == api.StatusError {
		// spread carries the Error between the row and the entry.
		return
	}
	_, problem := r.clearingAccount(o.side.clearing)
	if problem == "" && o.side == openInvoicesSide {
		problem = openProductProblem(r)
	}
	if problem != "" {
		o.fail(problem)
	}
}

// beforeStart is true for a row of spec 10.4.4: a document row whose party is
// found, dated before the history start. Its transaction is its party's
// entry, never a Journal transaction.
func (r *run) beforeStart(o *openRow) bool {
	return o.document && o.partyID != "" && o.day != "" && o.day < r.historyStart
}

// openProductProblem is why a product of Books named "QuickBooks open balance"
// cannot be on an invoice line, or "".
func openProductProblem(r *run) string {
	ref, ok := r.products[r.foldName(api.OpenBalanceProductName)]
	switch {
	case !ok:
		return ""
	case ref.typ != typeService:
		return msgOpenProductType
	case ref.inactive:
		return fmt.Sprintf(msgInactiveF, api.OpenBalanceProductName)
	}
	return ""
}

// settle applies the rules that need the Books records: a document that an
// earlier run wrote, and the close date. It runs after settleHistory.
func (h *historyOpen) settle(r *run) {
	if h == nil {
		return
	}
	stored := map[string]map[string]api.HistoryEntryRef{
		api.KindOpenInvoices: historyRefs(r.req.Snapshot.HistoryInvoices),
		api.KindUnpaidBills:  historyRefs(r.req.Snapshot.HistoryBills),
	}
	closeDate := r.req.Snapshot.CloseDate
	for _, o := range h.rows {
		// The transaction of a row of a side with a sum problem is held back
		// with the side's Error (spec 5.4.2). It runs after settleHistory, so
		// a transaction that Books holds stays Skipped as existing.
		if sum := r.sumProblems[o.side.kind]; sum != "" && o.entry != nil {
			o.entry.failPending(sum)
		}
		if o.status != "" || o.entry == nil {
			continue
		}
		ref, known := stored[o.side.kind][o.tail]
		switch {
		case known && ref.Status != "draft":
			o.status, o.reason = api.StatusSkipped, reasonExists
		case closeDate != "" && o.day <= closeDate:
			o.fail(fmt.Sprintf(msgClosedF, closeDate))
		case known:
			o.draft = ref.ID
		}
	}
}

// spread carries an Error on between a row and its Journal transaction. A
// transaction that Books holds stays as it is. It answers whether a row or an
// entry changed; the driver calls it until nothing changes.
func (h *historyOpen) spread() bool {
	if h == nil {
		return false
	}
	changed := false
	for _, o := range h.rows {
		e := o.entry
		if e == nil {
			continue
		}
		if o.status == api.StatusError {
			changed = e.failPending(fmt.Sprintf(msgEntryOpenF, o.row.Number, o.side.fileName)) || changed
		}
		if e.status == api.StatusError && o.fail(fmt.Sprintf(msgStockBlockF, e.name(), e.reason)) {
			o.stockFollow, changed = e.stockHeld, true
		}
	}
	return changed
}

// finish adds the documents to the documents of the run and adds the row of
// each row of the two files. It runs after the last spread. A side with an
// Error row says that its clearing account can have a balance until the rows
// come in (spec 5.4).
func (h *historyOpen) finish(r *run) {
	if h == nil {
		return
	}
	failed := map[*openSide]bool{}
	for i, o := range h.rows {
		if o.status == "" {
			o.status = api.StatusReady
			r.docs = append(r.docs, h.doc(r, o, i))
		}
		// Only a document row moves an amount to the clearing account. A row
		// before the history start that is an Error makes its party entry an
		// Error too (spread), or its side has no party entries, so neither side
		// of its clearing amount is written. A side with a sideProblem splits no
		// transaction and has no party entries: nothing moves there.
		failed[o.side] = failed[o.side] || (o.document && o.status == api.StatusError && !r.beforeStart(o) && r.sideProblem(o.side) == "")
		details := o.details
		if o.status == api.StatusReady {
			details = append([]string{fmt.Sprintf(detailOpenF, o.day, centsText(o.open))}, details...)
		}
		r.addRow(o.side.kind, rowOf(o.row, o.name, details, o.status, o.reason))
	}
	for _, side := range openSides {
		if failed[side] {
			r.note(fmt.Sprintf(noteClearingBalanceF, side.fileName, side.clearingName))
		}
	}
}

// doc is the invoice or the bill of a row: a draft with one line for the open
// balance, then the post. A draft of an earlier run is only posted.
func (h *historyOpen) doc(r *run, o *openRow, order int) plannedDoc {
	side := o.side
	clearing, _ := r.clearingAccount(side.clearing)
	r.useAccount(clearing.id)
	doc := plannedDoc{
		day: o.day, rank: docRankDocument, order: order, kind: side.kind,
		done: []api.KindCount{{Kind: side.kind, Rows: 1}},
	}
	id := o.draft
	if id != "" {
		o.details = append(o.details, detailOpenEarlierRun)
	} else {
		id = r.id()
		lineID := r.id()
		record := map[string]any{
			"id": id, "status": "draft", "date": o.day, "due_date": o.due,
			"memo": docMemo(o.title, o.tail),
		}
		line := map[string]any{"id": lineID, side.lineParent: id, "position": 1, "description": openLineDescription}
		if side == openInvoicesSide {
			record["customer"], record["terms"] = o.partyID, o.terms
			line["kind"], line["product"], line["quantity"], line["rate"] = "item", h.productID(r), 1, o.open
		} else {
			record["vendor"], record["ref_no"] = o.partyID, o.refNo
			line["kind"], line["account"], line["amount"] = "account", clearing.id, o.open
		}
		doc.creates = []api.RecordWrite{
			{Op: api.OpCreate, Collection: side.collection, ID: id, Body: body(record), Row: o.row.Number, Name: o.name, Kind: side.kind},
			{Op: api.OpCreate, Collection: side.lineCollection, ID: lineID, Body: body(line), Row: o.row.Number, Name: o.name, Kind: side.kind},
		}
	}
	doc.post = api.RecordWrite{
		Op: api.OpUpdate, Collection: side.collection, ID: id, Body: postedBody,
		Row: o.row.Number, Name: o.name, Kind: side.kind,
	}
	return doc
}

// productID answers the "QuickBooks open balance" product: the one of Books,
// else one that the plan makes, with the open invoices clearing account as
// its income account.
func (h *historyOpen) productID(r *run) string {
	if h.product != "" {
		return h.product
	}
	if ref, ok := r.products[r.foldName(api.OpenBalanceProductName)]; ok {
		h.product = ref.id
		return h.product
	}
	clearing, _ := r.clearingAccount(clearingInvoices)
	h.product = r.id()
	h.productWrite = &api.RecordWrite{
		Op: api.OpCreate, Collection: "books_products", ID: h.product,
		Body: body(map[string]any{
			"id": h.product, "type": typeService, "name": api.OpenBalanceProductName, "income_account": clearing.id,
		}),
		Name: api.OpenBalanceProductName, Kind: api.KindProducts,
	}
	r.products[r.foldName(api.OpenBalanceProductName)] = productRef{id: h.product, typ: typeService}
	return h.product
}

// emitProduct adds the group of the "QuickBooks open balance" product when
// the plan makes it. It runs after emitSetup (the product names the clearing
// account) and before emitDocs (the invoices name the product).
func (h *historyOpen) emitProduct(r *run) {
	if h == nil || h.productWrite == nil {
		return
	}
	r.addGroup(api.WriteGroup{Kind: api.KindProducts, Done: []api.KindCount{}, Writes: []api.RecordWrite{*h.productWrite}})
}
