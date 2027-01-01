package authormath

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/sarielhp/relatex/internal/mathsource"
	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// window: a formula in an absorbed argument (\footnote, \caption) reports the argument's last
// line: its text is looked for in the lines before it.
const window = 40

// fontPackages is MathSource::PACKAGES: math font and symbol packages the verification run
// loads when the paper does.
var fontPackages = []string{"mathptmx", "txfonts", "newtxmath", "pxfonts", "newpxmath", "mathpazo", "lmodern", "fourier",
	"kpfonts", "eucal", "upgreek", "bbm", "dsfont", "bbold", "stmaryrd", "wasysym", "MnSymbol", "esint"}

var (
	usePackage   = regexp.MustCompile(`(?m)^[^%\n]*?\\usepackage[ \t\n\v\f\r]*(\[[^\]]*\])?[ \t\n\v\f\r]*\{([^{}]+)\}`)
	blockDisplay = regexp.MustCompile(`\A<math[^>]*display="block"`)
	macroUse     = regexp.MustCompile(`\\([A-Za-z]+)`)
	sourceNoise  = regexp.MustCompile(`#\d|\\[A-Za-z]+|\\.`)
	alphanumeric = regexp.MustCompile(`[A-Za-z0-9]`)
)

// ArtifactReader distinguishes a file outside the paper from evidence that cannot be read.
type ArtifactReader func(file string) (string, bool, error)

// Reference holds a collector identifier. Its zero value is JSON null.
type Reference struct {
	value any
}

// TextReference makes a reference from a collector occurrence or other string identifier.
func TextReference(id string) Reference { return Reference{value: id} }

// NumberReference makes a reference from a collector integer identifier.
func NumberReference(id int64) Reference { return Reference{value: id} }

func (r Reference) present() bool { return truthy(r.value) }

// A reference read from JSON may be used as a key later than its containing record is read.
func (r Reference) checkKey(emptyLookup bool) {
	if err := r.keyError(emptyLookup); err != nil {
		panic(err)
	}
}

func (r Reference) keyError(emptyLookup bool) error {
	invalid, ok := r.value.(*unhashableReference)
	if !ok {
		return nil
	}
	if emptyLookup {
		return referenceError("hash of unhashable type: " + invalid.typeName)
	}
	return referenceError("runtime error: hash of unhashable type " + invalid.typeName)
}

// SourceLocation is a formula's source file, line span, optional environment and group id.
type SourceLocation struct {
	File        string
	Line        int64
	EndLine     int64
	Environment string
	Group       Reference
}

// FormulaRecord is one math entry from the collector's inspection stream.
type FormulaRecord struct {
	FormulaKey Reference
	Formula    int64
	Entity     Reference
	Source     *SourceLocation
}

// Occurrence maps a retained occurrence id to its formula key.
type Occurrence struct {
	ID         Reference
	FormulaKey Reference
}

// GroupRecord is a math_source_group diagnostic record.
type GroupRecord struct {
	Group       Reference
	File        string
	HasFile     bool
	Line        int64
	EndLine     int64
	Environment string
	HasEnv      bool
	line        observedLine
}

type observedLine struct {
	present bool
	numeric bool
	number  float64
}

func (g GroupRecord) matchesLine(line int64) bool {
	if g.line.present {
		return g.line.numeric && float64(line) == g.line.number
	}
	return line == g.Line
}

// Inspection is the typed view of the collector inspection fields authormath reads.
type Inspection struct {
	Math         []FormulaRecord
	Occurrences  []Occurrence
	Order        map[Reference]int
	Groups       map[Reference]GroupRecord
	MacroRecords []MacroRecord
}

// TeXInfo is the author TeX payload attached to a math node.
type TeXInfo struct {
	Status      string
	Reason      string
	Text        string
	Form        string
	Environment string
	Row         int64
	RowNum      float64
	Group       Reference
	Rows        int64
	HasRows     bool
	Difference  string
}

// MathNode is one math node of a document being located or verified.
type MathNode struct {
	ID            string
	MathML        string
	InspectionKey Reference
	TeX           *TeXInfo
}

// formulaRow is one math node being located.
type formulaRow struct {
	node    *MathNode
	mathml  string
	formula int64
	display bool
	reason  string
	source  *SourceLocation
	group   Reference
	key     sourceKey
	tex     *TeXInfo
}

type sourceKey struct {
	file          string
	line, endLine int64
	display       bool
}

type formulaInput struct {
	target *MathNode
	key    Reference
	mathml string
}

func sourceInputs(nodes []*MathNode) []formulaInput {
	inputs := make([]formulaInput, len(nodes))
	for i, node := range nodes {
		if node != nil {
			inputs[i] = formulaInput{target: node, key: node.InspectionKey, mathml: node.MathML}
		}
	}
	return inputs
}

// source is MathSource: the author's TeX for each formula of a paper document. The collector
// recorded where each formula was read; the text is cut from that source file. A formula gets
// unverified with its text until verification decides, or unavailable with why.
type source struct {
	nodes        []formulaInput
	reader       ArtifactReader
	formulas     *omap.Map[Reference, FormulaRecord]
	occurrences  map[Reference]Occurrence
	groups       map[Reference]GroupRecord
	macros       *omap.Map[string, Macro]
	textMacros   []string
	texts        map[string]*mathsource.SourceText
	read         map[string]bool
	packages     []string
	claimed      map[string]map[*mathsource.Span]bool
	entityGroups map[Reference]Reference
	byLine       map[string]map[int64][]int // each file's spans by the line they begin on
}

// LocateSource locates author TeX for each formula and returns the macros and packages it uses.
func LocateSource(inspection Inspection, nodes []*MathNode, reader ArtifactReader) (_ map[string]Macro, _ []string, err error) {
	defer recoverMath(&err)
	s := &source{
		nodes:       sourceInputs(nodes),
		reader:      reader,
		formulas:    omap.New[Reference, FormulaRecord](),
		occurrences: map[Reference]Occurrence{},
		groups:      maps.Clone(inspection.Groups),
		texts:       map[string]*mathsource.SourceText{},
		read:        map[string]bool{},
		claimed:     map[string]map[*mathsource.Span]bool{},
	}
	for _, entry := range inspection.Math {
		key := entry.FormulaKey
		key.checkKey(s.formulas.Len() == 0)
		if key.value == nil {
			key = NumberReference(entry.Formula)
		}
		if !s.formulas.Has(key) {
			if entry.Source != nil {
				location := *entry.Source
				entry.Source = &location
			}
			s.formulas.Set(key, entry)
		}
	}
	for _, row := range inspection.Occurrences {
		row.ID.checkKey(false)
		s.occurrences[row.ID] = row
	}
	s.macros, _ = classify(inspection.MacroRecords)
	for _, name := range s.macros.Keys() {
		if macro, _ := s.macros.Get(name); macro.TextMode {
			s.textMacros = append(s.textMacros, name)
		}
	}
	return s.apply()
}

func (s *source) apply() (map[string]Macro, []string, error) {
	formulas := []*formulaRow{}
	for _, node := range s.nodes {
		row, err := s.entry(node)
		if err != nil {
			return nil, nil, err
		}
		if row != nil {
			formulas = append(formulas, row)
		}
	}
	if err := s.assignGroups(formulas); err != nil {
		return nil, nil, err
	}
	singles := []*formulaRow{}
	for _, row := range formulas {
		if !row.group.present() && row.reason == "" {
			singles = append(singles, row)
		}
	}
	for _, rows := range byKey(singles) {
		s.assignExact(rows)
	}
	unplaced := []*formulaRow{}
	for _, row := range singles {
		if row.tex == nil {
			unplaced = append(unplaced, row)
		}
	}
	for _, rows := range byKey(unplaced) {
		s.assignWindow(rows)
	}
	texts := []string{}
	for _, row := range formulas {
		s.finish(row)
		if row.tex != nil {
			texts = append(texts, row.tex.Text)
		}
	}
	packages := []string{}
	seen := make(map[string]bool, len(s.packages))
	for _, name := range s.packages {
		if !seen[name] {
			seen[name] = true
			packages = append(packages, name)
		}
	}
	return usedBy(s.macros, texts), packages, nil
}

func (s *source) assignGroups(formulas []*formulaRow) error {
	grouped := omap.New[Reference, []*formulaRow]()
	for _, row := range formulas {
		if row.group.present() {
			row.group.checkKey(grouped.Len() == 0)
			rows, _ := grouped.Get(row.group)
			grouped.Set(row.group, append(rows, row))
		}
	}
	for _, group := range grouped.Keys() {
		rows, _ := grouped.Get(group)
		if err := s.assignGroup(group, rows); err != nil {
			return err
		}
	}
	return nil
}

func truthy(value any) bool { return value != nil && value != false }

func environmentOf(span *mathsource.Span) any {
	if span.Environment == "" {
		return nil
	}
	return span.Environment
}

// byKey is group_by(key), in the order keys first appear.
func byKey(rows []*formulaRow) [][]*formulaRow {
	index := map[sourceKey]int{}
	groups := [][]*formulaRow{}
	for _, row := range rows {
		at, ok := index[row.key]
		if !ok {
			at = len(groups)
			index[row.key] = at
			groups = append(groups, nil)
		}
		groups[at] = append(groups[at], row)
	}
	return groups
}

func (s *source) entry(input formulaInput) (*formulaRow, error) {
	if input.target == nil {
		return nil, stagefail.Failure{Message: "expected a math node, got <nil>"}
	}
	input.key.checkKey(len(s.occurrences) == 0)
	occurrence, ok := s.occurrences[input.key]
	if !ok {
		return nil, nil
	}
	occurrence.FormulaKey.checkKey(s.formulas.Len() == 0)
	record, found := s.formulas.Get(occurrence.FormulaKey)
	if !found {
		return nil, stagefail.Failure{Message: fmt.Sprintf("key not found: %v", occurrence.FormulaKey.value), Lookup: true}
	}
	location := record.Source
	if location == nil {
		location = s.entityGroup(record)
	}
	row := &formulaRow{
		node:    input.target,
		mathml:  input.mathml,
		formula: record.Formula,
		display: blockDisplay.MatchString(input.mathml),
	}
	if location == nil {
		row.reason = "math.source_missing"
		return row, nil
	}
	text, err := s.text(location.File)
	if err != nil {
		return nil, err
	}
	if text == nil {
		row.reason = "math.source_outside_paper"
		return row, nil
	}
	row.source, row.group = location, location.Group
	row.key = sourceKey{file: location.File, line: location.Line, endLine: location.EndLine, display: row.display}
	return row, nil
}

// entityGroup: rows of an amsmath display are formulas made after the environment closed;
// they share its entity with the cells that carry the group.
func (s *source) entityGroup(record FormulaRecord) *SourceLocation {
	if s.entityGroups == nil {
		s.entityGroups = map[Reference]Reference{}
		s.formulas.Each(func(_ Reference, row FormulaRecord) {
			if row.Source == nil {
				return
			}
			row.Entity.checkKey(len(s.entityGroups) == 0)
			group := row.Source.Group
			if _, seen := s.entityGroups[row.Entity]; group.present() && !seen {
				s.entityGroups[row.Entity] = group
			}
		})
	}
	record.Entity.checkKey(len(s.entityGroups) == 0)
	key := s.entityGroups[record.Entity]
	key.checkKey(len(s.groups) == 0)
	group, ok := s.groups[key]
	if !ok {
		return nil
	}
	return &SourceLocation{
		File:        group.File,
		Line:        group.Line,
		EndLine:     group.EndLine,
		Environment: group.Environment,
		Group:       group.Group,
	}
}

func (s *source) text(file string) (*mathsource.SourceText, error) {
	if s.read[file] {
		return s.texts[file], nil
	}
	s.read[file] = true
	if s.reader == nil {
		return nil, stagefail.Failure{Message: "missing author math source reader"}
	}
	content, ok, err := s.reader(file)
	if err != nil {
		return nil, err
	}
	if !ok {
		s.texts[file] = nil
		return nil, nil
	}
	s.collectPackages(content)
	s.texts[file] = mathsource.NewSourceText(content, s.textMacros)
	return s.texts[file], nil
}

func (s *source) collectPackages(content string) {
	for _, match := range usePackage.FindAllStringSubmatch(content, -1) {
		for name := range strings.SplitSeq(match[2], ",") {
			if name = stripText(name); slices.Contains(fontPackages, name) {
				s.packages = append(s.packages, match[1]+"{"+name+"}")
			}
		}
	}
}

func sortByFormula(rows []*formulaRow) []*formulaRow {
	sorted := slices.Clone(rows)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].formula < sorted[j].formula })
	return sorted
}

func (s *source) assignGroup(group Reference, rows []*formulaRow) error {
	record, ok := s.groups[group]
	var span *mathsource.Span
	if ok {
		text, err := s.text(record.File)
		if err != nil {
			return err
		}
		if text == nil {
			return stagefail.Failure{Message: "undefined method 'spans' for nil"}
		}
		for _, candidate := range text.Spans {
			lineMatch := record.matchesLine(candidate.Line)
			envMatch := (candidate.Environment == "" && !record.HasEnv) || (record.HasEnv && candidate.Environment == record.Environment)
			if candidate.Form == "environment" && lineMatch && envMatch {
				span = candidate
				break
			}
		}
	}
	if span == nil {
		for _, row := range rows {
			row.reason = "math.source_unlocated"
		}
		return nil
	}
	rows = sortByFormula(rows)
	parts := mathsource.Rows(span.Body)
	if len(rows) == 1 {
		s.locate(rows[0], span, stripText(span.Body), 0, len(parts))
		return nil
	}
	if len(parts) != len(rows) {
		for _, row := range rows {
			row.reason = "math.source_rows_differ"
		}
		return nil
	}
	for index, row := range rows {
		s.locate(row, span, parts[index], index+1, len(parts))
	}
	return nil
}

func (s *source) unclaimed(file string, span *mathsource.Span) bool { return !s.claimed[file][span] }

// spansFrom are the spans of a file that begin on one of the lines, in the file's order.
func (s *source) spansFrom(file string, first, last int64) []*mathsource.Span {
	all := s.texts[file].Spans
	lines := s.byLine[file]
	if lines == nil {
		lines = map[int64][]int{}
		for at, span := range all {
			lines[span.Line] = append(lines[span.Line], at)
		}
		if s.byLine == nil {
			s.byLine = map[string]map[int64][]int{}
		}
		s.byLine[file] = lines
	}
	var places []int
	for line := first; line <= last; line++ {
		places = append(places, lines[line]...)
	}
	slices.Sort(places)
	spans := make([]*mathsource.Span, len(places))
	for index, at := range places {
		spans[index] = all[at]
	}
	return spans
}

// assignExact: formulas read from exactly these lines, matched to the spans there in order.
func (s *source) assignExact(rows []*formulaRow) {
	key := rows[0].key
	spans := []*mathsource.Span{}
	for _, span := range s.spansFrom(key.file, key.line, key.line) {
		if span.EndLine == key.endLine && (span.Form != "inline") == key.display && s.unclaimed(key.file, span) {
			spans = append(spans, span)
		}
	}
	if len(spans) != len(rows) {
		return
	}
	for index, row := range sortByFormula(rows) {
		s.locate(row, spans[index], stripText(spans[index].Body), 0, -1)
	}
}

// assignWindow: formulas the exact lines did not settle: an absorbed argument reports its
// last line, and some formulas there have no text of their own (a class's "et al"). Each
// formula, in order, takes the next unclaimed span before its line with the same letters and
// digits.
func (s *source) assignWindow(rows []*formulaRow) {
	key := rows[0].key
	spans := []*mathsource.Span{}
	for _, span := range s.spansFrom(key.file, key.line-window+1, key.endLine) {
		if span.EndLine <= key.endLine && (span.Form != "inline") == key.display &&
			s.unclaimed(key.file, span) {
			spans = append(spans, span)
		}
	}
	start := 0
	for _, row := range sortByFormula(rows) {
		signature := mathmlSignature(row.mathml)
		found := -1
		for at := start; at < len(spans); at++ {
			if s.sourceSignature(spans[at].Body) == signature {
				found = at
				break
			}
		}
		if found < 0 {
			row.reason = "math.source_unlocated"
			continue
		}
		s.locate(row, spans[found], stripText(spans[found].Body), 0, -1)
		spans = slices.Delete(spans, found, found+1)
		start = found
	}
}

// mathmlSignature: the Latin letters and digits a formula shows, to tell spans apart.
func mathmlSignature(mathml string) string {
	root, err := xmltree.Parse(mathml)
	if err != nil {
		fail("undefined method 'text' for nil")
	}
	return strings.Join(alphanumeric.FindAllString(norm.NFKC.String(root.Content()), -1), "")
}

func (s *source) sourceSignature(text string) string {
	expanded := macroUse.ReplaceAllStringFunc(text, func(match string) string {
		if macro, ok := s.macros.Get(match[1:]); ok {
			return macro.Body
		}
		return match
	})
	return strings.Join(alphanumeric.FindAllString(sourceNoise.ReplaceAllString(expanded, ""), -1), "")
}

// locate gives a row its TeX; rowIndex is 0 and rows -1 when the formula is not a row of an
// alignment (Ruby's nil, which compact drops; a row count of 0 stays).
func (s *source) locate(row *formulaRow, span *mathsource.Span, text string, rowIndex, rows int) {
	file := row.source.File
	if rowIndex <= 1 {
		if s.claimed[file] == nil {
			s.claimed[file] = map[*mathsource.Span]bool{}
		}
		s.claimed[file][span] = true
	}
	tex := &TeXInfo{
		Status:      "unverified",
		Reason:      "math.source_untested",
		Text:        text,
		Form:        span.Form,
		Environment: span.Environment,
	}
	if rowIndex > 0 {
		tex.Row = int64(rowIndex)
		tex.RowNum = float64(rowIndex)
		tex.Group = row.source.Group
	}
	if rows >= 0 {
		tex.Rows = int64(rows)
		tex.HasRows = true
	}
	row.tex = tex
}

func (s *source) finish(row *formulaRow) {
	if row.tex != nil {
		row.node.TeX = row.tex
		return
	}
	reason := row.reason
	if reason == "" {
		reason = "math.source_unlocated"
	}
	row.node.TeX = &TeXInfo{Status: "unavailable", Reason: reason}
}

// OrderNodes sorts formulas by their retained occurrence, then by their node identifier.
func OrderNodes(nodes []*MathNode, order map[Reference]int) error {
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if err := node.InspectionKey.keyError(false); err != nil {
			return err
		}
	}
	position := func(node *MathNode) int {
		if at, ok := order[node.InspectionKey]; ok {
			return at
		}
		return len(order)
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		if a == nil || b == nil {
			return a != nil
		}
		left, right := position(a), position(b)
		if left != right {
			return left < right
		}
		return a.ID < b.ID
	})
	return nil
}
