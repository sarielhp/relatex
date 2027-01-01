package papersource

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/authormath"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/formulatex"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

func applyAuthorMath(root string, inspection inspectionRecord, document *paperdoc.Document, reader authormath.ArtifactReader, work, engine string) ([]AuthorMathReason, error) {
	input, err := authormath.ReadInspection(inspection.Map())
	if err != nil {
		return nil, err
	}
	nodes, err := authorMathNodes(document)
	if err != nil {
		return nil, err
	}
	if err = authormath.OrderNodes(nodes, input.Order); err != nil {
		return nil, err
	}
	macros, packages, err := authormath.LocateSource(input, nodes, reader)
	if err != nil {
		return nil, err
	}
	if err = authormath.VerifySource(nodes, macros, packages, root, work, engine); err != nil {
		return nil, err
	}
	reasons, err := authorMathReasons(nodes)
	if err != nil {
		return nil, err
	}
	setDocumentExtra(document, "math_macros", authormath.EncodeMacros(macros))
	names := make([]any, len(packages))
	for i, name := range packages {
		names[i] = name
	}
	setDocumentExtra(document, "math_packages", names)
	for _, node := range nodes {
		document.Nodes[node.ID].Tex = node.TeX.Map()
	}
	return reasons, nil
}

func authorMathNodes(document *paperdoc.Document) ([]*authormath.MathNode, error) {
	nodes := make([]*authormath.MathNode, 0)
	for _, node := range document.Nodes {
		if node == nil || node.Type != "math" {
			continue
		}
		if node.MathML == nil {
			return nil, missingKey("mathml")
		}
		nodes = append(nodes, &authormath.MathNode{ID: node.ID, MathML: *node.MathML, InspectionKey: authormath.TextReference(nodeInspectionKey(node))})
	}
	return nodes, nil
}

func authorMathReasons(nodes []*authormath.MathNode) ([]AuthorMathReason, error) {
	positions := make(map[string]int)
	reasons := []AuthorMathReason{}
	for _, node := range nodes {
		if node.TeX == nil {
			return nil, failuref("expected an object, got <nil>")
		}
		reason := node.TeX.Reason
		if reason == "" {
			continue
		}
		at, ok := positions[reason]
		if !ok {
			at = len(reasons)
			positions[reason] = at
			reasons = append(reasons, AuthorMathReason{Reason: reason})
		}
		reasons[at].Count++
	}
	return reasons, nil
}

// authorMathSource locates and verifies the author's TeX, recording why formulas keep derived TeX.
func (s *Source) authorMathSource(inspection inspectionRecord, document *paperdoc.Document) error {
	pm, ok, err := s.loadMathVerification()
	if err != nil {
		return err
	}
	if ok {
		return s.applyPrecomputedAuthorMath(pm, document)
	}
	if s.engine == "" {
		return fmt.Errorf("%w: author-math verification requires %s or a configured TeX engine", ErrMissingMathVerification, MathVerificationFile)
	}
	work, err := command.ReadScratch("math-verification-")
	if err != nil {
		return err
	}
	reasons, err := applyAuthorMath(s.Root, inspection, document, s.sourceFile, work, s.engine)
	if err != nil {
		return err
	}
	recordAuthorMathDiagnostics(s.diagnostics, reasons)
	return nil
}

// formulaTeX records derived TeX that round-trips and declares the rest (decision 141). The TeX is that of the formulas with the styles of
// their letters.
func (s *Source) formulaTeX(document *paperdoc.Document) error {
	if err := s.markRaisedFormulas(document); err != nil {
		return err
	}
	if err := s.writeLetterStyles(document); err != nil {
		return err
	}
	pm, ok, err := s.loadMathVerification()
	if err != nil {
		return err
	}
	if ok {
		return s.applyPrecomputedFormulaTeX(pm, document)
	}
	if s.engine == "" {
		return fmt.Errorf("%w: formula-TeX verification requires %s or a configured TeX engine", ErrMissingMathVerification, MathVerificationFile)
	}
	work, err := command.ReadScratch("formula-tex-")
	if err != nil {
		return err
	}
	summary, err := checkFormulaTeX(s.Root, document, work, s.engine, FormulaTeXProjectDir)
	if err != nil {
		return err
	}
	var topClass string
	if summary.Formulas > summary.Verified {
		topClass = summary.Classes()[0]
	}
	recordFormulaTeXDiagnostic(s.diagnostics, summary.Formulas, summary.Verified, topClass)
	return nil
}

// FormulaTeXProjectDir is the conversion project directory the formula-TeX verdicts are cached
// in (<dir>/_cache/formula-tex.jsonl, deleted with the project directory). It travels
// package-level because the options and Source that Reconcile builds carry no project
// directory — they are built from the probe alone, and the input's project scratch is known
// only to the CLI that starts the conversion. The CLI sets it for the duration of a
// conversion and restores the previous value after (pinned by
// TestRunConversionSetsTheFormulaTeXProjectDir in internal/cli); "" means no cache.
var FormulaTeXProjectDir string

func checkFormulaTeX(root string, document *paperdoc.Document, work, engine, project string) (formulatex.Summary, error) {
	var nodes []*paperdoc.Node
	var formulas []formulatex.FormulaCheck
	for _, id := range slices.Sorted(maps.Keys(document.Nodes)) {
		node := document.Nodes[id]
		if node != nil && node.Type == "math" && node.MathML != nil {
			nodes = append(nodes, node)
			formulas = append(formulas, formulatex.FormulaCheck{MathML: *node.MathML})
		}
	}
	summary, err := formulatex.CheckFormulas(formulas, root, work, engine, project)
	if err != nil {
		return summary, err
	}
	for i, formula := range formulas {
		if formula.TeX != nil {
			nodes[i].FormulaTeX = formula.TeX.Map()
		}
	}
	return summary, nil
}

// sourceFile is a file the collector read, as the builds read it (sourceArtifact); not the paper's
// file otherwise.
func (s *Source) sourceFile(file string) (string, bool, error) {
	name := strings.TrimPrefix(file, "./")
	if _, ok := s.manifest["input/files/"+name]; !ok {
		return "", false, nil
	}
	data, err := s.sourceArtifact(name)
	if err != nil {
		return "", false, err
	}
	return authormath.Scrub(data), true, nil
}
