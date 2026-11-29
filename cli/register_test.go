package cli

import (
	"os"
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

// Packages never import each other: the module must build in an assembly
// without Books, which is how CI assembles this package.
func TestTheModuleRequiresNoOtherPackage(t *testing.T) {
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(mod), "\n") {
		if strings.Contains(line, "tinycld.org/packages/") && !strings.HasPrefix(line, "module ") {
			t.Errorf("go.mod names another package's module: %s", strings.TrimSpace(line))
		}
		if strings.Contains(line, "tinycld.org/core") {
			t.Errorf("go.mod names core: the CLI is an HTTP client only: %s", strings.TrimSpace(line))
		}
	}
}
