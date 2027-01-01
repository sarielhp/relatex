package papersource

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/sarielhp/relatex/internal/assets"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/paintmodel"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pdfpaint"
	"github.com/sarielhp/relatex/internal/reading"
	"github.com/sarielhp/relatex/internal/sourcefonts"
	"github.com/sarielhp/relatex/internal/stylemodel"
)

func (s *Source) prepareMediaAssets(report reading.ReportRecord) (assets.Crops, *mediamodel.Inventory, error) {
	pdf, err := s.pdf()
	if err != nil {
		return assets.Crops{}, nil, err
	}
	crops, err := assets.ReadCrops(report.Map(), pdf, s.pageGlyphs, s.diagnostics)
	if err != nil {
		return assets.Crops{}, nil, err
	}
	inventory, err := assets.ReadInventory(report.Map(), func(name string) ([]byte, error) {
		if data, ok := crops.Files[name]; ok {
			return data, nil
		}
		return s.readArtifact(fmt.Sprintf("%s/working/%s", s.adapter, name))
	})
	return crops, inventory, err
}

func bindTablePaint(root, pdf string, report reading.ReportRecord, document *paperdoc.Document) (string, error) {
	tables, err := pdfpaint.ReadTables(root, report.Map(), document.Map())
	if err != nil {
		return "", err
	}
	capture, err := pdfpaint.CaptureTableEntries(pdf, tables)
	if err != nil {
		return "", err
	}
	if capture.Proof != nil {
		record, err := capture.Proof.Map()
		if err != nil {
			return "", err
		}
		setDocumentExtra(document, "table_paint", record)
	}
	return capture.Directory, nil
}

// keepFormerFormulas records the formulas an earlier export wrote otherwise, for the author's stored meanings.
func keepFormerFormulas(document *paperdoc.Document) {
	formers := map[string]string{}
	for id, node := range document.Nodes {
		if node != nil && node.MathMLFormer != "" {
			formers[id] = node.MathMLFormer
		}
	}
	if len(formers) > 0 {
		setDocumentStringMap(document, "math_former", formers)
	}
}

// captureTablePaint degrades refused paint evidence to the document's grid.
func (s *Source) captureTablePaint(report reading.ReportRecord, document *paperdoc.Document) error {
	// Small-caps math text is marked here, before the document is checked, so the marking
	// (the smallcaps class on the mtext) is validated and exported with the MathML.
	if err := s.markSmallCapsMath(document); err != nil {
		return err
	}
	if err := s.markTurnedSigns(document); err != nil {
		return err
	}
	if err := s.markStrikes(document); err != nil {
		return err
	}
	if err := s.markArrayRows(document); err != nil {
		return err
	}
	if err := s.markFormulaSizes(document); err != nil {
		return err
	}
	if err := s.markAccentWidths(document); err != nil {
		return err
	}
	if err := s.recordPicturePlaces(document); err != nil {
		return err
	}
	rereadRowLabels(document)
	keepFormerFormulas(document)
	s.declareCoveredFills(document)
	pdf, err := s.pdf()
	if err != nil {
		return s.degradeTablePaint(document, err)
	}
	directory, err := bindTablePaint(s.Root, pdf, report, document)
	if err != nil {
		return s.degradeTablePaint(document, err)
	}
	if directory != "" {
		s.tablePaintDir = &directory
	}
	return nil
}

func (s *Source) degradeTablePaint(document *paperdoc.Document, err error) error {
	message, degraded := degradationMessage(err)
	if !degraded {
		return err
	}
	deleteDocumentExtra(document, "table_paint")
	s.diagnostics.Add("table.paint_unverified", fmt.Sprintf("table layout not verified against the PDF; rendered from its grid (%s)", message), nil)
	return nil
}

// recordInkAdjustments: a text colour too faint on the light page is shown with the smallest
// lightness change that reads, and the document records each one (plan accessibility §7.4
// decision 1), so the paint checks accept exactly those.
func (s *Source) recordInkAdjustments(document *paperdoc.Document) {
	s.oneInkPerWord(document)
	adjustments := contrast.ReadAdjustments(document)
	if len(adjustments) == 0 {
		return
	}
	setDocumentExtra(document, contrast.Field, adjustments.Map())
	count := int64(len(adjustments))
	s.diagnostics.Add("color.low_contrast", fmt.Sprintf("%d text colors read below 4.5:1 on the light page or on their fills; "+
		"shown with the smallest lightness change that reads (recorded in ink_adjustments)", count), count)
}

// keepPaintedMathColors drops a formula colour in which the PDF paints no glyph (a coloured rule alone): the document's
// colours are the PDF's inks, which the paint checks compare.
func (s *Source) keepPaintedMathColors(document *paperdoc.Document, inks []string) {
	count := int64(0)
	for _, node := range document.Nodes {
		if node != nil && node.KeepMathColors(func(color string) bool { return slices.Contains(inks, color) }) {
			count++
		}
	}
	if count > 0 {
		s.diagnostics.Add("math.color_unpainted", fmt.Sprintf("%d formulas have a colour the PDF paints no character in; "+
			"those parts are shown in the text's colour", count), count)
	}
}

// oneInkPerWord makes black the words and numbers of a formula in several colours that the page writes as one.
func (s *Source) oneInkPerWord(document *paperdoc.Document) {
	base, count := stylemodel.BaseSize(document.Map()), int64(0)
	for _, node := range document.Nodes {
		if node == nil || node.MathML == nil || len(node.MathColors) == 0 {
			continue
		}
		inks, mixed := s.areas.WordInks(*node.MathML, node.MathColors, base)
		if mixed {
			node.MathColors, count = nil, count+1
			if len(inks) > 0 {
				node.MathColors = inks
			}
		}
	}
	if count > 0 {
		s.diagnostics.Add("math.color_unread", fmt.Sprintf("%d formulas have a word or number in several colours; "+
			"it is shown in the text's colour", count), count)
	}
}

// captureSourceFontRecords keeps text paint when only the source fonts fail (decision 113).
func (s *Source) captureSourceFontRecords(records []map[string]any, document *paperdoc.Document) error {
	paint, err := s.readTextPaint(document)
	if err != nil {
		message, degraded := degradationMessage(err)
		if !degraded {
			return err
		}
		deleteDocumentExtra(document, "text_paint")
		s.textPaintDir = nil
		s.sourceFontsDir = nil
		s.diagnostics.Add("text.paint_unverified", fmt.Sprintf("text colours not read from the PDF; source fonts not linked (%s)", message), nil)
		return nil
	}
	command.Trace("reconcile: text paint")
	s.bindWhiteFormulas(records, document, s.glyphMap(), paint.LeadingWhite)
	if err = s.lowerScripts(document); err != nil {
		return err
	}
	if err = s.markPanels(records, document, paint.PagePanels); err != nil {
		return err
	}
	fonts, err := s.readSourceFonts(sourcefonts.ReadSources(records), document)
	if err != nil {
		message, degraded := degradationMessage(err)
		if !degraded {
			return err
		}
		deleteDocumentExtra(document, "fonts")
		s.fontsUnavailable(message)
		return nil
	}
	s.sourceFontsDir = &fonts.Directory
	if fonts.Fonts != nil {
		setDocumentExtra(document, "fonts", fonts.Fonts.Map())
	}
	return nil
}

func (s *Source) readTextPaint(document *paperdoc.Document) (pdfpaint.TextPaintProof, error) {
	pdf, err := s.pdf()
	if err != nil {
		return pdfpaint.TextPaintProof{}, err
	}
	paint, directory, err := pdfpaint.ReadTextPaint(pdf, paintmodel.PDFMedia(document.Map()))
	if err != nil {
		return pdfpaint.TextPaintProof{}, err
	}
	s.textPaintDir = &directory
	if err := s.colorStrikes(document, paint.LineInks); err != nil {
		return pdfpaint.TextPaintProof{}, err
	}
	if err := s.markPrintedRules(document, paint.PageRules); err != nil {
		return pdfpaint.TextPaintProof{}, err
	}
	s.keepPaintedMathColors(document, paint.Inks)
	setDocumentExtra(document, "text_paint", paint.Map())
	hideWhiteParts(document, paint.UnreadGrounds)
	return paint, nil
}

func (s *Source) readSourceFonts(sources sourcefonts.SourceRecords, document *paperdoc.Document) (sourcefonts.Evidence, error) {
	pdf, err := s.pdf()
	if err != nil {
		return sourcefonts.Evidence{}, err
	}
	// LaTeX resolves fontspec's relative paths from its working directory.
	working := filepath.Join(s.directory, s.adapter, "working")
	return sourcefonts.CaptureSources(pdf, document.Map(), sources, working, s.Root)
}
