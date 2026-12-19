package papersource

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pdfpaint"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
)

func TestWhiteFormulaNeedsIndependentPaint(t *testing.T) {
	root := t.TempDir()
	nameMap := "pass.glyphs.jsonl"
	path := filepath.Join(root, nameMap)
	data := `{"page":1,"glyphs":{"text":["A"],"dx":[65782],"dy":[131564],"formula":[6],"flags":[0]}}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := map[string]string{nameMap: command.FileDigest(path)}
	for _, name := range []string{"white", "black", "no paint", "duplicate paint", "wrong page", "no proof", "no ink", "overlay", "different glyph", "shift",
		"canvas", "backdrop", "other block", "two glyphs", "shared slot", "graphic", "copy", "two shipments",
		"display", "two nodes", "trial", "wrong fragment", "other page", "no map", "link", "heading", "mixed", "edge"} {
		t.Run(name, func(t *testing.T) {
			span := &paperdoc.Span{Type: "math", Node: new("m")}
			block := &paperdoc.Node{Type: "paragraph", Provenance: paperdoc.Provenance{InspectionKey: "b2"},
				Content: []*paperdoc.Span{{Type: "text", Text: new("L"), Color: new("#ffffff")}, span,
					{Type: "text", Text: new("TeX"), Color: new("#ffffff")}}}
			paint := map[string]any{"status": "native_text_paint_verified", "inks": []any{"#ffffff"}}
			doc := &paperdoc.Document{Extra: map[string]any{"text_paint": paint}, Nodes: map[string]*paperdoc.Node{
				"b": block, "m": {Type: "math", Extra: map[string]any{"provenance": map[string]any{"formula": int64(6)}}},
			}}
			key := reading.SlotKey{Owner: 51, Slot: 14, Page: 1}
			source := &Source{directory: root, streamPath: "pass", manifest: manifest, flowBlocks: map[reading.SlotKey]string{key: "b2"}}
			glyph := printtree.Leaf{Formula: 6, Owner: key.Owner, Slot: key.Slot, Page: 1, Text: "A"}
			leaves := []printtree.Leaf{glyph}
			prefix := map[int64][]pdfpaint.WhiteGlyph{1: {{Text: "A", X: 1, Y: 2}}}
			records := []map[string]any{
				{"kind": "math_candidate", "formula": int64(6), "display": false},
				{"kind": "math_fragment", "formula": int64(6), "fragment": int64(8), "nodes": int64(1), "trial": false},
				{"kind": "math_occurrence", "formula": int64(6), "fragment": int64(8), "first": int64(1), "last": int64(1), "page": key.Page},
				{"kind": "flow_occurrence", "owner": key.Owner, "first": int64(1), "last": int64(41), "page": key.Page},
				{"kind": "slot_fact", "type": "text_paint", "owner": key.Owner, "slot": key.Slot, "page": key.Page, "color": "#ffffff"},
			}
			switch name {
			case "black":
				records[4]["color"] = "#000000"
			case "no paint":
				records = records[:4]
			case "duplicate paint":
				records = append(records, records[4])
			case "wrong page":
				records[4]["page"] = int64(2)
			case "no proof":
				doc.Extra = nil
			case "overlay":
				prefix = nil
			case "different glyph":
				prefix[1][0].Text = "B"
			case "shift":
				prefix[1][0].Y = 2.1
			case "no ink":
				delete(paint, "inks")
			case "canvas":
				paint["canvas"] = "#000000"
			case "backdrop":
				paint["backdrops"] = []any{"gray"}
			case "other block":
				source.flowBlocks[key] = "b3"
			case "two glyphs":
				leaves = append(leaves, glyph)
			case "shared slot":
				glyph.Formula = 7
				leaves = append(leaves, glyph)
			case "graphic":
				leaves[0].Picture = 1
			case "copy":
				leaves[0].Copy = 1
			case "two shipments":
				records = append(records, records[3])
			case "display":
				records[0]["display"] = true
			case "two nodes":
				records[1]["nodes"] = int64(2)
			case "trial":
				records[1]["trial"] = true
			case "wrong fragment":
				records[2]["fragment"] = int64(9)
			case "other page":
				records[2]["page"] = int64(2)
			case "no map":
				leaves = nil
			case "link":
				span.ExternalLink = new("e")
			case "heading":
				block.Type = "heading"
			case "mixed":
				block.Content[0].Color = nil
			case "edge":
				block.Content = block.Content[1:]
			}
			source.bindWhiteFormulas(records, doc, func() ([]printtree.Leaf, error) { return leaves, nil }, prefix)
			if name == "white" {
				if span.Color == nil || *span.Color != "#ffffff" {
					t.Fatal("missing ink on the shipped logo")
				}
			} else if span.Color != nil {
				t.Fatal("unverified formula was hidden")
			}
		})
	}
}
