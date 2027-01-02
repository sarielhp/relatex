package papersource

import (
	"github.com/sarielhp/relatex/internal/assets"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

// labelAnchors is the destination in the PDF of each label TeX recorded one for.
func labelAnchors(labels []*reading.LabelRecord) map[string]string {
	anchors := map[string]string{}
	for _, label := range labels {
		if name, ok := label.Name.(string); ok && name != "" && label.Anchor != "" {
			anchors[name] = label.Anchor
		}
	}
	return anchors
}

// printedLinks is what the links inside the pictures are read from. A destination that labels of two blocks share names neither.
func (s *Source) printedLinks(document *paperdoc.Document, anchors map[string]string) assets.PrintedLinks {
	places, shared := map[string]string{}, map[string]bool{}
	for name, anchor := range anchors {
		label := document.Labels[name]
		if label == nil || label.Target == "" {
			continue
		}
		shared[anchor] = shared[anchor] || places[anchor] != "" && places[anchor] != label.Target
		places[anchor] = label.Target
	}
	for anchor, several := range shared {
		if several {
			delete(places, anchor)
		}
	}
	return assets.PrintedLinks{PDF: s.ordinaryPDF(), Labels: places}
}
