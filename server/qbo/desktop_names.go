package qbo

import (
	"fmt"
	"strings"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// foldDesktop is Fold with rule 3.2.8: IIF writes `'` where the name in
// QuickBooks has `"`, so the two marks compare as one.
func foldDesktop(text string) string {
	return strings.ReplaceAll(Fold(text), `"`, "'")
}

// desktopNumberMark is what a Desktop report writes between the number and
// the name of an account level ("1033 · Cash advance").
const desktopNumberMark = " · "

// desktopAccountName reads an account text of a Desktop report (spec 5.2):
// the number of its last level ("" for none), the full name with the number
// of each level taken off, and the last level of that name.
func desktopAccountName(text string) (number, name, leaf string) {
	levels := strings.Split(text, ":")
	for i, level := range levels {
		before, after, ok := strings.Cut(level, desktopNumberMark)
		if !ok {
			continue
		}
		levels[i] = after
		if i == len(levels)-1 {
			number = strings.TrimSpace(before)
		}
	}
	return number, strings.Join(levels, ":"), levels[len(levels)-1]
}

// addAccountNumber files an account by its number. A number that another
// account has already is taken out: it names neither.
func (r *run) addAccountNumber(number string, ref accountRef) {
	key := Fold(number)
	if key == "" || r.blockedNumbers[key] {
		return
	}
	if filed, taken := r.accountNumbers[key]; taken && filed.id != ref.id {
		r.blockAccountNumber(number)
		return
	}
	r.accountNumbers[key] = ref
}

// blockAccountNumber takes a number out for good: that of a non-posting or an
// Error row of the accounts file finds no account (Review Focus 3).
func (r *run) blockAccountNumber(number string) {
	key := Fold(number)
	if key == "" {
		return
	}
	delete(r.accountNumbers, key)
	r.blockedNumbers[key] = true
}

// findReportAccount answers the account a report text names, or the problem
// text of the row. Desktop (spec 5.2): the account of the number of the last
// level, else the account of the name with the numbers taken off. Online: the
// account of the text.
func (r *run) findReportAccount(text string) (accountRef, string) {
	if r.source != api.SourceDesktop {
		return r.namedAccount(text, text)
	}
	number, name, _ := desktopAccountName(text)
	if number != "" {
		if ref, ok := r.accountNumbers[Fold(number)]; ok {
			return ref, ""
		}
	}
	return r.namedAccount(name, text)
}

// historyAccount answers the account of a Journal line's Account cell (spec
// 7.3), or the problem of its transaction: findReportAccount, then the
// inactive check, as usableAccount does.
func (r *run) historyAccount(name string) (accountRef, string) {
	account, problem := r.findReportAccount(name)
	switch {
	case problem != "":
		return accountRef{}, problem
	case account.inactive:
		return accountRef{}, fmt.Sprintf(msgInactiveF, name)
	}
	return account, ""
}

// namedAccount answers the account of a full name, else the one account whose
// leaf it is, else the problem, which names text.
func (r *run) namedAccount(name, text string) (accountRef, string) {
	if ref, ok := r.findAccount(name); ok {
		return ref, ""
	}
	if key := r.foldName(name); !r.blocked[key] && len(r.leaves[key]) > 1 {
		return accountRef{}, fmt.Sprintf(msgManyAccountsF, text)
	}
	return accountRef{}, fmt.Sprintf(msgNoAccountF, text)
}

// The steps of spec 5.1, the indexes of run.itemTexts.
const (
	itemTextLeaf = iota
	itemTextDescribed
	itemTextBooks
)

// itemDescriptions are the IIF columns a report writes after an item's last
// level, in parentheses.
var itemDescriptions = []string{"PURCHASEDESC", "DESC"}

// addItemText files an item under a text of a step, once.
func (r *run) addItemText(step int, text string, ref productRef) {
	key := foldDesktop(text)
	if key == "" {
		return
	}
	for _, filed := range r.itemTexts[step][key] {
		if filed.id == ref.id {
			return
		}
	}
	r.itemTexts[step][key] = append(r.itemTexts[step][key], ref)
}

// addListItem files the texts a report names an item of a lists file by: its
// last level, alone and with each description. Only an item that is Ready or
// in Books already is filed.
func (r *run) addListItem(s sheet, p *productRow) {
	ready := p.status == api.StatusReady
	exists := p.status == api.StatusSkipped && p.reason == reasonExists
	if s.lists == nil || p.id == "" || !ready && !exists {
		return
	}
	levels := strings.Split(p.fullName, ":")
	for i := range levels {
		levels[i] = strings.TrimSpace(levels[i])
	}
	leaf := levels[len(levels)-1]
	ref := productRef{id: p.id, typ: p.typ, path: foldDesktop(strings.Join(levels[:len(levels)-1], ":"))}
	for _, name := range []string{p.name, p.fullName} {
		if known, ok := r.products[r.foldName(name)]; ok && known.id == p.id {
			ref.inactive = known.inactive
		}
	}
	if r.listItemIDs == nil {
		r.listItemIDs = map[string]string{}
	}
	r.listItemIDs[listItemKey(r, p.fullName)] = p.id
	r.addItemText(itemTextLeaf, leaf, ref)
	for _, column := range itemDescriptions {
		if desc := strings.TrimSpace(s.listCell(p.row, column)); desc != "" {
			r.addItemText(itemTextDescribed, leaf+" ("+desc+")", ref)
		}
	}
}

// listItemKey is the key of run.listItemIDs for the full name of an item of a
// lists file: each level trimmed, by foldName.
func listItemKey(r *run, fullName string) string {
	levels := strings.Split(fullName, ":")
	for i := range levels {
		levels[i] = strings.TrimSpace(levels[i])
	}
	return r.foldName(strings.Join(levels, ":"))
}

// findReportItem answers the item a report text names (spec 5.1). parents is
// the group path of the item's parent levels. The first step that has an item
// for the text decides; of two or more, the one whose path is parents. An
// Online run answers the product of the text.
func (r *run) findReportItem(text string, parents []string) (productRef, bool) {
	if r.source != api.SourceDesktop {
		ref, ok := r.products[Fold(text)]
		return ref, ok
	}
	key := foldDesktop(text)
	for step, texts := range r.itemTexts {
		refs := texts[key]
		if i := strings.LastIndex(text, " ("); len(refs) == 0 && step == itemTextBooks && i >= 0 {
			refs = texts[foldDesktop(text[:i])]
		}
		if len(refs) > 0 {
			return itemOfPath(refs, parents)
		}
	}
	return productRef{}, false
}

// itemOfPath answers the one item of refs, else the one whose path is
// parents.
func itemOfPath(refs []productRef, parents []string) (productRef, bool) {
	if len(refs) == 1 {
		return refs[0], true
	}
	var matched []productRef
	for _, ref := range refs {
		if pathMatches(ref.path, parents) {
			matched = append(matched, ref)
		}
	}
	if len(matched) != 1 {
		return productRef{}, false
	}
	return matched[0], true
}

// pathMatches answers whether the group levels of a report are an item's
// path. A report level can carry its description ("Pads (FLOOR PADS)").
func pathMatches(path string, parents []string) bool {
	var levels []string
	if path != "" {
		levels = strings.Split(path, ":")
	}
	if len(levels) != len(parents) {
		return false
	}
	for i, level := range levels {
		parent := foldDesktop(parents[i])
		if parent != level && !strings.HasPrefix(parent, level+" (") {
			return false
		}
	}
	return true
}
