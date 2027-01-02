// Package papersource is the Go port of Relatex::PaperSource: a completed, immutable
// sandboxed probe reinspected into the paper document. Saved success flags are not
// qualification inputs; historical producer and current consumer stay distinct.
package papersource

import (
	"fmt"
	"os"

	"github.com/sarielhp/relatex/internal/assets"
	"github.com/sarielhp/relatex/internal/authorhints"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/printtree"
	"github.com/sarielhp/relatex/internal/reading"
	"github.com/sarielhp/relatex/internal/schema"
)

// Source is one probe being reinspected.
type Source struct {
	Root        string // the repository root (schemas, profiles, consumer files)
	directory   string
	sourceFonts bool
	authorMath  bool
	engine      string
	diagnostics *diagnostics.Diagnostics

	manifestBytes []byte
	manifest      map[string]string
	selected      SelectedPaper
	report        ProbeReport
	adapter       string
	main          string
	declaredTitle string // the title role's words, set even when no front matter is typed
	job           string
	hints         authorhints.Reader
	areas         reading.Areas
	inputSHA      string
	stages        map[string][]PassStage
	producer      any

	streamPath     string
	pageCountProof *PageCountProof
	inspectionSHA  string
	tablePaintDir  *string
	sourceFontsDir *string
	textPaintDir   *string
	// blockPages is the first page of each reading block, by inspection key (chapterpages.go).
	blockPages map[string]int64
	// pageSets are the pages of each reading block and pageLabels the printed page numbers (pagelist.go).
	pageSets     map[string][]int64
	pageLabels   map[int64]string
	tabbingLines map[reading.SlotKey]bool // the flow items that start a tabbing line (tabbing.go)
	minipages    map[int64]int64          // the innermost minipage of each flow owner (lateframes.go)
	frameStarts  map[string]frameStart    // where frames begin, by the paragraph with their last rules (framestarts.go)
	itemLabels   map[int64]string         // the labels of the list items (itemlabels.go)
	// slotBlocks and retention bind the glyph map to the document (glyphowners.go).
	slotBlocks map[reading.SlotKey]string
	// flowBlocks: the same after joins, for the document provenance (flowprovenance.go).
	flowBlocks map[reading.SlotKey]string
	retention  []MathOccurrence
	// ownerHints are what the glyph owners read of the records beside the reading (glyphowners.go).
	ownerHints ownerHints
	// leads: the first occurrence of the multline display each continuing occurrence belongs to
	// (the reading's math_continuations), whose node owns its glyphs.
	leads map[string]string
	// pictures are the drawn pictures cropped from the PDF, by file name (glyphowners.go).
	pictures map[string][]assets.DrawnPicture
	// crops are those pictures' cropped PDFs, by reading file name (decision 137).
	crops map[string][]byte
}

// Options are PaperSource.new's keywords: source_fonts:, author_math:, engine: and hints:.
type Options struct {
	SourceFonts, AuthorMath bool
	Engine                  string
	// Hints reads the author's hint files (decision 122); nil keeps no speech hints.
	Hints authorhints.Reader
	// Areas are the construct areas plugged into the reading and the document (go/internal/pipeline/areas.go).
	Areas reading.Areas
}

func (s *Source) pdf() (string, error) {
	return s.artifactPath(fmt.Sprintf("%s/output/%s.pdf", s.adapter, s.job))
}

// Document builds the typed export document model from the stage's evidence.
func (s *Source) Document() (*paperdoc.Document, error) {
	// Assembly replaces inspection fields and appends diagnostics. Publish both
	// only after the document and the evidence have passed their final checks.
	draft := *s
	if s.diagnostics != nil {
		diags := *s.diagnostics
		draft.diagnostics = &diags
	}
	document, err := draft.readDocument()
	if err != nil {
		return nil, evidenceError("Incomplete paper export evidence: ", err)
	}
	if s.diagnostics != nil {
		*s.diagnostics = *draft.diagnostics
		draft.diagnostics = s.diagnostics
	}
	*s = draft
	return document, nil
}

func (s *Source) readDocument() (_ *paperdoc.Document, err error) {
	// Diagnostics and document assembly still use stagefail at dependency boundaries.
	defer schema.Recover(&err)
	if verifyErr := s.verifyArtifacts(); verifyErr != nil {
		return nil, verifyErr
	}
	if s.diagnostics == nil {
		diags, diagErr := newStageDiagnostics(s.Root)
		if diagErr != nil {
			return nil, diagErr
		}
		s.diagnostics = diags
	}
	s.recordCompatibility()
	stages := s.stages[s.adapter]
	pass := len(stages)
	s.streamPath = fmt.Sprintf("%s/output/pass-%d.jsonl", s.adapter, pass)
	tree, err := s.printTree()
	if err != nil {
		return nil, err
	}
	inspect, err := s.loadAndInspectStream(stages[pass-1], pass, tree, s.glyphMap())
	if err != nil {
		return nil, err
	}
	document, err := s.assembleDocument(inspect, inspect.Tree)
	if err != nil {
		return nil, err
	}
	if err := s.verifyArtifacts(); err != nil {
		return nil, err
	}
	return document, nil
}

func (s *Source) assembleDocument(inspect *StreamInspection, tree []printtree.Entity) (*paperdoc.Document, error) {
	s.slotBlocks, s.flowBlocks, s.retention = inspect.SlotBlocks, inspect.FlowBlocks, inspect.Occurrences
	s.ownerHints = readOwnerHints(inspect.OwnerStream)
	command.Trace("reconcile: inspected")
	s.inspectionSHA = inspect.InspectionSHA
	s.leads = continuationLeads(inspect.Reading)
	s.blockPages = firstPages(inspect.Reading)
	s.pageSets, s.pageLabels = blockPageSets(inspect.Reading), printedLabels(inspect.PageLabels)
	s.addPrintedShadow(inspect.Shadows)
	crops, inventory, err := s.prepareMediaAssets(inspect.record.reading)
	if err != nil {
		return nil, err
	}
	s.pictures, s.crops = crops.Pictures, crops.Files
	command.Trace("reconcile: assets")
	hints, err := s.authorHints()
	if err != nil {
		return nil, err
	}
	floats := s.areas.ReadFloats(tree, inspect.contextBoxes)
	id := s.selected.ID
	document, err := paperdoc.BuildFromInspection(inspect.record.Map(), paperdoc.BuildInput{
		Root:     s.Root,
		Identity: paperdoc.Identity{ID: &id, InputSHA256: s.inputSHA},
		Assets:   inventory, Floats: floats, Diagnostics: s.diagnostics, Hints: hints,
	})
	if err != nil {
		return nil, err
	}
	places := trimLineStarts(document) // before the links, which count the letters of a text from its start
	s.addFlowProvenance(document, inspect.Reading, tree)
	if err := s.alignParagraphs(document); err != nil { // before the links too: it sets line breaks
		return nil, err
	}
	command.Trace("reconcile: document built")
	if s.adapter == "external" {
		if err := s.projectFrontmatter(inspect, document); err != nil {
			return nil, err
		}
	}
	if s.authorMath && s.adapter == "external" {
		if err := s.authorMathSource(inspect.record, document); err != nil {
			return nil, err
		}
	}
	command.Trace("reconcile: author math")
	if err := s.formulaTeX(document); err != nil {
		return nil, err
	}
	command.Trace("reconcile: formula TeX")
	s.addSpeechHints(document, hints)
	s.addColourAttestations(document, hints)
	s.frameTabbing(document)
	s.frameLists(document)
	s.quoteBlocks(document)
	if err := s.captureTablePaint(inspect.record.reading, document); err != nil {
		return nil, err
	}
	command.Trace("reconcile: table paint")
	if s.sourceFonts {
		if err := s.captureSourceFontRecords(inspect.records, document); err != nil {
			return nil, err
		}
	}
	command.Trace("reconcile: fonts")
	// Pictures drawn by TeX show their labels as text in the document's fonts (decision 137), and a citation or reference inside one keeps its link in its SVG.
	if err := assets.AddPictureText(s.Root, document.Map(), s.crops, s.pictures, s.printedLinks(document, inspect.LabelAnchors), s.diagnostics); err != nil {
		return nil, err
	}
	command.Trace("reconcile: picture text")
	// Without a typed title, the page names itself from the ordinary PDF's own title (author, 2026-12-20).
	s.recordPDFTitle(document)
	s.recordInferred(document)
	command.Trace("reconcile: page title")
	s.recordInkAdjustments(document)
	followSpans(document, places)
	s.recordItemLabels(document)
	if err := paperdoc.Check(document, s.Root); err != nil {
		return nil, err
	}
	command.Trace("reconcile: validated")
	return document, nil
}

// DefaultEngine is Relatex.default_engine: RELATEX_ENGINE, else the lualatex the configuration's
// "tools" section names, else the TeX Live tree's lualatex.
func DefaultEngine() string {
	if engine := os.Getenv("RELATEX_ENGINE"); engine != "" {
		return engine
	}
	if engine := command.ConfiguredTool("lualatex"); engine != "" {
		return engine
	}
	engine := command.TeXLiveBin("lualatex")
	if command.IsExecutable(engine) {
		return engine
	}
	return "lualatex"
}

// fontsUnavailable: the document links no source font; the browser's fonts substitute.
func (s *Source) fontsUnavailable(message string) {
	s.sourceFontsDir = nil
	s.diagnostics.Add("fonts.source_unavailable", fmt.Sprintf("source fonts not linked; browser fonts substitute (%s)", message), nil)
}

// recordInkAdjustments: a text colour too faint on the light page is shown with the smallest
// lightness change that reads, and the document records each one (plan accessibility §7.4
// decision 1), so the paint checks accept exactly those.
