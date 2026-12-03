package frontmatter

import (
	"slices"
	"sync"
	"testing"
)

// roleRecords is one title, one contact e-mail and a malformed neighbour: enough for the role
// reader, the e-mail reader and the decoders to do real work.
func roleRecords() []map[string]any {
	return []map[string]any{
		{"kind": "flow_candidate", "owner": int64(1), "items": []any{
			map[string]any{"type": "text", "text": "A Title ", "space": " "},
			map[string]any{"type": "text", "text": "alice@x.org"},
		}},
		{"kind": "role", "type": "fact", "role": "title", "profile": "kernel", "tap": "title",
			"spans": []any{map[string]any{"owner": int64(1), "first": int64(1), "last": int64(1)}}},
		{"kind": "role", "type": "fact", "role": "frontmatter", "profile": "kernel", "tap": "maketitle",
			"spans": []any{map[string]any{"owner": int64(1), "first": int64(1), "last": int64(2)}}},
	}
}

// TestDecodeStreamDataToleratesMalformedRecords: wrong types, nulls and nested garbage decode to
// zero values; nothing panics.
func TestDecodeStreamDataToleratesMalformedRecords(t *testing.T) {
	records := []map[string]any{
		nil,
		{},
		{"kind": 7},
		{"kind": "flow_candidate", "items": []any{nil, "x", map[string]any{"type": "text", "text": 7}}},
		{"kind": "role", "type": "fact", "spans": []any{nil, map[string]any{"owner": 1.5, "joins": "yes"}}},
		{"kind": "note", "type": "body", "marks": []any{"x", nil}},
		{"kind": "font", "type": "declared", "style": []any{}},
		{"kind": "math"},
	}
	data := DecodeStreamData(records)
	if len(data.Flows) != 1 || len(data.Flows[0].Items) != 3 || len(data.RoleFacts) != 1 ||
		len(data.NoteBodies) != 1 || len(data.Fonts) != 1 || len(data.Maths) != 1 {
		t.Fatalf("decoded %+v", data)
	}
	if data.Flows[0].Items[1].Text != "" || data.RoleFacts[0].Spans[0].Owner != 0 {
		t.Errorf("a malformed value decoded as %+v", data)
	}
	if _, ok := RoleShadow(records); ok {
		t.Error("malformed records named a profile")
	}
}

// TestRoleExtractionConcurrently: the role, e-mail and printed-text readers share no mutable state,
// and the same stream gives the same front matter to every reader.
func TestRoleExtractionConcurrently(t *testing.T) {
	records := roleRecords()
	data := DecodeStreamData(records)
	shadow, ok := RoleShadow(records)
	if !ok || shadow.Profile != "kernel" || shadow.Title.Text != "A Title" {
		t.Fatalf("shadow %+v, %v", shadow, ok)
	}
	if emails := TitleEmails(records); !slices.Equal(emails, []string{"alice@x.org"}) {
		t.Errorf("emails %v", emails)
	}
	if texts := RoleTextsTyped(data, "title"); !slices.Equal(texts, []string{"ATitle"}) {
		t.Errorf("title texts %v", texts)
	}
	if RoleNoProfile(records) {
		t.Error("a profiled stream reported no profile")
	}
	if got := TrimTitleMark("  A Title ∗ "); got != "A Title" {
		t.Errorf("TrimTitleMark = %q", got)
	}
	if got := PrintedText("a  b"); got != "; printed text «a b»" {
		t.Errorf("PrintedText = %q", got)
	}
	if PrintedText("a «b»") != "" || AbstractBegins("short") != "" || PrintedAbstract([]string{"short"}) != "" {
		t.Error("an unnameable loss was named")
	}
	if got := Clip("abcdef", 3); got != "abc…" {
		t.Errorf("Clip = %q", got)
	}

	errs := make(chan error, 8)
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 40 {
				got, found := RoleShadow(records)
				if !found || got.Profile != shadow.Profile || got.Title.Text != shadow.Title.Text {
					errs <- errFrontmatter("shadow changed")
					return
				}
				if emails := TitleEmailsTyped(data); !slices.Equal(emails, []string{"alice@x.org"}) {
					errs <- errFrontmatter("emails changed")
					return
				}
				if texts := RoleTextsTyped(data, "title"); !slices.Equal(texts, []string{"ATitle"}) {
					errs <- errFrontmatter("title texts changed")
					return
				}
				_ = DecodeStreamData([]map[string]any{nil, {"kind": "role", "type": "fact", "spans": []any{nil}}})
			}
		})
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

type errFrontmatter string

func (e errFrontmatter) Error() string { return string(e) }
