package mathintent

import (
	"fmt"
	"slices"
	"strings"
)

// Core vocabulary concepts added by decision 207.
const (
	ConditionalProbability Concept = "conditional-probability"
	Power                  Concept = "power"
	SuchThat               Concept = "such-that"
	Divides                Concept = "divides"
	ComposedWith           Concept = "composed-with"
	ComplexConjugate       Concept = "complex-conjugate"
	Given                  Concept = "given"
)

// Spec describes a Core vocabulary concept.
type Spec struct {
	Name     Concept
	Min, Max int
	Fixities []string
	Fallback string // what a part means under the concept, in plain words
}

// vocabulary is the package-level Core vocabulary table.
var vocabulary = []Spec{
	{Name: Transpose, Min: 1, Max: 1, Fixities: []string{"", ":postfix"}, Fallback: "the transpose of $1"},
	{Name: Inverse, Min: 1, Max: 1, Fixities: []string{"", ":postfix"}, Fallback: "the inverse of $1"},
	{Name: ConditionalProbability, Min: 2, Max: 2, Fixities: []string{""}, Fallback: "the conditional probability of $1 given $2"},
	// The 1-argument form is not W3C Core, where probability is nofix, but the product writes it.
	{Name: Probability, Min: 0, Max: 1, Fixities: []string{""}, Fallback: "the probability of $1"},
	{Name: Norm, Min: 1, Max: 1, Fixities: []string{""}, Fallback: "the norm of $1"},
	{Name: AbsoluteValue, Min: 1, Max: 1, Fixities: []string{""}, Fallback: "the absolute value of $1"},
	{Name: Cardinality, Min: 1, Max: 1, Fixities: []string{""}, Fallback: "the cardinality of $1, its number of elements"},
	{Name: Power, Min: 2, Max: 2, Fixities: []string{"", ":infix"}, Fallback: "$1 to the power $2"},
	{Name: SuchThat, Min: 2, Max: 2, Fixities: []string{"", ":infix"}, Fallback: "$1 such that $2"},
	{Name: Divides, Min: 2, Max: 2, Fixities: []string{"", ":infix"}, Fallback: "$1 divides $2"},
	{Name: ComposedWith, Min: 2, Max: -1, Fixities: []string{"", ":infix"}, Fallback: "$1 composed with $2"},
	{Name: ComplexConjugate, Min: 1, Max: 1, Fixities: []string{""}, Fallback: "the complex conjugate of $1"},
	{Name: Derivative, Min: 3, Max: 3, Fixities: []string{""}, Fallback: "the derivative of order $1 of $2 with respect to $3"},
	{Name: PartialDerivative, Min: 1, Max: -1, Fixities: []string{""}, Fallback: "the partial derivative of $1 with respect to $2"},
	{Name: Given, Min: 2, Max: 2, Fixities: []string{"", ":infix"}, Fallback: "$1 conditioned on $2"},
	{Name: InnerProduct, Min: 2, Max: 2, Fixities: []string{"", ":infix"}, Fallback: "the inner product of $1 and $2"},
}

// Vocabulary returns a copy of the vocabulary table.
func Vocabulary() []Spec {
	out := slices.Clone(vocabulary)
	for i := range out {
		out[i].Fixities = slices.Clone(out[i].Fixities)
	}
	return out
}

// Non-Core concept names introduced by decision 207.
const (
	HermitianTranspose  Concept = "hermitian-transpose"
	Adjoint             Concept = "adjoint"
	Expectation         Concept = "expectation"
	SobolevSpace        Concept = "sobolev-space"
	NamedSpace          Concept = "named-space"
	FunctionApplication Concept = "function-application"
	Satisfies           Concept = "satisfies"
	Restriction         Concept = "restriction"
	Closure             Concept = "closure"
	NamedSymbol         Concept = "name"
	BinaryOperation     Concept = "binary-operation"
)

// extended is the package-level non-Core vocabulary table.
var extended = []Spec{
	{Name: HermitianTranspose, Min: 1, Max: 1, Fixities: []string{"", ":postfix"}, Fallback: "the conjugate transpose of $1"},
	{Name: Adjoint, Min: 1, Max: 1, Fixities: []string{"", ":postfix"}, Fallback: "the adjoint of the operator $1"},
	{Name: Expectation, Min: 1, Max: 2, Fixities: []string{""}, Fallback: "the expectation of $1"},
	{Name: SobolevSpace, Min: 1, Max: 3, Fixities: []string{""}, Fallback: "a Sobolev space on $1"},
	{Name: NamedSpace, Min: 1, Max: 1, Fixities: []string{""}, Fallback: "a space with a name of its own; an index in it is not a power"},
	{Name: FunctionApplication, Min: 1, Max: -1, Fixities: []string{""}, Fallback: "the function $1 applied to $2"},
	{Name: Satisfies, Min: 2, Max: 2, Fixities: []string{"", ":infix"}, Fallback: "$1 satisfies $2"},
	{Name: Restriction, Min: 2, Max: 2, Fixities: []string{"", ":infix"}, Fallback: "$1 restricted to $2"},
	{Name: Closure, Min: 1, Max: 1, Fixities: []string{""}, Fallback: "the topological closure of the set $1 (not a conjugate, not a mean)"},
	{Name: NamedSymbol, Min: 0, Max: 0, Fixities: []string{""}, Fallback: "a single symbol; its index or mark is a label, not an operation"},
	{Name: BinaryOperation, Min: 2, Max: 2, Fixities: []string{"", ":infix"}, Fallback: "a binary operation on $1 and $2"},
}

// Extended returns a copy of the non-Core concept vocabulary; Vocabulary stays the Core table.
func Extended() []Spec {
	out := slices.Clone(extended)
	for i := range out {
		out[i].Fixities = slices.Clone(out[i].Fixities)
	}
	return out
}

// Lookup returns the vocabulary entry for name.
func Lookup(name Concept) (Spec, bool) {
	for _, spec := range vocabulary {
		if spec.Name == name {
			spec.Fixities = slices.Clone(spec.Fixities)
			return spec, true
		}
	}
	for _, spec := range extended {
		if spec.Name == name {
			spec.Fixities = slices.Clone(spec.Fixities)
			return spec, true
		}
	}
	return Spec{}, false
}

// AlwaysConfirm reports whether a draft of name must always be confirmed before export.
func AlwaysConfirm(name Concept) bool {
	switch name {
	case Transpose, HermitianTranspose, Adjoint:
		return true
	default:
		return false
	}
}

// Build formats an intent expression for a vocabulary concept.
func Build(name Concept, args []string) (string, error) {
	spec, ok := Lookup(name)
	if !ok {
		return "", fmt.Errorf("mathintent: unknown concept %q", name)
	}
	if len(args) < spec.Min || (spec.Max >= 0 && len(args) > spec.Max) {
		return "", fmt.Errorf("mathintent: concept %q takes %d..%d arguments, got %d", name, spec.Min, spec.Max, len(args))
	}
	for _, arg := range args {
		if strings.ContainsAny(arg, "$ ") || !conceptName.MatchString(arg) {
			return "", fmt.Errorf("mathintent: invalid argument %q for %q", arg, name)
		}
	}
	out := string(name) + spec.Fixities[0]
	if len(args) > 0 {
		refs := make([]string, len(args))
		for i, arg := range args {
			refs[i] = "$" + arg
		}
		out += "(" + strings.Join(refs, ",") + ")"
	}
	return out, nil
}

// Validate reports whether intent is a strict MathML 4 intent expression.
func Validate(intent string) error {
	p := &parser{s: intent}
	if intent == "" {
		return p.errAt(0, "empty intent")
	}
	if err := p.term(); err != nil {
		return err
	}
	if p.i != len(p.s) {
		return p.errAt(p.i, "trailing input")
	}
	return nil
}

type parser struct {
	s string
	i int
}

func (p *parser) errAt(pos int, format string, args ...any) error {
	return fmt.Errorf("intent %q: %s at %d", p.s, fmt.Sprintf(format, args...), pos)
}

func (p *parser) term() error {
	if p.i >= len(p.s) {
		return p.errAt(p.i, "expected term")
	}
	if p.s[p.i] == '$' {
		return p.reference()
	}
	if p.s[p.i] == '-' || (p.s[p.i] >= '0' && p.s[p.i] <= '9') {
		return p.number()
	}
	return p.head()
}

func (p *parser) reference() error {
	p.i++
	_, err := p.name()
	return err
}

func (p *parser) head() error {
	start := p.i
	name := ""
	var err error
	if p.i >= len(p.s) || p.s[p.i] != ':' {
		name, err = p.name()
		if err != nil {
			return err
		}
	}
	props, err := p.properties()
	if err != nil {
		return err
	}
	if name == "" && props == "" {
		return p.errAt(start, "expected head")
	}
	nargs := 0
	hasArgs := p.i < len(p.s) && p.s[p.i] == '('
	if hasArgs {
		nargs, err = p.args()
		if err != nil {
			return err
		}
	}
	if !hasArgs || name == "" {
		return nil
	}
	spec, ok := Lookup(Concept(name))
	if !ok {
		return nil
	}
	if nargs < spec.Min || (spec.Max >= 0 && nargs > spec.Max) {
		return p.errAt(start, "concept %q takes %d..%d arguments, got %d", name, spec.Min, spec.Max, nargs)
	}
	if !slices.Contains(spec.Fixities, props) {
		return p.errAt(start, "concept %q does not allow properties %q", name, props)
	}
	return nil
}

func (p *parser) name() (string, error) {
	start := p.i
	for p.i < len(p.s) && strings.IndexByte(":(),$", p.s[p.i]) < 0 {
		p.i++
	}
	name := p.s[start:p.i]
	if !conceptName.MatchString(name) {
		return "", p.errAt(start, "invalid name %q", name)
	}
	return name, nil
}

func (p *parser) properties() (string, error) {
	var b strings.Builder
	for p.i < len(p.s) && p.s[p.i] == ':' {
		p.i++
		name, err := p.name()
		if err != nil {
			return "", err
		}
		b.WriteByte(':')
		b.WriteString(name)
	}
	return b.String(), nil
}

func (p *parser) number() error {
	start := p.i
	if p.s[p.i] == '-' {
		p.i++
	}
	digits := 0
	for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
		p.i++
		digits++
	}
	if digits == 0 {
		return p.errAt(start, "invalid number")
	}
	if p.i < len(p.s) && p.s[p.i] == '.' {
		p.i++
		frac := 0
		for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
			p.i++
			frac++
		}
		if frac == 0 {
			return p.errAt(p.i, "invalid number")
		}
	}
	return nil
}

func (p *parser) args() (int, error) {
	p.i++
	n := 0
	for {
		if p.i >= len(p.s) || p.s[p.i] == ')' {
			return 0, p.errAt(p.i, "empty argument list")
		}
		if err := p.term(); err != nil {
			return 0, err
		}
		n++
		if p.i >= len(p.s) || p.s[p.i] != ',' {
			break
		}
		p.i++
		if p.i >= len(p.s) || p.s[p.i] == ')' {
			return 0, p.errAt(p.i, "missing argument")
		}
	}
	if p.i >= len(p.s) || p.s[p.i] != ')' {
		return 0, p.errAt(p.i, "expected ')'")
	}
	p.i++
	return n, nil
}
