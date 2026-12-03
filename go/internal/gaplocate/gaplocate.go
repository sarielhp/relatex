// Package gaplocate finds where in the author's source a structural accessibility item of an export
// lies (decision 184): a table or a caption is a node of the document, and only the words of the
// conversion's source map carry lines. A caption's first words are looked up in the map; a table is
// placed by the float that holds it (its caption) and its position among that float's tables.
package gaplocate

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Word is one source-map word: its printed text and its first source file and 1-based line.
type Word struct {
	Text string
	File string
	Line int
}

// Document is the typed view of a paper document that Locator reads: its node tree and label targets.
type Document struct {
	Nodes  map[string]*Node
	Labels map[string]string // label name -> target node id
}

// Node is one document node: its type, child node ids and inline spans.
type Node struct {
	Type     string
	Children []string
	Content  []Span
}

// Span is one inline item: a text or reference run, an image with its source place, or a table grid.
type Span struct {
	Type       string
	ID         string
	Text       string
	SourceFile string
	SourceLine int
	Cells      [][]Span
	// Grid holds the caller's grid value (such as *paperdoc.Grid or a boundary map) for GridValue.
	Grid any
}

// Place is where an item lies: the source file and line of its float's caption (File "" when the words
// are not in the source map), what the float is and which table of it the item is.
type Place struct {
	File string
	Line int
	// Float is the type of the float holding the item (figure_float, table_float), "" without one.
	Float string
	// Caption is the float caption's text; Number the number it prints ("3.2"); Label a \label whose
	// target lies in the float.
	Caption, Number, Label string
	// Index is the table's position among the float's tables in reading order (1-based, outer tables
	// before the ones in their cells) and Of how many the float holds; 0 for a caption.
	Index, Of int
	// ImageFile and ImageLine are the first \includegraphics inside the table, when the conversion
	// recorded where the source includes it ("" and 0 otherwise).
	ImageFile string
	ImageLine int
}

// Locator is a document and its source map read for lookups; the map's word index is built on the
// first lookup that needs it.
type Locator struct {
	document *Document
	words    []Word
	nodes    map[string]*Node
	parents  map[string]string
	owners   map[string]string // table id -> the node whose content holds it
	first    map[string][]int
}

// NewTyped reads the typed document's node tree; words may be nil.
func NewTyped(document *Document, words []Word) *Locator {
	nodes := map[string]*Node{}
	if document != nil && document.Nodes != nil {
		nodes = document.Nodes
	}
	l := &Locator{document: document, words: words, nodes: nodes,
		parents: map[string]string{}, owners: map[string]string{}}
	for id, node := range l.nodes {
		if node == nil {
			continue
		}
		for _, child := range node.Children {
			l.parents[child] = id
		}
		l.collectTables(id, node.Content)
	}
	return l
}

func (l *Locator) collectTables(owner string, content []Span) {
	for _, span := range content {
		if span.Type != "table_grid" {
			continue
		}
		if span.ID != "" {
			l.owners[span.ID] = owner
		}
		for _, cell := range span.Cells {
			l.collectTables(owner, cell)
		}
	}
}

// floatOf is the nearest float node at or above id, "" for none.
func (l *Locator) floatOf(id string) string {
	for seen := 0; id != "" && seen < 1000; seen++ {
		if node := l.nodes[id]; node != nil && (node.Type == "figure_float" || node.Type == "table_float") {
			return id
		}
		id = l.parents[id]
	}
	return ""
}

// Table places the table_grid span with that id.
func (l *Locator) Table(id string) Place {
	owner, ok := l.owners[id]
	if !ok {
		return Place{}
	}
	float := l.floatOf(owner)
	place := l.Float(float)
	if float != "" {
		ids := l.floatTables(float)
		for index, other := range ids {
			if other == id {
				place.Index = index + 1
			}
		}
		place.Of = len(ids)
	}
	place.ImageFile, place.ImageLine = l.tableImage(owner, id)
	if place.File == "" && place.ImageFile != "" {
		place.File, place.Line = place.ImageFile, place.ImageLine
	}
	return place
}

// Caption places a float_caption block by its own words.
func (l *Locator) Caption(id string) Place {
	float := l.floatOf(id)
	floatType := ""
	if node := l.nodes[float]; node != nil {
		floatType = node.Type
	}
	place := Place{Float: floatType, Label: l.label(float)}
	texts := l.captionRuns(id)
	place.Caption = strings.Join(texts, " ")
	if len(texts) > 0 {
		place.Number = captionNumber(texts[0])
	}
	for _, text := range texts {
		if place.File, place.Line = l.Lookup(text); place.File != "" {
			break
		}
	}
	return place
}

// captionRuns are the text runs of a caption node: its own, or its first child's that has text (the
// export holds a caption's text in a paragraph inside it).
func (l *Locator) captionRuns(id string) []string {
	node := l.nodes[id]
	if node == nil {
		return nil
	}
	if texts := runs(node); len(texts) > 0 {
		return texts
	}
	for _, child := range node.Children {
		if texts := runs(l.nodes[child]); len(texts) > 0 {
			return texts
		}
	}
	return nil
}

// Float describes a float node: its caption's text, number and source line, and a label of it.
func (l *Locator) Float(float string) Place {
	if float == "" {
		return Place{}
	}
	node := l.nodes[float]
	if node == nil {
		return Place{}
	}
	place := Place{Float: node.Type}
	for _, name := range node.Children {
		if child := l.nodes[name]; child == nil || child.Type != "float_caption" {
			continue
		}
		caption := l.Caption(name)
		place.Caption, place.Number, place.File, place.Line = caption.Caption, caption.Number, caption.File, caption.Line
		break
	}
	place.Label = l.label(float)
	return place
}

// label is a \label whose target lies in the float, the first by name.
func (l *Locator) label(float string) string {
	best := ""
	if float == "" || l.document == nil {
		return best
	}
	for label, target := range l.document.Labels {
		if target != "" && l.floatOf(target) == float && (best == "" || label < best) {
			best = label
		}
	}
	return best
}

// floatTables are the ids of the tables inside the float, in reading order.
func (l *Locator) floatTables(float string) []string {
	ids := []string{}
	var visit func(id string)
	visit = func(id string) {
		node := l.nodes[id]
		if node == nil {
			return
		}
		ids = append(ids, tableIDs(node.Content)...)
		for _, name := range node.Children {
			visit(name)
		}
	}
	visit(float)
	return ids
}

func tableIDs(content []Span) []string {
	ids := []string{}
	for _, span := range content {
		if span.Type != "table_grid" {
			continue
		}
		ids = append(ids, span.ID)
		for _, cell := range span.Cells {
			ids = append(ids, tableIDs(cell)...)
		}
	}
	return ids
}

// GridValue is the caller-attached grid of the table_grid span with that id, nil when none.
func (l *Locator) GridValue(id string) any {
	owner, ok := l.owners[id]
	if !ok {
		return nil
	}
	node := l.nodes[owner]
	if node == nil {
		return nil
	}
	return findGridValue(node.Content, id)
}

func findGridValue(content []Span, id string) any {
	for _, span := range content {
		if span.Type != "table_grid" {
			continue
		}
		if span.ID == id {
			return span.Grid
		}
		for _, cell := range span.Cells {
			if grid := findGridValue(cell, id); grid != nil {
				return grid
			}
		}
	}
	return nil
}

// tableImage is the first source file and line a figure inside the table records.
func (l *Locator) tableImage(owner, id string) (string, int) {
	node := l.nodes[owner]
	if node == nil {
		return "", 0
	}
	for _, span := range node.Content {
		if span.ID == id {
			return firstImage(span)
		}
	}
	return "", 0
}

// firstImage is the first span at or inside span that records a source file and line.
func firstImage(span Span) (string, int) {
	if span.SourceFile != "" && span.SourceLine > 0 {
		return span.SourceFile, span.SourceLine
	}
	for _, cell := range span.Cells {
		for _, inner := range cell {
			if file, line := firstImage(inner); file != "" {
				return file, line
			}
		}
	}
	return "", 0
}

// leadWords is how many words of a text the lookup tries to find in a row; a text with fewer than
// minWords is not looked up (a single word occurs everywhere).
const (
	leadWords = 5
	minWords  = 2
)

// Lookup finds the line where the text's first words stand in the source map: the longest run of its
// first leadWords words (down to minWords) found in a row among the map's words. ("", 0) when there
// is none or no map.
func (l *Locator) Lookup(text string) (string, int) {
	tokens := strings.Fields(captionBody.ReplaceAllString(text, ""))
	if len(tokens) < minWords || l.words == nil {
		return "", 0
	}
	l.index()
	for count := min(leadWords, len(tokens)); count >= minWords; count-- {
		for _, start := range l.first[tokens[0]] {
			if l.matches(start, tokens[:count]) {
				return l.origin(start)
			}
		}
	}
	return "", 0
}

func (l *Locator) index() {
	if l.first != nil {
		return
	}
	l.first = map[string][]int{}
	for index, word := range l.words {
		l.first[word.Text] = append(l.first[word.Text], index)
	}
}

func (l *Locator) matches(start int, tokens []string) bool {
	if start+len(tokens) > len(l.words) {
		return false
	}
	for offset, token := range tokens {
		if l.words[start+offset].Text != token {
			return false
		}
	}
	return true
}

// origin is the file and line of the word's first source origin.
func (l *Locator) origin(index int) (string, int) {
	word := l.words[index]
	if word.File != "" && word.Line > 0 {
		return word.File, word.Line
	}
	return "", 0
}

var (
	// captionBody removes a caption's generated label ("Figure 3.2:", "Table IV.") from the front.
	captionBody = regexp.MustCompile(`^\s*\p{L}+\.?[\s\x{a0}]+(?:[A-Z]?[0-9]+(?:\.[0-9]+)*|[A-Z]\.[0-9]+(?:\.[0-9]+)*|[IVXLC]+)[:.]?[\s\x{a0}]+`)
	captionPart = regexp.MustCompile(`^\s*\p{L}+\.?[\s\x{a0}]+([A-Z]?[0-9]+(?:\.[0-9]+)*|[A-Z]\.[0-9]+(?:\.[0-9]+)*|[IVXLC]+)(?:[:.\s\x{a0}]|$)`)
)

// captionNumber is the number a caption's text prints after its name, "" without one.
func captionNumber(text string) string {
	if match := captionPart.FindStringSubmatch(text); match != nil {
		return match[1]
	}
	return ""
}

// runs are the runs of a block's text and reference spans, split where a span of another kind (a
// formula, a figure) stands, each trimmed; runs without a letter or digit are left out.
func runs(node *Node) []string {
	if node == nil {
		return nil
	}
	found, current := []string{}, strings.Builder{}
	flush := func() {
		if text := strings.TrimSpace(current.String()); strings.ContainsFunc(text, unicode.IsLetter) || strings.ContainsFunc(text, unicode.IsDigit) {
			found = append(found, text)
		}
		current.Reset()
	}
	for _, span := range node.Content {
		if span.Type == "text" || span.Type == "reference" {
			current.WriteString(span.Text)
		} else {
			flush()
		}
	}
	flush()
	return found
}

// FloatOf is the nearest float node (figure_float or table_float) at or above id, "" for none.
func (l *Locator) FloatOf(id string) string { return l.floatOf(id) }

// FloatTables are the ids of the tables inside the float, in reading order: the order the table
// hints' position counts (decision 188, "fig:wspd#2") and a report item's table position share.
func (l *Locator) FloatTables(float string) []string { return l.floatTables(float) }

// FloatKeys are the names an author can give the float: the labels whose target lies in it, sorted,
// the number its caption prints ("16.9") and the caption's own words for it ("Figure 16.9"). A float
// without a label or a printed number has none.
func (l *Locator) FloatKeys(float string) []string {
	keys := []string{}
	if float == "" || l.document == nil {
		return keys
	}
	for label, target := range l.document.Labels {
		if target != "" && l.floatOf(target) == float {
			keys = append(keys, label)
		}
	}
	sort.Strings(keys)
	node := l.nodes[float]
	if node == nil {
		return keys
	}
	for _, name := range node.Children {
		if child := l.nodes[name]; child == nil || child.Type != "float_caption" {
			continue
		}
		texts := l.captionRuns(name)
		if len(texts) == 0 {
			break
		}
		if match := captionPart.FindStringSubmatch(texts[0]); match != nil {
			keys = append(keys, match[1], strings.TrimRight(strings.TrimSpace(texts[0][:strings.Index(texts[0], match[1])+len(match[1])]), ".:"))
		}
		break
	}
	return keys
}
