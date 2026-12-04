// Package qbo reads the files that QuickBooks Online exports: it finds the
// header row, recognises the kind of the file from its headings, suggests a
// column for each field, and reads the cells of the data rows.
package qbo

import "tinycld.org/packages/books-quickbooks-import/api"

// Kind is one of the seven files of a cutover or of the four of a full history.
type Kind struct {
	ID string
	// Name is the kind's name on the screen.
	Name string
	// Export is the QuickBooks Online export the file comes from.
	Export string
	Fields []api.FieldDef
}

func field(id, label string) api.FieldDef {
	return api.FieldDef{ID: id, Label: label}
}

func required(id, label string) api.FieldDef {
	return api.FieldDef{ID: id, Label: label, Required: true}
}

// kindDetail is what this package adds to a kind of api.Kinds.
type kindDetail struct {
	Export string
	Fields []api.FieldDef
}

// kindDetails holds the export and the fields of each kind of api.Kinds,
// which holds the ids, the names and the order.
var kindDetails = map[string]kindDetail{
	api.KindAccounts: {
		Export: api.KindAccountsExport,
		Fields: []api.FieldDef{
			required("name", "Name"),
			required("type", "Type"),
			field("detail_type", "Detail type"),
			field("number", "Number"),
			field("description", "Description"),
		},
	},
	api.KindCustomers: {
		Export: api.KindCustomersExport,
		Fields: []api.FieldDef{
			required("name", "Name"),
			field("company", "Company"),
			field("email", "Email"),
			field("phone", "Phone"),
			field("terms", "Terms"),
			field("street", "Street"),
			field("city", "City"),
			field("state", "State"),
			field("zip", "ZIP"),
			field("country", "Country"),
		},
	},
	api.KindVendors: {
		Export: api.KindVendorsExport,
		Fields: []api.FieldDef{
			required("name", "Name"),
			field("company", "Company"),
			field("email", "Email"),
			field("phone", "Phone"),
			field("terms", "Terms"),
			field("tax_id", "Tax ID"),
			field("is_1099", "1099"),
			field("account_number", "Account number"),
			field("street", "Street"),
			field("city", "City"),
			field("state", "State"),
			field("zip", "ZIP"),
			field("country", "Country"),
		},
	},
	api.KindProducts: {
		Export: api.KindProductsExport,
		Fields: []api.FieldDef{
			required("name", "Name"),
			required("type", "Type"),
			field("sku", "SKU"),
			field("sales_price", "Sales price"),
			field("purchase_cost", "Purchase cost"),
			field("income_account", "Income account"),
			field("expense_account", "Expense account"),
			field("inventory_account", "Inventory asset account"),
			field("quantity", "Quantity on hand"),
		},
	},
	api.KindInventory: {
		Export: api.KindInventoryExport,
		Fields: []api.FieldDef{
			required("name", "Item"),
			required("quantity", "Quantity"),
			required("value", "Asset value"),
		},
	},
	api.KindBalances: {
		Export: api.KindBalancesExport,
		Fields: []api.FieldDef{
			required("account", "Account"),
			required("debit", "Debit"),
			required("credit", "Credit"),
		},
	},
	api.KindPurchaseOrders: {
		Export: api.KindPurchaseOrdersExport,
		Fields: []api.FieldDef{
			required("number", "Order number"),
			{ID: "date", Label: "Date", Required: true, IsDate: true},
			required("vendor", "Vendor"),
			required("product", "Product"),
			required("open_quantity", "Open quantity"),
			field("rate", "Rate"),
			field("quantity", "Quantity"),
			field("total", "Total amount"),
		},
	},
	api.KindHistory: {
		Export: api.KindHistoryExport,
		Fields: []api.FieldDef{
			{ID: "date", Label: "Date", Required: true, IsDate: true},
			required("type", "Transaction type"),
			field("number", "Number"),
			field("name", "Name"),
			field("description", "Description"),
			required("account", "Account"),
			required("debit", "Debit"),
			required("credit", "Credit"),
		},
	},
	api.KindInventoryHistory: {
		Export: api.KindInventoryHistoryExport,
		Fields: []api.FieldDef{
			{ID: "date", Label: "Date", Required: true, IsDate: true},
			required("product", "Product"),
			required("type", "Transaction type"),
			field("number", "Number"),
			field("name", "Name"),
			required("quantity", "Quantity"),
			required("value", "Inventory cost"),
			field("quantity_after", "Quantity on hand"),
			field("value_after", "Asset value"),
		},
	},
	api.KindOpenInvoices: {
		Export: api.KindOpenInvoicesExport,
		Fields: []api.FieldDef{
			{ID: "date", Label: "Date", Required: true, IsDate: true},
			required("type", "Transaction type"),
			field("number", "Number"),
			required("party", "Customer"),
			field("terms", "Terms"),
			field("due_date", "Due date"),
			field("amount", "Amount"),
			required("open_balance", "Open balance"),
		},
	},
	api.KindUnpaidBills: {
		Export: api.KindUnpaidBillsExport,
		Fields: []api.FieldDef{
			{ID: "date", Label: "Date", Required: true, IsDate: true},
			required("type", "Transaction type"),
			field("number", "Number"),
			required("party", "Vendor"),
			field("due_date", "Due date"),
			field("amount", "Amount"),
			required("open_balance", "Open balance"),
		},
	},
}

// Kinds answers the seven kinds of a cutover, in the order of api.Kinds (the
// spec's Terms table), then the four kinds of a full history, in the order of
// api.HistoryKinds.
func Kinds() []Kind {
	ids := append(append([]struct{ ID, Name string }{}, api.Kinds...), api.HistoryKinds...)
	out := make([]Kind, len(ids))
	for i, k := range ids {
		detail := kindDetails[k.ID]
		out[i] = Kind{ID: k.ID, Name: k.Name, Export: detail.Export, Fields: append([]api.FieldDef(nil), detail.Fields...)}
	}
	return out
}

// KindByID answers the kind with the id.
func KindByID(id string) (Kind, bool) {
	if id == api.KindLists {
		return Kind{ID: api.KindLists, Name: api.KindListsName, Export: api.KindListsExport, Fields: []api.FieldDef{}}, true
	}
	for _, k := range Kinds() {
		if k.ID == id {
			return k, true
		}
	}
	return Kind{}, false
}

// forSource answers the kind as the source reads it. Desktop gives no cost for
// a row of the Inventory Valuation Detail (the planner takes the change of the
// asset value), so there the value is optional and the two "after" fields are
// required.
func (k Kind) forSource(source string) Kind {
	if source != api.SourceDesktop || k.ID != api.KindInventoryHistory {
		return k
	}
	fields := append([]api.FieldDef(nil), k.Fields...)
	for i, f := range fields {
		switch f.ID {
		case "value":
			fields[i].Required = false
		case "quantity_after", "value_after":
			fields[i].Required = true
		}
	}
	k.Fields = fields
	return k
}

// nameField is the field whose column names the row: the first field of the
// kind (name, account, or the order number).
func (k Kind) nameField() string {
	return k.Fields[0].ID
}

// asOfKinds are the reports whose title names the day they are as of (Online;
// a Desktop aging report names no day).
var asOfKinds = map[string]bool{api.KindInventory: true, api.KindBalances: true, api.KindOpenInvoices: true, api.KindUnpaidBills: true}

// groupKinds are the reports that put a group row above the rows of a group.
var groupKinds = map[string]bool{
	api.KindInventory: true, api.KindPurchaseOrders: true,
	api.KindHistory: true, api.KindInventoryHistory: true, api.KindOpenInvoices: true, api.KindUnpaidBills: true,
}

// pathKinds are the reports whose rows need the group rows they are under
// (Row.Group): the transaction id of a Journal block, the item of an Inventory
// Valuation Detail block, the aging bucket of an open item (not read: the party
// is its own column).
var pathKinds = map[string]bool{
	api.KindHistory: true, api.KindInventoryHistory: true, api.KindOpenInvoices: true, api.KindUnpaidBills: true,
}
