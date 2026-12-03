package frontmatter

import "strings"

func symbolNotes(flows []FlowCandidate, owners map[int64][]FlowItem, sizes printing, shadow RoleFront) []titleNote {
	carried := map[string]bool{}
	for _, author := range shadow.Authors {
		for _, mark := range author.Marks {
			carried[mark] = true
		}
	}
	var notes []titleNote
	seen := map[string]bool{}
	for _, flow := range flows {
		if flow.Group != "paragraph" || flow.Role == "footnote" {
			continue
		}
		parts := markedParts(owners[flow.Owner], sizes, carried)
		var others []string
		for _, part := range parts {
			if _, emails := extractEmails(part.text); len(emails) == 0 && part.label != "" {
				others = append(others, squeeze(part.text))
			}
		}
		for _, part := range parts {
			note, ok := symbolNote(part, seen)
			if !ok {
				continue
			}
			if note.prose {
				note.others = others
			}
			note.declare = note.alone && flow.Entity == 0
			notes = append(notes, note)
		}
	}
	return notes
}

func symbolNote(part markedPart, seen map[string]bool) (titleNote, bool) {
	text := squeeze(part.text)
	left, emails := extractEmails(text)
	if len(emails) == 0 || !noteSymbolLabel.MatchString(part.label) && part.label != "" ||
		part.label == "" && strings.Trim(left, " ,;.:") != "" || seen[part.label+text] {
		return titleNote{}, false
	}
	seen[part.label+text] = true
	return titleNote{label: part.label, text: text, linked: part.label != "", alone: part.label == "", prose: part.label != ""}, true
}

func proseTexts(note titleNote) []string {
	var texts []string
	for _, piece := range printedEmail.Split(note.text, -1) {
		piece = strings.Trim(piece, " ,;.:")
		if strings.Trim(printedEmailLabel.ReplaceAllString(piece, ""), " ,;.:") == "" {
			continue
		}
		texts = append(texts, piece)
	}
	return append(texts, note.others...)
}

type markedPart struct {
	label, text string
}

func markedParts(items []FlowItem, sizes printing, carried map[string]bool) []markedPart {
	label, start := openingMark(items, sizes)
	if label == "" {
		label, start = openingSymbol(items, sizes)
		if label == "" {
			return []markedPart{{text: spacedText(items, 1, int64(len(items)))}}
		}
	}
	if !carried[label] {
		return nil
	}
	var parts []markedPart
	var text strings.Builder
	flush := func() {
		parts = append(parts, markedPart{label: label, text: text.String()})
		text.Reset()
	}
	for slot := start; slot <= int64(len(items)); slot++ {
		item := items[slot-1]
		switch item.Type {
		case "text":
			text.WriteString(item.Space + item.Text)
		case "math":
			mark := sizes.markText(item)
			if prev := items[slot-2]; prev.Type == "math" && prev.HasFormula && item.HasFormula && prev.Formula == item.Formula {
				continue
			}
			if carried[mark] {
				flush()
				label = mark
				continue
			}
			if mark != "?" {
				text.WriteString(item.Space + mark)
			}
		}
	}
	flush()
	return parts
}

func openingMark(items []FlowItem, sizes printing) (string, int64) {
	if len(items) < 2 {
		return "", 0
	}
	first := items[0]
	if first.Type != "math" {
		return "", 0
	}
	label := sizes.markText(first)
	if label == "?" {
		return "", 0
	}
	start := int64(2)
	for start <= int64(len(items)) && items[start-1].HasFormula && first.HasFormula && items[start-1].Formula == first.Formula {
		start++
	}
	return label, start
}

func openingSymbol(items []FlowItem, sizes printing) (string, int64) {
	if len(items) < 2 {
		return "", 0
	}
	first := items[0]
	var label string
	switch first.Type {
	case "math":
		label = sizes.markText(first)
	case "text":
		label = first.Text
	}
	label = strings.TrimSpace(label)
	if !noteSymbolLabel.MatchString(label) {
		return "", 0
	}
	start := int64(2)
	for start <= int64(len(items)) && first.Type == "math" && items[start-1].HasFormula && first.HasFormula && items[start-1].Formula == first.Formula {
		start++
	}
	return label, start
}
