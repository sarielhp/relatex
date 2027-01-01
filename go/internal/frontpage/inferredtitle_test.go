package frontpage

import "testing"

func inferredRecord() map[string]any {
	record := observedRecord("")
	delete(record, "abstract")
	delete(record, "abstract_blocks")
	record["authors"], record["title_blocks"], record[TitleInferredKey] = []any{}, []any{"p1"}, true
	return record
}

// The record of a title set by hand is read and written with its mark, and holds nothing a role would have given it.
func TestTheRecordOfAnInferredTitle(t *testing.T) {
	document := abstractDocument()
	document["frontmatter"] = inferredRecord()
	if err := CheckNew(document); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(record map[string]any){
		"without its blocks": func(record map[string]any) { delete(record, "title_blocks") },
		"with an author": func(record map[string]any) {
			record["authors"] = []any{map[string]any{"name": "Ada", "affiliations": []any{}, "emails": []any{}}}
		},
		"marked false": func(record map[string]any) { record[TitleInferredKey] = false },
	} {
		record := inferredRecord()
		change(record)
		document["frontmatter"] = record
		if CheckNew(document) == nil {
			t.Errorf("a record %s was accepted", name)
		}
	}
}
