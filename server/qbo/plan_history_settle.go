package qbo

import (
	"fmt"
	"sort"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// msgSettleTargetF names the transaction of a target that has an Error (spec
// 13.3.5).
const msgSettleTargetF = "This transaction pays or credits %s, which has an error."

// historySettle is the match of the receivable and payable lines of the
// history (spec 13.2): the lines that can pair, where each one is, and the
// pairs with their two transactions.
type historySettle struct {
	lines []settleLine
	// at is the place of each line of lines: its transaction and its index
	// in the transaction's Out before the split.
	at    []historyLineAt
	pairs []historyPair
	// links hold a transaction to a target with no pair, so that an Error of
	// the target spreads to it: a stored draft to the transaction of each line
	// that its lines settle, and a transaction to a party entry with an Error
	// (holdForParties). pair is not set.
	links []historyPair
}

// historyLineAt is the place of a line of the match. A stored line has no
// place in Out: its index is -1.
type historyLineAt struct {
	entry *historyEntry
	index int
}

// historyPair is one pair of matchSettles with the transaction of each line.
type historyPair struct {
	pair            settlePair
	settler, target *historyEntry
}

// matchHistorySettles pairs the receivable and payable lines of the
// transactions that the run writes, and splits each settling line in its
// transaction: the rest stays in the line's place, and one line for each pair
// follows it with settles set (spec 13.2.5). A transaction that Books holds
// takes part with the lines of the snapshot (spec 13.3). It runs after the
// open split and settleHistory.
func matchHistorySettles(r *run) *historySettle {
	h := &historySettle{}
	books := readStoredLines(r)
	for _, e := range r.history {
		if e.held {
			h.addStored(e, books)
			continue
		}
		// A party entry after the opening entry is no target: the opening
		// entry in Books is already less the payments of the period, so they
		// come in and stay unsettled.
		if len(e.Out) == 0 || e.afterOpening || (e.status != "" && e.status != api.StatusError) {
			continue
		}
		for i := range e.Out {
			line := &e.Out[i]
			key, amount := settleKeyOf(*line)
			if key == "" {
				continue
			}
			line.id = r.id()
			h.lines = append(h.lines, settleLine{
				key: key, entry: e.Block.ID, id: line.id, day: e.Block.Day, order: e.order, position: i,
				debit: line.Debit > 0, amount: amount, open: amount,
			})
			h.at = append(h.at, historyLineAt{entry: e, index: i})
		}
	}
	for _, p := range matchSettles(h.lines) {
		h.pairs = append(h.pairs, historyPair{pair: p, settler: h.at[p.settler].entry, target: h.at[p.target].entry})
	}
	h.holdForParties(r)
	h.split(r)
	return h
}

// holdForParties links each transaction that would settle the line of a party
// entry with an Error (spec 10.4) to that entry: nothing pairs with the
// entry, but once the user corrects it its line is the oldest of the party
// (history spec 13), so a transaction written now would settle the wrong
// line. Nothing pairs with an entry that has no line, nor with a stored draft
// (addStored offers no line of a draft, ruling 59). A line of the party that
// settles, or that pays or credits (a credit of A/R, a debit of A/P), holds
// its transaction; spread makes it an Error, as for a stored draft. A party
// of a side with no party entries (partyOpening.held) holds the same lines:
// they take the side's Error, as there is no entry to link.
func (h *historySettle) holdForParties(r *run) {
	failed := map[string]*partyOpening{}
	for _, p := range r.partyOpenings {
		if p.held != "" {
			failed[p.side.accountType+"/"+p.partyID] = p
			continue
		}
		e := p.entry
		if e == nil || e.status != api.StatusError || e.afterOpening {
			continue
		}
		draft := e.held && e.ref.Status == "draft"
		if draft || (!e.held && len(e.Out) == 0) {
			failed[p.side.accountType+"/"+p.partyID] = p
		}
	}
	if len(failed) == 0 {
		return
	}
	settles := map[int]bool{}
	for _, p := range h.pairs {
		settles[p.pair.settler] = true
	}
	for i, line := range h.lines {
		p := failed[line.key]
		if p == nil || line.stored {
			continue
		}
		pays := line.debit == (p.side == unpaidBillsSide)
		switch {
		case !pays && !settles[i]:
		case p.held != "":
			h.at[i].entry.failPending(p.held)
		default:
			h.links = append(h.links, historyPair{settler: h.at[i].entry, target: p.entry})
		}
	}
}

// storedLines are the history lines of the snapshot.
type storedLines struct {
	byEntry map[string][]api.HistoryLineRef
	ids     map[string]api.HistoryLineRef
	// settled is the sum of the stored lines that settle each line, of posted
	// entries and of drafts; a reversed entry settles nothing.
	settled  map[string]int64
	reversed map[string]bool
	// holders are the transactions that Books holds, by Books entry id.
	holders map[string]*historyEntry
	types   map[string]string
}

func readStoredLines(r *run) storedLines {
	s := r.req.Snapshot
	books := storedLines{
		byEntry: map[string][]api.HistoryLineRef{}, ids: map[string]api.HistoryLineRef{},
		settled: map[string]int64{}, reversed: map[string]bool{},
		holders: map[string]*historyEntry{}, types: map[string]string{},
	}
	for _, id := range s.HistoryReversed {
		books.reversed[id] = true
	}
	for _, l := range s.HistoryLines {
		books.byEntry[l.Entry] = append(books.byEntry[l.Entry], l)
		books.ids[l.ID] = l
		// The reversal of a settling entry files its line under the same
		// item, so what the entry settled is open again (spec 13.1.6).
		if l.Settles != "" && !books.reversed[l.Entry] {
			books.settled[l.Settles] += l.Debit + l.Credit
		}
	}
	for _, a := range s.Accounts {
		books.types[a.ID] = a.Type
	}
	for _, e := range r.history {
		if e.held {
			books.holders[e.ref.ID] = e
		}
	}
	return books
}

// addStored adds the lines of a transaction that Books holds. A posted entry
// that no entry reverses offers what is open of each line that settles
// nothing; a stored line is never split. A draft takes no new pair: a line of
// it that settles a line the snapshot does not hold makes it an Error (spec
// 13.3.6), and its links are kept for spread.
func (h *historySettle) addStored(e *historyEntry, books storedLines) {
	lines := books.byEntry[e.ref.ID]
	if e.ref.Status == "draft" {
		for _, l := range lines {
			if l.Settles == "" {
				continue
			}
			target, ok := books.ids[l.Settles]
			if !ok {
				e.failPending(msgDeleteDraft)
				continue
			}
			if holder := books.holders[target.Entry]; holder != nil {
				h.links = append(h.links, historyPair{settler: e, target: holder})
			}
		}
		return
	}
	if books.reversed[e.ref.ID] {
		return
	}
	for _, l := range lines {
		if l.Settles != "" {
			continue
		}
		key, amount := settleKeyOf(historyEntryLine{
			historyLine: historyLine{Debit: l.Debit, Credit: l.Credit},
			account:     accountRef{id: l.Account, typ: books.types[l.Account]},
			customer:    l.Customer, vendor: l.Vendor,
		})
		open := amount - books.settled[l.ID]
		if key == "" || open <= 0 {
			continue
		}
		h.lines = append(h.lines, settleLine{
			key: key, entry: e.Block.ID, id: l.ID, day: e.Block.Day, order: e.order, position: l.Position,
			debit: l.Debit > 0, stored: true, amount: amount, open: open,
		})
		h.at = append(h.at, historyLineAt{entry: e, index: -1})
	}
}

// spread makes a transaction that settles a line of a transaction with an
// Error an Error too (spec 13.3.5). It answers whether a transaction changed;
// the driver calls it until nothing changes.
func (h *historySettle) spread() bool {
	if h == nil {
		return false
	}
	changed := false
	for _, links := range [][]historyPair{h.pairs, h.links} {
		for _, p := range links {
			if p.target.status == api.StatusError {
				changed = p.settler.failPending(fmt.Sprintf(msgSettleTargetF, p.target.name())) || changed
			}
		}
	}
	return changed
}

// settleKeyOf is the group of a line that can pair, an A/R line with its
// customer or an A/P line with its vendor, and its amount; "" for any other.
func settleKeyOf(line historyEntryLine) (string, int64) {
	amount := line.Debit + line.Credit
	if amount <= 0 || (line.Debit > 0 && line.Credit > 0) {
		return "", 0
	}
	switch {
	case line.account.typ == "accounts_receivable" && line.customer != "":
		return line.account.typ + "/" + line.customer, amount
	case line.account.typ == "accounts_payable" && line.vendor != "":
		return line.account.typ + "/" + line.vendor, amount
	}
	return "", 0
}

// split writes the pairs into the lines of each settling transaction.
func (h *historySettle) split(r *run) {
	parts := map[*historyEntry]map[int][]settlePair{}
	for _, p := range h.pairs {
		at := h.at[p.pair.settler]
		if parts[at.entry] == nil {
			parts[at.entry] = map[int][]settlePair{}
		}
		parts[at.entry][at.index] = append(parts[at.entry][at.index], p.pair)
	}
	for _, e := range r.history {
		byIndex, ok := parts[e]
		if !ok {
			continue
		}
		out := make([]historyEntryLine, 0, len(e.Out)+len(byIndex))
		for i, line := range e.Out {
			out = append(out, h.splitLine(line, byIndex[i])...)
		}
		e.Out = out
		if len(e.Out) > maxEntryLines {
			e.failPending(fmt.Sprintf(msgHistoryLinesF, len(e.Out)))
		}
	}
}

// splitLine is the line as the rest of what its pairs settle, when a rest is
// left, then one line for each pair, on the line's side.
func (h *historySettle) splitLine(line historyEntryLine, pairs []settlePair) []historyEntryLine {
	if len(pairs) == 0 {
		return []historyEntryLine{line}
	}
	amount := line.Debit + line.Credit
	out := make([]historyEntryLine, 0, len(pairs)+1)
	var paid int64
	for _, p := range pairs {
		paid += p.amount
	}
	if paid < amount {
		rest := line
		setLineAmount(&rest, amount-paid)
		out = append(out, rest)
	}
	for _, p := range pairs {
		part := line
		part.id, part.settles = "", h.lines[p.target].id
		setLineAmount(&part, p.amount)
		out = append(out, part)
	}
	return out
}

// setLineAmount puts the amount on the side the line has.
func setLineAmount(line *historyEntryLine, amount int64) {
	if line.Debit > 0 {
		line.Debit = amount
	} else {
		line.Credit = amount
	}
}

// settleLine is one receivable or payable line that may settle, or be
// settled by, a line of the other side.
type settleLine struct {
	key      string // the group: kind of account and party id
	entry    string // the transaction: two lines with one entry never pair
	id       string
	day      string // ISO
	order    int    // place of the transaction in the file
	position int    // place of the line
	debit    bool
	stored   bool  // Books holds the line: it cannot settle anything new
	amount   int64 // above 0
	open     int64 // what the line offers: amount for a new line, what is left for a stored one
}

// settlePair is one settlement: indexes into the input of matchSettles.
type settlePair struct {
	settler, target int
	amount          int64
}

// matchSettles pairs the lines of each key: a line settles the older lines of
// the other side, the exact amount first, then oldest first. A line that offers
// more than one target takes is split across several targets. It does not
// change its input.
func matchSettles(lines []settleLine) []settlePair {
	order := make([]int, len(lines))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		x, y := lines[order[a]], lines[order[b]]
		if x.key != y.key {
			return x.key < y.key
		}
		if x.day != y.day {
			return x.day < y.day
		}
		if x.order != y.order {
			return x.order < y.order
		}
		return x.position < y.position
	})

	left := make([]int64, len(lines))
	for i, l := range lines {
		left[i] = l.open
	}
	pairs := []settlePair{}
	groupStart := 0
	for at, cur := range order {
		if lines[cur].key != lines[order[groupStart]].key {
			groupStart = at
		}
		if left[cur] <= 0 {
			continue
		}
		pairs = pairLine(lines, left, order[groupStart:at], cur, pairs)
	}
	return pairs
}

// pairLine settles the current line against the earlier lines of its group.
func pairLine(lines []settleLine, left []int64, earlier []int, cur int, pairs []settlePair) []settlePair {
	var candidates []int
	for _, c := range earlier {
		if canPair(lines[cur], lines[c]) && left[c] > 0 {
			candidates = append(candidates, c)
		}
	}
	for _, c := range candidates {
		if left[c] == left[cur] {
			return append(pairs, settleAmount(lines, left, cur, c, left[c]))
		}
	}
	for _, c := range candidates {
		if left[cur] <= 0 {
			break
		}
		pairs = append(pairs, settleAmount(lines, left, cur, c, min(left[cur], left[c])))
	}
	return pairs
}

func canPair(cur, other settleLine) bool {
	return cur.debit != other.debit && cur.entry != other.entry && !(cur.stored && other.stored)
}

// settleAmount lowers both lines' open amounts by the amount and returns the
// pair. The current line settles, unless it is stored: then the new candidate
// settles it.
func settleAmount(lines []settleLine, left []int64, cur, cand int, amount int64) settlePair {
	left[cur] -= amount
	left[cand] -= amount
	if lines[cur].stored {
		return settlePair{settler: cand, target: cur, amount: amount}
	}
	return settlePair{settler: cur, target: cand, amount: amount}
}
