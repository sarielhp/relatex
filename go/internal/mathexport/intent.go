package mathexport

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/mathintent"
)

// MathML 4 intent from the author's TeX (decision 109). The source names a concept
// (mathintent.Read counts \binom, \lfloor, \abs defined as a bar pair, \frac{dy}{dx}, A^\top...);
// the page's MathML is searched for the constructs that concept typesets; only when the two counts
// agree does each construct get its intent, so a construct the source does not name never gets
// one. A construct spanning several siblings is wrapped in a new mrow carrying the intent, and an
// argument of several siblings in a new mrow carrying its arg: the acceptance unwraps exactly
// those (lib/relatex/math_intent.rb), so the rest of the formula is checked as before.

// ProjectFormulaTyped is ProjectFormula for callers holding typed author and annotation TeX strings.
func ProjectFormulaTyped(root *Node, authorTeX, annotationTeX string, macros mathintent.Macros, speech ...mathintent.Speech) string {
	projected, _ := projectFormulaTyped(root, authorTeX, annotationTeX, macros, speech)
	return projected.String()
}

// ProjectPageTyped is ProjectPage for callers holding typed author and annotation TeX strings.
func ProjectPageTyped(root *Node, authorTeX, annotationTeX string, macros mathintent.Macros) string {
	projected, _ := projectFormulaTyped(root, authorTeX, annotationTeX, macros, nil)
	softFences(projected)
	labelsRight(projected)
	leaveItalicRoom(projected)
	tuckSubscripts(projected)
	markPairs(projected)
	fullTexts(projected)
	heardOnPage(projected)
	return projected.String()
}

// AppliedSpeechHints lists the author's keys that produced an intent
// in this formula. Lint uses the projection itself, including its checks
// for ambiguous glyphs and fixed operands.
func AppliedSpeechHints(root *Node, authorTeX string, macros mathintent.Macros) []string {
	_, keys := projectFormulaTyped(root, authorTeX, authorTeX, macros, nil)
	return keys
}

func projectFormulaTyped(root *Node, authorTeX, annotationTeX string, macros mathintent.Macros, speech []mathintent.Speech) (*Node, []string) {
	return projectFormulaMeanings(root, authorTeX, annotationTeX, macros, speech, meaningPass{})
}

// meaningPass is the formula hash and meaning drafts a projection applies after cloning, and
// where to leave what became of them when a caller asks.
type meaningPass struct {
	hash   string
	drafts []MeaningDraft
	report *MeaningReport
}

// projectFormulaMeanings projects a formula, applying meaning drafts on the fresh clone right
// after cloning, where the draft node paths still match the collector's MathML.
func projectFormulaMeanings(root *Node, authorTeX, annotationTeX string, macros mathintent.Macros, speech []mathintent.Speech, pass meaningPass) (*Node, []string) {
	copied := root.Clone()
	var report MeaningReport
	if len(pass.drafts) > 0 {
		report = ApplyMeaningsHashed(copied, pass.hash, pass.drafts)
	}
	joinStruck(copied)
	joinArrows(copied)
	rowLimitSigns(copied)
	operatorLetters(copied)
	styleFormula(copied)
	var reading mathintent.Reading
	if authorTeX != "" {
		reading = mathintent.Read(authorTeX, macros, speech...)
	}
	symbols := hintedSymbols(copied, reading)
	cleanSpeechWith(copied, symbols)
	if annotationTeX != "" {
		annotate(copied, annotationTeX)
	}
	// Intent reads the author's own TeX only: the formula TeX is the MathML again and states
	// no meaning the MathML does not. After the annotation, so new rows go inside its
	// presentation and never become it. The author's intent wins over any meaning.
	var keys []string
	if authorTeX != "" {
		keys = applyIntentWith(copied, reading, report.override())
		for i, key := range keys {
			if command, ok := symbols[key]; ok {
				keys[i] = command
			}
		}
	}
	if pass.report != nil {
		*pass.report = report
	}
	moveNameLimits(copied)
	return copied, keys
}

// The collector can print the standard operators in script or fraktur.
// Add an alias only when every matching symbol is accounted for. At
// those symbols avoid inserting a product before applying the hint.
func hintedSymbols(math *Node, reading mathintent.Reading) map[string]string {
	if len(reading.StandardOperators) == 0 {
		return nil
	}
	symbols := map[string]string{}
	printed := map[string]int{}
	for _, node := range math.Descendants() {
		if node.Name == "mi" {
			printed[tokenString(node)]++
		}
	}
	for name, count := range reading.StandardOperators {
		pair := []string{"ℐ", "ℑ"}
		if name == "Re" {
			pair = []string{"ℛ", "ℜ"}
		}
		if printed[pair[0]]+printed[pair[1]] != count {
			continue
		}
		for _, key := range pair {
			if _, explicit := reading.Speech[key]; !explicit && printed[key] > 0 {
				reading.Speech[key] = reading.Speech[name]
				symbols[key] = name
			}
		}
	}
	return symbols
}

// intentRule finds the constructs of one concept; each placement gives one its intent.
type intentRule struct {
	concept mathintent.Concept
	find    func(root *Node) []placement
}

type placement func(names *argNames)

var intentRules = []intentRule{
	{mathintent.Derivative, func(root *Node) []placement { return derivatives(root, "d") }},
	{mathintent.PartialDerivative, func(root *Node) []placement { return derivatives(root, "∂") }},
	{mathintent.Binomial, binomials},
	{mathintent.Floor, func(root *Node) []placement { return delimited(root, "⌊", "⌋", mathintent.Floor) }},
	{mathintent.Ceiling, func(root *Node) []placement { return delimited(root, "⌈", "⌉", mathintent.Ceiling) }},
	{mathintent.AbsoluteValue, func(root *Node) []placement { return bars(root, "|", mathintent.AbsoluteValue) }},
	{mathintent.Cardinality, func(root *Node) []placement { return bars(root, "|", mathintent.Cardinality) }},
	{mathintent.Norm, func(root *Node) []placement { return bars(root, "‖", mathintent.Norm) }},
	{mathintent.Transpose, func(root *Node) []placement { return transposes(root, false) }},
	{mathintent.Inverse, inverses},
	{mathintent.Factorial, factorials},
	{mathintent.Probability, func(root *Node) []placement { return namedTokens(root, "Pr") }},
	{mathintent.ExpectedValue, func(root *Node) []placement { return operatorTokens(root, mathintent.ExpectedValue, expectationSign) }},
	{mathintent.Variance, func(root *Node) []placement { return operatorTokens(root, mathintent.Variance, varianceSign) }},
	{mathintent.InnerProduct, innerProductShapes},
	{mathintent.Ket, kets},
	{mathintent.Bra, bras},
}

// applyIntentWith gives the formula's constructs the intent its source reading
// states and returns the printed names of operators that took speech hints;
// override, when set, records meaning writes so the author's intent wins.
func applyIntentWith(math *Node, reading mathintent.Reading, override *meaningOverride) []string {
	names := &argNames{meaning: override}
	for _, rule := range intentRules {
		count := reading.Count(rule.concept)
		if count == 0 {
			continue
		}
		find := rule.find
		if rule.concept == mathintent.Transpose {
			find = func(root *Node) []placement { return transposes(root, reading.ItalicTranspose > 0) }
		}
		if found := find(math); len(found) == count {
			for _, place := range found {
				place(names)
			}
		}
	}
	if count := reading.BlackboardProbability; count > 0 {
		if found := namedTokens(math, "ℙ"); len(found) == count {
			for _, place := range found {
				place(names)
			}
		}
	}
	return applySpeechHints(math, reading.Speech, names)
}

// applySpeechHints gives a macro the author named (decision 122) the intent of an operator applied
// to its argument, so MathCAT says "image of f" where the source reads \Im f.
func applySpeechHints(math *Node, speech mathintent.Speech, names *argNames) []string {
	if len(speech) == 0 {
		return nil
	}
	var keys []string
	// Allocate argument names in reading order, regardless of map order.
	for _, operator := range math.Descendants() {
		if operator.Name != "mi" && !boxedFunction(operator) {
			continue
		}
		key := tokenString(operator)
		if name, ok := speech[key]; ok && visibleOperator(operator) && speechIntent(operator, name, speech, names) {
			keys = append(keys, key)
		}
	}
	return keys
}

// Boxed text is eligible only when it is the entire operator box
// and the speech pass has marked an actual function application.
func boxedFunction(node *Node) bool {
	if !operatorText(node) || len(node.Parent.Elements()) != 1 || !functionName(node) {
		return false
	}
	unit := operatorUnit(node)
	if unit.Parent == nil {
		return false
	}
	children := unit.Parent.Elements()
	i := slices.Index(children, unit) + 1
	return i > 0 && i < len(children) && children[i].Name == "mo" && tokenString(children[i]) == functionApplication
}

// An operator in a phantom reserves space but is never heard. In
// particular, it cannot count as a successful hint for the author.
func visibleOperator(operator *Node) bool {
	for parent := operator.Parent; parent != nil; parent = parent.Parent {
		if parent.Name == "mphantom" || annotation(parent) {
			return false
		}
	}
	return true
}

// operatorUnit is the node the operator shows as: the identifier, or the row wrapping
// only it (the collector writes \mathrm{Im} as an mrow of one mi).
func operatorUnit(node *Node) *Node {
	// A script belongs to the operator. An intent naming only its
	// argument would hide that exponent, accent or index.
	for node.Parent != nil && slices.Contains(speechWrappers, node.Parent.Name) && len(node.Parent.Elements()) == 1 {
		node = node.Parent
	}
	return node
}

// annotation: a metadata element, not rendered, so never an operator's argument.
func annotation(node *Node) bool {
	return node.Name == "annotation" || node.Name == "annotation-xml"
}

// Only a row can supply an argument. In a fraction, root or script the
// next child has a fixed role and must remain a separate operand.
func speechArgument(operator *Node) *Node {
	if operator.Parent == nil || !slices.Contains(speechRows, operator.Parent.Name) {
		return nil
	}
	children := operator.Parent.Elements()
	index := slices.Index(children, operator)
	if index < 0 {
		return nil
	}
	for _, sibling := range children[index+1:] {
		if sibling.Name == "mspace" || sibling.Name == "mo" && tokenString(sibling) == functionApplication {
			continue
		}
		// A complete fenced expression is already grouped by cleanSpeech.
		// Taking just its opening fence would change both meaning and layout.
		if speechOperand(sibling) && appliesTo(sibling) {
			return sibling
		}
		return nil
	}
	return nil
}

// A space, phantom or empty wrapper has no operand to pronounce.
func speechOperand(node *Node) bool {
	if annotation(node) || node.Name == "mo" || node.Name == "mspace" || node.Name == "mphantom" {
		return false
	}
	if slices.Contains(speechWrappers, node.Name) {
		return slices.ContainsFunc(node.Elements(), speechOperand)
	}
	return len(node.Children) > 0
}

// speechIntent wraps the operator and its argument in a new row carrying name($a1), the argument
// named. The enclosing row supplies the author's reading. Keep a token's
// default pronunciation intact when that row is unwrapped.
func speechIntent(operator *Node, name string, speech mathintent.Speech, names *argNames) bool {
	unit := operatorUnit(operator)
	argument := speechArgument(unit)
	concept, ok := mathintent.IntentName(name)
	if argument == nil || !ok {
		return false
	}
	// In a chain, never consume a second operator as a bare argument.
	// Its own hint can still apply to the operand that follows.
	base := argument
	for baseWrapper(base) {
		base = base.Elements()[0]
	}
	if base.Name == "mi" && speech[tokenString(base)] != "" {
		return false
	}
	row := wrap(unit.Parent, unit, argument)
	names.set(row, concept+"($"+names.of(argument)+")")
	return true
}

// argNames hands out the formula's argument names: a1, a2...
type argNames struct {
	next    int
	meaning *meaningOverride
}

// of is the node's argument name, given it now when it has none. A row of the formula gets a new
// mrow around it to carry the name: only new rows carry intent or arg, so the acceptance can tell
// them from the formula's own.
func (a *argNames) of(node *Node) string {
	if node.Name == "mrow" && !node.Has("intent") && !node.Has("arg") {
		node = wrap(node.Parent, node, node)
	}
	if name, ok := node.Attribute("arg"); ok {
		if a.meaning == nil || !a.meaning.args[node] {
			return name
		}
		delete(a.meaning.args, node)
		node.RemoveAttribute("arg")
	}
	return a.assign(node)
}

// set gives node the author's intent, replacing one a meaning wrote and clearing the meaning's
// argument names below it.
func (a *argNames) set(node *Node, intent string) {
	if node.Has("intent") {
		if a.meaning == nil || !a.meaning.intents[node] {
			return
		}
	}
	node.SetAttribute("intent", intent)
	if a.meaning != nil {
		a.meaning.clearBelow(node)
	}
}

// assign gives the node the next argument name.
func (a *argNames) assign(node *Node) string {
	a.next++
	name := "a" + strconv.Itoa(a.next)
	node.SetAttribute("arg", name)
	return name
}

// argument is the argument a run of siblings forms: the one element, or a new mrow around them.
func (a *argNames) argument(nodes []*Node) string {
	if len(nodes) == 1 {
		return "$" + a.of(nodes[0])
	}
	parent := nodes[0].Parent
	wrapper := wrap(parent, nodes[0], nodes[len(nodes)-1])
	return "$" + a.assign(wrapper)
}

// wrap puts the siblings first...last in a new mrow in their place.
func wrap(parent, first, last *Node) *Node {
	children := parent.Elements()
	start, stop := slices.Index(children, first), slices.Index(children, last)
	wrapper := &Node{Name: "mrow", Parent: parent}
	wrapper.setElements(children[start : stop+1])
	replaced := append(slices.Clone(children[:start]), wrapper)
	parent.setElements(append(replaced, children[stop+1:]...))
	return wrapper
}

// fenceCore is the operator a node shows as a delimiter: an mo, or a wrapper whose only element
// apart from spaces leads to one (a sized fence is an mo in mpadded, with struts).
func fenceCore(node *Node) *Node {
	for node != nil {
		if node.Name == "mo" {
			return node
		}
		if !slices.Contains([]string{"mrow", "mpadded", "mstyle"}, node.Name) {
			return nil
		}
		var only *Node
		for _, child := range node.Elements() {
			if child.Name == "mspace" {
				continue
			}
			if only != nil {
				return nil
			}
			only = child
		}
		node = only
	}
	return nil
}

func fenceText(node *Node) string {
	if core := fenceCore(node); core != nil {
		return tokenString(core)
	}
	return ""
}

// elementsOf are the elements a row holds, spaces and invisible operators left out; a non-row is
// its own one element.
func elementsOf(node *Node) []*Node {
	if node.Name != "mrow" {
		return []*Node{node}
	}
	kept := []*Node{}
	for _, child := range node.Elements() {
		if child.Name != "mspace" && !invisibleOperator(child) {
			kept = append(kept, child)
		}
	}
	return kept
}

// leaf descends single-element rows to the token they hold, nil when there is none.
func leaf(node *Node) *Node {
	for node != nil && slices.Contains([]string{"mrow", "mstyle", "mpadded"}, node.Name) {
		elements := node.Elements()
		if len(elements) != 1 {
			return nil
		}
		node = elements[0]
	}
	return node
}

func leafText(node *Node, names ...string) (string, bool) {
	token := leaf(node)
	if token == nil || !slices.Contains(names, token.Name) {
		return "", false
	}
	return tokenString(token), true
}

// setIntent gives a node its intent unless it has one (an equation label's).
func setIntent(node *Node, intent string) {
	if !node.Has("intent") {
		node.SetAttribute("intent", intent)
	}
}

func call(concept mathintent.Concept, arguments ...string) string {
	return string(concept) + "(" + strings.Join(arguments, ",") + ")"
}
