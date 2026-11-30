package qbo

import (
	"encoding/json"
	"fmt"
	"sort"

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

// The ranks of the documents of one day: the entries first, then the
// inventory adjustments, then the invoices and bills.
const (
	docRankEntry = iota
	docRankAdjustment
	docRankDocument
)

// docGroupSize is the most creates, and the most documents (posts), of one
// group of documents. A document with more creates has a group of its own: a
// document is never cut.
const docGroupSize = 400

// plannedDoc is one record of the history that is written as a draft with
// its lines and then posted. A create and its post cannot be in one group
// (Books posts a draft that a transaction before it made), so the creates of
// some documents are one group and their posts are the next.
type plannedDoc struct {
	day   string
	rank  int
	order int
	// kind is the kind of the groups of the document.
	kind string
	// creates is empty for a draft that an earlier run wrote.
	creates []api.RecordWrite
	post    api.RecordWrite
	// done is the rows that are finished when the post is done.
	done []api.KindCount
}

// emitDocs adds the groups of the documents of the run: by day, then by rank,
// then in the order of the files. Documents of one kind that follow each other
// share a group of creates and a group of posts.
func (r *run) emitDocs() {
	docs := r.docs
	sort.SliceStable(docs, func(i, j int) bool {
		a, b := docs[i], docs[j]
		if a.day != b.day {
			return a.day < b.day
		}
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		return a.order < b.order
	})
	for start := 0; start < len(docs); {
		end, creates := start, 0
		for end < len(docs) && docs[end].kind == docs[start].kind && (end == start || (creates+len(docs[end].creates) <= docGroupSize && end-start < docGroupSize)) {
			creates += len(docs[end].creates)
			end++
		}
		r.addDocGroups(docs[start:end])
		start = end
	}
	r.docs = nil
}

func (r *run) addDocGroups(docs []plannedDoc) {
	kind := docs[0].kind
	create := api.WriteGroup{Kind: kind, Done: []api.KindCount{}, Writes: []api.RecordWrite{}}
	post := api.WriteGroup{Kind: kind, Done: []api.KindCount{}, Writes: []api.RecordWrite{}}
	counts := map[string]int{}
	order := []string{kind}
	for _, doc := range docs {
		create.Writes = append(create.Writes, doc.creates...)
		post.Writes = append(post.Writes, doc.post)
		for _, done := range doc.done {
			if counts[done.Kind] == 0 && done.Kind != kind {
				order = append(order, done.Kind)
			}
			counts[done.Kind] += done.Rows
		}
	}
	for _, k := range order {
		if counts[k] > 0 {
			post.Done = append(post.Done, api.KindCount{Kind: k, Rows: counts[k]})
		}
	}
	if len(create.Writes) > 0 {
		r.addGroup(create)
	}
	r.addGroup(post)
}
