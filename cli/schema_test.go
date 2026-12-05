package cli

import (
	"encoding/json"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"tinycld.org/cli/exitcode"
	"tinycld.org/packages/books-quickbooks-import/api"
)

func schemaOf(t *testing.T, args ...string) schemaDoc {
	t.Helper()
	out, _, err := runCmd(t, nil, "", append([]string{groupName, "schema"}, args...)...)
	if err != nil {
		t.Fatal(err)
	}
	var doc schemaDoc
	if jsonErr := json.Unmarshal([]byte(out), &doc); jsonErr != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", jsonErr, out)
	}
	return doc
}

// A command without a schema is a command an agent cannot call safely. Every
// command that runs (every leaf of the group) must be in `schema`.
func TestEveryCommandHasASchema(t *testing.T) {
	root := newTestRoot(nil)
	group, _, _ := root.Find([]string{groupName})
	listed := map[string]bool{}
	for _, spec := range allSpecs(group) {
		listed[spec.Command] = true
	}
	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		subs := 0
		for _, sub := range cmd.Commands() {
			if sub.Name() == "help" || sub.Name() == "completion" {
				continue
			}
			subs++
			walk(sub)
		}
		if subs == 0 && !listed[cmd.CommandPath()] {
			t.Errorf("%q has no schema: build it with newCommand", cmd.CommandPath())
		}
	}
	walk(group)
}

func TestSchemaOfEverything(t *testing.T) {
	doc := schemaOf(t)
	commands := []string{}
	for _, spec := range doc.Commands {
		commands = append(commands, spec.Command)
		if len(spec.Output) == 0 || string(spec.Output) == "null" {
			t.Errorf("%s has no output schema", spec.Command)
		}
	}
	want := "tinycld books-quickbooks-import cutover plan, tinycld books-quickbooks-import cutover run, " +
		"tinycld books-quickbooks-import inspect, tinycld books-quickbooks-import schema, tinycld books-quickbooks-import sources"
	if got := strings.Join(commands, ", "); got != want {
		t.Errorf("commands = %s\nwant       %s", got, want)
	}
	if len(doc.Conventions.ExitCodes) != 8 {
		t.Errorf("exit codes = %d entries, want the 8 of tinycld.org/cli/exitcode", len(doc.Conventions.ExitCodes))
	}
	for _, code := range doc.Conventions.ExitCodes {
		if code.Name != exitcode.Name(code.Code) || code.Meaning == "" {
			t.Errorf("exit code %d = %+v, want the name of exitcode.Name and a meaning", code.Code, code)
		}
	}
	flags := []string{}
	for _, f := range doc.Conventions.GlobalFlags {
		flags = append(flags, f.Name)
	}
	for _, name := range []string{"--json", "--output", "--quiet", "--yes"} {
		if !strings.Contains(strings.Join(flags, " "), name) {
			t.Errorf("global flags = %v, want %s among them", flags, name)
		}
	}
	if doc.Conventions.Output == "" || doc.Conventions.Input == "" || doc.Conventions.Errors == "" {
		t.Errorf("the conventions must describe output, input and errors: %+v", doc.Conventions)
	}
}

// The error schema must be the document a failed command prints.
func TestErrorSchemaNamesTheFieldsOfTheErrorDocument(t *testing.T) {
	body := errorSchema["properties"].(map[string]any)["error"].(map[string]any)["properties"].(map[string]any)
	printed, _ := json.Marshal(errorBody{Status: 1, Fields: map[string]fieldError{"f": {}}})
	var keys map[string]any
	if err := json.Unmarshal(printed, &keys); err != nil {
		t.Fatal(err)
	}
	for key := range keys {
		if _, ok := body[key]; !ok {
			t.Errorf("the error document has %q, the error schema does not", key)
		}
	}
	if len(body) != len(keys) {
		t.Errorf("error schema has %d properties, the error document %d", len(body), len(keys))
	}
}

// Each entry of the error document's `fields` must have the keys the schema
// describes for its items.
func TestErrorSchemaNamesTheKeysOfEachFieldError(t *testing.T) {
	fields := errorSchema["properties"].(map[string]any)["error"].(map[string]any)["properties"].(map[string]any)["fields"].(map[string]any)
	described := fields["additionalProperties"].(map[string]any)["properties"].(map[string]any)
	printed, _ := json.Marshal(fieldError{})
	var keys map[string]any
	if err := json.Unmarshal(printed, &keys); err != nil {
		t.Fatal(err)
	}
	for key := range keys {
		if _, ok := described[key]; !ok {
			t.Errorf("a field error has %q, the error schema does not", key)
		}
	}
	if len(described) != len(keys) {
		t.Errorf("error schema describes %d field keys, a field error has %d", len(described), len(keys))
	}
}

func TestSchemaOfOneCommand(t *testing.T) {
	out, _, err := runCmd(t, nil, "", groupName, "schema", "sources")
	if err != nil {
		t.Fatal(err)
	}
	var spec commandSpec
	if jsonErr := json.Unmarshal([]byte(out), &spec); jsonErr != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", jsonErr, out)
	}
	if spec.Command != "tinycld books-quickbooks-import sources" || len(spec.Args) != 0 || string(spec.Input) != "null" {
		t.Errorf("spec = %+v", spec)
	}
	if !strings.Contains(string(spec.Output), `"sources"`) {
		t.Errorf("output schema = %s, want the sources property", spec.Output)
	}
}

// schemaProperties reads the property names and the required list of a JSON
// Schema.
func schemaProperties(t *testing.T, raw json.RawMessage) ([]string, []string) {
	t.Helper()
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("not a JSON Schema: %v\n%s", err, raw)
	}
	names := []string{}
	for name := range schema.Properties {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, schema.Required
}

func specOfCommand(t *testing.T, words ...string) commandSpec {
	t.Helper()
	out, _, err := runCmd(t, nil, "", append([]string{groupName, "schema"}, words...)...)
	if err != nil {
		t.Fatalf("schema %v: %v", words, err)
	}
	var spec commandSpec
	if jsonErr := json.Unmarshal([]byte(out), &spec); jsonErr != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", jsonErr, out)
	}
	return spec
}

func TestSchemaOfCutoverRunDescribesTheInputDocumentAndTheResult(t *testing.T) {
	spec := specOfCommand(t, "cutover", "run")
	input, required := schemaProperties(t, spec.Input)
	if want := []string{"date", "date_format", "files", "history", "history_start", "income_and_expenses", "mappings"}; !reflect.DeepEqual(input, want) {
		t.Errorf("input properties = %v, want %v", input, want)
	}
	if !reflect.DeepEqual(required, []string{"date", "files"}) {
		t.Errorf("input required = %v, want [date files]", required)
	}
	output, _ := schemaProperties(t, spec.Output)
	for _, want := range []string{"kinds", "created"} {
		if !slices.Contains(output, want) {
			t.Errorf("output properties = %v, want %s among them", output, want)
		}
	}
}

func TestSchemaOfInspectDescribesTheAnswer(t *testing.T) {
	spec := specOfCommand(t, "inspect")
	output, _ := schemaProperties(t, spec.Output)
	for _, want := range []string{"kind", "headings", "mapping", "row_count", "as_of", "source", "lists", "first_date", "last_date"} {
		if !slices.Contains(output, want) {
			t.Errorf("output properties = %v, want %s among them", output, want)
		}
	}
}

// The file argument of inspect names each file type the server reads, so the
// help cannot fall behind the accept list.
func TestSchemaOfInspectFileArgumentNamesEachAcceptedExtension(t *testing.T) {
	spec := specOfCommand(t, "inspect")
	if len(spec.Args) != 1 || spec.Args[0].Name != "file" {
		t.Fatalf("args = %+v, want the one argument file", spec.Args)
	}
	// A whole-word match: ".xls" is a part of ".xlsx".
	named := regexp.MustCompile(`\.[a-z0-9]+`).FindAllString(spec.Args[0].Help, -1)
	for _, extension := range strings.Split(api.AcceptedExtensions, ",") {
		if !slices.Contains(named, extension) {
			t.Errorf("file help = %q names %v, want %s among them", spec.Args[0].Help, named, extension)
		}
	}
}

// The command path is the group's own name, also when the group was called by
// its alias.
func TestSchemaThroughTheAlias(t *testing.T) {
	out, _, err := runCmd(t, nil, "", "qb-import", "schema", "sources")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"command": "tinycld books-quickbooks-import sources"`) {
		t.Errorf("stdout =\n%s", out)
	}
}

// The document is for programs: JSON in every output mode.
func TestSchemaPrintsJSONInEveryOutputMode(t *testing.T) {
	for _, flags := range [][]string{{}, {"--json"}, {"--output", "csv"}} {
		out, _, err := runCmd(t, nil, "", append([]string{groupName, "schema"}, flags...)...)
		if err != nil || !json.Valid([]byte(out)) {
			t.Errorf("%v: err = %v, stdout is not JSON:\n%s", flags, err, out)
		}
	}
}

func TestSchemaOfAnUnknownCommandIsAUsageError(t *testing.T) {
	out, _, err := runCmd(t, nil, "", groupName, "schema", "import", "quickbooks-online", "--json")
	if got := exitcode.Of(err); got != exitcode.Usage {
		t.Fatalf("exit = %d, want 2; err: %v", got, err)
	}
	if !strings.Contains(err.Error(), `"tinycld books-quickbooks-import import quickbooks-online" is not a command`) {
		t.Errorf("message = %v", err)
	}
	var doc errorDoc
	if jsonErr := json.Unmarshal([]byte(out), &doc); jsonErr != nil || doc.Error.Code != "usage" {
		t.Errorf("stdout must be the JSON error document with code usage: %v\n%s", jsonErr, out)
	}
}

// The Journal blocks belong to the plan; the result of a run keeps its keys.
func TestSchemaOfCutoverRunHasNoJournalBlocks(t *testing.T) {
	spec := specOfCommand(t, "cutover", "run")
	output, required := schemaProperties(t, spec.Output)
	if want := []string{"created", "kinds"}; !reflect.DeepEqual(output, want) {
		t.Errorf("output properties = %v, want %v", output, want)
	}
	if want := []string{"kinds", "created"}; !reflect.DeepEqual(required, want) {
		t.Errorf("output required = %v, want %v", required, want)
	}
}

func TestSchemaOfCutoverPlanNamesTheJournalFilesAndTheWarnings(t *testing.T) {
	spec := specOfCommand(t, "cutover", "plan")
	var schema struct {
		Properties map[string]struct {
			Items struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"items"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(spec.Output, &schema); err != nil {
		t.Fatal(err)
	}
	for field, keys := range map[string][]string{
		"journal_files": {"file", "first", "last", "rows"},
		"journal_gaps":  {"from", "to", "text"},
	} {
		items := schema.Properties[field].Items.Properties
		for _, key := range keys {
			if _, ok := items[key]; !ok {
				t.Errorf("%s items have no %q: %v", field, key, items)
			}
		}
	}
	var kinds struct {
		Items struct {
			Properties struct {
				Rows struct {
					Items struct {
						Properties map[string]json.RawMessage `json:"properties"`
					} `json:"items"`
				} `json:"rows"`
			} `json:"properties"`
		} `json:"items"`
	}
	var top struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(spec.Output, &top); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(top.Properties["kinds"], &kinds); err != nil {
		t.Fatal(err)
	}
	if _, ok := kinds.Items.Properties.Rows.Items.Properties["file"]; !ok {
		t.Errorf("a plan row has no file key")
	}
	for _, words := range [][]string{{"cutover", "plan"}, {"cutover", "run"}} {
		flags := []string{}
		for _, f := range specOfCommand(t, words...).Flags {
			flags = append(flags, f.Name)
		}
		if !slices.Contains(flags, "--confirm-journal-gaps") {
			t.Errorf("%v flags = %v, want confirm-journal-gaps", words, flags)
		}
	}
}
