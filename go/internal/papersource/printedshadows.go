package papersource

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func collectPrintedShadows(input *reading.StreamInput, report reading.ReportRecord) ([]PrintedShadowReport, error) {
	if !input.Header.Printed01 {
		return nil, nil
	}
	blocks, err := report.Blocks()
	if err != nil {
		return nil, err
	}
	var out []PrintedShadowReport
	if shadow, ok := reading.ShadowLabelNumbersTyped(true, input.Labels); ok {
		out = append(out, PrintedShadowReport{Message: shadow.Message()})
	}
	if shadow, ok := reading.ShadowNoteMarksTyped(true, input.Diagnostics); ok {
		out = append(out, PrintedShadowReport{Message: shadow.Message()})
	}
	if shadow, ok := reading.ShadowCitationsTyped(true, input.Diagnostics); ok {
		out = append(out, PrintedShadowReport{Message: shadow.Message()})
	}
	if shadow, ok := reading.ShadowCaptionHeadsTyped(true, input.Diagnostics, blocks, paperdoc.CaptionHead); ok {
		out = append(out, PrintedShadowReport{Message: shadow.Message(), Code: "collector.printed_caption_head", Disagreements: shadow.Disagreements})
	}
	if shadow, ok := reading.ShadowTheoremHeadsTyped(input, blocks, paperdoc.TheoremHead); ok {
		out = append(out, PrintedShadowReport{Message: shadow.Message(), Code: "collector.printed_theorem_head", Disagreements: shadow.Disagreements})
	}
	if shadow, ok := reading.ShadowHeadingNumbersTyped(input, blocks, paperdoc.ChapterNumber); ok {
		out = append(out, PrintedShadowReport{Message: shadow.Message(), Code: "collector.printed_heading_number", Disagreements: shadow.Disagreements})
	}
	if shadow, ok := reading.ShadowPageNumbersTyped(input); ok {
		out = append(out, PrintedShadowReport{Message: shadow.Message(), Code: "collector.printed_page_number", Disagreements: shadow.Disagreements})
	}
	return out, nil
}
