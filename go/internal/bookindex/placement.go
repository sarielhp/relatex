package bookindex

import (
	"fmt"
	"unicode"
)

// segment is one text span of an entry's paragraphs: its block's node, its index in the
// block's content and its first rune in the entry's joined text.
type segment struct {
	block       string
	span, start int
	length      int
}

type placement struct {
	block string
	span  int64
	start int64
}

// breakRune stands for content that is no text (a formula): no page number spans it.
const breakRune = '￼'

func (p *projection) entry(entry Entry, path string, owners []int64, name string) IndexEntry {
	text, segments := p.joined(owners)
	result := IndexEntry{Level: int64(entry.Level), Term: entry.Term}
	if len(segments) > 0 {
		result.Block = segments[0].block
	}
	cursor := len(text)
	locators := make([]PlacedLocator, len(entry.Locators))
	for index := len(entry.Locators) - 1; index >= 0; index-- {
		locator := entry.Locators[index]
		if locator.Kind != "page" {
			locators[index] = PlacedLocator{Kind: locator.Kind, Target: locator.Target}
			// A number in the term another entry is named by ("see also Part 1") is no page.
			if start := lastStandalone(text[:cursor], []rune(locator.Target)); start >= 0 && locator.Target != "" {
				cursor = start
			}
			continue
		}
		row := PlacedLocator{Kind: "page", Text: locator.Text, Page: locator.Page, Anchors: p.anchorsOn(path, locator.Page, name)}
		if len(row.Anchors) == 0 {
			p.diagnostics = append(p.diagnostics, Diagnostic{"index.page_unmatched", fmt.Sprintf(
				"the index entry %q lists page %s, where no anchor of it was issued; the page number prints unlinked", entry.Term, locator.Page)})
		}
		start := lastStandalone(text[:cursor], []rune(locator.Text))
		where, found := place(segments, start, len([]rune(locator.Text)))
		if !found && locator.Page != locator.Text {
			if where, found = place(segments, start, len([]rune(locator.Page))); found {
				row.Text = locator.Page
			}
		}
		if !found {
			p.diagnostics = append(p.diagnostics, Diagnostic{"index.locator_unplaced", fmt.Sprintf(
				"page %s of the index entry %q is not in its printed text; it prints unlinked", locator.Text, entry.Term)})
			locators[index] = row
			continue
		}
		cursor = start
		row.Placed, row.Block, row.Span, row.Start = true, where.block, where.span, where.start
		locators[index] = row
	}
	result.Locators = locators
	return result
}

func (p *projection) joined(owners []int64) ([]rune, []segment) {
	text := []rune{}
	segments := []segment{}
	for _, owner := range owners {
		for _, block := range p.blocks[owner] {
			id := p.uid("block", block.ID)
			for index, span := range block.Content {
				if span.Type != "text" {
					text = append(text, breakRune)
					continue
				}
				runes := []rune(span.Text)
				segments = append(segments, segment{block: id, span: index, start: len(text), length: len(runes)})
				text = append(text, runes...)
			}
			text = append(text, breakRune)
		}
	}
	return text, segments
}

func lastStandalone(text, needle []rune) int {
	for start := len(text) - len(needle); start >= 0; start-- {
		if string(text[start:start+len(needle)]) != string(needle) {
			continue
		}
		before := start == 0 || !alphanumeric(text[start-1])
		after := start+len(needle) == len(text) || !alphanumeric(text[start+len(needle)])
		if before && after {
			return start
		}
	}
	return -1
}

func alphanumeric(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func place(segments []segment, start, length int) (placement, bool) {
	if start < 0 {
		return placement{}, false
	}
	for _, s := range segments {
		if start >= s.start && start+length <= s.start+s.length {
			return placement{block: s.block, span: int64(s.span), start: int64(start - s.start)}, true
		}
	}
	return placement{}, false
}

func (p *projection) anchorsOn(path, page, name string) []string {
	result := []string{}
	for _, a := range onPage(p.byPath[path], page, name) {
		result = append(result, a.id)
	}
	return result
}
