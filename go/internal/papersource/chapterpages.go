package papersource

import "github.com/sarielhp/relatex/internal/paperdoc"

// ChapterPagesFile is the reconcile stage's record of the PDF page each part and chapter of the
// document begins on (decision 087): the bundle cuts the layout into files at these pages.
const ChapterPagesFile = "chapter-pages.json"

// ChapterPagesVersion is the schema of ChapterPagesFile.
const ChapterPagesVersion = "chapter-pages-1"

// firstPages is the first page of each reading block that names its pages, by block id.
func firstPages(rv ReadingView) map[string]int64 {
	pages := map[string]int64{}
	for _, block := range rv.Blocks {
		if len(block.Pages) > 0 && block.ID != "" {
			pages[block.ID] = block.Pages[0]
		}
	}
	return pages
}

// ChapterPages is ChapterPagesFile's typed content: each heading of the main text whose
// counter is part or chapter, in reading order, with the page its reading block begins on. A
// heading whose block names no page is left out; a paper has none.
func (s *Source) ChapterPages(document *paperdoc.Document) ChapterPages {
	headings := []ChapterHeading{}
	if document == nil {
		return ChapterPages{SchemaVersion: ChapterPagesVersion, Headings: headings}
	}
	for _, id := range document.MainBlockOrder {
		node := document.Nodes[id]
		if node == nil || node.Type != "heading" || node.Semantics == nil || node.Semantics.Counter == nil {
			continue
		}
		counter := *node.Semantics.Counter
		if counter != "part" && counter != "chapter" {
			continue
		}
		if page, ok := s.blockPages[nodeInspectionKey(node)]; ok {
			headings = append(headings, ChapterHeading{Node: id, Counter: counter, Page: page})
		}
	}
	return ChapterPages{SchemaVersion: ChapterPagesVersion, Headings: headings}
}
