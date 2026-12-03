// Package papersource is the Go port of Relatex::PaperSource: a completed, immutable
// sandboxed probe reinspected into the paper document. Saved success flags are not
// qualification inputs; historical producer and current consumer stay distinct.
package papersource

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
	pageSets   map[string][]int64
	pageLabels map[int64]string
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

// packageSubstitutes are the compatibility shims that stand in for a package TeX Live lacks, with what the
// warning says (decision 194).
var packageSubstitutes = map[string]string{
	"psfig":    "psfig.sty is not in TeX Live: \\psfig is epsfig's \\includegraphics substitute",
	"ltexpprt": "ltexpprt.sty (the LaTeX 2.09 SIAM proceedings style) is not in TeX Live: taken as loaded, the class's page layout stands",
}

// recordIpeGraphics reports each .ipe graphic the engine did not leave to LaTeX as it is (decision 194): converted
// from the PostScript or PDF it holds (warning), or a placeholder box when it holds neither (alert).
func (s *Source) recordIpeGraphics() {
	for _, entry := range s.report.IpeGraphics {
		if entry.How == "placeholder" {
			s.diagnostics.Add("figure.ipe_placeholder", entry.Path+" is an Ipe drawing in a format relatex cannot read (neither PDF nor EPS): a placeholder box stands in", nil)
			continue
		}
		s.diagnostics.Add("figure.ipe_converted", fmt.Sprintf("%s is an Ipe graphic, read as the %s it holds", entry.Path, entry.How), nil)
	}
}

// recordCompatibility: the compatibility layer's shims and a settled first pass's errors, as
// informational diagnostics (decision 082).
func (s *Source) recordCompatibility() {
	for _, request := range s.report.Compatibility {
		if substitute, ok := packageSubstitutes[request.Shim]; ok {
			s.diagnostics.Add("source.package_substituted", fmt.Sprintf("%s (%s)", substitute, request.Cause), nil)
			continue
		}
		s.diagnostics.Add("source.engine_compatibility", fmt.Sprintf("built under LuaLaTeX with the %s compatibility shim (%s)",
			request.Shim, request.Cause), nil)
	}
	s.recordIpeGraphics()
	// The crash fallback (architecture plan step B3): a hook class switched off, and the records it would have written.
	for _, entry := range s.report.HookFallbacks {
		s.diagnostics.Add("collector.hook_disabled", fmt.Sprintf("the collector's %s hooks stopped the build (%s); built again without them, losing %s",
			entry.Class, entry.Cause, strings.Join(entry.Lost, ", ")), nil)
	}
	for _, entry := range s.report.ReencodedInputs {
		s.diagnostics.Add("source.engine_compatibility", fmt.Sprintf("%s was re-encoded from %s to UTF-8 before the build (decision 143)",
			entry.Path, entry.Encoding), nil)
	}
	if len(s.report.GeneratedFonts) > 0 {
		names := make([]string, 0, len(s.report.GeneratedFonts))
		for _, name := range s.report.GeneratedFonts {
			if name != "" {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			s.diagnostics.Add("fonts.generated_metrics", fmt.Sprintf("generated missing TeX font metrics with mktextfm: %s (decision 158)",
				strings.Join(names, ", ")), nil)
		}
	}
	for _, strategy := range []string{"control", "external"} {
		build := s.report.Results[strategy]
		if len(build.SettlingErrors) > 0 {
			s.diagnostics.Add("source.settling_errors", fmt.Sprintf("the %s build's first pass, before the aux files existed, reported %d error kinds "+
				"that later passes did not (first: %s)", strategy, len(build.SettlingErrors), build.SettlingErrors[0]), nil)
		}
	}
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
	document, err := s.assembleDocument(inspect, tree)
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
	s.addFlowProvenance(document, inspect.Reading, tree)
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
	if err := s.alignParagraphs(document); err != nil {
		return nil, err
	}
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
	// Pictures drawn by TeX show their labels as text in the document's fonts (decision 137).
	if err := assets.AddPictureText(s.Root, document.Map(), s.crops, s.diagnostics); err != nil {
		return nil, err
	}
	command.Trace("reconcile: picture text")
	s.recordInkAdjustments(document)
	if err := paperdoc.Check(document, s.Root); err != nil {
		return nil, err
	}
	command.Trace("reconcile: validated")
	return document, nil
}

// printTree is the final pass's print-tree entities (decision 200: pass-N.jsonl.tree.jsonl beside the stream), nil
// when the build wrote no tree file (a collector before step E1); what reads it then declares what it cannot place.
func (s *Source) printTree() ([]printtree.Entity, error) {
	name := s.streamPath + ".tree.jsonl"
	if _, inventoried := s.manifest[name]; !inventoried {
		return nil, nil
	}
	file, err := s.openArtifact(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	entities, err := printtree.ReadEntities(file)
	if err != nil {
		return nil, failuref("Invalid print tree: %v", err)
	}
	return entities, nil
}

func (s *Source) openArtifact(name string) (*os.File, error) {
	path, err := s.artifactPath(name)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, systemError{err}
	}
	return file, nil
}

// glyphMap reads the final pass's glyph map with its print-tree columns when an area asks for it; nil when the build
// wrote none.
func (s *Source) glyphMap() printtree.Glyphs {
	name := s.streamPath + ".glyphs.jsonl"
	if _, inventoried := s.manifest[name]; !inventoried {
		return nil
	}
	return func() ([]printtree.Leaf, error) {
		path, err := s.artifactPath(name)
		if err != nil {
			return nil, printtree.GlyphArtifactError{Err: err}
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer func() { _ = file.Close() }()
		leaves, _, err := printtree.ReadGlyphMap(file)
		return leaves, err
	}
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

// authorHints reads the author's hints (decision 122) from the paper's sources and relatex/hints.json;
// nil when the caller gives no reader, and a file that cannot be read is reported, never dropped
// silently. The speech and alt sections share the one read, so its precedence holds for both.
func (s *Source) authorHints() (*authorhints.Hints, error) {
	if s.hints == nil {
		return nil, nil
	}
	hints, err := s.readHints()
	if err != nil {
		if invalidContract, ok := errors.AsType[hintsContractError](err); ok {
			return nil, invalidContract.error
		}
		s.diagnostics.Add("source.author_hints_unread",
			"the author's hints were not read, so no speech or alt hint applies: "+err.Error(), nil)
		return nil, nil
	}
	return hints, nil
}

// addSpeechHints keeps the author's speech hints (decision 122) in the document, where
// mathintent.MacrosOf gives them to the formulas' intent. A paper without hints keeps no field.
func (s *Source) addSpeechHints(document *paperdoc.Document, hints *authorhints.Hints) {
	if hints == nil {
		return
	}
	speech := make(map[string]string, len(hints.Sections["speech"]))
	for key, hint := range hints.Sections["speech"] {
		speech[key] = hint.Value
	}
	if len(speech) > 0 {
		setDocumentStringMap(document, "math_speech", speech)
	}
}

// addColourAttestations keeps the author's colour-caption attestations (decision 188) in the
// document, where the accessibility report's use_of_color check reads them; a paper without any
// keeps no field.
func (s *Source) addColourAttestations(document *paperdoc.Document, hints *authorhints.Hints) {
	if hints == nil {
		return
	}
	attested := make(map[string]string, len(hints.Sections[authorhints.ColourCaptionsSection]))
	for key, hint := range hints.Sections[authorhints.ColourCaptionsSection] {
		attested[key] = strings.TrimSpace(hint.Value)
	}
	if len(attested) > 0 {
		setDocumentStringMap(document, "colour_captions", attested)
	}
}

// readHints reads the paper's hint comments and relatex/hints.json against the hints schema.
func (s *Source) readHints() (*authorhints.Hints, error) {
	return readAuthorHints(s.Root, filepath.Join(s.directory, "input", "files"), s.main, s.hints)
}

// fontsUnavailable: the document links no source font; the browser's fonts substitute.
func (s *Source) fontsUnavailable(message string) {
	s.sourceFontsDir = nil
	s.diagnostics.Add("fonts.source_unavailable", fmt.Sprintf("source fonts not linked; browser fonts substitute (%s)", message), nil)
}

// recordInkAdjustments: a text colour too faint on the light page is shown with the smallest
// lightness change that reads, and the document records each one (plan accessibility §7.4
// decision 1), so the paint checks accept exactly those.
