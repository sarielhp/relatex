package typstheadings

import (
	"testing"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
)

// A name begins no list ("2. OPTIONS ..." did, books/0001), and one with a formula is the heading's own title.
func TestHeadName(t *testing.T) {
	title := func(cut bool) string { return map[bool]string{false: "Size of $n$-types", true: ""}[cut] }
	for _, test := range []struct {
		name *pagesetup.HeadName
		want string
	}{
		{nil, "none"},
		{&pagesetup.HeadName{Before: "2. ", Title: "Options", Upper: true, Plain: true}, `[2\. OPTIONS]`},
		{&pagesetup.HeadName{Before: "1.4. ", Title: "Size of -types", Upper: true}, "[1.4. #upper[Size of $n$-types]]"},
		{&pagesetup.HeadName{Before: "7.1 ", Title: "Size of -types"}, "[7.1 Size of $n$-types]"},
		{&pagesetup.HeadName{Before: "Chapter 7. ", Title: "Size of -types", Cut: true}, "none"},
	} {
		if got := headName(test.name, title); got != test.want {
			t.Errorf("headName(%+v) = %q, want %q", test.name, got, test.want)
		}
	}
}

// Of a title printed under a line of its own the name takes what stands under that line.
func TestHeadTitleUnderItsLabel(t *testing.T) {
	ctx := core.New(core.DocFacts{}, headingInlineRenderer{})
	split := headingTestSpan(" ", "n", "bx", "serif")
	split.LineBreak = true
	node := &paperdoc.Node{ID: "h", Type: "heading", Content: []*paperdoc.Span{
		headingTestSpan("Chapter 7", "n", "bx", "serif"), split, headingTestSpan("Homotopy", "n", "bx", "serif")}}
	if got := headTitle(ctx, core.Env{}, node, nil, true); got != "Homotopy" {
		t.Errorf("headTitle = %q, want the title alone", got)
	}
	node.Content = node.Content[:1]
	if got := headTitle(ctx, core.Env{}, node, nil, true); got != "" {
		t.Errorf("headTitle = %q, want none without a line of its own", got)
	}
}
