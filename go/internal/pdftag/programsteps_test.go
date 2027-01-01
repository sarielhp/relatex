package pdftag

import (
	"testing"
)

func lineOf(id, words string, indent int64) node {
	n := text(id, words)
	n.Content[0].Style.SizeSP = 100
	n.ProgramLines = []programLine{{IndentSP: indent}}
	return n
}

func stepsOf(nodes ...node) string {
	doc := &document{Root: "d", Nodes: map[string]node{}}
	root := node{ID: "d", Type: "document"}
	for _, n := range nodes {
		doc.Nodes[n.ID] = n
		root.Children = append(root.Children, n.ID)
	}
	doc.Nodes["d"] = root
	b := newBuilder(doc)
	tree := b.build("d")[0]
	b.markPrograms(tree)
	return outline(tree)
}

func TestStepsAreListsAsDeepAsTheirLevels(t *testing.T) {
	got := stepsOf(text("t", "Text"), lineOf("i", "Input: a graph", 0), lineOf("a", "for each node do", 0), lineOf("b", "mark it", 100),
		lineOf("c", "return", 0), text("u", "More"))
	if want := "Document(t i L(LI(LBody(a L(LI(LBody(b))))) LI(LBody(c))) u)"; got != want {
		t.Errorf("tree %s, want %s", got, want)
	}
}

func TestPrintedEndsOfBlocksNeedNoLists(t *testing.T) {
	got := stepsOf(lineOf("a", "for each node do", 0), lineOf("b", "mark it", 100), lineOf("c", "end for", 0))
	if want := "Document(a b c)"; got != want {
		t.Errorf("tree %s, want %s", got, want)
	}
}

// A remark at the right of a line has no level: it stays with its step.
func TestARemarkStaysWithItsStep(t *testing.T) {
	got := stepsOf(lineOf("a", "while true do", 0), lineOf("b", "wait", 100), lineOf("r", "a remark", 2000), lineOf("c", "go", 100))
	if want := "Document(L(LI(LBody(a L(LI(LBody(b r)) LI(LBody(c)))))))"; got != want {
		t.Errorf("tree %s, want %s", got, want)
	}
}

// Two algorithms side by side in one float, each with its caption: the second begins at the first level again.
func TestACaptionBeginsAnAlgorithm(t *testing.T) {
	caption := text("k", "Algorithm 2")
	caption.Type = "float_caption"
	got := stepsOf(lineOf("a", "while true do", 0), lineOf("b", "wait", 100), caption, lineOf("c", "while true do", 100), lineOf("e", "go", 200))
	if want := "Document(L(LI(LBody(a L(LI(LBody(b)))))) k L(LI(LBody(c L(LI(LBody(e)))))))"; got != want {
		t.Errorf("tree %s, want %s", got, want)
	}
}

func TestAParagraphOfSeveralLinesIsCutAtItsBreaks(t *testing.T) {
	n := lineOf("p", "while true do", 0)
	n.Content = append(n.Content, contentItem{Type: "text", Text: " ", LineBreak: true}, contentItem{Type: "text", Text: "wait"})
	n.ProgramLines = append(n.ProgramLines, programLine{IndentSP: 100})
	if got, want := stepsOf(n), "Document(L(LI(LBody(p#r0 L(LI(LBody(p#r1)))))))"; got != want {
		t.Errorf("tree %s, want %s", got, want)
	}
}
