package tables

import (
	"sort"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/tablemodel"
)

// cellBlocks are the blocks TeX set in a cell, read from its content spans: a paragraph is a run of spans that starts
// where the collector observed a paragraph start (a minipage's second paragraph, the table cell's paragraph after a
// nested table), a nested table is its grid span, and a list is the cell's `lists` record. Each block names the span
// range [start, end) of the cell's content it covers, in order and disjoint; a list names its kind and its items, each
// an item block with the paragraphs and lists inside it. Nil unless the cell holds two blocks or more, or a list: a
// cell of one paragraph (or one nested table) keeps its inline spans alone.
func (e *rich) cellBlocks(content []*Span, lists []*CellList) []*CellBlock {
	scope := listScope(lists)
	blocks := e.segment(content, 0, len(content), scope, 0)
	if len(blocks) < 2 && !hasList(blocks) {
		return nil
	}
	return blocks
}

// listScope groups a cell's lists by the list item they are nested in (0: the cell itself), each group by its first span.
func listScope(lists []*CellList) map[int64][]*CellList {
	scope := map[int64][]*CellList{}
	for _, list := range lists {
		item := int64(0)
		if list.HasItem {
			item = list.Item
		}
		scope[item] = append(scope[item], list)
	}
	for _, group := range scope {
		sort.SliceStable(group, func(a, b int) bool { return listStart(group[a]) < listStart(group[b]) })
	}
	return scope
}

func listStart(list *CellList) int64 { return list.Items[0].Start }

func listEnd(list *CellList) int64 { return list.Items[len(list.Items)-1].End }

func hasList(blocks []*CellBlock) bool {
	for _, block := range blocks {
		if block.Type == tablemodel.BlockList {
			return true
		}
	}
	return false
}

// segment is the blocks of the spans [low, high): the lists of the scope, the nested tables, and the paragraphs between.
// A list nested in a list item is found by the item's entity (see listScope).
func (e *rich) segment(spans []*Span, low, high int, scope map[int64][]*CellList, item int64) []*CellBlock {
	lists, result := scope[item], []*CellBlock{}
	run := -1
	flush := func(end int) {
		if run >= 0 && !blankRun(spans[run:end]) {
			block := &CellBlock{Type: tablemodel.BlockParagraph, Start: int64(run), End: int64(end)}
			if orig := e.origin(spans[run]); orig.HasCaptionStart {
				block.Caption, block.HasCaption = orig.CaptionStart, true
			}
			result = append(result, block)
		}
		run = -1
	}
	next := 0
	for index := low; index < high; {
		switch {
		case next < len(lists) && int(listStart(lists[next])) <= index:
			flush(index)
			end := min(max(int(listEnd(lists[next])), index+1), high)
			result = append(result, e.listBlock(spans, scope, lists[next], index, end))
			index, next = end, next+1
		case spans[index].Type == "table_grid":
			flush(index)
			result = append(result, &CellBlock{Type: tablemodel.BlockTable, Start: int64(index), End: int64(index + 1)})
			index++
		default:
			if run >= 0 && e.origin(spans[index]).ParagraphStart {
				flush(index)
			}
			if run < 0 {
				run = index
			}
			index++
		}
	}
	flush(high)
	return result
}

// listBlock is a list of the cell: its kind and its items, each with the blocks inside it (the lists nested in the item).
func (e *rich) listBlock(spans []*Span, scope map[int64][]*CellList, list *CellList, start, end int) *CellBlock {
	items := make([]*CellBlock, 0, len(list.Items))
	for _, item := range list.Items {
		first, last := int(item.Start), int(item.End)
		items = append(items, &CellBlock{
			Type:     tablemodel.BlockItem,
			Start:    item.Start,
			End:      item.End,
			Children: e.segment(spans, first, last, scope, item.Entity),
		})
	}
	return &CellBlock{Type: tablemodel.BlockList, List: list.Type, Start: int64(start), End: int64(end), Children: items}
}

// blankRun is spans that hold no text, formula, image or rule: the space between two blocks.
func blankRun(spans []*Span) bool {
	for _, value := range spans {
		if !decorative(value) && (value.Type != "text" || strings.TrimFunc(value.Text, unicode.IsSpace) != "") {
			return false
		}
	}
	return true
}
