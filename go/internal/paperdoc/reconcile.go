package paperdoc

import (
	"fmt"

	"github.com/sarielhp/relatex/internal/extlinks"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/tablemodel"
)

// BuildFromInspection builds a document with the supplied identity, assets, floats and hints.
func BuildFromInspection(inspection map[string]any, input BuildInput) (_ *Document, err error) {
	defer buildFailure(&err)
	doc := buildFromInspection(inspection, func() BuildInput { return input })
	Validate(doc.Map(), input.Root)
	return doc, nil
}

func buildFromInspection(inspection map[string]any, bindings func() BuildInput) *Document {
	input := decodeBuildInput(inspection, bindings)
	input.ProjectExternalLinks = func(doc *Document, uid func(scope string, key any) string) (*extlinks.Graph, error) {
		return extlinks.ProjectUses(inspection, func(id int64) string { return uid("external_link", id) }, func() ([]string, error) {
			return doc.projectedLinkUses(input.Root)
		})
	}
	doc := buildTyped(input)
	doc.PageGeometry = input.PageGeometry
	doc.PageNumbers = clonePageNumbers(input.PageNumbers)
	doc.RoleLayout = frontpage.CloneRoleLayout(input.RoleLayout)
	applyRoleMarks(doc, input.MathOccurrences, input.RoleMarkFormulas)
	applySemanticsParts(doc)
	return doc
}

// Validate raises a stage failure for legacy record consumers. root names the repository root where
// the schemas are read; it falls back to the shared table root when the caller names none.
// Check returns the refusal for a typed document.
func Validate(data map[string]any, roots ...string) {
	if err := validateRecord(schemaRoot(roots), data); err != nil {
		panic(err)
	}
}

func validateRecord(root string, data map[string]any) error {
	defer rethrowRecFailure()
	schema.Validate(data, contract(root, "paper-document.schema.json"), "$")
	nodes := needMapKey(data, "nodes")
	for _, value := range nodes {
		schema.Validate(needMap(value), contract(root, "paper-document-node.schema.json"), "$")
	}
	if citations, ok := data["citations"].(map[string]any); ok {
		schema.Validate(citations, contract(root, "paper-citations.schema.json"), "$")
	}
	doc := FromMap(data)
	validateTyped(doc)
	validateRuleAfterDoc(doc)
	return validateRawExtras(root, data, nodes, doc)
}

// Check validates the document's serialized record and returns any refusal. root is the repository
// root where the schemas are read; it falls back to the shared table root when the caller names none.
func Check(doc *Document, roots ...string) (err error) {
	defer returnFailure(&err)
	if doc == nil {
		return stagefail.Failure{Message: "expected a document, got nil"}
	}
	return validateRecord(schemaRoot(roots), doc.Map())
}

func buildFailure(err *error) {
	failure := recover()
	switch f := failure.(type) {
	case stagefail.Failure:
		if f.Lookup {
			f = stagefail.Failure{Message: "Incomplete paper reading: " + f.Message}
		}
		*err = f
	case PaperError:
		if f.Lookup {
			f = PaperError{Message: "Incomplete paper reading: " + f.Message}
		}
		*err = stagefail.Failure{Message: f.Message}
	case tablemodel.ModelError:
		*err = stagefail.Failure{Message: f.Message, Lookup: f.Lookup}
	default:
		setFailure(failure, err)
	}
}

// BuildTyped builds and validates the document, returning any construction refusal.
func BuildTyped(input BuildInput) (_ *Document, err error) {
	defer returnFailure(&err)
	doc := buildTyped(input)
	doc.PageGeometry = input.PageGeometry
	doc.PageNumbers = clonePageNumbers(input.PageNumbers)
	doc.RoleLayout = frontpage.CloneRoleLayout(input.RoleLayout)
	applyRoleMarks(doc, input.MathOccurrences, input.RoleMarkFormulas)
	applySemanticsParts(doc)
	return doc, nil
}

// ValidateTyped checks the typed model and returns the original validation error.
func ValidateTyped(doc *Document) (err error) {
	defer returnFailure(&err)
	validateTyped(doc)
	validateRuleAfterDoc(doc)
	return nil
}

func returnFailure(err *error) { setFailure(recover(), err) }

func setFailure(failure any, err *error) {
	switch cause := failure.(type) {
	case nil:
	case error:
		*err = cause
	default:
		*err = fmt.Errorf("%v", cause)
	}
}
