package printtree

import (
	"io"
	"strings"
	"testing"
)

// A section holding a longtable (one head row, repeated on two pages) and a footnote in a body cell.
const stream = `{"seq":1,"kind":"header"}
{"seq":2,"kind":"entity","id":1,"type":"section","class":"scope","parent":0,"scope_parent":0,"info":{"counter":"section"}}
{"seq":3,"kind":"entity","id":2,"type":"table","class":"box","parent":0,"scope_parent":3}
{"seq":4,"kind":"entity","id":4,"type":"row","class":"box","parent":2,"scope_parent":3,"info":{"row":1}}
{"seq":5,"kind":"entity","id":5,"type":"cell","class":"box","parent":4,"scope_parent":3,"info":{"row":1,"column":1}}
{"seq":6,"kind":"entity","id":3,"type":"longtable_head","class":"scope","parent":0,"scope_parent":1}
{"seq":7,"kind":"entity","id":7,"type":"row","class":"box","parent":2,"scope_parent":6}
{"seq":8,"kind":"entity","id":8,"type":"cell","class":"box","parent":7,"scope_parent":6}
{"seq":9,"kind":"entity","id":9,"type":"note","class":"box","parent":8,"scope_parent":6}
{"seq":10,"kind":"entity","id":6,"type":"longtable_body","class":"scope","parent":0,"scope_parent":1}
{"seq":11,"kind":"end"}
`

const glyphMap = `{"page":1,"unstamped":1,"glyphs":{"text":["S","H","x","f","1"],"box_entity":[0,5,8,9,0],"scope_entity":[1,3,6,6,0],"copy":[0,0,0,0,0]}}
{"page":2,"glyphs":{"text":["H","y"],"box_entity":[5,8],"scope_entity":[3,6],"copy":[1,0]}}
`

func build(t *testing.T) *Tree {
	t.Helper()
	entities, err := ReadEntities(strings.NewReader(stream))
	if err != nil {
		t.Fatal(err)
	}
	leaves, unstamped, err := ReadGlyphMap(strings.NewReader(glyphMap))
	if err != nil {
		t.Fatal(err)
	}
	return Build(entities, leaves, unstamped)
}

func TestLookups(t *testing.T) {
	tree := build(t)
	if len(tree.Entities) != 9 || len(tree.Leaves) != 7 || tree.Unstamped != 1 {
		t.Fatalf("entities %d leaves %d unstamped %d", len(tree.Entities), len(tree.Leaves), tree.Unstamped)
	}
	if got := tree.BoxOf(3).Type; got != "note" {
		t.Errorf("box of the footnote glyph: %s", got)
	}
	var chain []string
	for _, e := range tree.Chain(9) {
		chain = append(chain, e.Type)
	}
	if strings.Join(chain, ">") != "note>cell>row>table" {
		t.Errorf("chain %v", chain)
	}
	if got := len(tree.LeavesOf(2)); got != 5 {
		t.Errorf("table leaves %d", got)
	}
	if got := len(tree.LeavesOf(1)); got != 6 {
		t.Errorf("section leaves %d", got)
	}
	if got := tree.ScopeOf(5); got == nil || got.Type != "longtable_head" || tree.Leaves[5].Copy != 1 {
		t.Errorf("repeated head glyph: %v copy %d", got, tree.Leaves[5].Copy)
	}
	noBox, noScope, neither := tree.Coverage()
	if noBox != 2 || noScope != 1 || neither != 1 {
		t.Errorf("coverage %d %d %d", noBox, noScope, neither)
	}
}

func TestDump(t *testing.T) {
	var out strings.Builder
	build(t).Dump(&out)
	for _, want := range []string{`#1 section {counter=section} n=1 "S"`, `#9 note [scope #6] n=1 "f"`,
		`#5 cell [scope #3] {column=1 row=1} n=2 copies>0=1 pages=2 "H"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("dump lacks %q:\n%s", want, out.String())
		}
	}
}

// failingWriter is a report destination that stopped reading (a closed pipe).
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// TestDumpIgnoresWriterErrors: the outline is best-effort, so a failing writer ends it quietly.
func TestDumpIgnoresWriterErrors(t *testing.T) {
	build(t).Dump(failingWriter{})
}
