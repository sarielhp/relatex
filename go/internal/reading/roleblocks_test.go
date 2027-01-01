package reading

import (
	"testing"
)

func roleStream(facts ...map[string]any) []map[string]any {
	records := []map[string]any{{"kind": "header", "protocol": "0.6", "adapter": "external", "extensions": []any{"external-math-0.1", "roles-0.1"}}}
	for _, fact := range facts {
		fact["kind"], fact["type"], fact["role"] = "role", "fact", "frontmatter"
		records = append(records, fact)
	}
	return records
}

func span(owner, last int64) map[string]any {
	return map[string]any{"owner": owner, "first": int64(1), "last": last}
}

// roleFact is one profile role's fact (kernel), with its spans.
func roleFact(role string, spans ...any) map[string]any {
	return map[string]any{"kind": "role", "type": "fact", "role": role, "profile": "kernel", "spans": spans}
}

// Blocks b1 (owner 1, two items) and b2 (owner 2, two items) are the title page; b3 (owner 3) is the abstract and
// b4 (owner 4) the body.
func frontSlots() map[SlotKey]string {
	return map[SlotKey]string{
		{1, 1, 1}: "b1", {1, 2, 1}: "b1", {2, 1, 1}: "b2", {2, 2, 1}: "b2",
		{3, 1, 1}: "b3", {3, 1, 2}: "b3", {4, 1, 2}: "b4", {4, 2, 2}: "b4#title",
	}
}

// A profile role's blocks are those most of whose items its facts mark; the frontmatter region's facts and another
// role's are not that role.
func TestRoleBlocksAreTheBlocksOneRoleMarked(t *testing.T) {
	records := roleStream(map[string]any{"tap": "maketitle", "items": int64(5), "spans": []any{span(1, 2), span(3, 1)}})
	records = append(records, roleFact("abstract", span(3, 1)), roleFact("title", span(1, 2)))
	if got := roleBlocksFromRecords(records, frontSlots(), "abstract"); len(got) != 1 || !got["b3"] {
		t.Errorf("abstract blocks %v", got)
	}
	if got := roleBlocksFromRecords(records, frontSlots(), "title"); len(got) != 1 || !got["b1"] {
		t.Errorf("title blocks %v", got)
	}
	if got := roleBlocksFromRecords(records[:1], frontSlots(), "abstract"); len(got) != 0 {
		t.Errorf("no facts: %v", got)
	}
}

// b1 has both items marked, b2 one of two: not most of them, so b2 is not the role's block.
func TestRoleBlocksTakeAMostlyMarkedBlockOnly(t *testing.T) {
	records := append(roleStream(), roleFact("title", span(1, 2), span(2, 1)))
	if got := roleBlocksFromRecords(records, frontSlots(), "title"); len(got) != 1 || !got["b1"] {
		t.Errorf("title blocks %v", got)
	}
}

// A real stream holds records without a code or a role (a diagnostic of another kind, a record of another extension);
// reading the role facts never fails on them (every real paper of the first night run said "key not found: code").
func TestRoleBlocksReadAStreamWithRecordsLackingCodeAndRole(t *testing.T) {
	records := append(roleStream(), roleFact("title", span(1, 2)), map[string]any{"kind": "diagnostic", "seq": int64(9)},
		map[string]any{"kind": "role", "type": "fact", "tap": "x"}, map[string]any{"kind": "label", "name": "a"})
	if got := roleBlocksFromRecords(records, frontSlots(), "title"); len(got) != 1 || !got["b1"] {
		t.Errorf("title blocks %v", got)
	}
}

func TestRoleBlocksIgnoreStreamsWithoutTheExtension(t *testing.T) {
	records := []map[string]any{{"kind": "header", "protocol": "0.6", "adapter": "external"}, roleFact("title", span(1, 2))}
	if got := roleBlocksFromRecords(records, frontSlots(), "title"); got != nil {
		t.Errorf("a stream without roles-0.1 has no role blocks: %v", got)
	}
}

// A run-in title's block (b4#title) is its paragraph's block.
func TestRoleBlocksStripARunInTitleSuffix(t *testing.T) {
	records := append(roleStream(), roleFact("abstract", span(4, 2)))
	if got := roleBlocksFromRecords(records, frontSlots(), "abstract"); len(got) != 1 || !got["b4"] {
		t.Errorf("abstract blocks %v", got)
	}
}

// The title's blocks are those that print it alone; a block that is half title, half authors is none.
func TestTitleBlocksPrintTheTitleAlone(t *testing.T) {
	facts := func(records []map[string]any) []*DiagnosticRecord { return testInput(records).RoleFacts("title") }
	order := []string{"b1", "b2", "b3", "b4"}
	if got := TitleBlocks(facts(append(roleStream(), roleFact("title", span(1, 2), span(2, 1)))), frontSlots(), order); len(got) != 1 || got[0] != "b1" {
		t.Errorf("title blocks %v", got)
	}
	if got := TitleBlocks(facts(append(roleStream(), roleFact("title", span(2, 1)))), frontSlots(), order); got != nil {
		t.Errorf("a block with other text is the title: %v", got)
	}
	if got := TitleBlocks(facts(roleStream()), frontSlots(), order); got != nil {
		t.Errorf("no title role: %v", got)
	}
}

// More than a note mark beside the title is another text, and the half that remains is no title.
func TestATitleBesideOtherTextIsNone(t *testing.T) {
	if wholeRole(20, 25) || !wholeRole(20, 22) || wholeRole(1, 2) {
		t.Error("a few items without the mark: only two are a note mark")
	}
	records := append(roleStream(), roleFact("title", span(2, 1), span(1, 2)))
	if got := TitleBlocks(testInput(records).RoleFacts("title"), frontSlots(), []string{"b2", "b1"}); got != nil {
		t.Errorf("the second line of a title is the title: %v", got)
	}
}

func TestATitlePrintedTwiceIsNotOneTitle(t *testing.T) {
	for _, pair := range [][2]string{{"A Thesis of Two Pages", "A THESIS OF"}, {"On Trees", "On Trees"}, {"On Trees", "On Trees1"}} {
		if !RepeatsTitle(pair[0], pair[1]) {
			t.Errorf("%q does not begin %q again", pair[1], pair[0])
		}
	}
	if RepeatsTitle("On Trees", "and Graphs") || RepeatsTitle("On Trees", "") || RepeatsTitle("On Trees", "On Trees and Graphs") {
		t.Error("another line begins the title again")
	}
}
