// Package qbo reads the files that QuickBooks Online exports: it finds the
// header row, recognises the kind of the file from its headings, suggests a
// column for each field, and reads the cells of the data rows.
package qbo

import "tinycld.org/packages/books-quickbooks-import/api"

// Kind is one of the seven files of a cutover.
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

// kinds is in the order of the spec's Terms table.
var kinds = []Kind{
	{
		ID: "accounts", Name: "Chart of accounts", Export: "Account List report",
		Fields: []api.FieldDef{
			required("name", "Name"),
			required("type", "Type"),
			field("detail_type", "Detail type"),
			field("number", "Number"),
			field("description", "Description"),
		},
	},
	{
		ID: "customers", Name: "Customers", Export: "Customers list, Export to Excel",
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
	{
		ID: "vendors", Name: "Vendors", Export: "Vendors list, Export to Excel",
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
	{
		ID: "products", Name: "Products and services", Export: "Products and Services list, Export to Excel",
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
	{
		ID: "inventory", Name: "Inventory value", Export: "Inventory Valuation Summary report, as of the starting date",
		Fields: []api.FieldDef{
			required("name", "Item"),
			required("quantity", "Quantity"),
			required("value", "Asset value"),
		},
	},
	{
		ID: "balances", Name: "Opening balances", Export: "Trial Balance report, as of the starting date",
		Fields: []api.FieldDef{
			required("account", "Account"),
			required("debit", "Debit"),
			required("credit", "Credit"),
		},
	},
	{
		ID: "purchase-orders", Name: "Open purchase orders", Export: "Open Purchase Order Detail report",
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
}

// Kinds answers the seven kinds, in the order of the spec's Terms table.
func Kinds() []Kind {
	out := make([]Kind, len(kinds))
	for i, k := range kinds {
		k.Fields = append([]api.FieldDef(nil), k.Fields...)
		out[i] = k
	}
	return out
}

// KindByID answers the kind with the id.
func KindByID(id string) (Kind, bool) {
	for _, k := range Kinds() {
		if k.ID == id {
			return k, true
		}
	}
	return Kind{}, false
}

// nameField is the field whose column names the row: the first field of the
// kind (name, account, or the order number).
func (k Kind) nameField() string {
	return k.Fields[0].ID
}

// asOfKinds are the reports whose title names the day they are as of.
var asOfKinds = map[string]bool{"inventory": true, "balances": true}

// groupKinds are the reports that put a group row above the rows of a group.
var groupKinds = map[string]bool{"inventory": true, "purchase-orders": true}
