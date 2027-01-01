package frontpage

import (
	"slices"

	"github.com/sarielhp/relatex/internal/stylemodel"
)

// DecorationRecords returns the document's page decorations.
func DecorationRecords(document map[string]any) []any {
	if front, ok := document["frontmatter"].(map[string]any); ok {
		rows, _ := front["decorations"].([]any)
		return rows
	}
	rows, _ := document["page_decorations"].([]any)
	return rows
}

// EncodeDecorations writes the page-decoration JSON record.
func EncodeDecorations(rows []Decoration) []any {
	out := make([]any, len(rows))
	for index, row := range rows {
		out[index] = decorationToMap(row)
	}
	return out
}

// Map encodes the front matter in the document's JSON shape.
func (fm *Frontmatter) Map() map[string]any {
	if fm == nil {
		return nil
	}
	authors := make([]any, len(fm.Authors))
	for i, a := range fm.Authors {
		authors[i] = a.record()
	}
	front := map[string]any{
		"status": fm.Status, "title": fm.Title, "authors": authors,
		"language":    map[string]any{"status": fm.Language.Status, "reason": fm.Language.Reason},
		"source":      map[string]any{"path": fm.Source.Path, "sha256": fm.Source.SHA256},
		"decorations": EncodeDecorations(fm.Decorations), "links": encodeExternalLinks(fm.Links),
	}
	if len(fm.TitleBlocks) > 0 {
		front["title_blocks"] = stringsToAny(fm.TitleBlocks)
	}
	if fm.TitleInferred {
		front[TitleInferredKey] = true
	}
	if fm.HasAbstract {
		front["abstract"] = fm.Abstract
	}
	if fm.HasAbstractBlocks {
		front["abstract_blocks"] = stringsToAny(fm.AbstractBlocks)
	}
	if fm.RoleFields != nil {
		front[RoleFieldsKey] = map[string]any{"profile": fm.RoleFields.Profile, "fields": stringsToAny(fm.RoleFields.Fields)}
	}
	return front
}

func (a Author) record() map[string]any {
	return map[string]any{"name": a.Name, "affiliations": stringsToAny(a.Affiliations), "emails": stringsToAny(a.Emails)}
}

func encodeExternalLinks(links []ExternalLink) []any {
	out := make([]any, len(links))
	for i, link := range links {
		out[i] = externalLinkToMap(link)
	}
	return out
}

func decodeDecorations(value any) ([]Decoration, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, failError("Invalid page-decoration inventory")
	}
	return decodeDecorationRecords(list, true), nil
}

// PreviewDecorationRecords reads the standalone inventory for the preliminary document-model check.
func PreviewDecorationRecords(value any) []Decoration {
	list, _ := value.([]any)
	return decodeDecorationRecords(list, false)
}

func decodeDecorationRecords(list []any, strict bool) []Decoration {
	out := make([]Decoration, len(list))
	for index, item := range list {
		row, isMap := item.(map[string]any)
		if !isMap {
			out[index] = Decoration{Invalid: true}
			continue
		}
		names := []string{"candidate", "glyphs", "id", "page", "source", "text"}
		rawRuns, hasRuns := row["runs"]
		if hasRuns {
			names = append(names, "runs")
		}
		rawLinks, hasLinks := row["links"]
		if hasLinks {
			names = append(names, "links")
		}
		rawImages, hasImages := row["images"]
		if hasImages {
			names = append(names, "images")
		}
		id, _ := row["id"].(string)
		src, _ := row["source"].(string)
		text, isStr := row["text"].(string)
		cand, _ := row["candidate"].(int64)
		glyphs, _ := row["glyphs"].(int64)
		page, _ := row["page"].(int64)
		invalid := strict && (!matchKeys(row, names) || !isStr)
		if !strict {
			_, hasRuns = rawRuns.([]any)
		}
		dec := Decoration{ID: id, Page: page, Source: src, Candidate: cand, Glyphs: glyphs, Text: text, HasRuns: hasRuns, Invalid: invalid}
		if hasRuns {
			dec.Runs = decodeDecorationRuns(rawRuns, strict)
		}
		if hasLinks {
			dec.Links = decodeDecorationLinks(rawLinks, strict)
		}
		if hasImages {
			dec.Images = decodeDecorationImages(rawImages, strict)
		}
		out[index] = dec
	}
	return out
}

func decodeDecorationRuns(value any, strict bool) []DecorationRun {
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]DecorationRun, len(list))
	for index, item := range list {
		run, isMap := item.(map[string]any)
		if !isMap {
			out[index] = DecorationRun{Invalid: true}
			continue
		}
		text, isString := run["text"].(string)
		isMath, _ := run["math"].(bool)
		keys := []string{"style", "text"}
		if isMath {
			keys = []string{"math", "text"}
		}
		rawStyle, hasStyle := run["style"]
		out[index] = DecorationRun{Text: text, Style: decodeStyle(rawStyle), HasStyle: hasStyle, Math: isMath,
			Invalid: strict && (!matchKeys(run, keys) || !isString)}
	}
	return out
}

func decodeStyle(raw any) *stylemodel.Style {
	if style, ok := raw.(*stylemodel.Style); ok {
		return style
	}
	record, _ := raw.(map[string]any)
	style, ok := stylemodel.DecodeStyle(record)
	if !ok {
		return nil
	}
	return &style
}

func decorationToMap(dec Decoration) map[string]any {
	m := map[string]any{
		"id": dec.ID, "page": dec.Page, "source": dec.Source,
		"candidate": dec.Candidate, "glyphs": dec.Glyphs, "text": dec.Text,
	}
	if dec.HasRuns {
		runs := make([]any, len(dec.Runs))
		for index, r := range dec.Runs {
			entry := map[string]any{"text": r.Text}
			if r.Math {
				entry["math"] = true
			} else if r.HasStyle {
				entry["style"] = nil
				if r.Style != nil {
					entry["style"] = stylemodel.StyleToMap(*r.Style)
				}
			}
			runs[index] = entry
		}
		m["runs"] = runs
	}
	addNoticeMedia(m, dec)
	return m
}

func decodeExternalLinks(value any) ([]ExternalLink, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, failError("Invalid external-link inventory")
	}
	out := make([]ExternalLink, len(list))
	for index, item := range list {
		link, isMap := item.(map[string]any)
		if !isMap {
			out[index] = ExternalLink{Invalid: true}
			continue
		}
		mathVal, isMath := link["math_node"]
		extra := []string{"block", "span", "start"}
		if _, hasCell := link["cell"]; hasCell {
			extra = []string{"block", "cell", "span", "start"}
		}
		if isMath {
			extra = []string{"math_node"}
		}
		text, isStr := link["text"].(string)
		id, _ := link["id"].(string)
		href, _ := link["href"].(string)
		invalid := !matchKeys(link, append([]string{"href", "id", "text"}, extra...)) || !isStr
		el := ExternalLink{ID: id, Href: href, Text: text, Invalid: invalid}
		if isMath {
			el.MathNode, _ = mathVal.(string)
			el.HasMathNode = true
		} else {
			el.Block, _ = link["block"].(string)
			if cellVal, hasCell := link["cell"]; hasCell {
				el.HasCell = true
				el.CellNil = cellVal == nil
				el.Cell, _ = cellVal.(string)
			}
			spanVal, spanOK := link["span"].(int64)
			startVal, startOK := link["start"].(int64)
			el.Span, el.Start, el.HasStart = spanVal, startVal, startOK
			el.InvalidPos = !spanOK || !startOK
		}
		out[index] = el
	}
	return out, nil
}

func externalLinkToMap(link ExternalLink) map[string]any {
	m := map[string]any{"id": link.ID, "href": link.Href, "text": link.Text}
	if link.HasMathNode {
		m["math_node"] = link.MathNode
		return m
	}
	m["block"] = link.Block
	if link.HasCell {
		if link.CellNil {
			m["cell"] = nil
		} else {
			m["cell"] = link.Cell
		}
	}
	m["span"] = link.Span
	m["start"] = link.Start
	return m
}

// NormalizeProducedDecorations copies the rows and runs, keeping the fields written by the encoder.
func NormalizeProducedDecorations(rows []Decoration) []Decoration {
	out := slices.Clone(rows)
	for i := range out {
		row := &out[i]
		row.Invalid = false
		if !row.HasRuns {
			row.Runs = nil
			continue
		}
		row.Runs = slices.Clone(row.Runs)
		for j := range row.Runs {
			run := &row.Runs[j]
			run.Invalid = false
			run.HasStyle = run.HasStyle && !run.Math
			if !run.HasStyle {
				run.Style = nil
			}
		}
	}
	return out
}

func producedLinks(links []ExternalLink) []ExternalLink {
	out := slices.Clone(links)
	for i, link := range out {
		if link.HasMathNode {
			out[i] = ExternalLink{ID: link.ID, Href: link.Href, Text: link.Text, HasMathNode: true, MathNode: link.MathNode}
			continue
		}
		link.Invalid, link.InvalidPos, link.HasStart = false, false, true
		link.MathNode = ""
		if !link.HasCell {
			link.CellNil = false
		}
		if !link.HasCell || link.CellNil {
			link.Cell = ""
		}
		out[i] = link
	}
	return out
}

func stringsToAny(list []string) []any {
	out := make([]any, len(list))
	for index, item := range list {
		out[index] = item
	}
	return out
}
