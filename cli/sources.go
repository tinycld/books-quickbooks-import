package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"tinycld.org/cli/output"
	"tinycld.org/packages/books-quickbooks-import/api"
)

// source is one kind of QuickBooks data this version can import.
type source struct {
	// ID is the word the import commands take.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Formats are the file formats of the source, for example "csv".
	Formats []string `json:"formats"`
	// Modes are the import modes of the source: "cutover", "full-history".
	Modes []string `json:"modes"`
}

type sourcesDoc struct {
	Sources []source `json:"sources"`
}

// sourceNames is the name of each source id the server answers with. It is
// fixed, so a test that swaps `sources` cannot hide a name from `inspect`.
var sourceNames = map[string]string{
	api.SourceOnline:  "QuickBooks Online",
	api.SourceDesktop: "QuickBooks Desktop",
}

// sources lists what this version imports. The unit that adds an import adds
// its source here, so `sources` and the import commands cannot disagree.
var sources = []source{
	{ID: api.SourceOnline, Name: sourceNames[api.SourceOnline], Formats: acceptedFormats(), Modes: []string{"cutover", "full-history"}},
	{ID: api.SourceDesktop, Name: sourceNames[api.SourceDesktop], Formats: append([]string{"iif"}, acceptedFormats()...), Modes: []string{"cutover", "full-history"}},
}

// acceptedFormats are the extensions of QuickBooks Online
// (api.OnlineExtensions, ".csv,.xlsx,.xls") without their dots.
func acceptedFormats() []string { return formatsOf(api.OnlineExtensions) }

// formatsOf is a comma-separated list of extensions without their dots.
func formatsOf(extensions string) []string {
	formats := []string{}
	for _, extension := range strings.Split(extensions, ",") {
		formats = append(formats, strings.TrimPrefix(strings.TrimSpace(extension), "."))
	}
	return formats
}

var sourcesSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"sources": map[string]any{
			"type":        "array",
			"description": "the kinds of QuickBooks data this version imports",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":      map[string]any{"type": "string", "description": "the word the import commands take"},
					"name":    map[string]any{"type": "string"},
					"formats": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"modes":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				},
				"required": []string{"id", "name", "formats", "modes"},
			},
		},
	},
	"required": []string{"sources"},
}

// newSourcesCmd is `tinycld books-quickbooks-import sources`. It asks the
// server nothing: the list belongs to the tool's version.
func newSourcesCmd() *cobra.Command {
	return newCommand(commandDef{
		Name:   "sources",
		Short:  "List the kinds of QuickBooks data this version imports",
		Output: sourcesSchema,
	}, func(cmd *cobra.Command, _ []string, o output.Options, _ bool) error {
		list := append([]source{}, sources...)
		rows := make([][]string, len(list))
		for i, s := range list {
			rows[i] = []string{s.ID, s.Name, strings.Join(s.Formats, ", "), strings.Join(s.Modes, ", ")}
		}
		return o.Write(cmd.OutOrStdout(), []string{"ID", "NAME", "FORMATS", "MODES"}, rows, sourcesDoc{Sources: list})
	})
}
