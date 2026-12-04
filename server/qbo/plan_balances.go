package qbo

import (
	"fmt"
	"strconv"
	"strings"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The Books rules of a journal entry (../books/server/posting.go:17,189-217):
// at most 1,000 lines, and at least 2.
const (
	maxEntryLines = 1000
	minEntryLines = 2
)

const (
	memoOpening         = "QuickBooks import: opening balances"
	memoIncomeF         = api.MemoIncomeExpensesPrefix + "%s"
	postedBody          = `{"revision":2,"status":"posted"}`
	reasonOpeningExists = "Books has opening balances already"
	reasonIncomeExists  = "the income and expenses entry exists already"
	reasonNotBrought    = "income and expenses are not brought"
	reasonNoBalance     = "no balance"
	detailEarlierRun    = "Written by an earlier run: the entry is posted now."
	msgNoOBE            = "No Opening Balance Equity account."
	msgManyOBE          = "More than one account is an Opening Balance Equity account."
	msgDebitAmount      = "Debit is not an amount."
	msgCreditAmount     = "Credit is not an amount."
	msgManyAccountsF    = "More than one account is named %s."
	msgTooManyLinesF    = "Books takes at most 1,000 lines in one entry; the file has %d."
)

const typeEquity = "equity"

// balanceSheetTypes are the Books types whose rows go to the opening balance
// entry; the rows of the other types go to the income and expenses entry.
var balanceSheetTypes = map[string]bool{
	"bank": true, "accounts_receivable": true, "other_current_asset": true, "fixed_asset": true, "other_asset": true,
	"accounts_payable": true, "credit_card": true, "other_current_liability": true, "long_term_liability": true, typeEquity: true,
}

// balanceRow is one row of the trial balance.
type balanceRow struct {
	row  Row
	name string
	// amount is the debit less the credit, in cents.
	amount  int64
	account accountRef
	// found is true when the row names one account; incomeExpenses is true
	// when that account is an income or expense account.
	found, incomeExpenses bool
	status, reason        string
	detail                string
	// inactiveAmount is the amount of a row of an inactive account that has
	// one: the cutover refuses it, the history decides by the derived line.
	inactiveAmount int64
	hasInactive    bool
}

// entryPart is the rows of one journal entry and how the plan treats them.
type entryPart struct {
	kind, origin, memo string
	// day is the date of the entry: the Starting date of a cutover, the
	// opening day of a history.
	day string
	// existingDraft is the id of a draft an earlier run wrote, which the plan
	// posts.
	existingDraft string
	// skip is the reason of every row of the part when the entry is not
	// written.
	skip string
	// held is the Error of every Ready row when the entry is held back, not
	// written or posted.
	held string
	rows []*balanceRow
	// entryID is the id of the entry that planEntry wrote, "" before or
	// when it wrote none.
	entryID string
}

func planBalances(r *run) {
	s, ok := r.sheets["balances"]
	// With Include history on the opening balances are those of the history
	// start (planHistoryOpening).
	if !ok || r.req.History {
		return
	}
	rows := readBalanceRows(r, s)
	defer func() {
		for _, b := range rows {
			r.addRow("balances", rowOf(b.row, b.name, detailOf(b), b.status, b.reason))
		}
	}()
	if problem := r.dateProblem(s.table.AsOf); problem != "" {
		setRows(rows, api.StatusError, problem, "")
		return
	}
	r.planOpeningEntries(rows, r.req.Date, true, "")
}

// isOwnOpening is true when the opening balance entry of Books is the
// import's own of the day: its memo and that date. An import entry of another
// date is not this run's: it is opening balances that Books has already (a
// cutover under a history, or another Starting date), and its income and
// expenses entry, if any, has another memo that the snapshot does not see.
func (r *run) isOwnOpening(day string) bool {
	snap := r.req.Snapshot
	return snap.OpeningBalanceID != "" && snap.OpeningBalanceMemo == memoOpening && snap.OpeningBalanceDate == day
}

// planOpeningEntries plans the entries of the trial balance rows whose
// amounts are set, dated day: the opening balance entry and, with income,
// the income and expenses entry, whose part it answers (nil without income).
// It sets the status of each row that an entry holds, and of each row that
// names no account. With incomeHeld not "", the income and expenses entry
// that the run would write or post is not: each of its Ready rows is that
// Error.
func (r *run) planOpeningEntries(rows []*balanceRow, day string, withIncome bool, incomeHeld string) *entryPart {
	snap := r.req.Snapshot
	ownOpening := r.isOwnOpening(day)
	openingDraft := ownOpening && snap.OpeningBalanceStatus == "draft"
	openingExists := !openingDraft && r.booksHasOpeningEntry()
	// With the switch off the run leaves an income and expenses draft as it
	// is.
	incomeDraft := r.req.IncomeAndExpenses && snap.IncomeExpensesID != "" && snap.IncomeExpensesStatus == "draft"
	if openingExists {
		r.note(fmt.Sprintf(noteOpeningExistsF, snap.OpeningBalanceDate))
	}

	opening := &entryPart{kind: "balances", origin: "opening_balance", memo: memoOpening, day: day}
	income := &entryPart{kind: api.KindIncomeExpenses, origin: "manual", memo: fmt.Sprintf(memoIncomeF, day), day: day}
	parts := []*entryPart{opening}
	if withIncome {
		parts = append(parts, income)
	}
	var unplaced []*balanceRow
	for _, b := range rows {
		switch {
		case !b.found:
			unplaced = append(unplaced, b)
		case b.incomeExpenses:
			income.rows = append(income.rows, b)
		default:
			opening.rows = append(opening.rows, b)
		}
	}
	switch {
	case openingDraft:
		opening.existingDraft = snap.OpeningBalanceID
	case openingExists:
		opening.skip = reasonOpeningExists
		// A row that names no account belongs to neither entry; the opening
		// balances in Books leave it out too.
		setRows(unplaced, api.StatusSkipped, reasonOpeningExists, "")
	}
	switch {
	case !r.req.IncomeAndExpenses:
		income.skip = reasonNotBrought
	case incomeDraft:
		income.existingDraft = snap.IncomeExpensesID
	case snap.IncomeExpensesEntry:
		income.skip = reasonIncomeExists
	case openingExists && !ownOpening:
		// The opening entry that Books has already may hold the income and
		// expenses too; only after the import's own entry are they planned.
		income.skip = reasonOpeningExists
	}
	if incomeHeld != "" && income.skip == "" {
		income.held, income.existingDraft = incomeHeld, ""
	}

	planned := []*entryPart{}
	for _, part := range parts {
		switch {
		case part.held != "":
			// A row that is Skipped or an Error for itself keeps its reason.
			setRows(readyRows(part.rows), api.StatusError, part.held, "")
		case part.skip != "":
			// A row that is Skipped for itself (no balance) keeps its reason:
			// the entry would not hold it either.
			setRows(notSkipped(part.rows), api.StatusSkipped, part.skip, "")
		case part.existingDraft != "":
			// An Error or Skipped row keeps its status: the earlier run wrote
			// only the Ready rows.
			setRows(readyRows(part.rows), api.StatusReady, "", detailEarlierRun)
		default:
			planned = append(planned, part)
		}
	}
	// An entry with no line needs no Opening Balance Equity account (spec
	// 10.2.2): its rows are Skipped `no balance` by planEntry.
	obe, problem := r.openingBalanceEquity()
	if r.hasLine(planned) && problem != "" {
		for _, part := range planned {
			setRows(part.rows, api.StatusError, problem, "")
		}
		if !openingExists {
			setRows(unplaced, api.StatusError, problem, "")
		}
		planned = nil
	}
	for _, part := range parts {
		switch {
		case part.existingDraft != "":
			r.postDraft(part)
		case contains(planned, part):
			r.planEntry(part, obe)
		}
	}
	if !withIncome {
		return nil
	}
	return income
}

// booksHasOpeningEntry is true when Books has an opening balance entry,
// posted or draft, of any memo and date.
func (r *run) booksHasOpeningEntry() bool {
	snap := r.req.Snapshot
	return snap.OpeningBalanceID != "" || snap.OpeningBalanceDate != ""
}

// readyRows is the Ready rows of rows, in file order.
func readyRows(rows []*balanceRow) []*balanceRow {
	var ready []*balanceRow
	for _, b := range rows {
		if b.status == api.StatusReady {
			ready = append(ready, b)
		}
	}
	return ready
}

// notSkipped is the rows of rows that are not Skipped, in file order.
func notSkipped(rows []*balanceRow) []*balanceRow {
	var out []*balanceRow
	for _, b := range rows {
		if b.status != api.StatusSkipped {
			out = append(out, b)
		}
	}
	return out
}

// hasLine is true when a Ready row of the parts gives a line.
func (r *run) hasLine(parts []*entryPart) bool {
	for _, part := range parts {
		for _, b := range part.rows {
			if b.status == api.StatusReady && r.lineAmount(part, b) != 0 {
				return true
			}
		}
	}
	return false
}

// lineAmount is the line of a Ready row in the entry of its part: its amount,
// less the opening stock of the items on its account in the opening balance
// entry, which Books posts itself.
func (r *run) lineAmount(part *entryPart, b *balanceRow) int64 {
	if items, stocked := r.openingValues[b.account.id]; stocked && part.kind == "balances" {
		return b.amount - items
	}
	return b.amount
}

func contains(parts []*entryPart, part *entryPart) bool {
	for _, p := range parts {
		if p == part {
			return true
		}
	}
	return false
}

// readBalanceRows applies the rules of each trial balance row that need no
// other row: the account, the amounts, an inactive account (Skipped with no
// amount), a second row of one account, and a row with no amount.
func readBalanceRows(r *run, s sheet) []*balanceRow {
	var rows []*balanceRow
	byAccount := firstRows{}
	for _, row := range s.table.Rows {
		b := &balanceRow{row: row, name: strings.TrimSpace(s.cell(row, "account"))}
		rows = append(rows, b)
		readBalanceRow(r, s, b, byAccount)
		if b.found && b.incomeExpenses {
			r.hasIncomeExpenses = true
		}
	}
	return rows
}

func readBalanceRow(r *run, s sheet, b *balanceRow, byAccount firstRows) {
	fail := func(reason string) { b.status, b.reason = api.StatusError, reason }
	if b.name == "" {
		fail(msgNoName)
		return
	}
	account, problem := r.findReportAccount(b.name)
	if problem != "" {
		fail(problem)
		return
	}
	b.account, b.found, b.incomeExpenses = account, true, !balanceSheetTypes[account.typ]
	debitText, creditText := strings.TrimSpace(s.cell(b.row, "debit")), strings.TrimSpace(s.cell(b.row, "credit"))
	debit, ok := centsOrZero(debitText)
	if !ok {
		fail(msgDebitAmount)
		return
	}
	credit, ok := centsOrZero(creditText)
	if !ok {
		fail(msgCreditAmount)
		return
	}
	// Before the inactive rule: a second row of an inactive account is a
	// duplicate, or a history run would derive each row on its own.
	if first, twice := byAccount.earlier(account.id, b.row.Number); twice {
		fail(fmt.Sprintf(msgSameNameF, first))
		return
	}
	// Spec 4.1.6: a row of an account that is inactive in Books gives no
	// line when its amount is blank or 0.
	if account.inactive {
		if debit == credit {
			b.status, b.reason = api.StatusSkipped, reasonNoBalance
			return
		}
		b.inactiveAmount, b.hasInactive = debit-credit, true
		fail(fmt.Sprintf(msgInactiveF, b.name))
		return
	}
	if debitText == "" && creditText == "" {
		b.status, b.reason = api.StatusSkipped, reasonNoBalance
		return
	}
	b.amount = debit - credit
	b.status = api.StatusReady
}

// centsOrZero reads an amount cell, 0 for a blank cell.
func centsOrZero(text string) (int64, bool) {
	if text == "" {
		return 0, true
	}
	return ParseCents(text)
}

// setRows gives every row the status, the reason and, when detail is not "",
// the detail.
func setRows(rows []*balanceRow, status, reason, detail string) {
	for _, b := range rows {
		b.status, b.reason = status, reason
		if detail != "" {
			b.detail = detail
		}
	}
}

// detailOf is the detail of a trial balance row: what the run does with it,
// else its amount.
func detailOf(b *balanceRow) []string {
	switch {
	case b.detail != "":
		return []string{b.detail}
	case b.status == api.StatusReady:
		return []string{amountText(b.amount)}
	}
	return nil
}

// openingBalanceEquity answers the one account of the plan or of Books with
// the detail type opening_balance_equity, or the reason of an Error.
func (r *run) openingBalanceEquity() (accountRef, string) {
	found := map[string]accountRef{}
	for _, a := range r.accounts {
		if a.detail == "opening_balance_equity" {
			found[a.id] = a
		}
	}
	switch len(found) {
	case 0:
		return accountRef{}, msgNoOBE
	case 1:
	default:
		return accountRef{}, msgManyOBE
	}
	for _, a := range found {
		if a.inactive {
			return accountRef{}, fmt.Sprintf(msgInactiveF, a.fullName)
		}
		return a, ""
	}
	return accountRef{}, msgNoOBE
}

// entryLine is one line of a planned entry.
type entryLine struct {
	account string
	amount  int64
	// row is the file row of the line, and name the account name of the
	// write.
	row  *balanceRow
	name string
}

// planEntry writes the entry of a part: a line for each Ready row with an
// amount, in file order, and the Opening Balance Equity line last, which is
// minus the sum of the other lines, so the entry balances. The QuickBooks row
// of Opening Balance Equity gets no line of its own: Books posts the opening
// stock of the items against Opening Balance Equity
// (../books/server/stock_posting.go), so with income and expenses brought,
// that stock and the lines of the two entries bring the account to its
// QuickBooks balance.
func (r *run) planEntry(part *entryPart, obe accountRef) {
	ready, lines, notes := r.entryLines(part, obe)
	if len(lines) == 0 {
		return
	}
	for _, n := range notes {
		r.note(n)
	}
	// Books refuses a post to an inactive account (../books/server/posting.go:219):
	// the account of each row with an amount and Opening Balance Equity are
	// used (spec 4.1.2).
	r.use(obe.id)
	for _, b := range ready {
		if b.amount != 0 {
			r.use(b.account.id)
		}
	}
	entryID := r.id()
	part.entryID = entryID
	first := ready[0].row.Number
	create := api.WriteGroup{Kind: part.kind, Done: []api.KindCount{}, Writes: []api.RecordWrite{{
		Op: api.OpCreate, Collection: "books_journal_entries", ID: entryID,
		Body: body(map[string]any{
			"id": entryID, "date": part.day, "status": "draft", "origin": part.origin, "doc_type": "journal", "memo": part.memo,
		}),
		Row: first, Name: part.memo, Kind: "balances",
	}}}
	for i, line := range lines {
		id := r.id()
		debit, credit := line.amount, int64(0)
		if line.amount < 0 {
			debit, credit = 0, -line.amount
		}
		create.Writes = append(create.Writes, api.RecordWrite{
			Op: api.OpCreate, Collection: "books_journal_lines", ID: id,
			Body: body(map[string]any{
				"id": id, "entry": entryID, "account": line.account, "debit": debit, "credit": credit, "position": i + 1,
			}),
			Row: line.row.row.Number, Name: line.name, Kind: "balances",
		})
	}
	r.addGroup(create)
	r.addGroup(postGroup(part, entryID, first, len(ready)))
}

// entryLines builds the lines of the entry of a part from its rows: the
// Ready rows of the part, the lines (a line for each Ready row with an
// amount, in row order, and the Opening Balance Equity line last), and the
// inventory difference notes, which are added only when the entry is
// written. It writes no group: a later planner that adds rows to a part calls
// it again (the income and expenses entry of a history, spec 10.4.4). It
// applies the limits of an entry to the rows, so every caller gets them: with
// more lines than Books takes the Ready rows are an Error, with fewer than an
// entry needs they are Skipped `no balance`; either way it answers no lines.
func (r *run) entryLines(part *entryPart, obe accountRef) ([]*balanceRow, []entryLine, []string) {
	ready, lines, notes := r.buildLines(part, obe)
	switch {
	case len(lines) > maxEntryLines:
		setRows(ready, api.StatusError, fmt.Sprintf(msgTooManyLinesF, len(lines)), "")
		return ready, nil, nil
	case len(lines) < minEntryLines:
		setRows(ready, api.StatusSkipped, reasonNoBalance, "")
		return ready, nil, nil
	}
	return ready, lines, notes
}

// buildLines is entryLines before the limits of an entry.
func (r *run) buildLines(part *entryPart, obe accountRef) ([]*balanceRow, []entryLine, []string) {
	var ready []*balanceRow
	var lines []entryLine
	var sum int64
	var obeRow *balanceRow
	var notes []string
	for _, b := range part.rows {
		if b.status != api.StatusReady {
			continue
		}
		ready = append(ready, b)
		if b.account.id == obe.id {
			obeRow = b
			continue
		}
		amount := r.lineAmount(part, b)
		if items, stocked := r.openingValues[b.account.id]; stocked && part.kind == "balances" && amount != 0 {
			notes = append(notes, fmt.Sprintf(noteInventoryDiffF, b.name, centsText(b.amount), centsText(items), centsText(amount)))
		}
		if amount != 0 {
			lines = append(lines, entryLine{account: b.account.id, amount: amount, row: b, name: b.name})
			sum += amount
		}
	}
	if sum != 0 {
		row := obeRow
		if row == nil {
			row = ready[len(ready)-1]
		}
		lines = append(lines, entryLine{account: obe.id, amount: -sum, row: row, name: obe.fullName})
	}
	return ready, lines, notes
}

// postDraft posts the draft an earlier run wrote and stopped before posting.
func (r *run) postDraft(part *entryPart) {
	first := 0
	if len(part.rows) > 0 {
		first = part.rows[0].row.Number
	}
	r.addGroup(postGroup(part, part.existingDraft, first, len(readyRows(part.rows))))
}

// postGroup is the transaction that posts a draft entry. It cannot be the
// transaction of the creates: an insert and an update of one row in one
// transaction become one insert.
func postGroup(part *entryPart, entryID string, row, done int) api.WriteGroup {
	group := api.WriteGroup{Kind: part.kind, Done: []api.KindCount{}, Writes: []api.RecordWrite{{
		Op: api.OpUpdate, Collection: "books_journal_entries", ID: entryID, Body: postedBody,
		Row: row, Name: part.memo, Kind: "balances",
	}}}
	if done > 0 {
		group.Done = append(group.Done, api.KindCount{Kind: part.kind, Rows: done})
	}
	return group
}

// amountText is a trial balance amount for the row detail: "1,201.00 debit".
func amountText(cents int64) string {
	switch {
	case cents > 0:
		return centsText(cents) + " debit"
	case cents < 0:
		return centsText(-cents) + " credit"
	}
	return centsText(0)
}

// centsText is cents as dollars with thousands commas: -1234567 is
// "-12,345.67".
func centsText(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	whole := strconv.FormatInt(cents/100, 10)
	var grouped strings.Builder
	for i, digit := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(digit)
	}
	return fmt.Sprintf("%s%s.%02d", sign, grouped.String(), cents%100)
}
