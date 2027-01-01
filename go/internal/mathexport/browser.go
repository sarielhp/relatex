package mathexport

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/sarielhp/relatex/internal/authortex"
	"github.com/sarielhp/relatex/internal/mathtokens"
)

// MathFontFamily is HTML::MATH_FONT_FAMILY.
const MathFontFamily = `"Latin Modern Math", "STIX Two Math", math`

// AccentFamily is MathAccentFont::FAMILY.
const AccentFamily = "L2D Math Accents"

// AccentFile is the accent font's file name in the fonts/ folder beside the page: like the
// paper's own fonts it is linked as a file, never embedded as data (decision 058).
const AccentFile = "math-accents.otf"

// NarrowFamily and NarrowFile name the font of the accents TeX prints at their natural width (tools/build_accent_font):
// each sign with an advance of its own and TeX's gap below it.
const (
	NarrowFamily = "L2D Math Accents Narrow"
	NarrowFile   = "math-accents-narrow.otf"
)

// The accent signs over a base. TeX has no wide form of alwaysNarrow; one of eitherWidth is wide where the collector or
// the printed glyph says so (stretchy="true"); wideGap are the stretched signs that take a gap of their own (a browser
// sets an accent's ink on the letter's); fontSigns are those of the accent font: a browser stretches a sign only in the first
// font named, so that one the accent font lacks, as ←, is set in the font for mathematics.
const (
	alwaysNarrow = "¯˙¨´`˘˚̇̈̄́̀̆̊"
	eitherWidth  = "^ˆ˜→ˇ⃗̂̃̌"
	wideGap      = "‾^ˆ~˜→←↔ˇ⃗̂̃̌"
	fontSigns    = "^_~¨¯ˆˇ˘˙˜‾→⃗"
	primeSigns   = "′″‴⁗‵‶‷"
)

// accentResource is the accent font's bytes and its face for one repository root.
type accentResource struct {
	font, narrow, formula, script []byte
	face                          string
}

var (
	accentResources = map[string]accentResource{}
	accentLock      sync.Mutex
	stretchedMark   = regexp.MustCompile(`<m(?:over|under|underover)\b`)
)

type accentManifest struct {
	SHA256 string `json:"sha256"`
	// Source is the font the accents were made from, the page's font for formulas.
	Source string `json:"source_sha256"`
	Narrow struct {
		SHA256 string `json:"sha256"`
	} `json:"narrow"`
	Script struct {
		SHA256 string `json:"sha256"`
	} `json:"script"`
}

// loadAccentFont reads the fixed accent font, checked against its manifest, and its license.
// root is the repository root the resources are read from.
func loadAccentFont(root string) accentResource {
	directory := filepath.Join(root, "lib", "relatex", "fonts", "math-accents")
	manifestBytes, err := os.ReadFile(filepath.Join(directory, "math-accents.json"))
	if err != nil {
		fail("%v", err)
	}
	var manifest accentManifest
	if unmarshalErr := json.Unmarshal(manifestBytes, &manifest); unmarshalErr != nil {
		fail("%v", unmarshalErr)
	}
	license, err := os.ReadFile(filepath.Join(directory, "GUST-FONT-LICENSE.txt"))
	if err != nil {
		fail("%v", err)
	}
	return accentResource{font: pinnedFont(directory, AccentFile, manifest.SHA256),
		narrow:  pinnedFont(directory, NarrowFile, manifest.Narrow.SHA256),
		formula: pinnedFont(directory, FormulaFile, manifest.Source),
		script:  pinnedFont(directory, RoundhandFile, manifest.Script.SHA256),
		face: "/* Derived from Latin Modern; renamed " + AccentFamily + " and " + NarrowFamily + ".\n" + string(license) + "*/\n" +
			fontFace(AccentFamily, AccentFile) + fontFace(NarrowFamily, NarrowFile)}
}

// pinnedFont reads a font file and checks it against the manifest's hash.
func pinnedFont(directory, name, hash string) []byte {
	bytes, err := os.ReadFile(filepath.Join(directory, name))
	if err != nil {
		fail("%v", err)
	}
	sum := sha256.Sum256(bytes)
	if hex.EncodeToString(sum[:]) != hash {
		fail("Math accent font resource hash mismatch")
	}
	return bytes
}

func fontFace(family, file string) string {
	return "@font-face{font-family:'" + family + "';src:url(\"fonts/" + file +
		"\") format('opentype');font-weight:normal;font-style:normal;font-display:block;}"
}

// accentResourceFor is the accent font read once per repository root: roots never share a face.
func accentResourceFor(root string) accentResource {
	accentLock.Lock()
	defer accentLock.Unlock()
	if resource, ok := accentResources[root]; ok {
		return resource
	}
	resource := loadAccentFont(root)
	accentResources[root] = resource
	return resource
}

// AccentFace is MathAccentFont::FACE: the accent font's license and its face, which links
// the two fonts in fonts/ beside the page (WriteAccentFont).
func AccentFace(root string) string {
	return accentResourceFor(root).face
}

func hasStretchedMark(mathml string) bool {
	if stretchedMark.MatchString(mathml) {
		return true
	}
	return strings.ContainsAny(mathml, primeSigns) && hasScriptPrime(ParseRaw(mathml))
}

// hasScriptPrime reports a prime token in a script (under the script's mrow too).
func hasScriptPrime(node *Node) bool {
	if node.Text {
		return false
	}
	if node.Name == "msup" || node.Name == "msubsup" || node.Name == "munderover" {
		elements := node.Elements()
		if len(elements) > 0 && hasPrimeToken(elements[len(elements)-1]) {
			return true
		}
	}
	return slices.ContainsFunc(node.Elements(), hasScriptPrime)
}

func hasPrimeToken(node *Node) bool {
	return primeToken(node) || slices.ContainsFunc(node.Elements(), hasPrimeToken)
}

func primeToken(node *Node) bool {
	if node.Name != "mo" && node.Name != "mi" {
		return false
	}
	text, ok := node.TextValue()
	if !ok || text == "" {
		return false
	}
	for _, character := range text {
		if !strings.ContainsRune(primeSigns, character) {
			return false
		}
	}
	return true
}

var (
	tokens           = []string{"mi", "mn", "mo", "mtext", "ms"}
	cssUnits         = []string{"em", "ex", "px", "pt", "pc", "in", "cm", "mm"}
	signedAttributes = map[string]string{"mspace": "width", "mpadded": "lspace"}
	accentAttributes = map[string][]string{"mover": {"accent"}, "munder": {"accentunder"}, "munderover": {"accentunder", "accent"}}
	tablePadding     = map[string][2]string{"columnspacing": {"padding-inline-start", "padding-inline-end"},
		"rowspacing": {"padding-top", "padding-bottom"}}
)

// Project is BrowserMathML.project: older alphabet attributes projected to their Unicode
// characters (MathML Core only implements mathvariant="normal" on mi), on a detached copy, and
// cleaned for speech (decision 100).
func Project(root *Node) string { return ProjectAnnotated(root, "") }

// ProjectAnnotated is Project with the author's TeX, when known (""), as the formula's
// <annotation encoding="application/x-tex"> beside its presentation in <semantics>
// (decision 100). Browsers show a semantics element's first child only.
func ProjectAnnotated(root *Node, tex string) string {
	copied := root.Clone()
	joinStruck(copied)
	joinArrows(copied)
	operatorLetters(copied)
	styleFormula(copied)
	cleanSpeech(copied)
	if tex != "" {
		annotate(copied, tex)
	}
	return copied.String()
}

// TeXAnnotation is the encoding of the author's TeX annotation.
const TeXAnnotation = "application/x-tex"

// AuthorTeXOf returns shipped author TeX when status is "verified", else "".
func AuthorTeXOf(status, text string) string {
	if status != "verified" {
		return ""
	}
	return authortex.Shipped(text)
}

// FormulaTeXOf wraps formula TeX in its alignment environment when non-empty.
func FormulaTeXOf(text, environment string) string {
	if environment != "" {
		return "\\begin{" + environment + "}\n" + text + "\n\\end{" + environment + "}"
	}
	return text
}

// AnnotationOf is AnnotationTeX for a node a typed reader holds: the author TeX with its status, and the
// formula TeX with its environment ("" for a missing part).
func AnnotationOf(authorStatus, authorText, formulaText, environment string) string {
	if tex := AuthorTeXOf(authorStatus, authorText); tex != "" {
		return tex
	}
	return FormulaTeXOf(formulaText, environment)
}

func annotate(math *Node, tex string) {
	children := math.Elements()
	semantics := &Node{Name: "semantics", Parent: math}
	presentation := &Node{Name: "mrow", Parent: semantics}
	if len(children) == 1 && children[0].Name == "mrow" {
		presentation = children[0]
	} else {
		presentation.setElements(children)
	}
	annotation := newToken(semantics, "annotation", tex)
	annotation.SetAttribute("encoding", TeXAnnotation)
	semantics.setElements([]*Node{presentation, annotation})
	math.setElements([]*Node{semantics})
}

// styleFormula gives a formula the letters and styles the page draws it with.
func styleFormula(math *Node) {
	applyVariant(math, "", false)
	display, _ := math.RawAttribute("display")
	limitScripts(math, 0, display == "block")
}

func applyVariant(node *Node, outer string, hasOuter bool) {
	variant, has := node.Attribute("mathvariant")
	if !has {
		variant, has = outer, hasOuter
	}
	if slices.Contains(tokens, node.Name) && has {
		var builder strings.Builder
		for _, character := range strings.Join(node.Texts(), "") {
			base, _, encoded := decode(character, "", false)
			if encoded {
				builder.WriteRune(character)
				continue
			}
			if projected, ok := mathtokens.EncodeAlphabet(base, variant); ok {
				builder.WriteString(projected)
			} else {
				builder.WriteRune(character)
			}
		}
		node.SetText(builder.String())
		if node.Name == "mi" {
			node.SetAttribute("mathvariant", "normal")
		}
	}
	signedGeometry(node)
	fixedFence(node)
	fenceRoom(node)
	scriptedFence(node)
	wordFace(node)
	wordRoom(node)
	if node.Name == "mtable" {
		tableAlignment(node)
		tableBorders(node)
	}
	accentAttribute(node)
	levelSubscript(node)
	levelAccents(node)
	scriptPrime(node)
	for _, child := range node.Elements() {
		applyVariant(child, variant, has)
	}
}

// scriptPrime styles a token of primes in a script (under a script's mrow too) with the narrow
// font that holds the primes TeX printed for scripts.
func scriptPrime(node *Node) {
	if !primeToken(node) {
		return
	}
	for child := node; child.Parent != nil; child = child.Parent {
		parent := child.Parent
		switch parent.Name {
		case "msup", "msubsup", "munderover":
			elements := parent.Elements()
			if len(elements) > 0 && elements[len(elements)-1] == child {
				appendStyle(node, fmt.Sprintf("font-family:'%s',%s", NarrowFamily, MathFontFamily))
				return
			}
		}
	}
}

func signedGeometry(node *Node) {
	attribute, ok := signedAttributes[node.Name]
	if !ok {
		return
	}
	source, present := node.Attribute(attribute)
	if !present {
		return
	}
	length := NewLength(source, false)
	if !(length.Value < 0) {
		return
	}
	css := cssLength(length, 1)
	node.SetAttribute(attribute, "0pt")
	if node.Name == "mspace" {
		appendStyle(node, "margin-inline-start:"+css)
	} else {
		appendStyle(node, "position:relative;inset-inline-start:"+css)
	}
}

// appendStyle appends CSS declarations to node's style attribute without overwriting existing
// styles or emitting a leading semicolon.
func appendStyle(node *Node, declaration string) {
	declaration = strings.Trim(strings.TrimSpace(declaration), ";")
	if declaration == "" {
		return
	}
	existing := strings.TrimRight(strings.TrimSpace(node.Get("style")), ";")
	if existing == "" {
		node.SetAttribute("style", declaration)
		return
	}
	node.SetAttribute("style", existing+";"+declaration)
}

// cssLength is BrowserMathML.css_length.
func cssLength(length Length, scale float64) string {
	amount := length.Value * scale
	if length.Unit == "mu" {
		return FormatG(amount/18, 10) + "em"
	}
	if !slices.Contains(cssUnits, length.Unit) {
		fail("Unsupported browser mathematical length: %s", length.Unit)
	}
	return FormatG(amount, 10) + length.Unit
}

func tableAlignment(table *Node) {
	if table.Has("columnspacing") || table.Has("rowspacing") {
		appendStyle(table, "border-spacing:0")
	}
	rows := table.Elements()
	columns := 0
	for _, row := range rows {
		columns = max(columns, len(row.Elements()))
	}
	for rowIndex, row := range rows {
		for column, cell := range row.Elements() {
			align := Alignment(table, row, cell, column, "columnalign")
			style := "text-align:" + align
			// Chromium's math row handles CSS 'center' and 'right' as left alignment. Its legacy values
			// work; other engines retain the preceding standard CSS.
			if align != "left" {
				style += ";text-align:-webkit-" + align
			}
			if cell.Has("rowalign") || row.Has("rowalign") || table.Has("rowalign") {
				vertical := Alignment(table, row, cell, column, "rowalign")
				if vertical == "center" {
					vertical = "middle"
				}
				style += ";vertical-align:" + vertical
			}
			style += paddingStyle(table, "columnspacing", column, columns)
			style += paddingStyle(table, "rowspacing", rowIndex, len(rows))
			appendStyle(cell, style)
		}
	}
}

func paddingStyle(table *Node, axis string, position, count int) string {
	if !table.Has(axis) {
		return ""
	}
	indexes := [2]int{position - 1, position}
	present := [2]bool{position != 0, position != count-1}
	var builder strings.Builder
	for side, name := range tablePadding[axis] {
		var length *Length
		if present[side] {
			length = Spacing(table, axis, indexes[side])
		}
		if length != nil && length.Value < 0 {
			fail("Negative matrix %s is unsupported by browser padding", axis)
		}
		value := "0pt"
		if length != nil {
			value = cssLength(*length, 0.5)
		}
		builder.WriteString(";" + name + ":" + value)
	}
	return builder.String()
}

func accentAttribute(node *Node) {
	names, ok := accentAttributes[node.Name]
	if !ok {
		return
	}
	for index, name := range names {
		decoration := node.Element(index + 2)
		if decoration == nil || decoration.Name != "mo" {
			continue
		}
		markAccent(node, name, decoration)
	}
}

func markAccent(node *Node, name string, decoration *Node) {
	explicit, hasExplicit := node.Attribute(name)
	text, hasText := decoration.TextValue()
	over := name == "accent"
	inferred := hasText && (strings.Contains(accentGlyphs[name], text) || over && strings.Contains(alwaysNarrow, text) || !over && arrowUnder(text, decoration))
	if hasExplicit && explicit != "true" || !hasExplicit && !inferred {
		return
	}
	node.SetAttribute(name, "true")
	if over && narrowAccent(text, decoration.Get("stretchy")) {
		decoration.SetAttribute("stretchy", "false")
		appendStyle(decoration, fmt.Sprintf("font-family:'%s',%s", NarrowFamily, MathFontFamily))
		appendStyle(decoration, "margin-bottom:"+narrowGap(text))
		return
	}
	if !decoration.Has("stretchy") {
		decoration.SetAttribute("stretchy", "true")
	}
	if strings.Contains(fontSigns, text) {
		appendStyle(decoration, fmt.Sprintf("font-family:'%s',%s", AccentFamily, MathFontFamily))
	} else {
		appendStyle(decoration, "font-family:"+MathFontFamily)
	}
	switch bar := barAtSign(node, text); {
	case bar && over:
		appendStyle(decoration, "margin-bottom:"+barAtSignGap)
	case bar:
		appendStyle(decoration, "margin-top:"+barAtSignGap)
	case over && text != "" && strings.Contains(wideGap, text):
		appendStyle(decoration, "margin-bottom:"+gapOver(text))
	}
}

// The gaps under wide signs: that of an arrow, whose head TeX lets all but touch the letters (papers2/0256), and that of any other.
const (
	arrowGap = "calc(0.03em + 1px)"
	signGap  = "calc(0.13em + 1px)"
)

// wideAccentCSS moves a wide accent and a line toward its letter by what the browser adds to the gap: it rounds the ends of both up to
// whole pixels, and the pixel of signGap comes to it. An arrow keeps its room (papers/0085).
const wideAccentCSS = "mover[accent='true']>mo[style*='" + signGap + "']{position:relative;top:.07em}"

// gapOver is the room between a wide sign and what it stands over: the browser rounds the height of a letter to whole pixels, so that a small
// accent could touch it: hence a pixel more, for the narrow accents too.
func gapOver(sign string) string {
	switch sign {
	case "→", "←", "↔":
		return arrowGap
	}
	return signGap
}

// narrowGap is the room between a narrow accent and its letter: the pixel of gapOver. The bar stands 0.05 em higher in the font than TeX sets it
// over a letter, the other accents where TeX does (papers6/0598). It is lowered by 0.03 em only: over small letters, at some places between two
// pixels, all of it left 0.018 em (papers5/1354).
func narrowGap(sign string) string {
	if sign == "¯" {
		return "calc(1px - 0.03em)"
	}
	return "1px"
}

// narrowAccent says whether TeX printed the sign over a base at its natural width.
func narrowAccent(sign, stretchy string) bool {
	if sign == "" || len([]rune(sign)) != 1 {
		return false
	}
	return strings.Contains(alwaysNarrow, sign) || stretchy != "true" && strings.Contains(eitherWidth, sign)
}

func fixedFence(node *Node) {
	fence, size := FenceBox(node)
	if fence == nil {
		return
	}
	css := cssLength(size, 1)
	fence.SetAttribute("minsize", css)
	fence.SetAttribute("maxsize", css)
}

var alignments = map[string][]string{"columnalign": {"left", "center", "right"}, "rowalign": {"top", "center", "bottom", "baseline"}}

// Alignment is MathTablePresentation.alignment: a cell overrides its row, a row its table.
func Alignment(table, row, cell *Node, column int, axis string) string {
	tableIndex, rowIndex := column, column
	if axis != "columnalign" {
		tableIndex, rowIndex = slices.Index(table.Elements(), row), 0
	}
	value, ok := cell.Attribute(axis)
	if !ok {
		value, ok = item(row, axis, rowIndex)
	}
	if !ok {
		value, ok = item(table, axis, tableIndex)
	}
	if !ok {
		value = map[string]string{"columnalign": "center", "rowalign": "baseline"}[axis]
	}
	if !slices.Contains(alignments[axis], value) {
		fail("Unsupported matrix %s: %s", axis, value)
	}
	return value
}

// Spacing is MathTablePresentation.spacing: the length at an index, or nil.
func Spacing(table *Node, axis string, index int) *Length {
	value, ok := item(table, axis, index)
	if !ok {
		return nil
	}
	length := NewLength(value, false)
	return &length
}

// item is MathTablePresentation.item: the index-th of a space-separated list, the last one
// past its end.
func item(node *Node, axis string, index int) (string, bool) {
	value, ok := node.Attribute(axis)
	if !ok {
		return "", false
	}
	values := strings.Fields(value)
	if len(values) == 0 {
		fail("Empty mathematical table attribute")
	}
	if index >= 0 && index < len(values) {
		return values[index], true
	}
	return values[len(values)-1], true
}
