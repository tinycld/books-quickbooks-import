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
	if strings.Contains(desc, ". ") {
		t.Errorf("history description is more than one sentence: %q", desc)
	}
	for _, want := range []string{
		"one opening balance entry dated the day before the history starts",
		// Spec 10.2: the trial balance amount less the lines of the history, and
		// less what comes in its own entries for receivable, payable and inventory
		// accounts.
		"its trial balance amount less the lines of the history",
		"also less the open items and the opening stock that come in their own entries",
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
