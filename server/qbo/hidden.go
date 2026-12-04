package qbo

import (
	"bytes"
	"encoding/json"
	"strings"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The details of the row of a hidden record.
const (
	detailHidden     = "Inactive in QuickBooks."
	detailHiddenUsed = "Inactive in QuickBooks: imported active, because this import uses it. Make it inactive in Books after the import."
)

// hiddenRecord is a record of a Ready row whose HIDDEN is Y in the lists
// file. kind is the kind id of the row, parent the id of the parent record
// or "". used is true when a record of the plan needs it active.
type hiddenRecord struct {
	kind, id, parent string
	row              int
	used             bool
}

// addHidden files the record of a Ready row of the sheet when the row is
// hidden in the lists file. A sheet that no lists file made hides no row.
func (r *run) addHidden(s sheet, kind string, row int, id, parent string) {
	if s.hidden[row] {
		r.hidden[id] = &hiddenRecord{kind: kind, id: id, parent: parent, row: row}
	}
}

// isHidden answers whether the record with the id is a hidden record.
func (r *run) isHidden(id string) bool {
	_, ok := r.hidden[id]
	return ok
}

// use marks the hidden record of the id, and each hidden parent above it, as
// one that the import needs active (spec 4.1.2). An id that is no hidden
// record has no effect.
func (r *run) use(id string) {
	for rec := r.hidden[id]; rec != nil; rec = r.hidden[rec.parent] {
		rec.used = true
	}
}

// useHistory marks the hidden records that the history needs active (spec
// 4.1.2). It runs once the party entries and the open rows are read, before
// any status is final: a transaction that is an Error now is written by the
// run after the user corrects it, and Books refuses a line, a document or a
// post on an inactive record then.
func useHistory(r *run) {
	for _, e := range r.history {
		switch {
		case r.inSums(e):
			for _, line := range e.Lines {
				r.useLine(line)
			}
		// readHistoryEntry kept no lines: the block's own cells name the
		// records.
		case e.status == api.StatusError && len(e.Out) == 0 && (e.Block.Day == "" || r.inPeriod(e.Block.Day)):
			r.useBlock(e.Block)
		}
	}
	// A party entry is dated the opening day, so it is in no sum; its lines
	// post to the party, its side's account and Opening Balance Equity.
	for _, p := range r.partyOpenings {
		if p.entry == nil {
			continue
		}
		r.use(p.partyID)
		for _, line := range p.entry.Lines {
			r.useLine(line)
		}
	}
	for _, side := range openSides {
		for _, o := range r.openRowsOf(side) {
			if o.document && o.partyID != "" && o.day <= r.req.Date {
				r.use(o.partyID)
			}
		}
	}
	if r.stock != nil {
		for _, st := range r.stock.rows {
			if st.product != "" && r.inPeriod(st.day) {
				r.use(st.product)
			}
		}
	}
}

func (r *run) useLine(line historyEntryLine) {
	r.use(line.account.id)
	r.use(line.customer)
	r.use(line.vendor)
}

// useBlock marks the records that the lines of a block name, as
// readHistoryEntry would put them on its lines: each account that is found,
// the customer of a line on an Accounts receivable account and the vendor of
// a line on an Accounts payable account. A line whose account is not found
// names no record.
func (r *run) useBlock(b historyBlock) {
	for _, line := range b.Lines {
		account, problem := r.historyAccount(line.Account)
		if problem != "" {
			continue
		}
		r.use(account.id)
		name := b.Name
		if r.source == api.SourceDesktop {
			name = line.Name
		}
		if name == "" {
			continue
		}
		switch account.typ {
		case "accounts_receivable":
			r.use(r.customers[r.foldName(name)])
		case "accounts_payable":
			r.use(r.vendors[r.foldName(name)])
		}
	}
}

// applyHidden makes each hidden record that the import does not use inactive,
// and adds the detail of its row. It runs after every planner, so it sees
// every use.
func (r *run) applyHidden() {
	if len(r.hidden) == 0 {
		return
	}
	index := map[string]map[int]int{}
	for kind, k := range r.kinds {
		index[kind] = map[int]int{}
		for i, row := range k.Rows {
			index[kind][row.Row] = i
		}
	}
	for id, rec := range r.hidden {
		detail := detailHiddenUsed
		if !rec.used {
			// Without the write the record would come in active while its
			// row says it is inactive.
			if !r.patchBody(id, map[string]any{"inactive": true}) {
				panic("qbo: hidden record " + id + " has no create write")
			}
			detail = detailHidden
		}
		i, ok := index[rec.kind][rec.row]
		if !ok {
			continue
		}
		row := &r.kinds[rec.kind].Rows[i]
		row.Detail = strings.TrimSpace(row.Detail + " " + detail)
	}
}

// patchBody sets top-level keys in the body of the create write of the
// record. It answers false when the run creates no such record.
func (r *run) patchBody(id string, set map[string]any) bool {
	pos, ok := r.created[id]
	if !ok {
		return false
	}
	w := &r.groups[pos[0]].Writes[pos[1]]
	decoder := json.NewDecoder(bytes.NewReader([]byte(w.Body)))
	// A number keeps its text: a float64 round trip could change it.
	decoder.UseNumber()
	var fields map[string]any
	if err := decoder.Decode(&fields); err != nil {
		// Every create body of the plan is made by body.
		panic("qbo: decode a record body: " + err.Error())
	}
	for key, value := range set {
		fields[key] = value
	}
	w.Body = body(fields)
	return true
}
