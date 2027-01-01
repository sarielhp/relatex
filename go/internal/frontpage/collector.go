package frontpage

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/stagefail"
)

// DecorationEvidence is the collector evidence used to bind retained page decorations.
type DecorationEvidence struct {
	Glyphs     []DecorationGlyph
	Candidates []DecorationCandidate
	Fonts      []FontDeclaration
	items      map[itemPlace]itemLink
}

// DecodeDecorationEvidence decodes the decoration fields from the collector's JSON records.
func DecodeDecorationEvidence(records []map[string]any) (DecorationEvidence, error) {
	var evidence DecorationEvidence
	items, err := decodeItemLinks(records)
	if err != nil {
		return DecorationEvidence{}, err
	}
	evidence.items = items
	for _, row := range records {
		if row["code"] == "excluded_page_decoration" {
			evidence.Glyphs = append(evidence.Glyphs, decodeDecorationGlyph(row))
		}
		switch row["kind"] {
		case "candidate":
			id, err := recordInteger(row, "candidate")
			if err != nil {
				return DecorationEvidence{}, err
			}
			text, hasText := row["text"].(string)
			glyphs, hasGlyphs := row["glyphs"].(int64)
			evidence.Candidates = append(evidence.Candidates, DecorationCandidate{
				Candidate: id, Text: text, HasText: hasText, Glyphs: glyphs, HasGlyphs: hasGlyphs,
			})
		case "font":
			if row["type"] != "declared" {
				continue
			}
			font, err := decodeFontDeclaration(row)
			if err != nil {
				return DecorationEvidence{}, err
			}
			evidence.Fonts = append(evidence.Fonts, font)
		}
	}
	return evidence, nil
}

func decodeFontDeclaration(row map[string]any) (FontDeclaration, error) {
	font, err := recordInteger(row, "font")
	if err != nil {
		return FontDeclaration{}, err
	}
	seq, err := recordInteger(row, "seq")
	return FontDeclaration{Font: font, Seq: seq}, err
}

func recordInteger(row map[string]any, key string) (int64, error) {
	raw, present := row[key]
	if !present {
		return 0, stagefail.Failure{Message: fmt.Sprintf("key not found: %q", key), Lookup: true}
	}
	value, ok := raw.(int64)
	if !ok {
		return 0, stagefail.Failure{Message: fmt.Sprintf("expected an integer, got %T", raw)}
	}
	return value, nil
}

func decodeDecorationGlyph(row map[string]any) DecorationGlyph {
	_, hasChar := row["char"]
	text, hasText := row["text"].(string)
	candidate, hasCandidate := row["candidate"].(int64)
	position, hasPosition := row["position"].(int64)
	page, _ := row["page"].(int64)
	seq, _ := row["seq"].(int64)
	style, hasStyle := row["style"]
	styleID, styleIsInt := style.(int64)
	isMath, _ := row["math"].(bool)
	owner, _ := row["owner"].(int64)
	slot, _ := row["slot"].(int64)
	return DecorationGlyph{
		Owner: owner, Slot: slot,
		Seq: seq, Page: page, Candidate: candidate, Position: position, Source: stringField(row, "source"), Text: text,
		StyleID: styleID, HasStyle: hasStyle, StyleIsInt: styleIsInt, Math: isMath,
		HasChar: hasChar, HasText: hasText, HasCandidate: hasCandidate, HasPosition: hasPosition,
	}
}

// ReadDecorations binds the owned glyphs, opening the text style catalog only for styled decorations.
func ReadDecorations(evidence DecorationEvidence, inputSHA256 string, catalog func() (TypedStyles, error)) (_ []Decoration, _ int, err error) {
	defer stagefail.Recover(&err)
	kept, dropped := decorationRows(evidence.Glyphs)
	rows, err := decorationsOf(inputSHA256, evidence.Candidates, evidence.Fonts, kept, evidence.items, catalog)
	return rows, len(dropped), err
}
