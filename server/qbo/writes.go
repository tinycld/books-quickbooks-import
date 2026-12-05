package qbo

import (
	"encoding/json"
	"fmt"

	"tinycld.org/packages/books-quickbooks-import/api"
)

// body is the JSON text of a record body, keys sorted. A top-level key whose
// value is nil, "" or false is left out, so Books gives the field its default;
// a nested object such as an address keeps its empty strings. inactive is
// never sent: the import makes no inactive record.
func body(fields map[string]any) string {
	out := make(map[string]any, len(fields))
	for key, value := range fields {
		if key == "inactive" {
			continue
		}
		switch v := value.(type) {
		case nil:
			continue
		case string:
			if v == "" {
				continue
			}
		case bool:
			if !v {
				continue
			}
		}
		out[key] = value
	}
	text, err := json.Marshal(out)
	if err != nil {
		// Only a NaN or an infinite number fails, and no planner makes one.
		panic(fmt.Sprintf("qbo: marshal a record body: %v", err))
	}
	return string(text)
}

// pendingWrite is a record write and the rows it finishes: one kind id for
// each row whose own record it is. A parent account that the plan makes for a
// row finishes no row.
type pendingWrite struct {
	write    api.RecordWrite
	finishes []string
}

// addGroups cuts the writes into groups of at most size writes, one
// transaction each, and adds them to the run. Each group's Done counts the
// rows its writes finish, the group's kind first.
func (r *run) addGroups(kind string, size int, writes []pendingWrite) {
	for start := 0; start < len(writes); start += size {
		end := min(start+size, len(writes))
		group := api.WriteGroup{Kind: kind, Done: []api.KindCount{}, Writes: []api.RecordWrite{}}
		counts := map[string]int{}
		order := []string{kind}
		for _, w := range writes[start:end] {
			group.Writes = append(group.Writes, w.write)
			for _, k := range w.finishes {
				if counts[k] == 0 && k != kind {
					order = append(order, k)
				}
				counts[k]++
			}
		}
		for _, k := range order {
			if counts[k] > 0 {
				group.Done = append(group.Done, api.KindCount{Kind: k, Rows: counts[k]})
			}
		}
		r.addGroup(group)
	}
}
