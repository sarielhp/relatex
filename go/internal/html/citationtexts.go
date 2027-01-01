package html

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// textCitation is a printed citation that TeX made no link of: the place in the span's text (in characters) that names
// one bibliography entry, the entry's id and the anchor the entry's back link returns to.
type textCitation struct {
	start, end int
	entry      int64
	anchor     string
	labelled   bool // the text is the entry's printed label, which alone does not say where the link leads
}

// citationToken is a printed label in a cluster: what stands between brackets, commas, semicolons, dashes and spaces.
var citationToken = regexp.MustCompile(`[^\s\p{Z}\[\](),;–-]+`)

// citationYear is the year an author-year citation ends with ("2017b").
var citationYear = regexp.MustCompile(`\b\d{4}[a-z]?\b`)

// textCitations are the links of a document whose citations TeX set without any (no hyperref, or a class whose \cite makes
// none), by span, read once. A document with one citation link has the links its author's TeX makes. The copies of
// headings in a printed contents list cite nothing.
func (p *Paper) textCitations() map[*paperdoc.Span][]textCitation {
	if p.citedTexts != nil {
		return p.citedTexts
	}
	p.citedTexts = map[*paperdoc.Span][]textCitation{}
	graph := p.doc.Citations
	if graph == nil || len(listOf(graph["links"])) > 0 {
		return p.citedTexts
	}
	clusters := map[int64]*citationCluster{}
	copies := p.tocCopyNodes()
	for _, id := range p.doc.BlockOrder {
		if copies[id] {
			continue
		}
		walkSpans(p.node(id).Content, func(span *paperdoc.Span) {
			if span.Citation == nil || spanText(span) == "" || span.GlyphName != nil || span.ExternalLink != nil {
				return
			}
			cluster := clusters[*span.Citation]
			if cluster == nil {
				cluster = p.citationCluster(*span.Citation)
				clusters[*span.Citation] = cluster
			}
			if found := cluster.read(*span.Text); len(found) > 0 {
				p.citedTexts[span] = found
			}
		})
	}
	return p.citedTexts
}

// citationCluster is one \cite read against the entries it names, over the spans that print it.
type citationCluster struct {
	id      int64
	entries []map[string]any
	texts   []string
	found   map[int]bool // the entries whose label is found
	links   int          // the links found
	closed  bool         // the rest is a note ("[7, Theorem 8]")
}

func (p *Paper) citationCluster(id int64) *citationCluster {
	cluster := &citationCluster{id: id, found: map[int]bool{}}
	for _, target := range listOf(fetch(findID(fetchList(p.doc.Citations, "calls"), id), "targets")) {
		entry := findID(fetchList(p.doc.Citations, "entries"), target)
		cluster.entries = append(cluster.entries, entry)
		cluster.texts = append(cluster.texts, p.entryText(entry))
	}
	return cluster
}

// read finds the entries' citations in a span's text: printed labels, else authors with a year.
func (c *citationCluster) read(text string) []textCitation {
	found := c.labels(text)
	if len(found) == 0 && c.links == 0 && !c.closed {
		found = c.authors(text)
	}
	return found
}

// labels are the entries' printed labels, which a class may sort. A range ("[7–10]") prints its first and last alone.
// The first text that is no label of an entry left starts the note.
func (c *citationCluster) labels(text string) []textCitation {
	found := []textCitation{}
	for _, place := range citationToken.FindAllStringIndex(text, -1) {
		at := c.labelled(text[place[0]:place[1]])
		if c.closed || at < 0 {
			c.closed = c.closed || c.links > 0
			break
		}
		c.found[at] = true
		found = append(found, c.link(text, place[0], place[1], at, true))
	}
	return found
}

// labelled is the first entry left that prints this label, -1 for none.
func (c *citationCluster) labelled(label string) int {
	for at, entry := range c.entries {
		if number, _ := entry["number"].(string); number == label && !c.found[at] {
			return at
		}
	}
	return -1
}

// authors are the citations of an author-year cluster, "(Qi et al. 2017a; Li 2019)": as many parts between semicolons as
// the \cite has entries, each with a year its entry prints and no name its entry lacks. Any other text has no link.
func (c *citationCluster) authors(text string) []textCitation {
	parts := strings.Split(text, ";")
	if len(parts) != len(c.entries) {
		return nil
	}
	found, start := []textCitation{}, 0
	for at, part := range parts {
		shown := strings.TrimFunc(part, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("()[]", r) })
		year := citationYear.FindString(shown)
		if year == "" || !strings.Contains(c.texts[at], year) || !strings.Contains(c.texts[at], strings.Trim(strings.Fields(shown)[0], ",.")) {
			c.links = 0
			return nil
		}
		from := start + strings.Index(part, shown)
		found = append(found, c.link(text, from, from+len(shown), at, false))
		start += len(part) + 1
	}
	return found
}

func (c *citationCluster) link(text string, from, to, at int, labelled bool) textCitation {
	c.links++
	start := len([]rune(text[:from]))
	return textCitation{start: start, end: start + len([]rune(text[from:to])), entry: fetchInt(c.entries[at], "id"),
		anchor: itoa(int(c.id)) + "-" + itoa(c.links), labelled: labelled}
}

// citedText is the HTML of a text span's content, its citations linked to their entries.
func (p *Paper) citedText(span *paperdoc.Span) string {
	text := []rune(spanText(span))
	found := p.textCitations()[span]
	if len(found) == 0 || p.repeatCopy {
		return htmlkit.Escape(string(text))
	}
	var builder strings.Builder
	cursor := 0
	for _, cited := range found {
		entry := findID(fetchList(p.doc.Citations, "entries"), cited.entry)
		shown := string(text[cited.start:cited.end])
		builder.WriteString(htmlkit.Escape(string(text[cursor:cited.start])))
		attributes := `<a data-citation-entry="` + htmlkit.Escape(toS(cited.entry)) + `" id="cite-` + cited.anchor + `" ` + citationHref(entry)
		if cited.labelled && p.english() {
			attributes += " " + p.labelledName(entry, shown).attributes()
		}
		builder.WriteString(attributes + ">" + htmlkit.Escape(shown) + "</a>")
		cursor = cited.end
	}
	return builder.String() + htmlkit.Escape(string(text[cursor:]))
}
