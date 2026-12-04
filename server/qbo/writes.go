package qbo

import (
	"encoding/json"
	"fmt"
	"sort"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// body is the JSON text of a record body, keys sorted. A top-level key whose
// value is nil, "" or false is left out, so Books gives the field its default;
// a nested object such as an address keeps its empty strings. inactive is
// never sent: the import makes no inactive record.
func body(fields map[string]any) string {
	out := make(map[string]any, len(fields))
	for key, value := range fields {
		if key == "inactive" {
			continue
		}
		switch v := value.(type) {
		case nil:
			continue
		case string:
			if v == "" {
				continue
			}
		case bool:
			if !v {
				continue
			}
		}
		out[key] = value
	}
	text, err := json.Marshal(out)
	if err != nil {
		// Only a NaN or an infinite number fails, and no planner makes one.
		panic(fmt.Sprintf("qbo: marshal a record body: %v", err))
	}
	return string(text)
}

// pendingWrite is a record write and the rows it finishes: one kind id for
// each row whose own record it is. A parent account that the plan makes for a
// row finishes no row.
type pendingWrite struct {
	write    api.RecordWrite
	finishes []string
}

// addGroups cuts the writes into groups of at most size writes, one
// transaction each, and adds them to the run. Each group's Done counts the
// rows its writes finish, the group's kind first.
func (r *run) addGroups(kind string, size int, writes []pendingWrite) {
	for start := 0; start < len(writes); start += size {
		end := min(start+size, len(writes))
		group := api.WriteGroup{Kind: kind, Done: []api.KindCount{}, Writes: []api.RecordWrite{}}
		counts := map[string]int{}
		order := []string{kind}
		for _, w := range writes[start:end] {
			group.Writes = append(group.Writes, w.write)
			for _, k := range w.finishes {
				if counts[k] == 0 && k != kind {
					order = append(order, k)
				}
				counts[k]++
			}
		}
		for _, k := range order {
			if counts[k] > 0 {
				group.Done = append(group.Done, api.KindCount{Kind: k, Rows: counts[k]})
			}
		}
		r.addGroup(group)
	}
}

// The ranks of the documents of one day: the entries first, then the
// inventory adjustments, then the invoices and bills.
const (
	docRankEntry = iota
	docRankAdjustment
	docRankDocument
)

// docGroupSize is the most creates, and the most documents (posts), of one
// group of documents. A document with more creates has a group of its own: a
// document is never cut.
const docGroupSize = 400

// plannedDoc is one record of the history that is written as a draft with
// its lines and then posted. A create and its post cannot be in one group
// (Books posts a draft that a transaction before it made), so the creates of
// some documents are one group and their posts are the next.
type plannedDoc struct {
	day   string
	rank  int
	order int
	// kind is the kind of the groups of the document.
	kind string
	// creates is empty for a draft that an earlier run wrote.
	creates []api.RecordWrite
	post    api.RecordWrite
	// done is the rows that are finished when the post is done.
	done []api.KindCount
}

// emitDocs adds the groups of the documents of the run: by day, then by rank,
// then in the order of the files. Documents of one kind that follow each other
// share a group of creates and a group of posts.
func (r *run) emitDocs() {
	docs := r.docs
	sort.SliceStable(docs, func(i, j int) bool {
		a, b := docs[i], docs[j]
		if a.day != b.day {
			return a.day < b.day
		}
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		return a.order < b.order
	})
	for start := 0; start < len(docs); {
		end, creates := start, 0
		for end < len(docs) && docs[end].kind == docs[start].kind && (end == start || (creates+len(docs[end].creates) <= docGroupSize && end-start < docGroupSize)) {
			creates += len(docs[end].creates)
			end++
		}
		r.addDocGroups(docs[start:end])
		start = end
	}
	r.docs = nil
}

func (r *run) addDocGroups(docs []plannedDoc) {
	kind := docs[0].kind
	create := api.WriteGroup{Kind: kind, Done: []api.KindCount{}, Writes: []api.RecordWrite{}}
	post := api.WriteGroup{Kind: kind, Done: []api.KindCount{}, Writes: []api.RecordWrite{}}
	counts := map[string]int{}
	order := []string{kind}
	for _, doc := range docs {
		create.Writes = append(create.Writes, doc.creates...)
		post.Writes = append(post.Writes, doc.post)
		for _, done := range doc.done {
			if counts[done.Kind] == 0 && done.Kind != kind {
				order = append(order, done.Kind)
			}
			counts[done.Kind] += done.Rows
		}
	}
	for _, k := range order {
		if counts[k] > 0 {
			post.Done = append(post.Done, api.KindCount{Kind: k, Rows: counts[k]})
		}
	}
	if len(create.Writes) > 0 {
		r.addGroup(create)
	}
	r.addGroup(post)
}

// The clearing accounts of a full history (the full history design, sections
// 6 and 7), by kind.
const (
	clearingStock    = "stock"
	clearingInvoices = "invoices"
	clearingBills    = "bills"
)

const clearingDescription = "Made by the QuickBooks import. The balance is 0 when the files agree with the Journal."

// clearingDetails is the name, the Books type and the detail type of each
// clearing account.
var clearingDetails = map[string]struct{ name, typ, detail string }{
	clearingStock:    {api.ClearingInventoryName, "other_current_asset", "other_current_asset"},
	clearingInvoices: {api.ClearingInvoicesName, "income", "other_primary_income"},
	clearingBills:    {api.ClearingBillsName, "expense", "other_business_expenses"},
}

// clearingAccount is one clearing account of a run.
type clearingAccount struct {
	ref accountRef
	// problem is why the account of that name in Books cannot be used, or "".
	problem string
	// create is the write of an account that the plan makes, nil for one that
	// Books or the Accounts file has. The write is in the plan only when a
	// record of the plan names the account (used).
	create *api.RecordWrite
	used   bool
}

// clearingAccount answers the clearing account of a kind: the account of that
// name in Books or in the Accounts file, else one that the plan makes. It
// answers the reason of an Error for an account of that name that is inactive
// or of another type.
func (r *run) clearingAccount(kind string) (accountRef, string) {
	if c, ok := r.clearing[kind]; ok {
		return c.ref, c.problem
	}
	d, known := clearingDetails[kind]
	if !known {
		panic(fmt.Sprintf("qbo: unknown clearing account kind %q", kind))
	}
	c := &clearingAccount{}
	r.clearing[kind] = c
	if ref, ok := r.accounts[r.foldName(d.name)]; ok {
		c.ref = ref
		switch {
		case ref.inactive:
			c.problem = fmt.Sprintf(msgInactiveF, d.name)
		case ref.typ != d.typ:
			c.problem = notTypeMessage(d.name, d.typ)
		}
		return c.ref, c.problem
	}
	id := r.id()
	c.ref = accountRef{id: id, typ: d.typ, detail: d.detail, fullName: d.name}
	c.create = &api.RecordWrite{
		Op: api.OpCreate, Collection: "books_accounts", ID: id,
		Body: body(map[string]any{
			"id": id, "name": d.name, "number": "", "type": d.typ, "detail_type": d.detail, "parent": "",
			"description": clearingDescription,
		}),
		Name: d.name, Kind: api.KindAccounts,
	}
	return c.ref, ""
}

// useAccount marks the clearing account with the id as one that a record of
// the plan names.
func (r *run) useAccount(id string) {
	for _, c := range r.clearing {
		if c.ref.id == id {
			c.used = true
		}
	}
}

// emitSetup adds the group of the clearing accounts that the plan makes and
// a record of the plan names. It runs before emitDocs: the documents name
// the accounts.
func (r *run) emitSetup() {
	group := api.WriteGroup{Kind: api.KindAccounts, Done: []api.KindCount{}, Writes: []api.RecordWrite{}}
	for _, kind := range []string{clearingStock, clearingInvoices, clearingBills} {
		if c := r.clearing[kind]; c != nil && c.used && c.create != nil {
			group.Writes = append(group.Writes, *c.create)
		}
	}
	if len(group.Writes) > 0 {
		r.addGroup(group)
	}
}
