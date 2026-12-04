package cli

import (
	"strings"
	"testing"
)

// The `history` key of the input schema tells what a full history writes:
// planHistoryOpening (server/qbo/plan_history_start.go) writes the history's
// own opening balance entry, dated the day before the history starts.
func TestCutoverInputSchema_HistoryTellsTheOpeningEntry(t *testing.T) {
	props := cutoverInputSchema["properties"].(map[string]any)
	desc := props["history"].(map[string]any)["description"].(string)
	if strings.Contains(desc, "writes no opening balance entry") {
		t.Errorf("history description says no opening balance entry: %q", desc)
	}
	for _, want := range []string{
		"writes an opening balance entry dated the day before the history starts",
		// deriveRow subtracts openingLess (the party entries) and lineAmount the
		// opening stock: the entry alone is not the trial balance less the history.
		"The open balances of the customers and vendors and the opening stock of the items come in their own entries. Together with the opening balance entry, they are the trial balance less the transactions of the history.",
	} {
		if !strings.Contains(desc, want) {
			t.Errorf("history description %q does not contain %q", desc, want)
		}
	}
	if strings.Contains(desc, "history starts: the trial balance less") {
		t.Errorf("history description says the entry alone is the trial balance less the history: %q", desc)
	}
}

// With history, the income and expenses entry is planned only in case b of
// spec 10.3 (incomeInRun, server/qbo/plan_history_start.go): the history
// starts after the first day of the fiscal year.
func TestCutoverInputSchema_IncomeTellsTheHistoryCase(t *testing.T) {
	props := cutoverInputSchema["properties"].(map[string]any)
	desc := props["income_and_expenses"].(map[string]any)["description"].(string)
	want := "with `history: true`, it counts only when the history starts later in the fiscal year: it then brings the income and expenses before the history start"
	if !strings.Contains(desc, want) {
		t.Errorf("income_and_expenses description %q does not contain %q", desc, want)
	}
}
