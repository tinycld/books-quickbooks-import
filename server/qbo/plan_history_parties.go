package qbo

import (
	"fmt"
	"sort"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The open balance at the history start of each customer and vendor (spec
// 10.4): a manual journal entry of the opening day, the party's A/R (A/P)
// Aging Detail sum less its lines of the period, against Opening Balance
// Equity. It is an entry of r.history, so the rules of the history entries
// (its tail, the open items, the settles) hold for it.

const (
	memoPartyOpening   = "QuickBooks open balance at history start"
	rowPartyOpening    = "Open balance at history start"
	noteNoOpenInvoices = "No A/R Aging Detail report: Accounts receivable at the history start is one total, and the payments of the period stay open for each customer."
	noteNoUnpaidBills  = "No A/P Aging Detail report: Accounts payable at the history start is one total, and the payments of the period stay open for each vendor."
	// msgNoSideAccountF is the Error of a party entry when the run has no
	// account of the side's type. The spec gives no text: it is the plan's.
	msgNoSideAccountF = "No %s account."
	// msgPartyAfterOpening is the Error of a party entry that Books does not
	// hold while it holds the history's own opening balance entry.
	msgPartyAfterOpening = "Books has opening balances already, and they hold this balance in the total of the account. To bring it for each customer and vendor, void the opening balance entry in Books, then import again."
)

// partyOpening is the open balance at the history start of one party.
// open, period and opening are in cents on the side's own sign
// (openSide.signed).
type partyOpening struct {
	side          *openSide
	partyID, name string
	account       accountRef
	// open is the sum of the Open balance of the party's rows, period the sum
	// of its lines of the period; opening = open - period.
	open, period, opening int64
	entry                 *historyEntry
	// rows are the document rows of the party dated before the history
	// start, in file order.
	rows []*openRow
	// badRow is the number of the first row, dated on or before the Starting
	// date, whose Open balance is not an amount; 0 for none.
	badRow int
	// hasAccount is true once account is the party's first period line's.
	hasAccount bool
	// held is the Error of the party's side when the side has no party
	// entries (sideProblem) and the party would have one: its paying and
	// settling transactions wait with it (holdForParties).
	held string
}

// needsEntry is true for a party with an entry (spec 10.4): an opening that is
// not 0, an open sum that is not known, or documents before the history start,
// whose transaction is that entry even at opening 0 (10.4.4).
func (p *partyOpening) needsEntry() bool {
	return p.opening != 0 || p.badRow != 0 || len(p.rows) > 0
}

// planPartyOpenings makes the entry of each party whose opening is not 0 or
// that has documents before the history start, and appends it to r.history.
// It runs right after planHistory and checkUnread, before the open rows are
// matched: the party lines must be in the history when the settles are
// matched.
func planPartyOpenings(r *run) {
	for _, side := range openSides {
		if _, ok := r.sheets[side.kind]; !ok && r.sideHasAmounts(side) {
			r.note(side.noFileNote)
		}
	}
	// Spec 10.2.8: while a transaction of the period is not read, the period
	// sums of a party are not known.
	if r.unreadProblem != "" {
		return
	}
	for _, side := range openSides {
		if _, ok := r.sheets[side.kind]; !ok {
			continue
		}
		// A side whose report is not as of the Starting date, or does not add
		// to the Trial Balance, has no party entries (spec 5.4.2): their sums
		// would be wrong with no sign. A party that would have one is held:
		// once the user corrects the file, its entry's line is the oldest of
		// the party.
		problem := r.sideProblem(side)
		for _, p := range r.sideOpenings(side) {
			switch {
			case !p.needsEntry():
			case problem != "":
				p.held = problem
			default:
				r.addPartyEntry(p)
			}
		}
	}
}

// sideHasAmounts is true when the run has a line of the period on an account
// of the side's type, or a Trial Balance row of that type with an amount.
func (r *run) sideHasAmounts(side *openSide) bool {
	for _, e := range r.history {
		if !r.inSums(e) {
			continue
		}
		for _, line := range e.Lines {
			if line.account.typ == side.accountType {
				return true
			}
		}
	}
	for _, b := range r.historyBalanceRows() {
		if b.found && b.account.typ == side.accountType && (b.amount != 0 || (b.hasInactive && b.inactiveAmount != 0)) {
			return true
		}
	}
	return false
}

// sideOpenings answers the openings of the parties of a side: those with a
// row of the file by their first row, then the others by their first line of
// the period.
func (r *run) sideOpenings(side *openSide) []*partyOpening {
	var order []*partyOpening
	party := func(id string) *partyOpening {
		key := side.kind + "\x00" + id
		p, ok := r.partyOpenings[key]
		if !ok {
			// The record's name: the file's text of the party may differ from
			// it by fold.
			p = &partyOpening{side: side, partyID: id, name: r.partyNames[id]}
			r.partyOpenings[key] = p
			order = append(order, p)
		}
		return p
	}
	for _, o := range r.openRowsOf(side) {
		if o.partyID == "" {
			continue
		}
		p := party(o.partyID)
		// A row after the Starting date counts 0 (spec 10.4.6).
		if o.day != "" && o.day > r.req.Date {
			continue
		}
		switch {
		case o.badBalance:
			if p.badRow == 0 {
				p.badRow = o.row.Number
			}
		case o.hasBalance:
			p.open += o.balance
		}
		// A document row is never Skipped on or before the Starting date. Its
		// document's tail counts the party's rows of this rule, the Errors too,
		// so a corrected row keeps its number.
		if o.document && o.day != "" && o.day < r.historyStart && o.status != api.StatusSkipped {
			p.rows = append(p.rows, o)
			o.early, o.tail = true, fmt.Sprintf("%s%s/%d", side.tailPrefix, o.partyID, len(p.rows))
		}
	}
	for _, e := range r.history {
		if !r.inSums(e) {
			continue
		}
		for _, line := range e.Lines {
			id := line.customer
			if side == unpaidBillsSide {
				id = line.vendor
			}
			if line.account.typ != side.accountType || id == "" {
				continue
			}
			p := party(id)
			p.period += side.signed(line)
			if !p.hasAccount {
				p.account, p.hasAccount = line.account, true
			}
		}
	}
	for _, p := range order {
		p.opening = p.open - p.period
	}
	return order
}

// addPartyEntry appends the entry of the party to r.history: the party line
// on the side's account, a clearing line for each document before the history
// start that is not an Error (spec 10.4.4: the document posts its open
// balance to the party, so the party line holds the rest), and the balancing
// line on Opening Balance Equity. The party line is left out at 0, and the
// equity line at an opening of 0.
func (r *run) addPartyEntry(p *partyOpening) {
	side := p.side
	e := &historyEntry{
		Block: historyBlock{ID: side.tailPrefix + p.partyID, Day: r.openingDay},
		order: len(r.history),
		memo:  memoPartyOpening + " · " + p.name, rowName: rowPartyOpening + " · " + p.name,
		party: true,
	}
	p.entry = e
	r.history = append(r.history, e)
	if p.badRow != 0 {
		// The open sum is not known: a Ready entry with a wrong amount would
		// stay in Books after the user corrects the cell.
		e.fail(fmt.Sprintf(msgEntryOpenF, p.badRow, side.fileName))
		return
	}
	var early int64
	var clearingLines []historyEntryLine
	if len(p.rows) > 0 {
		e.open = true
		// A problem of the clearing account is the Error of each row in
		// matchHistoryOpen, and spread makes it the entry's.
		clearing, _ := r.clearingAccount(side.clearing)
		for _, o := range p.rows {
			// An Error row is an Error of the entry (spread): it has no line.
			if o.status == api.StatusError {
				continue
			}
			early += o.open
			clearingLines = append(clearingLines, side.signedLine(clearing, o.open))
		}
	}
	var lines []historyEntryLine
	if rest := p.opening - early; rest != 0 {
		if !p.hasAccount {
			account, ok := r.sideAccount(side)
			if !ok {
				e.fail(fmt.Sprintf(msgNoSideAccountF, side.accountLabel))
				return
			}
			p.account = account
		}
		partyLine := side.signedLine(p.account, rest)
		if side == openInvoicesSide {
			partyLine.customer = p.partyID
		} else {
			partyLine.vendor = p.partyID
		}
		lines = append(lines, partyLine)
	}
	lines = append(lines, clearingLines...)
	if p.opening != 0 {
		obe, problem := r.openingBalanceEquity()
		if problem != "" {
			e.fail(problem)
			return
		}
		// The equity line is on the other side of the opening.
		lines = append(lines, side.signedLine(obe, -p.opening))
	}
	// Spec 4.3: one clearing line for each document can pass the bound of an
	// entry. The rows follow the entry's Error by spread.
	if len(lines) > maxEntryLines {
		e.fail(fmt.Sprintf(msgHistoryLinesF, len(lines)))
		return
	}
	e.Lines = lines
	e.Out = append([]historyEntryLine{}, e.Lines...)
}

// partyOpeningLess adds the opening of each party entry that Books gets or
// holds to openingLess (spec 10.2.4): the history's opening balance entry
// brings only the rest of each account. The party line's part is less on the
// party line's account, and each document before the history start is less
// on the account its Books invoice or bill posts to (docAccount), which can
// be another account of the side's type. A party entry that is an Error
// gives nothing: its balance stays in the account's line. It runs once every
// status is final, before planHistoryOpening.
func partyOpeningLess(r *run) {
	for id, cents := range r.partyLess(func(e *historyEntry) bool { return e.inBooks() }) {
		r.openingLess[id] += cents
	}
}

// partyLessInBooks is partyLess of the party entries that Books holds (their
// tail is in the snapshot), for the guard of spec 10.2.7, which runs before
// the statuses are final. An entry with an Error of its own has no lines to
// count. A party entry that Books does not hold adds nothing: with the
// history's own entry in Books it is the Error msgPartyAfterOpening.
func (r *run) partyLessInBooks() map[string]int64 {
	stored := storedHistoryEntries(r)
	return r.partyLess(func(e *historyEntry) bool {
		_, held := stored[e.Block.ID]
		return held && e.status != api.StatusError
	})
}

// partyLess is the debit less the credit, by account id, that the party
// entries for which inBooks is true bring on the opening day.
func (r *run) partyLess(inBooks func(*historyEntry) bool) map[string]int64 {
	out := map[string]int64{}
	less := func(side *openSide, account accountRef, amount int64) {
		line := side.signedLine(account, amount)
		out[account.id] += line.Debit - line.Credit
	}
	for _, p := range r.partyOpenings {
		if p.entry == nil || !inBooks(p.entry) || p.opening == 0 {
			continue
		}
		// As addPartyEntry: an Error row has no clearing line. An entry that
		// Books gets has none (spread), but the sum must match its lines.
		var early int64
		doc, hasDoc := r.docAccount(p.side)
		for _, o := range p.rows {
			if o.status == api.StatusError {
				continue
			}
			early += o.open
			// With no account of the type, Books makes one when it posts the
			// document; the opening balance entry has no line on it.
			if hasDoc {
				less(p.side, doc, o.open)
			}
		}
		if rest := p.opening - early; rest != 0 && p.account.id != "" {
			less(p.side, p.account, rest)
		}
	}
	return out
}

// docAccount is the account that Books posts an invoice (a bill) of the side
// to: the first active account of the side's type in chart order, as Books'
// ensureReceivables (ensurePayables) picks it. An account that the plan
// makes inactive (a hidden record that the import does not use) is not
// active when the documents post.
func (r *run) docAccount(side *openSide) (accountRef, bool) {
	var found []accountRef
	for _, a := range r.accountsByID {
		if a.typ != side.accountType || a.inactive {
			continue
		}
		if rec, hidden := r.hidden[a.id]; hidden && !rec.used {
			continue
		}
		found = append(found, a)
	}
	if len(found) == 0 {
		return accountRef{}, false
	}
	sort.Slice(found, func(i, j int) bool { return chartOrderLess(found[i], found[j]) })
	return found[0], true
}

// chartOrderLess is Books' chart order: by number, the unnumbered last, then
// by id.
func chartOrderLess(a, b accountRef) bool {
	if (a.number == "") != (b.number == "") {
		return a.number != ""
	}
	if a.number != b.number {
		return a.number < b.number
	}
	return a.id < b.id
}

// signedLine is a line on the account of amount on the side's own sign: a
// debit of a positive amount for the invoices, a credit for the bills, and
// the other side for an amount below 0.
func (side *openSide) signedLine(account accountRef, amount int64) historyEntryLine {
	line := historyEntryLine{account: account}
	if amount < 0 {
		side.setAmount(&line, -amount)
		line.Debit, line.Credit = line.Credit, line.Debit
		return line
	}
	side.setAmount(&line, amount)
	return line
}

// sideAccount is the account of a party entry with no line of the period:
// the account of the first Trial Balance row of the side's type, else the
// first account of that type by full name. Both skip an account that is
// inactive in Books: Books refuses a line on it.
func (r *run) sideAccount(side *openSide) (accountRef, bool) {
	for _, b := range r.historyBalanceRows() {
		if b.found && b.account.typ == side.accountType && !b.account.inactive {
			return b.account, true
		}
	}
	var found []accountRef
	for _, a := range r.accounts {
		if a.typ == side.accountType && !a.inactive {
			found = append(found, a)
		}
	}
	if len(found) == 0 {
		return accountRef{}, false
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].fullName != found[j].fullName {
			return found[i].fullName < found[j].fullName
		}
		return found[i].id < found[j].id
	})
	return found[0], true
}
