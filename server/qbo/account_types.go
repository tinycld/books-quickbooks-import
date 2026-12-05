package qbo

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// account_types.json is a copy of the Books table of account types and their
// detail types (../books/server/account_types.json): the package imports no
// Books code, and TestAccountTypes_EqualBooks fails when the copy drifts.
//
//go:embed account_types.json
var accountTypesJSON []byte

type detailType struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type accountType struct {
	Key         string       `json:"key"`
	Label       string       `json:"label"`
	DetailTypes []detailType `json:"detailTypes"`
}

// detailRetainedEarnings is the detail type Books allows on one account only.
const detailRetainedEarnings = "retained_earnings"

// quickBooksTypeNames are the QuickBooks Online account types, singular and
// plural, for each Books type key. They are compared after Fold.
var quickBooksTypeNames = map[string][]string{
	"bank":                    {"Bank", "Banks"},
	"accounts_receivable":     {"Accounts receivable (A/R)", "Accounts receivable", "A/R"},
	"other_current_asset":     {"Other Current Asset", "Other Current Assets"},
	"fixed_asset":             {"Fixed Asset", "Fixed Assets"},
	"other_asset":             {"Other Asset", "Other Assets"},
	"accounts_payable":        {"Accounts payable (A/P)", "Accounts payable", "A/P"},
	"credit_card":             {"Credit Card", "Credit Cards"},
	"other_current_liability": {"Other Current Liability", "Other Current Liabilities"},
	"long_term_liability":     {"Long Term Liability", "Long Term Liabilities", "Long-term liability", "Long-term liabilities"},
	"equity":                  {"Equity"},
	"income":                  {"Income"},
	"cost_of_goods_sold":      {"Cost of Goods Sold"},
	"expense":                 {"Expense", "Expenses"},
	"other_income":            {"Other Income"},
	"other_expense":           {"Other Expense", "Other Expenses"},
}

// noOtherFallback is the detail type of a QuickBooks detail type that Books
// does not have, for a Books type with no detail type whose key starts with
// "other". Equity takes Owner's equity, never Opening balance equity: Books
// keeps that one for its own opening balance entry.
var noOtherFallback = map[string]string{
	"bank":                "checking",
	"accounts_receivable": "accounts_receivable",
	"accounts_payable":    "accounts_payable",
	"credit_card":         "credit_card",
	"equity":              "owners_equity",
}

var (
	accountTypes    = mustAccountTypes()
	booksTypeByName = mustBooksTypeByName()
)

func mustAccountTypes() map[string]accountType {
	var list []accountType
	if err := json.Unmarshal(accountTypesJSON, &list); err != nil {
		panic(fmt.Sprintf("qbo: account_types.json: %v", err))
	}
	out := make(map[string]accountType, len(list))
	for _, at := range list {
		out[at.Key] = at
	}
	for key := range out {
		if _, ok := fallbackDetail(out[key]); !ok {
			panic(fmt.Sprintf("qbo: account type %s has no fallback detail type", key))
		}
	}
	return out
}

func mustBooksTypeByName() map[string]string {
	out := map[string]string{}
	for key, names := range quickBooksTypeNames {
		if _, ok := accountTypes[key]; !ok {
			panic(fmt.Sprintf("qbo: %s is not a Books account type", key))
		}
		for _, name := range names {
			out[Fold(name)] = key
		}
	}
	return out
}

// booksTypeOf answers the Books type key of a QuickBooks account type.
func booksTypeOf(quickBooks string) (string, bool) {
	key, ok := booksTypeByName[Fold(quickBooks)]
	return key, ok
}

// fallbackDetail is the first detail type of the type whose key starts with
// "other", else the type's entry of noOtherFallback.
func fallbackDetail(at accountType) (detailType, bool) {
	for _, dt := range at.DetailTypes {
		if strings.HasPrefix(dt.Key, "other") {
			return dt, true
		}
	}
	key := noOtherFallback[at.Key]
	for _, dt := range at.DetailTypes {
		if dt.Key == key {
			return dt, true
		}
	}
	return detailType{}, false
}

// detailTypeOf maps a QuickBooks detail type to a detail type of the Books
// type: the one whose label or key folds to the same text, else the fallback,
// with a detail that says so.
func detailTypeOf(typeKey, quickBooks string) (key, detail string) {
	at := accountTypes[typeKey]
	folded := Fold(quickBooks)
	if folded != "" {
		for _, dt := range at.DetailTypes {
			if Fold(dt.Label) == folded || Fold(strings.ReplaceAll(dt.Key, "_", " ")) == folded {
				return dt.Key, ""
			}
		}
	}
	fallback, _ := fallbackDetail(at)
	if folded == "" {
		return fallback.Key, fmt.Sprintf("No detail type: set to %s.", fallback.Label)
	}
	return fallback.Key, fmt.Sprintf("Detail type %s is not in Books: set to %s.", strings.TrimSpace(quickBooks), fallback.Label)
}

// typeLabel is the label of a Books account type.
func typeLabel(typeKey string) string {
	return accountTypes[typeKey].Label
}
