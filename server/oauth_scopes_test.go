package booksquickbooksimport

import (
	"reflect"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase"

	"tinycld.org/core/oauth"
	"tinycld.org/core/rlstest"
)

const wantPlanScope = "books-quickbooks-import:plan"

// The CLI calls both routes with a token. A route that no scope classifies
// is default-denied for a token (403) while a session still works, so only
// this test sees it.
func TestRegister_ClassifiesTheRoutesForTokens(t *testing.T) {
	oauth.ResetRegistry()
	t.Cleanup(oauth.ResetRegistry)
	Register(&pocketbase.PocketBase{App: rlstest.NewAssembledApp(t)})

	if got := oauth.PackageScopes("books-quickbooks-import"); !reflect.DeepEqual(got, []string{wantPlanScope}) {
		t.Fatalf("scopes of books-quickbooks-import = %q, want [%s]", got, wantPlanScope)
	}
	if label := oauth.ScopeLabels()[wantPlanScope]; label != "Read QuickBooks export files to plan an import" {
		t.Errorf("label of %s = %q", wantPlanScope, label)
	}
	for _, path := range []string{"/api/books-quickbooks-import/inspect", "/api/books-quickbooks-import/plan"} {
		rule := oauth.ScopeForRoute("POST", path)
		if len(rule) == 0 {
			t.Errorf("POST %s is default-denied for a token", path)
			continue
		}
		if !rule.SatisfiedBy([]string{wantPlanScope}) {
			t.Errorf("POST %s: %s must admit it (got %v)", path, wantPlanScope, rule)
		}
	}
}
