package mathdraft

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/mathexport"
	"github.com/sarielhp/relatex/internal/mathintent"
	"github.com/sarielhp/relatex/internal/meaningfile"
)

// The operand roles of the concepts: what their arguments are in the notation.
type operandRole int

const (
	roleNone       operandRole = iota // the part itself; no argument
	roleBase                          // the letter that carries the mark or script
	rolePower                         // the base and its superscript
	roleFenced                        // what stands between the fences
	rolePair                          // the two sides of an operator or bar
	roleInner                         // the two sides between the fences
	roleArgument                      // what the operator in front is applied to
	roleGiven                         // the two sides between an operator's parentheses
	roleFunction                      // the operator in front and what it is applied to
	roleSpace                         // the domain in the parentheses, then the order of the letter in front
	roleDerivative                    // the order, the function, the variable; not to be read off the notation
	rolePartial                       // the function, then its variables; not to be read off the notation
	roleOther                         // a concept without a role of its own
)

// conceptRoles are the roles of the vocabulary's concepts.
var conceptRoles = map[mathintent.Concept]operandRole{
	mathintent.NamedSymbol: roleNone,
	mathintent.Transpose:   roleBase, mathintent.HermitianTranspose: roleBase, mathintent.Adjoint: roleBase, mathintent.Inverse: roleBase,
	mathintent.ComplexConjugate: roleBase, mathintent.Closure: roleBase, mathintent.NamedSpace: roleBase,
	mathintent.Power: rolePower,
	mathintent.Norm:  roleFenced, mathintent.AbsoluteValue: roleFenced, mathintent.Cardinality: roleFenced,
	mathintent.Given: rolePair, mathintent.SuchThat: rolePair, mathintent.Divides: rolePair, mathintent.Satisfies: rolePair,
	mathintent.Restriction: rolePair, mathintent.ComposedWith: rolePair, mathintent.BinaryOperation: rolePair,
	mathintent.InnerProduct: roleInner,
	mathintent.Probability:  roleArgument, mathintent.Expectation: roleArgument,
	mathintent.ConditionalProbability: roleGiven,
	mathintent.FunctionApplication:    roleFunction,
	mathintent.SobolevSpace:           roleSpace,
	mathintent.Derivative:             roleDerivative,
	mathintent.PartialDerivative:      rolePartial,
}

// roleOf is a concept's operand role.
func roleOf(concept mathintent.Concept) operandRole {
	if role, ok := conceptRoles[concept]; ok {
		return role
	}
	return roleOther
}

// correctionArgs are the arguments a corrected concept takes in node: the entry's own when its concept
// has the same role, else those the notation shows. It is false when an operand is not in the node.
func correctionArgs(node *mathexport.Node, spec mathintent.Spec, entry meaningfile.Entry) ([]string, bool) {
	role := roleOf(spec.Name)
	args, ok := strings.Fields(entry.Args), role == roleOf(mathintent.Concept(entry.Concept))
	if !ok || role == roleNone || !arityFits(spec, len(args)) {
		args, ok = operands(node, role)
	}
	if !ok || !arityFits(spec, len(args)) {
		return nil, false
	}
	for _, path := range args {
		if argument := mathexport.NodeAt(node, path); argument == nil || !mathintent.Reads(mathexport.AltText(argument)) {
			return nil, false
		}
	}
	return args, true
}

// operands reads the arguments of a role off the notation.
func operands(node *mathexport.Node, role operandRole) ([]string, bool) {
	if role == roleNone {
		return []string{}, true
	}
	elements := node.Elements()
	switch node.Name {
	case "msup", "msubsup", "msub", "mover":
		if role == roleBase {
			return []string{"0"}, node.Name != "msub"
		}
		return []string{"0", strconv.Itoa(len(elements) - 1)}, role == rolePower && strings.HasSuffix(node.Name, "sup")
	case "math", "mrow":
		return rowOperands(elements, role)
	}
	return nil, false
}

// rowOperands reads the arguments of a role off a row: fences around one or two items, two sides of an
// operator, or a letter in front of its parentheses.
func rowOperands(elements []*mathexport.Node, role operandRole) ([]string, bool) {
	operator := func(index int) bool { return index < len(elements) && elements[index].Name == "mo" }
	fenced := func(first, last int) bool { return len(elements) == last+1 && operator(first) && operator(last) }
	bars := len(elements) == 3 && isBarText(elements[0]) && isBarText(elements[2])
	switch {
	case role == roleFenced && bars:
		return []string{"1"}, true
	case role == rolePair && len(elements) == 3 && operator(1):
		return []string{"0", "2"}, true
	case role == roleInner && fenced(0, 4) && operator(2):
		return []string{"1", "3"}, true
	case role == roleGiven && fenced(1, 5) && operator(3):
		return []string{"2", "4"}, true
	case role == roleArgument && !isChanceLetter(elements):
		return nil, false
	case role == roleArgument && len(elements) == 2:
		return []string{"1"}, true
	case role == roleArgument && fenced(1, 3):
		return []string{"2"}, true
	case role == roleFunction && fenced(1, 3):
		return []string{"0", "2"}, true
	case role == roleSpace && fenced(1, 3) && elements[0].Name == "msup":
		return []string{"2", "0.1"}, true
	}
	return nil, false
}

// isChanceLetter tells whether a row starts with a letter of a probability or an expectation.
func isChanceLetter(elements []*mathexport.Node) bool {
	if len(elements) == 0 {
		return false
	}
	letter, _, _ := strings.Cut(mathexport.AltText(elements[0]), "_")
	return slices.Contains([]string{"P", "ℙ", "Pr", "E", "𝔼"}, letter)
}

// isBarText tells whether node is a bar of an absolute value or a norm.
func isBarText(node *mathexport.Node) bool {
	return slices.Contains([]string{"|", "‖", "∣", "∥"}, strings.TrimSpace(mathexport.AltText(node)))
}

// usualConcepts are the usual meanings of each candidate pattern, the likeliest first.
var usualConcepts = map[string][]mathintent.Concept{
	"postfix-mark": {mathintent.Transpose, mathintent.HermitianTranspose, mathintent.Adjoint, mathintent.NamedSymbol, mathintent.Power},
	"script":       {mathintent.Power, mathintent.NamedSymbol, mathintent.NamedSpace, mathintent.Inverse},
	"bar": {mathintent.AbsoluteValue, mathintent.Norm, mathintent.Cardinality, mathintent.Given, mathintent.SuchThat,
		mathintent.Divides, mathintent.Restriction},
	"turnstile":           {mathintent.Satisfies},
	"blackboard-operator": {mathintent.Expectation, mathintent.Probability, mathintent.NamedSymbol},
	"scripted-operator":   {mathintent.NamedSymbol, mathintent.BinaryOperation, mathintent.ComposedWith},
}

// choices are the other concepts whose operands the part shows: the usual ones for its notation first,
// then the rest by name. A concept the page already asks about is not repeated.
func (f *Formulas) choices(part meaningfile.ReviewPart) []meaningfile.ReviewChoice {
	entry := part.Suggestions[0].Entry
	formula, node := f.node(entry)
	asked := map[string]bool{}
	for _, suggestion := range part.Suggestions {
		asked[suggestion.Entry.Concept] = suggestion.Fits
	}
	usual := usualConcepts[part.Kind]
	var result []meaningfile.ReviewChoice
	for _, spec := range append(mathintent.Vocabulary(), mathintent.Extended()...) {
		concept := string(spec.Name)
		args, ok := correctionArgs(node, spec, entry)
		if ok && !asked[concept] && appliable(formula.root, entry.Formula, entry.Node, concept, args) {
			result = append(result, meaningfile.ReviewChoice{Concept: concept, Meaning: meaningText(node, concept, args),
				Likely: slices.Contains(usual, spec.Name)})
		}
	}
	rank := func(choice meaningfile.ReviewChoice) int {
		if index := slices.Index(usual, mathintent.Concept(choice.Concept)); index >= 0 {
			return index
		}
		return len(usual)
	}
	slices.SortFunc(result, func(a, b meaningfile.ReviewChoice) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a.Concept, b.Concept))
	})
	return result
}
