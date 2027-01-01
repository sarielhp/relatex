package reading

import (
	"regexp"

	"github.com/sarielhp/relatex/internal/areas"
)

var scopeFields = map[string][]string{
	"float_context":   {"seq", "kind", "type", "source", "entity", "parent", "category"},
	"caption_context": {"seq", "kind", "type", "source", "entity", "parent", "category", "numbered", "float"},
}

var scopeSources = map[string]string{"float_context": "latex-float-environment-hooks", "caption_context": "caption-package-public-hooks"}

var category = regexp.MustCompile(`\A[a-z][a-z0-9]*\z`)

// partition is a reading partition: independently formatted float, caption and note
// paragraphs read apart from the surrounding flow. The zero value is the main flow.
type partition struct {
	kind string
	id   any
}

// scopes is ReadingScopes: independently formatted float/caption paragraphs remain distinct
// when packed into a surrounding paragraph. Claims require the collector's observed hooks.
type scopes struct {
	external bool
	contexts map[any]ContextRecord
	scopes   map[any]*DiagnosticRecord
	// tree is the floats area's membership (decision 200).
	tree areas.Floats
	// beside: the paragraphs that stand beside the text (besidetext.go), nil until asked for.
	beside map[any]bool
}

func newScopes(input *StreamInput, tree areas.Floats) (*scopes, error) {
	s := &scopes{contexts: map[any]ContextRecord{}, scopes: map[any]*DiagnosticRecord{}, tree: areas.OrNone(tree)}
	if input == nil {
		return s, nil
	}
	s.external = input.Header.Adapter == "external"
	for _, row := range input.Contexts {
		s.contexts[row.Entity] = row
	}
	for _, record := range input.Diagnostics {
		if _, known := scopeFields[record.Code]; known {
			if err := s.scope(record); err != nil {
				return nil, err
			}
		}
	}
	return s, nil
}

func (s *scopes) partition(owner *FlowCandidate) (partition, bool) {
	scope, ok := s.scopes[owner.Entity]
	if !ok {
		return s.treeFloat(owner)
	}
	if !less(scope.Seq, owner.Seq) {
		fail("Premature independent reading scope")
	}
	if scope.Code == "caption_context" && positive(scope.Float) {
		return partition{"float", scope.Float}, true
	}
	if scope.Code == "float_context" {
		return partition{"float", scope.Entity}, true
	}
	return partition{"caption", scope.Entity}, true
}

// treeFloat is the float partition of an owner with no scope of its own that TeX set in a float: the nearest float,
// caption or note on the box chain where its context opened (the context's print-tree entity, else the context
// record's box_entity) is a float whose scope opened before it.
func (s *scopes) treeFloat(owner *FlowCandidate) (partition, bool) {
	float, _ := s.tree.FloatOf(asInt(owner.Entity))
	scope, ok := s.scopes[float]
	if float != 0 && ok && scope.Code == "float_context" && less(scope.Seq, owner.Seq) {
		return partition{"float", scope.Entity}, true
	}
	return partition{}, false
}

// declareUntreedFloats: a stream with floats and no print tree (a build without the tree file) cannot place what was
// set in them; each float is declared once (float_membership_untreed, float.untreed), never a failure.
func (e *Evidence) declareUntreedFloats() {
	if e.floatTree.Treed() || e.input == nil {
		return
	}
	for _, record := range e.input.Diagnostics {
		if record.Code == "float_context" {
			e.diagnostics = append(e.diagnostics, &Diagnostic{Code: "float_membership_untreed", Float: record.Entity})
		}
	}
}

func (s *scopes) scope(record *DiagnosticRecord) error {
	code := record.Code
	context, found := s.contexts[record.Entity]
	sourceValid := record.Source == scopeSources[code] ||
		(s.external && code == "caption_context" && record.Source == "latex-native-caption-hooks-1")
	_, seen := s.scopes[record.Entity]
	if !record.ValidScopeKeys || !sourceValid || !found || context.Role != "paragraph" || !equalValues(context.Parent, record.Parent) {
		return failure("Invalid independent reading scope provenance")
	}
	earlier, err := orderedNumbers(context.Seq, record.Seq)
	if err != nil {
		return err
	}
	if !earlier || !category.MatchString(record.Category) || seen {
		return failure("Invalid independent reading scope provenance")
	}
	if code == "caption_context" {
		if err := s.caption(record); err != nil {
			return err
		}
	}
	s.scopes[record.Entity] = record
	return nil
}

func (s *scopes) caption(record *DiagnosticRecord) error {
	float, isInt := record.Float.(int64)
	valid := (record.Numbered == true || record.Numbered == false) && isInt && float >= 0
	if valid && float > 0 {
		parent, ok := s.scopes[float]
		// A float may hold a caption of another type (\captionof{figure} inside a table).
		valid = ok && parent.Code == "float_context"
		if valid {
			var err error
			valid, err = orderedNumbers(parent.Seq, record.Seq)
			if err != nil {
				return err
			}
		}
	}
	if !valid {
		return failure("Invalid independent caption scope")
	}
	return nil
}

var typedDiagnosticMap = map[string]map[string]string{
	"caption":   {"context": "caption_context"},
	"float":     {"context": "float_context", "member": "float_member"},
	"equation":  {"context": "equation_context"},
	"slot_fact": {"text_language": "text_language", "text_paint": "text_paint", "rule_paint": "rule_paint", "math_space": "math_space"},
	"page":      {"total": "document_page_total", "total_unsupported": "unsupported_document_page_total"},
	"alignment": {"unsupported": "unsupported_external_alignment"},
	"note":      {"mark": "note_mark", "body": "note_body"},
	"role":      {"fact": "role_fact"},
}

func typedDiagnosticCode(kind, typ string) (string, bool) {
	byType, ok := typedDiagnosticMap[kind]
	if !ok {
		return "", false
	}
	code, ok := byType[typ]
	return code, ok
}
