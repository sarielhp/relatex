package paperdoc

import (
	"reflect"
	"testing"
	"unsafe"

	"github.com/sarielhp/relatex/internal/sourcealt"
)

func initNodesMapForTest(b *builder) {
	v := reflect.ValueOf(b).Elem().FieldByName("nodes")
	if v.IsNil() {
		reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem().Set(reflect.MakeMap(v.Type()))
	}
}

func TestPanelRefsAndAttachPanels(t *testing.T) {
	f := &floats{
		b: &builder{
			hasInputSHA: true,
			inputSHA:    "s",
			alternatives: sourcealt.ReadRecords([]sourcealt.StreamRow{
				{Code: "graphic_alternative", HasUse: true, Use: 1, Alt: sourcealt.AltRecord{HasFigure: true, Figure: 1, Sub: 1}},
				{Code: "graphic_alternative", HasUse: true, Use: 2, Alt: sourcealt.AltRecord{HasFigure: true, Figure: 1, Sub: 2}},
				{Code: "graphic_alternative", HasUse: true, Use: 3, Alt: sourcealt.AltRecord{HasFigure: true, Figure: 1}},
			}),
		},
		byEntity: map[int64][]*blockIn{
			1: {
				&blockIn{id: "p1", content: []*spanIn{{kind: "image", id: "a", graphicUse: int64(1)}}},
				&blockIn{id: "p2", content: []*spanIn{
					{kind: "image", id: "b", graphicUse: int64(2)},
					{kind: "image", id: "c", graphicUse: int64(2)},
					{kind: "image", id: "d", graphicUse: int64(3)},
				}},
			},
			5: captionBlock("(a) Left"),
			6: captionBlock("(b) Right"),
		},
	}
	f.byEntity[5][0].id = "c5"
	f.byEntity[6][0].id = "c6"
	captions := []CaptionIn{{Entity: 5, Sub: 1}, {Entity: 6, Sub: 2}, {Entity: 7, Sub: 0}}
	entities := []int64{1, 5, 6}
	want := []PanelRef{
		{Sub: 1, Caption: f.b.uid("block", "c5"), Images: []string{f.b.uid("image", "a")}},
		{Sub: 2, Caption: f.b.uid("block", "c6"), Images: []string{f.b.uid("image", "b"), f.b.uid("image", "c")}},
	}
	if got := f.panelRefs(entities, captions); !reflect.DeepEqual(got, want) {
		t.Fatalf("panelRefs = %#v, want %#v", got, want)
	}

	initNodesMapForTest(f.b)
	f.addNode("panel-frame", "figure_float", nil, "")
	f.attachPanels("panel-frame", FloatFrameIn{Entity: 9}, entities, captions)
	node := f.b.nodes["panel-frame"]
	if node.Semantics == nil {
		t.Fatal("attachPanels left Semantics nil")
	}
	if node.Semantics.Kind == nil || *node.Semantics.Kind != "float" {
		t.Fatalf("Semantics.Kind = %v, want float", node.Semantics.Kind)
	}
	if node.Semantics.Entity == nil || *node.Semantics.Entity != 9 {
		t.Fatalf("Semantics.Entity = %v, want 9", node.Semantics.Entity)
	}
	if !reflect.DeepEqual(node.Semantics.Panels, want) {
		t.Fatalf("Semantics.Panels = %#v, want %#v", node.Semantics.Panels, want)
	}

	f.addNode("empty-frame", "figure_float", nil, "")
	f.attachPanels("empty-frame", FloatFrameIn{Entity: 10}, entities, []CaptionIn{{Entity: 5, Sub: 0}, {Entity: 6, Sub: 0}})
	if f.b.nodes["empty-frame"].Semantics != nil {
		t.Fatal("attachPanels set Semantics for a float with no panels")
	}
}
