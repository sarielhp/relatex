package figdesc

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/fold"
)

const subcaptionLimit = 300

// Panel is where a picture sits among the pictures of its figure environment (decision 133).
type Panel struct {
	InFigure        bool
	Index, Count    int
	Column, RowSize int
	Subcaption      string
	RowText         string
}

var panelMark = regexp.MustCompile(`(?:^|\s)\(?([a-z]|[ivx]{1,4})\)\s`)

type pictureGroup struct {
	spanIDs []string
	text    string
}

func (r *contextReader) panel(block, spanID string) Panel {
	float := r.enclosing(block, "figure_float")
	if float == "" {
		return Panel{}
	}
	groups := r.pictureGroups(float, block)
	result := Panel{InFigure: true}
	for _, group := range groups {
		result.Count += len(group.spanIDs)
	}
	index := 0
	for _, group := range groups {
		for column, otherID := range group.spanIDs {
			index++
			if otherID != spanID {
				continue
			}
			result.Index, result.Column, result.RowSize = index, column+1, len(group.spanIDs)
			result.Subcaption = groupPart(group.text, column, len(group.spanIDs))
			if result.Subcaption == "" {
				result.RowText = clipTo(group.text, subcaptionLimit)
			}
		}
	}
	return result
}

func (r *contextReader) pictureGroups(float, block string) []pictureGroup {
	caption, inside := r.pictureScope(float, block)
	captioned := map[string]bool{}
	if caption != "" {
		captioned = r.descendants(caption)
	}
	groups := []pictureGroup{}
	open := false
	for _, id := range r.order {
		if !inside[id] || captioned[id] {
			continue
		}
		if runs, ok := r.panelCells[id]; ok {
			for _, run := range runs {
				spans, text := r.blockPictures(run)
				if len(spans) > 0 {
					groups = append(groups, pictureGroup{spanIDs: spans, text: text})
				}
			}
			open = false
			continue
		}
		spans, text := r.blockPictures(r.nodes[id].Content)
		if len(spans) > 0 {
			groups = append(groups, pictureGroup{spanIDs: spans, text: text})
			open = text == ""
			continue
		}
		if open && r.nodes[id].Type == "paragraph" {
			groups[len(groups)-1].text = r.text(id)
		}
		open = false
	}
	return groups
}

func (r *contextReader) blockPictures(content []DocSpan) ([]string, string) {
	spans := []string{}
	var text strings.Builder
	for _, span := range content {
		if span.Type == "image" && span.Image != nil {
			if !span.Image.ExternalLink {
				spans = append(spans, span.Image.ID)
			}
			continue
		}
		text.WriteString(string(r.rawSpan(span)))
	}
	return spans, strings.TrimSpace(fold.SqueezeASCIISpace(text.String(), " "))
}

func groupPart(text string, column, size int) string {
	if size == 1 {
		return clipTo(text, subcaptionLimit)
	}
	marks := panelMark.FindAllStringIndex(text, -1)
	if len(marks) != size {
		return ""
	}
	end := len(text)
	if column+1 < size {
		end = marks[column+1][0]
	}
	return clipTo(strings.TrimSpace(text[marks[column][0]:end]), subcaptionLimit)
}

// Describe is the panel as the describer's prompt states it.
func (p Panel) Describe() string {
	switch {
	case !p.InFigure:
		return "not in a figure environment; nothing is known about panels."
	case p.Count <= 1:
		return "the only picture of its figure (it may still hold several panels of its own)."
	}
	var out strings.Builder
	out.WriteString("picture " + strconv.Itoa(p.Index) + " of " + strconv.Itoa(p.Count) + " of its figure, in reading order")
	if p.RowSize > 1 {
		out.WriteString("; picture " + strconv.Itoa(p.Column) + " of " + strconv.Itoa(p.RowSize) + " set in one paragraph (normally side by side, left to right)")
	}
	if p.Subcaption != "" {
		out.WriteString("; the text printed with it in the figure: \"" + p.Subcaption + "\".")
		return out.String()
	}
	if p.RowText != "" {
		out.WriteString("; the text printed with its group of pictures: \"" + p.RowText + "\".")
		return out.String()
	}
	out.WriteString("; the figure prints no subcaption for it, so which of the caption's panels it is, is not known.")
	return out.String()
}
