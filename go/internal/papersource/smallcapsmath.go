package papersource

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/artifacts"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

// Small-caps letters inside a formula's \text: the collector records the shipped glyphs of a
// \text box with the font TeX selected for them (the glyph map's font column, the stream's font
// declarations), and that font may be a small-caps face even though LuaMML's MathML spells the
// text plainly (papers6/0793: {\sc SEMP$_{\text{char}}$} with mathptmx, whose caps face paints
// capitals in the PDF text layer). The document marks the matching mtext with
// mathml.SmallCapsClass — its own recorded marking, in the MathML itself — which the HTML
// projection renders in small caps and the native inventory check folds letters by. The math
// span carries nothing extra (no copied formula text, no style): the MathML is the one record.
// The MathML keeps the source spelling (a mixed-case \text{InTa} stays mixed), as the math and
// floats checks judge it against TeX's glyphs.

// smallCapsShapes are the NFSS shapes whose CSS variant is small caps (TextStyle::SHAPES:
// sc, scit, scsl and mathdesign's faked fsc, fic) — NativeSmallCaps.small_caps? reads these.
var smallCapsShapes = map[string]bool{"sc": true, "scit": true, "scsl": true, "fsc": true, "fic": true}

// smallCapsRun is one run of a formula's glyphs set in one small-caps font, in shipout order.
type smallCapsRun struct {
	text   string
	fontID int64
}

// smallCapsFontIDs reads the stream's declared fonts (kind font, type declared) and keeps the
// ids of the small-caps ones (their declared shape is a small-caps shape).
func (s *Source) smallCapsFontIDs() (map[int64]bool, error) {
	path, err := s.artifactPath(s.streamPath)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, systemError{err}
	}
	defer func() { _ = file.Close() }()
	// Other records carry a numeric style (a flow item's font id), so the declaration's own
	// fields are read raw and decoded only for a declared font record.
	var declaration struct {
		Kind  string          `json:"kind"`
		Type  string          `json:"type"`
		Font  json.RawMessage `json:"font"`
		Style json.RawMessage `json:"style"`
	}
	fonts := map[int64]bool{}
	decoder := json.NewDecoder(file)
	for {
		declaration.Font, declaration.Style = nil, nil
		if err := decoder.Decode(&declaration); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, systemError{err}
		}
		if declaration.Kind != "font" || declaration.Type != "declared" {
			continue
		}
		var resolved struct {
			Shape string `json:"shape"`
		}
		var fontID int64
		if json.Unmarshal(declaration.Font, &fontID) == nil && json.Unmarshal(declaration.Style, &resolved) == nil &&
			smallCapsShapes[resolved.Shape] {
			fonts[fontID] = true
		}
	}
	return fonts, nil
}

// smallCapsRuns collects, per formula id, the runs of shipped glyphs TeX set in a small-caps
// font from the final pass's glyph map (font and formula columns).
func (s *Source) smallCapsRuns(fonts map[int64]bool) (map[int64][]smallCapsRun, error) {
	runs := map[int64][]smallCapsRun{}
	_, err := s.eachGlyphPage(func(page glyphMapPage) (bool, error) {
		var openFormula, openFont int64
		var text strings.Builder
		flush := func() {
			if text.Len() > 0 {
				runs[openFormula] = append(runs[openFormula], smallCapsRun{text: text.String(), fontID: openFont})
				text.Reset()
			}
		}
		for index, glyph := range page.Glyphs.Text {
			var formula, font int64
			if index < len(page.Glyphs.Formula) {
				formula = page.Glyphs.Formula[index]
			}
			if index < len(page.Glyphs.Font) {
				font = page.Glyphs.Font[index]
			}
			smallCaps := fonts[font]
			if formula > 0 && smallCaps {
				if text.Len() == 0 || openFormula != formula || openFont != font {
					flush()
					openFormula, openFont = formula, font
				}
				text.WriteString(glyph)
			} else {
				flush()
			}
		}
		flush()
		return true, nil
	})
	return runs, err
}

// markSmallCapsMath marks the mtext of every math node whose shipped glyphs include a
// small-caps run, from the glyph map and font declarations the collector recorded. The marking
// lives only in the node's MathML (the smallcaps class); the node's math spans carry nothing.
func (s *Source) markSmallCapsMath(document *paperdoc.Document) error {
	if _, ok := s.manifest[artifacts.Canonical(s.streamPath)]; !ok {
		return nil
	}
	if _, ok := s.manifest[s.streamPath+".glyphs.jsonl"]; !ok {
		return nil
	}
	fonts, err := s.smallCapsFontIDs()
	if err != nil || len(fonts) == 0 {
		return err
	}
	runs, err := s.smallCapsRuns(fonts)
	if err != nil || len(runs) == 0 {
		return err
	}
	formulas := occurrenceFormulas(s.retention)
	for _, node := range document.Nodes {
		if node == nil || node.Type != "math" || node.MathML == nil {
			continue
		}
		formula, ok := formulas[nodeInspectionKey(node)]
		if !ok || len(runs[formula]) == 0 {
			continue
		}
		if marked, changed := annotateSmallCapsMathML(*node.MathML, runs[formula]); changed {
			node.MathML = &marked
		}
		// The form of earlier exports was marked the same way: the author's stored approvals name it by its hash.
		if node.MathMLFormer != "" {
			node.MathMLFormer, _ = annotateSmallCapsMathML(node.MathMLFormer, runs[formula])
		}
	}
	return nil
}

// annotateSmallCapsMathML marks each mtext whose text is one small-caps run's text with
// mathml.SmallCapsClass. It reports no change when no mtext matches a run exactly.
func annotateSmallCapsMathML(source string, runs []smallCapsRun) (string, bool) {
	if len(runs) == 0 {
		return source, false
	}
	root := mathml.ParsePaper(source)
	mtexts := mtextNodes(root)
	used := map[*mathml.Node]bool{}
	changed := false
	for _, run := range runs {
		if markSmallCapsRun(mtexts, used, run) {
			changed = true
		}
	}
	if !changed {
		return source, false
	}
	var builder strings.Builder
	writeMathMLNode(&builder, root)
	return builder.String(), true
}

// mtextNodes is every mtext element of a MathML tree, in document order.
func mtextNodes(root *mathml.Node) []*mathml.Node {
	mtexts := []*mathml.Node{}
	var collect func(node *mathml.Node)
	collect = func(node *mathml.Node) {
		for _, child := range node.Elements() {
			if child.Name == "mtext" {
				mtexts = append(mtexts, child)
			}
			collect(child)
		}
	}
	collect(root)
	return mtexts
}

// markSmallCapsRun marks the first unused mtext whose text is the run's text, or else the first unused ones in a row that make it up:
// a word in pieces, where TeX's font kerns it or could hyphenate it (papers3/0565). It says whether there was one.
func markSmallCapsRun(mtexts []*mathml.Node, used map[*mathml.Node]bool, run smallCapsRun) bool {
	for _, mtext := range mtexts {
		if used[mtext] || mtextText(mtext) != run.text {
			continue
		}
		used[mtext] = true
		addSmallCapsClass(mtext)
		return true
	}
	for start := range mtexts {
		end, left := start, run.text
		for left != "" && end < len(mtexts) && !used[mtexts[end]] && mtextText(mtexts[end]) != "" && strings.HasPrefix(left, mtextText(mtexts[end])) {
			left = left[len(mtextText(mtexts[end])):]
			end++
		}
		if left != "" {
			continue
		}
		for _, piece := range mtexts[start:end] {
			used[piece] = true
			addSmallCapsClass(piece)
		}
		return end > start
	}
	return false
}

// addSmallCapsClass adds mathml.SmallCapsClass to an mtext's class attribute, if absent.
func addSmallCapsClass(mtext *mathml.Node) {
	classes := []string{}
	for _, attribute := range mtext.Attrs {
		if attribute.Prefix == "" && attribute.Name == "class" {
			classes = strings.Fields(attribute.Value)
		}
	}
	if !slices.Contains(classes, mathml.SmallCapsClass) {
		setMathMLClass(mtext, strings.Join(append(classes, mathml.SmallCapsClass), " "))
	}
}

// mtextText is an mtext's text: its text children joined.
func mtextText(node *mathml.Node) string {
	text := strings.Builder{}
	for _, child := range node.Children {
		if child.Name == "" {
			text.WriteString(child.Text)
		}
	}
	return text.String()
}

// setMathMLClass writes an element's class attribute.
func setMathMLClass(node *mathml.Node, value string) {
	for index := range node.Attrs {
		if node.Attrs[index].Prefix == "" && node.Attrs[index].Name == "class" {
			node.Attrs[index].Value = value
			return
		}
	}
	node.Attrs = append(node.Attrs, mathml.Attribute{Name: "class", Value: value})
}

// writeMathMLNode writes a parsed MathML tree back to its source spelling: element and
// attribute order as parsed, text and attribute values escaped.
func writeMathMLNode(builder *strings.Builder, node *mathml.Node) {
	if node.Name == "" {
		_ = xml.EscapeText(builder, []byte(node.Text))
		return
	}
	name := node.Name
	if node.Prefix != "" {
		name = node.Prefix + ":" + name
	}
	builder.WriteString("<" + name)
	for _, attribute := range node.Attrs {
		builder.WriteString(" " + attribute.Expanded() + `="`)
		_ = xml.EscapeText(builder, []byte(attribute.Value))
		builder.WriteString(`"`)
	}
	if len(node.Children) == 0 {
		builder.WriteString("/>")
		return
	}
	builder.WriteString(">")
	for _, child := range node.Children {
		writeMathMLNode(builder, child)
	}
	builder.WriteString("</" + name + ">")
}
