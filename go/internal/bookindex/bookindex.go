// Package bookindex is the linked index (decision 084): each \index entry an anchor in the
// paragraph that issued it, and each page number of the typeset index a link to the anchors of
// its term on that page. The collector reports where the entries' write nodes shipped
// (index_anchor), the .ind file theindex read (index_source), its entry commands (index_item)
// and the paragraphs typesetting each entry (index_item_owner); the printed index stays the
// paragraphs the reading made of it, its page numbers become links.
package bookindex

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Version names the document's index graph.
const Version = "index-1"

// Diagnostic is a loss the export reports: its code and message.
type Diagnostic struct{ Code, Message string }

// SpanInput is one inline span of a reading block or document node.
type SpanInput struct {
	Type string
	Text string
}

// BlockInput is one reading block owned by a flow owner.
type BlockInput struct {
	ID       any
	HasOwner bool
	Owner    int64
	Content  []SpanInput
}

// StreamRow is one index-related collector diagnostic row.
type StreamRow struct {
	Code    string
	Anchor  int64
	Key     string
	Printed string
	Name    string
	Owner   int64
	File    string
	Part    int64
	Missing bool
	Text    string
	Level   int64
	Item    int64
}

// AnchorRecord is one placed index anchor in document.json's index.anchors.
type AnchorRecord struct {
	ID    string
	Block string
	Span  int64
	Page  string
	Key   string
}

// PlacedLocator is one locator entry in document.json's index.indexes[*].entries[*].locators.
type PlacedLocator struct {
	Kind    string
	Target  string
	Text    string
	Page    string
	Anchors []string
	Placed  bool
	Block   string
	Span    int64
	Start   int64
}

// IndexEntry is one entry in a typeset index.
type IndexEntry struct {
	Level    int64
	Term     string
	Block    string
	Locators []PlacedLocator
}

// IndexRecord is one typeset index in document.json's index.indexes.
type IndexRecord struct {
	Source  string
	Status  string
	Entries []IndexEntry
}

// Graph is the typed document.json index graph.
type Graph struct {
	SchemaVersion string
	Anchors       []AnchorRecord
	Indexes       []IndexRecord
}

var controlSpace = regexp.MustCompile(`(\\[A-Za-z@]+) +`)

// Comparable is a term or key level as compared: white space collapsed and no space after a
// control word (\write prints "\Term {ANN}" for \Term{ANN}).
func Comparable(text string) string {
	return controlSpace.ReplaceAllString(Normalize(text), "$1")
}

type anchor struct {
	id, block, page string
	span            int64
	path, key       string
	encap           string
	name            string
}

type source struct {
	file    string
	text    strings.Builder
	levels  []int64
	owners  map[int64][]int64
	offset  int64 // item numbers before this index
	missing bool
}

type projection struct {
	uid         func(scope string, key any) string
	blocks      map[int64][]BlockInput // reading blocks by flow owner, in order
	anchors     []anchor
	byPath      map[string][]anchor
	issued      issued
	diagnostics []Diagnostic
}

// ProjectTyped builds the typed index graph from typed reading blocks and stream rows.
func ProjectTyped(blocks []BlockInput, rows []StreamRow, uid func(scope string, key any) string) (*Graph, []Diagnostic) {
	p := &projection{uid: uid, blocks: map[int64][]BlockInput{}, byPath: map[string][]anchor{}}
	for _, block := range blocks {
		if block.HasOwner {
			p.blocks[block.Owner] = append(p.blocks[block.Owner], block)
		}
	}
	sources := p.readRows(rows)
	if len(p.anchors) == 0 && len(sources) == 0 {
		return nil, nil
	}
	indexes := make([]IndexRecord, 0, len(sources))
	for _, item := range sources {
		indexes = append(indexes, p.index(item))
	}
	anchors := make([]AnchorRecord, 0, len(p.anchors))
	for _, a := range p.anchors {
		if a.block != "" {
			anchors = append(anchors, AnchorRecord{ID: a.id, Block: a.block, Span: a.span, Page: a.page, Key: a.key})
		}
	}
	return &Graph{SchemaVersion: Version, Anchors: anchors, Indexes: indexes}, p.diagnostics
}

func (p *projection) readRows(rows []StreamRow) []*source {
	sources := []*source{}
	var current *source
	items := int64(0)
	for _, row := range rows {
		switch row.Code {
		case "index_anchor":
			p.addAnchor(row)
		case "index_source":
			if current == nil || row.Part <= 1 {
				current = &source{file: row.File, owners: map[int64][]int64{}, offset: items, missing: row.Missing}
				sources = append(sources, current)
			}
			current.text.WriteString(row.Text)
		case "index_item":
			items++
			if current != nil {
				current.levels = append(current.levels, row.Level)
			}
		case "index_item_owner":
			p.addOwner(sources, row)
		}
	}
	return sources
}

func (p *projection) addAnchor(row StreamRow) {
	path, encap := KeyPath(row.Key)
	compared := make([]string, len(path))
	for index, level := range path {
		compared[index] = Comparable(level)
	}
	a := anchor{
		id: fmt.Sprintf("idx-%d", row.Anchor), page: row.Printed,
		path: strings.Join(compared, "\x00"), key: row.Key, encap: encap, name: row.Name,
	}
	if block, span, ok := p.textSpan(row.Owner); ok {
		a.block, a.span = block, span
	} else {
		p.diagnostics = append(p.diagnostics, Diagnostic{"index.anchor_unplaced",
			fmt.Sprintf("the index entry %q issued on page %s has no paragraph in the reading; its page links lead nowhere", row.Key, a.page)})
	}
	p.anchors = append(p.anchors, a)
	p.issued.add(a)
	if a.block != "" {
		p.byPath[a.path] = append(p.byPath[a.path], a)
	}
}

func (p *projection) textSpan(owner int64) (string, int64, bool) {
	for _, block := range p.blocks[owner] {
		for index, span := range block.Content {
			if span.Type == "text" {
				return p.uid("block", block.ID), int64(index), true
			}
		}
	}
	return "", 0, false
}

func (p *projection) addOwner(sources []*source, row StreamRow) {
	for _, source := range slices.Backward(sources) {
		if row.Item > source.offset {
			local := row.Item - source.offset
			if !slices.Contains(source.owners[local], row.Owner) {
				source.owners[local] = append(source.owners[local], row.Owner)
			}
			return
		}
	}
}

func (p *projection) index(item *source) IndexRecord {
	name := strings.TrimSuffix(filepath.Base(item.file), filepath.Ext(item.file))
	result := IndexRecord{Source: filepath.Base(item.file), Status: "unaligned", Entries: []IndexEntry{}}
	entries, ok := ParseInd(item.text.String())
	if item.missing || !ok || len(entries) != len(item.levels) {
		p.diagnostics = append(p.diagnostics, Diagnostic{"index.unstructured", fmt.Sprintf(
			"the typeset index (%s) does not read as its %d entries (%d observed); it prints as plain paragraphs without links",
			filepath.Base(item.file), len(entries), len(item.levels))})
		return result
	}
	for index, entry := range entries {
		if int64(entry.Level) != item.levels[index] {
			p.diagnostics = append(p.diagnostics, Diagnostic{"index.unstructured", fmt.Sprintf(
				"entry %d of the typeset index (%s) is set at level %d, the .ind says %d; the index prints without links",
				index+1, filepath.Base(item.file), item.levels[index], entry.Level)})
			return result
		}
	}
	result.Status = "aligned"
	path := []string{}
	for index, entry := range entries {
		path = path[:min(len(path), entry.Level-1)]
		entry = p.issued.named(entry, strings.Join(append(slices.Clone(path), ""), "\x00"), name)
		path = append(path, Comparable(entry.Term))
		result.Entries = append(result.Entries, p.entry(entry, strings.Join(path, "\x00"), item.owners[int64(index+1)], name))
	}
	return result
}
