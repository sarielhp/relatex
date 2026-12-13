package papersource

import (
	"fmt"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/assets"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/contrast"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/paintmodel"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/pdfpaint"
	"github.com/sarielhp/relatex/internal/reading"
	"github.com/sarielhp/relatex/internal/sourcefonts"
)

func (s *Source) prepareMediaAssets(report reading.ReportRecord) (assets.Crops, *mediamodel.Inventory, error) {
	pdf, err := s.pdf()
	if err != nil {
		return assets.Crops{}, nil, err
	}
	crops, err := assets.ReadCrops(report.Map(), pdf, s.diagnostics)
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

// captureTablePaint degrades refused paint evidence to the document's grid.
func (s *Source) captureTablePaint(report reading.ReportRecord, document *paperdoc.Document) error {
	// Small-caps math text is marked here, before the document is checked, so the marking
	// (the smallcaps class on the mtext) is validated and exported with the MathML.
	if err := s.markSmallCapsMath(document); err != nil {
		return err
	}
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

// captureSourceFontRecords reads the source-font records of the collector stream and captures them
// (the periphery side of the reconcile, so the kernel file imports no sourcefonts).
func (s *Source) captureSourceFontRecords(records []map[string]any, document *paperdoc.Document) error {
	return s.captureSourceFonts(sourcefonts.ReadSources(records), document)
}

// recordInkAdjustments: a text colour too faint on the light page is shown with the smallest
// lightness change that reads, and the document records each one (plan accessibility §7.4
// decision 1), so the paint checks accept exactly those.
func (s *Source) recordInkAdjustments(document *paperdoc.Document) {
	adjustments := contrast.ReadAdjustments(document)
	if len(adjustments) == 0 {
		return
	}
	setDocumentExtra(document, contrast.Field, adjustments.Map())
	count := int64(len(adjustments))
	s.diagnostics.Add("color.low_contrast", fmt.Sprintf("%d text colors read below 4.5:1 on the light page or on their fills; "+
		"shown with the smallest lightness change that reads (recorded in ink_adjustments)", count), count)
}

// captureSourceFonts keeps text paint when only the source fonts fail (decision 113).
func (s *Source) captureSourceFonts(sources sourcefonts.SourceRecords, document *paperdoc.Document) error {
	directory, err := s.readTextPaint(document)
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
	s.textPaintDir = &directory
	fonts, err := s.readSourceFonts(sources, document)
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

func (s *Source) readTextPaint(document *paperdoc.Document) (string, error) {
	pdf, err := s.pdf()
	if err != nil {
		return "", err
	}
	paint, directory, err := pdfpaint.ReadTextPaint(pdf, paintmodel.PDFMedia(document.Map()))
	if err != nil {
		return "", err
	}
	setDocumentExtra(document, "text_paint", paint.Map())
	return directory, nil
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
