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
	want := "writes an opening balance entry dated the day before the history starts"
	if !strings.Contains(desc, want) {
		t.Errorf("history description %q does not contain %q", desc, want)
	}
}
