package qbo

import (
	"sort"
	"strings"
)

// subGroupsMarker is how QuickBooks ends the total row of a group that has
// groups of its own: "Total for Hartley Outdoor Supply with sub-customers",
// "Total for Filtration with sub-items".
const subGroupsMarker = " with sub-"

// totalName answers the folded group name of a total row, its full folded name
// (with any " with sub-<word>" ending kept), and whether the row looks like the
// total of the group with its sub-groups. The report's last total row, "TOTAL",
// has the name "".
func totalName(first string) (name, full string, withSubs bool) {
	full = strings.TrimSpace(strings.TrimPrefix(Fold(first), "total for"))
	if full == "total" {
		return "", "", false
	}
	if i := strings.LastIndex(full, subGroupsMarker); i >= 0 && !strings.Contains(full[i+len(subGroupsMarker):], " ") {
		return strings.TrimSpace(full[:i]), full, true
	}
	return full, full, false
}

// emptyGroup is a group row that closed with no data row under it.
type emptyGroup struct {
	// row is the 0-based grid row of the group row.
	row int
	// path is the texts of the open groups, the group itself last.
	path []string
}

// openGroup is a group that a group row opened and no total row closed yet.
type openGroup struct {
	row     int
	hasData bool
}

// groupPaths answers, for each data row below the header (by its 0-based grid
// row), the texts of the group rows it is under, outermost first. A group row
// opens a group. The total row of a group closes it; the total row of a group
// whose sub-groups follow its own rows ("Total for X", then the sub-groups,
// then "Total for X with sub-...") closes it only at the second total. A total
// row that names no open group changes nothing, and "TOTAL" closes every group.
// It also answers, in file order, each group that a total row closed with no
// data row under it; a group still open at the end of the file is not one (the
// report's footer rows look like group rows).
func groupPaths(grid [][]string, header int, kind Kind, mapping map[string]int) (map[int][]string, []emptyGroup) {
	// lastSubsTotal is, for a folded group name, the last row that is its
	// total with sub-groups.
	lastSubsTotal := map[string]int{}
	// The gate of dataRows: without a column for the kind's first field no row
	// is a group row, and every row keeps an empty path.
	groups := mapping[kind.nameField()] >= 0
	// seen holds the folded names of the group rows above the row: a total whose
	// full name is one of them is the plain total of that group, not a
	// sub-groups total.
	seen := map[string]bool{}
	for i := header + 1; i < len(grid); i++ {
		columns := nonBlankColumns(grid[i])
		if len(columns) == 0 {
			continue
		}
		first := grid[i][columns[0]]
		if !isTotalRow(first) {
			if groups && isGroupRow(grid[i], kind, mapping) {
				seen[Fold(first)] = true
			}
			continue
		}
		if name, full, withSubs := totalName(first); withSubs && !seen[full] {
			lastSubsTotal[name] = i
		}
	}
	paths := map[int][]string{}
	var open []string
	var states []openGroup
	var empties []emptyGroup
	// closeFrom closes the open groups from the level down.
	closeFrom := func(level int) {
		for l := level; l < len(open); l++ {
			if !states[l].hasData {
				empties = append(empties, emptyGroup{row: states[l].row, path: append([]string{}, open[:l+1]...)})
			}
		}
		open, states = open[:level], states[:level]
	}
	for i := header + 1; i < len(grid); i++ {
		cells := grid[i]
		columns := nonBlankColumns(cells)
		if len(columns) == 0 {
			continue
		}
		first := cells[columns[0]]
		if isTotalRow(first) {
			name, full, withSubs := totalName(first)
			if name == "" {
				closeFrom(0)
				continue
			}
			// A group's own name can end in " with sub-<word>": when the short
			// name is not open, the row is the plain total of the full name.
			if withSubs && !isOpen(open, name) {
				name, withSubs = full, false
			}
			// inner and outer are the innermost and the outermost open group
			// with the name; a sub-group may have the name of its parent.
			inner, outer := -1, -1
			for level, text := range open {
				if Fold(text) != name {
					continue
				}
				if outer < 0 {
					outer = level
				}
				inner = level
			}
			switch {
			case inner < 0:
			case withSubs:
				closeFrom(outer)
			case inner != outer || lastSubsTotal[name] < i:
				closeFrom(inner)
			}
			continue
		}
		if groups && isGroupRow(cells, kind, mapping) {
			open = append(open, first)
			states = append(states, openGroup{row: i})
			continue
		}
		paths[i] = append([]string{}, open...)
		for l := range states {
			states[l].hasData = true
		}
	}
	// An outer group closes after the groups inside it.
	sort.Slice(empties, func(a, b int) bool { return empties[a].row < empties[b].row })
	return paths, empties
}

func isOpen(open []string, name string) bool {
	for _, text := range open {
		if Fold(text) == name {
			return true
		}
	}
	return false
}
