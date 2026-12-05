package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"tinycld.org/cli/exitcode"
)

// withSources swaps the list for one test.
func withSources(t *testing.T, list []source) {
	t.Helper()
	saved := sources
	sources = list
	t.Cleanup(func() { sources = saved })
}

var twoSources = []source{
	{ID: "quickbooks-online", Name: "QuickBooks Online", Formats: []string{"csv", "xlsx"}, Modes: []string{"cutover"}},
	{ID: "quickbooks-desktop", Name: "QuickBooks Desktop", Formats: []string{"iif"}, Modes: []string{"cutover", "full-history"}},
}

// This version imports a cutover and a full history of QuickBooks Online from
// CSV, .xlsx and .xls files, and of QuickBooks Desktop from IIF files and the
// same three formats.
func TestSourcesListsQuickBooksDesktop(t *testing.T) {
	out, errOut, err := runCmd(t, nil, "", groupName, "sources", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var doc sourcesDoc
	if jsonErr := json.Unmarshal([]byte(out), &doc); jsonErr != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", jsonErr, out)
	}
	online := source{ID: "quickbooks-online", Name: "QuickBooks Online", Formats: []string{"csv", "xlsx", "xls"}, Modes: []string{"cutover", "full-history"}}
	desktop := source{ID: "quickbooks-desktop", Name: "QuickBooks Desktop", Formats: []string{"iif", "csv", "xlsx", "xls"}, Modes: []string{"cutover", "full-history"}}
	if len(doc.Sources) != 2 || !reflect.DeepEqual(doc.Sources[0], online) || !reflect.DeepEqual(doc.Sources[1], desktop) {
		t.Errorf("sources = %+v, want exactly %+v and %+v", doc.Sources, online, desktop)
	}
	if errOut != "" {
		t.Errorf("stderr = %q, want nothing: the version imports a source", errOut)
	}
}

// A nil list must print an empty array too: a later unit may assign one.
func TestSourcesIsAnEmptyArrayWhenTheListIsNil(t *testing.T) {
	withSources(t, nil)
	out, _, err := runCmd(t, nil, "", groupName, "sources", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(strings.Fields(out), "") != `{"sources":[]}` {
		t.Errorf("stdout = %s, want {\"sources\": []}", out)
	}
}

func TestSourcesQuietPrintsNoNote(t *testing.T) {
	_, errOut, err := runCmd(t, nil, "", groupName, "sources", "--json", "--quiet")
	if err != nil || errOut != "" {
		t.Errorf("stderr = %q, err = %v; want nothing with --quiet", errOut, err)
	}
}

func TestSourcesJSONListsEachSource(t *testing.T) {
	withSources(t, twoSources)
	out, errOut, err := runCmd(t, nil, "", groupName, "sources", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var doc sourcesDoc
	if jsonErr := json.Unmarshal([]byte(out), &doc); jsonErr != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", jsonErr, out)
	}
	if len(doc.Sources) != 2 || doc.Sources[0].ID != "quickbooks-online" || doc.Sources[1].Modes[1] != "full-history" {
		t.Errorf("sources = %+v", doc.Sources)
	}
	if errOut != "" {
		t.Errorf("stderr = %q, want nothing when there are sources", errOut)
	}
}

func TestSourcesTable(t *testing.T) {
	withSources(t, twoSources)
	out, _, err := runCmd(t, nil, "", groupName, "sources")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 || strings.Join(strings.Fields(lines[0]), " ") != "ID NAME FORMATS MODES" {
		t.Fatalf("table =\n%s", out)
	}
	if !strings.Contains(lines[2], "cutover, full-history") {
		t.Errorf("row = %q, want the modes joined with a comma", lines[2])
	}
}

// A cell that holds a comma must stay one CSV field.
func TestSourcesCSVQuotesAListCell(t *testing.T) {
	withSources(t, twoSources)
	out, _, err := runCmd(t, nil, "", groupName, "sources", "--output", "csv")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `quickbooks-online,QuickBooks Online,"csv, xlsx",cutover`) {
		t.Errorf("csv =\n%s", out)
	}
}

func TestSourcesTakesNoArgument(t *testing.T) {
	_, _, err := runCmd(t, nil, "", groupName, "sources", "quickbooks-online")
	if got := exitcode.Of(err); got != exitcode.Usage {
		t.Fatalf("exit = %d, want 2; err: %v", got, err)
	}
}
