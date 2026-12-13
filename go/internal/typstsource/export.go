package typstsource

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// unnamedLabel stands in the writer for the label \label{} sets (the model keeps it under "").
const unnamedLabel = "\x00"

// The layout of the export (decision 063, amendment 2026-11-15): main.typ, references.bib and chapters/ beside
// figs/ and prefix.typ; support/ exists only for a styled bibliography.
const (
	// SupportDirectory holds a styled bibliography: bibliography.typ, bibstyle.typ and vendor/.
	SupportDirectory = "support"
	figuresDirectory = "figs"
	preambleFile     = "prefix.typ"
	resetStateName   = "ltd-reset"
	// header opens main.typ: how it was made and compiled, then relatex's helpers and rules.
	header = "// Converted from LaTeX by relatex. Compile with:\n//\n//     typst compile --ignore-system-fonts main.typ\n\n" +
		"#import \"" + preambleFile + "\": *\n#show: relatex-setup"
)

var (
	abstractHeading = regexp.MustCompile(`(?i)\A(?:abstract|ABSTRACT)[.:]?\z`)
	// abstractRunIn: an abstract's run-in title ("Abstract—…", "Abstract: …") at its first words.
	abstractRunIn = regexp.MustCompile(`(?i)\AAbstract[.:—–]?\s*`)
	wordPattern   = regexp.MustCompile(`[\p{L}\p{N}]+`)
	authorWord    = regexp.MustCompile(`\A(?:[0-9]+|\p{L})\z`)
	tagPattern    = regexp.MustCompile(`\A[ \t\n\v\f\r]*\((.+)\)[ \t\n\v\f\r]*\z`)
)

// placement of a label in a pass: on a numbered element, or an anchor only.
const (
	element = "element"
	anchor  = "anchor"
)

// Report is the writer's summary for one Typst export.
type Report struct {
	Labels               int64
	FrozenReferences     int64
	UnexpressedCitations int64
	Losses               int64
	CollapsedDisplays    int64
	AnchorLabels         []string
	Bibliography         *BibReport
}

// Loss is one formula the writer could not express in Typst math.
type Loss struct {
	Node   string
	Reason string
}

type citationGraph struct {
	calls   map[string]citationCall
	entries []citationEntry
}

type citationCall struct {
	id   string
	keys []string
}

type citationEntry struct {
	id         string
	key        string
	number     string
	firstBlock string
	blocks     []string
}

type languageData struct {
	present bool
	tag     string
	source  string
}

type headingKey struct {
	level   int
	segment string
}

type headingFormat struct {
	prefix string
	parts  []formatPart
	// rooted: the document has top-level numbered headings, so a short number (REVTeX's "II 1") starts at the
	// top level; without them (llncs sections at level 2) the number is the counter's last parts.
	rooted bool
}

type formatPart struct {
	kind      numeralKind
	separator *string
}

type floatStyle struct {
	kind, supplement, separator string
}

// exporter is one TypstSourceExport.
type exporter struct {
	// headSkips: characters of a paragraph's text a theorem's head takes (the head opens a list's first item).
	headSkips map[string]int
	document  *paperdoc.Document
	// miniRef caches miniRefWidth (0 until computed).
	miniRef float64
	// widestImg caches the widest recorded image width (recordedRefWidth; 0 until computed).
	widestImg float64
	rawDoc    any
	nodes     map[string]*paperdoc.Node
	directory string
	root      string
	math      *mathWriter
	preamble  string
	page      pageSetup
	wideNow   bool // the float being rendered spans both columns (its panels pack into the text width)
	// parentFloat caches parentFloated (nil until computed); parentFloatIn is its cache key: the
	// float whose body its answer was computed in, and at the top level the table's anchor block.
	parentFloat   *bool
	parentFloatIn string
	// parentNeighboursCache caches parentNeighbours (listsfloats.go) for parentNeighboursIn.
	parentNeighboursCache []*paperdoc.Node
	parentNeighboursIn    string
	parentNeighboursSet   bool
	// slideBegun: a slide deck (slides.go) has printed body content in this pass, so the
	// next frame title starts a new page instead of standing mid-page.
	slideBegun bool

	citations      citationGraph
	language       languageData
	labels         map[string]string
	labelsByTarget map[string][]string
	citationCalls  map[string]citationCall
	citationLabels map[string]string
	citedEntries   map[string]string
	bibliography   map[string][]citationEntry
	parents        map[string]string
	tags           map[string][]string
	tagLabels      map[string][]string // the labels of the tag paragraphs each display consumed
	consumed       map[string]bool
	abstractBlocks []string
	abstractOpen   bool // #abstract[ is written and not yet closed
	// abstractHeadingBlock: the block that prints the abstract's title alone (consumed by the
	// template's title); abstractTitle: the title the abstract prints, "" for none.
	abstractHeadingBlock string
	abstractTitle        string
	frontBlocks          []string
	titleBlocks          []string
	authors              []authorInfo
	authorBlocks         []string
	perAuthor            bool                  // each author's affiliation lines follow their own name in the author blocks
	firstWords           []layoutWord          // page 1's layout words (frontgrid.go reads the author columns off them); nil without layout
	emailLines           map[string]bool       // front or first-section paragraphs that only print an author's address
	emailMarks           map[string][]markPart // the marks that stood before an address, by address
	trailingMarks        map[string][]markPart // the marks printed after an affiliation, cached (frontaffiltrail.go)
	frontNotices         []string              // short front paragraphs between the title blocks and the author blocks
	altaffilNotes        []altaffilNote        // numbered affiliation notes the model set as a body paragraph (papers/0220)
	externalHrefs        map[string]string
	sectioning           *bool
	lastHeadings         map[string]string
	counterRegister      map[string]string
	registersReady       bool

	labelNumbers   map[string]string
	equationLabels map[string]bool
	labelsMerged   map[string]bool
	placed         map[string]string
	placedBefore   map[string]string
	writtenImages  map[string]string
	names          *figures.Names
	output         string
	report         Report

	losses           []Loss
	frozen           int
	unexpressed      int
	collapsed        int
	footnotes        *series
	footnoteLabels   map[string]string
	footnotesWritten map[string]bool
	// noteDirectives: each note's numbering directive, taken in the document's note order (the title's
	// uncalled notes are written after the body but count before it).
	noteDirectives map[string]seriesDirective
	// scopeSwitched: the equation numbering changed inside the block being written (its sets are hoisted).
	scopeSwitched  bool
	equations      *series
	series         map[string]*series
	seriesOrder    []string
	currentSection *string
	topSection     *component // the top-level numeral of currentSection, a lone V read as roman after IV
	segment        *string
	scopeDepth     int
	// theoremDepth: theorem bodies being written: their displays are explicit block
	// equations, so a display stays a display inside the theorem's styling.
	theoremDepth int
	// proofParts: the last part of each proof a heading interrupted, by its first part (lastProofPart).
	proofParts map[string]string
	// pendingQedMark: a \qedhere mark the next display equation carries on its line.
	pendingQedMark string
	noteDepth      int // footnotes being written
	hoisted        []string
	claimedLabels  map[string]bool
	theoremKinds   []*helper
	kindNumbering  map[string]string
	floatStyles    []floatStyle
	sectioned      []string
	// shiftedLabels: labels of headings that carry their own number (a section printed 0), with it as a Typst string.
	shiftedLabels  map[string]string
	headingFormats map[headingKey]headingFormat
	headingPlan    map[string]headingDirective
	headingInfo    map[string]*headingInfo
	upright        bool
	// longDescriptions are the long descriptions of the images written since the node being
	// rendered began, placed after it (after the whole figure inside a float, floatDepth > 0;
	// decision 110).
	longDescriptions []string
	floatDepth       int
	// algorithmFloat counts the algorithm floats whose body is being written (code.go).
	algorithmFloat int
	// colorText prints a text span's recorded colour (algorithm bodies: a comment's ink).
	colorText  bool
	tableDepth int // tables being written (a nested tabular gains no rules of its own)
	// tableFloat is the table float whose body is being written (nil at the top level): wholeTable
	// (tablefit.go) reads its caption and its recorded page span from it.
	tableFloat  *paperdoc.Node
	imagePrefix string
	activeRules map[string]string
	// styled is the bibliography Pergamon prints (decision 172), nil for literal entries; bibReport records
	// the choice (nil for an export without the conversion's bibliography inputs).
	styledBib *styledBibliography
	bibReport *BibReport
	// abstractRunIn: the abstract's title is its first words, printed run-in with their own spans;
	// abstractBodySize: the abstract's recorded size in pt (0 when no span records one);
	// frontCutoff: block-order index of the first numbered heading, once computed.
	abstractRunIn    bool
	abstractBodySize float64
	frontCutoff      int
	frontCutoffSet   bool
}

// firstPageWords: page 1's layout words, when the layout record carries them (the same first
// part derivePageSetup reads); nil when it does not, and the front matter then keeps its
// layout-free reading (frontgrid.go).
func firstPageWords(data layoutData) []layoutWord {
	if len(data.first) > 0 {
		return data.first[0].Words
	}
	return nil
}

// WriteTyped writes a Typst project from a typed paperdoc.Document and returns the typed report and losses.
func WriteTyped(document *paperdoc.Document, directory, root string, bibliography *Bibliography) (Report, []Loss) {
	return writeTyped(document, nil, nil, directory, root, bibliography)
}

func writeTyped(document *paperdoc.Document, rawDoc any, layout map[string]any, directory, root string, bibliography *Bibliography) (Report, []Loss) {
	preamble, err := os.ReadFile(filepath.Join(root, "lib", "relatex", "typst_source_preamble.typ"))
	if err != nil {
		fail("%v", err)
	}
	data := layoutPages(layout)
	e := &exporter{document: document, rawDoc: rawDoc, nodes: document.Nodes, directory: directory, root: root,
		math: &mathWriter{}, preamble: string(preamble), page: derivePageSetup(document, data), firstWords: firstPageWords(data)}
	e.index()
	if mkdirErr := os.MkdirAll(directory, 0o755); mkdirErr != nil {
		fail("%v", mkdirErr)
	}
	e.styleBibliography(bibliography)
	if e.hasChapters() {
		main, files := e.renderBook()
		writeFile(filepath.Join(directory, "main.typ"), main)
		for _, file := range files {
			writeFile(filepath.Join(directory, file.path), file.content)
		}
	} else {
		main := e.render()
		writeFile(filepath.Join(directory, "main.typ"), main)
	}
	writeFile(filepath.Join(directory, preambleFile), e.preamble)
	if e.bibReport != nil {
		e.report.Bibliography = e.bibReport
	}
	return e.report, e.losses
}

func writeFile(path, text string) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fail("%v", err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		fail("%v", err)
	}
}

// render is TypstSourceExport#render: main.typ as a string; images are written into the
// directory as they are met. The first pass learns what references need (where each label
// landed, the numbers they print).
func (e *exporter) render() string {
	if err := os.MkdirAll(e.directory, 0o755); err != nil {
		fail("%v", err)
	}
	e.labelNumbers = map[string]string{}
	e.labelsMerged = map[string]bool{}
	e.placed = map[string]string{}
	e.writtenImages = map[string]string{}
	for range 2 {
		e.placedBefore = e.placed
		e.placed = map[string]string{}
		e.output = e.renderDocument()
	}
	e.report = e.buildReport()
	return e.output
}

func (e *exporter) buildReport() Report {
	return Report{
		Labels:               int64(len(e.labels)),
		FrozenReferences:     int64(e.frozen),
		UnexpressedCitations: int64(e.unexpressed),
		Losses:               int64(len(e.losses)),
		CollapsedDisplays:    int64(e.collapsed),
		AnchorLabels:         e.anchorLabels(),
	}
}

// anchorLabels: the labels placed as link targets only (their LaTeX number is not the one their
// element prints), sorted. The Typst acceptance probes every other placed label's number
// (decision 154); these print LaTeX's number through their references instead.
func (e *exporter) anchorLabels() []string {
	names := []string{}
	for name, placement := range e.placed {
		if placement == anchor {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func (e *exporter) node(id string) *paperdoc.Node {
	found, ok := e.nodes[id]
	if !ok || found == nil {
		lookupFail("key not found: " + strconv.Quote(id))
	}
	return found
}

func reqStr(value *string, name string) string {
	if value == nil {
		lookupFail(fmt.Sprintf("key not found: %q", name))
	}
	return *value
}

func (e *exporter) sortedIDs() []string {
	ids := make([]string, 0, len(e.nodes))
	for id := range e.nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// ---- indexes built once ----

func (e *exporter) index() {
	e.language = decodeLanguage(e.document)
	e.labels = map[string]string{}
	e.labelsByTarget = map[string][]string{}
	used := map[string]bool{}
	names := []string{}
	for name := range e.document.Labels {
		// Package-internal labels (thm-restate's thmt@@name) are no author's.
		if !strings.Contains(name, "@@") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		target := e.document.Labels[name].Target
		if name == "" {
			// \label{} names a label of no characters; "" means no label everywhere else.
			name = unnamedLabel
		}
		e.labels[name] = unique(labelName(name), used)
		e.labelsByTarget[target] = append(e.labelsByTarget[target], name)
	}
	e.indexCitations(used)
	e.parents = map[string]string{}
	for _, id := range e.sortedIDs() {
		for _, child := range e.node(id).Children {
			e.parents[child] = id
		}
	}
	e.indexTags()
	e.indexFrontmatter()
}

// indexCitations: a merged REVTeX item holds several keys: the first labels the item, the
// others are anchors.
func (e *exporter) indexCitations(used map[string]bool) {
	e.citations = decodeCitations(e.document)
	e.citationCalls = e.citations.calls
	e.citationLabels = map[string]string{}
	e.bibliography = map[string][]citationEntry{}
	// A key naming several items (a repeated or empty \bibitem key) labels only the last, the
	// item LaTeX numbers its citations with; the others print without a label.
	e.citedEntries = map[string]string{}
	for _, entry := range e.citations.entries {
		// An author-year item prints no label (its number is ""): no citation text shows one.
		if entry.number != "" {
			e.citationLabels[entry.key] = entry.number
		}
		e.citedEntries[entry.key] = entry.id
	}
	for _, entry := range e.citations.entries {
		if entry.firstBlock == "" {
			continue
		}
		e.bibliography[entry.firstBlock] = append(e.bibliography[entry.firstBlock], entry)
		if e.cited(entry) {
			e.labels["cite:"+entry.key] = unique(labelName(entry.key), used)
		}
	}
}

// cited: the entry is the item its key names (the last item of a repeated key).
func (e *exporter) cited(entry citationEntry) bool {
	return e.citedEntries[entry.key] == entry.id
}

func unique(name string, used map[string]bool) string {
	candidate := name
	for suffix := 2; used[candidate]; suffix++ {
		candidate = fmt.Sprintf("%s-%d", name, suffix)
	}
	used[candidate] = true
	return candidate
}

// indexTags: a display's printed tag may be a paragraph of its own beside it: same equation
// entity.
func (e *exporter) indexTags() {
	e.tags = map[string][]string{}
	e.tagLabels = map[string][]string{}
	e.consumed = map[string]bool{}
	for _, id := range e.sortedIDs() {
		groups := map[string][]*paperdoc.Node{}
		order := []string{}
		for _, child := range e.node(id).Children {
			node := e.node(child)
			entity, ok := semanticsEntity(node.Semantics)
			if !ok {
				continue
			}
			if _, seen := groups[entity]; !seen {
				order = append(order, entity)
			}
			groups[entity] = append(groups[entity], node)
		}
		for _, key := range order {
			e.tagGroup(groups[key])
		}
	}
}

func (e *exporter) tagGroup(group []*paperdoc.Node) {
	index := slices.IndexFunc(group, func(child *paperdoc.Node) bool { return child.Type == "display_math" })
	if index < 0 {
		return
	}
	display := group[index].ID
	for _, child := range group {
		if child.Type != "paragraph" {
			continue
		}
		if tag, ok := e.tagText(child.Content); ok {
			e.tags[display] = append(e.tags[display], tag)
			e.consumed[child.ID] = true
			e.tagLabels[display] = append(e.tagLabels[display], e.labelsByTarget[child.ID]...)
		}
	}
}

func (e *exporter) tagText(spans []*paperdoc.Span) (string, bool) {
	if len(spans) == 0 || slices.ContainsFunc(spans, func(span *paperdoc.Span) bool { return span.Type != "text" && span.Type != "math" }) {
		return "", false
	}
	text := strip(e.textWithMath(spans))
	if tagPattern.MatchString(text) {
		return text, true
	}
	// A bare tag with no parentheses (\tag*{$\dagger$}, printed as the dagger alone):
	// its math span is the tag's content, so the math stands only here.
	return text, bareTagText(text) && slices.ContainsFunc(spans, func(span *paperdoc.Span) bool { return span.Type == "math" })
}

// isTagText: a display's own text span holding its tag: "(54)" parenthesised, or a bare
// tag a \tag* printed without parentheses. A lone word or number is prose, not a tag.
func isTagText(text string) bool {
	return tagPattern.MatchString(text) || bareTagText(text)
}

// bareTagText: a tag's printed text with no parentheses around it: one symbol, or letters
// and digits that are no numeral a counter pattern could print (4NLS_bare aside, a word
// like "and" is prose). Parentheses only when the recorded text carries them.
func bareTagText(text string) bool {
	if text == "" || strings.ContainsAny(text, " \t\n\v\f\r()[]{}") {
		return false
	}
	if numberText.MatchString(text) {
		return false
	}
	if len([]rune(text)) == 1 {
		return true
	}
	if _, ok := parseNumber(text); ok {
		return false
	}
	return !slices.ContainsFunc([]rune(text), unicode.IsLetter) ||
		slices.ContainsFunc([]rune(text), unicode.IsDigit)
}

func (e *exporter) textWithMath(spans []*paperdoc.Span) string {
	var builder strings.Builder
	for _, span := range spans {
		switch span.Type {
		case "text":
			builder.WriteString(reqStr(span.Text, "text"))
		case "math":
			builder.WriteString(e.mathText(span))
		}
	}
	return builder.String()
}

// mathText: a formula as the characters it prints: \tag{$\ast$} prints (∗).
func (e *exporter) mathText(span *paperdoc.Span) string {
	mathml := ptrText(e.node(reqStr(span.Node, "node")).MathML)
	if mathml == "" {
		return ""
	}
	root, err := xmltree.Parse(mathml)
	if err != nil {
		fail("undefined method 'xpath' for nil")
	}
	var builder strings.Builder
	spacedText(root, &builder)
	return strip(norm.NFKC.String(builder.String()))
}

// spacedText is the node's text with each mspace read as a space.
func spacedText(node *xmltree.Node, builder *strings.Builder) {
	if node.Name == "" {
		builder.WriteString(node.Text)
		return
	}
	if node.Name == "mspace" {
		builder.WriteByte(' ')
		return
	}
	for _, child := range node.Children {
		spacedText(child, builder)
	}
}
