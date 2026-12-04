package qbo

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// The texts of the lists file (spec 4.2 and 4.5).
const (
	reasonNonPosting = "a non-posting account has no ledger in Books"
	noteOtherNames   = "Other names are not imported: Books has customers and vendors only."
)

// The texts of the items of the lists file (spec 4.6).
const (
	detailOtherCharge  = "Other charge in QuickBooks: imported as a Service."
	detailAssembly     = "Inventory assembly in QuickBooks: imported as an Inventory item without its parts."
	detailCostAccountF = "Cost account %s not imported: Books takes a Cost of goods sold account for an Inventory item, and gives this item its default one."
)

// desktopItem is a row of the table of spec 4.6: the Books product type of an
// INVITEMTYPE and the row's detail, or the reason of a Skipped row.
type desktopItem struct {
	typ, detail, skip string
}

var desktopItems = map[string]desktopItem{
	"SERV":      {typ: "service"},
	"PART":      {typ: "non_inventory"},
	"OTHC":      {typ: "service", detail: detailOtherCharge},
	"INVENTORY": {typ: "inventory"},
	"ASSEMBLY":  {typ: "inventory", detail: detailAssembly},
	"GRP":       {skip: reasonBundle},
	"DISC":      {skip: "Books has no discount items."},
	"PMT":       {skip: "Books has no payment items."},
	"SUBT":      {skip: "Books has no subtotal items."},
	"STAX":      {skip: "Books has no sales tax items."},
	"COMPTAX":   {skip: "Books has no sales tax items."},
}

// desktopItemType answers the Books product type of a Desktop INVITEMTYPE
// code and the row's detail, or the reason the row is Skipped.
func desktopItemType(code string) (typ, detail, skip string, known bool) {
	item, ok := desktopItems[code]
	return item.typ, item.detail, item.skip, ok
}

// iifNonPosting is the ACCNTTYPE of an account with no ledger (estimates,
// purchase orders).
const iifNonPosting = "NONPOSTING"

// desktopType is a row of the table of spec 4.2: the Books type of an
// ACCNTTYPE, its detail type, and the detail types some EXTRA values give.
type desktopType struct {
	typ, detail string
	byExtra     map[string]string
}

var desktopTypes = map[string]desktopType{
	"BANK":     {typ: "bank", detail: "checking"},
	"AR":       {typ: "accounts_receivable", detail: "accounts_receivable"},
	"OCASSET":  {typ: "other_current_asset", detail: "other_current_asset", byExtra: map[string]string{"INVENTORYASSET": "inventory", "UNDEPOSIT": "undeposited_funds"}},
	"FIXASSET": {typ: "fixed_asset", detail: "other_fixed_asset"},
	"OASSET":   {typ: "other_asset", detail: "other_long_term_asset"},
	"AP":       {typ: "accounts_payable", detail: "accounts_payable"},
	"CCARD":    {typ: "credit_card", detail: "credit_card"},
	"OCLIAB":   {typ: "other_current_liability", detail: "other_current_liability", byExtra: map[string]string{"SALESTAX": "sales_tax_payable"}},
	"LTLIAB":   {typ: "long_term_liability", detail: "other_long_term_liability"},
	"EQUITY":   {typ: "equity", detail: "owners_equity", byExtra: map[string]string{"OPENBAL": "opening_balance_equity", "RETEARNINGS": detailRetainedEarnings}},
	"INC":      {typ: "income", detail: "other_primary_income"},
	"COGS":     {typ: "cost_of_goods_sold", detail: "other_costs"},
	"EXP":      {typ: "expense", detail: "other_business_expenses"},
	"EXINC":    {typ: "other_income", detail: "other_misc_income"},
	"EXEXP":    {typ: "other_expense", detail: "other_misc_expense"},
}

// desktopAccountType answers the Books type and detail type of a Desktop
// ACCNTTYPE code and its EXTRA. NONPOSTING is known and has no type.
func desktopAccountType(code, extra string) (typ, detail string, known bool) {
	if code == iifNonPosting {
		return "", "", true
	}
	dt, ok := desktopTypes[code]
	if !ok {
		return "", "", false
	}
	if byExtra, ok := dt.byExtra[extra]; ok {
		return dt.typ, byExtra, true
	}
	return dt.typ, dt.detail, true
}

// listOfKind is the IIF list each row kind of a lists file comes from.
var listOfKind = map[string]string{
	api.KindAccounts:  iifAccounts,
	api.KindCustomers: iifCustomers,
	api.KindVendors:   iifVendors,
	api.KindProducts:  iifItems,
}

// listCells is the IIF column of each field of a sheet of a lists file. A
// field with no column here is blank. The item account cells are the raw
// columns: the products planner decides which of them ACCNT is (spec 4.6).
var listCells = map[string]map[string]string{
	api.KindAccounts: {
		"name": "NAME", "type": "ACCNTTYPE", "detail_type": "EXTRA", "number": "ACCNUM", "description": "DESC",
	},
	api.KindCustomers: {"name": "NAME", "company": "COMPANYNAME", "email": "EMAIL", "phone": "PHONE1", "terms": "TERMS"},
	api.KindVendors: {
		"name": "NAME", "company": "COMPANYNAME", "email": "EMAIL", "phone": "PHONE1", "terms": "TERMS",
		"tax_id": "TAXID", "account_number": "NOTE",
	},
	api.KindProducts: {
		"name": "NAME", "type": "INVITEMTYPE", "sales_price": "PRICE", "purchase_cost": "COST",
		"income_account": "ACCNT", "expense_account": "COGSACCNT", "inventory_account": "ASSETACCNT", "quantity": "QNTY",
	},
}

// listAddresses is the prefix of the five address columns of each kind with an
// address (BADDR1 to BADDR5, ADDR1 to ADDR5).
var listAddresses = map[string]string{api.KindCustomers: "BADDR", api.KindVendors: "ADDR"}

const (
	iifAddressLines = 5
	// textYes is the text the sheet gives for a Desktop `Y`: tracked1099 reads it.
	textYes = "yes"
)

// partyCells are the cells of a customer or vendor line that are no plain
// column: the address (spec 4.3.2 and 4.4) and the vendor's 1099. The first
// address line is left out when it is the record's name (its last level), its
// company or person, or a vendor's print name.
func partyCells(list *iifList, line Row, kind string) map[string]string {
	var lines []string
	for i := 1; i <= iifAddressLines; i++ {
		lines = append(lines, list.cell(line, listAddresses[kind]+strconv.Itoa(i)))
	}
	name := list.cell(line, "NAME")
	if i := strings.LastIndex(name, ":"); i >= 0 {
		name = name[i+1:]
	}
	names := []string{name, list.cell(line, "COMPANYNAME"), list.cell(line, "FIRSTNAME") + " " + list.cell(line, "LASTNAME")}
	if kind == api.KindVendors {
		names = append(names, list.cell(line, "PRINTAS"))
	}
	street, city, state, zip := desktopAddress(lines, names)
	cells := map[string]string{"street": street, "city": city, "state": state, "zip": zip}
	if list.cell(line, "1099") == "Y" {
		cells["is_1099"] = textYes
	}
	return cells
}

// cityLine is the last line of a Desktop address that gives the city: `<city>,
// <two letters> <ZIP>`, the ZIP of 5 digits or 5, a dash and 4 (spec 4.3.2).
var cityLine = regexp.MustCompile(`^(.+?),\s*([A-Za-z]{2})\s+(\d{5}(?:-\d{4})?)$`)

// desktopAddress reads the five free lines of a Desktop address (spec 4.3.2).
// The first non-blank line is left out when it equals one of the names. The
// last line of the form of cityLine gives the city, the state and the ZIP and
// is left out too. The lines that are left are the street, joined with ", ".
func desktopAddress(lines []string, names []string) (street, city, state, zip string) {
	var kept []string
	for _, line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			kept = append(kept, line)
		}
	}
	if len(kept) > 0 {
		for _, name := range names {
			if Fold(name) != "" && Fold(name) == Fold(kept[0]) {
				kept = kept[1:]
				break
			}
		}
	}
	for i := len(kept) - 1; i >= 0; i-- {
		if m := cityLine.FindStringSubmatch(kept[i]); m != nil {
			city, state, zip = strings.TrimSpace(m[1]), m[2], m[3]
			kept = append(kept[:i:i], kept[i+1:]...)
			break
		}
	}
	return strings.Join(kept, ", "), city, state, zip
}

// listSheets makes a sheet of each list of the lists file that has rows, under
// its row kind. Each sheet's headings are the field ids of the kind, mapped
// one to one, so every planner reads it as it reads a file of that kind.
func listSheets(f File, lists iifFile) map[string]sheet {
	sheets := map[string]sheet{}
	for id, word := range listOfKind {
		list := lists.Lists[word]
		if list == nil || len(list.Rows) == 0 {
			continue
		}
		kind, _ := KindByID(id)
		kind = kind.forSource(api.SourceDesktop)
		s := sheet{
			file:   File{Kind: id, Name: f.Name, Mapping: map[string]int{}},
			kind:   kind,
			table:  Table{Source: api.SourceDesktop},
			lists:  &lists,
			hidden: map[int]bool{},
		}
		for i, field := range kind.Fields {
			s.table.Headings = append(s.table.Headings, field.ID)
			s.file.Mapping[field.ID] = i
		}
		columns := listCells[id]
		_, hasAddress := listAddresses[id]
		for _, line := range list.Rows {
			row := Row{Number: line.Number, Cells: make([]string, len(kind.Fields))}
			var computed map[string]string
			if hasAddress {
				computed = partyCells(list, line, id)
			}
			for i, field := range kind.Fields {
				if column, ok := columns[field.ID]; ok {
					row.Cells[i] = list.cell(line, column)
				} else {
					row.Cells[i] = computed[field.ID]
				}
			}
			s.table.Rows = append(s.table.Rows, row)
			if list.cell(line, "HIDDEN") == "Y" {
				s.hidden[line.Number] = true
			}
		}
		sheets[id] = s
	}
	return sheets
}

// listCell is the IIF cell of the row's line in the sheet's own list, by the
// IIF column name: "" for a sheet that no lists file made.
func (s sheet) listCell(row Row, column string) string {
	if s.lists == nil {
		return ""
	}
	list := s.lists.Lists[listOfKind[s.kind.ID]]
	if list == nil {
		return ""
	}
	i := sort.Search(len(list.Rows), func(i int) bool { return list.Rows[i].Number >= row.Number })
	if i == len(list.Rows) || list.Rows[i].Number != row.Number {
		return ""
	}
	return list.cell(list.Rows[i], column)
}

// planOtherNames notes that the other names of a lists file are not imported.
func planOtherNames(r *run) {
	if r.lists == nil {
		return
	}
	if list := r.lists.Lists[iifOtherNames]; list != nil && len(list.Rows) > 0 {
		r.note(noteOtherNames)
	}
}
