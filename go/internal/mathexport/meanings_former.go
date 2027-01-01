package mathexport

import (
	"slices"
	"strconv"
)

// FormerKey is the document's record of its formulas in the form the export gave them before it wrote roots and
// struck relations as one element or character (mathml.RewriteAsBefore): the MathML by node, kept while a stored
// meaning names it.
const FormerKey = "math_former"

// FormerFormula is a formula in the form a stored meaning may name it by, and as the document has it.
type FormerFormula struct {
	Was, Now *Node
	// Hash is the hash of the document's formula.
	Hash string
}

// FormerOf reads a node's former formula and its hash.
func FormerOf(document map[string]any, id string) (former FormerFormula, hash string, ok bool) {
	kept, _ := document[FormerKey].(map[string]any)
	nodes, _ := document["nodes"].(map[string]any)
	node, _ := nodes[id].(map[string]any)
	was, _ := kept[id].(string)
	now, _ := node["mathml"].(string)
	if was == "" || now == "" {
		return FormerFormula{}, "", false
	}
	former = FormerFormula{Was: ParsePaper(was), Now: ParsePaper(now)}
	former.Hash = MeaningHash(former.Now)
	return former, MeaningHash(former.Was), true
}

// FormerFormulas are the document's former formulas by their hash.
func FormerFormulas(document map[string]any) map[string]FormerFormula {
	formers := map[string]FormerFormula{}
	kept, _ := document[FormerKey].(map[string]any)
	for id := range kept {
		if former, hash, ok := FormerOf(document, id); ok {
			formers[hash] = former
		}
	}
	return formers
}

// Place is where the part at path of the former formula is now. The rewriting only joins parts, drops the
// boxes around them and puts a root's index after what is under it. So a part that is unchanged and occurs as
// often as before is the same part: the only one, or, where no root was made, the one in the same place among
// its equals. ok is false for any other part.
func (f FormerFormula) Place(path string) (now string, ok bool) {
	part := NodeAt(f.Was, path)
	if part == nil {
		return "", false
	}
	text := part.String()
	before, after := pathsOf(f.Was, text), pathsOf(f.Now, text)
	place := slices.Index(before, path)
	if place < 0 || len(before) != len(after) || len(before) > 1 && rootsWithIndex(f.Was) != rootsWithIndex(f.Now) {
		return "", false
	}
	return after[place], true
}

func rootsWithIndex(formula *Node) int {
	count := 0
	for _, part := range formula.Descendants() {
		if part.Name == "mroot" {
			count++
		}
	}
	return count
}

// pathsOf are the paths of a formula's parts with this text, in document order.
func pathsOf(root *Node, text string) []string {
	paths := []string{}
	var walk func(node *Node, path string)
	walk = func(node *Node, path string) {
		if node.String() == text {
			paths = append(paths, path)
			return // no part holds itself
		}
		if path != "" {
			path += "."
		}
		for index, child := range node.Elements() {
			walk(child, path+strconv.Itoa(index))
		}
	}
	walk(root, "")
	return paths
}

// CarryMeanings gives the entries of a former formula the document's formula and the place their part has in it. An
// entry whose part cannot be found for certain stays as it is, stale, as does one whose part has an entry of its own.
func CarryMeanings(formers map[string]FormerFormula, drafts []MeaningDraft) []MeaningDraft {
	type place struct{ formula, node string }
	own := map[place]bool{}
	for _, draft := range drafts {
		own[place{draft.Formula, draft.Node}] = true
	}
	carried := slices.Clone(drafts)
	for index, draft := range drafts {
		former, known := formers[draft.Formula]
		if !known {
			continue
		}
		if node, ok := former.Place(draft.Node); ok && !own[place{former.Hash, node}] {
			carried[index].Formula, carried[index].Node = former.Hash, node
		}
	}
	return carried
}
