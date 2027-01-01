package paperdoc

import (
	"github.com/sarielhp/relatex/internal/frontpage"
)

// The pictures of the page decorations (decision 016, amendment 3) are assets of the document as the body's images are:
// the inventory holds exactly the assets of both.

// decorationImageSpans are those pictures as image spans, their asset and placement alone.
func decorationImageSpans(doc *Document) []*Span {
	rows := doc.PageDecorations
	if raw, present := doc.Extra["page_decorations"]; present {
		rows = frontpage.PreviewDecorationRecords(raw)
	}
	if record, typed := doc.FrontmatterRecord(); typed {
		rows = frontpage.PreviewDecorationRecords(record["decorations"])
	}
	spans := []*Span{}
	for _, row := range rows {
		for _, image := range row.Images {
			spans = append(spans, &Span{Type: "image", Asset: &image.Asset, Placement: image.Placement})
		}
	}
	return spans
}
