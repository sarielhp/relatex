package extlinks

import (
	"strings"
	"testing"
)

func TestReadDescriptorsCanonicalRecordShape(t *testing.T) {
	empty, err := ReadDescriptors("../../..", linkDocument(), false)
	if err != nil || empty == nil {
		t.Fatalf("empty descriptors = %#v, %v", empty, err)
	}
	assertRecordsJSON(t, empty, `[]`)

	text := map[string]any{"type": "text", "text": " \t", Field: "n-link"}
	math := map[string]any{"type": "math", "node": "n-math", Field: "n-link"}
	image := map[string]any{"type": "image", Field: "n-link"}
	newDoc := func() map[string]any {
		doc := linkDocument(text, math, image)
		doc["nodes"].(map[string]any)["n-math"] = map[string]any{"mathml": "<math><msqrt><mi>x</mi></msqrt></math>"}
		doc["external_links"] = map[string]any{"items": map[string]any{"n-link": map[string]any{"href": "https://example.org"}}}
		return doc
	}
	declared := map[string]any{"id": "declared", "href": "https://example.org",
		"extra": []any{map[string]any{"count": int64(1), "empty": []any{}}}}
	native := []string{
		`{"block":"n-block","href":"https://example.org","id":"n-1ec0035152c8bc580d893bf4e44ffa9a4edd451ef4715d2bc6ad4bd7f7968a2b","span":0,"start":0,"text":" \t"}`,
		`{"href":"https://example.org","id":"n-c0fe033b9e03ab43dddf9db43634014a1cbb9f104382f7cd6c60310b79a4148b","math_node":"n-math","text":"√x"}`,
		`{"block":"n-block","href":"https://example.org","id":"n-369c90da5a2d3c4dc745bacb95a00b7807c0a6e9da390e6307960d81933d9fb7","span":2,"start":0,"text":""}`,
	}
	nativeWant := `[` + strings.Join(native, ",") + `]`
	declaredWant := `{"extra":[{"count":1,"empty":[]}],"href":"https://example.org","id":"declared"}`
	cases := []struct {
		name  string
		front map[string]any
		want  string
	}{
		{"absent links", nil, nativeWant},
		{"nil links", map[string]any{"links": nil}, nativeWant},
		{"empty links", map[string]any{"links": []any{}}, nativeWant},
		{"declared extras", map[string]any{"links": []any{declared}},
			`[` + declaredWant + `,` + strings.Join(native, ",") + `]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := newDoc()
			if tc.front != nil {
				doc["frontmatter"] = tc.front
			}
			records, err := ReadDescriptors("../../..", doc, false)
			if err != nil || records == nil {
				t.Fatalf("descriptors = %#v, %v", records, err)
			}
			assertRecordsJSON(t, records, tc.want)
		})
	}
}

func assertRecordsJSON(t *testing.T, records []map[string]any, want string) {
	t.Helper()
	items := make([]any, len(records))
	for i, record := range records {
		items[i] = record
	}
	assertRecordJSON(t, items, want)
}
