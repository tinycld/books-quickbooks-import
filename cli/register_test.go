package cli

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestRegisterAddsTheGroupUnderThePackageSlug(t *testing.T) {
	root := newTestRoot(nil)
	group, _, err := root.Find([]string{groupName})
	if err != nil || group == nil {
		t.Fatalf("the books-quickbooks-import group was not found: err = %v", err)
	}
	if group.Name() != "books-quickbooks-import" {
		t.Fatalf("group = %q, want the books-quickbooks-import group", group.Name())
	}
	if group.Short == "" {
		t.Error("the group has no summary for `tinycld --help`")
	}
}

func TestTheShortAliasReachesTheGroup(t *testing.T) {
	root := newTestRoot(nil)
	group, _, err := root.Find([]string{"qb-import"})
	if err != nil || group == nil {
		t.Fatalf("`tinycld qb-import` was not found: err = %v", err)
	}
	if group.Name() != groupName {
		t.Fatalf("`tinycld qb-import` found %q, want %q", group.Name(), groupName)
	}
}

func TestBareGroupPrintsHelp(t *testing.T) {
	out, _, err := runCmd(t, nil, "", groupName)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Usage:") {
		t.Errorf("`tinycld %s` did not print the help:\n%s", groupName, out)
	}
}

// packageServerModule is the package's own server module, which holds the request and
// response shapes of the import routes (server/api).
const packageServerModule = "tinycld.org/packages/books-quickbooks-import"

// goModProblems lists each line of a go.mod that names another package's
// module or core. The package's own module, and its cli module, are allowed.
func goModProblems(mod string) []string {
	problems := []string{}
	for _, line := range strings.Split(mod, "\n") {
		trimmed := strings.TrimSpace(line)
		for _, word := range strings.Fields(trimmed) {
			if strings.HasPrefix(word, "tinycld.org/packages/") && word != packageServerModule && word != packageServerModule+"/cli" {
				problems = append(problems, "go.mod names another package's module: "+trimmed)
			}
			if strings.HasPrefix(word, "tinycld.org/core") {
				problems = append(problems, "go.mod names core: the CLI is an HTTP client only: "+trimmed)
			}
		}
	}
	return problems
}

// Packages never import each other: the module must build in an assembly
// without Books, which is how CI assembles this package. It requires the
// package's own server module for the shapes of the routes, as mail/cli does.
func TestTheModuleRequiresNoOtherPackage(t *testing.T) {
	data, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	mod := string(data)
	for _, problem := range goModProblems(mod) {
		t.Error(problem)
	}
	requires := regexp.MustCompile(`(?m)^\s*(require\s+)?` + regexp.QuoteMeta(packageServerModule) + `\s+v0\.0\.0\s*$`)
	if !requires.MatchString(mod) {
		t.Errorf("go.mod does not require %s v0.0.0:\n%s", packageServerModule, mod)
	}
	replaces := regexp.MustCompile(`(?m)^\s*replace\s+` + regexp.QuoteMeta(packageServerModule) + `\s+=>\s+\.\./server\s*$`)
	if !replaces.MatchString(mod) {
		t.Errorf("go.mod does not replace %s with ../server:\n%s", packageServerModule, mod)
	}
}

func TestTheModuleCheckAllowsOnlyThePackagesOwnModule(t *testing.T) {
	allowed := "module tinycld.org/packages/books-quickbooks-import/cli\n\nrequire (\n\ttinycld.org/cli v0.0.0\n\ttinycld.org/packages/books-quickbooks-import v0.0.0\n)\n\nreplace tinycld.org/packages/books-quickbooks-import => ../server\n"
	if problems := goModProblems(allowed); len(problems) != 0 {
		t.Errorf("the package's own module was refused: %v", problems)
	}
	for _, line := range []string{
		"\ttinycld.org/packages/books v0.0.0",
		"require tinycld.org/packages/books v0.0.0",
		"replace tinycld.org/packages/books => ../../books/server",
		"\ttinycld.org/packages/mail v0.0.0",
		"\ttinycld.org/core v0.0.0",
	} {
		if problems := goModProblems(allowed + line + "\n"); len(problems) == 0 {
			t.Errorf("the line %q was allowed", line)
		}
	}
}
