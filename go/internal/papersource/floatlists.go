package papersource

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

// A float TeX put at the top of a page can land inside a list or a theorem that runs over the page break, and would look like a part of
// the item before it (papers/1174, Table 1). It stands behind the list or the theorem instead. So does one that the source has behind
// them: TeX recorded what was open when the float began. A proof runs over pages and keeps the floats among its blocks; one that the source has
// behind the proof and that is read after its last block stands behind it.

// mostBehind is how many blocks of the list may follow a float that is moved behind it: in a longer one it would stand far from its place.
const mostBehind = 12

// closedKinds are the blocks no float belongs in, unless it is printed there.
var closedKinds = map[string]bool{"ordered_list": true, "unordered_list": true, "description_list": true, "theorem": true}

// liftFloats moves the floats out of lists, theorems and ended proofs, except those printed right below the words before them (\begin{figure}[H] in an
// item). tops are the places of the first lines of the blocks, opened the contexts with the one each was opened in.
func liftFloats(document *paperdoc.Document, tops map[string]linePlace, opened map[int64]int64) {
	parents := parentsOf(document)
	changed := false
	for _, id := range treeOrder(document) {
		if !isMovableFloat(document.Nodes[id]) {
			continue
		}
		closed, left := closedAround(document, parents, id, opened)
		if closed == "" || len(document.Nodes[parents[id]].Children) < 2 {
			continue
		}
		if printedHere(document, id, tops) {
			closed = left
		}
		if closed == "" || parents[closed] == "" || blocksBehind(document, closed, id) > mostBehind {
			continue
		}
		from, to := document.Nodes[parents[id]], document.Nodes[parents[closed]]
		from.Children = slices.DeleteFunc(slices.Clone(from.Children), func(child string) bool { return child == id })
		at := slices.Index(to.Children, closed) + 1
		for at < len(to.Children) && parents[to.Children[at]] == "" {
			at++ // behind the floats moved here before it
		}
		to.Children = slices.Insert(slices.Clone(to.Children), at, id)
		parents[id] = "" // moved: it marks the end of those already here
		changed = true
	}
	if changed {
		rebuildBlockOrders(document)
	}
}

// parentsOf returns the parent of every node that has one.
func parentsOf(document *paperdoc.Document) map[string]string {
	parents := map[string]string{}
	for id, node := range document.Nodes {
		if node != nil {
			for _, child := range node.Children {
				parents[child] = id
			}
		}
	}
	return parents
}

// closedAround returns the outermost list, theorem or ended proof around a float, and the outermost one that the source had closed before it.
func closedAround(document *paperdoc.Document, parents map[string]string, id string, opened map[int64]int64) (closed, left string) {
	for up := parents[id]; up != ""; up = parents[up] {
		behind := openedBehind(document.Nodes[id], document.Nodes[up], opened)
		if !closedKinds[document.Nodes[up].Type] && (document.Nodes[up].Type != "proof" || !behind || blocksBehind(document, up, id) > 0) {
			continue
		}
		closed = up
		if behind {
			left = up
		}
	}
	return closed, left
}

// openedBehind is whether a float began outside a list or a theorem, by the contexts TeX recorded; false where it recorded none.
func openedBehind(float, list *paperdoc.Node, opened map[int64]int64) bool {
	digits, structured := strings.CutPrefix(nodeInspectionKey(list), "main/structure:")
	context, err := strconv.ParseInt(digits, 10, 64)
	if !structured || err != nil || float.Semantics == nil || float.Semantics.Entity == nil {
		return false
	}
	at, recorded := opened[*float.Semantics.Entity]
	for steps := 0; recorded && at != 0 && steps <= len(opened); steps++ {
		if at == context {
			return false
		}
		at = opened[at]
	}
	return recorded
}

// contextRecord is the kind of the owner records of the contexts.
const contextRecord = "context"

// The records of the glyphs a paragraph sets itself, of those the page prints next, and of a display's context.
const (
	candidateRecord  = "candidate"
	occurrenceRecord = "occurrence"
	displayRecord    = "equation"
)

// glyphRecord is a record of the glyphs of a paragraph, or that a context is a display's.
func glyphRecord(record map[string]any) (OwnerStreamRecord, bool) {
	number := func(name string) int64 {
		value, _ := record[name].(int64)
		return value
	}
	switch kind := record["kind"]; {
	case kind == candidateRecord:
		text, _ := record["text"].(string)
		return OwnerStreamRecord{Kind: candidateRecord, Owner: number("candidate"), Last: number("glyphs"), Name: text}, true
	case kind == occurrenceRecord:
		return OwnerStreamRecord{Kind: occurrenceRecord, Owner: number("candidate"), First: number("first"), Last: number("last")}, true
	case kind == displayRecord && record["type"] == contextRecord:
		return OwnerStreamRecord{Kind: displayRecord, Owner: number("entity")}, true
	}
	return OwnerStreamRecord{}, false
}

// openedContext is the record of a context, a float among them, and the one it was opened in.
func openedContext(record map[string]any) (OwnerStreamRecord, bool) {
	entity, named := record["entity"].(int64)
	parent, inside := record["parent"].(int64)
	if !named || !inside || record["kind"] != contextRecord && (record["kind"] != "float" || record["type"] != contextRecord) {
		return OwnerStreamRecord{}, false
	}
	return OwnerStreamRecord{Kind: contextRecord, Owner: entity, Parent: parent}, true
}

// treeOrder is the nodes of the main text in reading order.
func treeOrder(document *paperdoc.Document) []string {
	order := []string{}
	var walk func(string)
	walk = func(id string) {
		order = append(order, id)
		if node := document.Nodes[id]; node != nil {
			for _, child := range node.Children {
				walk(child)
			}
		}
	}
	walk(document.Root)
	return order
}

// printedHere is whether a float is printed below the first line of the block before it, on the same page.
func printedHere(document *paperdoc.Document, float string, tops map[string]linePlace) bool {
	var before, own linePlace
	inside, found := floatParts(document, float), false
	for _, id := range treeOrder(document) {
		place, printed := tops[id]
		switch {
		case !printed:
		case inside[id]:
			if !found || place.base < own.base {
				own, found = place, true
			}
		case found:
			return own.page == before.page && before.base < own.base
		default:
			before = place
		}
	}
	return !found || own.page == before.page && before.base < own.base
}

// floatParts are the nodes of a float.
func floatParts(document *paperdoc.Document, float string) map[string]bool {
	inside := map[string]bool{float: true}
	for pending := []string{float}; len(pending) > 0; pending = pending[1:] {
		if node := document.Nodes[pending[0]]; node != nil {
			for _, child := range node.Children {
				inside[child] = true
				pending = append(pending, child)
			}
		}
	}
	return inside
}

// blocksBehind counts the blocks with words of their own of a list that follow a float in it.
func blocksBehind(document *paperdoc.Document, list, float string) int {
	count, behind := 0, false
	var walk func(string)
	walk = func(id string) {
		if id == float {
			behind = true
			return
		}
		node := document.Nodes[id]
		if node == nil {
			return
		}
		if behind && len(node.Content) > 0 {
			count++
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(list)
	return count
}
