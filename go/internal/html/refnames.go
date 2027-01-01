package html

import (
	"github.com/sarielhp/relatex/internal/htmlkit"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

func (p *Paper) names() *htmlkit.ReferenceNames {
	if p.refNames == nil {
		p.refNames = htmlkit.NewReferenceNames(p.doc)
	}
	return p.refNames
}

// referenceName is htmlkit's name of a cross-reference span after the text previous, "" for one that prints a page.
func (p *Paper) referenceName(span *paperdoc.Span, previous string) string {
	if printsPage(span) {
		return ""
	}
	return p.names().Name(mustString(span.Text, "text"), textOr(span.Label), mustString(span.Target, "target"), previous)
}

// printsPage reports whether a reference prints its label's page (\pageref) and not its number.
func printsPage(span *paperdoc.Span) bool { return span.Extra["page"] != nil }

func (p *Paper) referenceKind(label *string, target string) (kind string, fixed bool) {
	return p.names().Kind(textOr(label), target)
}

// english is whether the document's language is English, or says none (the fixed kind words are
// English; a theorem's title works in any language).
func (p *Paper) english() bool { return htmlkit.EnglishOf(p.doc) }

func (p *Paper) parentMap() map[string]string { return p.names().Parents() }

// focusTarget reports whether id is a verified label destination or a linked
// bibliography entry. A fragment navigation can scroll a target into view without
// moving keyboard focus there, so its element takes tabindex="-1".
func (p *Paper) focusTarget(id string) bool {
	if p.focusTargets == nil {
		p.focusTargets = map[string]bool{}
		for _, label := range p.doc.Labels {
			if label != nil && label.Status == "verified" {
				p.focusTargets[label.Target] = true
			}
		}
		linked := map[int64]bool{}
		for _, link := range listOf(p.doc.Citations["links"]) {
			linked[fetchInt(asMap(link), "entry")] = true
		}
		if len(linked) > 0 {
			for _, item := range fetchList(p.doc.Citations, "entries") {
				entry := asMap(item)
				if linked[fetchInt(entry, "id")] {
					p.focusTargets[toS(fetchList(entry, "blocks")[0])] = true
				}
			}
		}
	}
	return p.focusTargets[id]
}

// blockFocus is the keyboard focus attribute of a verified block destination.
func (p *Paper) blockFocus(id string) string {
	if p.focusTarget(id) {
		return ` tabindex="-1"`
	}
	return ""
}

func textOr(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
