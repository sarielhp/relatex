package papersource

import (
	"errors"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/frontmatter"
	"github.com/sarielhp/relatex/internal/schema"
)

func lostPartDiagnostics() *diagnostics.Diagnostics {
	codes := map[string]any{}
	for _, code := range []string{"frontmatter.decoration_unowned", "frontmatter.email_unbound"} {
		codes[code] = map[string]any{"level": "warning"}
	}
	return diagnostics.New(map[string]any{"codes": codes}, nil, false)
}

// A head of a page that cannot be bound is lost alone: the title and the authors of the paper stay typed, and the loss is declared.
func TestAPageHeadThatCannotBeReadLeavesTheTitleTyped(t *testing.T) {
	source := &Source{diagnostics: lostPartDiagnostics()}
	records := noticeRecords()
	records[1]["text"], records[1]["char"] = "X", "X"
	front, _, err := source.frontRecordOf(records, "sha", "A Title", []frontmatter.FrontAuthor{{Name: "Ada Lovelace"}})
	if err != nil {
		t.Fatal(err)
	}
	if front.Title != "A Title" || len(front.Authors) != 1 || len(front.Decorations) != 0 {
		t.Fatalf("front matter without the head: %+v", front.Frontmatter)
	}
	if lines := strings.Join(source.diagnostics.Lines("warning"), "\n"); !strings.Contains(lines, "the heads and feet of the pages are not kept") {
		t.Errorf("the loss is not declared:\n%s", lines)
	}
}

// A broken record of the collector is not the loss of a part.
func TestABrokenRecordIsNoLostPart(t *testing.T) {
	source := &Source{diagnostics: lostPartDiagnostics()}
	broken := schema.ContractError{Err: errors.New("no kind")}
	if err := source.lostAlone(broken, "frontmatter.decoration_unowned", "x"); err == nil {
		t.Error("a broken record was declared as the loss of a part")
	}
	if err := source.lostAlone(errors.New("one address"), "frontmatter.email_unbound", "x"); err != nil {
		t.Error(err)
	}
}
