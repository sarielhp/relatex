package paperdoc

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"unicode"
)

// bibliographyLabel is CitationEvidence::BIBLIOGRAPHY_LABEL: a number, or an alphabetic label
// (amsalpha's ADM25, BLT+25, Szé20; biblatex's G E97).
var bibliographyLabel = regexp.MustCompile(`\A(?:[1-9][0-9]*[a-z]?\.?|\p{L}[\p{L}0-9+.'’-]*(?: [\p{L}0-9+.'’-]*[0-9][\p{L}0-9+.'’-]*)?|\p{L}[^\\{}$^_~#%]*(?:[0-9]{4}[a-z]?|,))\z`)

// CitationEntry is one bibliography entry in a projected citation graph.
type CitationEntry struct {
	ID     int64
	Key    string
	Number string
	Blocks []string
	// Section is biblatex's reference section, counted from one, in a document with lists of several sections; else 0.
	Section int64
}

// CitationCall is one citation cluster in a projected citation graph.
type CitationCall struct {
	ID      int64
	Keys    []string
	Targets []int64
	Section int64 // see CitationEntry
}

// CitationLink is one citation hyperlink in a projected citation graph.
type CitationLink struct {
	ID       int64
	Citation int64
	Key      string
	Number   string
	Entry    int64
}

// CitationGraph is the typed graph of observed citations stored in document.json.
type CitationGraph struct {
	Status    string
	Qualified bool
	Entries   []*CitationEntry
	Calls     []*CitationCall
	Links     []*CitationLink
}

// Map converts CitationGraph into its document.json object representation.
func (g *CitationGraph) Map() map[string]any {
	if g == nil {
		return nil
	}
	entries := make([]any, len(g.Entries))
	for i, e := range g.Entries {
		entries[i] = withSection(map[string]any{"id": e.ID, "key": e.Key, "number": e.Number, "blocks": anyList(e.Blocks)}, e.Section)
	}
	calls := make([]any, len(g.Calls))
	for i, c := range g.Calls {
		calls[i] = withSection(map[string]any{"id": c.ID, "keys": anyList(c.Keys), "targets": anyList(c.Targets)}, c.Section)
	}
	links := make([]any, len(g.Links))
	for i, l := range g.Links {
		links[i] = map[string]any{"id": l.ID, "citation": l.Citation, "key": l.Key, "number": l.Number, "entry": l.Entry}
	}
	return map[string]any{
		"status":    g.Status,
		"qualified": g.Qualified,
		"entries":   entries,
		"calls":     calls,
		"links":     links,
	}
}

func withSection(row map[string]any, section int64) map[string]any {
	if section != 0 {
		row["section"] = section
	}
	return row
}

// intIn is a number a row may state, 0 where it does not.
func intIn(row map[string]any, name string) int64 {
	if value, has := row[name]; has {
		return asInt(value)
	}
	return 0
}

// CitationGraphFromMap decodes a citation graph object into a typed CitationGraph.
func CitationGraphFromMap(m map[string]any) *CitationGraph {
	if m == nil {
		return nil
	}
	g := &CitationGraph{
		Status:    strField(m, "status"),
		Qualified: m["qualified"] == true,
	}
	if raw, ok := m["entries"].([]any); ok {
		for _, v := range raw {
			em := asMap(v)
			g.Entries = append(g.Entries, &CitationEntry{
				ID:      asInt(em["id"]),
				Key:     asString(em["key"]),
				Number:  asString(em["number"]),
				Blocks:  stringSlice(em["blocks"]),
				Section: intIn(em, "section"),
			})
		}
	}
	if raw, ok := m["calls"].([]any); ok {
		for _, v := range raw {
			cm := asMap(v)
			g.Calls = append(g.Calls, &CitationCall{
				ID:      asInt(cm["id"]),
				Keys:    stringSlice(cm["keys"]),
				Targets: intSlice(cm["targets"]),
				Section: intIn(cm, "section"),
			})
		}
	}
	if raw, ok := m["links"].([]any); ok {
		for _, v := range raw {
			lm := asMap(v)
			g.Links = append(g.Links, &CitationLink{
				ID:       asInt(lm["id"]),
				Citation: asInt(lm["citation"]),
				Key:      asString(lm["key"]),
				Number:   asString(lm["number"]),
				Entry:    asInt(lm["entry"]),
			})
		}
	}
	return g
}

func strField(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func stringSlice(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, len(list))
	for i, item := range list {
		out[i] = asString(item)
	}
	return out
}

func intSlice(v any) []int64 {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]int64, len(list))
	for i, item := range list {
		out[i] = asInt(item)
	}
	return out
}

// projectCitationsTyped projects typed citation evidence onto document nodes.
func projectCitationsTyped(evidence *CitationInput, nodes map[string]*Node, order []string) *CitationGraph {
	if evidence == nil {
		return validateCitations(nil, nodes, order)
	}
	if evidence.Status != "verified" {
		fail("Unverified citation graph input")
	}
	for _, id := range order {
		reattachClosingPunctuationTyped(typedNode(nodes, id).Content)
	}
	entries := make([]*CitationEntry, 0, len(evidence.Entries))
	owned := entryBlocks(nodes, order)
	for _, entry := range evidence.Entries {
		entries = append(entries, &CitationEntry{ID: entry.ID, Key: entry.Key, Number: entry.Number, Section: entry.Section, Blocks: append([]string{}, owned[entry.ID]...)})
	}
	calls := make([]*CitationCall, 0, len(evidence.Calls))
	for _, call := range evidence.Calls {
		calls = append(calls, &CitationCall{ID: call.ID, Keys: slices.Clone(call.Keys), Targets: slices.Clone(call.Targets), Section: call.Section})
	}
	links := make([]*CitationLink, 0, len(evidence.Links))
	for _, link := range evidence.Links {
		links = append(links, &CitationLink{ID: link.ID, Citation: link.Citation, Key: link.Key, Number: link.Number, Entry: link.Entry})
	}
	graph := &CitationGraph{Status: "projected", Qualified: false, Entries: entries, Calls: calls, Links: links}
	return validateCitations(graph, nodes, order)
}

func typedNode(nodes map[string]*Node, id string) *Node {
	found, ok := nodes[id]
	if !ok || found == nil {
		lookupFail("key not found: " + id)
	}
	return found
}

// punctuation is /\A[[:punct:][:space:]]*\z/.
func punctuation(text string) bool {
	for _, character := range text {
		if !unicode.IsPunct(character) && !unicode.IsSpace(character) && !rubyPunct(character) {
			return false
		}
	}
	return true
}

// rubyPunct: Onigmo's [[:punct:]] also holds the ASCII symbols Unicode files as symbols.
func rubyPunct(character rune) bool {
	return character < 0x80 && unicode.IsSymbol(character)
}

// reattachClosingPunctuationTyped: REVTeX closes an entry with its period when the next \bibitem
// runs; punctuation that ends an entry's block belongs to that entry.
func reattachClosingPunctuationTyped(content []*Span) {
	if len(content) == 0 || content[0].BibliographyEntry == nil {
		return
	}
	owner := *content[0].BibliographyEntry
	for _, span := range slices.Backward(content) {
		if span.BibliographyEntry == nil {
			break
		}
		if *span.BibliographyEntry == owner {
			break
		}
		if span.Type != "text" || !punctuation(textOf(span.Text)) {
			break
		}
		span.BibliographyEntry = new(owner)
	}
}

// citationGraph validates a typed CitationGraph against typed document nodes.
type citationGraph struct {
	graph    *CitationGraph
	nodes    map[string]*Node
	order    []string
	spans    []*Span
	entries  map[int64]*CitationEntry
	calls    map[int64]*CitationCall
	links    map[int64]*CitationLink
	entryIDs []int64
	callIDs  []int64
	linkIDs  []int64
}

// ValidateCitationsTyped validates a typed citation graph against typed document nodes.
func ValidateCitationsTyped(graph *CitationGraph, nodes map[string]*Node, order []string) (err error) {
	defer returnFailure(&err)
	validateCitations(graph, nodes, order)
	return nil
}

func validateCitations(graph *CitationGraph, nodes map[string]*Node, order []string) *CitationGraph {
	defer incomplete("Incomplete paper citation graph: ")
	content := []*Span{}
	for _, id := range order {
		content = append(content, typedNode(nodes, id).Content...)
	}
	g := &citationGraph{graph: graph, nodes: nodes, order: order, spans: deepSpans(content)}
	if graph == nil {
		for _, span := range g.spans {
			if span.Citation != nil || span.CitationLink != nil || span.BibliographyEntry != nil ||
				hasExtraKey(span.Extra, "citation") || hasExtraKey(span.Extra, "citation_link") || hasExtraKey(span.Extra, "bibliography_entry") {
				fail("Citation spans without a graph")
			}
		}
		return nil
	}
	if graph.Status != "projected" || graph.Qualified {
		fail("Invalid paper citation graph status")
	}
	g.catalog()
	g.validateEntries()
	g.validateCalls()
	g.validateLinks()
	g.validateSpans()
	return graph
}

func catalogCitationItems[T any](items []T, getID func(T) int64) (map[int64]T, []int64) {
	index := make(map[int64]T, len(items))
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		id := getID(item)
		if id < 1 {
			fail("Invalid paper citation identity")
		}
		if _, seen := index[id]; seen {
			fail("Duplicate paper citation identity")
		}
		index[id] = item
		ids = append(ids, id)
	}
	return index, ids
}

func (g *citationGraph) catalog() {
	g.entries, g.entryIDs = catalogCitationItems(g.graph.Entries, func(e *CitationEntry) int64 { return e.ID })
	g.calls, g.callIDs = catalogCitationItems(g.graph.Calls, func(c *CitationCall) int64 { return c.ID })
	g.links, g.linkIDs = catalogCitationItems(g.graph.Links, func(l *CitationLink) int64 { return l.ID })
}

func fetchCitationID[T any](index map[int64]T, id int64) T {
	row, ok := index[id]
	if !ok {
		lookupFail("key not found: " + strconv.FormatInt(id, 10))
	}
	return row
}

func (g *citationGraph) validateEntries() {
	owned := entryBlocks(g.nodes, g.order)
	for _, id := range g.entryIDs {
		entry := g.entries[id]
		// An entry's number is its printed label (decision 196, citations rule 2): empty for an item
		// that prints none (an author-year list), a bibliography label otherwise.
		if entry.Number != "" && !bibliographyLabel.MatchString(entry.Number) {
			fail("Invalid paper bibliography number")
		}
		expected := []string{}
		for _, block := range owned[id] {
			if g.ownsEntry(block, id, entry) {
				expected = append(expected, block)
			}
		}
		if len(expected) == 0 || !slices.Equal(expected, entry.Blocks) {
			fail("Bibliography target coverage differs")
		}
	}
}

// entryBlocks are the blocks with words of each bibliography entry, in order.
func entryBlocks(nodes map[string]*Node, order []string) map[int64][]string {
	owned := map[int64][]string{}
	for _, id := range order {
		for _, span := range typedNode(nodes, id).Content {
			if span.BibliographyEntry == nil {
				continue
			}
			if blocks := owned[*span.BibliographyEntry]; len(blocks) == 0 || blocks[len(blocks)-1] != id {
				owned[*span.BibliographyEntry] = append(blocks, id)
			}
		}
	}
	return owned
}

// ownsEntry: entries merged under one number (REVTeX \cite{a,*b}) share their item's block. An
// item that prints no number has no label to share: its block holds no other entry.
func (g *citationGraph) ownsEntry(block string, id int64, entry *CitationEntry) bool {
	content := typedNode(g.nodes, block).Content
	found := false
	owners := []int64{}
	for _, span := range content {
		if span.BibliographyEntry == nil {
			continue
		}
		owner := *span.BibliographyEntry
		found = found || owner == id
		if !slices.Contains(owners, owner) {
			owners = append(owners, owner)
		}
	}
	if !found {
		return false
	}
	for _, owner := range owners {
		if fetchCitationID(g.entries, owner).Number != entry.Number || (entry.Number == "" && owner != id) {
			fail("Mixed bibliography block ownership")
		}
	}
	return true
}

// cited is the only entry that a call may lead to with a key. A key may name several items (a repeated or empty \bibitem key): LaTeX
// numbers its citations with the last of them. In a document with the lists of several reference sections it is the first one of the
// call's own section, where biblatex puts the target of its link.
func (g *citationGraph) cited(call *CitationCall, key string) int64 {
	last := int64(0)
	for _, id := range g.entryIDs {
		entry := g.entries[id]
		if entry.Key != key {
			continue
		}
		if call.Section != 0 && entry.Section == call.Section {
			return id
		}
		last = id
	}
	return last
}

func (g *citationGraph) validateCalls() {
	for _, id := range g.callIDs {
		call := g.calls[id]
		actual := make([]string, 0, len(call.Targets))
		for _, target := range call.Targets {
			key := fetchCitationID(g.entries, target).Key
			if g.cited(call, key) != target {
				fail("Citation targets an item its key no longer names")
			}
			actual = append(actual, key)
		}
		// An author may repeat a key within one \cite; each still resolves to its own entry.
		if len(call.Keys) == 0 || !slices.Equal(actual, call.Keys) {
			fail("Citation cluster lost keys or targets")
		}
	}
}

func (g *citationGraph) validateLinks() {
	for _, id := range g.linkIDs {
		link := g.links[id]
		call := fetchCitationID(g.calls, link.Citation)
		entry := fetchCitationID(g.entries, link.Entry)
		if !slices.Contains(call.Keys, link.Key) || entry.Key != link.Key ||
			entry.Number != link.Number || g.cited(call, link.Key) != link.Entry {
			fail("Citation hyperlink target mismatch")
		}
	}
}

func (g *citationGraph) validateSpans() {
	for _, span := range g.spans {
		g.validateSpan(span)
	}
	g.checkCoverage(g.calls, func(s *Span) *int64 { return s.Citation })
	g.checkCoverage(g.links, func(s *Span) *int64 { return s.CitationLink })
	g.checkCoverage(g.entries, func(s *Span) *int64 { return s.BibliographyEntry })
}

func (g *citationGraph) checkCoverage(expectedLen any, get func(*Span) *int64) {
	seen := map[int64]bool{}
	actual := []int64{}
	for _, span := range g.spans {
		if value := get(span); value != nil && !seen[*value] {
			seen[*value] = true
			actual = append(actual, *value)
		}
	}
	switch idx := expectedLen.(type) {
	case map[int64]*CitationCall:
		if !sameCitationIDs(actual, idx) {
			fail("Paper citation graph coverage differs")
		}
	case map[int64]*CitationLink:
		if !sameCitationIDs(actual, idx) {
			fail("Paper citation graph coverage differs")
		}
	case map[int64]*CitationEntry:
		if !sameCitationIDs(actual, idx) {
			fail("Paper citation graph coverage differs")
		}
	}
}

func sameCitationIDs[T any](actual []int64, index map[int64]T) bool {
	if len(actual) != len(index) {
		return false
	}
	for _, id := range actual {
		if _, ok := index[id]; !ok {
			return false
		}
	}
	return true
}

func (g *citationGraph) validateSpan(span *Span) {
	hasRaw := hasExtraKey(span.Extra, "citation") || hasExtraKey(span.Extra, "citation_link") || hasExtraKey(span.Extra, "bibliography_entry")
	if hasRaw {
		if span.Type != "text" && span.Type != "reference" && span.Type != "math" {
			fail("Citation identity on unsupported content")
		}
		fail("Invalid paper citation span identity")
	}
	if span.Citation == nil && span.CitationLink == nil && span.BibliographyEntry == nil {
		return
	}
	if span.Type != "text" && span.Type != "reference" && span.Type != "math" {
		fail("Citation identity on unsupported content")
	}
	for _, ptrVal := range []*int64{span.Citation, span.CitationLink, span.BibliographyEntry} {
		if ptrVal != nil && *ptrVal <= 0 {
			fail("Invalid paper citation span identity")
		}
	}
	if span.Citation != nil {
		fetchCitationID(g.calls, *span.Citation)
	}
	if span.BibliographyEntry != nil {
		fetchCitationID(g.entries, *span.BibliographyEntry)
	}
	if span.CitationLink == nil {
		return
	}
	if span.Type == "reference" {
		fail("Nested citation hyperlink")
	}
	if span.Citation == nil || fetchCitationID(g.links, *span.CitationLink).Citation != *span.Citation {
		fail("Citation span belongs to a different cluster")
	}
}

func (b *builder) pruneUnlinkedCitationsTyped() {
	if b.citations == nil {
		return
	}
	all := []*Span{}
	for _, id := range b.order {
		all = append(all, b.nodes[id].Content...)
	}
	targetless := map[int64]bool{}
	for _, call := range b.citations.Calls {
		if len(call.Keys) == 0 {
			targetless[call.ID] = true
		}
	}
	b.unlinkNowhere(deepSpans(all))
	calls, links := map[int64]bool{}, map[int64]bool{}
	for _, span := range deepSpans(all) {
		if span.Citation != nil && targetless[*span.Citation] && span.CitationLink == nil {
			span.Citation = nil
		}
		if span.Citation != nil {
			calls[*span.Citation] = true
		}
		if span.CitationLink != nil {
			links[*span.CitationLink] = true
		}
	}
	keptCalls := make([]CitationCall, 0, len(b.citations.Calls))
	for _, call := range b.citations.Calls {
		if calls[call.ID] {
			keptCalls = append(keptCalls, call)
		}
	}
	keptLinks := make([]CitationLink, 0, len(b.citations.Links))
	for _, link := range b.citations.Links {
		if links[link.ID] {
			keptLinks = append(keptLinks, link)
		}
	}
	b.citations.Calls, b.citations.Links = keptCalls, keptLinks
}

// unlinkNowhere takes the links off the citations whose reference section has no such entry, or of whose entry nothing is sure: the evidence
// names no target for them.
func (b *builder) unlinkNowhere(spans []*Span) {
	nowhere, led := map[int64]bool{}, map[int64]bool{}
	for _, warning := range b.citations.Warnings {
		if warning.Code == keyNotInSection || warning.Code == keyUnclear {
			nowhere[warning.Citation] = true
		}
	}
	for _, link := range b.citations.Links {
		led[link.ID] = true
	}
	for _, span := range spans {
		if span.Citation != nil && span.CitationLink != nil && nowhere[*span.Citation] && !led[*span.CitationLink] {
			span.CitationLink = nil
		}
	}
}

// keyNotInSection warns of a citation whose reference section (biblatex) prints no entry of its key, while several others do.
const keyNotInSection = "citation_key_not_in_section"

// keyUnclear warns of a key of which the records do not tell the entry: it stands in several lists, or its item is not in the document.
const keyUnclear = "citation_key_unclear"

func (b *builder) citationEvidenceTyped(retention *CitationInput, reason string, events bool) *CitationInput {
	if reason == "" && retention != nil && retention.Status != "verified" {
		reason = fmt.Sprintf("%d unresolved bibliography numbers", retention.DiagnosticsCount)
	}
	if reason == "" && events && retention == nil {
		reason = "citation evidence is incomplete"
	}
	if reason != "" {
		b.diagnostics.Add("citation.unverified", "Citations are plain text: "+reason, nil)
		return nil
	}
	if retention == nil {
		return nil
	}
	repeated := map[string]bool{}
	bySection := slices.ContainsFunc(retention.Entries, func(entry CitationEntry) bool { return entry.Section != 0 })
	for _, warning := range retention.Warnings {
		switch warning.Code {
		case "bibliography_key_repeated":
			if !repeated[warning.Key] && !bySection {
				b.diagnostics.Add("citation.repeated_key", fmt.Sprintf("Bibliography key %q names more than one item; its citations link to the last, as LaTeX numbers them",
					warning.Key), nil)
			}
			repeated[warning.Key] = true
		case "citation_key_undefined":
			b.diagnostics.Add("citation.undefined", fmt.Sprintf("Citation key %q is undefined (no bibliography item): TeX printed «?» for it, kept as unlinked text",
				warning.Key), nil)
		case keyUnclear:
			b.diagnostics.Add("citation.unclear", fmt.Sprintf("The bibliography entry of citation key %q is not certain; kept as unlinked text", warning.Key), nil)
		case keyNotInSection:
			b.diagnostics.Add("citation.not_in_section", fmt.Sprintf("Citation key %q has no item in the bibliography of its section, but in several others; kept as unlinked text",
				warning.Key), nil)
		default:
			b.diagnostics.Add("citation.link_number_differs", fmt.Sprintf("Citation link to %s records number %s; the bibliography numbers it %s",
				warning.Key, warning.Recorded, warning.Bibliography), nil)
		}
	}
	owned := *retention // Pruning replaces Calls and Links on the builder's copy.
	return &owned
}
