package qbo

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The history before the starting date: each transaction of the Journal file
// becomes one posted journal entry (the full history design, sections 3 and 4).

// The Books bounds of a journal entry's memo and of a line's memo
// (../books/pb-migrations/2100000002_create_books_ledger.js).
const (
	maxMemoLength     = 4000
	maxLineMemoLength = 1000
)

const (
	reasonHistoryOff   = "Include history is off"
	reasonAfterStart   = "after the starting date"
	reasonNoAmounts    = "the transaction has no amounts"
	noteNoJournal      = "Include history is on and there is no Journal file. Add the Journal report (All Dates), or turn Include history off."
	msgNoJournal       = "The Journal file is missing."
	msgHistoryLinesF   = "Books takes at most 1,000 lines in one entry; the transaction has %d."
	msgHistoryIDF      = "The transaction id %q has a space or a bracket."
	msgVoidEntryF      = "Void the entry %s in Books, then import again."
	msgDeleteDraft     = "Delete the draft of this transaction in Books, then import again."
	detailNoCustomerF  = "The name %s is not a customer in Books."
	detailNoVendorF    = "The name %s is not a vendor in Books."
	detailPartyOffF    = "%s is inactive in Books: the line has no name."
	historyFlagOpen    = "open"
	historyFlagStock   = "stock"
	historyMemoStarter = "QuickBooks"
)

// historyKinds are the ids of the four kinds of a full history.
var historyKinds = []string{api.KindHistory, api.KindInventoryHistory, api.KindOpenInvoices, api.KindUnpaidBills}

var (
	historyTailPattern = regexp.MustCompile(`\[QB ([^\]\s]+)((?: open| stock)*)\]$`)
	historyIDPattern   = regexp.MustCompile(`^[^\]\s]+$`)
)

// historyEntryLine is one line of a history entry with its Books account and
// its customer or vendor.
type historyEntryLine struct {
	historyLine
	account          accountRef
	customer, vendor string
	// id is the id of the line's record when the settles match gave it one;
	// settles is the id of the line that this line settles, or "".
	id, settles string
}

// historyEntry is one transaction of the Journal file and what the plan does
// with it.
type historyEntry struct {
	Block historyBlock
	// order is the place of the block in the joined Journal files.
	order int
	// Lines are the lines of the block with their Books accounts. Out are the
	// lines the entry is written with: the inventory history moves a line to a
	// clearing account, and an open invoice or bill splits one.
	Lines []historyEntryLine
	Out   []historyEntryLine
	// status is "" until the plan knows what it does with the entry.
	status, reason string
	details        []string
	// open is true when an open invoice or an unpaid bill was matched to the
	// entry, and stock when an inventory adjustment was.
	open, stock bool
	// draft is the id of the draft an earlier run wrote, which the plan posts.
	draft string
	// held is true when Books holds an entry of an earlier run for the
	// transaction, ref (spec 13.3.1), whatever the status of the transaction.
	held bool
	ref  api.HistoryEntryRef
	// memo, when set, is the memo of the entry before its tail, in place of
	// historyMemo; rowName, when set, is its name in the review and in the
	// writes. A party entry (spec 10.4) has both: it is no Journal block.
	memo, rowName string
	// party is true for a party entry. afterOpening is true for a party entry
	// with the Error msgPartyAfterOpening: it is no settle target, and its
	// Error does not spread to a payment (spec 10.4).
	party, afterOpening bool
	// stockHeld is true when the stock spread made the entry an Error with
	// msgEntryStockF: a row of its key in the Inventory history file has an
	// error (spec 10.4.9). An entry that was an Error before stays false.
	stockHeld bool
}

// name is the name of the entry's transaction in the review.
func (e *historyEntry) name() string {
	if e.rowName != "" {
		return e.rowName
	}
	return historyName(e.Block)
}

func (e *historyEntry) fail(reason string) {
	if e.status != api.StatusError {
		e.status, e.reason = api.StatusError, reason
	}
}

// inBooks is true for an entry that Books holds after the run: one the run
// writes or posts, and one an earlier run posted.
func (e *historyEntry) inBooks() bool {
	return e.status == api.StatusReady || (e.status == api.StatusSkipped && e.reason == reasonExists)
}

// flags are the flags of the entry's memo tail, in the order of the tail.
func (e *historyEntry) flags() []string {
	var flags []string
	if e.open {
		flags = append(flags, historyFlagOpen)
	}
	if e.stock {
		flags = append(flags, historyFlagStock)
	}
	return flags
}

// historyTailText is the tail of a memo: "[QB 131]", "[QB 131 open stock]".
func historyTailText(id string, flags ...string) string {
	return api.MemoHistoryMarker + strings.Join(append([]string{id}, flags...), " ") + "]"
}

// historyTail reads the tail of a memo of a history record: QuickBooks' id of
// the transaction and the flags.
func historyTail(memo string) (id string, open, stock bool, ok bool) {
	m := historyTailPattern.FindStringSubmatch(memo)
	if m == nil {
		return "", false, false, false
	}
	return m[1], strings.Contains(m[2], " "+historyFlagOpen), strings.Contains(m[2], " "+historyFlagStock), true
}

// historyTitle is "Invoice 1002": the type and the number of a transaction.
func historyTitle(typ, number string) string {
	return strings.TrimSpace(typ + " " + number)
}

// historyMemo is the memo of the entry of a block: "QuickBooks <type> <num> ·
// <name> · <description of the first line> [QB <id>]", without the parts that
// are blank. The text before the tail is cut so the memo fits the Books bound.
func historyMemo(b historyBlock, flags ...string) string {
	parts := []string{strings.TrimSpace(historyMemoStarter + " " + historyTitle(b.Type, b.Number))}
	if b.Name != "" {
		parts = append(parts, b.Name)
	}
	if len(b.Lines) > 0 && b.Lines[0].Description != "" {
		parts = append(parts, b.Lines[0].Description)
	}
	return historyMemoWith(strings.Join(parts, " · "), b.ID, flags...)
}

// historyMemoWith is the text with the tail of the id and the flags, the text
// cut so the memo fits the Books bound.
func historyMemoWith(text, id string, flags ...string) string {
	tail := historyTailText(id, flags...)
	text, _ = cut(text, maxMemoLength-utf8.RuneCountInString(tail)-1)
	return strings.TrimSpace(text) + " " + tail
}

// historyName is the name of a transaction in the review: "Invoice 1002 ·
// Hank's Kayak Rentals".
func historyName(b historyBlock) string {
	var parts []string
	for _, part := range []string{historyTitle(b.Type, b.Number), b.Name} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return fmt.Sprintf("Row %d", b.Row)
	}
	return strings.Join(parts, " · ")
}

// planFullHistory plans the four history kinds. With Include history off each
// of their rows is Skipped. With it on, the Journal file is required.
func planFullHistory(r *run) {
	if !r.req.History {
		r.skipHistoryKinds()
		return
	}
	if _, ok := r.sheets[api.KindHistory]; !ok {
		r.note(noteNoJournal)
		for _, kind := range historyKinds {
			if s, has := r.sheets[kind]; has {
				for _, row := range s.table.Rows {
					r.addRow(kind, rowOf(row, historyRowName(s, row), nil, api.StatusError, msgNoJournal))
				}
			}
		}
		if s, has := r.sheets[api.KindBalances]; has {
			for _, row := range s.table.Rows {
				r.addRow(api.KindBalances, rowOf(row, strings.TrimSpace(s.cell(row, "account")), nil, api.StatusError, msgNoJournal))
			}
		}
		return
	}
	planHistory(r)
	checkReportSums(r)
	r.checkUnread()
	planPartyOpenings(r)
	stock := matchHistoryStock(r)
	open := matchHistoryOpen(r)
	// Before settleHistory, which holds the new transactions on it.
	r.openingLinesDiffer = openingLinesDiffer(r)
	useHistory(r)
	settleHistory(r)
	stock.settle(r)
	open.settle(r)
	settle := matchHistorySettles(r)
	// An Error of a row of another history file is an Error of its
	// transaction, and the reverse, and an Error of a target is an Error of
	// the transaction that settles it: carry them on until nothing changes.
	for changed := true; changed; {
		a, b, c := stock.spread(), open.spread(), settle.spread()
		changed = a || b || c
	}
	finishHistory(r)
	stock.finish(r)
	open.finish(r)
	r.emitSetup()
	open.emitProduct(r)
	r.emitDocs()
	partyOpeningLess(r)
	planHistoryOpening(r)
}

// skipHistoryKinds makes each row of a history file Skipped: the user gave the
// file and left Include history off.
func (r *run) skipHistoryKinds() {
	for _, kind := range historyKinds {
		s, ok := r.sheets[kind]
		if !ok {
			continue
		}
		if kind == api.KindHistory {
			for _, b := range r.journalBlocks() {
				r.addRow(kind, api.PlanRow{Row: b.Row, Name: historyName(b), Status: api.StatusSkipped, Reason: reasonHistoryOff, File: r.rowFile(b)})
			}
			continue
		}
		for _, row := range s.table.Rows {
			r.addRow(kind, rowOf(row, historyRowName(s, row), nil, api.StatusSkipped, reasonHistoryOff))
		}
	}
}

// historyRowName is the name of a row of a history file that the plan does not
// read further: its type and number.
func historyRowName(s sheet, row Row) string {
	if name := historyTitle(strings.TrimSpace(s.cell(row, "type")), strings.TrimSpace(s.cell(row, "number"))); name != "" {
		return name
	}
	return fmt.Sprintf("Row %d", row.Number)
}

// planHistory reads the transactions of the Journal files, joined, and
// applies the rules that need no other file and no Books record: the date,
// the problems of the block, the accounts and the names.
func planHistory(r *run) {
	for i, b := range r.journalBlocks() {
		e := &historyEntry{Block: b, order: i}
		r.history = append(r.history, e)
		readHistoryEntry(r, e)
	}
}

func readHistoryEntry(r *run, e *historyEntry) {
	b := e.Block
	switch {
	case b.Day != "" && b.Day > r.req.Date:
		e.status, e.reason = api.StatusSkipped, reasonAfterStart
	case b.Day != "" && b.Day < r.historyStart:
		e.status, e.reason = api.StatusSkipped, reasonBeforeStart
	case b.Problem != "":
		e.fail(b.Problem)
	case b.Empty:
		e.status, e.reason = api.StatusSkipped, reasonNoAmounts
	case !historyIDPattern.MatchString(b.ID):
		e.fail(fmt.Sprintf(msgHistoryIDF, b.ID))
	case len(b.Lines) > maxEntryLines:
		e.fail(fmt.Sprintf(msgHistoryLinesF, len(b.Lines)))
	}
	if e.status != "" {
		return
	}
	for _, line := range b.Lines {
		account, problem := r.historyAccount(line.Account)
		if problem != "" {
			e.fail(problem)
			return
		}
		out := historyEntryLine{historyLine: line, account: account}
		// Spec 7.2: a Desktop line names its own party; an Online block names
		// the party of all its lines.
		name := b.Name
		if r.source == api.SourceDesktop {
			name = line.Name
		}
		switch account.typ {
		case "accounts_receivable":
			out.customer = r.historyParty(e, name, r.customers, r.inactiveCustomers, detailNoCustomerF)
		case "accounts_payable":
			out.vendor = r.historyParty(e, name, r.vendors, r.inactiveVendors, detailNoVendorF)
		}
		e.Lines = append(e.Lines, out)
	}
	e.Out = append([]historyEntryLine{}, e.Lines...)
}

// historyParty answers the id of the customer or vendor that name is, or ""
// with a detail on the entry: Books refuses an inactive name on a line, and a
// name it does not have cannot be on one.
func (r *run) historyParty(e *historyEntry, name string, byName map[string]string, inactive map[string]bool, noneF string) string {
	if name == "" {
		return ""
	}
	id, ok := byName[r.foldName(name)]
	detail := ""
	switch {
	case !ok:
		detail = fmt.Sprintf(noneF, name)
	case inactive[id]:
		detail = fmt.Sprintf(detailPartyOffF, name)
	default:
		return id
	}
	for _, d := range e.details {
		if d == detail {
			return ""
		}
	}
	e.details = append(e.details, detail)
	return ""
}

// settleHistory applies the rules that need the Books records: an entry that
// an earlier run wrote, the close date, and an opening balance entry.
func settleHistory(r *run) {
	stored := storedHistoryEntries(r)
	closeDate := r.req.Snapshot.CloseDate
	for _, e := range r.history {
		e.ref, e.held = stored[e.Block.ID]
		if e.status != "" {
			continue
		}
		ref, exists := e.ref, e.held
		_, open, stock, _ := historyTail(ref.Memo)
		switch {
		case exists && ((e.open && !open) || (e.stock && !stock)):
			if ref.Status == "draft" || ref.Number == "" {
				e.fail(msgDeleteDraft)
			} else {
				e.fail(fmt.Sprintf(msgVoidEntryF, ref.Number))
			}
		case exists && ref.Status != "draft":
			e.status, e.reason = api.StatusSkipped, reasonExists
		// Spec 10.2.7: while the opening lines in Books differ from the
		// files', each transaction of the period that Books does not hold
		// would put the difference in Books a second way; it waits for the
		// void, a draft of an earlier run too. A party entry is no period
		// transaction: its rules are those of spec 10.4.
		case r.openingLinesDiffer && !e.party:
			e.fail(msgOpeningLinesDiffer)
		// A draft keeps the split of its flags: posted with a flag the file no
		// longer asks for, it leaves a clearing account unbalanced.
		case exists && ((open && !e.open) || (stock && !e.stock)):
			e.fail(msgDeleteDraft)
		// Spec 10.1.4: a close date on or after the opening day closes the
		// whole period.
		case closeDate != "" && r.openingDay != "" && r.openingDay <= closeDate:
			e.fail(fmt.Sprintf(msgClosedF, closeDate))
		// Spec 10.2.7: on top of opening balances that are not the history's
		// own, the period would bring their amounts a second time. The
		// history's own entry holds only the balances before the period.
		case r.foreignOpening():
			e.fail(msgHistoryForeignOpening)
		// Spec 10.4: the opening balance entry is written after the party
		// entries and is less only those that Books got (partyOpeningLess).
		// In Books without the party's entry, it holds the party's balance in
		// the account's total: the entry, or its documents, would count it
		// two times.
		case e.party && !exists && r.isOwnOpening(r.openingDay):
			e.fail(msgPartyAfterOpening)
			e.afterOpening = true
		case exists:
			e.draft = ref.ID
		}
	}
}

// storedHistoryEntries is the entries of earlier runs that Books holds, by the
// id of their tail.
func storedHistoryEntries(r *run) map[string]api.HistoryEntryRef {
	stored := map[string]api.HistoryEntryRef{}
	for _, ref := range r.req.Snapshot.HistoryEntries {
		if id, _, _, ok := historyTail(ref.Memo); ok {
			// The snapshot has no order: a posted entry wins over a draft of
			// the same id, or the plan would post a second copy.
			if prev, taken := stored[id]; !taken || (prev.Status == "draft" && ref.Status != "draft") {
				stored[id] = ref
			}
		}
	}
	return stored
}

// finishHistory makes each entry that is still open Ready, adds its record to
// the documents of the run, and adds the row of each transaction.
func finishHistory(r *run) {
	for _, e := range r.history {
		if e.status == "" {
			e.status = api.StatusReady
			r.docs = append(r.docs, r.entryDoc(e))
			for _, line := range e.Out {
				r.useAccount(line.account.id)
			}
		}
		b := e.Block
		details := e.details
		if e.status == api.StatusReady {
			details = append([]string{b.Day + ", " + centsText(historyTotal(e.Out)) + "."}, details...)
		}
		r.addRow(api.KindHistory, api.PlanRow{
			Row: b.Row, Name: e.name(), Detail: strings.Join(details, " "), Status: e.status, Reason: e.reason,
			File: r.rowFile(b),
		})
	}
}

// historyTotal is the sum of the debits of the lines.
func historyTotal(lines []historyEntryLine) int64 {
	var total int64
	for _, line := range lines {
		total += line.Debit
	}
	return total
}

// entryDoc is the journal entry of a transaction: a draft with its lines, then
// the post. An entry that an earlier run left as a draft is only posted.
func (r *run) entryDoc(e *historyEntry) plannedDoc {
	b := e.Block
	name := e.name()
	memo := historyMemo(b, e.flags()...)
	if e.memo != "" {
		memo = historyMemoWith(e.memo, b.ID, e.flags()...)
	}
	doc := plannedDoc{
		day: b.Day, rank: docRankEntry, order: e.order, kind: api.KindHistory,
		done: []api.KindCount{{Kind: api.KindHistory, Rows: 1}},
	}
	id := e.draft
	if id != "" {
		e.details = append(e.details, detailEarlierRun)
	} else {
		id = r.id()
		doc.creates = append(doc.creates, api.RecordWrite{
			Op: api.OpCreate, Collection: "books_journal_entries", ID: id,
			Body: body(map[string]any{
				"id": id, "date": b.Day, "status": "draft", "origin": "manual", "doc_type": "journal",
				"memo": memo,
			}),
			Row: b.Row, Name: name, Kind: api.KindHistory,
		})
		for i, line := range e.Out {
			lineID := line.id
			if lineID == "" {
				lineID = r.id()
			}
			memo, _ := cut(line.Description, maxLineMemoLength)
			doc.creates = append(doc.creates, api.RecordWrite{
				Op: api.OpCreate, Collection: "books_journal_lines", ID: lineID,
				Body: body(map[string]any{
					"id": lineID, "entry": id, "account": line.account.id, "debit": line.Debit, "credit": line.Credit,
					"position": i + 1, "memo": memo, "customer": line.customer, "vendor": line.vendor,
					"settles": line.settles,
				}),
				Row: line.Row, Name: name, Kind: api.KindHistory,
			})
		}
	}
	doc.post = api.RecordWrite{
		Op: api.OpUpdate, Collection: "books_journal_entries", ID: id, Body: postedBody,
		Row: b.Row, Name: name, Kind: api.KindHistory,
	}
	return doc
}
