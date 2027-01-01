package papersource

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/glyphowner"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// resumePastFloats places the pages that hold only floats set inside a running paragraph (decision 130). The
// reading order keeps a float after its paragraph, so such a page's marker stands before its float, and the page
// the paragraph resumes on is marked inside the paragraph, ahead of it: the page list keeps number order, the
// document does not. The resuming entry names the paragraph (Inside) and keeps its block for a marker that
// cannot stand in the text.
func (s *Source) resumePastFloats(document *paperdoc.Document, owners *glyphowner.Owners, blocks []pageBlock, entries []PageEntry) {
	floats := floatPages(document, owners)
	for _, block := range blocks {
		for page, start := range block.starts {
			last := pageBefore(block.pages, page)
			if last == 0 || page > int64(len(entries)) || !allFloat(floats, last+1, page) || (start.Offset == 0 && start.Before == "") {
				continue
			}
			for skipped := last + 1; skipped < page; skipped++ {
				entries[skipped-1].Float = true
				s.diagnostics.Add("pagelist.float_page", fmt.Sprintf("page %d holds only floats inside a running paragraph", skipped), nil)
			}
			entry := &entries[page-1]
			entry.Inside, entry.TextOffset, entry.Word, entry.Before, entry.Split = block.node, start.Offset, start.Word, start.Before, start.Split
		}
	}
}

// pageBefore is the last of the block's pages before page, 0 when it has none.
func pageBefore(pages []int64, page int64) int64 {
	last := int64(0)
	for _, on := range pages {
		if on < page {
			last = max(last, on)
		}
	}
	return last
}

// allFloat is whether there is a page from first up to end, and every one of them holds only floats.
func allFloat(floats []int64, first, end int64) bool {
	for page := first; page < end; page++ {
		if !slices.Contains(floats, page) {
			return false
		}
	}
	return first < end
}

// floatPages are the pages whose owned glyphs all belong to floats.
func floatPages(document *paperdoc.Document, owners *glyphowner.Owners) []int64 {
	if document == nil || owners == nil {
		return nil
	}
	inside := floatNodes(document)
	found := []int64{}
	for _, page := range owners.Pages {
		owned, all := false, true
		for _, leaf := range page.Leaf {
			if leaf < 1 || leaf > len(owners.Leaves) {
				continue
			}
			owned, all = true, all && inside[owners.Leaves[leaf-1]]
		}
		if owned && all {
			found = append(found, int64(page.Number))
		}
	}
	return found
}

// floatNodes are the floats and everything under them.
func floatNodes(document *paperdoc.Document) map[string]bool {
	inside := map[string]bool{}
	stack := []string{}
	for id, node := range document.Nodes {
		if node != nil && strings.HasSuffix(node.Type, "_float") {
			stack = append(stack, id)
		}
	}
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if inside[id] {
			continue
		}
		inside[id] = true
		if node := document.Nodes[id]; node != nil {
			stack = append(stack, node.Children...)
		}
	}
	return inside
}
