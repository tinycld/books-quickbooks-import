package qbo

import (
	"fmt"
	"regexp"
	"strings"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The Books rules of an account (../books/server/accounts.go and the fields
// of ../books/pb-migrations/2100000002_create_books_ledger.js).
const (
	maxAccountLevels      = 5
	maxAccountDescription = 1000
	maxAccountNumber      = 20
	accountGroupSize      = 200
)

// accountNumberPattern is the pattern of the Books number field.
var accountNumberPattern = regexp.MustCompile(`^[0-9A-Za-z.-]*$`)

const (
	msgAccountLevels   = "An account name has at most 5 levels."
	msgNoAccountF      = "No account named %s."
	msgParentTypeF     = "The type must be the type of %s."
	msgInactiveF       = "%s is inactive in Books."
	msgOtherNumberF    = "Books has an account named %s with another number."
	reasonRetained     = "Books has a Retained earnings account already"
	msgSecondRetainedF = "Row %d is a Retained earnings account already: Books takes one."
	detailNumber       = "Number not imported: Books takes letters, digits, dots and dashes, at most 20."
	detailDescription  = "Description cut to 1,000 characters."
)

// accountNode is an account the plan creates: the record of a file row, or a
// parent that no row of the file and no Books account is.
type accountNode struct {
	fullName, name, typ, detailType, number, description string
	// row and rowName are the file row the write belongs to: its own row, or
	// for a parent the plan makes, the row that needs it.
	row     int
	rowName string
	own     bool
	parent  *accountNode
	// parentID is the id of a parent in Books.
	parentID string
	id       string
}

// accountRow is one row of the chart of accounts file.
type accountRow struct {
	row      Row
	fullName string
	parts    []string
	details  []string
	status   string
	reason   string
	// matched is the Books account of a Skipped row.
	matched accountRef
	// nonPosting marks a row Skipped as a Desktop non-posting account: it has
	// no account, so a cell or a child that names it finds none.
	nonPosting bool
	// node is the record of a Ready row.
	node     *accountNode
	resolved bool
}

// parentRef is the parent of an account: a node of the plan or a Books
// account.
type parentRef struct {
	node     *accountNode
	id       string
	typ      string
	inactive bool
	label    string
}

type accountPlan struct {
	r    *run
	s    sheet
	rows []*accountRow
	// rowByName is the index of the first row of each folded full name.
	rowByName    map[string]int
	byName       firstRows
	byNumber     firstRows
	snapByNumber map[string]api.SnapshotAccount
	snapByFull   map[string]api.SnapshotAccount
	retained     *api.SnapshotAccount
	retainedRow  int
	made         map[string]*accountNode
}

func planAccounts(r *run) {
	s, ok := r.sheets["accounts"]
	if !ok {
		return
	}
	p := &accountPlan{
		r: r, s: s,
		rowByName:    map[string]int{},
		byName:       firstRows{},
		byNumber:     firstRows{},
		snapByNumber: map[string]api.SnapshotAccount{},
		snapByFull:   map[string]api.SnapshotAccount{},
		made:         map[string]*accountNode{},
	}
	for i, a := range r.req.Snapshot.Accounts {
		if a.Number != "" {
			p.snapByNumber[Fold(a.Number)] = a
		}
		if _, taken := p.snapByFull[r.foldName(a.FullName)]; !taken {
			p.snapByFull[r.foldName(a.FullName)] = a
		}
		if a.DetailType == detailRetainedEarnings && p.retained == nil {
			p.retained = &r.req.Snapshot.Accounts[i]
		}
	}
	for _, row := range s.table.Rows {
		p.read(row)
	}
	for i := range p.rows {
		p.resolve(i)
	}
	var writes []pendingWrite
	var nodes []*accountNode
	for _, a := range p.rows {
		if a.status == api.StatusReady {
			p.emit(a.node, &writes, &nodes)
		}
	}
	r.addGroups("accounts", accountGroupSize, writes)
	for _, a := range p.rows {
		if a.status == api.StatusReady {
			r.addHidden(s, "accounts", a.row.Number, a.node.id, a.node.parentRecord())
		}
	}
	for _, n := range nodes {
		r.addAccount(n.fullName, nodeRef(n))
		// Books refuses an active account below an inactive parent, and a new
		// Retained earnings account that is inactive.
		if !r.isHidden(n.id) {
			r.use(n.parentRecord())
		}
		if n.detailType == detailRetainedEarnings {
			r.use(n.id)
		}
	}
	for _, a := range p.rows {
		// A report names an account by the number of its row, also by one
		// that Books does not take (spec 5.2).
		number := strings.TrimSpace(p.s.cell(a.row, "number"))
		switch {
		case a.status == api.StatusReady:
			r.addAccountNumber(number, nodeRef(a.node))
		case a.status == api.StatusSkipped && !a.nonPosting:
			r.addAccount(a.fullName, a.matched)
			r.addAccountNumber(number, a.matched)
		}
		r.addRow("accounts", rowOf(a.row, a.fullName, a.details, a.status, a.reason))
	}
	for _, a := range p.rows {
		switch {
		case a.nonPosting:
			r.blockNonPosting(a.fullName)
		case a.status == api.StatusError:
			r.blockAccount(a.fullName)
		default:
			continue
		}
		r.blockAccountNumber(strings.TrimSpace(p.s.cell(a.row, "number")))
	}
}

// parentRecord is the id of the parent of an emitted node: a node of the
// plan or a Books account, or "".
func (n *accountNode) parentRecord() string {
	if n.parent != nil {
		return n.parent.id
	}
	return n.parentID
}

// nodeRef is the account of a node the plan creates.
func nodeRef(n *accountNode) accountRef {
	return accountRef{id: n.id, typ: n.typ, detail: n.detailType, fullName: n.fullName, number: n.number}
}

func snapshotRef(a api.SnapshotAccount) accountRef {
	return accountRef{id: a.ID, typ: a.Type, detail: a.DetailType, inactive: a.Inactive, fullName: a.FullName, number: a.Number}
}

// read applies the rules of one row that need no other row, in this order:
// the name, a repeated name or number, a Books account that matches, the
// type, the detail type, Retained earnings, the description.
func (p *accountPlan) read(row Row) {
	a := &accountRow{row: row, fullName: strings.TrimSpace(p.s.cell(row, "name"))}
	p.rows = append(p.rows, a)
	fail := func(reason string) { a.status, a.reason = api.StatusError, reason }
	skip := func(reason string, matched api.SnapshotAccount) {
		a.status, a.reason, a.matched = api.StatusSkipped, reason, snapshotRef(matched)
	}

	parts, problem := nameParts(a.fullName)
	if problem != "" {
		fail(problem)
		return
	}
	a.parts = parts
	a.fullName = strings.Join(parts, ":")
	key := p.r.foldName(a.fullName)
	if _, taken := p.rowByName[key]; !taken {
		p.rowByName[key] = len(p.rows) - 1
	}
	if len(parts) > maxAccountLevels {
		fail(msgAccountLevels)
		return
	}
	for _, part := range parts {
		if tooLong(part, maxNameLength) {
			fail(msgNameTooLong)
			return
		}
	}
	// A non-posting row is Skipped before any Books account is matched: it is
	// never filed, so a later cell that names it finds no account.
	if typeCell := strings.TrimSpace(p.s.cell(row, "type")); typeCell != "" {
		if typ, _, known := p.typeOf(row, typeCell); known && typ == "" {
			a.status, a.reason, a.nonPosting = api.StatusSkipped, reasonNonPosting, true
			return
		}
	}
	number := strings.TrimSpace(p.s.cell(row, "number"))
	if number != "" && (len(number) > maxAccountNumber || !accountNumberPattern.MatchString(number)) {
		a.details = append(a.details, detailNumber)
		number = ""
	}
	if first, twice := p.byName.earlier(key, row.Number); twice {
		fail(fmt.Sprintf(msgSameNameF, first))
		return
	}
	if number != "" {
		if first, twice := p.byNumber.earlier(Fold(number), row.Number); twice {
			fail(fmt.Sprintf(msgSameNameF, first))
			return
		}
		if matched, ok := p.snapByNumber[Fold(number)]; ok {
			skip(reasonExists, matched)
			return
		}
	}
	if matched, ok := p.snapByFull[key]; ok {
		if number != "" && matched.Number != "" {
			fail(fmt.Sprintf(msgOtherNumberF, a.fullName))
			return
		}
		skip(reasonExists, matched)
		return
	}

	typeCell := strings.TrimSpace(p.s.cell(row, "type"))
	if typeCell == "" {
		fail(msgNoTypeCell)
		return
	}
	typ, detailKey, known := p.typeOf(row, typeCell)
	if !known {
		fail(fmt.Sprintf(msgUnknownType, typeCell))
		return
	}
	if detailKey == "" {
		var detail string
		detailKey, detail = detailTypeOf(typ, p.s.cell(row, "detail_type"))
		if detail != "" {
			a.details = append(a.details, detail)
		}
	}
	if detailKey == detailRetainedEarnings {
		switch {
		case p.retained != nil:
			skip(reasonRetained, *p.retained)
			return
		case p.retainedRow != 0:
			fail(fmt.Sprintf(msgSecondRetainedF, p.retainedRow))
			return
		}
		p.retainedRow = row.Number
	}
	description, wasCut := cut(strings.TrimSpace(p.s.cell(row, "description")), maxAccountDescription)
	if wasCut {
		a.details = append(a.details, detailDescription)
	}
	a.node = &accountNode{
		fullName: a.fullName, name: parts[len(parts)-1], typ: typ, detailType: detailKey,
		number: number, description: description, row: row.Number, rowName: a.fullName, own: true,
	}
}

// typeOf answers the Books type of a row. A row of a lists file holds the
// Desktop ACCNTTYPE code and its EXTRA, which give the detail type too (spec
// 4.2); a row of an Online file holds a QuickBooks Online type name, and the
// detail type is left "" for detailTypeOf. A known type "" is non-posting.
func (p *accountPlan) typeOf(row Row, typeCell string) (typ, detailKey string, known bool) {
	if p.s.lists != nil {
		return desktopAccountType(typeCell, strings.TrimSpace(p.s.cell(row, "detail_type")))
	}
	typ, known = booksTypeOf(typeCell)
	return typ, "", known
}

// resolve finds the parent of a row that read left open, and makes it Ready
// or an Error.
func (p *accountPlan) resolve(i int) {
	a := p.rows[i]
	if a.resolved {
		return
	}
	a.resolved = true
	if a.status != "" {
		return
	}
	if len(a.parts) > 1 {
		parent, problem := p.parentOf(strings.Join(a.parts[:len(a.parts)-1], ":"), a.node)
		if problem != "" {
			a.status, a.reason = api.StatusError, problem
			return
		}
		a.node.parent, a.node.parentID = parent.node, parent.id
	}
	a.status = api.StatusReady
}

// parentOf finds the parent of child by its full name: a row of the file,
// else a Books account, else a parent the plan makes with the child's type,
// under its own parent. It answers the reason of an Error when the parent is
// in an Error row, is inactive, or has another type.
func (p *accountPlan) parentOf(fullName string, child *accountNode) (parentRef, string) {
	parent, problem := p.findParent(fullName, child)
	if problem != "" {
		return parentRef{}, problem
	}
	if parent.inactive {
		return parentRef{}, fmt.Sprintf(msgInactiveF, parent.label)
	}
	if parent.typ != child.typ {
		return parentRef{}, fmt.Sprintf(msgParentTypeF, parent.label)
	}
	return parent, ""
}

func (p *accountPlan) findParent(fullName string, child *accountNode) (parentRef, string) {
	key := p.r.foldName(fullName)
	if i, ok := p.rowByName[key]; ok {
		p.resolve(i)
		row := p.rows[i]
		switch row.status {
		case api.StatusReady:
			return parentRef{node: row.node, typ: row.node.typ, label: row.fullName}, ""
		case api.StatusSkipped:
			if row.nonPosting {
				return parentRef{}, fmt.Sprintf(msgNoAccountF, row.fullName)
			}
			m := row.matched
			return parentRef{id: m.id, typ: m.typ, inactive: m.inactive, label: m.fullName}, ""
		default:
			return parentRef{}, fmt.Sprintf(msgNoAccountF, row.fullName)
		}
	}
	if a, ok := p.snapByFull[key]; ok {
		return parentRef{id: a.ID, typ: a.Type, inactive: a.Inactive, label: a.FullName}, ""
	}
	if made, ok := p.made[key]; ok {
		return parentRef{node: made, typ: made.typ, label: made.fullName}, ""
	}
	parts := strings.Split(fullName, ":")
	fallback, _ := fallbackDetail(accountTypes[child.typ])
	made := &accountNode{
		fullName: fullName, name: parts[len(parts)-1], typ: child.typ, detailType: fallback.Key,
		row: child.row, rowName: fullName,
	}
	if len(parts) > 1 {
		grand, problem := p.parentOf(strings.Join(parts[:len(parts)-1], ":"), made)
		if problem != "" {
			return parentRef{}, problem
		}
		made.parent, made.parentID = grand.node, grand.id
	}
	p.made[key] = made
	return parentRef{node: made, typ: made.typ, label: made.fullName}, ""
}

// emit adds the write of a node after the writes of its parents.
func (p *accountPlan) emit(n *accountNode, writes *[]pendingWrite, nodes *[]*accountNode) {
	if n.id != "" {
		return
	}
	if n.parent != nil {
		p.emit(n.parent, writes, nodes)
	}
	n.id = p.r.id()
	fields := map[string]any{
		"id": n.id, "name": n.name, "number": n.number, "type": n.typ,
		"detail_type": n.detailType, "parent": n.parentRecord(), "description": n.description,
	}
	w := pendingWrite{write: api.RecordWrite{
		Op: api.OpCreate, Collection: "books_accounts", ID: n.id, Body: body(fields),
		Row: n.row, Name: n.rowName, Kind: "accounts",
	}}
	if n.own {
		w.finishes = []string{"accounts"}
	}
	*writes = append(*writes, w)
	*nodes = append(*nodes, n)
}
