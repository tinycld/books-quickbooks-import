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
}

// planPartyOpenings makes the entry of each party whose opening is not 0,
// and appends it to r.history. It runs right after planHistory and
// checkUnread, before the open rows are matched: the party lines must be in
// the history when the settles are matched.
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
		s, ok := r.sheets[side.kind]
		if !ok {
			continue
		}
		if r.asOfProblem(s.table.AsOf) != "" {
			continue
		}
		for _, p := range r.sideOpenings(side) {
			if p.opening == 0 && p.badRow == 0 {
				continue
			}
			r.addPartyEntry(p)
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
		// A document row is never Skipped on or before the Starting date.
		if o.document && o.day != "" && o.day < r.historyStart && o.status != api.StatusSkipped {
			p.rows = append(p.rows, o)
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
// on the side's account and the balancing line on Opening Balance Equity.
func (r *run) addPartyEntry(p *partyOpening) {
	side := p.side
	e := &historyEntry{
		Block: historyBlock{ID: side.tailPrefix + p.partyID, Day: r.openingDay},
		order: len(r.history),
		memo:  memoPartyOpening + " · " + p.name, rowName: rowPartyOpening + " · " + p.name,
	}
	p.entry = e
	r.history = append(r.history, e)
	if p.badRow != 0 {
		// The open sum is not known: a Ready entry with a wrong amount would
		// stay in Books after the user corrects the cell.
		e.fail(fmt.Sprintf(msgEntryOpenF, p.badRow, side.fileName))
		return
	}
	if !p.hasAccount {
		account, ok := r.sideAccount(side)
		if !ok {
			e.fail(fmt.Sprintf(msgNoSideAccountF, side.accountLabel))
			return
		}
		p.account = account
	}
	obe, problem := r.openingBalanceEquity()
	if problem != "" {
		e.fail(problem)
		return
	}
	partyLine := historyEntryLine{account: p.account}
	if side == openInvoicesSide {
		partyLine.customer = p.partyID
	} else {
		partyLine.vendor = p.partyID
	}
	equityLine := historyEntryLine{account: obe}
	amount := p.opening
	if amount < 0 {
		amount = -amount
	}
	side.setAmount(&partyLine, amount)
	side.setAmount(&equityLine, amount)
	// The equity line is on the other side of the party line.
	equityLine.Debit, equityLine.Credit = equityLine.Credit, equityLine.Debit
	if p.opening < 0 {
		partyLine.Debit, partyLine.Credit = partyLine.Credit, partyLine.Debit
		equityLine.Debit, equityLine.Credit = equityLine.Credit, equityLine.Debit
	}
	e.Lines = []historyEntryLine{partyLine, equityLine}
	e.Out = append([]historyEntryLine{}, e.Lines...)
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
