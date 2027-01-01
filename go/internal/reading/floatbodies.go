package reading

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/areas"
	"github.com/sarielhp/relatex/internal/printtree"
)

// A float's body paragraph that opens after its caption (ecai's caption above a qcircuit body) gets a
// paragraph context of its own, a sibling of the float's in the section (papers6/0004: float 36, caption 37, body 38,
// all children of the subsection). The print tree places it: the box entity in force when it opened lies in the float
// (decision 200). Its blocks are the float's: floatBodies maps each such context to its float.

// floatBodies are, by entity, the paragraph contexts TeX opened directly in a float's body beside the float's own
// and its captions': the nearest float, caption or note on the box chain where each opened is the float, and its
// structural parent lies outside the float (a paragraph of a list set in the float is the list's). A display is the float's by its own
// name (paperdoc's displayIn): the rows of an aligned formula are joined by it, and stood loose under each other as the float's (books/0008).
func floatBodies(input *StreamInput, tree areas.Floats) (map[any]any, error) {
	own := map[any]bool{}
	for _, row := range input.Diagnostics {
		if row.Code == "caption_context" || row.Code == "equation_context" {
			own[row.Entity] = true
		}
	}
	bodies := map[any]any{}
	for _, row := range input.Contexts {
		if row.Role != "paragraph" || own[row.Entity] {
			continue
		}
		context, ok := row.Entity.(int64)
		if !ok {
			return nil, fieldTypeError(row.Entity, "an integer")
		}
		if tree.IsFloat(context) {
			continue
		}
		parent, ok := row.Parent.(int64)
		if !ok {
			return nil, fieldTypeError(row.Parent, "an integer")
		}
		if float := bodyFloat(tree, context, parent); float != 0 {
			bodies[row.Entity] = float
		}
	}
	return bodies, nil
}

// bodyFloat is the float a paragraph context opened directly in its body belongs to (0: none).
func bodyFloat(tree areas.Floats, context, parent int64) int64 {
	float, _ := tree.FloatOf(context)
	if float == 0 || parent == float {
		return 0
	}
	if outer, _ := tree.FloatOf(parent); outer == float {
		return 0
	}
	return float
}

// floatOf is the float a body paragraph context belongs to, or the entity itself.
func (e *Evidence) floatOf(entity any) any {
	if float, ok := e.bodies[entity]; ok {
		return float
	}
	return entity
}

var panelMarks = regexp.MustCompile(`^(\([a-zA-Z]\)\s*)+$`)

// A panel mark can ship in a box recorded under an ordinary paragraph.
// Use the box's nearest caption or float. A picture or note owns its own ink.
func (e *Evidence) panelOwners(owners []*FlowCandidate) []*FlowCandidate {
	if len(e.scopes.scopes) == 0 || len(e.tree) == 0 {
		return owners
	}
	var tree *printtree.Tree
	var result []*FlowCandidate
	for i, owner := range owners {
		if !owner.HasBox || owner.Role != "paragraph" || e.scopes.scopes[owner.Entity] != nil || !panelText(owner.Items) {
			continue
		}
		if tree == nil {
			tree = printtree.Build(e.tree, nil, 0)
		}
		home := panelBox(tree, owner.BoxEntity)
		scope := e.scopes.scopes[home]
		if scope == nil || scope.Category != "figure" || !less(scope.Seq, owner.Seq) || (scope.Code == "caption_context" && !positive(scope.Float)) {
			continue
		}
		if result == nil {
			result = append([]*FlowCandidate(nil), owners...)
		}
		placed := *owner
		placed.Entity = home
		result[i] = &placed
	}
	if result == nil {
		return owners
	}
	return result
}

func panelText(items []*FlowItem) bool {
	var text strings.Builder
	for _, item := range items {
		if item.Type == "graphic" {
			continue
		}
		if item.Type != "text" {
			return false
		}
		text.WriteString(item.Space + item.Text)
	}
	return panelMarks.MatchString(strings.TrimSpace(text.String()))
}

func panelBox(tree *printtree.Tree, box int64) int64 {
	for _, parent := range tree.Chain(box) {
		switch parent.Type {
		case "caption", "float":
			return parent.Context()
		case "note", "picture", "cell":
			return 0
		}
	}
	return 0
}
