package booksquickbooksimport

import (
	"tinycld.org/core/oauth"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// scopePlan admits a token to both routes. They read the posted files and
// answer a plan; they store nothing, so the package has no write scope.
const scopePlan = "books-quickbooks-import:plan"

// registerOAuth declares what an OAuth token may reach. A route missing here
// is default-denied for a token only (a session still works), so the CLI's
// surface is pinned in oauth_scopes_test.go.
func registerOAuth() {
	oauth.RegisterPackage(oauth.Package{
		Slug: "books-quickbooks-import",
		Scopes: []oauth.Scope{
			{ID: scopePlan, Label: "Read QuickBooks export files to plan an import"},
		},
		Endpoints: map[string][]string{
			"POST " + api.InspectPath: {scopePlan},
			"POST " + api.PlanPath:    {scopePlan},
		},
	})
}
