package html

import (
	"slices"
	"strings"
	"unicode"
)

// linkSpaceCSS keeps underlines off leading/trailing link spaces while preserving widths, wrapping,
// copy text, element order and accessible names; print drops underlines on inner wrappers too.
const linkSpaceCSS = "a[data-link-trim] { text-decoration: none; }\n" +
	"a[data-link-trim] [data-link-text], a[data-link-trim] > :not([data-link-edge]):not([data-decoration]) { text-decoration: underline; }\n" +
	"a[data-link-trim]:hover [data-link-text], a[data-link-trim]:focus [data-link-text], a[data-link-trim]:focus-visible [data-link-text], " +
	"a[data-link-trim]:hover > :not([data-link-edge]):not([data-decoration]), " +
	"a[data-link-trim]:focus > :not([data-link-edge]):not([data-decoration]), " +
	"a[data-link-trim]:focus-visible > :not([data-link-edge]):not([data-decoration]) { text-decoration: underline; }\n" +
	"@media (forced-colors: active) { a[data-link-trim] [data-link-text], a[data-link-trim] > :not([data-link-edge]):not([data-decoration]) { text-decoration: underline; } }\n" +
	"@media print { a[data-link-trim] [data-link-text], a[data-link-trim] > :not([data-link-edge]):not([data-decoration]) { text-decoration: none; } }\n"

func splitEdgeSpace(text string) (lead, core, trail string) {
	rest := strings.TrimLeftFunc(text, unicode.IsSpace)
	if rest == "" {
		return text, "", ""
	}
	core = strings.TrimRightFunc(rest, unicode.IsSpace)
	return text[:len(text)-len(rest)], core, rest[len(core):]
}

// splitPlainTag returns the opening tag (without '>') and inner text of a plain <name ...>...</name>
// element without data-decoration or nested markup.
func splitPlainTag(element, name string) (openTag, inner string, ok bool) {
	prefix, suffix := "<"+name+" ", "</"+name+">"
	if !strings.HasPrefix(element, prefix) || !strings.HasSuffix(element, suffix) {
		return "", "", false
	}
	tagEnd := strings.IndexByte(element, '>')
	if tagEnd < 0 {
		return "", "", false
	}
	openTag, inner = element[:tagEnd], element[tagEnd+1:len(element)-len(suffix)]
	if strings.Contains(openTag, "data-decoration=") || strings.ContainsRune(inner, '<') {
		return "", "", false
	}
	return openTag, inner, true
}

// trimLinkSpaces wraps non-edge text of plain-text links inside the same <a> so textContent,
// textStart, ids, labels and element order stay unchanged.
func (p *Paper) trimLinkSpaces(html string) string {
	if !strings.Contains(html, "<a ") {
		return html
	}
	var out strings.Builder
	for cursor := 0; cursor < len(html); {
		rel := strings.Index(html[cursor:], "<a ")
		if rel < 0 {
			out.WriteString(html[cursor:])
			break
		}
		start := cursor + rel
		out.WriteString(html[cursor:start])
		closeRel := strings.Index(html[start:], "</a>")
		if closeRel < 0 {
			out.WriteString(html[start:])
			break
		}
		end := start + closeRel + len("</a>")
		rewritten, changed := trimSingleAnchor(html[start:end])
		p.trimmedLinks = p.trimmedLinks || changed
		out.WriteString(rewritten)
		cursor = end
	}
	return out.String()
}

func trimSingleAnchor(anchor string) (string, bool) {
	openTag, inner, ok := splitPlainTag(anchor, "a")
	if !ok {
		return anchor, false
	}
	lead, core, trail := splitEdgeSpace(inner)
	if lead == "" && trail == "" {
		return anchor, false
	}
	tag := "<a data-link-trim" + openTag[len("<a"):] + ">"
	if core == "" {
		return tag + inner + "</a>", true
	}
	return tag + lead + "<span data-link-text>" + core + "</span>" + trail + "</a>", true
}

func trimEdgeSpan(piece string, trimStart, trimEnd bool) (rewritten string, changed, blank bool) {
	openTag, inner, ok := splitPlainTag(piece, "span")
	if !ok {
		return piece, false, false
	}
	lead, core, trail := splitEdgeSpace(inner)
	if core == "" {
		if inner == "" {
			return piece, false, true
		}
		return "<span data-link-edge" + openTag[len("<span"):] + ">" + inner + "</span>", true, true
	}
	if !trimStart {
		lead = ""
	}
	if !trimEnd {
		trail = ""
	}
	if lead == "" && trail == "" {
		return piece, false, false
	}
	body := inner[len(lead) : len(inner)-len(trail)]
	return "<span data-link-edge" + openTag[len("<span"):] + ">" + lead +
		"<span data-link-text>" + body + "</span>" + trail + "</span>", true, false
}

func markBlankEdges(out []string, from, step int) (int, bool) {
	trimmed := false
	for i := from; i >= 0 && i < len(out); i += step {
		updated, changed, blank := trimEdgeSpan(out[i], false, false)
		if !blank {
			return i, trimmed
		}
		if changed {
			out[i], trimmed = updated, true
		}
	}
	return -1, trimmed
}

// trimRunLink trims leading/trailing whitespace on a run's outer pieces without changing its direct
// child spans.
func (p *Paper) trimRunLink(pieces []string) ([]string, string) {
	out := slices.Clone(pieces)
	first, trimmed := markBlankEdges(out, 0, 1)
	if first < 0 {
		p.trimmedLinks = p.trimmedLinks || trimmed
		if trimmed {
			return out, "data-link-trim"
		}
		return pieces, ""
	}
	last, tailTrimmed := markBlankEdges(out, len(out)-1, -1)
	trimmed = trimmed || tailTrimmed
	if updated, changed, _ := trimEdgeSpan(out[first], true, first == last); changed {
		out[first], trimmed = updated, true
	}
	if last > first {
		if updated, changed, _ := trimEdgeSpan(out[last], false, true); changed {
			out[last], trimmed = updated, true
		}
	}
	if !trimmed {
		return pieces, ""
	}
	p.trimmedLinks = true
	return out, "data-link-trim"
}
