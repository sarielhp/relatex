package paperdoc

import (
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
)

func TestProgramLinesRoundTrip(t *testing.T) {
	line := map[string]any{"indent_sp": int64(5), "number_sp": int64(1), "number_length": int64(2),
		"bars": []any{map[string]any{"at_sp": int64(3)}, map[string]any{"at_sp": int64(4), "foot": true}}}
	node := map[string]any{"id": "a", "type": "paragraph", "children": []any{}, "content": []any{},
		"provenance":    map[string]any{"inspection_key": "b1", "source_hint": "x"},
		"program_lines": []any{line, map[string]any{"indent_sp": int64(0)}}}
	read := NodeFromMap(node)
	if len(read.ProgramLines) != 2 || len(read.ProgramLines[0].Bars) != 2 || read.ProgramLines[1].NumberSP != nil || len(read.Extra) != 0 {
		t.Fatalf("read %+v", read)
	}
	if !canonjson.Equal(read.Map(), node) {
		t.Fatalf("written %v", read.Map())
	}
}

func TestEdgeRulesOfALine(t *testing.T) {
	rule := func(width, height, depth int64) *Span {
		return &Span{Type: "rule", WidthSP: &width, HeightSP: &height, DepthSP: &depth}
	}
	bar, tick, side, across := rule(26214, 500000, 900000), rule(5*65536, 13107, 13107), rule(26214, 9000000, 0), rule(300*65536, 52428, 0)
	words := &Span{Type: "text", Text: new("do")}
	if before, behind := EdgeRules([]*Span{bar, words, tick, across}); len(before) != 1 || len(behind) != 1 || behind[0] != tick {
		t.Fatalf("before %v, behind %v", before, behind)
	}
	if before, behind := EdgeRules([]*Span{bar}); len(before) != 0 || len(behind) != 1 {
		t.Fatalf("a bar alone: before %v, behind %v", before, behind)
	}
	if BlockBar(side) || BlockTick(across) || !AcrossRule(across) {
		t.Fatal("the rules of a frame are no block's")
	}
	if frame := ProgramFrame([]*Span{across, side, words, side, across}); len(frame) != 4 {
		t.Fatalf("frame %v", frame)
	}
	if frame := ProgramFrame([]*Span{across, words, across}); frame != nil {
		t.Fatalf("rules above and below are no frame: %v", frame)
	}
}
