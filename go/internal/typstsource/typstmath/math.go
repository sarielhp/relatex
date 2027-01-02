package typstmath

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mathml"
	"github.com/sarielhp/relatex/internal/mathtokens"
	"github.com/sarielhp/relatex/internal/stagefail"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// mathNames is TypstSourceMath::NAMES: symbol names checked against the installed Typst; any
// other character is written as itself, which every Typst version accepts.
var mathNames = map[string]string{
	"α": "alpha", "β": "beta", "γ": "gamma", "δ": "delta", "ε": "epsilon",
	"ϵ": "epsilon.alt", "ζ": "zeta", "η": "eta", "θ": "theta", "ϑ": "theta.alt",
	"ι": "iota", "κ": "kappa", "λ": "lambda", "μ": "mu", "ν": "nu", "ξ": "xi",
	"π": "pi", "ρ": "rho", "ϱ": "rho.alt", "σ": "sigma", "ς": "sigma.alt",
	"τ": "tau", "υ": "upsilon", "φ": "phi", "ϕ": "phi.alt", "χ": "chi",
	"ψ": "psi", "ω": "omega", "Γ": "Gamma", "Δ": "Delta", "Θ": "Theta",
	"Λ": "Lambda", "Ξ": "Xi", "Π": "Pi", "Σ": "Sigma", "Υ": "Upsilon", "Φ": "Phi",
	"Ψ": "Psi", "Ω": "Omega", "∈": "in", "∉": "in.not", "⊂": "subset",
	"⊆": "subset.eq", "⊃": "supset", "⊇": "supset.eq", "∪": "union", "×": "times",
	"⋅": "dot.op", "∑": "sum", "∏": "product", "∫": "integral", "∂": "partial",
	"∇": "nabla", "±": "plus.minus", "∓": "minus.plus", "≈": "approx",
	"∼": "tilde.op", "≡": "equiv", "∀": "forall", "∃": "exists", "¬": "not",
	"∧": "and", "∨": "or", "∘": "compose", "…": "dots.h", "⋯": "dots.c",
	"⋮": "dots.v", "⋱": "dots.down", "∞": "oo", "∅": "emptyset", "ℓ": "ell",
	"→": "->", "←": "<-", "↔": "<->", "⇒": "=>", "⇐": "arrow.l.double",
	"⇔": "<=>", "↦": "|->", "↑": "arrow.t", "↓": "arrow.b", "∥": "parallel",
	"∖": "without", "⟨": "chevron.l", "⟩": "chevron.r", "⌊": "floor.l",
	"⌋": "floor.r", "⌈": "ceil.l", "⌉": "ceil.r", "≤": "<=", "≥": ">=",
	"≠": "!=", "≪": "<<", "≫": ">>", "≺": "prec", "≻": "succ", "⊢": "tack.r",
	"⋃": "union.big", "⊔": "union.sq", "⋀": "and.big",
	"⋁": "or.big", "†": "dagger", "‡": "dagger.double", "⋆": "star.op",
	"∗": "ast.op", "•": "bullet", "⊤": "top", "⊥": "bot", "≲": "lt.tilde",
	"≳": "gt.tilde", "−": "-", "‖": "||",
	// \imath, \jmath: the model records the italic dotless letters (U+1D6A4, U+1D6A5).
	"𝚤": "dotless.i", "𝚥": "dotless.j",
}

// mathEscaped are the characters with a meaning of their own in Typst math.
const mathEscaped = "\\#$\"_^&/@';~"

var (
	accents      = map[string]string{"^": "hat", "ˆ": "hat", "˜": "tilde", "~": "tilde", "¯": "macron", "‾": "overline", "→": "arrow", "˙": "dot", "¨": "dot.double", "˘": "breve", "ˇ": "caron", "⏞": "overbrace", "⎴": "overbracket", "⏜": "overparen", "˚": "circle", "´": "acute", "`": "grave", "←": "arrow.l", "↔": "arrow.l.r"}
	underAccents = map[string]string{"_": "underline", "‾": "underline", "⏟": "underbrace", "⎵": "underbracket", "⏝": "underparen"}
	operators    = []string{"arccos", "arcsin", "arctan", "arg", "cos", "cosh", "cot", "coth", "csc", "deg", "det", "dim", "exp",
		"gcd", "hom", "inf", "ker", "lg", "lim", "liminf", "limsup", "ln", "log", "max", "min", "mod", "sec", "sin", "sinh",
		"sup", "tan", "tanh", "tr"}
	large = []string{"∑", "∏", "⋃", "⋂", "⋀", "⋁", "⨁", "⨂", "⨆", "∐", "lim", "max", "min", "sup", "inf", "liminf", "limsup"}
	// alphabetKinds maps a mathtokens alphabet variant to the style function used here.
	alphabetKinds = map[string]string{
		"": "", "italic": "", "bold": "bold", "bold-italic": "bolditalic",
		"script": "cal", "bold-script": "boldcal", "fraktur": "frak",
		"double-struck": "bb", "bold-fraktur": "boldfrak", "sans-serif": "sans",
		"bold-sans-serif": "sansbold", "sans-serif-italic": "sansitalic",
		"sans-serif-bold-italic": "sansbolditalic", "monospace": "mono",
	}
	// styledWrappers are the Typst functions nested around a styled argument, inner first.
	styledWrappers = map[string][]string{
		"bolditalic": {"italic", "bold"}, "boldcal": {"cal", "bold"},
		"boldfrak": {"frak", "bold"}, "sansbold": {"sans", "bold"},
		"sansitalic": {"sans", "italic"}, "sansbolditalic": {"sans", "italic", "bold"},
	}
)

var (
	operatorToken = regexp.MustCompile(`\A"([a-z]+)"\z`)
	wordToken     = regexp.MustCompile(`\A(?:upright\(([\p{L}\p{N}])\)|"([^"\\]*)")\z`)
	quotedToken   = regexp.MustCompile(`\A"([^"\\]*)"\z`)
	// NumberText is a plain decimal number, a display tag without parentheses.
	NumberText  = regexp.MustCompile(`\A[0-9.]+\z`)
	asciiAlnum  = regexp.MustCompile(`\A[A-Za-z0-9]\z`)
	asciiLetter = regexp.MustCompile(`\A[A-Za-z]\z`)
)

// atom patterns: what Typst takes as one atom when a script attaches to it.
var (
	closer    = regexp.MustCompile(`\A(?:[)\]}|]|\|\||\\.)\z`)
	atomText  = regexp.MustCompile(`\A(?:[\p{L}\p{N}.']+|[a-z.]+\([^()]*\)|"[^"]*")\z`)
	callStart = regexp.MustCompile(`\A[a-z.]+\(`)
	single    = regexp.MustCompile(`\A[\p{L}\p{N}*]\z|\A[0-9]+\z`)
)

// MathWriter is TypstSourceMath: MathML (as LuaMML writes it) to the Typst math an author
// would type: `cal(C) subset RR^(n+1)`, not a layout reproduction. Unsupported markup is a
// failure; the caller degrades.
type MathWriter struct {
	// size is the size Typst sets the part in that is being written.
	size mathSize
	// whole is the size Typst sets the whole formula in.
	whole        mathSize
	displayCount int
	// TextWidth is the container width for a recorded display width; zero uses the
	// writer's default text width.
	TextWidth float64
	// Pictures are the drawings the display formulas hold.
	Pictures Pictures
	// lost is what the last conversion left out though it wrote the formula, "" for nothing (TakeLost).
	lost string
	// noRun are the spaces of runs that hold a negative one: such a run is measured once.
	noRun map[*xmltree.Node]bool
}

// TakeLost is what the last conversion left out of the formula it wrote, "" for nothing; it is told once.
func (m *MathWriter) TakeLost() string {
	lost := m.lost
	m.lost = ""
	return lost
}

func parseMath(mathml string) *xmltree.Node {
	root, err := xmltree.Parse(mathexport.StretchedArrows(mathml))
	if err != nil {
		return nil
	}
	return root
}

// Convert is TypstSourceMath#convert: a formula set as its MathML says, a display or a formula in a line.
func (m *MathWriter) Convert(mathml string) string {
	return m.convert(mathml, false)
}

// ConvertInLine is Convert for a formula Typst sets in a line of text; a display there (one TeX set in a cell of a
// table, papers5/1263) keeps its size.
func (m *MathWriter) ConvertInLine(mathml string) string {
	return m.convert(mathml, true)
}

func (m *MathWriter) convert(mathml string, inLine bool) string {
	m.lost = ""
	root := parseMath(mathml)
	if root == nil || root.Name != "math" {
		stagefail.Fail("Unsupported MathML root")
	}
	children := root.Elements()
	display := root.Attrs["display"] == "block"
	m.whole = textSize
	if display && !inLine {
		m.whole = displaySize
	}
	m.size = m.whole
	if display {
		return m.inSize(displaySize, children)
	}
	if len(children) == 1 && children[0].Name == "mstyle" && children[0].Attrs["displaystyle"] == "true" {
		if text, ok := m.breakableDisplay(children[0].Elements()); ok {
			return text
		}
	}
	return m.grownFences(root, m.sequence(children))
}

// Rows is TypstSourceMath#rows: an alignment's rows, each row's cells without its tag;
// false when the MathML is no single table.
func (m *MathWriter) Rows(mathml string) ([][]string, bool) {
	m.lost = ""
	root := parseMath(mathml)
	if root == nil {
		return nil, false
	}
	children := root.Elements()
	index := slices.IndexFunc(children, func(child *xmltree.Node) bool { return child.Name == "mtable" })
	if len(children) != 1 || index < 0 {
		return nil, false
	}
	m.size, m.whole = displaySize, displaySize
	result := [][]string{}
	for _, row := range children[index].Elements() {
		result = append(result, m.rowCells(row))
	}
	return result, true
}

// LabelTags returns the :equation-label cells' texts, one per row of the formula's table
// ("" for an unlabelled row); outside a single table, each label cell in document
// order. rows drops those cells from the body, so a display whose tag stands only
// there (a multline's row, papers3/0846) takes its number from here.
func (m *MathWriter) LabelTags(mathml string) []string {
	root := parseMath(mathml)
	if root == nil {
		return nil
	}
	children := root.Elements()
	if index := slices.IndexFunc(children, func(child *xmltree.Node) bool { return child.Name == "mtable" }); len(children) == 1 && index >= 0 {
		tags := []string{}
		for _, row := range children[index].Elements() {
			text := ""
			for _, cell := range row.Elements() {
				if cell.Attrs["intent"] == ":equation-label" {
					text = strtext.Strip(cell.Content())
				}
			}
			tags = append(tags, text)
		}
		return tags
	}
	tags := []string{}
	var walk func(node *xmltree.Node)
	walk = func(node *xmltree.Node) {
		for _, child := range node.Elements() {
			if child.Attrs["intent"] == ":equation-label" {
				tags = append(tags, strtext.Strip(child.Content()))
			}
			walk(child)
		}
	}
	walk(root)
	return tags
}

func (m *MathWriter) sequence(nodes []*xmltree.Node) string {
	return joinTokens(m.sequenceTokens(nodes), slices.ContainsFunc(nodes, boxedWords))
}

// spacedRows puts what a plain row that ends in a space holds in the place of the row, for the space at the end of a
// sequence is dropped and this one has something after it: x \mathrel{\mathcal R} y (decision 220).
func spacedRows(nodes []*xmltree.Node) []*xmltree.Node {
	var spread []*xmltree.Node
	for index, node := range nodes {
		inner := node.Elements()
		if node.Name != "mrow" || len(node.Attrs) > 0 || len(inner) < 2 || inner[len(inner)-1].Name != "mspace" || index == len(nodes)-1 {
			spread = append(spread, node)
			continue
		}
		spread = append(spread, unpackedRow(node, inner)...)
	}
	return spread
}

// sequenceTokens renders a sequence to its Typst math tokens before joining.
func (m *MathWriter) sequenceTokens(nodes []*xmltree.Node) []string {
	if text, ok := dotStack(nodes); ok {
		return []string{text}
	}
	if text, ok := m.stackedAlignment(nodes); ok {
		return []string{text}
	}
	nodes = spacedRows(nodes)
	tokens := []string{}
	chunk := []bool{}
	bare := map[int]bool{} // the texts without a box
	for index := 0; index < len(nodes); {
		if size, ok := sizeSwitch(nodes[index]); ok {
			tokens = append(tokens, m.inSize(size, nodes[index+1:]))
			chunk = append(chunk, false)
			break
		}
		if text, consumed, ok := m.compositeAt(nodes, index); ok {
			tokens = append(tokens, text)
			chunk = append(chunk, false)
			index += consumed
			continue
		}
		text := m.nodeAt(nodes, index)
		if index > 0 && wordsToken.MatchString(text) && spacedBracket(nodes[index-1]) {
			tokens, chunk = append(tokens, "thin"), append(chunk, false)
		}
		if index+1 < len(nodes) {
			text = spaceBeforeWords(nodes[index], nodes[index+1], text)
		}
		tokens = append(tokens, text)
		chunk = append(chunk, positionedChunk(nodes[index]))
		bare[len(tokens)-1] = nodes[index].Name == "mtext"
		index++
	}
	present, positioned := joinWords(tokens, chunk, bare)
	present = mergeEmptyScripts(present, positioned)
	merged := mergeWords(present)
	for index, token := range merged {
		merged[index] = operatorWord(token)
	}
	return dropTrailingSpaceTokens(merged)
}

// compositeAt returns the token of a construct of several nodes that starts at an index (a group, a binomial, a grid, a cases stack,
// a delimited table or a run of spaces), and how many nodes it takes.
func (m *MathWriter) compositeAt(nodes []*xmltree.Node, index int) (string, int, bool) {
	if text, consumed, ok := m.groupAt(nodes, index); ok {
		return text, consumed, true
	}
	if text, consumed, ok := m.binomAt(nodes, index); ok {
		return text, consumed, true
	}
	if text, consumed, ok := m.gridAt(nodes, index); ok {
		return text, consumed, true
	}
	if text, consumed, ok := m.casesStackAt(nodes, index); ok {
		return text, consumed, true
	}
	if consumed, text := m.delimitedTable(nodes, index); consumed > 0 {
		return text, consumed, true
	}
	return m.spaceRunAt(nodes, index)
}

// operatorWord: an operator name set letter by letter (\log in some fonts) is the operator.
func operatorWord(token string) string {
	if match := operatorToken.FindStringSubmatch(token); match != nil && slices.Contains(operators, match[1]) {
		return match[1]
	}
	return token
}

// mergeWords: \mathrm{if} or a URL arrives letter by letter: adjacent upright letters and
// quoted pieces are one word. So is its last letter, which carries the word's exponent or index (cm², papers2/0271):
// written by itself it stood apart from the word, as Typst sets space around a word.
func mergeWords(tokens []string) []string {
	merged := []string{}
	for _, token := range tokens {
		match := wordToken.FindStringSubmatch(token)
		if match == nil {
			if word, ok := scriptedWord(merged, token); ok {
				merged[len(merged)-1] = word
				continue
			}
			merged = append(merged, token)
			continue
		}
		word := match[2]
		if strings.HasPrefix(token, "upright(") {
			word = match[1]
		}
		if len(merged) > 0 {
			if previous := quotedToken.FindStringSubmatch(merged[len(merged)-1]); previous != nil {
				merged[len(merged)-1] = `"` + previous[1] + word + `"`
				continue
			}
		}
		if strings.HasPrefix(token, "upright(") {
			merged = append(merged, `"`+word+`"`)
		} else {
			merged = append(merged, token)
		}
	}
	return merged
}

// attachableToken: a token a script can hang on: an atom and not a named space.
func attachableToken(token string) bool {
	return !spaceNames[token] && !strings.HasPrefix(token, "#h(") && atom(token)
}

// matchingClose: the fence a delimited table's closing operator must be.
// matDelimiters are Typst's names of a matrix's fences: a delimiter is one character, so ‖ is itself.
var matDelimiters = map[string]string{"(": `"("`, "[": `"["`, "|": `"|"`, "‖": `"‖"`, "{": `"{"`}

var matchingClose = map[string]string{"(": ")", "[": "]", "{": "}", "|": "|", "‖": "‖"}

// tableBetweenSpaces is a node that is a table, or the table of a row that holds nothing else but the printed spaces at its sides (an
// array with column distances of its own); nil for any other.
func tableBetweenSpaces(node *xmltree.Node) *xmltree.Node {
	if node.Name == "mtable" {
		return node
	}
	if node.Name != "mrow" {
		return nil
	}
	var table *xmltree.Node
	for _, child := range node.Elements() {
		switch {
		case child.Name == "mtable" && table == nil:
			table = child
		case child.Name != "mspace":
			return nil
		}
	}
	return table
}

// delimitedTable: (matrix), [matrix], {cases written as a brace and an array.
func (m *MathWriter) delimitedTable(nodes []*xmltree.Node, index int) (int, string) {
	if index+1 >= len(nodes) || nodes[index].Name != "mo" {
		return 0, ""
	}
	open, table := nodes[index], tableBetweenSpaces(nodes[index+1])
	if table == nil {
		return 0, ""
	}
	if frame := table.Attrs["frame"]; frame != "" && frame != "none" {
		return 0, "" // Typst's mat has no line at its sides: the table is written between the plain fences
	}
	var closing *xmltree.Node
	if index+2 < len(nodes) {
		closing = nodes[index+2]
	}
	if open.Content() == "{" && (closing == nil || closing.Name != "mo" || closing.Content() != "}") {
		if ruled, ok := m.linedTable(table, openBrace); ok {
			return 2, ruled
		}
		return 2, m.matrixSize(tableCells(table)).written("cases(" + m.tableRows(table, casesGap(table), ", ") + ")")
	}
	if closing == nil || closing.Name != "mo" || closing.Content() != matchingClose[open.Content()] {
		// The node after the table is no close of this fence: a ";" between two
		// bracketed stacks (papers4/1159: [stack; stack]) stays a token of the
		// sequence, its stacks plain mats between the plain fences.
		return 0, ""
	}
	delimiter, ok := matDelimiters[open.Content()]
	if !ok {
		return 0, ""
	}
	if ruled, ok := m.linedTable(table, delimiter); ok {
		return 3, ruled
	}
	return 3, m.matrixSize(tableCells(table)).written("mat(delim: " + delimiter + ", " + m.tableRows(table, ", ", "; ") + ")")
}

func (m *MathWriter) tableRows(table *xmltree.Node, cellSeparator, rowSeparator string) string {
	rows, size := []string{}, m.matrixSize(tableCells(table))
	for _, row := range table.Elements() {
		cells := []string{}
		for _, cell := range row.Elements() {
			cells = append(cells, argument(m.cell(size, cell.Elements())))
		}
		rows = append(rows, strings.Join(cells, cellSeparator))
	}
	return strings.Join(rows, rowSeparator)
}

// padded writes an mpadded: a frame, a drawing, underlined words, an array of placed entries, or what it holds.
func (m *MathWriter) padded(element *xmltree.Node) string {
	if frame, ok := m.framed(element); ok {
		return frame
	}
	if frames, ok := m.framesWithin(element); ok {
		return frames
	}
	if lines, ok := m.linesFromTop(element); ok {
		return lines
	}
	if drawing, ok := m.ruleDrawing(element); ok {
		return drawing
	}
	if words, ok := m.linedWords(element); ok {
		return words
	}
	if grid, ok := m.ruledGrid(element); ok {
		return grid
	}
	if grid, ok := m.arrayOf(element); ok && grid.apart() {
		return grid.mat("#none")
	}
	if stroke := (&drawing{}); Length(element.Attrs["width"]) == 0 && stroke.collect(element, 0, 0) && len(stroke.rules) > 0 && len(stroke.entries) == 0 {
		return ""
	}
	return m.sequence(rowOf(element))
}

func (m *MathWriter) node(element *xmltree.Node) string {
	switch element.Name {
	case "mi":
		return m.identifier(element)
	case "mn":
		return m.number(element)
	case "mo":
		return drawnSign(element)
	case "mtext":
		return styledWords(element, mathText(element.Content()))
	case "mpadded":
		if lines, ok := m.wordLines(element); ok {
			return lines
		}
		return m.padded(element)
	case "mrow":
		if sign, ok := bigSign(element); ok {
			return sign
		}
		return m.grownFences(element, m.sequence(element.Elements()))
	case "mstyle":
		return m.style(element)
	case "mspace":
		return space(element)
	case "mphantom":
		return "#hide($" + balance(m.sequence(element.Elements())) + "$)" // white on the bare page (decision 208): its room is printed
	case "none":
		return ""
	case pictureElement:
		return element.Content()
	case "msub", "msup", "msubsup":
		return m.scripts(element)
	case "munder", "mover", "munderover":
		return m.limits(element)
	case "mfrac":
		if isBinom(element) {
			// Without the fences a zero-thickness fraction is a rule-less stack.
			return "mat(delim: #none, " + argument(m.partOf(element, 0)) + "; " + argument(m.partOf(element, 1)) + ")"
		}
		return "frac(" + argument(m.partOf(element, 0)) + ", " + argument(m.partOf(element, 1)) + ")"
	case "msqrt":
		return "sqrt(" + argument(m.sequence(element.Elements())) + ")"
	case "mroot":
		// \sqrt[n]{x}: Typst's root(index, radicand) prints the index, the radical and x.
		return "root(" + argument(m.sized(smallestSize, func() string { return m.child(element, 1) })) + ", " + argument(m.child(element, 0)) + ")"
	case mathml.StrikeElement:
		return m.struck(element)
	case "mmultiscripts":
		return m.multiScripts(element)
	case "mtable":
		if ruled, ok := m.linedTable(element, "#none"); ok {
			return ruled
		}
		if name, content, label, labelled, ok := m.braceTable(element); ok {
			if labelled {
				return name + "(" + argument(content) + ", " + argument(label) + ")"
			}
			return name + "(" + argument(content) + ")"
		}
		if isAlignmentClass(element.Attrs["class"]) || isAlignedColumns(element.Attrs["columnalign"]) {
			return m.alignmentRows(element)
		}
		if cell := soleCell(element); cell != nil {
			return m.alignedCell(cell)
		}
		return m.matrixSize(tableCells(element)).written("mat(delim: #none, " + m.tableRows(element, ", ", "; ") + ")")
	}
	stagefail.Fail("Unsupported MathML element %s", element.Name)
	return ""
}

// partOf writes a part of a fraction.
func (m *MathWriter) partOf(element *xmltree.Node, index int) string {
	return m.sized(m.size.part(), func() string { return m.child(element, index) })
}

func (m *MathWriter) child(element *xmltree.Node, index int) string {
	children := element.Elements()
	if index >= len(children) {
		stagefail.Fail("Incomplete MathML %s", element.Name)
	}
	return m.node(children[index])
}

func (m *MathWriter) identifier(element *xmltree.Node) string {
	text := strtext.Strip(element.Content())
	if text == "" {
		return ""
	}
	variant := element.Attrs["mathvariant"]
	if parts, mixed := letterWithOperators(text); mixed {
		// N{=}2 reaches the model as one mi "N=": the letter and its relation are set apart.
		written := make([]string, len(parts))
		for index, part := range parts {
			written[index] = identifierText(part, variant)
			if !letter(part) {
				written[index] = operator(part)
			}
		}
		return strings.Join(written, " ")
	}
	return identifierText(text, variant)
}

// letterWithOperators: an identifier text of one letter and other characters that are no letters (a relation or
// a bracket glued on by a braced group), as its characters.
func letterWithOperators(text string) ([]string, bool) {
	parts := []string{}
	letters, others := 0, 0
	for _, char := range text {
		parts = append(parts, string(char))
		switch {
		case letter(string(char)):
			letters++
		case unicode.IsSymbol(char) || unicode.IsPunct(char):
			others++
		}
	}
	return parts, letters == 1 && others > 0 && letters+others == len(parts)
}

func identifierText(text, variant string) string {
	if variant == "bold" {
		return boldIdentifier(text)
	}
	upright := variant == "normal"
	letters := 0
	for _, char := range text {
		if letter(string(char)) {
			letters++
		}
	}
	if letters > 1 {
		return lettersOf(text, upright)
	}
	return symbol(text, upright)
}

func (m *MathWriter) number(element *xmltree.Node) string {
	text := strtext.Strip(element.Content())
	if NumberText.MatchString(text) {
		return text
	}
	return lettersOf(text, true)
}

// lettersOf is TypstSourceMath#letters: a multi-letter identifier: an operator name (sin), a
// styled word (bold("KD")) or upright text. Mixed-variant runs (𝔼𝑓) split per character so
// trailing italic letters are not absorbed into the leading alphabet call.
func lettersOf(text string, upright bool) string {
	kinds := []string{}
	var plain strings.Builder
	for _, char := range text {
		style := decompose(string(char))
		if !slices.Contains(kinds, style[0]) {
			kinds = append(kinds, style[0])
		}
		plain.WriteString(style[1])
	}
	word := plain.String()
	unstyled := len(kinds) == 1 && kinds[0] == ""
	switch {
	case unstyled && slices.Contains(operators, word):
		return word
	case unstyled && slices.Contains([]string{"Re", "Im", "Pr"}, word):
		return "op(" + Quote(word) + ")"
	case unstyled && (upright || strtext.Size(word) > 1):
		return Quote(word)
	case len(kinds) == 1 && kinds[0] != "":
		return styledCall(kinds[0], Quote(word))
	}
	parts := make([]string, 0, len(text))
	for _, char := range text {
		parts = append(parts, symbol(string(char), upright))
	}
	return strings.Join(parts, " ")
}

func styledKinds(kinds []string) int {
	count := 0
	for _, kind := range kinds {
		if kind != "" {
			count++
		}
	}
	return count
}

func symbol(char string, upright bool) string {
	style := decompose(char)
	kind, base := style[0], style[1]
	name, named := mathNames[base]
	if !named {
		name = base
	}
	if !named && !asciiAlnum.MatchString(base) {
		name = mathEscape(name)
	}
	if upright && kind == "" && base == "*" {
		// A text-font star (\operatorname{*}, \mathrm{*}) prints ASCII U+002A; Typst's
		// raw `*` is the asterisk operator U+2217.
		name = `\*`
	}
	if radicalSigns[base] {
		name = Quote(base)
	}
	if upright && kind == "" && asciiLetter.MatchString(base) {
		name = "upright(" + name + ")"
	}
	if kind == "bold" && asciiLetter.MatchString(base) && boldUprightBlock(char) {
		// \mathbf: Typst's bold(x) is bold italic; the bold upright block is upright.
		return "bold(upright(" + name + "))"
	}
	if kind != "" {
		return styledCall(kind, name)
	}
	return name
}

// styledCall: a styled letter as Typst writes it. Typst has no bold script, bold fraktur or
// bold sans alphabet function; nesting bold selects those glyphs (checked against the
// installed Typst: bold(cal(W)) extracts as U+1D4E6, where cal(W) alone is U+1D4B2).
func styledCall(kind, arg string) string {
	functions, wrapped := styledWrappers[kind]
	if !wrapped {
		return kind + "(" + arg + ")"
	}
	for _, function := range functions {
		arg = function + "(" + arg + ")"
	}
	return arg
}

// boldUprightBlock: a character of the bold upright alphabet (U+1D400..U+1D433), where \mathbf puts Latin letters.
func boldUprightBlock(char string) bool {
	code := []rune(char)[0]
	return code >= 0x1D400 && code <= 0x1D433
}

// decompose: a math alphanumeric character as [style function or "", plain character],
// using the shared alphabet tables. Special characters mathNames names directly (ℓ, the
// dotless letters 𝚤 𝚥) keep their identity.
func decompose(char string) [2]string {
	if _, named := mathNames[char]; named {
		return [2]string{"", char}
	}
	runes := []rune(char)
	if len(runes) != 1 {
		return [2]string{"", char}
	}
	base, variant, ok := mathtokens.DecodeAlphabet(runes[0])
	if !ok {
		return [2]string{"", char}
	}
	return [2]string{alphabetKinds[variant], base}
}

func letter(char string) bool {
	for _, current := range decompose(char)[1] {
		if unicode.IsLetter(current) {
			return true
		}
	}
	return false
}
